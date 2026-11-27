package httpapp

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeWaBaoMemberSource struct {
	Members  NativeMemberPages
	Sessions *ASPNETSessionStore
	Actions  NativeForumDetailActionReader
	IndexAds NativeWaBaoIndexAdSource
}

var _ NativeWaBaoRequestSource = NativeWaBaoMemberSource{}

func (s NativeWaBaoMemberSource) PrepareWaBaoRequest(ctx context.Context, r *http.Request) (result NativeWaBaoRequest, err error) {
	if s.Sessions == nil || r == nil || r.URL == nil {
		return result, auth.ErrNativeWaBaoDependency
	}
	// Keep the original ordered form bytes, including query/form precedence.
	// The same request is used by the password callback and its first command.
	var body []byte
	if r.Method == http.MethodPost {
		var reader io.ReadCloser
		if r.GetBody != nil {
			reader, err = r.GetBody()
		} else {
			reader = r.Body
		}
		if err != nil || reader == nil {
			if err == nil {
				err = auth.ErrNativeWaBaoDependency
			}
			return result, err
		}
		body, err = io.ReadAll(io.LimitReader(reader, (64<<10)+1))
		closeErr := reader.Close()
		if err != nil {
			return result, err
		}
		if closeErr != nil {
			return result, closeErr
		}
		if len(body) > 64<<10 {
			return result, auth.ErrNativeWaBaoDependency
		}
		saved := bytes.Clone(body)
		r.Body = io.NopCloser(bytes.NewReader(saved))
		r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(saved)), nil }
	}
	if err = r.ParseForm(); err != nil {
		return result, err
	}
	values, err := legacy.ParseRequestValues(r.URL.RawQuery, body, "utf-8")
	if err != nil {
		return result, err
	}
	var sessionCookie *string
	if cookie, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		sessionCookie = &cookie.Value
	}
	session, emit, err := s.Sessions.Open(sessionCookie)
	if err != nil {
		return result, err
	}
	release := session.LockRequest()
	defer func() {
		if err != nil {
			release()
		}
	}()
	page, err := s.Members.resolve(ctx, r, values, session, NativeMemberLayoutNoView)
	if err != nil {
		return result, err
	}
	site := page.envelope.Site
	if site == nil {
		return result, auth.ErrNativeWaBaoDependency
	}
	moneyName, err := auth.GetWAPLang(legacy.TextFromString(site.SiteMoneyName), legacy.TextFromString(page.context.Lang))
	if err != nil {
		return result, err
	}
	waiting, err := s.Members.setting("KL_CheckIPTime")
	if err != nil {
		return result, err
	}
	random, err := legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
	if err != nil {
		return result, err
	}
	result = NativeWaBaoRequest{Context: frontend.ClonePageContext(page.context), Actor: auth.NativeWaBaoActor{SiteID: site.SiteID, Now: page.envelope.RequestTime}, MoneyName: moneyName.String(), WaitingSeconds: waiting.String(), Version: page.display.Ver.String(), PageSize: site.MaxPerPageDefault, Values: values, Filter: page.filter, Cookies: slices.Clone(page.cookies), Denied: page.access != NativeMemberLoginAllowed, Denial: page.message, Release: release}
	result.session, result.resolved, result.members = session, &page, s.Members
	result.visit = &nativeWaBaoVisitOnce{}
	if page.class != nil && page.class.IsModel > 0 {
		result.PageSize = page.class.IsModel
	}
	result.RefreshToken = strconv.Itoa(random.LoginNonce())
	result.Actor.IP, result.Actor.SiteVersion, result.Actor.SiteNickname, result.Actor.MoneyName = page.ip, site.Version, site.Nickname, moneyName.String()
	if page.user != nil && page.access == NativeMemberLoginAllowed {
		if page.envelope.Identity.Member == nil {
			return result, auth.ErrNativeWaBaoDependency
		}
		result.PasswordIdentity = page.envelope.Identity.Member.PasswordIdentity()
		result.Actor.UserID, result.Actor.Money, result.Actor.Nickname = page.user.UserID, page.user.Money, page.user.Nickname
		// This is the boolean overload for visible controls only. Rank loss and
		// rebate also require the separate real password/admin gate service.
		result.Actor.Manager = page.user.UserID != 0 && strings.Contains("||00|01||", "|"+page.user.ManagerLevel+"|")
		if r.Method == http.MethodPost && r.URL.Path == nativeWaBaoPath(frontend.WaBaoDoit) {
			if nativeMemberLoginMissing(s.Actions) {
				return result, auth.ErrNativeWaBaoDependency
			}
			action, e := s.Actions.ReadActionState(ctx, site.SiteID, page.user.UserID)
			if e != nil {
				return result, e
			}
			result.Actor.ActionTime, result.Actor.ActionState, result.Actor.ActionStateRead = action.ActionTime, action.ActionState, true
		}
	}
	if !result.Denied && r.URL.Path == nativeWaBaoPath(frontend.WaBaoIndex) {
		if nativeMemberLoginMissing(s.IndexAds) {
			return result, auth.ErrNativeWaBaoDependency
		}
		result.indexAds, err = s.IndexAds.ReadWaBaoIndexAdvertisements(ctx, result)
		if err != nil {
			return result, err
		}
		if result.indexAds == nil {
			return result, auth.ErrNativeWaBaoDependency
		}
	}
	if emit {
		cookie, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return result, e
		}
		result.Cookies = append(result.Cookies, cookie)
	}
	return result, nil
}
