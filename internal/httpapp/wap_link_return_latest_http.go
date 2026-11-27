package httpapp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// City lookup must be a real site-configured owner of the original QQWry data.
// A missing owner is rejected; no empty/fixed city substitute is provided.
type NativeLinkCityLocator interface {
	LocateNativeLinkCity(context.Context, string, legacy.Text) (legacy.Text, error)
}

type NativeWAPLinkReturnLatest struct {
	Flow            LegacyFlow
	Count           NativeLinkCountExecutor
	Binding         NativeMemberVisitBinding
	City            NativeLinkCityLocator
	ApplicationRoot string
	Path            string
	ListPath        string
	HomePath        string
}

// Configure once per process; Count must be the same shared service used by
// member Visit. IPLocation's real appsetting is read by the real city owner.
func NewNativeWAPLinkReturnLatest(flow LegacyFlow, count NativeLinkCountExecutor, binding NativeMemberVisitBinding, root string) (*NativeWAPLinkReturnLatest, error) {
	city, err := NewNativeLinkQQWryCity(flow.WAPSettings, root)
	if err != nil {
		return nil, err
	}
	if nativeMemberLoginMissing(count) || flow.WAPBLL == nil || flow.Now == nil || binding.ServerUUID == "" || binding.Schema == "" || binding.Actor == "" {
		return nil, auth.ErrWAPLinkPending
	}
	return &NativeWAPLinkReturnLatest{Flow: flow, Count: count, Binding: binding, City: city, ApplicationRoot: filepath.Clean(root), Path: "/link/gourl.html", ListPath: "/link/book_list.html", HomePath: "/"}, nil
}

func (f NativeWAPLinkReturnLatest) Serve(c *gin.Context) error {
	if c == nil || c.Request == nil || c.Request.URL == nil || c.Request.Method != http.MethodGet ||
		f.Path != "/link/gourl.html" || c.Request.URL.Path != f.Path || f.Flow.WAPSettings == nil || f.Flow.WAPBLL == nil || f.Flow.Now == nil ||
		nativeMemberLoginMissing(f.Count) || nativeMemberLoginMissing(f.City) || !filepath.IsAbs(f.ApplicationRoot) ||
		f.Binding.ServerUUID == "" || f.Binding.Schema == "" || f.Binding.Actor == "" {
		return auth.ErrWAPLinkPending
	}
	targets, err := auth.NewWAPLinkReturnLatestTargets(f.ListPath, f.HomePath)
	if err != nil {
		return err
	}
	instance, err := f.Flow.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	return f.Flow.withLinkReturnSession(h, func() error {
		state := auth.NewWAPLinkReturnLatestState(instance)
		err := auth.LoadWAPLinkReturnLatest(state, f.bind(c.Request.Context(), h, state, targets))
		if h.ended && errors.Is(err, ErrWAPHomepageResponseEnded) {
			return nil
		}
		return err
	})
}

