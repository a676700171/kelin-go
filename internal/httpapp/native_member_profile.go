package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeMemberProfilePage = errors.New("native self profile page unavailable")

// Auxiliary editors require their separately admitted schema and real clock.
// UA stays unbound. The latest GetVS has a proven empty text-tail body.
type NativeMemberProfileService struct {
	Pages                NativeMemberPages
	Store                repository.NativeMemberProfileStore
	Sessions             *ASPNETSessionStore
	Gate                 auth.NativeMemberPasswordGate
	HTTPStart            string
	Auxiliary            repository.NativeMemberProfileAuxiliaryStore
	Now                  func() time.Time
	ProfileViewAvailable bool
}

type NativeMemberProfileOperationError struct {
	Stage         string
	Receipt       *repository.NativeMemberProfileReceipt
	CommonEffects *NativeMemberCommonResult
	Cause         error
}

func (e *NativeMemberProfileOperationError) Error() string {
	return "native self profile failed at " + e.Stage
}
func (e *NativeMemberProfileOperationError) Unwrap() error { return e.Cause }

type nativeMemberProfileResult struct {
	status    int
	redirect  string
	cookies   []string
	directory frontend.MemberProfileDirectoryView
	details   frontend.MemberProfileDetailsView
	editor    frontend.MemberProfileEditorView
}

var nativeMemberProfilePaths = map[string]string{
	"directory": frontend.MemberProfileDirectoryPath, "details": frontend.MemberProfileDetailsPath,
	"password": "/bbs/modifypw.html", "nickname": "/bbs/modifynick.html", "avatar": "/bbs/modifyhead.html",
	"signature": "/bbs/modifyremark.html", "card": "/bbs/modifycard.html", "friends": "/bbs/modifyuserfriends.html", "device": "/wapstyle/mobileua.html",
}

func (s NativeMemberProfileService) LoadMemberProfileDirectory(ctx context.Context, r *http.Request) (frontend.MemberProfileDirectoryResult, error) {
	result, err := s.load(ctx, r, "directory")
	if result.redirect != "" {
		return frontend.MemberProfileDirectoryResult{Status: result.status, SetCookies: result.cookies, RedirectURL: result.redirect}, err
	}
	return frontend.MemberProfileDirectoryResult{Status: result.status, View: result.directory, SetCookies: result.cookies, RedirectURL: result.redirect}, err
}

func (s NativeMemberProfileService) LoadMemberProfileDetails(ctx context.Context, r *http.Request) (frontend.MemberProfileDetailsResult, error) {
	result, err := s.load(ctx, r, "details")
	if result.redirect != "" {
		return frontend.MemberProfileDetailsResult{Status: result.status, SetCookies: result.cookies, RedirectURL: result.redirect}, err
	}
	return frontend.MemberProfileDetailsResult{Status: result.status, View: result.details, SetCookies: result.cookies, RedirectURL: result.redirect}, err
}

func (s NativeMemberProfileService) LoadMemberProfileEditorPage(ctx context.Context, r *http.Request, kind frontend.MemberProfileEditorKind) (frontend.MemberProfileEditorResult, error) {
	if kind == "directory" || kind == "details" {
		return frontend.MemberProfileEditorResult{}, ErrNativeMemberProfilePage
	}
	result, err := s.load(ctx, r, string(kind))
	if result.redirect != "" {
		return frontend.MemberProfileEditorResult{Status: result.status, SetCookies: result.cookies, RedirectURL: result.redirect}, err
	}
	return frontend.MemberProfileEditorResult{Status: result.status, View: result.editor, SetCookies: result.cookies, RedirectURL: result.redirect}, err
}

func nativeMemberProfileLink(page frontend.PageContext, key, path string, active bool) frontend.BookListLink {
	link := frontend.BookListLink{Key: key, Label: key}
	if !active {
		link.PendingReason = "native capability not yet bound"
		return link
	}
	query := url.Values{"siteid": {page.SiteID}}
	if page.ClassID != "" {
		query.Set("classid", page.ClassID)
	}
	link.URL = path + "?" + query.Encode()
	return link
}

