package auth

import (
	"errors"
	"kelin-go/internal/legacy"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func albumBookFixture(t *testing.T, reference bool) (*WAPAlbumBookViewState, WAPAlbumBookViewPageSteps, map[string]string, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPAlbumBookViewState(x("saved"))
	s.SiteID, s.ClassID, s.UserID, s.HTTPStart, s.SID, s.Ver, s.Lang = x("1000"), x("886"), x("42"), x("http://local/"), x("session"), x("2"), x("0")
	s.Site = struct{}{}
	s.WML = &WAPWMLContext{}
	v := map[string]string{"id": "3"}
	log := []string{}
	add := func(k string) { log = append(log, k) }
	p := WAPAlbumBookViewPageSteps{
		ReferenceTemplate: reference,
		RequestValue:      func(k legacy.Text) (legacy.Text, error) { add(k.String()); return x(v[k.String()]), nil },
		Query:             func() (legacy.Text, error) { add("query"); return x("raw-query"), nil },
		SiteNumber: func(_ any, k string) (int64, error) {
			add(k)
			if k == "siteid" {
				return 1000, nil
			}
			return 1000, nil
		},
		RewriteOpen: func() (legacy.Text, error) { add("rewrite"); return x("0"), nil },
		CheckViewSubMoney: func(k, url, back legacy.Text) error {
			add("charge")
			if k.String() != "ALB3" || url.String() != "raw-query" || back.String() != "album/book_list.aspx?siteid=1000&amp;classid=886" {
				t.Fatal(k, url, back)
			}
			return nil
		},
		NewPhotos: func(i legacy.Text) (any, error) {
			add("photos")
			if i.String() != "saved" {
				t.Fatal(i)
			}
			return "photos", nil
		},
		Click: func(o any, site, id, kind legacy.Text) error {
			add("click")
			if o != "photos" || site.String() != "1000" || id.String() != "3" || kind.String() != "0" {
				t.Fatal(o, site, id, kind)
			}
			return nil
		},
		Book: func(o any, id int64) (*WAPAlbumBook, error) {
			add("book")
			if o != "photos" || id != 3 {
				t.Fatal(o, id)
			}
			return &WAPAlbumBook{ID: 3, MakerID: 42, Title: x("title"), File: x("large.JPG| \t |second.jpeg"), Image: x("thumb.jpeg"), Size: x("size"), Content: x("body[id]")}, nil
		},
		NewAds: func(legacy.Text) (any, error) { add("ads"); return "ads", nil },
		Ad: func(o any, w legacy.Text) (*WAPAdShowModel, error) {
			add("ad")
			if o != "ads" || w.String() != " and systype='album' and siteid=1000" {
				t.Fatal(o, w)
			}
			return NewWAPAdShowModel(), nil
		},
		IndexOf: func(a, b legacy.Text) (int, error) {
			add("index")
			for i := 0; i+len(b) <= len(a); i++ {
				if slices.Equal(a[i:i+len(b)], b) {
					return i, nil
				}
			}
			return -1, nil
		},
		PageLink: func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			add("pager")
			return url, nil
		},
		PreNext: func(o any, start, site, class, id, order legacy.Text) (*legacy.Text, error) {
			add("next")
			if o != "photos" || order.String() != "desc" {
				t.Fatal(o, order)
			}
			v := x("next")
			return &v, nil
		},
		NewReplies: func(legacy.Text) (any, error) { add("replies"); return "replies", nil },
		Replies: func(o any, q WAPMyAlbumQuery) ([]*WAPAlbumReply, error) {
			add("reply-list")
			if o != "replies" || q.PageSize != 5 || q.PageIndex != 1 || q.TotalCount != 10 || q.OrderType != 1 || q.Where.String() != " devid='1000' and ischeck=0 and bookid=3" {
				t.Fatal(o, q)
			}
			return nil, nil
		},
		Visit: func(v legacy.Text) error {
			add("visit")
			if !strings.Contains(v.String(), "title</a>") {
				t.Fatal(v)
			}
			return nil
		},
		ExceptionText: func(error) (legacy.Text, error) { add("exception"); return x("captured"), nil },
	}
	return s, p, v, &log
}

