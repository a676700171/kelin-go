package auth

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceContentPreparationFixture(t *testing.T) (*WAPBookViewState, WAPBookViewContentSteps, *int) {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPBookViewState(func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.ID, s.Ver, s.View, s.ViewLeave, s.LinkURL = x("323"), x("3"), x(""), x(""), x("OLD")
	s.PageSize, s.CurrentPage, s.TotalPage = 3, 1, 9
	links := 0
	p := WAPBookViewContentSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			return wapBookListIndexOfForBodyTest(t, source, value), nil
		},
		BuildPageLink: func(frame *WAPBookViewState, _ WAPBookViewContentSteps) (legacy.Text, error) {
			if frame != s {
				t.Fatal("copied content frame")
			}
			links++
			return x("PAGER"), nil
		},
	}
	return s, p, &links
}

func TestWAPReferenceBookContentSourcePagingAndMarkers(t *testing.T) {
	for _, c := range []struct {
		name, body, view, leave, selected string
		page, size, total, finalPage      int64
	}{
		{"first", "ABCDEF", "", "", "ABC", 1, 3, 2, 1},
		{"last", "ABCDEF", "", "", "DEF", 2, 3, 2, 2},
		{"beyond-empty-not-clamped", "ABCDEF", "", "", "", 3, 3, 2, 3},
		{"empty", "", "", "", "", 1, 3, 0, 1},
		{"single", "AB", "", "", "AB", 1, 3, 1, 1},
		{"zero-page-caught", "ABCDEF", "", "", "", 0, 3, 2, 0},
		{"divide-zero-caught", "ABC", "", "", "", 1, 0, 9, 1},
		{"sized-leave", "ABCDEFG", "", "1", "DEFG", 1, 3, 3, 1},
		{"sized-leave-limit-keeps-raw", "ABCDEF", "", "2", "ABCDEF", 1, 3, 2, 1},
		{"sized-leave-invalid-caught", "ABCDEF", "", "bad", "", 1, 3, 2, 1},
		{"marked-first", "A[next]B", "", "", "A", 1, 3, 2, 1},
		{"marked-last", "A[next]B", "", "", "B", 2, 3, 2, 2},
		{"marked-beyond-clamped", "A[next]B[next]", "", "", "B", 3, 3, 2, 2},
		{"marked-one-trailing", "A[next]", "", "", "A", 1, 3, 1, 1},
		{"marked-empty-middle", "A[next][next]B", "", "", "", 2, 3, 3, 2},
		{"marked-leave", "A[next]B[next]C", "", "1", "BC", 1, 3, 3, 1},
		{"marked-leave-limit-keeps-raw", "A[next]B", "", "2", "A\uff3eB", 1, 3, 2, 1},
		{"leading-marker-is-ordinary", "[next]A", "", "", "[next]A", 1, 20, 1, 1},
		{"replace-id-before-size", "A[id]B", "", "", "A323", 1, 4, 2, 1},
		{"all-skips-paging", "A[id][next]B", "all", "bad", "A323[next]B", 99, 0, 9, 99},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, calls := referenceContentPreparationFixture(t)
			x := legacy.TextFromString
			s.Book.BookContent, s.View, s.ViewLeave = x(c.body), x(c.view), x(c.leave)
			s.PageSize, s.CurrentPage = c.size, c.page
			want, link, count := x(c.selected), "OLD", 0
			if c.view != "all" {
				if len(want) > 0 {
					want = concatWAPGateText(x("<!--listS-->"), want, x("<!--listE-->"))
				}
				want = concatWAPGateText(want, x(`<span id="KL_show_next_list"></span>`))
				link, count = "PAGER", 1
			}
			if err := PrepareWAPReferenceBookViewContent(s, p); err != nil || !slices.Equal(s.Content, want) ||
				s.TotalPage != c.total || s.CurrentPage != c.finalPage || *calls != count || s.LinkURL.String() != link || s.Book.BookContent.String() != c.body {
				t.Fatal(err, s.Content, s.TotalPage, s.CurrentPage, *calls, s.LinkURL)
			}
		})
	}
}

