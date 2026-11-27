package httpapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

var ErrNativeAdminUserEditorRoutes = errors.New("native user editor route dependency is unavailable")
var ErrNativeAdminUserEditorRoutesDenied = errors.New("native user editor route admission denied")
var ErrNativeAdminUserEditorRoutesUpload = errors.New("native identity icon upload continuation is not bound")
var ErrNativeAdminUserRenameScope = errors.New("original Rename00 deployment/owner/site scope is not eligible")

type NativeAdminUserEditorOperation string

const (
	NativeAdminUserRenameSelf     NativeAdminUserEditorOperation = "RENAME_SELF"
	NativeAdminUserIdentityList   NativeAdminUserEditorOperation = "IDENTITY_LIST"
	NativeAdminUserIdentityModify NativeAdminUserEditorOperation = "IDENTITY_MODIFY"
	NativeAdminUserIdentityDelete NativeAdminUserEditorOperation = "IDENTITY_DELETE"
)

// This is a backend protocol, not a new frontend PageService ABI or renderer.
// A future typed frontend must parse its real request before calling Execute.
type NativeAdminUserEditorRouteRequest struct {
	Operation NativeAdminUserEditorOperation
	Values    legacy.RequestValues
	Files     []*multipart.FileHeader
	IconFiles []auth.NativeAlbumUploadFile
}

type NativeAdminUserEditorRoutePage struct {
	Site                          *auth.SiteInfo
	User                          *auth.UserInfo
	Identity                      *auth.NativeMemberIdentity
	Access                        NativeMemberLoginAccess
	Filter                        legacy.NativeMemberInputFilter
	SiteIDText, DeploymentVersion string
	ClassIDText                   string
	SetCookies                    []string
}

type NativeAdminUserEditorRouteSource interface {
	PrepareNativeAdminUserEditorRoute(context.Context, *http.Request, legacy.RequestValues, *ASPNETSession) (NativeAdminUserEditorRoutePage, error)
}

type NativeAdminUserEditorRouteStore interface {
	ListNativeAdminIdentityTypes(context.Context, int64) ([]*auth.WAPSmallTypeModel, error)
	NativeAdminIdentityInfo(context.Context, int64) (*auth.WAPSmallTypeModel, error)
	NativeAdminIdentityType(context.Context, int64) (*auth.WAPSmallTypeModel, error)
	AddNativeAdminIdentityType(context.Context, *auth.WAPSmallTypeModel) (int32, error)
	UpdateNativeAdminIdentityType(context.Context, *auth.WAPSmallTypeModel) error
	DeleteNativeAdminIdentityType(context.Context, int64, int64) error
}

type NativeAdminUserEditorRouteResult struct {
	SiteID, UserID, CSRF string
	INFO                 string
	Fields               map[string]string
	Types                []*auth.WAPSmallTypeModel
	Content              string
	SetCookies           []string
	PasswordGate         auth.NativeMemberPasswordGateResult
	Ended                bool
	WriteStarted         bool
	Rename               repository.NativeAdminOwnerRenameResult
	IconUpload           auth.NativeIdentityIconUploadResult
}

type NativeAdminUserEditorRouteError struct {
	Stage          string
	RetryForbidden bool
	Cause          error
}

func (e *NativeAdminUserEditorRouteError) Error() string {
	return "native user editor route failed at " + e.Stage
}
func (e *NativeAdminUserEditorRouteError) Unwrap() error { return e.Cause }

type NativeAdminUserEditorRoutesBusiness struct {
	Pages      NativeAdminUserEditorRouteSource
	Store      NativeAdminUserEditorRouteStore
	Gate       auth.NativeMemberPasswordGate
	IconUpload *auth.NativeIdentityIconUploadSteps
}

var _ NativeAdminUserEditorRouteSource = NativeMemberPages{}
var _ NativeAdminUserEditorRouteStore = repository.NativeAdminUserEditorRoutesRepository{}

