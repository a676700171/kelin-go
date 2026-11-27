package httpapp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func wapRenderPending(stage error, name string) error { return fmt.Errorf("%w: %s", stage, name) }

// Bind real model/culture/clock/Random/Lunar and fixed UBB algorithms. Storage,
// filtering and dynamic helpers are never represented by successful stubs.
func (f LegacyFlow) wapRendering(ctx context.Context) auth.WAPRenderSteps {
	c := auth.NewWAPCultureSteps(f.Culture)
	u := auth.WAPUserModelAccessors()
	userText := func(name string) func(any) (legacy.Text, error) {
		return func(v any) (legacy.Text, error) { return u.UserText(v, name) }
	}
	userNumber := func(name string) func(any) (int64, error) {
		return func(v any) (int64, error) { return u.UserNumber(v, name) }
	}
	site := func(w *auth.WAPWMLContext) (any, error) {
		if w == nil {
			return nil, legacy.ErrCLRNullString
		}
		return w.Site, nil
	}
	user := func(w *auth.WAPWMLContext) (any, error) {
		if w == nil {
			return nil, legacy.ErrCLRNullString
		}
		return w.User, nil
	}
	class := func(w *auth.WAPWMLContext) (any, error) {
		if w == nil {
			return nil, legacy.ErrCLRNullString
		}
		return w.Class, nil
	}
	className := func(v any) (legacy.Text, error) {
		if v == nil {
			return nil, legacy.ErrCLRNullString
		}
		m, ok := v.(*auth.WAPClassModel)
		if !ok {
			return nil, wapRenderPending(auth.ErrWAPChromeDependencies, "complete class_Model")
		}
		if m == nil {
			return nil, legacy.ErrCLRNullString
		}
		return m.Name, nil
	}
	now := func() (time.Time, error) {
		if f.Now == nil {
			return time.Time{}, wapRenderPending(auth.ErrWAPExtendPending, "DateTime.Now")
		}
		return f.Now().In(legacy.Shanghai()), nil
	}
	random := func() (auth.WAPChromeRandom, error) { return f.newWAPRandom() }
	message := func(stage error) func(auth.WAPExtendMessageInput, legacy.Text) (legacy.Text, error) {
		return func(auth.WAPExtendMessageInput, legacy.Text) (legacy.Text, error) {
			return nil, wapRenderPending(stage, "GetMessage")
		}
	}
	image := func(v legacy.Text) (legacy.Text, error) {
		return auth.ShowWAPImage(v, auth.WAPImageSteps{Lower: legacy.CLRLowerZhCN, EndsWith: c.EndsWith})
	}
	allowUA, allowIP := f.wapMobileAccess()
	access := func(check func(legacy.Text) (bool, error)) func(legacy.Text) (bool, error) {
		return func(value legacy.Text) (bool, error) {
			allowed, err := check(value)
			if errors.Is(err, auth.ErrWAPLoadBodyPending) {
				return false, fmt.Errorf("%w: mobile access: %w", auth.ErrWAPUBBPending, err)
			}
			return allowed, err
		}
	}
	p := auth.WAPRenderSteps{Cache: f.WAPCache, Culture: c, IncludeBBSReplies: true, LatestLayoutOnly: f.LatestLayoutOnly,
		LayoutRe: func(source legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.RewriteWAPLayoutReLink(source, w, auth.WAPLayoutReLinkSteps{
				IndexOf: c.IndexOf,
				Rewrite: func() (legacy.Text, error) {
					if f.WAPSettings == nil {
						return nil, wapRenderPending(auth.ErrWAPUBBPending, "layout re appSettings")
					}
					return f.WAPSettings.GetAppString(legacy.TextFromString("ISAPI_Rewrite3_Open"))
				},
			})
		},
		CodeWEB: func(id legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return f.WAPCache.GetCodeWEB(ctx, id, w)
		},
		Chrome: auth.WAPChromeSteps{NewRandom: random, IndexOf: c.IndexOf, StartsWith: c.StartsWith,
			OwnerID: userNumber("userid"), Nickname: userText("nickname"), SiteName: userText("sitename"), ClassName: className},
		Intercept: auth.WAPStartInterceptSteps{IndexOf: c.IndexOf, Config: func(name string) (legacy.Text, error) {
			if f.WAPSettings == nil {
				return nil, wapRenderPending(auth.ErrWAPStartInterceptPending, "appSettings")
			}
			return f.WAPSettings.GetAppString(legacy.TextFromString(name))
		}},
		Mid: auth.WAPMidSteps{IndexOf: c.IndexOf, IndexOfFrom: c.IndexOfFrom},
		Title: auth.WAPTitleSteps{IndexOf: c.IndexOf, IndexOfFrom: c.IndexOfFrom, StartsWith: c.StartsWith, Lower: legacy.CLRLowerZhCN,
			Query:     func(sql legacy.Text) (*auth.WAPTitleDataset, error) { return f.WAPCache.QueryTitle(ctx, sql) },
			ParseDate: auth.ParseWAPTitleDatabaseDate, FormatDate: auth.FormatWAPTitleDate, Site: site, UploadPath: userText("SaveUpFilesPath")},
		Extend: auth.WAPExtendSteps{Now: now, NewLunar: auth.NewWAPExtendLunar, FormatDate: auth.FormatWAPExtendDateZhCN,
			LayoutUI: func(v legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				return auth.RenderWAPLayoutUI(v, w, c)
			},
			NewRandom: random, IndexOf: c.IndexOf, Class: class, Site: site, ClassName: className, SiteName: userText("sitename"),
			UA: f.wapUserAgent(ctx),
			VS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
				return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: c.IndexOf, LatestLayoutOnly: f.LatestLayoutOnly})
			},
			Nav:   func(w *auth.WAPWMLContext) (legacy.Text, error) { return f.wapNavigation(ctx, w) },
			Hello: func() (legacy.Text, error) { return auth.GetWAPHello(now) },
			Count: func(kind string, site legacy.Text) (legacy.Text, error) {
				return f.wapCount(ctx, kind, site)
			},
			Online: func(kind, site legacy.Text) (legacy.Text, error) {
				value, err := f.WAPCache.GetOnlineCount(ctx, kind, site)
				if errors.Is(err, auth.ErrWAPOnlineCountPending) || errors.Is(err, auth.ErrWAPLoadInputPending) {
					return nil, fmt.Errorf("%w: GetOnlineCount: %w", auth.ErrWAPExtendPending, err)
				}
				return value, err
			},
			AllCount: func() (legacy.Text, error) { return f.wapAllCount(ctx) },
			Message:  message(auth.ErrWAPExtendPending),
			AutoMessage: func(auth.WAPExtendMessageInput) (legacy.Text, error) {
				return nil, wapRenderPending(auth.ErrWAPExtendPending, "GetAutoMessage")
			}},
		UBB: auth.WAPUBBSteps{IndexOf: c.IndexOf, Lower: legacy.CLRLowerZhCN, NewRandom: random, ShowImage: image,
			User: user, Site: site, SessionTimeout: userNumber("SessionTimeout"), IDName: userText("idname"), SiteVIP: userText("siteVIP"),
			Message: message(auth.ErrWAPUBBPending),
			Friend: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
				return nil, wapRenderPending(auth.ErrWAPUBBPending, "GetFriendCount")
			},
			AllowUA: access(allowUA),
			AllowIP: access(allowIP),
			CardName: func(site, ids, lang legacy.Text) (legacy.Text, error) {
				value, err := f.WAPCache.GetCardIDNames(ctx, site, ids, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: c.IndexOf})
				if errors.Is(err, auth.ErrWAPCardIDNamesPending) || errors.Is(err, auth.ErrWAPMyIDPending) || errors.Is(err, auth.ErrWAPLoadInputPending) {
					return nil, fmt.Errorf("%w: GetCardIDNameFormID_multiple: %w", auth.ErrWAPUBBPending, err)
				}
				return value, err
			},
			MyID: func(id, lang legacy.Text) (legacy.Text, error) {
				value, err := auth.GetWAPMyID(id, lang, auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: c.IndexOf})
				if errors.Is(err, auth.ErrWAPMyIDPending) {
					return nil, fmt.Errorf("%w: GetMyID: %w", auth.ErrWAPUBBPending, err)
				}
				return value, err
			},
			Weather: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
				return nil, wapRenderPending(auth.ErrWAPUBBPending, "GetWeatherShowIndex")
			},
			Now: func() (time.Time, error) {
				if f.Now == nil {
					return time.Time{}, wapRenderPending(auth.ErrWAPUBBPending, "DateTime.Now")
				}
				return now()
			},
			ParseDate: func(legacy.Text) (time.Time, error) {
				return time.Time{}, wapRenderPending(auth.ErrWAPUBBPending, "DateTime.Parse")
			},
			Countdown: func(time.Time, time.Time) (legacy.Text, error) {
				return nil, wapRenderPending(auth.ErrWAPUBBPending, "countdown Double.ToString")
			}},
	}
	p.Title.ShowImage = func(v, size, module legacy.Text) (legacy.Text, error) {
		return auth.ShowWAPTitleImage(v, size, module, c.IndexOf, legacy.CLRLowerZhCN)
	}
	p.Title.Special = func(name string, args []legacy.Text) (legacy.Text, error) {
		if name == "a6" {
			return f.WAPCache.GetTitleCount(ctx, args)
		}
		if name != "a3" || len(args) != 3 {
			return nil, wapRenderPending(auth.ErrWAPTitlePending, "specialized content helper")
		}
		return f.WAPCache.GetTitleWML(ctx, args[0], args[1], args[2], c.IndexOf)
	}
	return p
}