func TestWAPReferenceBookContentUTF16AndErrorBoundaries(t *testing.T) {
	x := legacy.TextFromString
	t.Run("raw-surrogate-slice", func(t *testing.T) {
		s, p, _ := referenceContentPreparationFixture(t)
		s.Book.BookContent = legacy.Text{'A', 0xd83d, 0xde00, 'B'}
		s.PageSize = 2
		want := concatWAPGateText(x("<!--listS-->"), legacy.Text{'A', 0xd83d}, x(`<!--listE--><span id="KL_show_next_list"></span>`))
		if err := PrepareWAPReferenceBookViewContent(s, p); err != nil || !slices.Equal(s.Content, want) {
			t.Fatal(err, s.Content)
		}
	})
	t.Run("null-content-before-catch", func(t *testing.T) {
		s, p, links := referenceContentPreparationFixture(t)
		s.Book.BookContent = nil
		if err := PrepareWAPReferenceBookViewContent(s, p); !errors.Is(err, legacy.ErrCLRNullString) || *links != 0 {
			t.Fatal(err, *links)
		}
	})
	t.Run("marker-error-not-caught", func(t *testing.T) {
		s, p, links := referenceContentPreparationFixture(t)
		s.Book.BookContent, s.ViewLeave = x("A[next]B"), x("bad")
		p.LocalCatch = func(error) error { t.Fatal("marker parse reached ordinary catch"); return nil }
		if err := PrepareWAPReferenceBookViewContent(s, p); err == nil || *links != 0 || s.Content.String() != "A\uff3eB" {
			t.Fatal(err, *links, s.Content)
		}
	})
	t.Run("ordinary-catch-discards-instead-of-error-text", func(t *testing.T) {
		s, p, links := referenceContentPreparationFixture(t)
		s.Book.BookContent, s.ViewLeave = x("ABCDEF"), x("bad")
		caught := 0
		p.LocalCatch = func(error) error { caught++; return nil }
		p.ExceptionString = func(error) (legacy.Text, error) { t.Fatal("old exception formatting called"); return nil, nil }
		if err := PrepareWAPReferenceBookViewContent(s, p); err != nil || *links != 1 || caught != 1 || s.Content.String() != `<span id="KL_show_next_list"></span>` {
			t.Fatal(err, *links, caught, s.Content)
		}
	})
	t.Run("pending-escapes-ordinary-catch", func(t *testing.T) {
		s, p, links := referenceContentPreparationFixture(t)
		s.Book.BookContent, s.ViewLeave = x("ABCDEF"), x("bad")
		pending := wapBookViewPending("reference test parse")
		p.ConvertInt32 = func(legacy.Text) (int32, error) { return 0, pending }
		if err := PrepareWAPReferenceBookViewContent(s, p); err != pending || *links != 0 || s.Content.String() != "ABCDEF" {
			t.Fatal(err, *links, s.Content)
		}
	})
	t.Run("link-failure-after-markers", func(t *testing.T) {
		s, p, _ := referenceContentPreparationFixture(t)
		s.Book.BookContent = x("ABCDEF")
		stop := errors.New("URL boundary")
		p.BuildPageLink = func(*WAPBookViewState, WAPBookViewContentSteps) (legacy.Text, error) { return nil, stop }
		if err := PrepareWAPReferenceBookViewContent(s, p); err != stop || s.LinkURL.String() != "OLD" || s.Content.String() != `<!--listS-->ABC<!--listE--><span id="KL_show_next_list"></span>` {
			t.Fatal(err, s.LinkURL, s.Content)
		}
	})
}

func TestWAPReferenceBookContentHookPreservesContinuationAndDenials(t *testing.T) {
	s, p, _ := referenceContentPreparationFixture(t)
	s.Book.BookContent = legacy.TextFromString("ABCDEF")
	user, ad := new(int), new(int)
	stop := errors.New("continuation boundary")
	p.PrepareContent = PrepareWAPReferenceBookViewContent
	p.Next = func(frame *WAPBookViewState, u, a any) error {
		if frame != s || u != user || a != ad || frame.Content.String() != `<!--listS-->ABC<!--listE--><span id="KL_show_next_list"></span>` {
			t.Fatal("wrong reference continuation")
		}
		return stop
	}
	if err := LoadWAPBookViewContent(s, user, ad, p); err != stop {
		t.Fatal(err)
	}
	p.PrepareContent = func(*WAPBookViewState, WAPBookViewContentSteps) error { return stop }
	p.Next = func(*WAPBookViewState, any, any) error { t.Fatal("advanced failed preparation"); return nil }
	if err := LoadWAPBookViewContent(s, user, ad, p); err != stop {
		t.Fatal(err)
	}

	// Whole-post denial replaces the markers along with the inaccessible body;
	// post-render wrapping would incorrectly fabricate an AJAX content region.
	d, charge, terminal, _ := referenceReplyContentFixture(t, true)
	d.Book.BookContent, d.PageSize, d.CurrentPage = legacy.TextFromString("secret"), 10000, 1
	_, prep, _ := referenceContentPreparationFixture(t)
	prep.PrepareContent = PrepareWAPReferenceBookViewContent
	prep.BuildPageLink = func(*WAPBookViewState, WAPBookViewContentSteps) (legacy.Text, error) {
		return legacy.TextFromString("PAGER"), nil
	}
	charge.ReplyDeniedMessage = WAPReferenceReplyDeniedMessage
	prep.Next = func(frame *WAPBookViewState, u, a any) error { return LoadWAPBookViewContentGate(frame, u, a, charge) }
	message, _ := WAPReferenceReplyDeniedMessage()
	if err := LoadWAPBookViewContent(d, nil, nil, prep); err != terminal || !slices.Equal(d.Content, message) || d.LinkURL.String() != "PAGER" {
		t.Fatal(err, d.Content, d.LinkURL)
	}
}
