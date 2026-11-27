package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberSidebarPending = errors.New("native member sidebar presentation is pending")

// This is configuration, not a second presentation DTO. Targets must be the
// existing side-effect-free registered native route capability resolver.
type NativeMemberSidebarSource struct {
	Targets   NativeMyFileTargetSource
	HTTPStart string
	Matching  auth.WAPCultureSteps
}

func nativeMemberSidebarPending(field, reason string) error {
	return fmt.Errorf("%w: %s: %s", ErrNativeMemberSidebarPending, field, reason)
}

// A deliberately narrow verified-source contract, not a general UBB executor.
// Source: complete captured block 313 (20261116). Only inter-node whitespace
// may vary; altered display tokens, labels, order, selectors or code need audit.
const nativeMemberSidebarOriginalBranch = `<div class="xk_userbg">
<div class="xk_user">
<li><a href="/myfile.aspx?siteid=[siteid]">
<div><span class="tx">[ui]18[/ui]</span><span class="name"><p1>[nickname]</p1><p2>[ui]0[/ui] [ui]2[/ui]</p2></span></div></a></li>
<y>[url=/waplogout.aspx?siteid=[siteid]] [/url]</y>
</div>
<div class="xk_usercd">
<li>[url=/bbs/userinfo.aspx?siteid=[siteid]&touserid=[userid]&backurl=wapindex.aspx%3fsiteid%3d[siteid]%26classid%3d[classid]]` + "\u7a7a\u95f4" + `[/url]</li>
<li>[url=/bbs/book_list.aspx?action=search&siteid=[siteid]&classid=0&key=[userid]&type=pub]` + "\u5e16\u5b50" + `[/url]</li>
<li>[url=/rizhi/myrizhi.aspx?siteid=[siteid]&touserid=[userid]&backurl=wapindex.aspx%3fsiteid%3d[siteid]%26classid%3d[classid]]` + "\u5fae\u535a" + `[/url]</li>
<li>[url=/album/myalbum.aspx?siteid=[siteid]&touserid=[userid]&backurl=wapindex.aspx%3fsiteid%3d[siteid]%26classid%3d[classid]]` + "\u76f8\u518c" + `[/url]</li>
<li>[url=/bbs/messagelist.aspx?siteid=[siteid]&classid=[classid]&types=0&backurl=wapindex.aspx%3fsiteid%3d[siteid]%26classid%3d[classid]]` + "\u4fe1\u7bb1" + `[/url]</li>
</div>
</div>`

func nativeMemberSidebarHasSource(down string) (bool, error) {
	if len(down) > nativeLayoutMaxSource || !utf8.ValidString(down) {
		return false, nativeMemberSidebarPending("Source", "invalid selected Down source")
	}
	open, close := strings.Count(down, "[logins]"), strings.Count(down, "[/logins]")
	if open == 0 && close == 0 {
		return false, nil
	}
	if open != 1 || close != 1 {
		return false, nativeMemberSidebarPending("Source", "missing or ambiguous member wrapper")
	}
	_, tail, _ := strings.Cut(down, "[logins]")
	branch, _, found := strings.Cut(tail, "[/logins]")
	if !found || strings.Join(strings.Fields(branch), " ") != strings.Join(strings.Fields(nativeMemberSidebarOriginalBranch), " ") {
		return false, nativeMemberSidebarPending("Source", "selected member branch differs from audited original 313")
	}
	return true, nil
}

