package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeWaBaoPresentationReadStore interface {
	ReadWaBaoGamesAds(context.Context, int64) (*auth.WAPAdShowModel, error)
	ReadWaBaoNicknameIdentities(context.Context, int64, []int64, time.Time) ([]repository.NativeWaBaoNicknameIdentity, error)
	ReadWaBaoChat(context.Context, int64, int64) ([]repository.NativeWaBaoChat, error)
}
type NativeWaBaoIndexAdSource interface {
	ReadWaBaoIndexAdvertisements(context.Context, NativeWaBaoRequest) (*auth.WAPAdShowModel, error)
}
type NativeWaBaoIndexRead struct {
	Ads  *auth.WAPAdShowModel
	Chat []repository.NativeWaBaoChat
	Show int64
}
type NativeWaBaoIndexPhaseSource interface {
	ReadWaBaoIndexSlots(context.Context, NativeWaBaoRequest, int64) (NativeWaBaoIndexRead, error)
	ProjectWaBaoIndexSlots(context.Context, NativeWaBaoRequest, NativeWaBaoIndexRead) (NativeWaBaoIndexSlots, error)
}
type nativeWaBaoVisitOnce struct{ Attempted bool }

type NativeWaBaoMemberPresentation struct {
	Members NativeMemberPages
	Visits  *NativeMemberVisitExecutor
	Store   NativeWaBaoPresentationReadStore
}

var _ NativeWaBaoPresentationSource = NativeWaBaoMemberPresentation{}
var _ NativeWaBaoManagementPresentationSource = NativeWaBaoMemberPresentation{}
var _ NativeWaBaoIndexAdSource = NativeWaBaoMemberPresentation{}
var _ NativeWaBaoIndexPhaseSource = NativeWaBaoMemberPresentation{}
var _ NativeWaBaoPresentationReadStore = repository.NativeWaBaoPresentationRepository{}

func NewNativeWaBaoMemberPresentation(members NativeMemberPages, visits *NativeMemberVisitExecutor, store NativeWaBaoPresentationReadStore) (*NativeWaBaoMemberPresentation, error) {
	if members.Settings == nil || members.Application == nil || members.Matching.IndexOf == nil || visits == nil || nativeMemberLoginMissing(store) {
		return nil, auth.ErrNativeWaBaoDependency
	}
	return &NativeWaBaoMemberPresentation{Members: members, Visits: visits, Store: store}, nil
}

// Use the existing native static display projection with the already resolved
// member/class/SID. It never evaluates the old Page or returns legacy HTML.
func nativeWaBaoDisplayFragment(ctx context.Context, p NativeWaBaoRequest, source string) (*frontend.HomepageContent, error) {
	if p.resolved == nil || ctx == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	if source == "" {
		return nil, nil
	}
	// The shared homepage renderer has pending-card branches for these modules;
	// games cannot substitute such a card for the original body.
	for _, token := range nativeHomepageUBB.FindAllStringSubmatch(source, -1) {
		switch strings.ToLower(token[2]) {
		case "bbs":
			return nil, ErrNativeHomepagePending
		}
	}
	if strings.Contains(strings.ToLower(source), "<iframe") {
		return nil, ErrNativeHomepagePending
	}
	class := auth.ClassInfo{}
	if p.resolved.class != nil {
		class = *p.resolved.class
	}
	definition := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, page: *p.resolved, class: class, resource: "/", ctx: ctx, forumDefinitions: map[string]*frontend.HomepageContent{}}
	body, err := definition.fragment(source)
	if err != nil {
		return nil, err
	}
	definition.content.Template = body
	return definition.content, nil
}

