package frontend

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"

	"kelin-go/internal/legacy"
)

//go:embed assets/member-userinfo.css assets/member-userinfo.js assets/member-userinfo/*
var memberUserInfoAssets embed.FS
var memberUserInfoTemplate = template.Must(template.ParseFS(files, "templates/layout.html", "templates/member-userinfo.html"))

type memberUserInfoRichOperation struct {
	Link       BookListLink
	Content    template.HTML
	HasContent bool
}

type memberUserInfoActivityDisplay struct {
	TimeAgo string
	Content template.HTML
}
type memberUserInfoTemplateData struct {
	Labels                                                                       map[string]string
	Layout                                                                       pageLayout
	Ready                                                                        bool
	Title, Message, Nickname, Pronoun, Fans, Popularity, BackgroundSettingsURL   string
	BackgroundStyle                                                              template.CSS
	BackgroundSettingsPending                                                    string
	Home, ErrorReturn, Follow, MessageLink, NicknameAction                       BookListLink
	Avatar, Signature, UserIDDecoration, Honour, ManagedClasses, Clan            template.HTML
	UserID, StatusImageURL, Experience, Level, Money, SexLabel, Age, Permissions string
	ManageHonour                                                                 *BookListLink
	Rank, Transfer, Bank, Identity                                               BookListLink
	AdminMoney                                                                   *MemberUserInfoAdminMoneyOperations
	Stats                                                                        []MemberUserInfoStat
	Icons                                                                        []MemberUserInfoIconOperation
	Activities                                                                   []memberUserInfoActivityDisplay
	NoActivities, NoMicroblogs, NoPhotos                                         bool
	ActivitiesMore, MicroblogsMore, PhotosMore, GuestbookMore                    BookListLink
	Microblogs                                                                   []BookListLink
	Photos                                                                       []MemberUserInfoPhoto
	Guestbook                                                                    []template.HTML
	GuestbookForm                                                                *MemberUserInfoGuestbookForm
	GuestbookFormPendingReason                                                   string
	PendingSlots                                                                 map[string]string
	LevelContent                                                                 template.HTML
	HasLevelContent                                                              bool
	RankDisplay, IdentityDisplay                                                 memberUserInfoRichOperation
	HasErrorReturn                                                               bool
	GuestbookHidden                                                              []NativeHiddenField
	ScriptURL                                                                    string
}

func memberUserInfoLabels() map[string]string {
	return map[string]string{
		"Space": "\u7684\u4e2a\u4eba\u7a7a\u95f4", "Fans": "\u7c89\u4e1d", "Popularity": "\u4eba\u6c14",
		"posts": "\u5e16\u5b50", "replies": "\u56de\u590d", "photos": "\u7167\u7247", "microblogs": "\u8bf4\u8bf4", "guestbook": "\u7559\u8a00",
		"Honour": "\u8363\u8a89", "Experience": "\u7ecf\u9a8c", "Money": "\u91d1\u5e01", "Identity": "\u8eab\u4efd", "AgeUnit": "\u5c81",
		"Permissions": "\u6743\u9650", "Moderator": "\u7248\u4e3b", "Clan": "\u5bb6\u65cf",
		"Activities": "\u7684\u52a8\u6001", "Microblogs": "\u7684\u5fae\u535a", "Album": "\u7684\u76f8\u518c", "Guestbook": "\u7559\u8a00\u677f",
		"Ago": "\u524d", "NoActivities": "(\u6682\u65e0\u52a8\u6001)", "NoMicroblogs": "(\u6682\u65e0\u5fae\u535a)", "NoPhotos": "(\u6682\u65e0\u76f8\u7247)",
		"Footprint": "\u6211\u6765\u8e29\u8e29", "SendGuestbook": "\u6211\u8981\u7559\u8a00",
	}
}

