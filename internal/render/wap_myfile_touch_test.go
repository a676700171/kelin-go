package render

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func myFileTouchFixture(t *testing.T, layout, web string) *personalRenderFixture {
	t.Helper()
	v := standardPersonalRenderCase("5", layout, web)
	v.Input["sid"] = legacy.TextFromString("member-token-5")
	f := newPersonalRenderFixture(t, v)
	f.mp.Touch = true
	u := f.myfile.User.(*auth.WAPUserModel)
	u.Nickname, u.Remark, u.HeadImg = legacy.TextFromString("Member A"), legacy.TextFromString("Member biography"), legacy.TextFromString("avatar.gif")
	f.mp.HeadImage = func(http, head legacy.Text) (legacy.Text, error) {
		return bookReplyRenderConcat(legacy.TextFromString(`<img src="`), http, legacy.TextFromString("bbs/head/"), head, legacy.TextFromString(`">`)), nil
	}
	return f
}

func TestWAPMyFileTouchUsesDynamicFieldsAndOriginalLinks(t *testing.T) {
	f := myFileTouchFixture(t, "before[myfile]after", "")
	if ended, err := f.render("myfile"); ended || err != nil {
		t.Fatal(ended, err)
	}
	out := f.f.output.String()
	for _, want := range []string{`class="myfile kl-modern-myfile"`, `class="fileuser"`, `class="Head"`, `bbs/head/avatar.gif`, "Member A", "Member biography", `class="Output">123</p>`, `class="Output">456</p>`, `class="Output">789</p>`, `class="Output">12.35</p>`, `id="Money"`, `id="rmb"`, `id="more"`, "before", "after", "DOWN", "wapstyle/lang.html?siteid="} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, old := range []string{"wapstyle/skin.aspx", "wapstyle/mobileua.aspx", "geetest", "fetch(", "XMLHttpRequest"} {
		if strings.Contains(out, old) {
			t.Errorf("retired or unrelated behavior %q", old)
		}
	}
	if strings.Count(out, "/modern/modern.css") != 1 {
		t.Fatal("assets duplicated or missing")
	}
	if !strings.Contains(out, ".kl-modern-myfile .fileuser .r-item{position:static;inset:auto}") || strings.Contains(out, "&#9662;") {
		t.Fatal("legacy absolute avatar positioning or duplicate arrow returned")
	}
	// Existing actions, class context and SID links must survive the visual swap.
	old := myFileTouchFixture(t, "[myfile]", "")
	old.mp.Touch = false
	if _, err := old.render("myfile"); err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`href="([^"]+)"`)
	for _, match := range links.FindAllStringSubmatch(old.f.output.String(), -1) {
		href := match[1]
		if strings.Contains(href, "wapstyle/skin.aspx") || strings.Contains(href, "wapstyle/mobileua.aspx") {
			continue
		}
		if !strings.Contains(out, `href="`+href+`"`) {
			t.Errorf("lost original action %s", href)
		}
	}
	changed := myFileTouchFixture(t, "[myfile]", "")
	changed.myfile.User.(*auth.WAPUserModel).Money = 314159
	changed.myfile.User.(*auth.WAPUserModel).Nickname = legacy.TextFromString("Member B")
	if _, err := changed.render("myfile"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(changed.f.output.String(), "Member B") || !strings.Contains(changed.f.output.String(), ">314159</p>") {
		t.Fatal("static user values")
	}
}

func TestWAPMyFileTouchPreservesMarkersAndWEBEnd(t *testing.T) {
	f := myFileTouchFixture(t, "unrelated manual layout", "custom without marker")
	f.myfile.Site, f.myfile.User = nil, nil
	f.mp.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { t.Fatal("eager avatar"); return nil, nil }
	f.mp.IsClassAdmin = func(legacy.Text, legacy.Text) (bool, error) { t.Fatal("admin after WEB End"); return false, nil }
	if ended, err := f.render("myfile"); !ended || err != nil || f.f.output.String() != "C[custom without marker]" {
		t.Fatal(ended, err, f.f.output.String())
	}
	f = myFileTouchFixture(t, "manual without marker", "")
	f.mp.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { t.Fatal("manual layout avatar"); return nil, nil }
	if ended, err := f.render("myfile"); ended || err != nil {
		t.Fatal(ended, err)
	}
	if strings.Contains(f.f.output.String(), `class="fileuser"`) {
		t.Fatal("manual database layout replaced")
	}
	f = myFileTouchFixture(t, "[myfile]", "<custom>[view]</custom>")
	f.mp.IsClassAdmin = func(legacy.Text, legacy.Text) (bool, error) {
		t.Fatal("WEB custom template admin branch")
		return false, nil
	}
	if ended, err := f.render("myfile"); !ended || err != nil {
		t.Fatal(ended, err)
	}
	if !strings.HasPrefix(f.f.output.String(), "C[<custom>") || strings.Contains(f.f.output.String(), "DOWN") {
		t.Fatal("WEB Clear/Convert/End changed")
	}
}

func TestWAPMyFileTouchPreservesPermissionChecks(t *testing.T) {
	for _, role := range []string{"00", "01", "02", "03"} {
		for _, classAdmin := range []bool{false, true} {
			f := myFileTouchFixture(t, "[myfile]", "")
			f.myfile.User.(*auth.WAPUserModel).ManagerLevel = legacy.TextFromString(role)
			f.mp.IsClassAdmin = func(legacy.Text, legacy.Text) (bool, error) { return classAdmin, nil }
			if _, err := f.render("myfile"); err != nil {
				t.Fatal(err)
			}
			out := f.f.output.String()
			for path, allowed := range map[string]bool{"admin/basesitemodifywml.aspx": role == "00" || role == "01", "admin/basesitemodifywml00.aspx": role == "00", "admin/admin_waplist.aspx": role == "03" || classAdmin} {
				if strings.Contains(out, path) != allowed {
					t.Errorf("role %s class-admin %v path %s", role, classAdmin, path)
				}
			}
		}
	}
}

func TestWAPMyFileTouchAvatarFailureAndLegacyWML(t *testing.T) {
	f := myFileTouchFixture(t, "[myfile]", "")
	want := errors.New("avatar reader failed")
	f.mp.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, want }
	if _, err := f.render("myfile"); !errors.Is(err, want) {
		t.Fatal(err)
	}
	f = myFileTouchFixture(t, "[myfile]", "")
	f.myfile.Ver = legacy.TextFromString("1")
	f.mp.HeadImage = func(legacy.Text, legacy.Text) (legacy.Text, error) { t.Fatal("WML used touch reader"); return nil, nil }
	if _, err := f.render("myfile"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.f.output.String(), "kl-modern") {
		t.Fatal("low-level legacy WML changed")
	}
}

func TestWAPMyFileTouchRepeatedMarkersAndZeroUnread(t *testing.T) {
	f := myFileTouchFixture(t, "[myfile][myfile]", "")
	f.myfile.MessageCount = legacy.TextFromString("0")
	if _, err := f.render("myfile"); err != nil {
		t.Fatal(err)
	}
	out := f.f.output.String()
	if strings.Count(out, `class="fileuser"`) != 2 || strings.Contains(out, `class="Mail"`) {
		t.Fatal("marker replacement or zero-unread display changed")
	}
	if strings.Count(out, "if(el.hasAttribute('data-kl-myfile-bound'))return;") != 2 || !strings.Contains(out, "el.closest('.kl-modern-myfile').querySelector") {
		t.Fatal("repeated layout scripts must not double-bind earlier controls or toggle a different profile")
	}
}
