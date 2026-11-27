package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceViewURLState(t *testing.T) *WAPBookViewState {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return x(""), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.HTTPStart, s.SiteID, s.ClassID, s.LPage, s.STypeLink, s.SID, s.ID = x("/"), x("1000"), x("873"), x("3"), x("&amp;stype=4"), x("DO-NOT-COPY"), x("568")
	s.Ver, s.Lang = x("2"), x("0")
	s.TotalPage, s.PageSize, s.CurrentPage = 8, 100, 2
	return s
}

func TestWAPReferenceViewURLsConfigureBaseAndContentLinks(t *testing.T) {
	x := legacy.TextFromString
	for _, flag := range []string{"0", "1"} {
		s := referenceViewURLState(t)
		var stored []string
		rewrite := func() (legacy.Text, error) { return x(flag), nil }
		err := PrepareWAPReferenceBookViewURL(s, WAPBookViewTitleAuthorSteps{AfterStore: func(_ *WAPBookViewState, name string, v any) error {
			stored = append(stored, v.(legacy.Text).String())
			return nil
		}}, rewrite)
		base := "/bbs/book_view.aspx?siteid=1000&amp;classid=873&amp;lpage=3&amp;stype=4"
		if err != nil || stored[0] != base {
			t.Fatal(err, stored)
		}
		want := base + "&amp;id=568"
		wantStores := 1
		if flag == "1" {
			wantStores = 2
			base = "/bbs-[id].html?lpage=3&amp;stype=4"
			want = "/bbs-568.html?lpage=3&amp;stype=4"
		}
		if s.HTTPStartURL.String() != base || strings.Contains(base, "DO-NOT-COPY") || len(stored) != wantStores {
			t.Fatal(stored, base)
		}
		got, err := BuildWAPReferenceBookViewPageLink(s, WAPBookViewContentSteps{PageLink: func(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			if ver.String() != "2" || lang.String() != "0" || total != 8 || size != 100 || page != 2 || url.String() != want {
				t.Fatal(ver, lang, total, size, page, url)
			}
			return x("LINK"), nil
		}}, rewrite)
		if err != nil || got.String() != "LINK" {
			t.Fatal(got, err)
		}
	}
}

func TestWAPReferenceViewURLsCaptureFieldsAndRetainPartialStore(t *testing.T) {
	x := legacy.TextFromString
	s := referenceViewURLState(t)
	stop := errors.New("rewrite failed")
	if err := PrepareWAPReferenceBookViewURL(s, WAPBookViewTitleAuthorSteps{}, func() (legacy.Text, error) { return nil, stop }); err != stop || !strings.Contains(s.HTTPStartURL.String(), "lpage=3") {
		t.Fatal(s.HTTPStartURL, err)
	}
	s.HTTPStartURL = x("/bbs-[id]")
	var reads []string
	p := WAPBookViewContentSteps{Observe: func(e *WAPBookViewEvent) error {
		if e.Stage == "field-get" {
			reads = append(reads, e.Name)
		}
		return nil
	}, PageLink: func(ver, lang legacy.Text, total, size, current int64, url legacy.Text) (legacy.Text, error) {
		if ver.String() != "5" || url.String() != "/bbs-568" {
			t.Fatal(ver, url)
		}
		return url, nil
	}}
	_, err := BuildWAPReferenceBookViewPageLink(s, p, func() (legacy.Text, error) { s.Ver = x("5"); return x("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	// Source evaluates the six preceding arguments before the final URL argument.
	if strings.Join(reads, ",") != "ver,lang,totalPage,pageSize,CurrentPage,http_start_url,id" {
		t.Fatal(reads)
	}
	s.HTTPStartURL = nil
	if _, err := BuildWAPReferenceBookViewPageLink(s, p, func() (legacy.Text, error) { return x("1"), nil }); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}