func memberUserInfoID(value string, allowZero bool) bool {
	id, err := strconv.ParseInt(value, 10, 64)
	return err == nil && (id > 0 || allowZero && id == 0) && strconv.FormatInt(id, 10) == value
}
func memberUserInfoLink(link BookListLink, page PageContext, key, path string, required map[string]string) error {
	if link.Key != key {
		return errors.New("userinfo operation purpose differs from original slot")
	}
	if err := memberEditorLink(link, page, path); err != nil {
		return err
	}
	if link.URL == "" {
		return nil
	}
	u, _ := url.Parse(link.URL)
	query := u.Query()
	for name, value := range required {
		if len(query[name]) != 1 || query.Get(name) != value {
			return errors.New("userinfo operation changes original target/context")
		}
	}
	return nil
}
func memberUserInfoPlain(values ...string) error { return profileViewText(values...) }
func memberUserInfoRich(source BookViewContent) (template.HTML, error) {
	return RenderBookViewContent(&source)
}

func memberUserInfoSourceIDs(source MemberUserInfoView) (viewer, target string, self bool, err error) {
	admission := source.Admission
	if admission == nil {
		return "", "", false, errors.New("userinfo source IDs lack admission")
	}
	viewer, target = admission.ViewerUserID, admission.TargetUserID
	for _, item := range []struct {
		raw, canonical string
		destination    *string
	}{
		{admission.ViewerUserIDText, admission.ViewerUserID, &viewer},
		{admission.TargetUserIDText, admission.TargetUserID, &target},
	} {
		if item.raw == "" {
			continue
		}
		actual, parseErr := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(item.raw))
		canonical, canonicalErr := strconv.ParseInt(item.canonical, 10, 64)
		if parseErr != nil || canonicalErr != nil || actual != canonical || memberUserInfoPlain(item.raw) != nil {
			return "", "", false, errors.New("userinfo literal source ID differs from admitted identity")
		}
		*item.destination = item.raw
	}
	self = viewer == target
	if admission.SourceSelf != nil {
		if *admission.SourceSelf && admission.ViewerUserID != admission.TargetUserID {
			return "", "", false, errors.New("userinfo literal self witness differs from canonical identity")
		}
		if admission.ViewerUserIDText != "" && admission.TargetUserIDText != "" && *admission.SourceSelf != self {
			return "", "", false, errors.New("userinfo literal self witness contradicts source IDs")
		}
		self = *admission.SourceSelf
	}
	return viewer, target, self, nil
}

func memberUserInfoPendingSlots(source []MemberUserInfoPendingSlot) (map[string]string, error) {
	if len(source) > 512 {
		return nil, errors.New("userinfo pending slots exceed display limit")
	}
	out := map[string]string{}
	allowed := map[string]bool{"online-duration": true, "honour": true, "level": true, "rank": true, "identity": true,
		"managed-class": true, "clan": true, "activity": true, "guestbook-content": true, "guestbook-form": true}
	for _, slot := range source {
		keyAllowed := allowed[slot.Key]
		for _, prefix := range []string{"microblog-", "photo-"} {
			if strings.HasPrefix(slot.Key, prefix) && memberUserInfoID(strings.TrimPrefix(slot.Key, prefix), false) {
				keyAllowed = true
			}
		}
		if !keyAllowed || strings.TrimSpace(slot.Reason) == "" || memberUserInfoPlain(slot.Key, slot.Reason) != nil {
			return nil, errors.New("userinfo pending slot is unknown or incomplete")
		}
		if out[slot.Key] == "" {
			out[slot.Key] = slot.Reason
		} else if out[slot.Key] != slot.Reason {
			out[slot.Key] += "; " + slot.Reason
		}
	}
	return out, nil
}