func (s NativeWaBaoMemberPresentation) WaBaoNicknames(ctx context.Context, p NativeWaBaoRequest, values []NativeWaBaoNicknameValue, lookup bool) ([]*frontend.HomepageContent, error) {
	if p.resolved == nil || p.resolved.envelope.Site == nil || nativeMemberLoginMissing(s.Store) {
		return nil, auth.ErrNativeWaBaoDependency
	}
	var identities []repository.NativeWaBaoNicknameIdentity
	if lookup && auth.NativeMemberMessagePart(p.Actor.SiteVersion, 33) != "1" && values != nil {
		ids := make([]int64, len(values))
		for i, value := range values {
			ids[i] = value.UserID
		}
		var err error
		identities, err = s.Store.ReadWaBaoNicknameIdentities(ctx, p.Actor.SiteID, ids, p.Actor.Now)
		if err != nil {
			return nil, err
		}
	}
	result := make([]*frontend.HomepageContent, len(values))
	for i, value := range values {
		idname := value.IDName
		if lookup {
			for _, identity := range identities {
				if identity.UserID == value.UserID {
					idname = identity.IDName
					break
				}
			}
		}
		name := legacy.TextFromString(value.Nickname)
		var err error
		if idname != "" {
			name, err = auth.NativeWaBaoColorNickname(legacy.TextFromString(idname), name, legacy.TextFromString(p.Context.Lang), legacy.TextFromString(p.Version), s.Members.Matching)
			if err != nil {
				return nil, err
			}
		}
		result[i], err = nativeWaBaoDisplayFragment(ctx, p, name.String())
		if err != nil {
			return nil, err
		}
		if result[i] == nil {
			result[i] = nativeWaBaoEmptyDisplay()
		}
	}
	return result, nil
}

func (s NativeWaBaoMemberPresentation) WaBaoError(ctx context.Context, p NativeWaBaoRequest, cause error) (*frontend.HomepageContent, error) {
	if cause == nil {
		return nil, auth.ErrNativeWaBaoDependency
	}
	if errors.Is(cause, auth.ErrNativeWaBaoDependency) {
		return nil, cause
	}
	raw := p.page == frontend.WaBaoRedeem || p.page == frontend.WaBaoHistory || p.page == frontend.WaBaoBets || p.page == frontend.WaBaoWinners || p.page == frontend.WaBaoRanking
	if !raw && p.page != frontend.WaBaoDoit && p.page != frontend.WaBaoRebate {
		return nil, auth.ErrNativeWaBaoDependency
	}
	show := ""
	if !raw {
		value, err := s.Members.setting("KL_ShowAllError")
		if err != nil {
			return nil, err
		}
		show = value.String()
	}
	source, err := nativeMessageSourceErrorHTML(cause, show, raw)
	if err != nil {
		return nil, err
	}
	return nativeWaBaoDisplayFragment(ctx, p, source)
}

func (s NativeWaBaoMemberPresentation) ReadWaBaoIndexAdvertisements(ctx context.Context, p NativeWaBaoRequest) (*auth.WAPAdShowModel, error) {
	if p.Denied || nativeMemberLoginMissing(s.Store) {
		return nil, auth.ErrNativeWaBaoDependency
	}
	return s.Store.ReadWaBaoGamesAds(ctx, p.Actor.SiteID)
}

func (s NativeWaBaoMemberPresentation) ReadWaBaoIndexSlots(ctx context.Context, p NativeWaBaoRequest, show int64) (NativeWaBaoIndexRead, error) {
	if p.resolved == nil || p.indexAds == nil || nativeMemberLoginMissing(s.Store) {
		return NativeWaBaoIndexRead{}, auth.ErrNativeWaBaoDependency
	}
	raw := NativeWaBaoIndexRead{Ads: p.indexAds, Show: show}
	var err error
	if show > 0 {
		raw.Chat, err = s.Store.ReadWaBaoChat(ctx, p.Actor.SiteID, show)
	}
	return raw, err
}

func nativeWaBaoGamePath(game string) (string, error) {
	if game == "" {
		return "", auth.ErrNativeWaBaoDependency
	}
	for _, ch := range game {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9') {
			return "", auth.ErrNativeWaBaoDependency
		}
	}
	return "/games/" + game + "/index.html", nil
}

func nativeWaBaoEmptyDisplay() *frontend.HomepageContent {
	return &frontend.HomepageContent{Template: `{{.Values.text}}`, Values: map[string]string{"text": ""}}
}