func (s NativeMemberPages) PrepareNativeAdminUserEditorRoute(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession) (NativeAdminUserEditorRoutePage, error) {
	if r == nil || r.URL == nil || session == nil {
		return NativeAdminUserEditorRoutePage{}, ErrNativeAdminUserEditorRoutes
	}
	p, err := s.resolve(ctx, r, values, session, NativeMemberLayoutView)
	if err != nil {
		return NativeAdminUserEditorRoutePage{}, err
	}
	page := NativeAdminUserEditorRoutePage{Site: p.envelope.Site, User: p.user, Access: p.access, Filter: p.filter,
		SiteIDText: p.context.SiteID, ClassIDText: p.context.ClassID, DeploymentVersion: p.envelope.Deployment.Version, SetCookies: slices.Clone(p.cookies)}
	if p.access == NativeMemberLoginAllowed {
		page.Identity = p.envelope.Identity.Member
	}
	return page, nil
}

func nativeAdminUserEditorRouteToken(session *ASPNETSession, operation NativeAdminUserEditorOperation) (string, error) {
	key := "NativeAdminUserEditorRoute:CSRF:" + string(operation)
	if value, ok := session.GetString(key); ok && len(value) == 64 {
		return value, nil
	}
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	value := hex.EncodeToString(bytes[:])
	if !session.SetString(key, value) {
		return "", ErrNativeAdminUserEditorRoutes
	}
	return value, nil
}

func nativeAdminUserEditorRouteScalarInput(values legacy.RequestValues) error {
	for _, group := range []legacy.Values{values.Query, values.Form} {
		seen := map[string]bool{}
		for _, field := range group {
			name := strings.ToLower(field.Name.String())
			// New routes carry native identity in cookies, not SID/target controls.
			if seen[name] || name == "sid" || name == "userid" || name == "managerlvl" || name == "systype" && field.Value.String() != "card" {
				return ErrNativeAdminUserEditorRoutesDenied
			}
			seen[name] = true
		}
	}
	return nil
}

