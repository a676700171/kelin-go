package auth

import (
	"kelin-go/internal/legacy"
	"strings"
	"testing"
)

func TestNativeWaBaoFourArgumentNicknameDoesNotUseDateOverload(t *testing.T) {
	matching := WAPCultureSteps{IndexOf: func(source, value legacy.Text) (int, error) {
		return strings.Index(source.String(), value.String()), nil
	}}
	for _, tc := range []struct{ id, lang, ver, want string }{
		{"/badge/VIP.GIF#AbC_suffix#ignored", "2", "2", `<img src="/badge/VIP.GIF" alt="PIC"/> <font color="#AbC">member</font>`},
		{"/badge/vip.png#ff0000", "0", "2", `<font color="#ff0000">member</font>`},
		{"/badge/vip.jpg#123456", "2", "1", `<img src="/badge/vip.jpg" alt="PIC"/> member`},
		{".gif#", "0", "2", "member"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			got, err := NativeWaBaoColorNickname(legacy.TextFromString(tc.id), legacy.TextFromString("member"), legacy.TextFromString(tc.lang), legacy.TextFromString(tc.ver), matching)
			if err != nil || got.String() != tc.want {
				t.Fatal(got.String(), err)
			}
		})
	}
}

func TestNativeWaBaoNicknameRequiresActualCultureSearch(t *testing.T) {
	if _, err := NativeWaBaoColorNickname(legacy.TextFromString("badge"), legacy.TextFromString("member"), legacy.TextFromString("0"), legacy.TextFromString("2"), WAPCultureSteps{}); err == nil {
		t.Fatal("missing original culture search accepted")
	}
}
