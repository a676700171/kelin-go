package auth

import (
	"errors"
	"kelin-go/internal/legacy"
	"reflect"
	"strings"
	"testing"
)

func albumListFixture(t *testing.T, ref bool) (*WAPAlbumListState, WAPAlbumListPageSteps, map[string]string, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPAlbumListState(x("saved"))
	s.SiteID, s.UserID, s.ClassID, s.SID, s.HTTPStart, s.Ver, s.Lang = x("1000"), x("42"), x("0"), x("session"), x("http://local/"), x("2"), x("0")
	s.Site = struct{}{}
	v := map[string]string{}
	log := []string{}
	p := WAPAlbumListPageSteps{ReferenceTemplate: ref, IsNumeric: WAPAlbumListReferenceIsNumeric,
		RequestValue: func(k legacy.Text) (legacy.Text, error) { log = append(log, k.String()); return x(v[k.String()]), nil },
		URLEncode:    func(v legacy.Text) (legacy.Text, error) { log = append(log, "encode"); return v, nil },
		SiteNumber:   func(any, string) (int64, error) { log = append(log, "size"); return 10, nil },
		NewPhotos:    func(legacy.Text) (any, error) { log = append(log, "new-photos"); return "photos", nil },
		NewSubjects:  func(legacy.Text) (any, error) { log = append(log, "new-subjects"); return "subjects", nil },
		Count:        func(any, legacy.Text) (int32, error) { log = append(log, "count"); return 21, nil },
		CheckCurrentPage: func(total, size, page int64) (int64, error) {
			log = append(log, "check")
			return WAPCheckCurrentPage(total, size, page)
		},
		PageLinkTOP: func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			log = append(log, "top")
			return x("top"), nil
		},
		PageLink: func(_, _ legacy.Text, _, _, _ int64, url legacy.Text) (legacy.Text, error) {
			log = append(log, "bottom")
			return url, nil
		},
		List: func(owner any, q WAPMyAlbumQuery) ([]*WAPMyAlbumPhoto, error) {
			log = append(log, "list")
			if owner != "photos" || q.ReferenceTemplate != ref || q.TotalCount != s.Total || q.PageIndex != s.CurrentPage {
				t.Fatal(q)
			}
			return []*WAPMyAlbumPhoto{{ID: 3}}, nil
		},
		Subject: func(owner any, id int64) (*WAPAlbumListSubject, error) {
			log = append(log, "subject")
			if owner != "subjects" {
				t.Fatal(owner)
			}
			return &WAPAlbumListSubject{ID: id}, nil
		},
		ExceptionText: func(error) (legacy.Text, error) { log = append(log, "exception"); return x("captured"), nil },
	}
	return s, p, v, &log
}

func TestWAPAlbumListPageDefaultsAndOrder(t *testing.T) {
	for _, ref := range []bool{false, true} {
		s, p, v, log := albumListFixture(t, ref)
		v["backurl"] = "ignored"
		if err := LoadWAPAlbumListPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"action", "smalltypeid", "touserid", "key", "size", "new-photos", "getTotal", "count", "page", "check", "encode", "top", "bottom", "list"}
		if !reflect.DeepEqual(*log, want) || s.ToUserID.String() != "42" || s.SmallTypeID.String() != "0" || s.BackURL.String() != "" || s.Total != 21 || s.PageSize != 10 || s.Index != 0 {
			t.Fatal(*log, s)
		}
		if s.Condition.String() != " userid = 1000 and makerid=42" || strings.Contains(s.LinkURL.String(), "sid=session") == ref || strings.Contains(s.LinkURL.String(), "backurl") {
			t.Fatal(s.Condition, s.LinkURL)
		}
	}
}

func TestWAPAlbumListPageOwnerSearchTotalAndSubject(t *testing.T) {
	for _, ref := range []bool{false, true} {
		for _, target := range []string{"42", "00042", "43"} {
			s, p, v, log := albumListFixture(t, ref)
			v["touserid"], v["smalltypeid"], v["key"], v["getTotal"], v["page"] = target, "20", " cat ", "12", "2"
			if err := LoadWAPAlbumListPage(s, p); err != nil {
				t.Fatal(err)
			}
			want := " userid = 1000 and makerid=" + target
			if target != "42" {
				want += " and ishidden =0 "
			}
			want += " and smalltype = 20 and book_title like '% cat %'"
			if s.Condition.String() != want || s.Total != 12 || s.Index != 10 || s.Book.ID != 20 {
				t.Fatal(s)
			}
			joined := strings.Join(*log, ",")
			if strings.Contains(joined, "count") || !strings.Contains(joined, "getTotal,getTotal,page,page") || !strings.HasSuffix(joined, "list,new-subjects,subject") {
				t.Fatal(joined)
			}
		}
	}
	s, p, v, _ := albumListFixture(t, true)
	s.UserID = legacy.TextFromString("0")
	v["key"] = " \t "
	if err := LoadWAPAlbumListPage(s, p); err != nil || s.Condition.String() != " userid = 1000 and makerid=0 and ishidden =0 " {
		t.Fatal(s.Condition, err)
	}
}

func TestWAPAlbumListPageGodelAndFailureBoundaries(t *testing.T) {
	s, p, v, log := albumListFixture(t, true)
	v["action"] = "godel"
	if err := LoadWAPAlbumListPage(s, p); err != nil || !reflect.DeepEqual(*log, []string{"action", "smalltypeid", "touserid"}) {
		t.Fatal(*log, err)
	}
	for _, ref := range []bool{false, true} {
		s, p, v, _ = albumListFixture(t, ref)
		v["smalltypeid"] = "20"
		p.Subject = func(any, int64) (*WAPAlbumListSubject, error) { return nil, legacy.ErrCLRFormat }
		if err := LoadWAPAlbumListPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := "captured"
		if ref {
			want = "Operation failed."
		}
		if s.ERROR.String() != want || len(s.List) != 1 || s.LinkTOP.String() != "top" {
			t.Fatal(s)
		}
		s, p, _, _ = albumListFixture(t, ref)
		p.List = nil
		if err := LoadWAPAlbumListPage(s, p); !errors.Is(err, ErrWAPAlbumListPending) || s.ERROR.String() != "" {
			t.Fatal(err, s.ERROR)
		}
	}
	s, p, _, _ = albumListFixture(t, true)
	marker := errors.New("request key")
	old := p.RequestValue
	p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
		if k.String() == "key" {
			return nil, marker
		}
		return old(k)
	}
	if err := LoadWAPAlbumListPage(s, p); err != marker || s.ERROR.String() != "" {
		t.Fatal(err, s.ERROR)
	}
}
