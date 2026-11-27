package httpapp

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeHorseLeaseKey struct{}
type nativeHorseConversionLease struct {
	mu                                             sync.Mutex
	owner                                          *NativeHorseService
	request                                        *http.Request
	context                                        context.Context
	method, requestURL                             string
	active, resolved, conversionAttempted, claimed bool
	kind                                           frontend.HorsePageKind
	raw                                            string
	page                                           frontend.PageContext
	converted                                      *frontend.HomepageContent
	passwordDocument                               *frontend.HorsePasswordShellDocument
}

// Attached only to the nine installed Horse handlers, before the frontend's
// single Resolve. The original request pointer and its admitted context remain
// identical through source preparation and the later once-only claim.
func (s *NativeHorseService) HorseRequestLeaseMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if s == nil || c == nil || c.Request == nil || c.Request.URL == nil {
			if c != nil {
				c.AbortWithStatus(http.StatusServiceUnavailable)
			}
			return
		}
		r := c.Request
		if r.Context().Value(nativeHorseLeaseKey{}) != nil {
			c.AbortWithStatus(http.StatusServiceUnavailable)
			return
		}
		lease := &nativeHorseConversionLease{owner: s, request: r, method: r.Method, requestURL: r.URL.String(), active: true}
		lease.context = context.WithValue(r.Context(), nativeHorseLeaseKey{}, lease)
		*r = *r.WithContext(lease.context)
		defer func() {
			lease.mu.Lock()
			lease.active = false
			lease.raw = ""
			lease.converted = nil
			lease.passwordDocument = nil
			lease.page = frontend.PageContext{}
			lease.mu.Unlock()
		}()
		c.Next()
	}
}
func (s *NativeHorseService) horseLease(ctx context.Context, r *http.Request) (*nativeHorseConversionLease, error) {
	if s == nil || ctx == nil || r == nil || r.URL == nil {
		return nil, auth.ErrNativeHorseDependency
	}
	lease, ok := ctx.Value(nativeHorseLeaseKey{}).(*nativeHorseConversionLease)
	if !ok || lease == nil || lease.owner != s || lease.request != r || lease.context != ctx || r.Context() != ctx || lease.method != r.Method || lease.requestURL != r.URL.String() {
		return nil, auth.ErrNativeHorseDependency
	}
	return lease, nil
}
func (s *NativeHorseService) beginHorseResolve(ctx context.Context, r *http.Request, kind frontend.HorsePageKind) error {
	lease, err := s.horseLease(ctx, r)
	if err != nil {
		return err
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if !lease.active || lease.resolved {
		return auth.ErrNativeHorseDependency
	}
	lease.resolved = true
	lease.kind = kind
	return nil
}
func nativeHorseIsWhole(kind frontend.HorsePageKind) bool {
	return kind == frontend.HorseIndex || kind == frontend.HorseHistory || kind == frontend.HorseBets || kind == frontend.HorseInfo
}
func nativeHorseCloneContext(p frontend.PageContext) frontend.PageContext {
	return frontend.CloneHorsePageView(frontend.HorsePageView{PageContext: p}).PageContext
}
func nativeHorseCloneContent(source *frontend.HomepageContent) *frontend.HomepageContent {
	out := frontend.CloneHomepageContent(source)
	if source == nil {
		return nil
	}
	if source.Values == nil {
		out.Values = nil
	}
	if source.Lists == nil {
		out.Lists = nil
	} else {
		for key, rows := range source.Lists {
			if rows == nil {
				out.Lists[key] = nil
			} else {
				owned := make([]frontend.HomepageItem, len(rows))
				copy(owned, rows)
				out.Lists[key] = owned
			}
		}
	}
	return out
}
func nativeHorseRawPointer(raw map[string]string, key string) *string {
	value, ok := raw[key]
	if !ok {
		return nil
	}
	return &value
}
func nativeHorseCaptureWhole(v frontend.HorsePageView, raw map[string]string) (*frontend.HorseWholeSource, error) {
	capture := &frontend.HorseWholeSource{SourceConfirmed: true}
	switch v.Kind {
	case frontend.HorseIndex:
		if v.Index == nil {
			return nil, auth.ErrNativeHorseDependency
		}
		p := &frontend.HorseRawIndex{AdTop: nativeHorseRawPointer(raw, "ad-top"), AdDown: nativeHorseRawPointer(raw, "ad-down")}
		if v.Index.ChatRows != nil {
			p.Chats = make([]frontend.HorseRawChat, len(v.Index.ChatRows))
		}
		for i := range p.Chats {
			key := strconv.Itoa(i)
			p.Chats[i] = frontend.HorseRawChat{Nickname: nativeHorseRawPointer(raw, "chat-name-"+key), Content: nativeHorseRawPointer(raw, "chat-content-"+key)}
		}
		capture.Index = p
	case frontend.HorseHistory:
		if v.History == nil {
			return nil, auth.ErrNativeHorseDependency
		}
		capture.History = &frontend.HorseRawHistory{Error: nativeHorseRawPointer(raw, "error"), Pagination: nativeHorseRawPointer(raw, "pagination")}
	case frontend.HorseBets:
		if v.Bets == nil {
			return nil, auth.ErrNativeHorseDependency
		}
		p := &frontend.HorseRawBets{Error: nativeHorseRawPointer(raw, "error"), Pagination: nativeHorseRawPointer(raw, "pagination")}
		if v.Bets.Rows != nil {
			p.Nicknames = make([]*string, len(v.Bets.Rows))
		}
		for i, row := range v.Bets.Rows {
			if row.UserID == v.UserID {
				if _, ok := raw["bet-name-"+strconv.Itoa(i)]; ok {
					return nil, auth.ErrNativeHorseDependency
				}
				continue
			}
			p.Nicknames[i] = nativeHorseRawPointer(raw, "bet-name-"+strconv.Itoa(i))
		}
		capture.Bets = p
	case frontend.HorseInfo:
		if v.Info == nil {
			return nil, auth.ErrNativeHorseDependency
		}
		capture.Info = true
	default:
		return nil, auth.ErrNativeHorseDependency
	}
	return capture, nil
}

// Direct source HTML has no whole-ToWML site. Parse it as already produced DOM;
// do not reinterpret UBB or call a fragment conversion to prepare whole slots.
func (s *NativeHorseService) horseDirectDOM(ctx context.Context, p NativeWaBaoRequest, raw string) (*frontend.HomepageContent, error) {
	if ctx == nil || p.resolved == nil || p.resolved.envelope.Site == nil {
		return nil, auth.ErrNativeHorseDependency
	}
	class := auth.ClassInfo{}
	if p.resolved.class != nil {
		class = *p.resolved.class
	}
	definition := nativeHomepageDefinition{content: &frontend.HomepageContent{Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, page: *p.resolved, class: class, resource: "/", forum: true, moduleTargets: s.ModuleTargets, convertedControls: nativeWaBaoOriginalControls{Bindings: s.Bindings}, ctx: ctx, forumDefinitions: map[string]*frontend.HomepageContent{}}
	values := map[string]string{"siteid": p.Context.SiteID, "classid": p.Context.ClassID, "sid": p.Context.SID, "sitename": p.Context.SiteName, "classname": class.Name, "nickname": p.Actor.Nickname, "userid": strconv.FormatInt(p.Actor.UserID, 10)}
	body, err := definition.convertedFragment(raw, values)
	if err != nil {
		return nil, err
	}
	definition.content.Template = body
	return definition.content, nil
}

// Use the shared safe native rich renderer for validation, then enforce rich0
// against its buffered canonical wrapper (which supplies exactly one marker).
// The validation buffer is never returned as a Horse response or logged.
func nativeHorseValidateConverted(p frontend.PageContext, content *frontend.HomepageContent) error {
	if content == nil || strings.TrimSpace(content.Template) == "" {
		return auth.ErrNativeHorseDependency
	}
	var out bytes.Buffer
	if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: nativeHorseCloneContext(p), Outcome: frontend.HomepageReady, Title: auth.NativeHorseGameName, Content: nativeHorseCloneContent(content)}); err != nil {
		return err
	}
	z := html.NewTokenizer(bytes.NewReader(out.Bytes()))
	count := 0
	for t := z.Next(); t != html.ErrorToken; t = z.Next() {
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		token := z.Token()
		for _, attr := range token.Attr {
			if attr.Key == "class" {
				for _, class := range strings.Fields(attr.Val) {
					if class == "kl-native-main" {
						count++
					}
				}
			}
		}
	}
	if z.Err() != io.EOF {
		return z.Err()
	}
	if count != 1 {
		return auth.ErrNativeHorseDependency
	}
	return nil
}
func (s *NativeHorseService) finishHorsePage(ctx context.Context, r *http.Request, p NativeWaBaoRequest, v frontend.HorsePageView, raw map[string]string) (frontend.HorsePageView, error) {
	lease, err := s.horseLease(ctx, r)
	if err != nil {
		return frontend.HorsePageView{}, err
	}
	lease.mu.Lock()
	valid := lease.active && lease.resolved && lease.kind == v.Kind && !lease.conversionAttempted && lease.converted == nil && lease.passwordDocument == nil
	lease.mu.Unlock()
	if !valid || p.resolved == nil || s.WholeBody == nil || nativeMemberLoginMissing(s.ModuleTargets) {
		return frontend.HorsePageView{}, auth.ErrNativeHorseDependency
	}
	whole := nativeHorseIsWhole(v.Kind)
	if !whole || v.Kind == frontend.HorseIndex || v.Kind == frontend.HorseInfo {
		if source, ok := raw["error"]; ok {
			v.Error, err = s.horseDirectDOM(ctx, p, source)
			if err != nil {
				return frontend.HorsePageView{}, err
			}
		}
	}
	if whole {
		v.WholeSource, err = nativeHorseCaptureWhole(v, raw)
		if err != nil {
			return frontend.HorsePageView{}, err
		}
	}
	// This private candidate validates the safe native ledger for source building.
	// It is not published until genuine whole conversion below has succeeded.
	v.DisplayConfirmed = true
	if err = frontend.ValidateHorsePageView(v); err != nil {
		return frontend.HorsePageView{}, err
	}
	if !whole {
		return frontend.CloneHorsePageView(v), nil
	}
	source, err := frontend.HorseWholeBodySource(v)
	if err != nil {
		return frontend.HorsePageView{}, err
	}
	lease.mu.Lock()
	if !lease.active || lease.conversionAttempted {
		lease.mu.Unlock()
		return frontend.HorsePageView{}, auth.ErrNativeHorseDependency
	}
	lease.conversionAttempted = true
	lease.mu.Unlock()
	class := auth.ClassInfo{}
	if p.resolved.class != nil {
		class = *p.resolved.class
	}
	converted, err := s.WholeBody.convertWithControls(ctx, r, p.Values, *p.resolved, class, source, s.ModuleTargets, nativeWaBaoOriginalControls{Bindings: s.Bindings})
	if err != nil {
		return frontend.HorsePageView{}, err
	}
	if err = nativeHorseValidateConverted(v.PageContext, converted); err != nil {
		return frontend.HorsePageView{}, err
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if !lease.active || lease.converted != nil || lease.claimed {
		return frontend.HorsePageView{}, auth.ErrNativeHorseDependency
	}
	lease.raw = source
	lease.page = nativeHorseCloneContext(v.PageContext)
	lease.converted = nativeHorseCloneContent(converted)
	return frontend.CloneHorsePageView(v), nil
}

// A claim is not a second conversion: no member read, SQL, gates, HTTP,
// formatting or source business can run here. Only this original lease owns it.
func (s *NativeHorseService) ConvertHorseWholeBody(ctx context.Context, kind frontend.HorsePageKind, page frontend.PageContext, raw string) (*frontend.HomepageContent, error) {
	if s == nil || ctx == nil || !nativeHorseIsWhole(kind) {
		return nil, auth.ErrNativeHorseDependency
	}
	lease, ok := ctx.Value(nativeHorseLeaseKey{}).(*nativeHorseConversionLease)
	if !ok || lease == nil {
		return nil, auth.ErrNativeHorseDependency
	}
	if _, err := s.horseLease(ctx, lease.request); err != nil {
		return nil, err
	}
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if !lease.active || !lease.resolved || !lease.conversionAttempted || lease.claimed || lease.converted == nil || lease.passwordDocument != nil || lease.kind != kind || lease.raw != raw || !reflect.DeepEqual(lease.page, page) {
		return nil, auth.ErrNativeHorseDependency
	}
	lease.claimed = true
	content := nativeHorseCloneContent(lease.converted)
	lease.converted = nil
	lease.raw = ""
	lease.page = frontend.PageContext{}
	return content, nil
}

func (s *NativeHorseService) finishHorseTerminal(ctx context.Context, r *http.Request, p NativeWaBaoRequest, v frontend.HorseTerminalView, raw string) (frontend.HorseTerminalView, error) {
	lease, err := s.horseLease(ctx, r)
	if err != nil {
		return frontend.HorseTerminalView{}, err
	}
	lease.mu.Lock()
	valid := lease.active && lease.resolved && lease.kind == v.Page && !lease.conversionAttempted && lease.converted == nil && lease.passwordDocument == nil
	lease.mu.Unlock()
	if !valid || s.WholeBody == nil || p.resolved == nil {
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	switch v.Kind {
	case frontend.HorseTerminalTip:
		class := auth.ClassInfo{}
		if p.resolved.class != nil {
			class = *p.resolved.class
		}
		// Original ShowTipInfo overrides these fields before its Error-fragment
		// ToWML. Wrap only this request's earliest genuine step; shared caches,
		// dependencies and the singleton presentation remain untouched.
		local := *s.WholeBody
		builder := local.formatting.StepBuilder
		if builder == nil {
			return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
		}
		local.formatting.StepBuilder = func(c context.Context, f NativeMemberRulesFrame) (auth.WAPToWMLSteps, error) {
			steps, e := builder(c, f)
			if e != nil {
				return steps, e
			}
			first := steps.StartIntercept
			if first == nil {
				return steps, auth.ErrWAPToWMLPending
			}
			steps.StartIntercept = func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
				if w == nil {
					return nil, auth.ErrNativeHorseDependency
				}
				w.DefaultLang = legacy.TextFromString("0")
				w.SiteUsername = legacy.Text{}
				w.Money, w.Experience = 0, 0
				w.ParentID = legacy.TextFromString("0")
				w.ShowLink = legacy.TextFromString("1")
				w.CityCode = legacy.Text{}
				return first(value, w)
			}
			return steps, nil
		}
		v.Content, err = local.convertWithControls(ctx, r, p.Values, *p.resolved, class, raw, s.ModuleTargets, nativeWaBaoOriginalControls{Bindings: s.Bindings})
	case frontend.HorseTerminalPassword:
		// Default output stays direct. A genuine nonempty ver3/4 shell is prepared
		// once in this original lease, never reconstructed from a migrated layout.
		v, err = s.finishHorsePasswordTerminal(ctx, r, p, v, raw)
	default:
		return frontend.HorseTerminalView{}, auth.ErrNativeHorseDependency
	}
	if err != nil {
		return frontend.HorseTerminalView{}, err
	}
	v.PageContext = nativeHorseCloneContext(v.PageContext)
	v.OriginalPresentationConfirmed = true
	if err = frontend.ValidateHorseTerminalView(v); err != nil {
		return frontend.HorseTerminalView{}, err
	}
	return frontend.CloneHorseTerminalView(v), nil
}
