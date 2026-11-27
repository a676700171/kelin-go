package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const NativeMemberUAListPath = "/wapstyle/mobileua.html"
const NativeMemberUAViewPath = "/wapstyle/mobileua_view.html"
const NativeMemberUAAddPath = "/wapstyle/mobileua_add.html"

type NativeMemberUAStore interface {
	ReadModel(context.Context, int64) (*auth.NativeMemberUA, error)
	Count(context.Context, repository.NativeMemberUAFilter) (int64, error)
	List(context.Context, repository.NativeMemberUAFilter, int64, int64, int64) ([]auth.NativeMemberUA, error)
	Grouped(context.Context, legacy.Text) ([]auth.NativeMemberUA, error)
	FastBrand(context.Context, legacy.Text) ([]auth.NativeMemberUA, error)
	CurrentText(context.Context, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	Options(context.Context) (repository.NativeMemberUAOptions, error)
	Select(context.Context, int64, int64, int64) (repository.NativeMemberUserInfoReceipt, error)
	Add(context.Context, auth.NativeMemberUA) (repository.NativeMemberUserInfoReceipt, error)
}
type NativeMemberUAFastGroup struct {
	NameCN, NameEN string
	Rows           []auth.NativeMemberUA
}
type NativeMemberUACommandForm struct {
	ActionURL    string
	HiddenFields []frontend.NativeHiddenField
}
type NativeMemberUAResult struct {
	Page                                                                      frontend.PageContext
	CustomLayout                                                              *frontend.NativePageLayout
	Kind, Outcome, PendingReason, Key, Type, BackURL, AutoMobile, PageVersion string
	Status                                                                    int
	SetCookies                                                                []string
	CurrentMobile                                                             frontend.BookViewContent
	Model                                                                     *auth.NativeMemberUA
	Rows                                                                      []auth.NativeMemberUA
	Filter                                                                    repository.NativeMemberUAFilter
	Fast                                                                      []NativeMemberUAFastGroup
	FastExtras                                                                [][2]string
	ScreenMarkers                                                             []int
	Total, PageSize, CurrentPage, Index                                       int64
	TopPager, BottomPager                                                     legacy.Text
	Options                                                                   repository.NativeMemberUAOptions
	Form                                                                      *NativeMemberUACommandForm
	SelectScreen, SelectFullWidth, Unset                                      *frontend.BookListLink
	Actions                                                                   []frontend.BookListLink
	TimerURL                                                                  string
	TimerSeconds                                                              int
	TextTail                                                                  *frontend.MemberProfileViewTextTail
	RedirectURL                                                               string
	Receipts                                                                  []repository.NativeMemberUserInfoReceipt
	CommonEffects                                                             *NativeMemberCommonResult
}
type NativeMemberUAOperationError struct {
	Stage          string
	CommonEffects  *NativeMemberCommonResult
	Receipts       []repository.NativeMemberUserInfoReceipt
	RetryForbidden bool
	Cause          error
}

func (e *NativeMemberUAOperationError) Error() string {
	return "native UA operation failed at " + e.Stage
}
func (e *NativeMemberUAOperationError) Unwrap() error { return e.Cause }

type NativeMemberUAService struct {
	Base   NativeMemberProfileViewService
	Store  NativeMemberUAStore
	Routes map[string]bool
}

var _ NativeMemberUAStore = repository.NativeMemberUARepository{}

func nativeMemberUAPrincipal(page nativeMemberResolvedPage) (int64, string) {
	if page.envelope.Identity.Member == nil {
		return 0, ""
	}
	return page.envelope.Identity.Member.Record().UserID, page.envelope.Identity.Member.SID1().String()
}
func (s NativeMemberUAService) form(f nativeProfileViewFrame) *NativeMemberUACommandForm {
	if !s.Routes[NativeMemberUAAddPath] {
		return nil
	}
	return &NativeMemberUACommandForm{ActionURL: NativeMemberUAAddPath, HiddenFields: []frontend.NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "id", Value: ""}, {Name: "classid", Value: f.page.context.ClassID}, {Name: "siteid", Value: f.page.context.SiteID}, {Name: "backurl", Value: f.back}, {Name: "sid", Value: f.page.context.SID}}}
}
func (s NativeMemberUAService) selection(f nativeProfileViewFrame, key, id, width string) *frontend.BookListLink {
	args := map[string]string{"action": "OK", "id": id, "backurl": f.back}
	if id != "0" {
		args["type"] = "1"
	}
	if width != "" {
		args["width"] = width
	}
	link := s.link(f, key, NativeMemberUAViewPath, args)
	return &link
}
func (s NativeMemberUAService) link(f nativeProfileViewFrame, key, path string, params map[string]string) frontend.BookListLink {
	if !s.Routes[path] {
		return frontend.BookListLink{Key: key, Label: key, PendingReason: "native registrar is not bound for " + path}
	}
	return nativeProfileViewLink(f.page.context, key, path, params, false)
}
func (s NativeMemberUAService) redirect(f nativeProfileViewFrame, ua, width string) (string, error) {
	_, sid1 := nativeMemberUAPrincipal(f.page)
	sid := strings.Join([]string{sid1, f.page.display.Ver.String(), f.page.envelope.SIDFields.CS.String(), f.page.display.Lang.String(), ua, width}, "-")
	u, err := url.Parse(f.back)
	if err != nil || !s.Routes[u.Path] {
		return "", ErrNativeMemberProfilePage
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return "", err
	}
	q.Set("sid", sid)
	u.RawQuery = q.Encode()
	return frontend.NativePageURL(u.String())
}
func (s NativeMemberUAService) load(ctx context.Context, r *http.Request, kind, path string) (out NativeMemberUAResult, err error) {
	progress := &NativeMemberUAOperationError{Stage: "request"}
	release := func() {}
	defer func() {
		defer release()
		if err != nil {
			progress.Cause = err
			progress.Receipts = slices.Clone(out.Receipts)
			if progress.CommonEffects != nil {
				progress.RetryForbidden = progress.RetryForbidden || progress.CommonEffects.RetryForbidden
				for _, receipt := range progress.CommonEffects.Receipts {
					progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
				}
			}
			for _, receipt := range out.Receipts {
				progress.RetryForbidden = progress.RetryForbidden || receipt.Attempted
			}
			err = progress
			out = NativeMemberUAResult{}
		}
	}()
	if nativeMemberLoginMissing(s.Store) {
		return out, repository.ErrNativeMemberUserInfo
	}
	f, unlock, err := s.Base.openWithDefault(ctx, r, path, "wapindex.aspx")
	release = unlock
	if err != nil {
		return out, err
	}
	progress.CommonEffects = &f.page.effects
	out = NativeMemberUAResult{Page: f.page.context, CustomLayout: f.page.layout, Kind: kind, Outcome: "PENDING", Status: http.StatusOK, SetCookies: slices.Clone(f.cookies), BackURL: f.back, PageVersion: f.page.display.Ver.String(), CommonEffects: &f.page.effects}
	if f.page.display.Ver.String() == "1" {
		out.TextTail = nativeProfileSourceTextTail()
	}
	if f.page.access != NativeMemberLoginAllowed {
		out.Outcome, out.Status = "DENIED", http.StatusForbidden
		return out, nil
	}
	value := func(name string) (legacy.Text, error) {
		return legacy.NativeMemberRequestValue(f.values, name, f.page.filter)
	}
	pendingNumeric := func(cause error) bool {
		if !errors.Is(cause, repository.ErrNativeMemberUANumericPending) {
			return false
		}
		out.Rows = nil
		out.PendingReason = "original UA SQL width/height numeric domain is not admitted"
		return true
	}
	action, err := value("action")
	if err != nil {
		return out, err
	}
	key, err := value("key")
	if err != nil {
		return out, err
	}
	out.Key = key.String()
	out.Actions = []frontend.BookListLink{s.link(f, "source", strings.Split(f.back, "?")[0], nil), s.link(f, "home", "/wapindex.html", map[string]string{"classid": "0"})}
	out.Actions[0].URL = f.back
	if !s.Routes[strings.Split(f.back, "?")[0]] {
		out.Actions[0].URL = ""
	}
	if kind == "list" {
		if action.String() == "godel" {
			out.PendingReason = "original godel branch produces no list owner"
			return out, nil
		}
		typ, err := value("totype")
		if err != nil {
			return out, err
		}
		filter := repository.NativeMemberUAFilter{Key: key}
		for _, field := range []struct {
			name string
			dest *legacy.Text
		}{{"tonamecn", &filter.NameCN}, {"tonameen", &filter.NameEN}, {"towidthpx", &filter.Width}, {"toheightpx", &filter.Height}, {"toosystem", &filter.OSystem}} {
			*field.dest, err = value(field.name)
			if err != nil {
				return out, err
			}
		}
		out.Filter = filter
		if len(typ) == 0 {
			typ = legacy.TextFromString("4")
		}
		out.Type = typ.String()
		out.PageSize = f.page.envelope.Site.MaxPerPageDefault
		if out.PageSize < 1 || out.PageSize > 2147483647 {
			return out, legacy.ErrCLROverflow
		}
		total, err := value("gettotal")
		if err != nil {
			return out, err
		}
		if len(total) > 0 {
			out.Total, err = legacy.ParseCLRInt64ZhCN(total)
			if err != nil {
				return out, err
			}
		} else if out.Type == "0" {
			progress.Stage = "original UA filtered count"
			out.Total, err = s.Store.Count(ctx, filter)
			if pendingNumeric(err) {
				return out, nil
			}
			if err != nil {
				return out, err
			}
		}
		out.CurrentPage = 1
		page, err := value("page")
		if err != nil {
			return out, err
		}
		if len(page) > 0 {
			out.CurrentPage, err = legacy.ParseCLRInt64ZhCN(page)
			if err != nil {
				return out, err
			}
		}
		out.CurrentPage, err = auth.WAPCheckCurrentPage(out.Total, out.PageSize, out.CurrentPage)
		if err != nil {
			return out, err
		}
		if out.Total > 2147483647 || out.Total < 0 {
			return out, legacy.ErrCLROverflow
		}
		out.Index = out.PageSize * (out.CurrentPage - 1)
		pageURL := nativeMemberUAListPageURL(out)
		out.TopPager, err = auth.WAPReferenceGetPageLinkShowTOP(f.page.display.Ver, f.page.display.Lang, out.Total, out.PageSize, out.CurrentPage, legacy.TextFromString(pageURL))
		if err != nil {
			return out, err
		}
		out.BottomPager, err = auth.WAPReferenceGetPageLink(f.page.display.Ver, f.page.display.Lang, out.Total, out.PageSize, out.CurrentPage, legacy.TextFromString(pageURL))
		if err != nil {
			return out, err
		}
		progress.Stage = "original UA generic/grouped read"
		if out.Type == "1" || out.Type == "2" || out.Type == "3" {
			out.Rows, err = s.Store.Grouped(ctx, typ)
		} else {
			out.Rows, err = s.Store.List(ctx, filter, out.PageSize, out.CurrentPage, out.Total)
		}
		if pendingNumeric(err) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		progress.Stage = "original GetUAUBB current read"
		current, err := s.Store.CurrentText(ctx, f.page.myUA, f.page.display.Lang, legacy.TextFromString(f.page.context.SID))
		if err != nil {
			return out, err
		}
		out.CurrentMobile, err = nativeProfileViewSignature(ctx, current.String())
		if err != nil {
			return out, err
		}
		auto, err := auth.NativeMemberUAAuto(legacy.TextFromString(r.UserAgent()))
		if err != nil {
			return out, err
		}
		out.AutoMobile = auto.String()
		if len(key) == 0 {
			out.Key = auto.String()
		}
		out.Unset = s.selection(f, "unset", "0", "")
		if out.Type == "2" {
			portrait, landscape := false, false
			out.ScreenMarkers = make([]int, len(out.Rows))
			for i, row := range out.Rows {
				for orientation := 0; orientation < 2; orientation++ {
					if orientation == 0 && portrait || orientation == 1 && landscape {
						continue
					}
					w, e := legacy.ParseCLRInt64ZhCN(row.NameCN)
					if e != nil {
						return out, e
					}
					if w < -2147483648 || w > 2147483647 {
						return out, legacy.ErrCLROverflow
					}
					h, e := legacy.ParseCLRInt64ZhCN(row.NameEN)
					if e != nil {
						return out, e
					}
					if orientation == 0 && w < h {
						portrait = true
						out.ScreenMarkers[i] |= 1
					}
					if orientation == 1 && w > h {
						landscape = true
						out.ScreenMarkers[i] |= 2
					}
				}
			}
		}
		if out.Type == "4" {
			for _, brand := range []struct{ cn, en string }{{"\u8bfa\u57fa\u4e9a", "NOKIA"}, {"\u7d22\u7231", "SonyEricsson"}, {"\u6469\u6258\u7f57\u62c9", "MOTOROLA"}, {"\u591a\u666e\u8fbe", "DOPOD"}, {"\u4e09\u661f", "SAMSUNG"}} {
				progress.Stage = "original GetMobileFast " + brand.en
				rows, err := s.Store.FastBrand(ctx, legacy.TextFromString(brand.cn))
				if err != nil {
					return out, err
				}
				out.Rows = rows
				out.Fast = append(out.Fast, NativeMemberUAFastGroup{NameCN: brand.cn, NameEN: brand.en, Rows: rows})
			}
			out.FastExtras = [][2]string{{"OPPO", "OPPO"}, {"HTC", "HTC"}, {"\u897f\u95e8\u5b50", "SIEMENS"}, {"\u91d1\u7acb", "GIONEE"}, {"\u5929\u8bed", "K-TOUCH"}, {"\u590f\u65b0", "AMOI"}, {"\u590f\u666e", "SHARP"}, {"\u8054\u60f3", "LENOVO"}}
		}
		out.Actions = append(out.Actions, s.link(f, "add", NativeMemberUAAddPath, map[string]string{"backurl": f.back}))
		out.Outcome = "READY_SOURCE"
		return out, nil
	}
	if kind == "view" {
		id, err := value("id")
		if err != nil {
			return out, err
		}
		typ, err := value("type")
		if err != nil {
			return out, err
		}
		out.Type = typ.String()
		user, _ := nativeMemberUAPrincipal(f.page)
		if id.String() == "0" {
			if user != 0 {
				progress.Stage = "original member UA unset"
				receipt, e := s.Store.Select(ctx, f.page.envelope.Site.SiteID, user, 0)
				out.Receipts = append(out.Receipts, receipt)
				if e != nil {
					return out, e
				}
				if !nativeUserInfoReceiptReturned(receipt) {
					return out, repository.ErrNativeMemberUserInfo
				}
			}
			out.RedirectURL, err = s.redirect(f, "0", f.page.display.Width.String())
			if err != nil {
				out.PendingReason = "source return registrar is not bound after reached unset"
				return out, nil
			}
			out.Outcome, out.Status = "REDIRECT", http.StatusFound
			return out, nil
		}
		number, err := legacy.ParseCLRInt64ZhCN(id)
		if err != nil {
			return out, err
		}
		progress.Stage = "original UA GetModel"
		model, err := s.Store.ReadModel(ctx, number)
		if err != nil {
			return out, err
		}
		if model == nil {
			out.Outcome, out.Status = "NOT_FOUND", http.StatusNotFound
			return out, nil
		}
		copy := *model
		model = &copy
		out.Model = model
		if action.String() == "OK" {
			width, err := value("width")
			if err != nil {
				return out, err
			}
			if width.String() == "0" {
				model.WidthPX = 0
			}
			if out.Type == "1" {
				out.Type = model.Mode.String()
			} else {
				out.Type = model.OSystem.String()
			}
			if user != 0 && auth.NativeMemberProfileSourceNumeric(id) {
				progress.Stage = "original member UA select"
				receipt, e := s.Store.Select(ctx, f.page.envelope.Site.SiteID, user, model.ID)
				out.Receipts = append(out.Receipts, receipt)
				if e != nil {
					return out, e
				}
				if !nativeUserInfoReceiptReturned(receipt) {
					return out, repository.ErrNativeMemberUserInfo
				}
			}
			out.RedirectURL, err = s.redirect(f, strconv.FormatInt(model.ID, 10), strconv.FormatInt(model.WidthPX, 10))
			if err != nil {
				out.PendingReason = "source return registrar is not bound after reached select"
				return out, nil
			}
			out.Outcome, out.Status = "REDIRECT", http.StatusFound
			return out, nil
		}
		out.SelectScreen = s.selection(f, "select-screen", strconv.FormatInt(model.ID, 10), "")
		out.SelectFullWidth = s.selection(f, "select-full-width", strconv.FormatInt(model.ID, 10), "0")
		out.TimerURL, err = s.redirect(f, strconv.FormatInt(model.ID, 10), f.page.display.Width.String())
		if err != nil {
			out.TimerURL = ""
			out.PendingReason = "original 30-second timer return registrar is not bound"
		}
		out.TimerSeconds = 30
		out.Actions = append(out.Actions, s.link(f, "correct", "/wapstyle/mobileua_mod.html", map[string]string{"id": strconv.FormatInt(model.ID, 10), "backurl": f.back}), s.link(f, "reselect", NativeMemberUAListPath, map[string]string{"action": "OK", "key": out.Key, "backurl": f.back}))
		out.Outcome = "READY_SOURCE"
		return out, nil
	}
	if kind == "add" {
		progress.Stage = "original UA four option-category reads"
		out.Options, err = s.Store.Options(ctx)
		if err != nil {
			return out, err
		}
		model := auth.NativeMemberUA{}
		out.Model = &model
		if action.String() != "gomod" {
			out.Form = s.form(f)
			if out.Form == nil {
				out.PendingReason = "native UA add registrar/form is not bound"
			}
			out.Outcome = "READY_SOURCE"
			return out, nil
		}
		var input auth.NativeMemberUAAddInput
		for _, field := range []struct {
			name string
			dest *legacy.Text
		}{{"series", &input.Series}, {"osystem", &input.OSystem}, {"version", &input.Version}, {"namecn", &input.NameCN}, {"nameen", &input.NameEN}, {"mode", &input.Mode}, {"showindex", &input.ShowIndex}, {"remark", &input.Remark}, {"screen", &input.Screen}} {
			*field.dest, err = value(field.name)
			if err != nil {
				return out, err
			}
		}
		user, _ := nativeMemberUAPrincipal(f.page)
		manager := legacy.Text{}
		if f.page.user != nil {
			manager = legacy.TextFromString(f.page.user.ManagerLevel)
		}
		progress.Stage = "original UA input normalization"
		model, invalid, err := auth.PlanNativeMemberUAAdd(input, f.page.envelope.Site.SiteID, user, manager, s.Base.Now())
		if err != nil {
			return out, err
		}
		out.Model = &model
		if invalid {
			out.Outcome = "INVALID_PARAMETER"
			out.Form = s.form(f)
			return out, nil
		}
		progress.Stage = "original UA Add"
		receipt, e := s.Store.Add(ctx, model)
		out.Receipts = append(out.Receipts, receipt)
		if e != nil {
			return out, e
		}
		if !nativeUserInfoReceiptReturned(receipt) {
			return out, repository.ErrNativeMemberUserInfo
		}
		out.Outcome = "COMMITTED"
		return out, nil
	}
	return out, repository.ErrNativeMemberUserInfo
}

