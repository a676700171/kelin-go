package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeWebAdminPathTestSettings(t *testing.T, values map[string]*string) *legacy.AppSettings {
	t.Helper()
	settings, err := legacy.NewAppSettings(values)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestNativeAdminForumWebAdminPathDefaultsOnlyActualEmptySource(t *testing.T) {
	empty := ""
	for _, values := range []map[string]*string{{}, {"KL_Admin_Path": nil}, {"KL_Admin_Path": &empty}} {
		settings := nativeWebAdminPathTestSettings(t, values)
		got, err := nativeAccountAdminForumWebAdminPath(settings)
		if err != nil || got != "admin" {
			t.Fatal(got, err)
		}
	}
}

func TestNativeAdminForumWebAdminPathNilOwnerIsPendingNotInventedAdmin(t *testing.T) {
	var missing *legacy.AppSettings
	if got, err := nativeAccountAdminForumWebAdminPath(missing); got != "" || !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal("missing owner fabricated default", got, err)
	}
	settings := nativeWebAdminPathTestSettings(t, nil)
	if got, err := nativeAccountAdminForumWebAdminPath(settings); got != "" || !errors.Is(err, legacy.ErrAppSettingsPending) {
		t.Fatal("nil map fabricated owner", got, err)
	}
}

func TestNativeAdminForumWebAdminPathPreservesEveryNonemptyRawValue(t *testing.T) {
	for _, raw := range []string{"admin", "ADMIN", "AdMiN", "hjw", "HJW", "hJw", " admin ", "\t", "\r\n", "/admin", "admin/", "../hjw", "unknown", "\u4e2d\u6587", "\x00"} {
		value := raw
		settings := nativeWebAdminPathTestSettings(t, map[string]*string{"KL_Admin_Path": &value})
		got, err := nativeAccountAdminForumWebAdminPath(settings)
		if err != nil || got != raw {
			t.Fatal("trim/lower/path guess introduced", raw, got, err)
		}
	}
}

func TestNativeAdminForumWebAdminPathConsumesActualImmutableSettingsSnapshot(t *testing.T) {
	raw := "hjw"
	values := map[string]*string{"KL_Admin_Path": &raw}
	settings := nativeWebAdminPathTestSettings(t, values)
	raw = "admin"
	values["KL_Admin_Path"] = nil
	for range 2 {
		got, err := nativeAccountAdminForumWebAdminPath(settings)
		if err != nil || got != "hjw" {
			t.Fatal("mutable external config became source", got, err)
		}
	}
	newSettings := nativeWebAdminPathTestSettings(t, values)
	got, err := nativeAccountAdminForumWebAdminPath(newSettings)
	if err != nil || got != "admin" {
		t.Fatal("actual new null source default", got, err)
	}
}

func TestNativeAdminForumWebAdminPathUsesOriginalASCIIInsensitiveSettingKey(t *testing.T) {
	raw := "hJw"
	for _, key := range []string{"KL_Admin_Path", "kl_admin_path", "KL_ADMIN_PATH"} {
		settings := nativeWebAdminPathTestSettings(t, map[string]*string{key: &raw})
		got, err := nativeAccountAdminForumWebAdminPath(settings)
		if err != nil || got != raw {
			t.Fatal(key, got, err)
		}
	}
}

func TestNativeAdminForumWebAdminPathDoesNotUseOtherConfigurationKeys(t *testing.T) {
	noise := "hjw"
	settings := nativeWebAdminPathTestSettings(t, map[string]*string{"UnrelatedSetting": &noise, "Admin_Path": &noise, "OriginalPath": &noise, "Host": &noise})
	got, err := nativeAccountAdminForumWebAdminPath(settings)
	if err != nil || got != "admin" {
		t.Fatal("another key/request-looking value substituted", got, err)
	}
}

func TestNativeAdminForumWebAdminPathReadsExactlyOneOriginalSetting(t *testing.T) {
	source, err := os.ReadFile("native_admin_forum_web_timeout_selection.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "selector", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	reads, keys := 0, 0
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			t.Fatal("unexpected selector call form")
			return false
		}
		if selector.Sel.Name == "GetAppString" {
			reads++
			owner, ok := selector.X.(*ast.Ident)
			if !ok || owner.Name != "settings" {
				t.Fatal("not actual supplied settings owner")
			}
		}
		if selector.Sel.Name == "TextFromString" {
			keys++
			if len(call.Args) != 1 {
				t.Fatal("wrong key construction")
			}
			literal, ok := call.Args[0].(*ast.BasicLit)
			if !ok || literal.Value != `"KL_Admin_Path"` {
				t.Fatal("other key read", call.Args[0])
			}
		}
		return true
	})
	if reads != 1 || keys != 1 {
		t.Fatal("duplicate/extra configuration lookup", reads, keys)
	}
}

func TestNativeAdminForumWebAdminPathDoesNotImplementFrontendOrRequestPolicy(t *testing.T) {
	source, err := os.ReadFile("native_admin_forum_web_timeout_selection.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "selector", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Imports) != 1 || file.Imports[0].Path.Value != `"kelin-go/internal/legacy"` {
		t.Fatal("request/frontend/path/environment dependencies introduced")
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			t.Fatal("unexpected policy call")
			return false
		}
		switch selector.Sel.Name {
		case "GetAppString", "TextFromString", "String":
		default:
			t.Fatal("normalization, display qualification or request policy introduced", selector.Sel.Name)
		}
		return true
	})
}
