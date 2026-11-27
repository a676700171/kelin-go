package httpapp

import (
	"context"
	"errors"
	"html"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Bind the existing Go parsers, storage and converters directly. No Page,
// LegacyFlow, HTTP proxy or CLR runtime is constructed here.
func NewNativeMemberRulesFormatting(users repository.Users, pages NativeMemberPages, now func() time.Time) (NativeMemberRulesFormatting, error) {
	if users.DB == nil || users.Timeout <= 0 || pages.Settings == nil || now == nil || pages.Matching.IndexOf == nil || pages.Matching.IndexOfFrom == nil {
		return NativeMemberRulesFormatting{}, ErrNativeMemberRulesFormatting
	}
	cache := &auth.WAPCacheRuntime{Config: pages.Settings.GetAppString, Clock: func() (time.Time, error) { return now(), nil }, IndexOf: pages.Matching.IndexOf}
	cache.Connection = func(instance legacy.Text) (auth.WAPToolConnection, error) {
		configured, err := pages.Settings.GetAppString(legacy.TextFromString("InstanceName"))
		if err != nil || configured.String() != instance.String() {
			return nil, errors.Join(ErrNativeMemberRulesFormatting, err)
		}
		return &repository.WAPBLLConnection{Users: users, Identity: append(legacy.Text{}, instance...)}, nil
	}
	format := NativeMemberRulesFormatting{}
	format.WML = func(ctx context.Context, frame NativeMemberRulesFrame) (*auth.WAPWMLContext, error) {
		if ctx == nil || frame.Request == nil || frame.Site == nil || frame.Request.URL == nil {
			return nil, ErrNativeMemberRulesFormatting
		}
		x := legacy.TextFromString
		w := &auth.WAPWMLContext{Site: frame.Site, Ver: frame.Display.Ver, Lang: frame.Display.Lang, Width: frame.Display.Width,
			DefaultLang: legacy.WAPSiteDefault(frame.Site.Version, 1), SiteID: x(frame.Page.SiteID), ClassID: x(frame.Page.ClassID), SID: x(frame.Page.SID),
			HTTPStart: x("/"), URL: x(frame.Request.URL.RequestURI()), CSS: x(strings.Join(frame.Page.InlineCSS, "\n")),
			UserID: x("0"), Nickname: x("\u6e38\u5ba2"), ManagerLevel: x(""), ParentID: x("0"), SiteUsername: frame.Site.Username,
			SID1: x(""), SID2: x(""), CS: x(""), MyUA: x(""), IP: x(frame.Request.RemoteAddr), UA: x(frame.Request.UserAgent()), Title: x(""),
			ShowLink: x(""), GlobalTop: x(""), GlobalDown: x(""), CityCode: x(""), Timer: x(""), Parameter1: x(""), Parameter2: x(""), Parameter3: x("")}
		if frame.Class != nil {
			w.Class = auth.WAPClassModelFromInfo(frame.Class)
			w.ParentID = x(strconv.FormatInt(frame.Class.ParentID, 10))
		}
		if frame.User != nil {
			model, err := users.GetWAPUserInfo(ctx, frame.User.UserID, frame.User.SiteID, now())
			if err != nil {
				return nil, err
			}
			if model == nil || model.UserID != frame.User.UserID || model.SiteID != frame.Site.SiteID || model.Nickname.String() != frame.User.Nickname || model.ManagerLevel.String() != frame.User.ManagerLevel {
				return nil, ErrNativeMemberRulesFormatting
			}
			w.User, w.UserID, w.Nickname, w.ManagerLevel = model, x(strconv.FormatInt(model.UserID, 10)), model.Nickname, model.ManagerLevel
			w.Money, w.Experience = model.Money, model.Expr
		}
		return w, nil
	}
	format.StepBuilder = func(ctx context.Context, frame NativeMemberRulesFrame) (auth.WAPToWMLSteps, error) {
		if err := cache.Ensure(); err != nil {
			return auth.WAPToWMLSteps{}, err
		}
		return nativeMemberRulesProductionSteps(ctx, frame, pages, cache, now), nil
	}
	// Report actual reached typed conversion errors without fabricating a CLR
	// call stack or exposing request values, SQL, passwords or server paths.
	format.ExceptionText = nativeMemberRulesConfigurationDiagnostic
	return format, nil
}

func nativeMemberRulesConfigurationDiagnostic(err error) (legacy.Text, error) {
	var tail *auth.NativeMemberRulesTail
	if !errors.As(err, &tail) || tail.Cause == nil {
		return nil, ErrNativeMemberRulesFormatting
	}
	typeName, message := "", ""
	switch {
	case errors.Is(tail.Cause, legacy.ErrCLRFormat):
		typeName, message = "System.FormatException", "\u8f93\u5165\u5b57\u7b26\u4e32\u7684\u683c\u5f0f\u4e0d\u6b63\u786e\u3002"
	case errors.Is(tail.Cause, legacy.ErrCLROverflow):
		typeName, message = "System.OverflowException", "\u503c\u5bf9 Int64 \u800c\u8a00\u592a\u5927\u6216\u592a\u5c0f\u3002"
	case errors.Is(tail.Cause, auth.ErrNativeMemberRulesSegment):
		typeName, message = "System.IndexOutOfRangeException", "\u7d22\u5f15\u8d85\u51fa\u4e86\u6570\u7ec4\u754c\u9650\u3002"
	case errors.Is(tail.Cause, legacy.ErrCLRNullString):
		typeName, message = "System.NullReferenceException", "\u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002"
	default:
		return nil, ErrNativeMemberRulesFormatting
	}
	return legacy.TextFromString(typeName + ": " + message), nil
}

func nativeMemberRulesProductionSteps(ctx context.Context, frame NativeMemberRulesFrame, pages NativeMemberPages, cache *auth.WAPCacheRuntime, now func() time.Time) auth.WAPToWMLSteps {
	c, x := pages.Matching, legacy.TextFromString
	userAccess := auth.WAPUserModelAccessors()
	site := func(w *auth.WAPWMLContext) (any, error) { return w.Site, nil }
	user := func(w *auth.WAPWMLContext) (any, error) { return w.User, nil }
	class := func(w *auth.WAPWMLContext) (any, error) { return w.Class, nil }
	className := func(value any) (legacy.Text, error) {
		model, ok := value.(*auth.WAPClassModel)
		if !ok || model == nil {
			return nil, ErrNativeMemberRulesFormatting
		}
		return model.Name, nil
	}
	clock := func() (time.Time, error) { return now().In(legacy.Shanghai()), nil }
	random := func() (auth.WAPChromeRandom, error) { return legacy.NewFrameworkRandom(int32(now().UnixMilli())), nil }
	missingMessage := func(auth.WAPExtendMessageInput, legacy.Text) (legacy.Text, error) {
		return nil, auth.ErrWAPExtendPending
	}
	image := func(value legacy.Text) (legacy.Text, error) {
		return auth.ShowWAPImage(value, auth.WAPImageSteps{Lower: legacy.CLRLowerZhCN, EndsWith: c.EndsWith})
	}
	intText := func(n int64) (legacy.Text, error) { return x(strconv.FormatInt(n, 10)), nil }
	myID := auth.WAPMyIDSteps{Lower: legacy.CLRLowerZhCN, IndexOf: c.IndexOf}
	title := auth.WAPTitleSteps{IndexOf: c.IndexOf, IndexOfFrom: c.IndexOfFrom, StartsWith: c.StartsWith, Lower: legacy.CLRLowerZhCN,
		Query:     func(query legacy.Text) (*auth.WAPTitleDataset, error) { return cache.QueryTitle(ctx, query) },
		ParseDate: auth.ParseWAPTitleDatabaseDate, FormatDate: auth.FormatWAPTitleDate, Site: site,
		UploadPath: func(value any) (legacy.Text, error) { return userAccess.UserText(value, "SaveUpFilesPath") }}
	title.ShowImage = func(value, size, module legacy.Text) (legacy.Text, error) {
		return auth.ShowWAPTitleImage(value, size, module, c.IndexOf, legacy.CLRLowerZhCN)
	}
	title.Special = func(name string, args []legacy.Text) (legacy.Text, error) {
		if name == "a6" {
			return cache.GetTitleCount(ctx, args)
		}
		if name == "a3" && len(args) == 3 {
			return cache.GetTitleWML(ctx, args[0], args[1], args[2], c.IndexOf)
		}
		return nil, auth.ErrWAPTitlePending
	}
	extend := auth.WAPExtendSteps{Now: clock, NewLunar: auth.NewWAPExtendLunar, FormatDate: auth.FormatWAPExtendDateZhCN, NewRandom: random, IndexOf: c.IndexOf,
		Class: class, Site: site, ClassName: className, SiteName: func(value any) (legacy.Text, error) { return userAccess.UserText(value, "sitename") },
		UA: func(legacy.Text, legacy.Text, legacy.Text, legacy.Text, int) (legacy.Text, error) {
			return nil, auth.ErrWAPExtendPending
		},
		VS: func(w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.GetWAPVS(w, auth.WAPVSSteps{IndexOf: c.IndexOf, LatestLayoutOnly: true})
		},
		Nav: func(*auth.WAPWMLContext) (legacy.Text, error) {
			var out strings.Builder
			for _, crumb := range frame.Page.Breadcrumbs {
				out.WriteString(`<a href="` + html.EscapeString(crumb.URL) + `">` + html.EscapeString(crumb.Label) + `</a> `)
			}
			return x(out.String()), nil
		},
		Hello: func() (legacy.Text, error) { return auth.GetWAPHello(clock) },
		Count: func(kind string, owner legacy.Text) (legacy.Text, error) {
			return cache.GetCount(ctx, x(kind), owner, intText)
		},
		Online:   func(kind, owner legacy.Text) (legacy.Text, error) { return cache.GetOnlineCount(ctx, kind, owner) },
		AllCount: func() (legacy.Text, error) { return cache.GetAllCount(ctx, intText) }, Message: missingMessage,
		AutoMessage: func(auth.WAPExtendMessageInput) (legacy.Text, error) { return nil, auth.ErrWAPExtendPending }}
	ubb := auth.WAPUBBSteps{IndexOf: c.IndexOf, Lower: legacy.CLRLowerZhCN, NewRandom: random, ShowImage: image, User: user, Site: site,
		SessionTimeout: func(value any) (int64, error) { return userAccess.UserNumber(value, "SessionTimeout") },
		IDName:         func(value any) (legacy.Text, error) { return userAccess.UserText(value, "idname") },
		SiteVIP:        func(value any) (legacy.Text, error) { return userAccess.UserText(value, "siteVIP") },
		Message:        missingMessage, Friend: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, auth.ErrWAPUBBPending },
		AllowUA: func(legacy.Text) (bool, error) { return false, auth.ErrWAPUBBPending }, AllowIP: func(legacy.Text) (bool, error) { return false, auth.ErrWAPUBBPending },
		CardName: func(owner, ids, lang legacy.Text) (legacy.Text, error) {
			return cache.GetCardIDNames(ctx, owner, ids, lang, myID)
		},
		MyID:    func(id, lang legacy.Text) (legacy.Text, error) { return auth.GetWAPMyID(id, lang, myID) },
		Weather: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, auth.ErrWAPUBBPending },
		Now:     clock, ParseDate: auth.ParseWAPTitleDatabaseDate,
		Countdown: func(time.Time, time.Time) (legacy.Text, error) { return nil, auth.ErrWAPUBBPending }}
	return auth.WAPToWMLSteps{
		StartIntercept: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.StartWAPIntercept(value, w, auth.WAPStartInterceptSteps{Config: func(key string) (legacy.Text, error) { return pages.Settings.GetAppString(x(key)) }, IndexOf: c.IndexOf})
		},
		GetCodeWEB: func(id legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { return cache.GetCodeWEB(ctx, id, w) },
		GetAllMid: func(in auth.WAPMidInput) (legacy.Text, error) {
			return cache.GetAllMid(in, auth.WAPMidSteps{IndexOf: c.IndexOf, IndexOfFrom: c.IndexOfFrom, GetTitle: func(input auth.WAPTitleInput) (legacy.Text, error) { return auth.GetWAPTitle(input, title) }})
		},
		Extend: func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
			return auth.ExtendWAP(value, w, extend)
		},
		UBB:      func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) { return auth.UBBWAP(value, w, ubb) },
		Simplify: legacy.CLRChineseSimplifyZhCN, Traditional: legacy.CLRChineseTraditionalZhCN, IndexOf: c.IndexOf, IncludeBBSReplies: true,
	}
}
