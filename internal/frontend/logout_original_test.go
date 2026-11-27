package frontend

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestLogoutOriginalConfirmationStructureAndNativePost(t *testing.T) {
	for _, custom := range []bool{false, true} {
		view := nativeLogoutTestView()
		if custom {
			view.CustomLayout = &NativePageLayout{Template: logoutTestCustom}
		}
		var out bytes.Buffer
		if err := RenderLogout(&out, view); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		last := -1
		for _, part := range []string{`class="mains kl-logout-mains"`, `class="subtitle" id="logout-title"`, `class="content"`, `class="bt1"`, `id="logout-form"`, `type="submit"`, `class="tip"><b>`} {
			at := strings.Index(body, part)
			if at <= last {
				t.Fatal("original logout structure/order missing", part)
			}
			last = at
		}
		for _, part := range []string{`action="/waplogout.html" method="post"`, `name="isGO" value="OK"`, `name="sid" value="fixture-sid"`} {
			if !strings.Contains(body, part) {
				t.Fatal("native logout admission changed", part)
			}
		}
		if strings.Contains(body, `class="kl-native-card`) || strings.Count(body, `id="logout-form"`) != 1 || strings.Contains(body, "waplogout.aspx") {
			t.Fatal("redesigned card, duplicate form, or ASPX action returned")
		}
	}
}

func TestLogoutOriginalStyleIsScopedAndDoesNotMutateContext(t *testing.T) {
	if err := ValidateNativeInlineCSS(logoutOriginalCSS); err != nil {
		t.Fatal(err)
	}
	view := nativeLogoutTestView()
	view.InlineCSS = make([]string, 1, 3)
	view.InlineCSS[0] = `.source-style{color:red}`
	original := ClonePageContext(view.PageContext)
	var out bytes.Buffer
	if err := RenderLogout(&out, view); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(view.PageContext, original) || !strings.Contains(out.String(), `height:32px;min-height:32px`) || !strings.Contains(out.String(), `.kl-native #main.kl-logout-page`) {
		t.Fatal("style escaped page scope or mutated producer input")
	}
	if strings.Contains(logoutOriginalCSS, "max-width:460px") || strings.Contains(logoutOriginalCSS, "max-width:720px") {
		t.Fatal("logout must keep the selected skin's mains width")
	}
}

func TestLogoutOriginalDeniedKeepsSafePresentation(t *testing.T) {
	view := nativeLogoutTestView()
	view.Outcome = LogoutDenied
	view.Message = "<b>denied</b>"
	var out bytes.Buffer
	if err := RenderLogout(&out, view); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	if strings.Contains(body, "logout-form") || strings.Contains(body, "fixture-sid") || strings.Contains(body, logoutOriginalCSS) || !strings.Contains(body, "&lt;b&gt;denied&lt;/b&gt;") {
		t.Fatal("denied page exposed confirmation data or trusted markup")
	}
}
