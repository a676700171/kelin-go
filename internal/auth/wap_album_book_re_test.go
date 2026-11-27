package auth

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func albumReFixture(t *testing.T, reference bool) (*WAPAlbumBookReState, WAPAlbumBookRePageSteps, map[string]string, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPAlbumBookReState(x("saved"), x("5"))
	s.SiteID, s.ClassID, s.UserID, s.HTTPStart, s.SID, s.Ver, s.Lang = x("1000"), x("886"), x("42"), x("http://local/"), x("session"), x("2"), x("0")
	s.Nickname, s.Site, s.Class = x("member"), struct{}{}, NewWAPClassModel()
	v := map[string]string{"id": "3", "content": "comment-body", "backurl": "/album/book_re.aspx?a=1&amp;b=2"}
	log := []string{}
	add := func(name string) { log = append(log, name) }
	p := WAPAlbumBookRePageSteps{
		ReferenceTemplate: reference,
		RequestValue:      func(k legacy.Text) (legacy.Text, error) { add(k.String()); return x(v[k.String()]), nil },
		FormAction:        func() (legacy.Text, error) { add("form-action"); return x(v["form-action"]), nil },
		SiteNumber: func(_ any, key string) (int64, error) {
			add(key)
			if key == "isCheck" {
				return 1, nil
			}
			return 10, nil
		},
		NewPhotos: func(i legacy.Text) (any, error) {
			add("photos")
			if i.String() != "saved" {
				t.Fatal(i)
			}
			return "photos", nil
		},
		NewReplies: func(i legacy.Text) (any, error) {
			add("replies")
			if i.String() != "saved" {
				t.Fatal(i)
			}
			return "replies", nil
		},
		Count: func(o any, w legacy.Text) (int32, error) {
			add("count")
			if o != "replies" || w.String() != " devid='1000' and ischeck=0 and  bookid=3" {
				t.Fatal(o, w)
			}
			return 21, nil
		},
		List: func(o any, q WAPMyAlbumQuery) ([]*WAPAlbumReply, error) {
			add("list")
			if o != "replies" || q.ReferenceTemplate != reference || q.PageSize != s.PageSize || q.PageIndex != s.CurrentPage || q.TotalCount != s.Total || q.OrderType != 1 || q.Fields.String() != "*" || q.OrderField.String() != "id" || !slices.Equal(q.Where, s.Condition) {
				t.Fatal(o, q)
			}
			return []*WAPAlbumReply{{ID: 1}}, nil
		},
		Counter: func(o any, site, id, kind legacy.Text) error {
			add("counter")
			if o != "photos" || site.String() != "1000" || id.String() != s.ID.String() || kind.String() != "1" {
				t.Fatal(o, site, id, kind)
			}
			return nil
		},
		Insert: func(o any, item *WAPAlbumReply) (int32, error) {
			add("insert")
			if o != "replies" || item.DeviceID.String() != "1000" || item.UserID != 42 || item.Nickname.String() != "member" || item.ClassID != 886 || item.BookID != 3 || item.Content.String() != v["content"] || item.IsCheck != 1 || item.HangBiaoShi != 0 {
				t.Fatal(o, item)
			}
			return 7, nil
		},
		CheckCurrentPage: func(total, size, page int64) (int64, error) {
			add("clamp")
			return WAPCheckCurrentPage(total, size, page)
		},
		PageLink: func(_, _ legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
			add("pager")
			return url, nil
		},
		SessionGet: func(k legacy.Text) (any, error) {
			add("session-get")
			if k.String() != "content" {
				t.Fatal(k)
			}
			return nil, nil
		},
		SessionSet: func(k, v legacy.Text) error {
			add("session-set")
			if k.String() != "content" {
				t.Fatal(k)
			}
			return nil
		},
		CheckIPTime: func(interval int64) (bool, error) {
			add("ip")
			if interval != 5 {
				t.Fatal(interval)
			}
			return false, nil
		},
		IndexOf: func(a, b legacy.Text) (int, error) {
			add("indexof")
			for i := 0; i+len(b) <= len(a); i++ {
				if slices.Equal(a[i:i+len(b)], b) {
					return i, nil
				}
			}
			return -1, nil
		},
		Now:           func() (legacy.CLRDateTimeValue, error) { add("now"); return legacy.CLRDateTimeValue{}, nil },
		Visit:         func(v legacy.Text) error { add("visit"); return nil },
		ExceptionText: func(error) (legacy.Text, error) { add("exception"); return x("captured"), nil },
	}
	return s, p, v, &log
}

func TestWAPAlbumBookReRequestProfiles(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			s, p, v, log := albumReFixture(t, reference)
			v["action"] = "add"
			v["content"] = " "
			if err := LoadWAPAlbumBookRePage(s, p); err != nil {
				t.Fatal(err)
			}
			want := []string{"form-action", "id", "lpage", "MaxPerPage_Default", "replies", "getTotal", "count", "page", "clamp", "pager", "list"}
			if !reference {
				want = []string{"action", "id", "lpage", "content", "backurl", "MaxPerPage_Default", "replies", "getTotal", "count", "page", "pager", "list"}
			}
			if !reflect.DeepEqual(*log, want) {
				t.Fatal(*log, want)
			}
			if (s.INFO.String() == "NULL") == reference || (s.LPage.String() == "1") != reference || s.Total != 21 || s.PageSize != 10 || s.KK != 1 || s.CurrentPage != 1 || s.Index != 0 {
				t.Fatal(s)
			}
			if strings.Contains(s.LinkURL.String(), "sid=session") == reference {
				t.Fatal(s.LinkURL)
			}
		})
	}
}

