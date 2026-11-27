package auth

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceReplyState(t *testing.T) *WAPReferenceBookReplyState {
	t.Helper()
	x := legacy.TextFromString
	s, err := NewWAPReferenceBookReplyState(func(legacy.Text) (legacy.Text, error) { return x(""), nil })
	if err != nil {
		t.Fatal(err)
	}
	r := s.Page
	r.ID, r.SiteID, r.ClassID, r.LPage, r.OT = x("568"), x("1000"), x("873"), x("1"), x("1")
	r.Class = &WAPClassModel{TypePath: x("bbs/index.aspx"), TopicID: x("0"), SmallImg: x(""), BBSFace: x("smile|laugh_a|b"), BBSType: x("x_good|last"), IsModel: 10}
	r.Site = &WAPUserModel{Version: x(""), MaxPerPageDefault: 10}
	r.Book = &WAPBBSModel{ID: 568, BookRe: 20, BookTitle: x("title")}
	r.WML = &WAPWMLContext{}
	return s
}

func TestWAPReferenceBookReplyConstructor(t *testing.T) {
	x := legacy.TextFromString
	want := []string{"InstanceName", "KL_BBSRE_Anonymous_Open", "KL_CheckBBSreCount", "KL_CheckIPTime"}
	for fail := 0; fail <= len(want); fail++ {
		var calls []string
		boom := errors.New("config")
		s, err := NewWAPReferenceBookReplyState(func(key legacy.Text) (legacy.Text, error) {
			calls = append(calls, key.String())
			if len(calls) == fail {
				return nil, boom
			}
			return key, nil
		})
		if fail > 0 {
			if !errors.Is(err, boom) || !slices.Equal(calls, want[:fail]) || s.Page.WAPLoadBodyState != nil {
				t.Fatalf("fail %d: %v %#v", fail, err, calls)
			}
			if fail == 2 && s.Page.Action != nil {
				t.Fatal("initialized fields before second config completed")
			}
			if fail == 3 && (s.Page.Reply != nil || s.Counter != 1 || s.Page.HTML == nil) {
				t.Fatal("partial derived field order")
			}
			continue
		}
		if err != nil || !slices.Equal(calls, want) || !wapReferenceBookReplyValid(s) {
			t.Fatalf("%v %v", err, calls)
		}
		if s.Counter != 1 || s.PageSize != 10 || s.CurrentPage != 1 || s.Page.K != 0 || s.Page.PageSize != 0 || s.Page.CurrentPage != 0 || !slices.Equal(s.ContentMaximum, x("2")) || s.Users != nil {
			t.Fatal("independent constructor defaults")
		}
		s.Counter = math.MaxInt64
		if s.Page.K != 0 {
			t.Fatal("old counter mutated")
		}
	}
}

func TestWAPReferenceBookReplyInputNormalization(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		raw, id string
		page    int64
	}{
		{"", "", 1}, {"0", "", 1}, {"-1", "", 1}, {"+00012", "12", 12},
		{" 42\t", "42", 42}, {"\u00a042\u00a0", "42", 1}, {"\u300042\u3000", "42", 1},
		{"9223372036854775807", "9223372036854775807", 1000}, {"9223372036854775808", "", 1},
		{"2e1", "", 1}, {"12,13", "", 1}, {"1001", "1001", 1000},
	} {
		if got := wapReferencePositiveID(x(c.raw)).String(); got != c.id {
			t.Errorf("id %q = %q", c.raw, got)
		}
		if got := wapReferenceReplyRequestPage(x(c.raw)); got != c.page {
			t.Errorf("page %q = %d", c.raw, got)
		}
		want := c.id
		if want == "" {
			want = "0"
		}
		if got := wapReferenceOptionalID(x(c.raw)).String(); got != want {
			t.Errorf("optional %q = %q", c.raw, got)
		}
	}
	if wapReferencePositiveID(nil) == nil || wapReferenceReplyRequestPage(nil) != 1 {
		t.Fatal("NULL normalization")
	}
	for _, c := range []struct{ n, size, total int64 }{{math.MinInt64, 10, 0}, {0, 10, 0}, {1, 1, 1}, {101, 100, 101}, {math.MaxInt64, 100, 1000000}} {
		if wapReferenceReplyPageSize(c.n) != c.size || wapReferenceReplyTotal(c.n) != c.total {
			t.Fatalf("bounds %#v", c)
		}
	}
}

