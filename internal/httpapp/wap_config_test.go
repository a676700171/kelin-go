package httpapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPHomepageConfigAndBLLAssemblyIsLazy(t *testing.T) {
	instance, empty, open := "kelinkWAP_Check", "", "1"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance, "KL_CloseWeb_Tip": &empty, "KL_Open_Web": &open})
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil || statics.CloseTip == nil || statics.OpenWeb.String() != "1" {
		t.Fatal("original static settings not initialized", err)
	}
	clocks := 0
	runtime := repository.NewWAPBLLRuntime(repository.Users{}, func() time.Time { clocks++; return time.Time{} })
	flow := LegacyFlow{WAPSettings: settings, WAPStatics: statics, WAPBLL: runtime}
	p := flow.homepageSteps(context.Background(), auth.WAPHomepageSteps{}, auth.WAPLiveIndexWebSteps{})
	if clocks != 0 || p.Bootstrap.NewBLL == nil || p.Defaults.LookupSite == nil || p.Body.User.LookupUser == nil || p.Completion.Tail.CheckView != nil || p.Page.Convert == nil || p.Page.WebTemplate.Template.NewBLL == nil || p.Page.WebTemplate.Template.Factory != nil || p.Page.WebTemplate.Template.Lookup != nil || p.Page.Visit != nil {
		t.Fatal("assembly executed lookup or invented unbound factory/permissions/rendering")
	}
	name, err := p.Bootstrap.Config("InstanceName")
	if err != nil || name.String() != instance {
		t.Fatal(err)
	}
	b, err := p.Bootstrap.NewBLL(name)
	if err != nil || clocks != 0 {
		t.Fatal("BLL constructor tried to open an absent database", err)
	}
	if _, ok := b.(*repository.WAPUserBLL); !ok {
		t.Fatal("assembly fabricated a BLL marker instead of a real instance")
	}
	template, err := p.Page.WebTemplate.Template.NewBLL(name)
	if err != nil || clocks != 0 {
		t.Fatal("template constructor attempted database/clock access", err)
	}
	if _, ok := template.(*repository.WAPTemplateBLL); !ok {
		t.Fatal("template constructor substituted the user BLL")
	}
	if _, err := template.GetModel(1000, 0); !errors.Is(err, auth.ErrWAPBootstrapPending) || clocks != 0 {
		t.Fatal("missing template database became an empty result", err)
	}
	if _, err := p.Defaults.LookupSite(b, legacy.TextFromString("1000")); !errors.Is(err, auth.ErrWAPBootstrapPending) || clocks != 0 {
		t.Fatal("missing actual database became an empty site or permission pass", err)
	}
	if value, err := p.Page.WebTemplate.OpenWeb(); err != nil || value.String() != "1" {
		t.Fatal("ShowWEB_index did not use initialized original static", err)
	}
	if _, err := p.Bootstrap.NewBLL(legacy.TextFromString("unknown")); !errors.Is(err, auth.ErrWAPBootstrapPending) {
		t.Fatal("unsupported connection alias silently used the default database", err)
	}
}

func TestWAPConfiguredCloseBranchDoesNotRequireBLL(t *testing.T) {
	instance, closed := "unmapped-instance", "closed"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance, "KL_CloseWeb_Tip": &closed})
	if err != nil {
		t.Fatal(err)
	}
	statics, err := NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal(err)
	}
	writes, ends := 0, 0
	response := func() (*auth.WAPPageResponse, error) {
		return &auth.WAPPageResponse{Set: func(auth.WAPResponseProperty) error { return nil }, Write: func(v legacy.Text) error {
			writes++
			if v.String() != "<html><title>\u6e29\u99a8\u63d0\u793a</title><body>closed</body></html>" {
				t.Fatal("original close body differs")
			}
			return nil
		}, End: func() error { ends++; return nil }}, nil
	}
	p := (LegacyFlow{WAPSettings: settings, WAPStatics: statics, WAPBLL: repository.NewWAPBLLRuntime(repository.Users{}, nil)}).homepageSteps(context.Background(), auth.WAPHomepageSteps{Body: auth.WAPLoadBodySteps{Response: response}}, auth.WAPLiveIndexWebSteps{})
	s := auth.NewWAPHomepageState()
	if err := p.Load(s); err != nil || s.BLL != nil || writes != 1 || ends != 1 {
		t.Fatal("configuration assembly prechecked unreachable BLL or continued after close", err)
	}
}