func memberUserInfoRows(source MemberUserInfoView, data *memberUserInfoTemplateData) error {
	p := source.Data.Profile
	page := source.PageContext
	_, target, _, sourceErr := memberUserInfoSourceIDs(source)
	if sourceErr != nil {
		return sourceErr
	}
	if err := memberUserInfoPlain(p.Experience, p.Level, p.Money, p.SexLabel, p.Age, p.Permissions); err != nil {
		return err
	}
	data.Experience, data.Level, data.Money, data.SexLabel, data.Age, data.Permissions = p.Experience, p.Level, p.Money, p.SexLabel, p.Age, p.Permissions
	var err error
	data.UserIDDecoration, err = memberUserInfoRich(p.UserIDDecoration)
	if err != nil {
		return err
	}
	data.Honour, err = memberUserInfoRich(p.Honour)
	if err != nil {
		return err
	}
	data.Clan, err = memberUserInfoRich(p.Clan)
	if err != nil {
		return err
	}
	for _, op := range []struct {
		link      BookListLink
		key, path string
	}{
		{p.Rank, "rank", "/bbs/tolvlinfo.html"}, {p.Transfer, "transfer", "/bbs/tomoney.html"},
		{p.Bank, "bank", "/bbs/tomybankmoney.html"}, {p.Identity, "identity", "/bbs/togroupinfo.html"},
	} {
		if err := memberUserInfoLink(op.link, page, op.key, op.path, nil); err != nil {
			return err
		}
	}
	data.Rank = p.Rank
	data.Transfer = p.Transfer
	data.Bank = p.Bank
	data.Identity = p.Identity
	data.RankDisplay = memberUserInfoRichOperation{Link: p.Rank}
	data.IdentityDisplay = memberUserInfoRichOperation{Link: p.Identity}
	for _, projection := range []struct {
		content     *BookViewContent
		destination *memberUserInfoRichOperation
	}{
		{p.RankContent, &data.RankDisplay}, {p.IdentityContent, &data.IdentityDisplay},
	} {
		if projection.content != nil {
			projection.destination.Content, err = memberUserInfoRich(*projection.content)
			if err != nil {
				return err
			}
			projection.destination.HasContent = true
		}
	}
	if p.LevelContent != nil {
		data.LevelContent, err = memberUserInfoRich(*p.LevelContent)
		if err != nil {
			return err
		}
		data.HasLevelContent = true
	}
	data.Transfer.Label = "\u8f6c"
	data.Bank.Label = "\u5b58"
	if p.ManageHonour != nil {
		if err := memberUserInfoLink(*p.ManageHonour, page, "manage-honour", "/xinzhang/book_view_my.html", map[string]string{"classid": page.ClassID}); err != nil {
			return err
		}
		copy := *p.ManageHonour
		copy.Label = "\u7ba1\u7406"
		data.ManageHonour = &copy
	}
	if p.AdminMoney != nil {
		copy := *p.AdminMoney
		if err := memberUserInfoLink(copy.Ledger, page, "ledger", "/bbs/banklist.html", map[string]string{"classid": page.ClassID, "key": target}); err != nil {
			return err
		}
		if err := memberUserInfoLink(copy.RMB, page, "rmb", "/chinabank_wap/banklist.html", nil); err != nil {
			return err
		}
		copy.Ledger.Label = "\u660e\u7ec6"
		copy.RMB.Label = "RMB"
		data.AdminMoney = &copy
	}
	if p.ManagedClasses != nil {
		if p.ManagedClasses.HTML == "" {
			return errors.New("userinfo managed-classes row contradicts original visibility")
		}
		data.ManagedClasses, err = memberUserInfoRich(*p.ManagedClasses)
		if err != nil {
			return err
		}
	}
	return nil
}