func referenceReplyPageSteps(s *WAPReferenceBookReplyState, values map[string]string, calls *[]string) WAPReferenceBookReplyPageSteps {
	x := legacy.TextFromString
	return WAPReferenceBookReplyPageSteps{
		WAPBookReplyPageSteps: WAPBookReplyPageSteps{
			Model: WAPUserModelAccessors(),
			RequestValue: func(key legacy.Text) (legacy.Text, error) {
				*calls = append(*calls, "request:"+key.String())
				return x(values[key.String()]), nil
			},
			NewBBSBLL: func(legacy.Text) (any, error) { *calls = append(*calls, "new"); return &struct{}{}, nil },
			GetModel: func(_ any, id int64) (*WAPBBSModel, error) {
				*calls = append(*calls, "model")
				if id != 568 {
					return nil, errors.New("id")
				}
				return s.Page.Book, nil
			},
			ShowTip: func(message, back legacy.Text) error { *calls = append(*calls, "tip:"+message.String()); return nil },
		},
		GetShowImg: func(value, width, kind legacy.Text) (legacy.Text, error) {
			*calls = append(*calls, "title")
			if width.String() != "200" || kind.String() != "bbs" {
				return nil, errors.New("title args")
			}
			return value, nil
		},
		CheckManager: func(allow, admin legacy.Text) (bool, error) {
			*calls = append(*calls, "manager:"+allow.String()+":"+admin.String())
			return true, nil
		},
		ShowReferenceClass: func(*WAPReferenceBookReplyState) error { *calls = append(*calls, "show"); return nil },
		AddReference:       func(*WAPReferenceBookReplyState) error { *calls = append(*calls, "add"); return nil },
	}
}

func TestWAPReferenceBookReplyPage(t *testing.T) {
	x := legacy.TextFromString
	for _, action := range []string{"add", "class", "invalid"} {
		s := referenceReplyState(t)
		var calls []string
		s.Page.Class.TopicID = x("12")
		parts := make([]string, 48)
		parts[38], parts[43], parts[47] = "1", "bad", "1"
		s.Page.Class.SmallImg = x(strings.Join(parts, "|"))
		p := referenceReplyPageSteps(s, map[string]string{"action": action, "id": " +00568 ", "reply": "bad", "replyid": "+002", "touserid": " 9 ", "ot": "01", "sendmsg": "a", "sendmsg2": "b"}, &calls)
		if err := LoadWAPReferenceBookReplyPage(s, p); err != nil {
			t.Fatal(err)
		}
		want := []string{"request:action", "request:id", "request:lpage", "request:ot", "request:sendmsg", "request:sendmsg2", "request:touserid", "request:reply", "request:replyid", "manager:|00|01|03|04|:", "new", "model", "title", "show"}
		if action == "add" {
			want[len(want)-1] = "add"
		}
		if !slices.Equal(calls, want) {
			t.Fatalf("order %v", calls)
		}
		if s.Page.ID.String() != "568" || s.Page.LPage.String() != "1" || s.Page.OT.String() != "0" || s.Page.Reply.String() != "0" || s.ReplyID.String() != "2" || s.ToUserID.String() != "9" || s.ShowAjax.String() != "1" || s.OrderBy.String() != "0" || !s.NeedSecret || s.Page.WML.ID != 568 {
			t.Fatal("page fields")
		}
		if action == "invalid" && s.Page.Action.String() != "" {
			t.Fatal("action not normalized")
		}
	}
}