func nativeMemberUAListPageURL(source NativeMemberUAResult) string {
	query := url.Values{
		"action":     {"class"},
		"totype":     {"0"},
		"siteid":     {source.Page.SiteID},
		"classid":    {source.Page.ClassID},
		"key":        {source.Filter.Key.String()},
		"backurl":    {source.BackURL},
		"getTotal":   {strconv.FormatInt(source.Total, 10)},
		"tonamecn":   {source.Filter.NameCN.String()},
		"tonameen":   {source.Filter.NameEN.String()},
		"towidthpx":  {source.Filter.Width.String()},
		"toheightpx": {source.Filter.Height.String()},
		"toosystem":  {source.Filter.OSystem.String()},
	}
	return NativeMemberUAListPath + "?" + query.Encode()
}
func (s NativeMemberUAService) LoadNativeMemberUAList(ctx context.Context, r *http.Request) (NativeMemberUAResult, error) {
	return s.load(ctx, r, "list", NativeMemberUAListPath)
}
func (s NativeMemberUAService) LoadNativeMemberUAView(ctx context.Context, r *http.Request) (NativeMemberUAResult, error) {
	return s.load(ctx, r, "view", NativeMemberUAViewPath)
}
func (s NativeMemberUAService) LoadNativeMemberUAAdd(ctx context.Context, r *http.Request) (NativeMemberUAResult, error) {
	return s.load(ctx, r, "add", NativeMemberUAAddPath)
}