func memberUserInfoStatsAndIcons(source MemberUserInfoView, data *memberUserInfoTemplateData) error {
	v := source.Data
	page := source.PageContext
	viewer, target, _, sourceErr := memberUserInfoSourceIDs(source)
	if sourceErr != nil {
		return sourceErr
	}
	_ = viewer
	if len(v.Stats) != 5 || len(v.Icons) != 4 {
		return errors.New("userinfo omits original counter or icon operation")
	}
	statSpecs := []struct {
		key, path string
		query     map[string]string
	}{
		{"posts", "/bbs/book_list.html", map[string]string{"action": "search", "classid": "0", "key": target, "type": "pub"}},
		{"replies", "/bbs/book_re_my.html", map[string]string{"action": "class", "classid": "0", "touserid": target}},
		{"photos", "/album/myalbum.html", map[string]string{"classid": "0", "touserid": target}},
		{"microblogs", "/rizhi/book_list.html", map[string]string{"classid": "0", "myfriends": "0", "touserid": target}},
		{"guestbook", "/bbs/userguessbook.html", map[string]string{"action": "search", "classid": page.ClassID, "touserid": target}},
	}
	data.Stats = append([]MemberUserInfoStat(nil), v.Stats...)
	for i, slot := range statSpecs {
		if data.Stats[i].Key != slot.key {
			return errors.New("userinfo counter order differs from original")
		}
		if err := memberUserInfoPlain(data.Stats[i].Count); err != nil {
			return err
		}
		if err := memberUserInfoLink(data.Stats[i].Link, page, slot.key, slot.path, slot.query); err != nil {
			return err
		}
		data.Stats[i].Link.Label = data.Stats[i].Count
	}
	iconSpecs := []struct {
		key, path, label string
		query            map[string]string
	}{
		{"couples", "/yuehui/book_list.html", "\u60c5\u4fa3", map[string]string{"key": viewer, "type": "touserid", "action": "search", "classid": page.ClassID}},
		{"friends", "/bbs/friendlist.html", "\u597d\u53cb", map[string]string{"classid": page.ClassID, "friendtype": "0"}},
		{"broadcast", "/guangbo/book_list.html", "\u5e7f\u64ad", map[string]string{"classid": "0", "touserid": target}},
		{"profile", "/bbs/userinfomore.html", "\u8d44\u6599", map[string]string{"touserid": target}},
	}
	data.Icons = append([]MemberUserInfoIconOperation(nil), v.Icons...)
	for i, slot := range iconSpecs {
		if data.Icons[i].Key != slot.key {
			return errors.New("userinfo icon order differs from original")
		}
		if err := memberUserInfoLink(data.Icons[i].Link, page, slot.key, slot.path, slot.query); err != nil {
			return err
		}
		data.Icons[i].Link.Label = slot.label
	}
	return nil
}

func memberUserInfoTitle20(value string) string {
	units := utf16.Encode([]rune(value))
	if len(units) > 20 {
		units = units[:20]
	}
	return string(utf16.Decode(units))
}

