package httpapp

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeSigninRequestFormFirstWithOriginalEmptyFallback(t *testing.T) {
	values, err := legacy.ParseRequestValues("Action=Admin&Mod=InfoSet&action=unused", []byte("Action=Page&Mod=New&Mod2=del"), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if nativeSigninRaw(values, "Action").String() != "Page" || nativeSigninRaw(values, "Mod").String() != "New" || nativeSigninRaw(values, "Mod2").String() != "del" {
		t.Fatal("query overrode original Form-first fields")
	}
	values, err = legacy.ParseRequestValues("Action=Admin", []byte("Action="), "utf-8")
	if err != nil {
		t.Fatal(err)
	}
	if nativeSigninRaw(values, "Action").String() != "Admin" {
		t.Fatal("empty Form field did not use original query fallback")
	}
}
func TestNativeSigninConfigApplyKeepsOtherFieldsAndRatioStrings(t *testing.T) {
	before := auth.NativeSigninDefaults(1000)
	after, err := nativeSigninApplyConfig(before, map[string]legacy.Text{"coin": legacy.TextFromString("+200"), "CoinIncrease": legacy.TextFromString("1.20")})
	if err != nil || after.Coin != 200 || after.Experience != 100 || after.CoinIncrease.String() != "1.20" || after.ExperienceIncrease.String() != "1.05" {
		t.Fatal(after, err)
	}
}
func TestNativeSigninTypedMoodDoesNotInjectHTML(t *testing.T) {
	inline := nativeSigninInline(legacy.TextFromString("[img]/Signin/face/1.gif[/img]&lt;script&gt;hello&lt;/script&gt;"))
	if len(inline) != 2 || inline[0].Image == nil || inline[0].Image.URL != "/Signin/face/1.gif" || inline[1].Text != "<script>hello</script>" {
		t.Fatal(inline)
	}
	bad := nativeSigninInline(legacy.TextFromString("[img]/Signin/face/../../x.gif[/img]"))
	if len(bad) != 1 || bad[0].Image != nil {
		t.Fatal("untrusted UBB became image", bad)
	}
}
func TestNativeSigninCountdownUsesOriginalIndependentHourThresholds(t *testing.T) {
	now := time.Date(2026, 11, 18, 5, 0, 0, 0, legacy.Shanghai())
	if nativeSigninCountdown(now, false) != "" || !strings.Contains(nativeSigninCountdown(now, true), "\u62a2\u7b7e\u7ed3\u675f") {
		t.Fatal("missing star or >14 threshold changed")
	}
	if nativeSigninCountdown(now.Add(7*time.Hour), true) != "" {
		t.Fatal("6<hours<=14 should be empty")
	}
	if !strings.Contains(nativeSigninCountdown(now.Add(14*time.Hour), true), "5\u5c0f\u65f6") {
		t.Fatal("late countdown changed")
	}
}
func TestNativeSigninGreetingNoInventedFallbackAndActualSelection(t *testing.T) {
	value, err := nativeSigninGreeting(func(n int) int {
		if n != 2 {
			t.Fatal(n)
		}
		return 1
	}, legacy.TextFromString("a|b"))
	if err != nil || value != "b" {
		t.Fatal(value, err)
	}
	if _, err = nativeSigninGreeting(nil, nil); err == nil {
		t.Fatal("NULL greeting fabricated")
	}
}
func TestNativeSigninFacesUseOriginalLabelValuePairing(t *testing.T) {
	faces, err := nativeSigninFaces(legacy.TextFromString("one|two_1.gif|2.gif"))
	if err != nil || len(faces) != 3 || faces[1].Label != "one" || faces[2].Value != "2.gif" {
		t.Fatal(faces, err)
	}
	if _, err = nativeSigninFaces(legacy.TextFromString("one|two_1.gif")); err == nil {
		t.Fatal("unequal original arrays fabricated options")
	}
}
func TestNativeSigninUnwiredServiceFailsBeforeSideEffects(t *testing.T) {
	result, err := (NativeSigninService{}).ResolveSigninPage(context.Background(), httptest.NewRequest("GET", "http://localhost/signin/signin.html?Action=Page&Mod=New&Mod2=del&id=1", nil))
	if err == nil || result.RedirectURL != "" || result.View.Receipt != nil {
		t.Fatal(result, err)
	}
}