func TestWAPReferenceBookReplyPageStopsAndReceiver(t *testing.T) {
	x := legacy.TextFromString
	t.Run("invalid", func(t *testing.T) {
		s := referenceReplyState(t)
		var calls []string
		p := referenceReplyPageSteps(s, map[string]string{"id": "bad"}, &calls)
		if err := LoadWAPReferenceBookReplyPage(s, p); err != nil || !strings.HasPrefix(calls[len(calls)-1], "tip:") || slices.Contains(calls, "new") {
			t.Fatalf("%v %v", err, calls)
		}
	})
	t.Run("missing", func(t *testing.T) {
		s := referenceReplyState(t)
		s.Page.Book = nil
		var calls []string
		p := referenceReplyPageSteps(s, map[string]string{"id": "568"}, &calls)
		if err := LoadWAPReferenceBookReplyPage(s, p); err != nil || slices.Contains(calls, "title") || !strings.HasPrefix(calls[len(calls)-1], "tip:") {
			t.Fatalf("%v %v", err, calls)
		}
	})
	t.Run("transfer", func(t *testing.T) {
		s := referenceReplyState(t)
		s.Page.Class.TypePath = x("other")
		var calls []string
		p := referenceReplyPageSteps(s, nil, &calls)
		end := errors.New("End")
		p.Transfer = func(url legacy.Text) error {
			if url.String() != "/wapindex.aspx?siteid=1000&classid=873" {
				t.Fatal(url)
			}
			calls = append(calls, "transfer")
			return nil
		}
		p.End = func() error { calls = append(calls, "end"); return end }
		if err := LoadWAPReferenceBookReplyPage(s, p); !errors.Is(err, end) || !slices.Equal(calls, []string{"transfer", "end"}) {
			t.Fatalf("%v %v", err, calls)
		}
	})
	t.Run("title-receiver", func(t *testing.T) {
		s := referenceReplyState(t)
		old := s.Page.WML
		var calls []string
		p := referenceReplyPageSteps(s, map[string]string{"id": "568"}, &calls)
		p.GetShowImg = func(_, _, _ legacy.Text) (legacy.Text, error) {
			s.Page.WML = &WAPWMLContext{}
			return x("rendered"), nil
		}
		if err := LoadWAPReferenceBookReplyPage(s, p); err != nil || old.Title.String() != "rendered" || s.Page.WML.ID != 568 || s.Page.WML.Title != nil {
			t.Fatalf("%v", err)
		}
	})
	t.Run("assignment-before-failure", func(t *testing.T) {
		s := referenceReplyState(t)
		var calls []string
		p := referenceReplyPageSteps(s, map[string]string{"id": "568", "sendmsg": "saved"}, &calls)
		request := p.RequestValue
		boom := errors.New("sendmsg2")
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "sendmsg2" {
				return nil, boom
			}
			return request(key)
		}
		if err := LoadWAPReferenceBookReplyPage(s, p); !errors.Is(err, boom) || s.Page.SendMsg.String() != "saved" {
			t.Fatal(err)
		}
	})
}

type referenceReplyRandom struct{ t *testing.T }

func (r referenceReplyRandom) NextRange(min, max int) (int, error) {
	if min != 0 || max < 0 {
		r.t.Fatalf("random bounds %d,%d", min, max)
	}
	return 0, nil
}

func referenceReplyShowSteps(t *testing.T) WAPReferenceBookReplyShowClassSteps {
	x := legacy.TextFromString
	return WAPReferenceBookReplyShowClassSteps{
		WAPBookReplyShowClassSteps: WAPBookReplyShowClassSteps{
			RequestValue: func(legacy.Text) (legacy.Text, error) { return x(""), nil },
			NewReply:     func(legacy.Text) (any, error) { return &struct{}{}, nil },
			GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
				return nil, nil
			},
			OpenCache: func() (legacy.Text, error) { return x("0"), nil },
			NewRandom: func() (WAPChromeRandom, error) { return referenceReplyRandom{t}, nil },
		},
		PageLink:     func(_, _ legacy.Text, _, _, _ int64, url, _ legacy.Text) (legacy.Text, error) { return url, nil },
		GetListTopVo: func(any, legacy.Text, int32) (*WAPBBSReplyList, error) { return nil, nil },
		GetUsers:     func(legacy.Text, []int64) ([]*WAPUserModel, error) { return []*WAPUserModel{}, nil },
	}
}