func memberUserInfoPreviewTarget(link BookListLink, prefix string) error {
	if !strings.HasPrefix(link.Key, prefix) || !memberUserInfoID(strings.TrimPrefix(link.Key, prefix), false) {
		return errors.New("userinfo preview source identity is not canonical")
	}
	if link.URL == "" {
		return nil
	}
	u, _ := url.Parse(link.URL)
	q := u.Query()
	if len(q["id"]) != 1 || q.Get("id") != strings.TrimPrefix(link.Key, prefix) ||
		len(q["classid"]) != 1 || !memberUserInfoID(q.Get("classid"), true) {
		return errors.New("userinfo preview target differs from actual source identity/class")
	}
	return nil
}
func memberUserInfoPreviews(source MemberUserInfoView, data *memberUserInfoTemplateData) error {
	v := source.Data
	if len(v.Activities) > 3 || len(v.Microblogs) > 3 || len(v.Photos) > 4 || len(v.Guestbook) > 3 {
		return errors.New("userinfo preview exceeds original summary query limits")
	}
	page := source.PageContext
	viewer, target, _, sourceErr := memberUserInfoSourceIDs(source)
	if sourceErr != nil {
		return sourceErr
	}
	_ = viewer
	for _, slot := range []struct {
		link      BookListLink
		key, path string
		query     map[string]string
	}{
		{v.ActivitiesMore, "activities-more", "/bbs/book_list_log.html", map[string]string{"action": "my", "classid": "0", "touserid": target}},
		{v.MicroblogsMore, "microblogs-more", "/rizhi/book_list.html", map[string]string{"classid": "0", "myfriends": "0", "touserid": target}},
		{v.PhotosMore, "photos-more", "/album/myalbum.html", map[string]string{"classid": "0", "touserid": target}},
		{v.GuestbookMore, "guestbook-more", "/bbs/userguessbook.html", map[string]string{"action": "search", "classid": page.ClassID, "touserid": target}},
	} {
		if err := memberUserInfoLink(slot.link, page, slot.key, slot.path, slot.query); err != nil {
			return err
		}
	}
	data.ActivitiesMore = v.ActivitiesMore
	data.MicroblogsMore = v.MicroblogsMore
	data.PhotosMore = v.PhotosMore
	data.GuestbookMore = v.GuestbookMore
	data.ActivitiesMore.Label = "\u66f4\u591a"
	data.MicroblogsMore.Label = "\u66f4\u591a"
	data.PhotosMore.Label = "\u66f4\u591a"
	data.GuestbookMore.Label = "\u66f4\u591a"
	data.NoActivities = v.Activities == nil
	data.NoMicroblogs = v.Microblogs == nil
	data.NoPhotos = v.Photos == nil
	for _, item := range v.Activities {
		if err := memberUserInfoPlain(item.TimeAgo); err != nil {
			return err
		}
		if strings.Contains(item.Content.HTML, "[sid]") {
			return errors.New("userinfo activity retains unresolved legacy session placeholder")
		}
		content, err := memberUserInfoRich(item.Content)
		if err != nil {
			return err
		}
		data.Activities = append(data.Activities, memberUserInfoActivityDisplay{TimeAgo: item.TimeAgo, Content: content})
	}
	data.Microblogs = append([]BookListLink(nil), v.Microblogs...)
	seen := map[string]bool{}
	for i := range data.Microblogs {
		item := &data.Microblogs[i]
		if seen[item.Key] {
			return errors.New("userinfo microblog is missing or duplicated")
		}
		seen[item.Key] = true
		if err := memberEditorLink(*item, page, "/rizhi/book_view.html"); err != nil {
			return err
		}
		if err := memberUserInfoPreviewTarget(*item, "microblog-"); err != nil {
			return err
		}
		item.Label = memberUserInfoTitle20(item.Label)
	}
	data.Photos = append([]MemberUserInfoPhoto(nil), v.Photos...)
	seen = map[string]bool{}
	for _, item := range data.Photos {
		if seen[item.Link.Key] {
			return errors.New("userinfo photo is missing or duplicated")
		}
		seen[item.Link.Key] = true
		if err := memberEditorLink(item.Link, page, "/album/book_view.html"); err != nil {
			return err
		}
		if err := memberUserInfoPreviewTarget(item.Link, "photo-"); err != nil {
			return err
		}
		if _, ok := bookViewContentURL(item.ImageURL, true); !ok {
			return errors.New("userinfo photo image URL is invalid")
		}
	}
	for _, item := range v.Guestbook {
		content, err := memberUserInfoRich(item)
		if err != nil {
			return err
		}
		data.Guestbook = append(data.Guestbook, content)
	}
	if v.SuppressNilGuestbookPlaceholder && v.Guestbook != nil {
		return errors.New("userinfo nil guestbook witness contradicts actual list")
	}
	if v.GuestbookForm == nil {
		if strings.TrimSpace(v.GuestbookFormPendingReason) == "" || memberUserInfoPlain(v.GuestbookFormPendingReason) != nil {
			return errors.New("userinfo lacks original guestbook capability or honest pending reason")
		}
		data.GuestbookFormPendingReason = v.GuestbookFormPendingReason
		return nil
	}
	if v.GuestbookForm.ActionURL != "/bbs/userguessbook.html" || v.GuestbookFormPendingReason != "" {
		return errors.New("userinfo guestbook capability contradicts native target or pending state")
	}
	form := *v.GuestbookForm
	form.HiddenFields = append([]NativeHiddenField(nil), form.HiddenFields...)
	hidden, err := memberEditorHidden(form.HiddenFields, page, map[string]string{"action": "add", "touserid": target}, []string{"action", "touserid", "siteid", "classid", "sid"}, false)
	if err != nil {
		return err
	}
	data.GuestbookForm = &form
	data.GuestbookHidden = hidden
	return nil
}

