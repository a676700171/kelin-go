package httpapp

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Type/string/permission/per-method discovery callbacks are SYNTHETIC.
func autoDiscoveryIncrementFixture(t *testing.T) (*linkDesktopAddUserAutoDiscoveryHost, *linkDesktopControlRuntime) {
	t.Helper()
	_, fields, control := linkDesktopSharedFieldsFirstFixture(t)
	statics := &linkDesktopAddUserAutoStaticProxyHost{Fields: &linkDesktopAddUserTemplateStaticFields{}}
	statics.Steps.StringLiteral = func(_ uint32, text legacy.Text) (any, error) { return text, nil }
	return &linkDesktopAddUserAutoDiscoveryHost{Fields: fields, Statics: statics}, control
}

func TestLinkDesktopAddUserAutoDiscoveryIncrementPageOrderAndAliases(t *testing.T) {
	h, r := autoDiscoveryIncrementFixture(t)
	dictionary := &struct{ Marker int }{1}
	var calls []string
	h.Steps.IsPage = func(actual *linkDesktopControlRuntime) (bool, error) {
		if actual != r {
			t.Fatal("wrong Page isinst receiver")
		}
		return true, nil
	}
	h.Steps.FromMethod = func(actual *linkDesktopControlRuntime, name, table any) (bool, error) {
		if actual != r || table != dictionary {
			t.Fatal("receiver or dictionary argument changed")
		}
		calls = append(calls, name.(legacy.Text).String())
		h.Statics.Fields.EventObjects = &struct{ Replacement int }{len(calls)}
		return false, nil
	}
	want := []string{"Page_PreInit", "Page_PreLoad", "Page_LoadComplete", "Page_PreRenderComplete", "Page_InitComplete", "Page_SaveStateComplete", "Page_Init", "Page_Load", "Page_DataBind", "Page_PreRender", "Page_Unload", "Page_Error", "Page_AbortTransaction", "OnTransactionAbort", "Page_CommitTransaction", "OnTransactionCommit"}
	if err := h.withNoAssert(r, dictionary); err != nil || !slices.Equal(calls, want) {
		t.Fatalf("calls=%v err=%v", calls, err)
	}
}

func TestLinkDesktopAddUserAutoDiscoveryIncrementCommonAndPreferredNames(t *testing.T) {
	h, r := autoDiscoveryIncrementFixture(t)
	var calls []string
	h.Steps.IsPage = func(*linkDesktopControlRuntime) (bool, error) { return false, nil }
	h.Steps.FromMethod = func(_ *linkDesktopControlRuntime, name, table any) (bool, error) {
		if table != nil {
			t.Fatal("nil dictionary rewritten")
		}
		calls = append(calls, name.(legacy.Text).String())
		return true, nil
	}
	want := []string{"Page_Init", "Page_Load", "Page_DataBind", "Page_PreRender", "Page_Unload", "Page_Error", "Page_AbortTransaction", "Page_CommitTransaction"}
	if err := h.withNoAssert(r, nil); err != nil || !slices.Equal(calls, want) {
		t.Fatalf("calls=%v err=%v", calls, err)
	}
}

func TestLinkDesktopAddUserAutoDiscoveryIncrementTrustBoundary(t *testing.T) {
	h, r := autoDiscoveryIncrementFixture(t)
	var trace []string
	full := true
	h.Steps.FullTrust = func() (bool, error) { trace = append(trace, "trust"); return full, nil }
	h.Steps.IsPage = func(*linkDesktopControlRuntime) (bool, error) { trace = append(trace, "page"); return false, nil }
	h.Steps.FromMethod = func(*linkDesktopControlRuntime, any, any) (bool, error) { return true, nil }
	h.Steps.AssertReflectionPermission = func(actual *linkDesktopControlRuntime, body func() error) error {
		if actual != r {
			t.Fatal("wrong Assert receiver")
		}
		trace = append(trace, "assert")
		return body()
	}
	if err := h.getDelegateInformation(r, nil); err != nil || !slices.Equal(trace, []string{"trust", "page"}) {
		t.Fatalf("full trace=%v err=%v", trace, err)
	}
	trace, full = nil, false
	if err := h.getDelegateInformation(r, nil); err != nil || !slices.Equal(trace, []string{"trust", "assert", "page"}) {
		t.Fatalf("partial trace=%v err=%v", trace, err)
	}
	h.Steps.AssertReflectionPermission = nil
	if err := h.getDelegateInformation(r, nil); err == nil || !strings.Contains(err.Error(), "Assert") {
		t.Fatal("missing Assert erased", err)
	}
	h.Steps.AssertReflectionPermission = func(*linkDesktopControlRuntime, func() error) error { return nil }
	if err := h.withAssert(r, nil); err == nil || !strings.Contains(err.Error(), "did not invoke") {
		t.Fatal("false Assert body success", err)
	}
	h.Steps.AssertReflectionPermission = func(_ *linkDesktopControlRuntime, body func() error) error {
		_ = body()
		_ = body()
		return nil
	}
	if err := h.withAssert(r, nil); err == nil || !strings.Contains(err.Error(), "repeated") {
		t.Fatal("repeated Assert body accepted", err)
	}
}

func TestLinkDesktopAddUserAutoDiscoveryIncrementFailuresAndLiteralOrder(t *testing.T) {
	h, r := autoDiscoveryIncrementFixture(t)
	h.Steps.IsPage = func(*linkDesktopControlRuntime) (bool, error) { return false, nil }
	boom := errors.New("SYNTHETIC method discovery failure")
	var calls []string
	h.Statics.Steps.StringLiteral = func(token uint32, text legacy.Text) (any, error) {
		calls = append(calls, "literal:"+text.String())
		if text.String() == "Page_Load" && token != 0x70038F73 {
			t.Fatal("wrong Load literal token")
		}
		return text, nil
	}
	h.Steps.FromMethod = func(_ *linkDesktopControlRuntime, name, _ any) (bool, error) {
		value := name.(legacy.Text).String()
		calls = append(calls, "method:"+value)
		if value == "Page_Load" {
			return false, boom
		}
		return true, nil
	}
	want := []string{"literal:Page_Init", "method:Page_Init", "literal:Page_Load", "method:Page_Load"}
	if err := h.withNoAssert(r, nil); err != boom || !slices.Equal(calls, want) {
		t.Fatalf("calls=%v err=%v", calls, err)
	}
	calls = nil
	h.Steps.FromMethod = nil
	if err := h.withNoAssert(r, nil); err == nil || !slices.Equal(calls, []string{"literal:Page_Init"}) {
		t.Fatalf("pending call did not follow ldstr: %v %v", calls, err)
	}
}