func TestWAPReferenceBookReplyShowClassPaging(t *testing.T) {
	x := legacy.TextFromString
	for _, c := range []struct {
		name                                 string
		size, total                          int64
		page                                 string
		wantSize, wantTotal, wantPage, index int64
	}{
		{"empty", 10, 0, "", 10, 0, 0, -10}, {"negative", -1, -1, "bad", 10, 0, 0, -10},
		{"large", math.MaxInt64, math.MaxInt64, "9223372036854775807", 100, 1000000, 1000, 99900},
		{"last", 10, 15, "1000", 10, 15, 2, 10},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := referenceReplyState(t)
			s.Page.Class.IsModel = c.size
			s.Page.Book.BookRe = c.total
			s.Page.K, s.Page.PageSize, s.Page.CurrentPage = 7, 8, 9
			p := referenceReplyShowSteps(t)
			p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
				if key.String() == "page" {
					return x(c.page), nil
				}
				return x(""), nil
			}
			p.GetListVo = func(_ any, size, page int64, _, _, _ legacy.Text, total int64, dir int32) (*WAPBBSReplyList, error) {
				if size != c.wantSize || page != c.wantPage || total != c.wantTotal || dir != 0 {
					t.Fatalf("query %d %d %d %d", size, page, total, dir)
				}
				return nil, nil
			}
			if err := LoadWAPReferenceBookReplyShowClass(s, p); err != nil || s.Page.ERROR.String() != "" {
				t.Fatalf("%v %v", err, s.Page.ERROR)
			}
			if s.PageSize != c.wantSize || s.Page.Total != c.wantTotal || s.CurrentPage != c.wantPage || s.Page.Index != c.index || s.Page.K != 7 || s.Page.PageSize != 8 || s.Page.CurrentPage != 9 {
				t.Fatalf("paging %+v", s)
			}
			if strings.Contains(s.Page.LinkURL.String(), "&amp;sid=") || !strings.Contains(s.Page.LinkURL.String(), "&amp;mainuserid=") {
				t.Fatal(s.Page.LinkURL.String())
			}
		})
	}
}

func TestWAPReferenceBookReplyShowClassMergeAndAllUsers(t *testing.T) {
	x := legacy.TextFromString
	for _, direction := range []int32{0, 1} {
		s := referenceReplyState(t)
		if direction == 1 {
			s.Page.OT = x("0")
		}
		p := referenceReplyShowSteps(t)
		top := &WAPBBSReplyList{}
		for i := int64(1); i <= 12; i++ {
			top.Rows = append(top.Rows, &WAPBBSReplyModel{ID: i, UserID: i})
		}
		ordinary := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{ID: 99, UserID: 11}, {ID: 100, UserID: 1}, {ID: 101, UserID: 0}}}
		p.GetListVo = func(_ any, _, _ int64, _, _, _ legacy.Text, _ int64, dir int32) (*WAPBBSReplyList, error) {
			if dir != direction {
				t.Fatal(dir)
			}
			return ordinary, nil
		}
		p.GetListTopVo = func(_ any, where legacy.Text, dir int32) (*WAPBBSReplyList, error) {
			if dir != direction || !strings.Contains(where.String(), "book_top=1") {
				t.Fatal(dir, where)
			}
			return top, nil
		}
		var users []int64
		p.GetUsers = func(site legacy.Text, ids []int64) ([]*WAPUserModel, error) {
			if site.String() != "1000" {
				t.Fatal(site)
			}
			users = slices.Clone(ids)
			return nil, nil
		}
		if err := LoadWAPReferenceBookReplyShowClass(s, p); err != nil || s.Page.ERROR.String() != "" {
			t.Fatal(err, s.Page.ERROR)
		}
		if len(ordinary.Rows) != 13 || ordinary.Rows[0].ID != 10 || ordinary.Rows[9].ID != 1 || ordinary.Rows[10].ID != 99 || len(top.Rows) != 12 || !slices.Equal(users, []int64{10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 11}) {
			t.Fatalf("merge/users %v %+v", users, ordinary)
		}
		if s.Users != nil {
			t.Fatal("query nil replaced")
		}
	}
}