func memberUserInfoPrepare(source MemberUserInfoView, data *memberUserInfoTemplateData) error {
	v := source.Data
	admission := source.Admission
	if v == nil || admission == nil || !admission.PageFlowCompleted || !memberUserInfoID(v.UserID, false) || !memberUserInfoID(admission.ViewerUserID, true) || admission.TargetUserID != v.UserID {
		return errors.New("userinfo lacks completed real target admission")
	}
	if err := memberUserInfoPlain(v.Nickname, v.Pronoun, v.Fans, v.Popularity); err != nil {
		return err
	}
	_, rawTarget, self, sourceErr := memberUserInfoSourceIDs(source)
	if sourceErr != nil {
		return sourceErr
	}
	data.PendingSlots, sourceErr = memberUserInfoPendingSlots(v.PendingSlots)
	if sourceErr != nil {
		return sourceErr
	}
	if (admission.ViewerUserID != "0") != (source.Navigation.State == NativeAccountMember) {
		return errors.New("userinfo viewer admission differs from confirmed navigation")
	}
	if self && v.Pronoun != "\u6211" || !self && v.Pronoun != "TA" && v.Pronoun != "\u4ed6" && v.Pronoun != "\u5979" {
		return errors.New("userinfo displayed pronoun differs from admitted relationship")
	}
	data.Title = v.Nickname + "\u7a7a\u95f4"
	if source.Lang != "0" && source.Lang != "1" {
		data.Title = v.Nickname + " Zome"
	}
	data.UserID, data.Nickname, data.Pronoun, data.Fans, data.Popularity = v.UserID, v.Nickname, v.Pronoun, v.Fans, v.Popularity
	if _, ok := bookViewContentURL(v.BackgroundURL, true); !ok {
		return errors.New("userinfo background image is invalid or unresolved")
	}
	data.BackgroundStyle = template.CSS("background-image:url(\"" + v.BackgroundURL + "\");")
	if self {
		if source.Navigation.State != NativeAccountMember || v.BackgroundSettings == nil {
			return errors.New("userinfo own background capability is unresolved")
		}
		if err := memberUserInfoLink(*v.BackgroundSettings, source.PageContext, "background", "/background/book_list.html", map[string]string{"classid": source.ClassID}); err != nil {
			return err
		}
		data.BackgroundSettingsURL = v.BackgroundSettings.URL
		data.BackgroundSettingsPending = v.BackgroundSettings.PendingReason
	} else if v.BackgroundSettings != nil {
		return errors.New("userinfo other-person page exposes own background action")
	}
	for _, slot := range []struct {
		link      BookListLink
		key, path string
		query     map[string]string
	}{
		{v.Follow, "follow", "/bbs/friendlist.html", map[string]string{"action": "addfriend", "friendtype": "0", "touserid": rawTarget}},
		{v.Message, "message", "/bbs/messagelist_add.html", map[string]string{"action": "gomod", "touseridlist": rawTarget, "classid": source.ClassID}},
	} {
		if err := memberUserInfoLink(slot.link, source.PageContext, slot.key, slot.path, slot.query); err != nil {
			return err
		}
	}
	data.Follow = v.Follow
	data.Follow.Label = "\u5173\u6ce8"
	data.MessageLink = v.Message
	data.MessageLink.Label = "\u53d1\u79c1\u4fe1"
	nicknamePath := "/bbs/userinfomore.html"
	required := map[string]string{"touserid": rawTarget}
	if self {
		nicknamePath = "/bbs/modifynick.html"
		required = nil
	}
	if err := memberUserInfoLink(v.NicknameAction, source.PageContext, "nickname", nicknamePath, required); err != nil {
		return err
	}
	data.NicknameAction = v.NicknameAction
	data.NicknameAction.Label = v.Nickname
	var err error
	data.Avatar, err = memberUserInfoRich(v.Avatar)
	if err != nil {
		return err
	}
	data.Signature, err = memberUserInfoRich(v.Signature)
	if err != nil {
		return err
	}
	allowedStatus := map[string]bool{MemberUserInfoAssetPath + "mr.png": true, MemberUserInfoAssetPath + "mr-off.png": true, MemberUserInfoAssetPath + "miss.png": true, MemberUserInfoAssetPath + "miss-off.png": true}
	if !allowedStatus[v.StatusImageURL] {
		return errors.New("userinfo status icon is not an original producer selection")
	}
	data.StatusImageURL = v.StatusImageURL
	if err := memberUserInfoRows(source, data); err != nil {
		return err
	}
	if err := memberUserInfoStatsAndIcons(source, data); err != nil {
		return err
	}
	return memberUserInfoPreviews(source, data)
}