func (f NativeWAPLinkReturnLatest) bind(ctx context.Context, h *WAPHomepageHTTP, state *auth.WAPLinkReturnLatestState, targets *auth.WAPLinkReturnLatestTargets) auth.WAPLinkReturnLatestSteps {
	x := legacy.TextFromString
	var linkOwner *repository.WAPLinkBLL
	var captured *auth.WAPLinkModel
	var guidCookie *WAPHomepageHTTPResponseCookie
	resolve := func(instance legacy.Text) (any, error) {
		if f.Flow.WAPBLL == nil || f.Flow.WAPBLL.Resolve == nil {
			return nil, auth.ErrWAPLinkPending
		}
		return f.Flow.WAPBLL.Resolve(instance)
	}
	return auth.WAPLinkReturnLatestSteps{
		Targets: targets, QueryGet: linkReturnQueryGet(h),
		ServerVariable: func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "x-up-calling-line-id" {
				return h.asciiHeader("x-up-calling-line-id")
			}
			if name.String() == "REMOTE_ADDR" {
				r, err := h.incoming()
				if err != nil {
					return nil, err
				}
				if _, present := originalIISClientIP(r); !present && r.RemoteAddr == "" {
					return x(""), nil
				}
			}
			return h.ServerVariable(name)
		},
		IsNumeric: legacy.CLRIsNumericZhCN, Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		SessionGet: func(name legacy.Text) (legacy.Text, bool, error) {
			if h.referenceSession == nil {
				return nil, false, auth.ErrWAPLinkPending
			}
			value, ok := h.referenceSession.GetText(name.String())
			return value, ok && value != nil, nil
		},
		SessionSet: func(name, value legacy.Text) error {
			if h.referenceSession == nil || !h.referenceSession.SetText(name.String(), value) {
				return auth.ErrWAPLinkPending
			}
			return nil
		},
		CounterConnection: resolve,
		Increment: func(owner any, id int64) (int64, error) {
			connection, ok := owner.(*repository.WAPBLLConnection)
			if !ok || connection == nil {
				return 0, auth.ErrWAPLinkPending
			}
			return connection.ExecuteWAPLinkReturnQuery(ctx, x("update wap_link set book_re=book_re+1,last_time=getdate() where id="+strconv.FormatInt(id, 10)))
		},
		NewLink: func(instance legacy.Text) (any, error) {
			var err error
			linkOwner, err = f.Flow.WAPBLL.NewLinkBLL(instance)
			return linkOwner, err
		},
		GetModel: func(owner any, id int64) (*auth.WAPLinkReturnLatestRecord, error) {
			if linkOwner == nil || owner != linkOwner {
				return nil, auth.ErrWAPLinkPending
			}
			model, err := linkOwner.GetLatestModel(ctx, id)
			if err != nil || model == nil {
				return nil, err
			}
			if model.ID != id || model.ClassID < 0 || model.RedirectURL == nil {
				return nil, fmt.Errorf("%w: latest gourl loaded model identity", auth.ErrWAPLinkPending)
			}
			copy := *model
			copy.Title = append(legacy.Text{}, model.Title...)
			copy.RedirectURL = append(legacy.Text{}, model.RedirectURL...)
			captured = &copy
			return &auth.WAPLinkReturnLatestRecord{ID: copy.ID, ClassID: copy.ClassID, Title: copy.Title, RedirectURL: copy.RedirectURL}, nil
		},
		NowText: func() (legacy.Text, error) {
			value, err := legacy.CLRBusinessDateTime(f.Flow.Now().In(legacy.Shanghai()), 2)
			if err != nil {
				return nil, err
			}
			return legacy.FormatCLRVisitGeneralDateZhCN(value)
		},
		GUIDCookie: func() (legacy.Text, bool, error) {
			cookie, err := h.RequestCookie(x("GUID"))
			if err != nil || cookie == nil {
				return nil, false, err
			}
			if cookie.Value == nil {
				return nil, false, auth.ErrWAPLinkPending
			}
			value, err := cookie.Value()
			return value, true, err
		},
		Left: func(v legacy.Text, n int32) (legacy.Text, error) {
			if n < 0 {
				return nil, auth.ErrWAPLinkPending
			}
			return nativeMemberVisitLeft(v, int(n)), nil
		},
		NewGUID: func() (legacy.Text, error) {
			g, err := legacy.NewSQLGUID(nil)
			if err != nil {
				return nil, err
			}
			return x(fmt.Sprintf("%02x%02x%02x%02x-%02x%02x-%02x%02x-%02x%02x-%02x%02x%02x%02x%02x%02x", g[3], g[2], g[1], g[0], g[5], g[4], g[7], g[6], g[8], g[9], g[10], g[11], g[12], g[13], g[14], g[15])), nil
		},
		GUIDStamp: func() (legacy.Text, error) { return x(f.Flow.Now().In(legacy.Shanghai()).Format("02150405")), nil },
		ExpireGUIDOneYear: func() error {
			now := f.Flow.Now().In(legacy.Shanghai())
			expires := now.AddDate(1, 0, 0)
			if expires.Month() != now.Month() {
				expires = expires.AddDate(0, 0, -1)
			}
			guidCookie = &WAPHomepageHTTPResponseCookie{Name: x("GUID"), Expires: &expires}
			return h.AddResponseCookie(guidCookie)
		},
		SetGUIDValue: func(value legacy.Text) error {
			if guidCookie == nil {
				return auth.ErrWAPLinkPending
			}
			cookie, err := h.responseCookie(x("GUID"))
			if err != nil {
				return err
			}
			return cookie.SetValue(value)
		},
		MapRoot: func() (legacy.Text, error) { return x(f.ApplicationRoot), nil },
		CityMapPath: func(root legacy.Text) (legacy.Text, error) {
			if root.String() != f.ApplicationRoot {
				return nil, auth.ErrWAPLinkPending
			}
			return x(filepath.Join(f.ApplicationRoot, "visiteCount", "QQWry.Dat")), nil
		},
		LocateCity: func(path, ip legacy.Text) (legacy.Text, error) {
			if nativeMemberLoginMissing(f.City) {
				return nil, auth.ErrWAPLinkPending
			}
			return f.City.LocateNativeLinkCity(ctx, path.String(), ip)
		},
		RequestURL: func() (legacy.Text, error) { return nativeLinkReturnLatestURL(h) },
		SaveCount: func(in auth.WAPLinkReturnLatestCount) error {
			if captured == nil || in.LinkID != captured.ID || in.ClassID.String() != strconv.FormatInt(captured.ClassID, 10) || in.MemberID != 0 || in.Elapsed != 0 || in.Platform.String() != "wap" {
				return auth.ErrWAPLinkPending
			}
			out, err := f.Count.ExecuteNativeLinkCount(ctx, f.Binding, NativeLinkCountFrame{SiteID: in.SiteID, LinkID: captured.ID, ClassID: captured.ClassID, URL: in.URL, WelcomeURL: in.Referer, UA: in.UA, IP: in.IP, UserStartTime: in.UserStartTime, Host: in.Host, Mobile: in.Mobile, GUID: in.GUID, City: in.City, Title: in.Title})
			if err != nil {
				return err
			}
			if !out.Returned {
				return ErrNativeMemberVisitUnconfirmed
			}
			return nil
		},
		ClassConnection: resolve,
		ReadClass: func(owner any, id int64) (*auth.WAPLinkReturnLatestClass, error) {
			connection, ok := owner.(*repository.WAPBLLConnection)
			if !ok || connection == nil || captured == nil || id != captured.ClassID {
				return nil, auth.ErrWAPLinkPending
			}
			return connection.ReadWAPLinkReturnLatestClass(ctx, id)
		},
		SiteDefault: func(value legacy.Text, slot int64) (legacy.Text, error) {
			if slot != 5 {
				return nil, auth.ErrWAPLinkPending
			}
			return legacy.WAPSiteDefault(value, 5), nil
		},
		ClearCookie: func(name legacy.Text) error {
			cookie, err := h.responseCookie(name)
			if err != nil {
				return err
			}
			return cookie.SetValue(x(""))
		},
		StartsWith: auth.NewWAPCultureSteps(f.Flow.Culture).StartsWith,
		Redirect:   h.Redirect,
		IsPending: func(err error) bool {
			return bookEndDownPending(err, auth.ErrWAPLinkPending, auth.ErrWAPLinkPending, nil) || errors.Is(err, ErrNativeMemberVisitUnavailable) ||
				errors.Is(err, repository.ErrNativeMemberCountRepairUnavailable) || errors.Is(err, repository.ErrNativeMemberCountUnavailable)
		},
		IsTerminal: func(err error) bool { return errors.Is(err, ErrWAPHomepageResponseEnded) },
	}
}