func TestWAPReferenceBookReplyShowClassFilterCacheAndErrors(t *testing.T) {
	x := legacy.TextFromString
	t.Run("filter-count", func(t *testing.T) {
		s := referenceReplyState(t)
		p := referenceReplyShowSteps(t)
		count := 0
		p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
			if key.String() == "mainuserid" {
				return x(" +001058 "), nil
			}
			return x(""), nil
		}
		p.GetListCount = func(_ any, where legacy.Text) (int32, error) {
			count++
			if where.String() != "devid='1000' and bookid=568 and ischeck=0 and book_top=0  and userid=1058" {
				t.Fatal(where)
			}
			return 4, nil
		}
		if err := LoadWAPReferenceBookReplyShowClass(s, p); err != nil || count != 1 || s.Page.Total != 4 || s.MainUserID.String() != "1058" {
			t.Fatal(err)
		}
	})
	t.Run("hit-not-merged", func(t *testing.T) {
		s := referenceReplyState(t)
		s.Page.OT = x("0")
		p := referenceReplyShowSteps(t)
		cached := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{ID: 77}}}
		p.OpenCache = func() (legacy.Text, error) { return x("1"), nil }
		p.CacheDictionary = func() (any, error) { return &struct{}{}, nil }
		p.CacheGet = func(_ any, key legacy.Text) (WAPBookViewReplyCacheLookup, error) {
			if key.String() != "bbsRe1000568" {
				t.Fatal(key)
			}
			return WAPBookViewReplyCacheLookup{List: cached}, nil
		}
		p.GetListVo = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
			t.Fatal("cache hit queried")
			return nil, nil
		}
		if err := LoadWAPReferenceBookReplyShowClass(s, p); err != nil || s.Page.ReplyList != cached || len(cached.Rows) != 1 || s.Users == nil {
			t.Fatal(err)
		}
	})
	for _, pending := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary-catch", true: "pending-escape"}[pending], func(t *testing.T) {
			s := referenceReplyState(t)
			p := referenceReplyShowSteps(t)
			boom := errors.New("query")
			if pending {
				boom = ErrWAPBookReplyPending
			}
			p.GetListTopVo = func(any, legacy.Text, int32) (*WAPBBSReplyList, error) { return nil, boom }
			err := LoadWAPReferenceBookReplyShowClass(s, p)
			if pending {
				if !errors.Is(err, boom) || s.Page.ERROR.String() != "" {
					t.Fatal(err)
				}
			} else if err != nil || s.Page.ERROR.String() != "Operation failed." {
				t.Fatal(err)
			}
			if s.Page.Faces != nil {
				t.Fatal("continued after failed top")
			}
		})
	}
	t.Run("disabled-users-and-face-mutation", func(t *testing.T) {
		s := referenceReplyState(t)
		s.Users = []*WAPUserModel{{UserID: 88}}
		before := s.Users
		s.Page.Class.BBSFace = x("invalid")
		s.Page.Class.BBSType = x("invalid")
		p := referenceReplyShowSteps(t)
		p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return x("1"), nil }
		p.GetUsers = func(legacy.Text, []int64) ([]*WAPUserModel, error) { t.Fatal("disabled SQL"); return nil, nil }
		if err := LoadWAPReferenceBookReplyShowClass(s, p); err != nil || s.Page.Class.BBSFace.String() != "_" || s.Page.Class.BBSType.String() != "_" || !reflect.DeepEqual(s.Users, before) {
			t.Fatal(err)
		}
	})
}

func TestWAPReferenceBookReplyPageLinkCapturesArgumentsBeforeStyle(t *testing.T) {
	s := referenceReplyState(t)
	x := legacy.TextFromString
	s.Page.Ver, s.Page.Lang = x("2"), x("0")
	p := referenceReplyShowSteps(t)
	stop := errors.New("page-link-stop")
	p.IsPending = func(err error) bool { return errors.Is(err, stop) }
	p.ArrayPart = func(raw legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
		if delimiter != '|' || index != 40 {
			t.Fatal("style overload")
		}
		s.Page.Ver, s.Page.Lang, s.Page.LinkURL = x("new-version"), x("new-language"), x("new-url")
		s.Page.Total, s.PageSize, s.CurrentPage = 99, 88, 77
		return x("style"), nil
	}
	p.PageLink = func(ver, lang legacy.Text, total, size, page int64, url, style legacy.Text) (legacy.Text, error) {
		if ver.String() != "2" || lang.String() != "0" || total != 20 || size != 10 || page != 1 || strings.Contains(url.String(), "new-url") || style.String() != "style" {
			t.Fatalf("late-captured arguments: %v %v %d %d %d %v %v", ver, lang, total, size, page, url, style)
		}
		return nil, stop
	}
	if err := LoadWAPReferenceBookReplyShowClass(s, p); !errors.Is(err, stop) || s.Page.LinkURL.String() != "new-url" {
		t.Fatal(err)
	}
}