// Execute requires a live InProc session opened by the actual frontend owner.
// It never registers a guessed path or supplies URL callbacks to unblock Editor.
func (s NativeAdminUserEditorRoutesBusiness) Execute(ctx context.Context, r *http.Request, request NativeAdminUserEditorRouteRequest, session *ASPNETSession) (result NativeAdminUserEditorRouteResult, err error) {
	writeStarted := false
	defer func() {
		result.WriteStarted = writeStarted
		if err != nil && writeStarted {
			var failure *NativeAdminUserEditorRouteError
			if !errors.As(err, &failure) {
				err = &NativeAdminUserEditorRouteError{Stage: "post-write continuation", RetryForbidden: true, Cause: err}
			}
		}
	}()
	if ctx == nil || r == nil || r.URL == nil || session == nil || nativeMemberLoginMissing(s.Pages) || nativeMemberLoginMissing(s.Store) ||
		r.Method != http.MethodGet && r.Method != http.MethodPost {
		return result, ErrNativeAdminUserEditorRoutes
	}
	switch request.Operation {
	case NativeAdminUserRenameSelf, NativeAdminUserIdentityList, NativeAdminUserIdentityModify, NativeAdminUserIdentityDelete:
	default:
		return result, ErrNativeAdminUserEditorRoutes
	}
	if err := nativeAdminUserEditorRouteScalarInput(request.Values); err != nil {
		return result, err
	}
	defer session.LockRequest()()
	page, err := s.Pages.PrepareNativeAdminUserEditorRoute(ctx, r, request.Values, session)
	if err != nil {
		return result, err
	}
	siteID, err := strconv.ParseInt(page.SiteIDText, 10, 64)
	if err != nil || siteID <= 0 || page.Site == nil || page.Site.UserID != siteID {
		return result, ErrNativeAdminUserEditorRoutes
	}
	result.SiteID, result.SetCookies = page.SiteIDText, slices.Clone(page.SetCookies)
	if page.Access != NativeMemberLoginAllowed || page.Identity == nil || page.User == nil {
		return result, ErrNativeAdminUserEditorRoutesDenied
	}
	identity := page.Identity.Record()
	role := identity.ManagerLevel.String()
	if identity.SiteID != siteID || page.User.SiteID != siteID || page.User.UserID != identity.UserID || page.User.LockUser == 1 ||
		page.User.ManagerLevel != role || role != "00" && role != "01" || request.Operation == NativeAdminUserRenameSelf && role != "00" {
		return result, ErrNativeAdminUserEditorRoutesDenied
	}
	result.UserID = strconv.FormatInt(identity.UserID, 10)
	if request.Operation != NativeAdminUserRenameSelf {
		result.CSRF, err = nativeAdminUserEditorRouteToken(session, request.Operation)
		if err != nil {
			return result, err
		}
		if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(request.Values.Form.Get("csrf").String()), []byte(result.CSRF)) != 1 {
			return result, ErrNativeAdminUserEditorRoutesDenied
		}
	}
	password, err := legacy.NativeMemberRequestValue(request.Values, "needpassword", page.Filter)
	if err != nil {
		return result, err
	}
	gateInput := auth.NativeMemberPasswordGateInput{Identity: page.Identity.PasswordIdentity(), Submitted: password}
	passwordCookieName := "GET" + gateInput.Identity.UserIDText.String()
	count := 0
	for _, cookie := range r.Cookies() {
		if cookie.Name == passwordCookieName {
			count++
			gateInput.Cookie = &auth.NativeMemberPasswordCookie{Name: cookie.Name, Value: legacy.TextFromString(cookie.Value)}
		}
	}
	if count > 1 {
		return result, ErrNativeAdminUserEditorRoutesDenied
	}
	result.PasswordGate, err = s.Gate.Evaluate(gateInput)
	if err != nil {
		return result, err
	}
	if result.PasswordGate.Outcome != auth.NativeMemberPasswordGranted && result.PasswordGate.Outcome != auth.NativeMemberPasswordBypassed {
		return result, nil
	}
	if write := result.PasswordGate.CookieWrite; write != nil {
		result.SetCookies = append(result.SetCookies, (legacy.SIDCookie{Name: write.Name, Value: write.Value.String(), Expires: &write.Expires}).Header())
	}
	if err := nativeMemberLoginCookies(result.SetCookies); err != nil {
		return result, err
	}
	if request.Operation == NativeAdminUserRenameSelf && (page.DeploymentVersion == "0" || page.DeploymentVersion == "1" ||
		page.SiteIDText != "1000" || gateInput.Identity.UserIDText.String() != page.SiteIDText) {
		return result, ErrNativeAdminUserRenameScope
	}
	if request.Operation == NativeAdminUserRenameSelf {
		result.CSRF, err = nativeAdminUserEditorRouteToken(session, request.Operation)
		if err != nil {
			return result, err
		}
		if r.Method == http.MethodPost && subtle.ConstantTimeCompare([]byte(request.Values.Form.Get("csrf").String()), []byte(result.CSRF)) != 1 {
			return result, ErrNativeAdminUserEditorRoutesDenied
		}
	}
	get := func(name string) (string, error) {
		v, err := legacy.NativeMemberRequestValue(request.Values, name, page.Filter)
		return v.String(), err
	}
	action, err := get("action")
	if err != nil {
		return result, err
	}
	result.Fields = map[string]string{}
	if request.Operation == NativeAdminUserRenameSelf {
		result.Fields["par0"] = page.User.Username
		if action != "gomod" {
			return result, nil
		}
		if r.Method != http.MethodPost {
			return result, ErrNativeAdminUserEditorRoutesDenied
		}
		value, err := get("par0")
		if err != nil {
			return result, err
		}
		result.Fields["par0"] = value
		rename, ok := s.Store.(interface {
			RenameNativeAdminOwner(context.Context, repository.NativeAdminOwnerRenameInput) (repository.NativeAdminOwnerRenameResult, error)
		})
		if !ok {
			return result, ErrNativeAdminUserRenameScope
		}
		result.Rename, err = rename.RenameNativeAdminOwner(ctx, repository.NativeAdminOwnerRenameInput{SiteID: siteID, UserID: identity.UserID,
			DeploymentVersion: page.DeploymentVersion, Role: role, OldUsername: page.User.Username, NewUsername: value})
		writeStarted = result.Rename.Attempted
		if err == nil && (!result.Rename.Complete || result.Rename.ConfirmedCommands != 2) {
			err = ErrNativeAdminUserEditorRoutes
		}
		if err != nil {
			return result, &NativeAdminUserEditorRouteError{Stage: "rename user/vcount", RetryForbidden: result.Rename.Attempted, Cause: err}
		}
		result.INFO = "OK"
		return result, nil
	}
	if request.Operation == NativeAdminUserIdentityDelete {
		if action == "godelall" {
			// The original godelall is an INFO-only branch, not DELETE-all.
			result.INFO = "OK"
			return result, nil
		}
		if action != "godel" {
			return result, nil
		}
		if r.Method != http.MethodPost {
			return result, ErrNativeAdminUserEditorRoutesDenied
		}
		idText := request.Values.Query.Get("id")
		numeric, err := legacy.CLRIsNumericZhCN(idText)
		if err != nil {
			return result, err
		}
		if !numeric {
			idText = legacy.TextFromString("0")
		}
		id, err := legacy.ParseCLRInt64ZhCN(idText)
		if err != nil {
			return result, err
		}
		writeStarted = true
		if err := s.Store.DeleteNativeAdminIdentityType(ctx, siteID, id); err != nil {
			return result, &NativeAdminUserEditorRouteError{Stage: "identity delete", RetryForbidden: true, Cause: err}
		}
		result.INFO = "OK"
		return result, nil
	}
	var model *auth.WAPSmallTypeModel
	if request.Operation == NativeAdminUserIdentityModify {
		idText, err := get("id")
		if err != nil {
			return result, err
		}
		id, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(idText))
		if err != nil {
			return result, err
		}
		model, err = s.Store.NativeAdminIdentityType(ctx, id)
		if err != nil || model == nil {
			return result, errors.Join(ErrNativeAdminUserEditorRoutes, err)
		}
		if model.SiteID != siteID {
			result.Ended = true
			return result, nil
		}
		copy := *model
		copy.SubclassName, copy.SysType = slices.Clone(model.SubclassName), slices.Clone(model.SysType)
		model = &copy
		result.Fields["id"] = strconv.FormatInt(model.ID, 10)
		parts := strings.Split(model.SubclassName.String()+"__", "_")
		nameColor := strings.Split(parts[0]+"#", "#")
		result.Fields["subjectname"], result.Fields["color"] = nameColor[0], nameColor[1]
		result.Fields["addpercent"], result.Fields["addpercent_exp"] = parts[1], parts[2]
		result.Fields["ordernum"] = strconv.FormatInt(model.Rank, 10)
		if action != "gomod" {
			return result, nil
		}
	}
	if action == "goadd" || request.Operation == NativeAdminUserIdentityModify && action == "gomod" {
		if r.Method != http.MethodPost {
			return result, ErrNativeAdminUserEditorRoutesDenied
		}
		for _, name := range []string{"subjectname", "color", "ordernum", "addpercent", "addpercent_exp"} {
			value, err := get(name)
			if err != nil {
				return result, err
			}
			result.Fields[name] = strings.NewReplacer("#", "\uff03", "_", "\uff3f").Replace(value)
		}
		files := request.IconFiles
		if len(request.Files) != 0 {
			if len(files) != 0 {
				return result, ErrNativeAdminUserEditorRoutesDenied
			}
			for _, header := range request.Files {
				if header == nil {
					return result, ErrNativeAdminUserEditorRoutesDenied
				}
				file := header
				files = append(files, auth.NativeAlbumUploadFile{Name: legacy.TextFromString(file.Filename), Length: file.Size,
					Reader: func() (io.Reader, error) { return file.Open() }})
			}
		}
		if s.IconUpload == nil {
			for _, file := range files {
				if len(file.Name) != 0 {
					return result, ErrNativeAdminUserEditorRoutesUpload
				}
			}
		} else {
			classID := int64(0)
			if page.ClassIDText != "" {
				classID, err = strconv.ParseInt(page.ClassIDText, 10, 64)
				if err != nil || classID < 0 {
					return result, ErrNativeAdminUserEditorRoutes
				}
			}
			result.IconUpload, err = auth.UploadNativeIdentityIcons(ctx, auth.NativeIdentityIconUploadInput{
				Scope: auth.NativeAlbumScope{SiteID: siteID, ActorID: identity.UserID, ClassID: classID}, Site: page.Site,
				SubjectName: legacy.TextFromString(result.Fields["subjectname"]), Files: files}, *s.IconUpload)
			writeStarted = result.IconUpload.Attempted
			if err != nil {
				return result, err
			}
			result.Fields["subjectname"] = result.IconUpload.SubjectName.String()
			if result.IconUpload.INFO != "" {
				result.INFO = result.IconUpload.INFO
			}
			if result.IconUpload.Aborted {
				return result, nil
			}
		}
		numeric, err := legacy.CLRIsNumericZhCN(legacy.TextFromString(result.Fields["ordernum"]))
		if err != nil {
			return result, err
		}
		if model == nil {
			model = &auth.WAPSmallTypeModel{SiteID: siteID, Maker: identity.UserID, SysType: legacy.TextFromString("card")}
			if !numeric {
				result.Fields["ordernum"] = "0"
			}
		}
		if numeric || request.Operation == NativeAdminUserIdentityList {
			model.Rank, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(result.Fields["ordernum"]))
			if err != nil {
				return result, err
			}
		}
		if len(legacy.TextFromString(result.Fields["subjectname"]).Trim()) == 0 {
			result.INFO = "NULL"
		} else {
			model.SubclassName = legacy.TextFromString(result.Fields["subjectname"] + "#" + result.Fields["color"] + "_" + result.Fields["addpercent"] + "_" + result.Fields["addpercent_exp"])
			writeStarted = true
			if request.Operation == NativeAdminUserIdentityModify {
				err = s.Store.UpdateNativeAdminIdentityType(ctx, model)
				result.INFO = "MODOK"
			} else {
				_, err = s.Store.AddNativeAdminIdentityType(ctx, model)
				result.INFO = "ADDOK"
			}
			if err != nil {
				result.INFO = ""
				return result, &NativeAdminUserEditorRouteError{Stage: "identity add/update", RetryForbidden: true, Cause: err}
			}
		}
		if request.Operation == NativeAdminUserIdentityModify {
			return result, nil
		}
	} else if action == "goaddinfo" {
		if r.Method != http.MethodPost {
			return result, ErrNativeAdminUserEditorRoutesDenied
		}
		content, err := get("content")
		if err != nil {
			return result, err
		}
		model, err := s.Store.NativeAdminIdentityInfo(ctx, siteID)
		if err != nil {
			return result, err
		}
		if model == nil {
			model = &auth.WAPSmallTypeModel{SiteID: siteID, Maker: identity.UserID, Rank: 0, SysType: legacy.TextFromString("card_info")}
			model.SubclassName = legacy.TextFromString(content)
			writeStarted = true
			_, err = s.Store.AddNativeAdminIdentityType(ctx, model)
		} else {
			copy := *model
			copy.SubclassName = legacy.TextFromString(content)
			writeStarted = true
			err = s.Store.UpdateNativeAdminIdentityType(ctx, &copy)
		}
		if err != nil {
			return result, &NativeAdminUserEditorRouteError{Stage: "identity info add/update", RetryForbidden: true, Cause: err}
		}
		result.INFO = "ADDOK"
	}
	result.Types, err = s.Store.ListNativeAdminIdentityTypes(ctx, siteID)
	if err != nil {
		return result, err
	}
	info, err := s.Store.NativeAdminIdentityInfo(ctx, siteID)
	if err == nil && info != nil {
		result.Content = info.SubclassName.String()
	}
	return result, err
}
