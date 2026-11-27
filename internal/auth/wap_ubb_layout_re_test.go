package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func layoutReTestIndex(source, value legacy.Text) (int, error) {
	if source == nil {
		return -1, legacy.ErrCLRNullString
	}
	for i := 0; i+len(value) <= len(source); i++ {
		if slices.Equal(source[i:i+len(value)], value) {
			return i, nil
		}
	}
	return -1, nil
}

func TestWAPLayoutReLinkSourcePatternsAndURLs(t *testing.T) {
	for _, version := range []string{"0", "1", "2", "3"} {
		for _, rewrite := range []string{"", "1", "01", " 1"} {
			w := &WAPWMLContext{Ver: legacy.TextFromString(version), HTTPStart: legacy.TextFromString("/"), SiteID: legacy.TextFromString("1000"), SID: legacy.TextFromString("must-not-appear")}
			calls := 0
			p := WAPLayoutReLinkSteps{IndexOf: layoutReTestIndex, Rewrite: func() (legacy.Text, error) { calls++; return legacy.TextFromString(rewrite), nil }}
			for _, body := range []string{"", "line\nnext", "[b]bold[/b]", "$2 and $&"} {
				calls = 0
				source := legacy.TextFromString("[re=bbs_0]" + body + "[/re]")
				got, err := RewriteWAPLayoutReLink(source, w, p)
				url := "/bbs/book_list.aspx?action=re&amp;siteid=1000&amp;classid=0"
				want := "<a href=\"" + url + "\">" + body + "</a>"
				if version == "0" {
					want = "<a href=\"javascript:alert('UBB\u94fe\u63a5\u81f3:" + url + "');\">" + body + "</a>"
				} else if rewrite == "1" {
					want = "<a href=\"/bbslist-0-1.html?action=re\">" + body + "</a>"
				}
				if err != nil || got.String() != want || calls != map[bool]int{true: 0, false: 1}[version == "0"] {
					t.Fatal(version, rewrite, body, got, err, calls)
				}
			}
		}
	}
	if _, err := NewWAPUBBRegex(wapLayoutRePattern); !errors.Is(err, ErrWAPUBBRegexPattern) {
		t.Fatal("new pattern leaked into the old indexed catalog", err)
	}
}

func TestWAPLayoutReLinkSourceGateAndUTF16(t *testing.T) {
	p := WAPLayoutReLinkSteps{IndexOf: layoutReTestIndex}
	for _, source := range []string{"plain", "[/re][re=bbs_0]later[/re]"} {
		text := legacy.TextFromString(source)
		if got, err := RewriteWAPLayoutReLink(text, nil, p); err != nil || !slices.Equal(got, text) {
			t.Fatal("IndexOf > 0 guard changed", got, err)
		}
	}
	if _, err := RewriteWAPLayoutReLink(legacy.TextFromString("[re=bbs_0][/re]"), nil, p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	p.Rewrite = func() (legacy.Text, error) { return legacy.TextFromString("1"), nil }
	w := &WAPWMLContext{Ver: legacy.TextFromString("2"), HTTPStart: legacy.Text{0xd800}}
	source := append(legacy.TextFromString("[re=bbs_0]"), 0xdfff)
	source = append(source, legacy.TextFromString("[/re]")...)
	before := slices.Clone(source)
	got, err := RewriteWAPLayoutReLink(source, w, p)
	want := append(legacy.TextFromString("<a href=\""), 0xd800)
	want = append(want, legacy.TextFromString("bbslist-0-1.html?action=re\">")...)
	want = append(want, 0xdfff)
	want = append(want, legacy.TextFromString("</a>")...)
	if err != nil || !slices.Equal(got, want) || !slices.Equal(source, before) {
		t.Fatal("UTF-16 or input mutation", got, err)
	}
}

func layoutReTestUBBSteps() WAPUBBSteps {
	return WAPUBBSteps{
		IndexOf: layoutReTestIndex, Lower: legacy.CLRLowerZhCN,
		NewRandom:      func() (WAPChromeRandom, error) { return nil, ErrWAPUBBPending },
		ShowImage:      func(v legacy.Text) (legacy.Text, error) { return v, nil },
		Message:        func(WAPExtendMessageInput, legacy.Text) (legacy.Text, error) { return nil, ErrWAPUBBPending },
		Friend:         func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, ErrWAPUBBPending },
		AllowUA:        func(legacy.Text) (bool, error) { return false, ErrWAPUBBPending },
		AllowIP:        func(legacy.Text) (bool, error) { return false, ErrWAPUBBPending },
		User:           func(*WAPWMLContext) (any, error) { return nil, ErrWAPUBBPending },
		Site:           func(*WAPWMLContext) (any, error) { return nil, ErrWAPUBBPending },
		SessionTimeout: func(any) (int64, error) { return 0, ErrWAPUBBPending },
		IDName:         func(any) (legacy.Text, error) { return nil, ErrWAPUBBPending },
		SiteVIP:        func(any) (legacy.Text, error) { return nil, ErrWAPUBBPending },
		CardName:       func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, ErrWAPUBBPending },
		MyID:           func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, ErrWAPUBBPending },
		Weather:        func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, ErrWAPUBBPending },
		ParseDate:      func(legacy.Text) (time.Time, error) { return time.Time{}, ErrWAPUBBPending },
		Now:            func() (time.Time, error) { return time.Time{}, ErrWAPUBBPending },
		Countdown:      func(time.Time, time.Time) (legacy.Text, error) { return nil, ErrWAPUBBPending },
	}
}

func TestWAPLayoutReHookOrderingAndOldDefault(t *testing.T) {
	p := layoutReTestUBBSteps()
	w := &WAPWMLContext{Ver: legacy.TextFromString("2"), SiteID: legacy.TextFromString("1000")}
	source := legacy.TextFromString("[re=bbs_0]reply[/re]")
	got, err := UBBWAP(source, w, p)
	if err != nil || !slices.Equal(got, source) {
		t.Fatal("old default unexpectedly enabled re", got, err)
	}
	calls := 0
	p.LayoutRe = func(source legacy.Text, context *WAPWMLContext) (legacy.Text, error) {
		calls++
		if context != w || strings.Contains(source.String(), "[/hot]") || !strings.Contains(source.String(), "action=hot") {
			t.Fatal("hook did not receive the post-hot source/shared context", source)
		}
		return legacy.TextFromString("[good=bbs_0]after[/good]"), nil
	}
	got, err = UBBWAP(legacy.TextFromString("[hot=bbs_0]before[/hot]"), w, p)
	if err != nil || calls != 1 || strings.Contains(got.String(), "[/good]") || !strings.Contains(got.String(), "action=good") {
		t.Fatal("hook must run before old good without shifting catalog", got, err, calls)
	}
}