func nativeMemberProfileHidden(page frontend.PageContext, token, action string) []frontend.NativeHiddenField {
	fields := []frontend.NativeHiddenField{{Name: "siteid", Value: page.SiteID}, {Name: "classid", Value: page.ClassID}, {Name: "sid", Value: page.SID}, {Name: "csrf", Value: token}}
	if action != "" {
		fields = append(fields, frontend.NativeHiddenField{Name: "action", Value: action})
	}
	return fields
}

func nativeMemberProfileRequestShape(values legacy.RequestValues, method, kind string) error {
	fields := []string{"siteid", "classid", "sid"}
	if kind == "details" {
		fields = append(fields, "sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "qq", "email", "remark")
	}
	if kind == "password" {
		fields = append(fields, "txtoldPW", "txtnewPW", "txtrePW")
	}
	if kind == "signature" {
		fields = append(fields, "remark")
	}
	if kind == "nickname" {
		fields = append(fields, "tonickname", "backurl")
	}
	if kind == "avatar" {
		fields = append(fields, "sysimg", "toheadimg")
	}
	if kind == "card" {
		fields = append(fields, nativeMemberProfileCardInputNames...)
	}
	if kind == "friends" {
		fields = append(fields, nativeMemberProfileFriendsInputNames...)
	}
	seen := map[string]bool{}
	for _, group := range []struct {
		form   bool
		values legacy.Values
	}{{false, values.Query}, {true, values.Form}} {
		for _, p := range group.values {
			name := strings.ToLower(p.Name.String())
			allowed := slices.ContainsFunc(fields, func(field string) bool { return strings.EqualFold(field, name) })
			context := name == "siteid" || name == "classid" || name == "sid" || kind == "nickname" && name == "backurl" || kind == "avatar" && name == "sysimg"
			if group.form {
				allowed = allowed || name == "csrf" || name == "action" || name == "needpassword" || name == "submit"
			}
			if p.Name == nil || name == "" || !allowed || seen[name] || !group.form && !context {
				return ErrNativeMemberProfilePage
			}
			seen[name] = true
		}
	}
	if method == http.MethodPost && kind != "directory" {
		for _, name := range []string{"siteid", "classid", "sid", "csrf"} {
			if values.Form.Get(name) == nil {
				return ErrNativeMemberProfilePage
			}
		}
	}
	return nil
}

func nativeMemberProfileCSRF(session *ASPNETSession, page nativeMemberResolvedPage, path string) (string, error) {
	if session == nil || page.envelope.Identity.Member == nil {
		return "", ErrNativeMemberProfilePage
	}
	a := page.envelope.Identity.Member.Record()
	proof := sha256.Sum256([]byte(strconv.FormatInt(a.SiteID, 10) + "\x00" + strconv.FormatInt(a.UserID, 10) + "\x00" + page.envelope.Identity.Member.SID1().String() + "\x00" + path))
	proofText := hex.EncodeToString(proof[:])
	key := "NativeMemberProfile:" + path
	before, _ := session.GetString(key + ":Proof")
	if before != proofText {
		if !session.SetString(key+":Token", "") || !session.SetString(key+":Proof", proofText) {
			return "", ErrNativeMemberProfilePage
		}
	}
	token, _ := session.GetString(key + ":Token")
	if token == "" {
		bytes := make([]byte, 32)
		if _, err := rand.Read(bytes); err != nil {
			return "", err
		}
		token = hex.EncodeToString(bytes)
		if !session.SetString(key+":Token", token) {
			return "", ErrNativeMemberProfilePage
		}
	}
	return token, nil
}

func nativeMemberProfileValues(snapshot repository.NativeMemberProfileSnapshot) (frontend.MemberProfileValues, error) {
	values := map[string]string{}
	for _, name := range []string{"sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "email", "remark"} {
		cell, err := snapshot.Value(name)
		if err != nil {
			return frontend.MemberProfileValues{}, err
		}
		values[name] = cell.String
	}
	parts := strings.Split(values["aihao"]+"___", "_")
	return frontend.MemberProfileValues{Sex: values["sex"], Age: values["age"], Height: values["shenggao"], Weight: values["tizhong"], Constellation: values["xingzuo"], Hobbies: parts[0], QQ: parts[1], MaritalStatus: values["fenfuo"], Occupation: values["zhiye"], City: values["city"], Mobile: values["mobile"], Email: values["email"], Remark: values["remark"]}, nil
}

// Latest ModifyInfo reads Version50, defaults invalid/exact-zero to 50, then
// applies WapTool.left to city before the original DAL parameter boundary.
func nativeMemberProfileLimit(version string, index int32, fallback string) (int, error) {
	value := legacy.WAPSiteDefault(legacy.TextFromString(version), index)
	numeric := repository.NativeMemberProfileIsNumeric(value)
	if !numeric || value.String() == "0" {
		value = legacy.TextFromString(fallback)
	}
	parsed, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil || parsed < -2147483648 || parsed > 2147483647 {
		return 0, repository.ErrNativeMemberProfileInput
	}
	return int(parsed), nil
}

func (s NativeMemberProfileService) gate(r *http.Request, values legacy.RequestValues, page nativeMemberResolvedPage, token string, result *nativeMemberProfileResult, kind string) (bool, error) {
	version := strings.Split(page.envelope.Site.Version, "|")
	if len(version) <= 54 || version[54] != "1" {
		return true, nil
	}
	submitted, err := legacy.NativeMemberRequestValue(values, "needpassword", page.filter)
	if err != nil {
		return false, err
	}
	identity := page.envelope.Identity.Member.PasswordIdentity()
	input := auth.NativeMemberPasswordGateInput{Identity: identity, Submitted: submitted}
	if cookie, err := r.Cookie("GET" + identity.UserIDText.String()); err == nil {
		input.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
	} else if !errors.Is(err, http.ErrNoCookie) {
		return false, err
	}
	decision, err := s.Gate.Evaluate(input)
	if err != nil {
		return false, err
	}
	if write := decision.CookieWrite; write != nil {
		cookie := (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header()
		if err := nativeMemberLoginCookies([]string{cookie}); err != nil {
			return false, err
		}
		result.cookies = append(result.cookies, cookie)
	}
	switch decision.Outcome {
	case auth.NativeMemberPasswordGranted, auth.NativeMemberPasswordBypassed:
		return true, nil
	case auth.NativeMemberPasswordRequired, auth.NativeMemberPasswordRejected:
		prompt := &frontend.MemberPasswordPrompt{FormActionURL: r.URL.Path, HiddenFields: nativeMemberProfileHidden(page.context, token, ""), ClientIP: page.ip, ShowDisableHint: textIsNativeMyFileAdmin(page.envelope.Identity.Member.Record().ManagerLevel)}
		result.status = http.StatusOK
		if kind == "details" {
			result.details.Outcome, result.details.PasswordPrompt = frontend.MemberProfilePasswordRequired, prompt
			if decision.Outcome == auth.NativeMemberPasswordRejected {
				result.details.Outcome = frontend.MemberProfilePasswordRejected
			}
		} else {
			result.editor.Outcome, result.editor.PasswordPrompt = frontend.MemberEditorPasswordRequired, prompt
			if decision.Outcome == auth.NativeMemberPasswordRejected {
				result.editor.Outcome = frontend.MemberEditorPasswordRejected
			}
		}
		return false, nil
	default:
		return false, ErrNativeMemberProfilePage
	}
}

func (s NativeMemberProfileService) load(ctx context.Context, r *http.Request, kind string) (out nativeMemberProfileResult, err error) {
	progress := &NativeMemberProfileOperationError{Stage: "request"}
	defer func() {
		if err == nil && out.redirect == "" {
			switch kind {
			case "directory":
				err = frontend.ValidateMemberProfileDirectoryView(out.directory)
			case "details":
				err = frontend.ValidateMemberProfileDetailsView(out.details)
			default:
				err = frontend.ValidateMemberProfileEditorView(out.editor)
			}
		}
		if err != nil {
			progress.Cause = err
			err = progress
			out = nativeMemberProfileResult{}
		}
	}()
	path, exists := nativeMemberProfilePaths[kind]
	if !exists || ctx == nil || r == nil || r.URL == nil || r.URL.Path != path || r.Host == "" ||
		strings.ContainsAny(r.Host, "\"'<>/\\& \t\r\n") || (r.Method != http.MethodGet && r.Method != http.MethodPost) || s.Sessions == nil || nativeMemberLoginMissing(s.Store) {
		return out, ErrNativeMemberProfilePage
	}
	var body []byte
	if r.Method == http.MethodPost && r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil {
			return out, err
		}
		if len(body) > maxLegacyFormSize {
			return out, ErrNativeMemberProfilePage
		}
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return out, err
	}
	if err := nativeMemberProfileRequestShape(values, r.Method, kind); err != nil {
		return out, err
	}
	var sessionID *string
	if cookie, err := r.Cookie(ASPNETSessionCookieName); err == nil {
		sessionID = &cookie.Value
	} else if !errors.Is(err, http.ErrNoCookie) {
		return out, err
	}
	session, emitCookie, err := s.Sessions.Open(sessionID)
	if err != nil {
		return out, err
	}
	defer session.LockRequest()()
	progress.Stage = "native common admission"
	page, err := s.Pages.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return out, err
	}
	progress.CommonEffects = nativeMemberPageEffectsFailure("profile common effects", nil, page.effects).(*NativeMemberPageSourceError).CommonEffects
	out.status, out.cookies = http.StatusOK, slices.Clone(page.cookies)
	if emitCookie {
		cookie, err := ASPNETSessionCookieHeader(session.ID())
		if err != nil {
			return out, err
		}
		out.cookies = append(out.cookies, cookie)
	}
	if err := nativeMemberLoginCookies(out.cookies); err != nil {
		return out, err
	}
	back := nativeMemberProfileLink(page.context, "directory", frontend.MemberProfileDirectoryPath, true)
	out.details = frontend.MemberProfileDetailsView{PageContext: page.context, Outcome: frontend.MemberProfileDenied, ReturnLinks: []frontend.BookListLink{back}, CustomLayout: page.layout}
	out.editor = frontend.MemberProfileEditorView{PageContext: page.context, Kind: frontend.MemberProfileEditorKind(kind), Outcome: frontend.MemberEditorDenied, Variant: frontend.MemberProfileViewHTML, Directory: back, CustomLayout: page.layout}
	if page.display.Ver.String() == "1" {
		out.editor.Variant = frontend.MemberProfileViewText
		out.editor.TextTail = nativeProfileSourceTextTail()
	}
	out.directory = frontend.MemberProfileDirectoryView{PageContext: page.context, Outcome: frontend.MemberProfileDenied, ReturnToMyFile: nativeMemberProfileLink(page.context, "myfile", frontend.MyFilePath, true), ReturnToHome: nativeMemberProfileLink(page.context, "home", "/wapindex.html", true), CustomLayout: page.layout}
	if page.access != NativeMemberLoginAllowed {
		out.status = http.StatusForbidden
		return out, nil
	}
	if kind == "directory" {
		out.directory.Outcome = frontend.MemberProfileForm
		_, avatarError := nativeMemberProfileHeadImage(s.HTTPStart, "1.gif")
		for _, key := range []string{"password", "nickname", "avatar", "signature", "details", "card", "friends", "device"} {
			active := key == "details" || (key == "password" || key == "signature" || key == "nickname" || key == "avatar" && avatarError == nil || (key == "card" || key == "friends") && !nativeMemberLoginMissing(s.Auxiliary) && s.Now != nil)
			out.directory.Items = append(out.directory.Items, nativeMemberProfileLink(page.context, key, nativeMemberProfilePaths[key], active))
		}
		out.directory.OwnProfile = nativeMemberProfileOwnView(page, s.ProfileViewAvailable)
		return out, nil
	}
	if page.user == nil || page.envelope.Identity.Member == nil {
		out.status, out.redirect = http.StatusFound, "/waplogin.html?"+url.Values{"siteid": {page.context.SiteID}, "backurl": {back.URL}}.Encode()
		return out, nil
	}
	if kind != "details" && kind != "password" && kind != "signature" && kind != "nickname" && kind != "avatar" && kind != "card" && kind != "friends" || (kind == "card" || kind == "friends") && (nativeMemberLoginMissing(s.Auxiliary) || s.Now == nil) {
		out.status, out.editor.Outcome = http.StatusServiceUnavailable, frontend.MemberEditorPending
		return out, nil
	}
	if kind == "avatar" {
		if _, err := nativeMemberProfileHeadImage(s.HTTPStart, "1.gif"); err != nil {
			out.status, out.editor.Outcome = http.StatusServiceUnavailable, frontend.MemberEditorPending
			return out, nil
		}
	}
	progress.Stage = "CSRF and exact owner binding"
	token, err := nativeMemberProfileCSRF(session, page, path)
	if err != nil {
		return out, err
	}
	if r.Method == http.MethodPost {
		if values.Form.Get("siteid").String() != page.context.SiteID || values.Form.Get("classid").String() != page.context.ClassID || values.Form.Get("sid").String() != page.context.SID ||
			subtle.ConstantTimeCompare([]byte(values.Form.Get("csrf").String()), []byte(token)) != 1 {
			out.status = http.StatusForbidden
			return out, nil
		}
	}
	progress.Stage = "Version54 password gate"
	granted, err := s.gate(r, values, page, token, &out, kind)
	if err != nil || !granted {
		return out, err
	}
	progress.Stage = "same-binding owner read"
	snapshot, err := s.Store.ReadNativeMemberProfile(ctx, page.envelope.Identity.Member)
	if err != nil {
		return out, err
	}
	identity := &frontend.MemberProfileIdentity{UserID: strconv.FormatInt(page.user.UserID, 10), Username: page.user.Username, Nickname: page.user.Nickname}
	if kind == "card" || kind == "friends" {
		out, err = s.loadAuxiliary(ctx, values, r, session, page, path, token, snapshot, identity, out, progress)
		if err == nil && kind == "friends" && page.display.Ver.String() == "1" {
			err = nativeMemberProfileFriendsText(page, &out)
		}
		return out, err
	}
	if kind == "details" {
		values, err := nativeMemberProfileValues(snapshot)
		if err != nil {
			return out, err
		}
		out.details.Outcome, out.details.Identity = frontend.MemberProfileForm, identity
		out.details.Form = &frontend.MemberProfileDetailsForm{ActionURL: path, HiddenFields: nativeMemberProfileHidden(page.context, token, "gomod"), Values: values}
	} else if kind == "password" {
		out.editor.Outcome, out.editor.Identity = frontend.MemberEditorForm, identity
		out.editor.Form = &frontend.MemberProfileEditorForm{ActionURL: path, HiddenFields: nativeMemberProfileHidden(page.context, token, "gomod"), Password: &frontend.MemberProfilePasswordEditor{}}
	} else if kind == "signature" {
		remark, err := snapshot.Value("remark")
		if err != nil {
			return out, err
		}
		limit, err := nativeMemberProfileLimit(page.envelope.Site.Version, 49, "50")
		if err != nil || limit < 0 {
			return out, errors.Join(repository.ErrNativeMemberProfileInput, err)
		}
		out.editor.Outcome, out.editor.Identity = frontend.MemberEditorForm, identity
		out.editor.Form = &frontend.MemberProfileEditorForm{ActionURL: path, HiddenFields: nativeMemberProfileHidden(page.context, token, "gomod"), Signature: &frontend.MemberProfileSignatureEditor{Remark: remark.String, MaxCharacters: limit}}
	} else if kind == "nickname" {
		limit, err := nativeMemberProfileLimit(page.envelope.Site.Version, 48, "16")
		if err != nil || limit < 1 {
			return out, errors.Join(repository.ErrNativeMemberProfileInput, err)
		}
		nickname, err := snapshot.Value("nickname")
		if err != nil {
			return out, err
		}
		rawBack := values.Query.Get("backurl").String()
		if rawBack == "" {
			rawBack = values.Form.Get("backurl").String()
		}
		backURL, err := nativeMemberProfileBack(rawBack, page.context, 0)
		if err != nil {
			return out, err
		}
		source := frontend.BookListLink{Key: "source", Label: "return", URL: backURL}
		fields := append(nativeMemberProfileHidden(page.context, token, "gomod"), frontend.NativeHiddenField{Name: "backurl", Value: backURL})
		out.editor.Outcome, out.editor.Identity, out.editor.SourceReturn = frontend.MemberEditorForm, identity, &source
		out.editor.Form = &frontend.MemberProfileEditorForm{ActionURL: path, HiddenFields: fields, Nickname: &frontend.MemberProfileNicknameEditor{Nickname: nickname.String, MaxCharacters: limit, BackURL: backURL}}
	} else {
		avatar, err := nativeMemberProfileAvatarForm(s.HTTPStart, page, values, snapshot)
		if err != nil {
			return out, err
		}
		fields := append(nativeMemberProfileHidden(page.context, token, "gomod"), frontend.NativeHiddenField{Name: "sysimg", Value: strconv.Itoa(avatar.SystemIndex)})
		out.editor.Outcome, out.editor.Identity = frontend.MemberEditorForm, identity
		out.editor.Form = &frontend.MemberProfileEditorForm{ActionURL: path, HiddenFields: fields, Avatar: avatar}
	}
	if r.Method != http.MethodPost || values.Form.Get("action") == nil {
		return out, nil
	}
	if values.Form.Get("action").String() != "gomod" {
		return out, ErrNativeMemberProfilePage
	}
	var mutation repository.NativeMemberProfileMutation
	progress.Stage = "original field plan"
	if kind == "details" {
		inputs := map[string]legacy.Text{}
		for _, name := range []string{"sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "qq", "email", "remark"} {
			if values.Form.Get(name) == nil {
				out.details.Outcome = frontend.MemberProfileInvalid
				out.details.FieldErrors = []frontend.MemberProfileFieldError{{Field: name, Code: "required"}}
				return out, nil
			}
			input, err := legacy.NativeMemberRequestValue(values, name, page.filter)
			if err != nil {
				return out, err
			}
			inputs[name] = input
		}
		cityLimit, err := nativeMemberProfileLimit(page.envelope.Site.Version, 50, "50")
		if err != nil {
			return out, err
		}
		mutation, err = repository.PlanNativeMemberProfileDetails(inputs, cityLimit)
		if err != nil {
			var input *repository.NativeMemberProfileInputError
			if !errors.As(err, &input) {
				return out, err
			}
			out.details.Outcome, out.details.FieldErrors = frontend.MemberProfileInvalid, []frontend.MemberProfileFieldError{{Field: input.Field, Code: input.Code}}
			return out, nil
		}
	} else if kind == "password" {
		inputs := []legacy.Text{}
		for _, name := range []string{"txtoldPW", "txtnewPW", "txtrePW"} {
			if values.Form.Get(name) == nil {
				out.editor.Outcome = frontend.MemberEditorInvalid
				out.editor.Feedback.ErrorText = "Password input is incomplete."
				return out, nil
			}
			value, err := legacy.NativeMemberRequestValue(values, name, page.filter)
			if err != nil {
				return out, err
			}
			inputs = append(inputs, value)
		}
		var code string
		mutation, code, err = repository.PlanNativeMemberProfilePassword(snapshot, inputs[0], inputs[1], inputs[2])
		if err != nil {
			return out, err
		}
		if code != "" {
			out.editor.Outcome = frontend.MemberEditorInvalid
			out.editor.Feedback.Code = code
			return out, nil
		}
	} else if kind == "signature" {
		if values.Form.Get("remark") == nil {
			out.editor.Outcome = frontend.MemberEditorInvalid
			out.editor.Feedback.ErrorText = "Signature input is incomplete."
			return out, nil
		}
		value, err := legacy.NativeMemberRequestValue(values, "remark", page.filter)
		if err != nil {
			return out, err
		}
		mutation, err = repository.PlanNativeMemberProfileSignature(value, out.editor.Form.Signature.MaxCharacters)
		if err != nil {
			out.editor.Outcome = frontend.MemberEditorInvalid
			out.editor.Feedback.ErrorText = "Signature input is invalid."
			return out, nil
		}
	} else if kind == "nickname" {
		if values.Form.Get("tonickname") == nil || values.Form.Get("backurl") == nil {
			out.editor.Outcome = frontend.MemberEditorInvalid
			out.editor.Feedback.ErrorText = "Nickname input is incomplete."
			return out, nil
		}
		value, err := legacy.NativeMemberRequestValue(values, "tonickname", page.filter)
		if err != nil {
			return out, err
		}
		repeat, err := s.Pages.setting("KL_Check_Repeat_Nickname")
		if err != nil {
			return out, err
		}
		var display, code string
		mutation, display, code, err = repository.PlanNativeMemberProfileNickname(value, out.editor.Form.Nickname.MaxCharacters, repeat.String() == "1")
		if err != nil {
			return out, err
		}
		out.editor.Form.Nickname.Nickname = display
		if code != "" {
			out.editor.Outcome, out.editor.Feedback.Code = frontend.MemberEditorInvalid, code
			return out, nil
		}
	} else {
		if values.Form.Get("toheadimg") == nil || values.Form.Get("sysimg") == nil {
			out.editor.Outcome = frontend.MemberEditorInvalid
			out.editor.Feedback.ErrorText = "Avatar input is incomplete."
			return out, nil
		}
		system, err := legacy.NativeMemberRequestValue(values, "sysimg", page.filter)
		if err != nil {
			return out, err
		}
		custom, err := legacy.NativeMemberRequestValue(values, "toheadimg", page.filter)
		if err != nil {
			return out, err
		}
		chosen := custom.String()
		if chosen == "" {
			chosen = system.String() + ".gif"
		}
		if _, err := nativeMemberProfileHeadImage(s.HTTPStart, chosen); err != nil {
			out.editor.Outcome = frontend.MemberEditorInvalid
			out.editor.Feedback.ErrorText = "Avatar cannot be represented safely."
			return out, nil
		}
		mutation, err = repository.PlanNativeMemberProfileAvatar(system, custom)
		if err != nil {
			return out, err
		}
	}
	// Reserve before DML and never re-enable the old token after an attempt.
	if !session.SetString("NativeMemberProfile:"+path+":Token", "") {
		return out, ErrNativeMemberProfilePage
	}
	progress.Stage = "qualified CAS full readback"
	receipt, err := s.Store.WriteNativeMemberProfile(ctx, snapshot, mutation)
	progress.Receipt = &receipt
	if kind == "nickname" && errors.Is(err, repository.ErrNativeMemberProfileNicknameExists) && !receipt.Attempted {
		newToken, tokenError := nativeMemberProfileCSRF(session, page, path)
		if tokenError != nil {
			return out, tokenError
		}
		out.editor.Form.HiddenFields = append(nativeMemberProfileHidden(page.context, newToken, "gomod"), frontend.NativeHiddenField{Name: "backurl", Value: out.editor.Form.Nickname.BackURL})
		out.editor.Outcome, out.editor.Feedback.Code = frontend.MemberEditorInvalid, "HASEXIST"
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified || receipt.UserID != page.user.UserID || receipt.SiteID != page.user.SiteID || receipt.Kind != kind || receipt.Affected != 1 {
		return out, repository.ErrNativeMemberProfileUnconfirmed
	}
	if kind == "password" {
		if !receipt.PasswordSessionsInvalidated {
			return out, repository.ErrNativeMemberProfileUnconfirmed
		}
		progress.Stage = "password session and bookmark invalidation"
		if !session.SetString("sid1", "") {
			return out, ErrNativeMemberProfilePage
		}
		out.editor.Outcome, out.editor.Feedback = frontend.MemberEditorUpdated, frontend.MemberProfileEditorFeedback{}
		out.editor.Receipt = &frontend.MemberProfileEditorReceipt{Kind: frontend.MemberEditorPassword, UserID: identity.UserID, Committed: true, ReadBackVerified: true, PasswordSessionsInvalidated: true}
		// Preserve the original success form without password values. Its old
		// SID is now invalid and its CSRF was consumed before DML; no new SID,
		// form token, or password cookie is issued for a second authorization.
	} else if kind == "details" {
		progress.Stage = "fresh form read"
		fresh, err := s.Store.ReadNativeMemberProfile(ctx, page.envelope.Identity.Member)
		if err != nil {
			return out, err
		}
		values, err := nativeMemberProfileValues(fresh)
		if err != nil {
			return out, err
		}
		newToken, err := nativeMemberProfileCSRF(session, page, path)
		if err != nil {
			return out, err
		}
		out.details.Form.Values, out.details.Form.HiddenFields = values, nativeMemberProfileHidden(page.context, newToken, "gomod")
		out.details.Outcome = frontend.MemberProfileUpdated
		out.details.Receipt = &frontend.MemberProfileUpdateReceipt{UserID: identity.UserID, Committed: true, ReadBackVerified: true}
	} else if kind == "signature" {
		progress.Stage = "fresh signature form read"
		fresh, err := s.Store.ReadNativeMemberProfile(ctx, page.envelope.Identity.Member)
		if err != nil {
			return out, err
		}
		remark, err := fresh.Value("remark")
		if err != nil {
			return out, err
		}
		newToken, err := nativeMemberProfileCSRF(session, page, path)
		if err != nil {
			return out, err
		}
		out.editor.Form.Signature.Remark, out.editor.Form.HiddenFields = remark.String, nativeMemberProfileHidden(page.context, newToken, "gomod")
		out.editor.Outcome, out.editor.Feedback = frontend.MemberEditorUpdated, frontend.MemberProfileEditorFeedback{}
		out.editor.Receipt = &frontend.MemberProfileEditorReceipt{Kind: frontend.MemberEditorSignature, UserID: identity.UserID, Committed: true, ReadBackVerified: true}
	} else {
		progress.Stage = "fresh nickname or avatar read"
		fresh, err := s.Store.ReadNativeMemberProfile(ctx, page.envelope.Identity.Member)
		if err != nil {
			return out, err
		}
		newToken, err := nativeMemberProfileCSRF(session, page, path)
		if err != nil {
			return out, err
		}
		fields := nativeMemberProfileHidden(page.context, newToken, "gomod")
		if kind == "nickname" {
			nickname, err := fresh.Value("nickname")
			if err != nil {
				return out, err
			}
			out.editor.Form.Nickname.Nickname = nickname.String
			fields = append(fields, frontend.NativeHiddenField{Name: "backurl", Value: out.editor.Form.Nickname.BackURL})
		} else {
			avatar, err := nativeMemberProfileAvatarForm(s.HTTPStart, page, values, fresh)
			if err != nil {
				return out, err
			}
			out.editor.Form.Avatar = avatar
			fields = append(fields, frontend.NativeHiddenField{Name: "sysimg", Value: strconv.Itoa(avatar.SystemIndex)})
		}
		out.editor.Form.HiddenFields = fields
		out.editor.Outcome, out.editor.Feedback = frontend.MemberEditorUpdated, frontend.MemberProfileEditorFeedback{}
		out.editor.Receipt = &frontend.MemberProfileEditorReceipt{Kind: frontend.MemberProfileEditorKind(kind), UserID: identity.UserID, Committed: true, ReadBackVerified: true}
	}
	return out, nil
}

var _ frontend.MemberProfilePageService = NativeMemberProfileService{}
var _ frontend.MemberProfileEditorPageService = NativeMemberProfileService{}
