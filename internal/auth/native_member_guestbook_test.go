package auth

import (
	"kelin-go/internal/legacy"
	"slices"
	"strings"
	"testing"
	"time"
)

// Source-only; NOTRUN. No CLR, DLL, database or browser is invoked here.
func TestNativeMemberGuestbookSIDIndexFaceAndLiteralManager(t *testing.T) {
	now := time.Date(2026, 11, 18, 1, 2, 3, 0, legacy.Shanghai())
	t0 := legacy.TextFromString
	index := func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }
	for _, tc := range []struct{ content, face, level, want string }{{"[SID] KeepCase", "face", "02", "[SID] KeepCase"}, {"X[SID][SID1] KeepCase", " face ", "02", "x[sid2][sid2] keepcase"}, {"X[SID] KeepCase", " 7 ", "00", "[img]face/ 7 .gif[/img]X[SID] KeepCase"}, {"AbC", "", "02", "AbC"}} {
		input := t0(tc.content)
		got, err := NativeMemberGuestbookContent(input, t0(tc.face), t0("01000"), t0("01001"), t0("Nick"), NativeMemberGuestbookManager(t0("0"), tc.level), index, now)
		header := `<a href="/bbs/userinfo.aspx?siteid=01000&amp;touserid=01001">Nick</a> <span class="right">11-18 01:02</span><br/>`
		if err != nil || got.String() != header+tc.want || !slices.Equal(input, t0(tc.content)) {
			t.Fatalf("source transform: %v %s", err, got.String())
		}
	}
	if NativeMemberGuestbookManager(t0("1"), "03") || !NativeMemberGuestbookManager(t0("0"), "01") {
		t.Fatal("invented class-manager or positive-ID gate")
	}
}
func TestNativeMemberGuestbookPagerIsLatestSevenArgumentWitness(t *testing.T) {
	t0 := legacy.TextFromString
	index := func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }
	link := t0("/bbs/userGuessBook.aspx?siteid=1000&amp;classid=0")
	zero, err := NativeMemberGuestbookPageLinks(t0("2"), t0("0"), 0, 5, 0, link, t0(""), index)
	if err != nil || zero.TopVisible || zero.BottomVisible || zero.TopPage != 1 || zero.BottomPage != 1 {
		t.Fatal("source page0 witness differs", zero, err)
	}
	classic, err := NativeMemberGuestbookPageLinks(t0("2"), t0("0"), 10, 5, 2, link, t0(""), index)
	if err != nil || !classic.LoadMore || !classic.Classic || classic.BottomNext != 3 || classic.TopNext != 3 || classic.TopPrevious != 1 || !classic.NeedsNativeScript || len(classic.GETFields) != 2 {
		t.Fatal("latest load-more/classic differs", classic, err)
	}
	grouped, err := NativeMemberGuestbookPageLinks(t0("2"), t0("0"), 50, 5, 4, link, t0("3"), index)
	if err != nil || grouped.Mode != "grouped" || grouped.GroupFirst != 4 || grouped.GroupLast != 6 || grouped.InputPage != 5 {
		t.Fatal("ver2 three-page group differs", grouped, err)
	}
	selected, err := NativeMemberGuestbookPageLinks(t0("2"), t0("0"), 50, 5, 1, link, t0("2"), index)
	if err != nil || !selected.BottomPreviousVisible || selected.BottomPrevious != 0 || selected.SelectLast != 10 {
		t.Fatal("source select boundaries differ", selected, err)
	}
}
func TestNativeMemberGuestbookPagerPreservesSourceSplitFailureBeforeList(t *testing.T) {
	t0 := legacy.TextFromString
	_, err := NativeMemberGuestbookPageLinks(t0("2"), t0("0"), 10, 5, 1, t0("/bbs/userGuessBook.aspx?siteid=1000&amp;classid=0&amp;broken"), t0("1"), func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil })
	if _, ok := err.(*WAPPaginationIndexError); !ok {
		t.Fatal("malformed original GET form did not retain its split boundary", err)
	}
}