// Latest GetUrl uses SERVER_NAME/PORT rather than HTTP_HOST verbatim; HTTPS
// still retains :443 because only port80 is omitted. QueryString.ToString is
// the original Unicode encoding/order helper, not Go url.Values.Encode.
func nativeLinkReturnLatestURL(h *WAPHomepageHTTP) (legacy.Text, error) {
	r, err := h.incoming()
	if err != nil {
		return nil, err
	}
	if r.URL == nil {
		return nil, legacy.ErrCLRNullString
	}
	host := r.Host
	port := "80"
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
		port = "443"
	}
	if name, p, err := net.SplitHostPort(host); err == nil {
		host, port = name, p
	} else if strings.HasPrefix(host, "[") {
		return nil, wapHomepageHTTPPending("latest gourl SERVER_NAME IPv6 profile")
	}
	if host == "" || strings.ContainsAny(host, "\x00\r\n/?#@") {
		return nil, wapHomepageHTTPPending("latest gourl SERVER_NAME")
	}
	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 || strings.Contains(host, ":") {
		return nil, wapHomepageHTTPPending("latest gourl SERVER_NAME/PORT profile")
	}
	path, err := h.Path()
	if err != nil {
		return nil, err
	}
	query, err := legacy.ParseQueryStringText(r.URL.RawQuery, "utf-8")
	if err != nil {
		return nil, err
	}
	value := scheme + host
	if port != "80" {
		value += ":" + port
	}
	value += path.String() + "?" + query.String()
	return legacy.TextFromString(value).Replace("'", "’"), nil
}