func TestWAPAlbumBookReTotalsAndPages(t *testing.T) {
	for _, reference := range []bool{false, true} {
		for _, tc := range []struct {
			total, page         string
			wantTotal, wantPage int64
			count               bool
			bad                 bool
		}{
			{"", "", 21, 1, true, false}, {"0", "", 21, 1, true, false}, {"00", "", 0, 0, false, false},
			{"12", "2", 12, 2, false, false}, {"12", "2147483648", 12, 2, false, false}, {"2147483648", "", 0, 1, false, true},
		} {
			t.Run(fmt.Sprintf("%v/%s/%s", reference, tc.total, tc.page), func(t *testing.T) {
				s, p, v, log := albumReFixture(t, reference)
				v["getTotal"], v["page"] = tc.total, tc.page
				if err := LoadWAPAlbumBookRePage(s, p); err != nil {
					t.Fatal(err)
				}
				bad := tc.bad || (!reference && tc.page == "2147483648")
				if (s.ERROR.String() != "") != bad {
					t.Fatal(s.ERROR, *log)
				}
				if bad {
					if slices.Contains(*log, "list") {
						t.Fatal(*log)
					}
					return
				}
				wantPage := tc.wantPage
				if !reference && wantPage == 0 {
					wantPage = 1
				}
				if s.Total != tc.wantTotal || s.CurrentPage != wantPage || slices.Contains(*log, "count") != tc.count {
					t.Fatal(s.Total, s.CurrentPage, *log)
				}
			})
		}
	}
	t.Run("null-Convert-not-Parse", func(t *testing.T) {
		s, p, _, log := albumReFixture(t, true)
		request := p.RequestValue
		p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
			if k.String() == "getTotal" {
				*log = append(*log, "getTotal")
				return nil, nil
			}
			return request(k)
		}
		if err := LoadWAPAlbumBookRePage(s, p); err != nil || s.Total != 0 || s.ERROR.String() != "" || slices.Contains(*log, "count") {
			t.Fatal(err, s.Total, s.ERROR, *log)
		}
	})
	t.Run("live-repeated-getTotal", func(t *testing.T) {
		s, p, _, _ := albumReFixture(t, true)
		request := p.RequestValue
		reads := 0
		p.RequestValue = func(k legacy.Text) (legacy.Text, error) {
			if k.String() == "getTotal" {
				reads++
				return legacy.TextFromString([]string{"1", "2", "37"}[reads-1]), nil
			}
			return request(k)
		}
		if err := LoadWAPAlbumBookRePage(s, p); err != nil || reads != 3 || s.Total != 37 {
			t.Fatal(err, reads, s.Total)
		}
	})
	t.Run("class-size-and-first-wrap", func(t *testing.T) {
		s, p, v, log := albumReFixture(t, false)
		s.Class.IsModel = math.MaxInt32
		v["page"] = "3"
		if err := LoadWAPAlbumBookRePage(s, p); err != nil || s.Index != -2 || slices.Contains(*log, "MaxPerPage_Default") {
			t.Fatal(err, s.Index, *log)
		}
	})
	t.Run("size-converts-to-int32-before-bll", func(t *testing.T) {
		s, p, _, log := albumReFixture(t, true)
		s.Class.IsModel = math.MaxInt32 + 1
		if err := LoadWAPAlbumBookRePage(s, p); err != nil || s.ERROR.String() != "Operation failed." || slices.Contains(*log, "replies") {
			t.Fatal(err, s.ERROR, *log)
		}
	})
}

func TestWAPAlbumBookReRejectionsAndRedirect(t *testing.T) {
	for _, branch := range []string{"NULL", "ERR_FORMAT", "REPEAT", "WAITING"} {
		t.Run(branch, func(t *testing.T) {
			s, p, v, log := albumReFixture(t, true)
			v["form-action"] = "add"
			switch branch {
			case "NULL":
				v["content"] = " \t\r\n "
			case "ERR_FORMAT":
				v["content"] = "has$(expression)"
			case "REPEAT":
				p.SessionGet = func(legacy.Text) (any, error) {
					*log = append(*log, "session-get")
					return legacy.TextFromString(v["content"]), nil
				}
			case "WAITING":
				p.CheckIPTime = func(int64) (bool, error) { *log = append(*log, "ip"); return true, nil }
			}
			if err := LoadWAPAlbumBookRePage(s, p); err != nil || s.INFO.String() != branch || slices.Contains(*log, "counter") || !slices.Contains(*log, "list") {
				t.Fatal(err, s.INFO, *log)
			}
			if branch == "NULL" && slices.Contains(*log, "indexof") || branch == "ERR_FORMAT" && slices.Contains(*log, "session-get") || branch == "REPEAT" && slices.Contains(*log, "ip") {
				t.Fatal(*log)
			}
		})
	}
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprintf("guest/%v", reference), func(t *testing.T) {
			s, p, v, log := albumReFixture(t, reference)
			v["action"], v["form-action"] = "add", "add"
			s.UserID = legacy.TextFromString("0")
			ended := errors.New("Response.Redirect terminated")
			p.Redirect = func(url legacy.Text) error {
				want := "http://local/waplogin.aspx?siteid=1000&backurl=/album/book_re.aspx?a=1&b=2"
				if !reference {
					want += "&sid=session"
				}
				if url.String() != want {
					t.Fatal(url)
				}
				return ended
			}
			if err := LoadWAPAlbumBookRePage(s, p); err != ended || slices.Contains(*log, "indexof") || slices.Contains(*log, "list") {
				t.Fatal(err, *log)
			}
		})
	}
}

