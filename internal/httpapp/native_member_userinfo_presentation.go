package httpapp

import (
	"bytes"
	"context"
	"errors"
	stdhtml "html"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeMemberUserInfoPendingSlot struct{ Key, Reason string }
type NativeMemberUserInfoPresentation struct {
	Data                                       frontend.MemberUserInfoData
	SourceSelf                                 bool
	SuppressNilGuestbookPlaceholder            bool
	ViewerUserIDText, TargetUserIDText         string
	IdentityContent, LevelContent, RankContent frontend.BookViewContent
	PendingSlots                               []NativeMemberUserInfoPendingSlot
}
type NativeMemberUserInfoGuestbookProvider interface {
	NativeMemberUserInfoGuestbookForm(context.Context, NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoGuestbookForm, error)
}

// Routes are supplied by the main composition from actual mounted native
// registrars, never inferred from an ASPX path or fabricated by this producer.
type NativeMemberUserInfoPresenter struct {
	Routes    map[string]bool
	Matching  auth.WAPCultureSteps
	Guestbook NativeMemberUserInfoGuestbookProvider
}

var _ NativeMemberUserInfoPresentationProvider = NativeMemberUserInfoPresenter{}

func (p NativeMemberUserInfoPresenter) link(page frontend.PageContext, key, path string, params map[string]string) frontend.BookListLink {
	if !p.Routes[path] {
		return frontend.BookListLink{Key: key, Label: key, PendingReason: "native registrar is not bound for " + path}
	}
	return nativeProfileViewLink(page, key, path, params, false)
}

// Rewrite source internal anchors before the inert native HTML guard. An
// unmounted source target loses the anchor at the SAME content position and
// records a typed pending slot; it never becomes a fake active .html URL.
func (p NativeMemberUserInfoPresenter) rich(ctx context.Context, input NativeMemberUserInfoPresentationInput, key, source string) (frontend.BookViewContent, []NativeMemberUserInfoPendingSlot, error) {
	if ctx == nil {
		return frontend.BookViewContent{}, nil, repositoryUserInfoPresentationError()
	}
	if err := ctx.Err(); err != nil {
		return frontend.BookViewContent{}, nil, err
	}
	root := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(source), root)
	if err != nil {
		return frontend.BookViewContent{}, nil, err
	}
	var pending []NativeMemberUserInfoPendingSlot
	var admittedLinks []string
	var rewrite func(*html.Node) error
	rewrite = func(node *html.Node) error {
		if node.Type == html.ElementNode && node.Data == "a" {
			for i := range node.Attr {
				if node.Attr[i].Key != "href" {
					continue
				}
				raw := strings.ReplaceAll(node.Attr[i].Val, "&amp;", "&")
				u, e := url.Parse(raw)
				if e != nil {
					return e
				}
				if u.IsAbs() || u.Host != "" {
					continue
				}
				if u.Path == "" || u.Fragment != "" {
					node.Attr = append(node.Attr[:i], node.Attr[i+1:]...)
					break
				}
				if !strings.HasPrefix(u.Path, "/") {
					u.Path = "/" + u.Path
				}
				u.Path = strings.ToLower(u.Path)
				if strings.HasSuffix(u.Path, ".aspx") {
					u.Path = strings.TrimSuffix(u.Path, ".aspx") + ".html"
				}
				if !p.Routes[u.Path] {
					pending = append(pending, NativeMemberUserInfoPendingSlot{key, "native registrar is not bound for " + u.Path})
					node.Attr = append(node.Attr[:i], node.Attr[i+1:]...)
					break
				}
				q, e := url.ParseQuery(u.RawQuery)
				if e != nil {
					return e
				}
				if len(q["siteid"]) > 1 || q.Get("siteid") != "" && q.Get("siteid") != input.Page.SiteID {
					return repositoryUserInfoPresentationError()
				}
				q.Set("siteid", input.Page.SiteID)
				if q.Get("sid") != "" && q.Get("sid") != input.Page.SID {
					return repositoryUserInfoPresentationError()
				}
				q.Del("sid")
				u.RawQuery = q.Encode()
				value, e := frontend.NativePageURL(u.String())
				if e != nil {
					return e
				}
				// The shared forum sanitizer cannot widen its forum-only
				// destination set. Carry this already admitted native URL
				// through its inert-node pass, then restore before the final
				// real frontend content validator.
				admittedLinks = append(admittedLinks, value)
				node.Attr[i].Val = frontend.HomepagePath + "?native_userinfo_rich_link=" + strconv.Itoa(len(admittedLinks)-1)
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if err := rewrite(child); err != nil {
				return err
			}
		}
		return nil
	}
	safe := NativeForumDetailContentProducer{}
	count := 0
	for _, node := range nodes {
		if err := rewrite(node); err != nil {
			return frontend.BookViewContent{}, nil, err
		}
		if err := safe.sanitizeNode(node, root, 0, &count); err != nil {
			return frontend.BookViewContent{}, nil, err
		}
	}
	var restore func(*html.Node)
	restore = func(node *html.Node) {
		for i := range node.Attr {
			if node.Attr[i].Key != "href" {
				continue
			}
			for j, value := range admittedLinks {
				if node.Attr[i].Val == frontend.HomepagePath+"?native_userinfo_rich_link="+strconv.Itoa(j) {
					node.Attr[i].Val = value
					break
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			restore(child)
		}
	}
	restore(root)
	var out bytes.Buffer
	for node := root.FirstChild; node != nil; node = node.NextSibling {
		if err := html.Render(&out, node); err != nil {
			return frontend.BookViewContent{}, nil, err
		}
	}
	result := frontend.BookViewContent{HTML: out.String()}
	if _, err := frontend.RenderBookViewContent(&result); err != nil {
		return frontend.BookViewContent{}, nil, err
	}
	return result, pending, nil
}
func repositoryUserInfoPresentationError() error {
	return errors.New("native UserInfo presentation evidence is incomplete")
}

func (p NativeMemberUserInfoPresenter) guestbookContent(ctx context.Context, in NativeMemberUserInfoPresentationInput, source string) (frontend.BookViewContent, []NativeMemberUserInfoPendingSlot, error) {
	if ctx == nil {
		return frontend.BookViewContent{}, nil, repositoryUserInfoPresentationError()
	}
	if err := ctx.Err(); err != nil {
		return frontend.BookViewContent{}, nil, err
	}
	pending := func(reason string) (frontend.BookViewContent, []NativeMemberUserInfoPendingSlot, error) {
		return frontend.BookViewContent{}, []NativeMemberUserInfoPendingSlot{{Key: "guestbook-content", Reason: reason}}, nil
	}
	if err := nativeForumDetailContentGuard(legacy.TextFromString(source)); err != nil {
		return pending("dynamic/protected ToWML content is not admitted")
	}
	rendered, err := nativeForumContentUBB(source)
	if err != nil {
		return pending("native guestbook UBB transform is not admitted")
	}
	rendered = strings.ReplaceAll(strings.ReplaceAll(rendered, "\r\n", "\n"), "\n", "<br/>")
	content, slots, err := p.rich(ctx, in, "guestbook-content", rendered)
	if err != nil {
		return pending("native guestbook rich-content validator did not admit source markup")
	}
	return content, slots, nil
}

// This is the concrete source-template producer. It never asks a legacy page
// to render, never reloads the cached viewer, and carries rich/literal source
// witnesses separately until the separately owned frontend ABI admits them.
func (p NativeMemberUserInfoPresenter) Produce(ctx context.Context, in NativeMemberUserInfoPresentationInput) (out NativeMemberUserInfoPresentation, err error) {
	if ctx == nil || in.Site == nil || in.Target == nil || in.Now == nil || in.Target.UserID <= 0 || in.Site.SiteID != in.Target.SiteID || !in.Target.LatestProfileFieldsRead || p.Matching.IndexOf == nil || p.Matching.StartsWith == nil {
		return out, repositoryUserInfoPresentationError()
	}
	t := legacy.TextFromString
	targetID := strconv.FormatInt(in.Target.UserID, 10)
	target := targetID
	viewer := "0"
	viewerID := int64(0)
	if in.Viewer != nil {
		viewerID = in.Viewer.UserID
		viewer = strconv.FormatInt(viewerID, 10)
	}
	for _, entry := range []struct {
		raw  legacy.Text
		id   int64
		dest *string
	}{{in.TargetText, in.Target.UserID, &target}, {in.ViewerText, viewerID, &viewer}} {
		if entry.raw == nil {
			continue
		}
		number, e := legacy.ParseCLRInt64ZhCN(entry.raw)
		if e != nil || number != entry.id {
			return out, repositoryUserInfoPresentationError()
		}
		*entry.dest = entry.raw.String()
	}
	out.ViewerUserIDText, out.TargetUserIDText = viewer, target
	out.SourceSelf = in.ViewerText != nil && in.TargetText != nil && slices.Equal(in.ViewerText, in.TargetText)
	data := &out.Data
	data.UserID, data.Nickname, data.Pronoun = targetID, in.Target.Nickname, "TA"
	if out.SourceSelf {
		data.Pronoun = "\u6211"
	} else if in.Target.Sex == 1 {
		data.Pronoun = "\u4ed6"
	} else if in.Target.Sex == 0 {
		data.Pronoun = "\u5979"
	}
	data.Fans, data.Popularity = strconv.FormatInt(in.Summary.Fans, 10), strconv.FormatInt(in.Target.ZoneCount, 10)
	data.BackgroundURL = in.Background.String()
	if out.SourceSelf {
		link := p.link(in.Page, "background", "/background/book_list.html", map[string]string{"classid": in.Page.ClassID})
		data.BackgroundSettings = &link
	}
	data.Follow = p.link(in.Page, "follow", "/bbs/friendlist.html", map[string]string{"action": "addfriend", "friendtype": "0", "touserid": target, "backurl": in.BackURL})
	data.Message = p.link(in.Page, "message", "/bbs/messagelist_add.html", map[string]string{"action": "gomod", "touseridlist": target, "classid": in.Page.ClassID})
	nicknamePath := "/bbs/userinfomore.html"
	nicknameArgs := map[string]string{"touserid": target}
	if out.SourceSelf {
		nicknamePath = "/bbs/modifynick.html"
		nicknameArgs = nil
	}
	data.NicknameAction = p.link(in.Page, "nickname", nicknamePath, nicknameArgs)
	data.Avatar, err = nativeMemberProfileHeadImage("/", in.Target.HeadImg)
	if err != nil {
		return out, err
	}
	data.Signature, err = nativeProfileViewSignature(ctx, in.Target.Remark)
	if err != nil {
		return out, err
	}
	data.StatusImageURL = frontend.MemberUserInfoAssetPath + "miss-off.png"
	if in.Target.Sex == 1 && in.Target.IsOnline == "1" {
		data.StatusImageURL = frontend.MemberUserInfoAssetPath + "mr.png"
	} else if in.Target.Sex == 1 && in.Target.IsOnline == "0" {
		data.StatusImageURL = frontend.MemberUserInfoAssetPath + "mr-off.png"
	} else if in.Target.Sex == 0 && in.Target.IsOnline == "1" {
		data.StatusImageURL = frontend.MemberUserInfoAssetPath + "miss.png"
	}
	for _, s := range []struct {
		key, path string
		count     int64
		args      map[string]string
	}{
		{"posts", "/bbs/book_list.html", in.Target.BBSCount, map[string]string{"action": "search", "classid": "0", "key": target, "type": "pub"}},
		{"replies", "/bbs/book_re_my.html", in.Target.BBSReCount, map[string]string{"action": "class", "classid": "0", "touserid": target}},
		{"photos", "/album/myalbum.html", in.Summary.AlbumCount, map[string]string{"classid": "0", "touserid": target}},
		{"microblogs", "/rizhi/book_list.html", in.Summary.MicroblogCount, map[string]string{"classid": "0", "myfriends": "0", "touserid": target}},
		{"guestbook", "/bbs/userguessbook.html", in.Summary.GuestbookCount, map[string]string{"action": "search", "classid": in.Page.ClassID, "touserid": target}},
	} {
		data.Stats = append(data.Stats, frontend.MemberUserInfoStat{Key: s.key, Count: strconv.FormatInt(s.count, 10), Link: p.link(in.Page, s.key, s.path, s.args)})
	}
	decoration, err := auth.GetWAPProfileOLTimePic(t("/"), t(in.Site.LvlTimeImg), in.Target.LoginTimes, auth.WAPProfileOnlineSteps{})
	if err != nil {
		return out, err
	}
	data.Profile.UserIDDecoration, _, err = p.rich(ctx, in, "online-duration", decoration.String())
	if err != nil {
		return out, err
	}
	parts := strings.Split(in.Site.Version, "|")
	part := func(i int) legacy.Text {
		if i < len(parts) {
			return t(parts[i])
		}
		return legacy.Text{}
	}
	medals, err := auth.NativeMemberProfileMedals(t(in.Target.MoneyName), t("/"), t(in.Page.SiteID), t(targetID), part(47), true, p.Matching)
	if err != nil {
		return out, err
	}
	var slots []NativeMemberUserInfoPendingSlot
	data.Profile.Honour, slots, err = p.rich(ctx, in, "honour", medals.String())
	if err != nil {
		return out, err
	}
	out.PendingSlots = append(out.PendingSlots, slots...)
	admin := in.Viewer != nil && (in.Viewer.ManagerLevel == "00" || in.Viewer.ManagerLevel == "01")
	if admin {
		link := p.link(in.Page, "manage-honour", "/xinzhang/book_view_my.html", map[string]string{"classid": in.Page.ClassID})
		data.Profile.ManageHonour = &link
	}
	data.Profile.Experience, data.Profile.Money = strconv.FormatInt(in.Target.Expr, 10), strconv.FormatInt(in.Target.Money, 10)
	level, err := auth.NativeMemberProfileRank(t(in.Site.LvlNumer), in.Target.Expr, in.Target.Money, part(27), false, p.Matching.IndexOf)
	if err != nil {
		return out, err
	}
	out.LevelContent, slots, err = p.rich(ctx, in, "level", level.String())
	if err != nil {
		return out, err
	}
	out.PendingSlots = append(out.PendingSlots, slots...)
	data.Profile.Level = level.String()
	rank, err := auth.NativeMemberProfileRank(t(in.Site.LvlNumer), in.Target.Expr, in.Target.Money, part(27), true, p.Matching.IndexOf)
	if err != nil {
		return out, err
	}
	out.RankContent, slots, err = p.rich(ctx, in, "rank", rank.String())
	if err != nil {
		return out, err
	}
	out.PendingSlots = append(out.PendingSlots, slots...)
	data.Profile.Rank = p.link(in.Page, "rank", "/bbs/tolvlinfo.html", map[string]string{"backurl": frontend.MemberUserInfoPath + "?siteid=" + in.Page.SiteID + "&touserid=" + viewer})
	data.Profile.Rank.Label = rank.String()
	ownBack := frontend.MemberUserInfoPath + "?siteid=" + in.Page.SiteID + "&touserid=" + target
	data.Profile.Transfer = p.link(in.Page, "transfer", "/bbs/tomoney.html", map[string]string{"backurl": ownBack})
	data.Profile.Bank = p.link(in.Page, "bank", "/bbs/tomybankmoney.html", map[string]string{"backurl": ownBack})
	if admin {
		data.Profile.AdminMoney = &frontend.MemberUserInfoAdminMoneyOperations{Ledger: p.link(in.Page, "ledger", "/bbs/banklist.html", map[string]string{"classid": in.Page.ClassID, "key": target}), RMB: p.link(in.Page, "rmb", "/chinabank_wap/banklist.html", map[string]string{"sid": in.Page.SID})}
	}
	identity, err := auth.GetWAPReferenceUserInfoMoreID(t(in.Target.IDName), t(in.Page.Lang), auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: p.Matching.IndexOf, GetLang: auth.GetWAPLang})
	if err != nil {
		return out, err
	}
	out.IdentityContent, slots, err = p.rich(ctx, in, "identity", identity.String())
	if err != nil {
		return out, err
	}
	out.PendingSlots = append(out.PendingSlots, slots...)
	data.Profile.Identity = p.link(in.Page, "identity", "/bbs/togroupinfo.html", nil)
	data.Profile.Identity.Label = identity.String()
	sex := "\u5973|\u5973|Female"
	if in.Target.Sex == 1 {
		sex = "\u7537|\u7537|Male"
	}
	sexText, err := auth.GetWAPLang(t(sex), t(in.Page.Lang))
	if err != nil {
		return out, err
	}
	data.Profile.SexLabel, data.Profile.Age, data.Profile.Permissions = sexText.String(), strconv.FormatInt(in.Target.Age, 10), in.Permissions.String()
	var managed, clan strings.Builder
	for i, pair := range in.Summary.ManagedClasses {
		link := p.link(in.Page, "managed-class", "/wapindex.html", map[string]string{"classid": pair[0].String()})
		if link.URL == "" {
			managed.WriteString(stdhtml.EscapeString(pair[1].String()))
			out.PendingSlots = append(out.PendingSlots, NativeMemberUserInfoPendingSlot{"managed-class", link.PendingReason})
		} else {
			managed.WriteString(`<a href="` + stdhtml.EscapeString(link.URL) + `">` + stdhtml.EscapeString(pair[1].String()) + `</a>`)
		}
		if (i+1)%2 == 0 {
			managed.WriteString("<br/>")
		} else {
			managed.WriteString(" ")
		}
	}
	if managed.Len() > 0 && !strings.HasSuffix(managed.String(), "<br/>") {
		managed.WriteString("<br/>")
	}
	if managed.Len() > 0 {
		content := frontend.BookViewContent{HTML: managed.String()}
		data.Profile.ManagedClasses = &content
	}
	for _, pair := range in.Clan {
		link := p.link(in.Page, "clan", "/clan/my.html", map[string]string{"classid": "0", "action": "clanInfo", "id": pair[0].String()})
		if link.URL == "" {
			clan.WriteString(stdhtml.EscapeString(pair[1].String()))
			out.PendingSlots = append(out.PendingSlots, NativeMemberUserInfoPendingSlot{"clan", link.PendingReason})
		} else {
			clan.WriteString(`<a href="` + stdhtml.EscapeString(link.URL) + `">` + stdhtml.EscapeString(pair[1].String()) + `</a>`)
		}
		clan.WriteString("<br/>")
	}
	data.Profile.Clan = frontend.BookViewContent{HTML: clan.String()}
	for _, s := range []struct {
		key, path string
		args      map[string]string
	}{
		{"couples", "/yuehui/book_list.html", map[string]string{"key": viewer, "type": "touserid", "action": "search", "classid": in.Page.ClassID}},
		{"friends", "/bbs/friendlist.html", map[string]string{"classid": in.Page.ClassID, "friendtype": "0", "backurl": in.BackURL}},
		{"broadcast", "/guangbo/book_list.html", map[string]string{"classid": "0", "touserid": target}},
		{"profile", "/bbs/userinfomore.html", map[string]string{"touserid": target, "backurl": in.BackURL}},
	} {
		data.Icons = append(data.Icons, frontend.MemberUserInfoIconOperation{Key: s.key, Link: p.link(in.Page, s.key, s.path, s.args)})
	}
	data.ActivitiesMore = p.link(in.Page, "activities-more", "/bbs/book_list_log.html", map[string]string{"action": "my", "classid": "0", "touserid": target})
	data.MicroblogsMore = p.link(in.Page, "microblogs-more", "/rizhi/book_list.html", map[string]string{"classid": "0", "myfriends": "0", "touserid": target})
	data.PhotosMore = p.link(in.Page, "photos-more", "/album/myalbum.html", map[string]string{"classid": "0", "touserid": target})
	data.GuestbookMore = p.link(in.Page, "guestbook-more", "/bbs/userguessbook.html", map[string]string{"action": "search", "classid": in.Page.ClassID, "touserid": target})
	if in.Summary.Logs != nil {
		data.Activities = []frontend.MemberUserInfoActivity{}
	}
	for _, item := range in.Summary.Logs {
		now, e := legacy.CLRBusinessDateTime(in.Now().In(legacy.Shanghai()), 2)
		if e != nil {
			return out, e
		}
		ago, e := auth.WAPReferenceDateText(item.OperTime, now, t(in.Page.Lang), 1)
		if e != nil {
			return out, e
		}
		content, slots, e := p.rich(ctx, in, "activity", item.LogInfo.Replace("[sid]", in.Page.SID).String())
		if e != nil {
			return out, e
		}
		out.PendingSlots = append(out.PendingSlots, slots...)
		data.Activities = append(data.Activities, frontend.MemberUserInfoActivity{TimeAgo: ago.String(), Content: content})
	}
	if in.Summary.Microblogs != nil {
		data.Microblogs = []frontend.BookListLink{}
	}
	for _, item := range in.Summary.Microblogs {
		title := item.Title
		if len(title) > 20 {
			title = title[:20]
		}
		link := p.link(in.Page, "microblog-"+strconv.FormatInt(item.ID, 10), "/rizhi/book_view.html", map[string]string{"classid": strconv.FormatInt(item.ClassID, 10), "id": strconv.FormatInt(item.ID, 10)})
		link.Label = title.String()
		if link.URL == "" {
			out.PendingSlots = append(out.PendingSlots, NativeMemberUserInfoPendingSlot{link.Key, link.PendingReason})
		}
		data.Microblogs = append(data.Microblogs, link)
	}
	if in.Summary.Albums != nil {
		data.Photos = []frontend.MemberUserInfoPhoto{}
	}
	for _, item := range in.Summary.Albums {
		link := p.link(in.Page, "photo-"+strconv.FormatInt(item.ID, 10), "/album/book_view.html", map[string]string{"classid": strconv.FormatInt(item.ClassID, 10), "id": strconv.FormatInt(item.ID, 10)})
		link.Label = "load..."
		if link.URL == "" {
			out.PendingSlots = append(out.PendingSlots, NativeMemberUserInfoPendingSlot{link.Key, link.PendingReason})
		}
		data.Photos = append(data.Photos, frontend.MemberUserInfoPhoto{Link: link, ImageURL: "/album/" + item.Image.String()})
	}
	// Original null gblistVo appends its placeholder to strhtml, which this
	// template never emits. Preserve nil AND the suppressed-output witness.
	out.SuppressNilGuestbookPlaceholder = in.Summary.Guestbook == nil
	if in.Summary.Guestbook != nil {
		data.Guestbook = []frontend.BookViewContent{}
	}
	for _, item := range in.Summary.Guestbook {
		content, slots, e := p.guestbookContent(ctx, in, item.Content.String())
		if e != nil {
			return out, e
		}
		out.PendingSlots = append(out.PendingSlots, slots...)
		data.Guestbook = append(data.Guestbook, content)
	}
	if !p.Routes["/bbs/userguessbook.html"] || nativeMemberLoginMissing(p.Guestbook) {
		out.PendingSlots = append(out.PendingSlots, NativeMemberUserInfoPendingSlot{"guestbook-form", "latest-source native guestbook owner/registrar is not bound"})
	} else {
		data.GuestbookForm, err = p.Guestbook.NativeMemberUserInfoGuestbookForm(ctx, in)
		if err != nil {
			return out, err
		}
		if data.GuestbookForm == nil {
			out.PendingSlots = append(out.PendingSlots, NativeMemberUserInfoPendingSlot{"guestbook-form", "actual guestbook owner did not admit a form"})
		}
	}
	return out, nil
}

func (p NativeMemberUserInfoPresenter) PresentNativeMemberUserInfo(ctx context.Context, in NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoData, bool, error) {
	projection, err := p.Produce(ctx, in)
	if err != nil {
		return nil, false, err
	}
	// v1 cannot consume literal-self/rich-identity/preview-pending witnesses.
	// Keep them in Produce for the reviewed successor; never flatten a rich
	// identity/rank into a label or activate an unregistered preview/form.
	canonicalSelf := in.Viewer != nil && in.Viewer.UserID == in.Target.UserID
	viewerID := "0"
	if in.Viewer != nil {
		viewerID = strconv.FormatInt(in.Viewer.UserID, 10)
	}
	// Latest source is definitively tokenless. The frozen v1 validator still
	// demands csrf; retain the actual form in Produce, but never fabricate a
	// csrf field or return a DTO that ValidateMemberUserInfoView will reject.
	if form := projection.Data.GuestbookForm; form != nil {
		hasCSRF := false
		for _, field := range form.HiddenFields {
			hasCSRF = hasCSRF || field.Name == "csrf"
		}
		if !hasCSRF {
			return nil, true, nil
		}
	}
	if canonicalSelf != projection.SourceSelf || projection.ViewerUserIDText != viewerID || projection.TargetUserIDText != projection.Data.UserID || strings.ContainsAny(projection.Data.Profile.Level+projection.Data.Profile.Rank.Label+projection.Data.Profile.Identity.Label, "<>") || len(projection.PendingSlots) > 0 {
		return nil, true, nil
	}
	return &projection.Data, false, nil
}