func TestWAPAlbumBookViewPageOrderAndFiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		s, p, _, log := albumBookFixture(t, reference)
		if err := LoadWAPAlbumBookViewPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"id", "lpage", "view", "viewleave", "MaxPerPage_Content", "vpage", "query", "charge", "photos", "click"}
		if reference {
			want = append(want, "rewrite")
		}
		want = append(want, "book", "action")
		if reference {
			want = append(want, "rewrite")
		}
		want = append(want, "ads", "ad", "index")
		if reference {
			want = append(want, "rewrite")
		}
		want = append(want, "pager", "next", "replies")
		if reference {
			want = append(want, "siteid")
		}
		want = append(want, "reply-list")
		if reference {
			want = append(want, "rewrite")
		}
		want = append(want, "visit")
		if !reflect.DeepEqual(*log, want) {
			t.Fatal(*log, want)
		}
		if s.WML.ID != 3 || s.WML.Title.String() != "title" || len(s.Files) != 2 || s.Files[0].Ext.String() != "JPG" || s.Files[1].File.String() != "second.jpeg" || s.Files[0].Title != nil {
			t.Fatal(s)
		}
		if reference != (s.LPage.String() == "1") || strings.Contains(s.LinkURL.String(), "sid=session") == reference || !strings.Contains(s.Content.String(), "[id]") {
			t.Fatal(s.Content, s.LinkURL, s.LPage)
		}
	}
}

func TestWAPAlbumBookViewPageTryAndPermissionBoundaries(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, kind := range []string{"missing", "review", "hidden", "not-exact-owner"} {
			t.Run(kind+map[bool]string{true: "-reference", false: "-first"}[reference], func(t *testing.T) {
				s, p, _, log := albumBookFixture(t, reference)
				stop := errors.New("Response.End")
				p.IsPending = func(err error) bool { return err == stop }
				old := p.Book
				p.Book = func(o any, id int64) (*WAPAlbumBook, error) {
					b, e := old(o, id)
					switch kind {
					case "missing":
						return nil, e
					case "review":
						b.IsCheck = 1
					case "hidden":
						b.IsHidden = 1
						s.UserID = legacy.TextFromString("43")
					case "not-exact-owner":
						b.IsHidden = 1
						s.UserID = legacy.TextFromString("042")
					}
					return b, e
				}
				p.ShowTip = func(tip, back legacy.Text) error {
					*log = append(*log, "tip")
					if len(tip) == 0 || !strings.HasSuffix(back.String(), "&amp;page="+s.LPage.String()) {
						t.Fatal(tip, back)
					}
					return stop
				}
				if err := LoadWAPAlbumBookViewPage(s, p); err != stop || s.ERROR.String() != "" {
					t.Fatal(err, s.ERROR)
				}
				joined := strings.Join(*log, ",")
				if !strings.HasSuffix(joined, "book,tip") || !strings.Contains(joined, "photos,click") {
					t.Fatal(joined)
				}
			})
		}
	}
	for _, stage := range []string{"charge", "click", "vpage", "missing-ad"} {
		s, p, v, log := albumBookFixture(t, true)
		marker := errors.New("marker")
		switch stage {
		case "charge":
			p.CheckViewSubMoney = func(_, _, _ legacy.Text) error { return marker }
		case "click":
			p.Click = func(any, legacy.Text, legacy.Text, legacy.Text) error { return marker }
		case "vpage":
			v["vpage"] = "bad"
		case "missing-ad":
			p.Ad = nil
		}
		err := LoadWAPAlbumBookViewPage(s, p)
		switch stage {
		case "charge":
			if err != marker || s.ERROR.String() != "" || slices.Contains(*log, "photos") {
				t.Fatal(err, *log)
			}
		case "click":
			if err != nil || s.ERROR.String() != "Operation failed." || slices.Contains(*log, "book") {
				t.Fatal(err, *log)
			}
		case "vpage":
			if !errors.Is(err, legacy.ErrCLRFormat) || slices.Contains(*log, "charge") {
				t.Fatal(err, *log)
			}
		case "missing-ad":
			if !errors.Is(err, ErrWAPAlbumBookViewPending) || s.ERROR.String() != "" {
				t.Fatal(err, s.ERROR)
			}
		}
	}
}