func TestWAPAlbumBookReAddOrderAndUTF16(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(fmt.Sprint(reference), func(t *testing.T) {
			s, p, v, log := albumReFixture(t, reference)
			v["action"], v["form-action"] = "add", "add"
			v["content"] = "123456789\U0001F642tail"
			full := legacy.TextFromString(v["content"])
			set := p.SessionSet
			p.SessionSet = func(k, value legacy.Text) error {
				if !slices.Equal(value, full) || s.INFO.String() != "OK" {
					t.Fatal(value, s.INFO)
				}
				return set(k, value)
			}
			p.Visit = func(value legacy.Text) error {
				*log = append(*log, "visit")
				label := concatWAPGateText(full[:10], legacy.TextFromString("...</a>"))
				if !slices.Equal(value[len(value)-len(label):], label) {
					t.Fatal(value)
				}
				if strings.HasPrefix(value.String(), "????:") != reference || strings.Contains(value.String(), "sid=[sid]") == reference {
					t.Fatal(value)
				}
				return nil
			}
			if err := LoadWAPAlbumBookRePage(s, p); err != nil {
				t.Fatal(err)
			}
			want := []string{"action", "id", "lpage", "content", "backurl", "indexof", "session-get", "ip", "photos", "counter", "isCheck", "now", "replies", "insert", "session-set", "visit", "MaxPerPage_Default", "replies", "getTotal", "count", "page", "pager", "list"}
			if reference {
				want[0] = "form-action"
				want = append(want[:21], "clamp", "pager", "list")
			}
			if !reflect.DeepEqual(*log, want) || s.INFO.String() != "OK" {
				t.Fatal(*log, want, s.INFO)
			}
		})
	}
}

func TestWAPAlbumBookReCommittedFailureBoundaries(t *testing.T) {
	for _, stage := range []string{"counter", "model", "insert", "session", "visit", "list", "list-pending"} {
		t.Run(stage, func(t *testing.T) {
			s, p, v, log := albumReFixture(t, true)
			v["form-action"] = "add"
			marker := errors.New(stage)
			counter, insert, saved := 0, 0, 0
			p.Counter = func(any, legacy.Text, legacy.Text, legacy.Text) error {
				if stage == "counter" {
					return marker
				}
				counter++
				return nil
			}
			if stage == "model" {
				s.UserID = legacy.TextFromString("not-a-number")
			}
			p.Insert = func(any, *WAPAlbumReply) (int32, error) {
				if stage == "insert" {
					return 0, marker
				}
				insert++
				return 1, nil
			}
			p.SessionSet = func(legacy.Text, legacy.Text) error {
				if stage == "session" {
					return marker
				}
				saved++
				return nil
			}
			p.Visit = func(legacy.Text) error {
				if stage == "visit" {
					return marker
				}
				return nil
			}
			if stage == "list" || stage == "list-pending" {
				p.List = func(any, WAPMyAlbumQuery) ([]*WAPAlbumReply, error) {
					if stage == "list-pending" {
						return nil, ErrWAPAlbumBookRePending
					}
					return nil, marker
				}
			}
			err := LoadWAPAlbumBookRePage(s, p)
			wantCounter, wantInsert, wantSaved := 1, 1, 1
			switch stage {
			case "counter":
				wantCounter, wantInsert, wantSaved = 0, 0, 0
			case "model", "insert":
				wantInsert, wantSaved = 0, 0
			case "session":
				wantSaved = 0
			}
			if counter != wantCounter || insert != wantInsert || saved != wantSaved || (s.INFO.String() == "OK") != (insert == 1) {
				t.Fatal(counter, insert, saved, s.INFO, *log)
			}
			switch stage {
			case "list":
				if err != nil || s.ERROR.String() != "Operation failed." {
					t.Fatal(err, s.ERROR)
				}
			case "list-pending":
				if !errors.Is(err, ErrWAPAlbumBookRePending) || s.ERROR.String() != "" {
					t.Fatal(err, s.ERROR)
				}
			case "model":
				if !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal(err)
				}
			default:
				if err != marker {
					t.Fatal(err)
				}
			}
		})
	}
}