func (s NativeWaBaoMemberPresentation) ProjectWaBaoIndexSlots(ctx context.Context, p NativeWaBaoRequest, raw NativeWaBaoIndexRead) (NativeWaBaoIndexSlots, error) {
	var slots NativeWaBaoIndexSlots
	if raw.Ads == nil || raw.Ads != p.indexAds {
		return slots, auth.ErrNativeWaBaoDependency
	}
	var err error
	slots.Top, err = nativeWaBaoDisplayFragment(ctx, p, raw.Ads.ThreeShowTop.String())
	if err != nil {
		return slots, err
	}
	slots.Down, err = nativeWaBaoDisplayFragment(ctx, p, raw.Ads.ThreeShowDown.String())
	if err != nil {
		return slots, err
	}
	slots.ChatNull = raw.Show > 0 && raw.Chat == nil
	// Original index.content starts empty and is not assigned in Page_Load.
	for _, row := range raw.Chat {
		path, e := nativeWaBaoGamePath(row.GameID)
		if e != nil {
			return slots, e
		}
		q := url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}}
		game := p.bindings.Control(http.MethodGet, path, q, "")
		userq := url.Values{"siteid": {p.Context.SiteID}, "classid": {p.Context.ClassID}, "touserid": {nativeWaBaoNumber(row.UserID)}}
		user := p.bindings.Control(http.MethodGet, "/bbs/userinfo.html", userq, "")
		name, e := nativeWaBaoDisplayFragment(ctx, p, row.Nickname)
		if e != nil {
			return slots, e
		}
		body, e := nativeWaBaoDisplayFragment(ctx, p, row.Content)
		if e != nil {
			return slots, e
		}
		if name == nil {
			name = nativeWaBaoEmptyDisplay()
		}
		if body == nil {
			body = nativeWaBaoEmptyDisplay()
		}
		slots.ChatRows = append(slots.ChatRows, frontend.WaBaoChatRow{GameID: row.GameID, GameName: row.GameName, UserID: nativeWaBaoNumber(row.UserID), Time: row.At.Format("01-02 15:04"), Game: game, User: user, Nickname: name, Content: body})
	}
	return slots, nil
}

func (s NativeWaBaoMemberPresentation) WaBaoIndexSlots(ctx context.Context, p NativeWaBaoRequest, show int64) (NativeWaBaoIndexSlots, error) {
	raw, err := s.ReadWaBaoIndexSlots(ctx, p, show)
	if err != nil {
		return NativeWaBaoIndexSlots{}, err
	}
	return s.ProjectWaBaoIndexSlots(ctx, p, raw)
}

func (s NativeWaBaoMemberPresentation) RecordWaBaoVisit(ctx context.Context, r *http.Request, p NativeWaBaoRequest) error {
	if s.Visits == nil || p.resolved == nil || p.session == nil || p.visit == nil || p.visit.Attempted || r == nil || r.URL == nil || r.URL.Path != nativeWaBaoPath(frontend.WaBaoIndex) {
		return auth.ErrNativeWaBaoDependency
	}
	action := legacy.TextFromString("\u5728\u73a9" + `<a href="` + nativeWaBaoPath(frontend.WaBaoIndex) + "?siteid=" + p.Context.SiteID + "&amp;classid=" + p.Context.ClassID + `&amp;sid=[sid]">` + "\u6316\u5b9d\u6e38\u620f" + `</a>`)
	frame, err := s.Members.VisitFrame(ctx, r, p.Values, p.session, *p.resolved, action, legacy.TextFromString(""))
	if err != nil {
		return err
	}
	p.visit.Attempted = true
	_, err = s.Visits.ExecuteVisit(ctx, frame)
	return err
}

func (s NativeWaBaoMemberPresentation) WaBaoManagementPassword(ctx context.Context, r *http.Request, p NativeWaBaoRequest, page frontend.WaBaoPage, failure *NativeWaBaoManagerFailure) (*frontend.WaBaoManagementPasswordView, error) {
	return nativeWaBaoManagementProjection(ctx, r, p, page, failure)
}