func TestWAPAlbumBookViewPageAvatarProfilesAndLaterPage(t *testing.T) {
	for _, reference := range []bool{false, true} {
		s, p, v, log := albumBookFixture(t, reference)
		v["action"] = "addhead"
		v["vpage"] = "2"
		writes := 0
		p.UpdateSQL = func(q legacy.Text) error {
			writes++
			if reference || q.String() != "update [user] set headimg='album/large.JPG' where userid=42" {
				t.Fatal(q)
			}
			return nil
		}
		p.SetReferenceHead = func(image legacy.Text, user int64) error {
			writes++
			if !reference || image.String() != "album/thumb.jpeg" || user != 42 {
				t.Fatal(image, user)
			}
			return nil
		}
		if err := LoadWAPAlbumBookViewPage(s, p); err != nil || writes != 1 || s.INFO.String() != "OK" || s.CurrentPage != 2 || slices.Contains(*log, "click") {
			t.Fatal(err, writes, *log, s.INFO)
		}
	}
	s, p, v, log := albumBookFixture(t, true)
	s.UserID = legacy.TextFromString("042")
	v["action"] = "addhead"
	if err := LoadWAPAlbumBookViewPage(s, p); err != nil || slices.Contains(*log, "action") {
		t.Fatal(err, *log)
	}
}

func TestWAPAlbumBookViewContentOriginalBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, content, view, leave string
		size, page                 int32
		want                       string
		total, wantPage            int32
		bad                        bool
	}{
		{"plain", "abcde", "", "", 2, 9, "e", 3, 3, false},
		{"markers", "one[next]two[next]", "", "", 100, 2, "two", 2, 2, false},
		{"marker-range", "one[next]two", "", "", 100, 3, "", 2, 3, true},
		{"marker-leave", "one[next]two[next]three", "", "1", 100, 1, "twothree", 3, 1, false},
		{"marker-outside-leave", "one[next]two", "", "2", 100, 1, "one\uff3etwo", 2, 1, false},
		{"leading-marker", "[next]abc", "", "", 100, 1, "abc", 1, 1, false},
		{"keep-id", "[id]", "all", "", 0, 1, "[id]", 0, 1, false},
		{"zero-size", "a", "", "", 0, 1, "", 0, 1, true},
		{"negative-leave", "abc", "", "-1", 2, 1, "", 2, 1, true},
		{"empty", "", "", "", 10, 6, "", 0, 6, false},
	} {
		for _, reference := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{true: "-r", false: "-f"}[reference], func(t *testing.T) {
				s, p, _, _ := albumBookFixture(t, reference)
				s.Book = &WAPAlbumBook{Content: legacy.TextFromString(tc.content)}
				s.ID = legacy.TextFromString("3")
				s.HTTPStartURL = legacy.TextFromString("album-[id].html?lpage=1")
				s.PageSize, s.CurrentPage = tc.size, tc.page
				s.View, s.ViewLeave = legacy.TextFromString(tc.view), legacy.TextFromString(tc.leave)
				p.RewriteOpen = func() (legacy.Text, error) { return legacy.TextFromString("1"), nil }
				err := LoadWAPAlbumBookViewContent(s, p)
				if tc.bad {
					if err == nil {
						t.Fatal("expected source exception")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				want := tc.want
				if reference && tc.view != "all" {
					if want != "" {
						want = "<!--listS-->" + want + "<!--listE-->"
					}
					want += "<span id=\"KL_show_next_list\"></span>"
				}
				if s.Content.String() != want || s.TotalPage != tc.total || s.CurrentPage != tc.wantPage {
					t.Fatal(s.Content, s.TotalPage, s.CurrentPage, want)
				}
				if reference && tc.view != "all" && s.LinkURL.String() != "album-3.html?lpage=1" {
					t.Fatal(s.LinkURL)
				}
			})
		}
	}
	s, p, _, _ := albumBookFixture(t, false)
	s.Book = &WAPAlbumBook{Content: legacy.Text{0xd83d, 0xde00, 'x'}}
	s.PageSize = 1
	if err := LoadWAPAlbumBookViewContent(s, p); err != nil || !slices.Equal(s.Content, legacy.Text{0xd83d}) || s.TotalPage != 3 {
		t.Fatal(err, s.Content, s.TotalPage)
	}
}