// Called ONLY after common admission and confirmed Navigation, before the final
// PageContext clone. No profile read, authentication, clock read, Visit, expiry
// downgrade, MyFile lifecycle or bank operation is available to this producer.
func (s NativeMemberSidebarSource) ReadNativeMemberSidebar(ctx context.Context, page nativeMemberResolvedPage) (*frontend.NativeHeaderMemberPresentation, error) {
	if ctx == nil {
		return nil, ErrNativeMemberPageSource
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if page.access != NativeMemberLoginAllowed {
		return nil, nil
	}
	member, nav := page.envelope.Identity.Member, page.context.Navigation
	if page.user == nil && member == nil && (nav == nil || nav.State == frontend.NativeAccountGuest) {
		return nil, nil
	}
	if page.user == nil || member == nil || page.envelope.Identity.Outcome != auth.NativeMemberIdentityConfirmed || nav == nil || nav.State != frontend.NativeAccountMember {
		return nil, ErrNativeMemberPageSource
	}
	if err := frontend.ValidatePageContextNavigation(page.context); err != nil {
		return nil, err
	}
	siteID, siteErr := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.context.SiteID))
	classID, classErr := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.context.ClassID))
	principal := member.Record()
	sid1, _, _ := strings.Cut(page.context.SID, "-")
	if siteErr != nil || classErr != nil || siteID <= 0 || classID < 0 || page.envelope.Site == nil ||
		page.envelope.Site.SiteID != siteID || page.user.SiteID != siteID || principal.SiteID != siteID ||
		page.user.UserID <= 0 || page.user.UserID != principal.UserID || page.user.LockUser == 1 ||
		page.user.Password != principal.Password.String() || page.user.ManagerLevel != principal.ManagerLevel.String() ||
		page.user.SIDTimeOut != principal.SIDTimeOut.String() || sid1 != member.SID1().String() ||
		page.class != nil && (page.class.UserID != siteID || page.class.ClassID != classID) {
		return nil, ErrNativeMemberPageSource
	}
	present, err := nativeMemberSidebarHasSource(page.chrome.DownSource)
	if err != nil || !present {
		return nil, err
	}
	if page.context.Header == nil || !nativeMyFileResourcePrefix(s.HTTPStart) || s.Matching.IndexOf == nil || s.Matching.StartsWith == nil {
		return nil, nativeMemberSidebarPending("Dependencies", "selected Header, original culture and resource prefix are required")
	}
	// Work only with immutable scalar copies from the admitted request snapshot.
	user := *page.user
	userText := member.PasswordIdentity().UserIDText
	// getUserInfo assigns headimg through DataRow.ToString, including "". Keep
	// that exact nonnull value; an empty string is not guessed to be a null UI18
	// result, nor replaced with MyFile's unrelated default 64.gif.
	ui := &auth.WAPWMLContext{UserID: userText, HTTPStart: legacy.TextFromString(s.HTTPStart),
		User: &auth.WAPUserModel{Sex: user.Sex, HeadImg: legacy.TextFromString(user.HeadImg)}}
	avatarMarkup, err := auth.WAPLayoutUIValue(legacy.TextFromString("18"), ui, s.Matching)
	if err != nil {
		return nil, err
	}
	var avatar *frontend.MyFileDisplayImage
	if len(avatarMarkup) != 0 {
		avatar, err = nativeMemberSidebarGeneratedImage(avatarMarkup.String(), "Avatar")
		if err != nil {
			return nil, err
		}
	}
	ui0, err := auth.WAPLayoutUIValue(legacy.TextFromString("0"), ui, s.Matching)
	if err != nil {
		return nil, err
	}
	ui2, err := auth.WAPLayoutUIValue(legacy.TextFromString("2"), ui, s.Matching)
	if err != nil {
		return nil, err
	}
	nickname, nicknameColor, err := s.nickname(page, user)
	if err != nil {
		return nil, err
	}
	value := &frontend.NativeHeaderMemberPresentation{Avatar: avatar, Nickname: nickname, NicknameColor: nicknameColor,
		UI0: &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Text: ui0.String()}}},
		UI2: &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Text: ui2.String()}}}}
	keys := []string{"space", "posts", "weibo", "album", "mail"}
	labels := []string{"\u7a7a\u95f4", "\u5e16\u5b50", "\u5fae\u535a", "\u76f8\u518c", "\u4fe1\u7bb1"}
	back := frontend.HomepagePath + "?" + url.Values{"siteid": {page.context.SiteID}, "classid": {page.context.ClassID}}.Encode()
	for i, key := range keys {
		params := url.Values{"siteid": {page.context.SiteID}}
		switch key {
		case "space", "weibo", "album":
			params.Set("touserid", userText.String())
			params.Set("backurl", back)
		case "posts":
			params.Set("action", "search")
			params.Set("classid", "0")
			params.Set("key", userText.String())
			params.Set("type", "pub")
		case "mail":
			params.Set("classid", page.context.ClassID)
			params.Set("types", "0")
			params.Set("backurl", back)
		}
		link := frontend.MyFileLink{Key: key, Label: labels[i]}
		if nativeMemberLoginMissing(s.Targets) {
			link.PendingReason = "\u6b64\u529f\u80fd\u7684\u539f\u751f HTML \u9875\u9762\u5c1a\u672a\u63a5\u5165"
		} else {
			request := NativeMyFileTargetRequest{Key: key, SiteID: siteID, UserID: user.UserID,
				UserIDText: userText.String(), ClassID: page.context.ClassID, Parameters: nativeMemberSidebarValuesCopy(params)}
			target, err := s.Targets.ResolveNativeMyFileTarget(ctx, request)
			if err != nil {
				return nil, err
			}
			if target.URL == "" {
				if strings.TrimSpace(target.PendingReason) == "" {
					return nil, nativeMemberSidebarPending(key, "registered target resolver returned no target or reason")
				}
				link.PendingReason = target.PendingReason
			} else {
				if target.PendingReason != "" {
					return nil, ErrNativeMemberPageSource
				}
				if err := nativeMemberSidebarResolvedTarget(target.URL, params, page.context.SID); err != nil {
					return nil, err
				}
				link.URL = target.URL
			}
		}
		value.QuickLinks = append(value.QuickLinks, link)
	}
	if err := frontend.ValidateNativeHeaderMemberPresentation(value); err != nil {
		return nil, err
	}
	return frontend.CloneNativeHeaderMemberPresentation(value), nil
}

