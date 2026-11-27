package auth

import (
	"errors"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkListLatestConfigSlotsRequestAndSession(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		request, saved, expected string
		write                    bool
	}{{"6", "2", "6", true}, {"", "12", "12", false}, {"", "bad", "100", false}} {
		wrote := false
		d, err := ResolveWAPLinkListLatestDisplay(x("8"), x("a|b|c|d|new|f| down |h|pager|bad*40|100|k|1|template"), WAPLinkListLatestConfigSteps{
			RequestValue: func(k legacy.Text) (legacy.Text, error) {
				if k.String() != "buju" {
					t.Fatal("wrong config input")
				}
				return x(tc.request), nil
			},
			IsNumeric: func(v legacy.Text) (bool, error) { _, err := strconv.Atoi(v.String()); return err == nil, nil },
			SessionRead: func(k legacy.Text) (legacy.Text, bool, error) {
				if k.String() != "buju_8" {
					t.Fatal("wrong session scope")
				}
				return x(tc.saved), true, nil
			},
			SessionWrite: func(k, v legacy.Text) error {
				if k.String() != "buju_8" || v.String() != tc.request {
					t.Fatal("unbound session write")
				}
				wrote = true
				return nil
			},
		})
		if err != nil || wrote != tc.write || d.Layout.String() != tc.expected || d.Width.String() != "120" || d.Height.String() != "40" || d.ShowRank.String() != "1" || d.WMLLayout.String() != "template" || d.DownLink.String() != "down" || d.FirstAction.String() != "new" || d.PagerStyle.String() != "pager" {
			t.Fatal("latest config contract differs", err)
		}
	}
	if _, err := ResolveWAPLinkListLatestDisplay(x("8"), x(""), WAPLinkListLatestConfigSteps{}); !errors.Is(err, ErrWAPLinkPending) {
		t.Fatal("missing real config owner silently accepted")
	}
}

func TestWAPLinkListLatestAllLayoutNumbers(t *testing.T) {
	for _, text := range []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15", "16", "100", "1000", "99", "-1"} {
		if _, err := (&WAPLinkListLatestDisplay{Layout: legacy.TextFromString(text)}).LayoutNumber(); err != nil {
			t.Fatal(text, err)
		}
	}
	for _, text := range []string{"unbound", "2147483648", "1.5"} {
		if _, err := (&WAPLinkListLatestDisplay{Layout: legacy.TextFromString(text)}).LayoutNumber(); err == nil || errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("invalid CLR integer accepted or hidden by pending", text, err)
		}
	}
}

func TestWAPLinkListLatestRootClassNullSlotsUseRealSession(t *testing.T) {
	x := legacy.TextFromString
	for _, saved := range []string{"", "16"} {
		p := WAPLinkListLatestConfigSteps{
			RequestValue: func(key legacy.Text) (legacy.Text, error) { return x(""), nil },
			IsNumeric:    func(value legacy.Text) (bool, error) { _, err := strconv.Atoi(value.String()); return err == nil, nil },
			SessionRead: func(key legacy.Text) (legacy.Text, bool, error) {
				if key.String() != "buju_0" {
					t.Fatal("root session key differs", key)
				}
				return x(saved), saved != "", nil
			},
			SessionWrite: func(legacy.Text, legacy.Text) error { t.Fatal("absent layout wrote session"); return nil },
		}
		d, err := ResolveWAPLinkListLatestDisplay(x("0"), nil, p)
		want := saved
		if want == "" {
			want = "0"
		}
		if err != nil || d.Layout.String() != want || d.Width.String() != "0" || d.Height.String() != "0" ||
			len(d.PagerStyle) != 0 || len(d.WMLLayout) != 0 || len(d.DownLink) != 0 {
			t.Fatal("root null slots did not retain defaults and real session", d, err)
		}
		if _, err := ResolveWAPLinkListLatestDisplay(x("8"), nil, p); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("non-root unbound slots were accepted", err)
		}
		p.SessionRead = nil
		if _, err := ResolveWAPLinkListLatestDisplay(x("0"), nil, p); !errors.Is(err, ErrWAPLinkPending) {
			t.Fatal("root default bypassed missing real session", err)
		}
	}
}
