package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

type nativeIdentityTargetFixture struct{ result string }

func (f nativeIdentityTargetFixture) ResolveNativeHomepageModuleTarget(context.Context, string, frontend.PageContext) (string, error) {
	return f.result, nil
}

func TestNativeIdentityNavigationRejectsMappedPrivateQuery(t *testing.T) {
	n := NativeIdentityDefinitionsNavigation{Targets: nativeIdentityTargetFixture{result: "/other.html?siteid=1000&csrf=leak"}, Installed: func(context.Context, string) (bool, error) { return true, nil }}
	if _, err := n.target(context.Background(), "/other.aspx?siteid=1000", frontend.PageContext{SiteID: "1000"}); !errors.Is(err, ErrNativeIdentityDefinitions) {
		t.Fatal("mapped callback bypassed credential revalidation", err)
	}
}

func TestNativeIdentityNavigationUsesOnlyRegisteredSameSiteTargets(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "admitted"}
	n := NativeIdentityDefinitionsNavigation{Installed: func(_ context.Context, path string) (bool, error) {
		return path == frontend.IdentityDefinitionsPath, nil
	}}
	out, err := n.target(context.Background(), "/bbs/smalltypelist.aspx?siteid=1000&sid=admitted&systype=card", page)
	if err != nil || !strings.HasPrefix(out, frontend.IdentityDefinitionsPath+"?") || strings.Contains(out, "sid=") {
		t.Fatal("native route was not admitted or kept original credential", out, err)
	}
	for _, raw := range []string{"/bbs/smalltypelist.aspx?siteid=1001", "/bbs/smalltypelist.aspx?siteid=1000&SITEID=1000", "/bbs/smalltypelist.aspx?sid=other", "/bbs/smalltypelist.aspx?action=goadd", "/bbs/togroupview.html?siteid=1000"} {
		if _, err := n.target(context.Background(), raw, page); err == nil {
			t.Fatal("unadmitted navigation reached a working URL", raw)
		}
	}
}

func TestNativeIdentityHiddenOrderAndDeleteQueryRemainOriginal(t *testing.T) {
	fields := nativeIdentityDefinitionsHidden(frontend.PageContext{SiteID: "1000", ClassID: "0"}, "gomod", "/admin/siteinfo.html?siteid=1000", "token", "9")
	want := []frontend.NativeHiddenField{{Name: "action", Value: "gomod"}, {Name: "siteid", Value: "1000"}, {Name: "classid", Value: "0"}, {Name: "id", Value: "9"}, {Name: "backurl", Value: "/admin/siteinfo.html?siteid=1000"}, {Name: "csrf", Value: "token"}}
	if !reflect.DeepEqual(fields, want) {
		t.Fatal("native hidden order or loaded ID changed", fields)
	}
}

func TestNativeIdentityUnregisteredModuleCannotPublishManagement(t *testing.T) {
	m := &NativeIdentityDefinitionsModule{}
	if value, ready := m.NativeAdminUserModifyIdentityManagementURL(1000); value != "" || ready {
		t.Fatal("unregistered module published guessed management", value, ready)
	}
}