func nativeMemberSidebarValuesCopy(values url.Values) url.Values {
	copy := make(url.Values, len(values))
	for key, items := range values {
		copy[key] = append([]string(nil), items...)
	}
	return copy
}

// The resolver proves registration; this gate separately preserves the exact
// admitted actor/site/class/return selectors, including any optional current SID.
func nativeMemberSidebarResolvedTarget(value string, expected url.Values, sid string) error {
	if _, err := frontend.NativePageURL(value); err != nil {
		return err
	}
	u, err := url.Parse(value)
	if err != nil || u.Fragment != "" {
		return ErrNativeMemberPageSource
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return err
	}
	for key, items := range query {
		if key == "sid" {
			if len(items) != 1 || items[0] == "" || items[0] != sid {
				return ErrNativeMemberPageSource
			}
			continue
		}
		want, ok := expected[key]
		if !ok || len(items) != 1 || len(want) != 1 || items[0] != want[0] {
			return ErrNativeMemberPageSource
		}
	}
	for key, want := range expected {
		items := query[key]
		if len(items) != 1 || len(want) != 1 || items[0] != want[0] {
			return ErrNativeMemberPageSource
		}
	}
	return nil
}

// Parse only the original helper's single generated image, never account HTML.
func nativeMemberSidebarGeneratedImage(markup, field string) (*frontend.MyFileDisplayImage, error) {
	nodes, err := nativeHeaderParseSource(markup)
	if err != nil || len(nodes) != 1 || nodes[0].Type != html.ElementNode || nodes[0].Data != "img" ||
		len(nodes[0].Attr) != 2 || nativeHeaderRepeatedAttribute(nodes[0], "src") || nativeHeaderRepeatedAttribute(nodes[0], "alt") {
		return nil, nativeMemberSidebarPending(field, "original image cannot be projected as one typed resource")
	}
	for _, attribute := range nodes[0].Attr {
		if attribute.Namespace != "" || attribute.Key != "src" && attribute.Key != "alt" {
			return nil, nativeMemberSidebarPending(field, "unrepresentable original image attributes")
		}
	}
	return nativeMyFileDisplayImage(nativeLayoutAttribute(nodes[0], "src"), nativeLayoutAttribute(nodes[0], "alt"), field)
}