func RenderMemberUserInfo(w io.Writer, source MemberUserInfoView) error {
	page := ClonePageContext(source.PageContext)
	if page.Navigation == nil {
		return errors.New("userinfo requires confirmed account navigation")
	}
	if err := memberUserInfoPlain(page.SiteID, page.ClassID, page.SID, page.SiteName, page.Lang); err != nil {
		return err
	}
	data := memberUserInfoTemplateData{Labels: memberUserInfoLabels(), Home: source.Home, ErrorReturn: source.ErrorReturn, Title: "\u4e2a\u4eba\u7a7a\u95f4", ScriptURL: MemberUserInfoScriptPath + "?v=" + MemberUserInfoAssetVersion}
	custom := source.CustomLayout
	switch source.Outcome {
	case MemberUserInfoReady:
		if source.RewardNotice != nil {
			return errors.New("userinfo mixes full profile and terminating reward notice")
		}
		if err := memberUserInfoPrepare(source, &data); err != nil {
			return err
		}
		data.Ready = true
	case MemberUserInfoRewardNotice:
		r := source.RewardNotice
		if source.Data != nil || source.Admission != nil || r == nil || !r.Completed || !r.ReadBackVerified || !memberUserInfoID(r.ViewerUserID, false) || !memberUserInfoID(r.TaskCount, false) || page.Navigation.State != NativeAccountMember || strings.TrimSpace(r.MoneyName) == "" || r.Money == "" || r.Experience == "" {
			return errors.New("userinfo reward notice lacks actual completed receipt")
		}
		if err := memberUserInfoPlain(r.MoneyName, r.Money, r.Experience); err != nil {
			return err
		}
		custom = nil
		data.Message = "\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210" + r.TaskCount + "\u4e2a\u4efb\u52a1\uff0c\u9001" + r.MoneyName + ":" + r.Money + "\u4e2a\uff1b\u9001\u7ecf\u9a8c:" + r.Experience + "\u4e2a\u3002"
		if r.SourceReturnEmpty {
			if data.ErrorReturn != (BookListLink{}) {
				return errors.New("userinfo empty source-return witness has an invented return")
			}
		} else {
			if data.ErrorReturn.Key != "source" || data.ErrorReturn.URL == "" {
				return errors.New("userinfo reward notice lacks actual native tip return")
			}
			u, err := url.Parse(data.ErrorReturn.URL)
			if err != nil {
				return err
			}
			if err := memberEditorLink(data.ErrorReturn, page, u.Path); err != nil {
				return err
			}
			data.ErrorReturn.Label = "\u8fd4\u56de"
			data.HasErrorReturn = true
		}
	case MemberUserInfoInvalid, MemberUserInfoMissing, MemberUserInfoLocked, MemberUserInfoDenied, MemberUserInfoPending:
		if source.Data != nil || source.Admission != nil || source.RewardNotice != nil {
			return errors.New("unavailable userinfo leaks admitted target data")
		}
		custom = nil
		var err error
		page, err = nativeDeniedPageContext(page)
		if err != nil {
			return err
		}
		switch source.Outcome {
		case MemberUserInfoInvalid:
			data.Message = "\u53c2\u6570\u9519\u8bef\uff01"
		case MemberUserInfoMissing:
			data.Message = "\u65e0\u8d44\u6599\u8bb0\u5f55\uff0c\u5f53\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\u6216\u6e38\u5ba2\uff01"
		case MemberUserInfoLocked:
			data.Message = "\u6b64\u7528\u6237\u5df2\u88ab\u9501\u5b9a\u3002"
		case MemberUserInfoDenied:
			data.Message = "\u6ca1\u6709\u6743\u9650\u67e5\u770b\u6b64\u7a7a\u95f4\u3002"
		case MemberUserInfoPending:
			data.Message = "\u4e2a\u4eba\u7a7a\u95f4\u670d\u52a1\u5c1a\u672a\u5c31\u7eea\u3002"
		}
		if source.Lang == "1" {
			if source.Outcome == MemberUserInfoInvalid {
				data.Message = "\u53c3\u6578\u932f\u8aa4\uff01"
			}
			if source.Outcome == MemberUserInfoMissing {
				data.Message = "\u7121\u8cc7\u6599\u8a18\u9304\uff0c\u7576\u524d\u60a8\u67e5\u770b\u7684\u662f\u533f\u540d\u6216\u6e38\u5ba2\uff01"
			}
		} else if source.Lang != "0" {
			if source.Outcome == MemberUserInfoInvalid {
				data.Message = "Invalid parameter!"
			}
			if source.Outcome == MemberUserInfoMissing {
				data.Message = "No data records, may be anonymous, may be deleted!"
			}
		}
		if data.ErrorReturn.Key != "source" || data.ErrorReturn.URL == "" {
			return errors.New("userinfo unavailable page lacks actual original return")
		}
		u, err := url.Parse(data.ErrorReturn.URL)
		if err != nil {
			return err
		}
		if err := memberEditorLink(data.ErrorReturn, page, u.Path); err != nil {
			return err
		}
		data.ErrorReturn.Label = "\u8fd4\u56de"
		data.HasErrorReturn = true
		if source.Lang != "0" && source.Lang != "1" {
			data.ErrorReturn.Label = "Back"
		}
	default:
		return errors.New("userinfo outcome is unknown")
	}
	if data.Home.Key != "home" || data.Home.URL == "" {
		return errors.New("userinfo lacks original home return")
	}
	if err := profileViewLink(data.Home, page, "/wapindex.html", "", false); err != nil {
		return err
	}
	data.Home.Label = "\u8fd4\u56de\u9996\u9875"
	for _, stylesheet := range page.Stylesheets {
		if bookViewURLHasSID(stylesheet) {
			return errors.New("userinfo stylesheet carries member SID")
		}
	}
	page.Stylesheets = append(page.Stylesheets, MemberUserInfoStylesheetPath+"?v="+MemberUserInfoAssetVersion)
	var err error
	data.Layout, err = newPageLayout(page, data.Title)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if err := renderNativeLayout(&body, memberUserInfoTemplate, "member-userinfo.html", custom, nativeLayoutData{Layout: data.Layout, Page: data}); err != nil {
		return err
	}
	_, err = io.Copy(w, &body)
	return err
}
func ValidateMemberUserInfoView(source MemberUserInfoView) error {
	return RenderMemberUserInfo(io.Discard, source)
}
