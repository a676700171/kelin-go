package auth

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPHomepageCultureBindingIsLazyAndIsolated(t *testing.T) {
	called := 0
	index := func(legacy.Text, legacy.Text) (int, error) { called++; return 17, nil }
	starts := func(legacy.Text, legacy.Text) (bool, error) { called++; return true, nil }
	web := &WAPLiveIndexWebSteps{}
	p := (WAPHomepageSteps{Page: WAPLiveIndexSteps{WebTemplate: web}}).WithCulture(WAPCultureSteps{IndexOf: index, StartsWith: starts})
	if called != 0 || web.Template.IndexOf != nil || p.Page.WebTemplate == web {
		t.Fatal("binding invoked a callback or mutated the caller's dependency bundle")
	}
	for _, f := range []WAPCultureIndexOf{p.Input.Source.IndexOf, p.Class.IndexOf, p.Completion.Tail.IndexOf, p.Page.WebTemplate.Template.IndexOf} {
		if got, err := f(nil, nil); got != 17 || err != nil {
			t.Fatal("a direct IndexOf edge was not bound", got, err)
		}
	}
	for _, f := range []WAPCultureStartsWith{p.Body.StartsWith, p.Completion.Tail.StartsWith, p.Page.StartsWith} {
		if got, err := f(nil, nil); !got || err != nil {
			t.Fatal("a direct StartsWith edge was not bound", got, err)
		}
	}
	if called != 7 {
		t.Fatal("culture callbacks were duplicated or skipped")
	}
	missing := p.WithCulture(NewWAPCultureSteps(nil))
	if missing.Input.Source.IndexOf != nil || missing.Class.IndexOf != nil || missing.Completion.Tail.IndexOf != nil || missing.Body.StartsWith != nil || missing.Completion.Tail.StartsWith != nil || missing.Page.StartsWith != nil || missing.Page.WebTemplate.Template.IndexOf != nil {
		t.Fatal("missing runtime culture retained a stale fallback")
	}
	if p.Page.WebTemplate.Template.IndexOf == nil || (WAPHomepageSteps{}).WithCulture(WAPCultureSteps{}).Page.WebTemplate != nil {
		t.Fatal("rebinding changed another request or invented template dependencies")
	}
}