func (s NativeMemberSidebarSource) nickname(page nativeMemberResolvedPage, user auth.UserInfo) (*frontend.MyFileDisplayContent, string, error) {
	end, err := legacy.CLRBusinessDateTime(user.EndTime, 2)
	if err != nil {
		return nil, "", err
	}
	// The original takes the second '#' segment, then its first '_' segment.
	// Version matching is literal: "01" is not version "1". Keep the original
	// hex spelling; unsupported raw color syntax stays explicit pending.
	segments := strings.SplitN(user.IDName+"#", "#", 3)
	color := strings.SplitN(segments[1], "_", 2)[0]
	if page.display.Ver.String() == "1" {
		color = ""
	}
	if color != "" {
		if len(color) != 3 && len(color) != 6 {
			return nil, "", nativeMemberSidebarPending("Nickname.Color", "original color is not a supported typed 3/6-digit hex value")
		}
		for _, digit := range color {
			if !(digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f' || digit >= 'A' && digit <= 'F') {
				return nil, "", nativeMemberSidebarPending("Nickname.Color", "original color is not a supported typed 3/6-digit hex value")
			}
		}
	}
	// A sentinel prevents raw profile nickname data from becoming executable HTML.
	// Actual nickname remains an escaped typed text part; only original helper-
	// generated badge markup is admitted through the strict single-image adapter.
	const marker = "__NATIVE_MEMBER_SIDEBAR_NICKNAME__"
	generated, err := auth.RenderWAPLayoutNickname(legacy.TextFromString(user.IDName), legacy.TextFromString(marker),
		legacy.TextFromString(page.context.Lang), page.display.Ver, end, auth.WAPLayoutNicknameSteps{
			Lower: legacy.CLRLowerZhCN, IndexOf: s.Matching.IndexOf, GetLang: auth.GetWAPLang,
			FormatDays: legacy.FormatCLRMembershipDoubleZhCN,
			Now: func() (legacy.CLRDateTimeValue, error) {
				if page.envelope.RequestTime.IsZero() {
					return legacy.CLRDateTimeValue{}, nativeMemberSidebarPending("Nickname", "request-scoped original date is absent")
				}
				return legacy.CLRBusinessDateTime(page.envelope.RequestTime, 2)
			},
		})
	if err != nil {
		return nil, "", err
	}
	tail := marker
	if color != "" {
		tail = `<font color="#` + color + `">` + marker + `</font>`
	}
	if !strings.HasSuffix(generated.String(), tail) {
		return nil, "", nativeMemberSidebarPending("Nickname", "original generated nickname differs from the audited typed text/color wrapper")
	}
	prefix := strings.TrimSuffix(generated.String(), tail)
	content := &frontend.MyFileDisplayContent{}
	if prefix != "" {
		if !strings.HasSuffix(prefix, " ") {
			return nil, "", nativeMemberSidebarPending("Nickname", "unrecognized original nickname prefix")
		}
		image, err := nativeMemberSidebarGeneratedImage(strings.TrimSuffix(prefix, " "), "Nickname.Badge")
		if err != nil {
			return nil, "", err
		}
		content.Parts = append(content.Parts, frontend.MyFileDisplayPart{Image: image}, frontend.MyFileDisplayPart{Text: " " + user.Nickname})
	} else {
		content.Parts = append(content.Parts, frontend.MyFileDisplayPart{Text: user.Nickname})
	}
	return content, color, nil
}
