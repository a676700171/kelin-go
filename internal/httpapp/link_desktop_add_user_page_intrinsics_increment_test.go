package httpapp

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type pageIntrinsicsIncrementMarker struct{ Name string }
type pageIntrinsicsIncrementFixtureState struct {
	Host                     *linkDesktopAddUserPageIntrinsicsHost
	Association              *linkDesktopAddUserRequestAssociation
	Canonical                *linkDesktopAddUserSharedFieldHost
	Provider                 *linkDesktopAddUserOrderedProvider
	Fields                   *linkDesktopAddUserPageIntrinsicsFields
	Context                  *pageIntrinsicsIncrementMarker
	Request                  *pageIntrinsicsIncrementMarker
	Response                 *pageIntrinsicsIncrementMarker
	Application              *pageIntrinsicsIncrementMarker
	Cache                    *pageIntrinsicsIncrementMarker
	Browser                  any
	Sync                     *pageIntrinsicsIncrementMarker
	ResponseName             legacy.Text
	RequestName              legacy.Text
	MimeReceiver             any
	ResponseEncodingReceiver any
	RequestEncodingReceiver  any
	Trace                    []string
	HookCalls                int
}

// Constructor/HTTP/session/SQLmock/type/browser/encoding/string/hook providers
// are SYNTHETIC. Pointer registration occurs in the constructor callback;
// no real Page constructor, Native HookUp or serving request is certified.
func pageIntrinsicsIncrementFixture(t *testing.T) *pageIntrinsicsIncrementFixtureState {
	t.Helper()
	x := linkDesktopNewRequestAssociationIncrementFixture(t)
	p, canonical, page := linkDesktopSharedFieldsFirstFixture(t)
	f := &pageIntrinsicsIncrementFixtureState{
		Canonical: canonical, Provider: p,
		Fields:       &linkDesktopAddUserPageIntrinsicsFields{Runtime: page},
		Context:      &pageIntrinsicsIncrementMarker{"context"},
		Request:      &pageIntrinsicsIncrementMarker{"request"},
		Response:     &pageIntrinsicsIncrementMarker{"response"},
		Application:  &pageIntrinsicsIncrementMarker{"application"},
		Cache:        &pageIntrinsicsIncrementMarker{"cache"},
		Browser:      &pageIntrinsicsIncrementMarker{"browser"},
		Sync:         &pageIntrinsicsIncrementMarker{"sync"},
		ResponseName: legacy.TextFromString("UTF-8"),
		RequestName:  legacy.TextFromString("UTF-16"),
	}
	x.core = page
	x.steps.PageConstructor = func() (*linkDesktopControlRuntime, error) {
		if x.sessionCalls != 0 {
			t.Fatal("intrinsic fields registered after request lease acquisition")
		}
		if err := p.registerTemplateFields(page, &linkDesktopAddUserOrderedTemplateFields{}); err != nil {
			return nil, err
		}
		if err := registerLinkDesktopAddUserPageIntrinsics(canonical, page, f.Fields); err != nil {
			return nil, err
		}
		return page, nil
	}
	x.steps.SubscribeLoad = func(actual *linkDesktopControlRuntime) error {
		if actual != page || p.Templates[page].PageIntrinsics != f.Fields {
			t.Fatal("constructor returned foreign or detached Page fields")
		}
		return nil
	}
	x.steps.Prepare = func(state *auth.LinkDesktopAddUserPageState, actual *linkDesktopControlRuntime) (*linkDesktopAddUserOrderedConstruction, error) {
		return newLinkDesktopAddUserOrderedConstruction(state, actual, linkDesktopAddUserOrderedConstructionSteps{
			SetTextProperty: func(actual *linkDesktopControlRuntime, method string, text legacy.Text) error {
				if actual != page || method != "TemplateControl.set_AppRelativeVirtualPath" || text.String() != "~/link/addUser.aspx" {
					t.Fatal("synthetic constructor tail identity changed")
				}
				return nil
			},
			Initialized: func() (bool, error) { return true, nil },
		})
	}
	a, err := x.runtime.newLinkDesktopAddUserAssociatedHTTP(x.http.context, x.steps)
	if err != nil {
		t.Fatal(err)
	}
	f.Association = a
	t.Cleanup(func() { a.close(); x.checkSQL() })
	f.Host, err = newLinkDesktopAddUserPageIntrinsicsHost(a, canonical, linkDesktopAddUserPageIntrinsicsSteps{})
	if err != nil {
		t.Fatal(err)
	}
	f.Fields.ClientTarget = legacy.TextFromString("mobile")
	get := func(name string, value any) func(any) (any, error) {
		return func(context any) (any, error) {
			f.Trace = append(f.Trace, name)
			if context != f.Context {
				t.Fatal("initial getter did not use original context argument", name)
			}
			return value, nil
		}
	}
	f.Host.Steps.ContextRequest = get("request", f.Request)
	f.Host.Steps.ContextResponse = get("response", f.Response)
	f.Host.Steps.ContextApplication = get("application", f.Application)
	f.Host.Steps.ContextCache = get("cache", f.Cache)
	f.Host.Steps.ContextApplicationInstance = func(context any) (any, error) {
		f.Trace = append(f.Trace, "app-instance")
		if context != f.Context {
			t.Fatal("default ApplicationInstance context changed")
		}
		return f.Application, nil
	}
	f.Host.Steps.ContextSyncContext = func(context any) (any, error) {
		f.Trace = append(f.Trace, "sync")
		if context != f.Context {
			t.Fatal("default SyncContext receiver changed")
		}
		return f.Sync, nil
	}
	f.Host.Steps.DisableSyncContext = func(value any) error {
		f.Trace = append(f.Trace, "disable")
		if value != f.Sync {
			t.Fatal("SyncContext.Disable receiver changed")
		}
		return nil
	}
	f.Host.Steps.IsNullOrEmpty = func(text legacy.Text) (bool, error) {
		f.Trace = append(f.Trace, "empty:"+text.String())
		return len(text) == 0, nil
	}
	f.Host.Steps.SetClientTarget = func(request any, text legacy.Text) error {
		f.Trace = append(f.Trace, "client")
		if request != f.Request || text.String() != "mobile" {
			t.Fatal("default ClientTarget setter arguments changed")
		}
		return nil
	}
	f.Host.Steps.RequestBrowser = func(request any) (any, error) {
		f.Trace = append(f.Trace, "browser")
		if request != f.Request {
			t.Fatal("default Browser request changed")
		}
		return f.Browser, nil
	}
	f.Host.Steps.PreferredRenderingMime = func(browser any) (legacy.Text, error) {
		f.Trace = append(f.Trace, "mime")
		if browser != f.Browser {
			t.Fatal("retained capabilities receiver changed")
		}
		return legacy.TextFromString("text/html"), nil
	}
	f.Host.Steps.SetResponseContentType = func(response any, text legacy.Text) error {
		f.Trace = append(f.Trace, "content-type")
		f.MimeReceiver = response
		if text.String() != "text/html" {
			t.Fatal("MIME value changed")
		}
		return nil
	}
	f.Host.Steps.PreferredResponseEncoding = func(browser any) (legacy.Text, error) {
		f.Trace = append(f.Trace, "response-name")
		if browser != f.Browser {
			t.Fatal("response encoding capabilities changed")
		}
		return f.ResponseName, nil
	}
	f.Host.Steps.PreferredRequestEncoding = func(browser any) (legacy.Text, error) {
		f.Trace = append(f.Trace, "request-name")
		if browser != f.Browser {
			t.Fatal("request encoding capabilities changed")
		}
		return f.RequestName, nil
	}
	f.Host.Steps.GetEncoding = func(text legacy.Text) (any, error) {
		f.Trace = append(f.Trace, "encoding:"+text.String())
		return &pageIntrinsicsIncrementMarker{fmt.Sprintf("encoding:%s", text.String())}, nil
	}
	f.Host.Steps.SetResponseEncoding = func(response, encoding any) error {
		f.Trace = append(f.Trace, "response-encoding")
		f.ResponseEncodingReceiver = response
		return nil
	}
	f.Host.Steps.SetRequestEncoding = func(request, encoding any) error {
		f.Trace = append(f.Trace, "request-encoding")
		f.RequestEncodingReceiver = request
		return nil
	}
	f.Host.Steps.HookUpAutomaticHandlers = func(actual *linkDesktopControlRuntime) error {
		f.Trace = append(f.Trace, "hook")
		f.HookCalls++
		if actual != a.core || f.Provider.Templates[actual].PageIntrinsics != f.Fields {
			t.Fatal("HookUp used foreign Page/field holder")
		}
		return nil
	}
	return f
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementWrapperHookBeforeFramework(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != nil {
		t.Fatal(err)
	}
	want := []string{"request", "response", "application", "cache", "app-instance", "sync", "disable", "empty:mobile", "client", "browser", "mime", "content-type", "response-name", "request-name", "empty:UTF-8", "encoding:UTF-8", "response-encoding", "empty:UTF-16", "encoding:UTF-16", "request-encoding", "hook"}
	if !slices.Equal(f.Trace, want) || f.HookCalls != 1 || f.Fields.Context != f.Context || f.Fields.Request != f.Request || f.Fields.Response != f.Response || f.Fields.Application != f.Application || f.Fields.Cache != f.Cache {
		t.Fatal("wrapper false/order/direct same fields changed", f.Trace)
	}
	stop := errors.New("SYNTHETIC compiled base-framework boundary stop")
	f.Association.ordered.Steps.BaseFrameworkInitialize = func(actual *linkDesktopControlRuntime) error {
		f.Trace = append(f.Trace, "framework:base")
		if f.HookCalls != 1 || actual != f.Fields.Runtime || f.Provider.Templates[actual].PageIntrinsics != f.Fields {
			t.Fatal("compiled FrameworkInitialize entered before owned intrinsic binding/hook")
		}
		return stop
	}
	if err := f.Association.ordered.frameworkInitialize(); err != stop || f.Trace[len(f.Trace)-2] != "hook" || f.Trace[len(f.Trace)-1] != "framework:base" || f.HookCalls != 1 {
		t.Fatal("synthetic framework boundary order changed", err, f.Trace)
	}
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementArgTrueSyncSkip(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	f.Host.Steps.ContextApplicationInstance = nil
	f.Host.Steps.ContextSyncContext = nil
	f.Host.Steps.DisableSyncContext = nil
	if err := f.Host.setIntrinsicsWithFlag(f.Association.core, f.Context, true); err != nil || f.HookCalls != 1 || slices.Contains(f.Trace, "app-instance") || slices.Contains(f.Trace, "sync") || slices.Contains(f.Trace, "disable") {
		t.Fatal("arg2=true executed sync branch or lost hook", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	f.Host.Steps.ContextApplicationInstance = func(any) (any, error) { f.Trace = append(f.Trace, "app-null"); return nil, nil }
	f.Host.Steps.ContextSyncContext = nil
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != nil || f.HookCalls != 1 || !slices.Contains(f.Trace, "app-null") || slices.Contains(f.Trace, "disable") {
		t.Fatal("null ApplicationInstance did not skip sync", err, f.Trace)
	}
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementGetterFailurePartialStores(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	oldRequest, oldResponse := &pageIntrinsicsIncrementMarker{"old-request"}, &pageIntrinsicsIncrementMarker{"old-response"}
	f.Fields.Request, f.Fields.Response = oldRequest, oldResponse
	boom := errors.New("SYNTHETIC Request getter failure")
	f.Host.Steps.ContextRequest = func(actual any) (any, error) {
		f.Trace = append(f.Trace, "request-error")
		if actual != f.Context || f.Fields.Context != actual {
			t.Fatal("context store/getter original argument order changed")
		}
		return nil, boom
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || f.Fields.Context != f.Context || f.Fields.Request != oldRequest || f.Fields.Response != oldResponse || !slices.Equal(f.Trace, []string{"request-error"}) || f.HookCalls != 0 {
		t.Fatal("failed first getter rolled back Context or stored failed result", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	f.Fields.Response = oldResponse
	f.Host.Steps.ContextResponse = func(any) (any, error) { f.Trace = append(f.Trace, "response-error"); return nil, boom }
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || f.Fields.Request != f.Request || f.Fields.Response != oldResponse || f.Fields.Application != nil || f.Fields.Cache != nil || !slices.Equal(f.Trace, []string{"request", "response-error"}) {
		t.Fatal("later getter failure changed partial stores", err, f.Trace)
	}
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementLiveContextAndClientTargetReads(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	second, third := &pageIntrinsicsIncrementMarker{"context-two"}, &pageIntrinsicsIncrementMarker{"context-three"}
	f.Host.Steps.ContextRequest = func(actual any) (any, error) {
		f.Trace = append(f.Trace, "request")
		if actual != f.Context {
			t.Fatal("first original context changed")
		}
		f.Fields.Context = second
		return f.Request, nil
	}
	f.Host.Steps.ContextApplicationInstance = func(actual any) (any, error) {
		f.Trace = append(f.Trace, "app-instance")
		if actual != second {
			t.Fatal("ApplicationInstance reused original context instead of live field")
		}
		f.Fields.Context = third
		return f.Application, nil
	}
	f.Host.Steps.ContextSyncContext = func(actual any) (any, error) {
		f.Trace = append(f.Trace, "sync")
		if actual != third {
			t.Fatal("SyncContext did not reread field after ApplicationInstance")
		}
		return f.Sync, nil
	}
	originalEmpty := f.Host.Steps.IsNullOrEmpty
	f.Host.Steps.IsNullOrEmpty = func(text legacy.Text) (bool, error) {
		value, err := originalEmpty(text)
		if text.String() == "mobile" {
			f.Fields.ClientTarget = legacy.TextFromString("changed")
		}
		return value, err
	}
	requestTwo := &pageIntrinsicsIncrementMarker{"request-two"}
	f.Host.Steps.SetClientTarget = func(request any, target legacy.Text) error {
		f.Trace = append(f.Trace, "client")
		if request != f.Request || target.String() != "changed" {
			t.Fatal("setter reused ClientTarget gate snapshot")
		}
		f.Fields.Request = requestTwo
		return nil
	}
	f.Host.Steps.RequestBrowser = func(request any) (any, error) {
		f.Trace = append(f.Trace, "browser")
		if request != requestTwo {
			t.Fatal("Browser did not reread Request after ClientTarget setter")
		}
		return f.Browser, nil
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != nil || f.Fields.Context != third || f.RequestEncodingReceiver != requestTwo || f.HookCalls != 1 {
		t.Fatal("live-field/original-argument composition changed", err, f.Trace)
	}
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementResponseAndEncodingReceiverSnapshots(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	responseTwo, responseThree := &pageIntrinsicsIncrementMarker{"response-two"}, &pageIntrinsicsIncrementMarker{"response-three"}
	requestTwo := &pageIntrinsicsIncrementMarker{"request-two"}
	originalMime := f.Host.Steps.PreferredRenderingMime
	f.Host.Steps.PreferredRenderingMime = func(browser any) (legacy.Text, error) {
		f.Fields.Response = responseTwo
		return originalMime(browser)
	}
	originalEncoding := f.Host.Steps.GetEncoding
	f.Host.Steps.GetEncoding = func(text legacy.Text) (any, error) {
		if text.String() == "UTF-8" {
			f.Fields.Response = responseThree
		} else {
			f.Fields.Request = requestTwo
		}
		return originalEncoding(text)
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != nil || f.MimeReceiver != f.Response || f.ResponseEncodingReceiver != responseTwo || f.RequestEncodingReceiver != f.Request || f.Fields.Response != responseThree || f.Fields.Request != requestTwo || f.HookCalls != 1 {
		t.Fatal("MIME/Encoding RHS redirected retained receiver", err, f.Trace)
	}
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementNullAndRHSFailureOrder(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	f.Host.Steps.ContextRequest = nil
	if err := f.Host.setIntrinsics(f.Association.core, nil); err == nil || !strings.Contains(err.Error(), "NullReferenceException") || f.Fields.Context != nil || len(f.Trace) != 0 {
		t.Fatal("nil context lost earlier store or required missing getter first", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	f.Browser = nil
	f.Host.Steps.ContextResponse = func(any) (any, error) { f.Trace = append(f.Trace, "response"); return nil, nil }
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err == nil || !strings.Contains(err.Error(), "Browser.PreferredRenderingMime") || slices.Contains(f.Trace, "mime") || slices.Contains(f.Trace, "content-type") || f.HookCalls != 0 {
		t.Fatal("nil response won before nil capabilities RHS", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	boom := errors.New("SYNTHETIC preferred MIME RHS failure")
	f.Host.Steps.ContextResponse = func(any) (any, error) { f.Trace = append(f.Trace, "response"); return nil, nil }
	f.Host.Steps.PreferredRenderingMime = func(any) (legacy.Text, error) { f.Trace = append(f.Trace, "mime-error"); return nil, boom }
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || f.HookCalls != 0 {
		t.Fatal("nil response preempted MIME getter error", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	f.Host.Steps.ContextResponse = func(any) (any, error) { f.Trace = append(f.Trace, "response"); return nil, nil }
	f.Host.Steps.SetResponseContentType = nil
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err == nil || !strings.Contains(err.Error(), "Response.ContentType") || f.Trace[len(f.Trace)-1] != "mime" || f.HookCalls != 0 {
		t.Fatal("nil response check did not follow successful MIME RHS", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	originalNames := f.Host.Steps.PreferredRequestEncoding
	f.Host.Steps.PreferredRequestEncoding = func(browser any) (legacy.Text, error) {
		f.Fields.Response = nil
		return originalNames(browser)
	}
	f.Host.Steps.GetEncoding = func(text legacy.Text) (any, error) {
		f.Trace = append(f.Trace, "encoding-error:"+text.String())
		return nil, boom
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || f.MimeReceiver != f.Response || slices.Contains(f.Trace, "response-encoding") || f.HookCalls != 0 {
		t.Fatal("nil response preempted Encoding.GetEncoding RHS", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	originalNames = f.Host.Steps.PreferredRequestEncoding
	f.Host.Steps.PreferredRequestEncoding = func(browser any) (legacy.Text, error) {
		f.Fields.Response = nil
		return originalNames(browser)
	}
	f.Host.Steps.SetResponseEncoding = nil
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err == nil || !strings.Contains(err.Error(), "NullReferenceException") || f.Trace[len(f.Trace)-1] != "encoding:UTF-8" || f.HookCalls != 0 {
		t.Fatal("nil response receiver check preceded Encoding RHS or followed pending setter", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	originalResponseSetter := f.Host.Steps.SetResponseEncoding
	f.Host.Steps.SetResponseEncoding = func(response, value any) error {
		f.Fields.Request = nil
		return originalResponseSetter(response, value)
	}
	originalEncoding := f.Host.Steps.GetEncoding
	f.Host.Steps.GetEncoding = func(text legacy.Text) (any, error) {
		if text.String() == "UTF-16" {
			f.Trace = append(f.Trace, "request-encoding-error")
			return nil, boom
		}
		return originalEncoding(text)
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || f.ResponseEncodingReceiver != f.Response || f.RequestEncodingReceiver != nil || f.HookCalls != 0 {
		t.Fatal("nil request preempted Encoding RHS or rolled back response setter", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	f.Host.Steps.ContextApplicationInstance = func(any) (any, error) { f.Fields.Context = nil; return f.Application, nil }
	f.Host.Steps.ContextSyncContext = nil
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err == nil || !strings.Contains(err.Error(), "NullReferenceException") || slices.Contains(f.Trace, "disable") {
		t.Fatal("null live SyncContext receiver ignored or pending callback preempted it", err, f.Trace)
	}
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementBothEncodingNamesBeforeSetters(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	mime := legacy.TextFromString("text/html")
	originalMime := slices.Clone(mime)
	f.Host.Steps.PreferredRenderingMime = func(any) (legacy.Text, error) { return mime, nil }
	f.Host.Steps.SetResponseContentType = func(response any, text legacy.Text) error {
		f.MimeReceiver = response
		text[0] = 'X'
		return nil
	}
	originalRequestName := f.Host.Steps.PreferredRequestEncoding
	f.Host.Steps.PreferredRequestEncoding = func(browser any) (legacy.Text, error) {
		f.ResponseName[0] = 'X'
		return originalRequestName(browser)
	}
	originalEmpty := f.Host.Steps.IsNullOrEmpty
	f.Host.Steps.IsNullOrEmpty = func(text legacy.Text) (bool, error) {
		empty, err := originalEmpty(text)
		if len(text) != 0 {
			text[0] = 'Q'
		}
		return empty, err
	}
	f.Host.Steps.SetClientTarget = func(request any, text legacy.Text) error {
		if request != f.Request || text.String() != "mobile" {
			t.Fatal("String gate changed live ClientTarget through a shared buffer")
		}
		text[0] = 'Y'
		return nil
	}
	originalGetEncoding := f.Host.Steps.GetEncoding
	f.Host.Steps.GetEncoding = func(text legacy.Text) (any, error) {
		value, err := originalGetEncoding(text)
		text[0] = 'Z'
		return value, err
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != nil || f.HookCalls != 1 || f.Fields.ClientTarget.String() != "mobile" || !slices.Equal(mime, originalMime) || f.RequestName.String() != "UTF-16" || !slices.Contains(f.Trace, "encoding:UTF-8") || !slices.Contains(f.Trace, "encoding:UTF-16") {
		t.Fatal("shared Text buffers changed saved CLR String locals/outbound values", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	boom := errors.New("SYNTHETIC second encoding-name getter failure")
	f.Host.Steps.PreferredRequestEncoding = func(any) (legacy.Text, error) { f.Trace = append(f.Trace, "request-name-error"); return nil, boom }
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || !slices.Contains(f.Trace, "response-name") || f.Trace[len(f.Trace)-1] != "request-name-error" || slices.Contains(f.Trace, "encoding:UTF-8") || f.ResponseEncodingReceiver != nil || f.HookCalls != 0 {
		t.Fatal("response encoding executed before BOTH names were read", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	partial := &pageIntrinsicsIncrementMarker{"partial-setter-effect"}
	originalResponseSetter := f.Host.Steps.SetResponseEncoding
	f.Host.Steps.SetResponseEncoding = func(response, value any) error {
		f.Fields.Cache = partial
		_ = originalResponseSetter(response, value)
		return boom
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || f.Fields.Cache != partial || f.ResponseEncodingReceiver != f.Response || f.RequestEncodingReceiver != nil || f.HookCalls != 0 || slices.Contains(f.Trace, "encoding:UTF-16") {
		t.Fatal("setter partial effect rolled back or later request encoding/hook entered", err, f.Trace)
	}
	f = pageIntrinsicsIncrementFixture(t)
	f.Fields.ClientTarget, f.ResponseName, f.RequestName = nil, nil, legacy.TextFromString("")
	f.Host.Steps.SetClientTarget = nil
	f.Host.Steps.GetEncoding = nil
	f.Host.Steps.SetResponseEncoding = nil
	f.Host.Steps.SetRequestEncoding = nil
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != nil || f.HookCalls != 1 || slices.Contains(f.Trace, "client") || f.ResponseEncodingReceiver != nil || f.RequestEncodingReceiver != nil || !slices.Equal(f.Trace[len(f.Trace)-5:], []string{"response-name", "request-name", "empty:", "empty:", "hook"}) {
		t.Fatal("null/empty encoding gates required defaults or lost final hook", err, f.Trace)
	}
}

func TestLinkDesktopAddUserPageIntrinsicsIncrementBindingAndProviderPending(t *testing.T) {
	f := pageIntrinsicsIncrementFixture(t)
	if _, err := newLinkDesktopAddUserPageIntrinsicsHost(f.Association, f.Canonical, f.Host.Steps); err == nil {
		t.Fatal("duplicate live field claim accepted")
	}
	if err := registerLinkDesktopAddUserPageIntrinsics(f.Canonical, f.Association.core, &linkDesktopAddUserPageIntrinsicsFields{Runtime: f.Association.core}); err == nil || f.Provider.Templates[f.Association.core].PageIntrinsics != f.Fields {
		t.Fatal("duplicate constructor registration replaced field holder", err)
	}
	if err := f.Host.setIntrinsics(&linkDesktopControlRuntime{}, f.Context); err == nil || f.Fields.Context != nil {
		t.Fatal("foreign Page accepted/stored context", err)
	}
	_, foreign, _ := linkDesktopSharedFieldsFirstFixture(t)
	if _, err := newLinkDesktopAddUserPageIntrinsicsHost(f.Association, foreign, f.Host.Steps); err == nil {
		t.Fatal("foreign canonical owner accepted")
	}
	template := f.Provider.Templates[f.Association.core]
	f.Provider.Templates[f.Association.core] = &linkDesktopAddUserOrderedTemplateFields{PageIntrinsics: f.Fields}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err == nil || f.Fields.Context != nil {
		t.Fatal("replaced template registry accepted", err)
	}
	f.Provider.Templates[f.Association.core] = template
	template.PageIntrinsics = nil
	if _, err := newLinkDesktopAddUserPageIntrinsicsHost(f.Association, f.Canonical, f.Host.Steps); err == nil || template.PageIntrinsics != nil {
		t.Fatal("missing Page fields were lazily allocated", err)
	}
	template.PageIntrinsics = f.Fields
	f.Association.close()
	if err := f.Host.setIntrinsics(f.Fields.Runtime, f.Context); err == nil || f.Fields.Context != nil {
		t.Fatal("closed constructor lease authorized intrinsics", err)
	}
	missing := []struct {
		name   string
		remove func(*linkDesktopAddUserPageIntrinsicsSteps)
	}{
		{"request", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.ContextRequest = nil }},
		{"response", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.ContextResponse = nil }},
		{"application", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.ContextApplication = nil }},
		{"cache", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.ContextCache = nil }},
		{"app-instance", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.ContextApplicationInstance = nil }},
		{"sync", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.ContextSyncContext = nil }},
		{"disable", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.DisableSyncContext = nil }},
		{"empty", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.IsNullOrEmpty = nil }},
		{"client", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.SetClientTarget = nil }},
		{"browser", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.RequestBrowser = nil }},
		{"mime", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.PreferredRenderingMime = nil }},
		{"content-type", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.SetResponseContentType = nil }},
		{"response-name", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.PreferredResponseEncoding = nil }},
		{"request-name", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.PreferredRequestEncoding = nil }},
		{"encoding", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.GetEncoding = nil }},
		{"response-encoding", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.SetResponseEncoding = nil }},
		{"request-encoding", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.SetRequestEncoding = nil }},
		{"hook", func(s *linkDesktopAddUserPageIntrinsicsSteps) { s.HookUpAutomaticHandlers = nil }},
	}
	for _, step := range missing {
		f := pageIntrinsicsIncrementFixture(t)
		step.remove(&f.Host.Steps)
		if err := f.Host.setIntrinsics(f.Association.core, f.Context); !errors.Is(err, errLinkDesktopStateObjectPending) || f.Fields.Context != f.Context || f.HookCalls != 0 {
			t.Fatal("missing native provider manufactured default", step.name, err, f.Trace)
		}
	}
	f = pageIntrinsicsIncrementFixture(t)
	boom := errors.New("SYNTHETIC final hook failure")
	originalHook := f.Host.Steps.HookUpAutomaticHandlers
	f.Host.Steps.HookUpAutomaticHandlers = func(page *linkDesktopControlRuntime) error {
		_ = originalHook(page)
		return boom
	}
	if err := f.Host.setIntrinsics(f.Association.core, f.Context); err != boom || f.HookCalls != 1 || f.Fields.Context != f.Context || f.RequestEncodingReceiver != f.Request || f.Trace[len(f.Trace)-1] != "hook" {
		t.Fatal("last nonvirtual hook error lost earlier effects or repeated hook", err, f.Trace)
	}
}
