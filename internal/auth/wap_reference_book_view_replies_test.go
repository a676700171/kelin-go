package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestReferenceBookViewRepliesEmptyAndAllTopBeforeTenInsertions(t *testing.T) {
	for _, count := range []int{0, 1, 12} {
		for _, size := range []int64{-1, 1, 100, math.MaxInt64} {
			x := legacy.TextFromString
			s := &WAPBookViewState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: x("0042")}}, ID: x("0568"), InstanceName: x("saved"), Book: &WAPBBSModel{BookRe: 123}}
			s.Class, s.Site = &WAPClassModel{IsModel: size}, &WAPUserModel{MaxPerPageDefault: 0}
			top := &WAPBBSReplyList{}
			for i := 0; i < count; i++ {
				top.Rows = append(top.Rows, &WAPBBSReplyModel{ID: int64(i + 1)})
			}
			var events []string
			p := WAPBookViewReplyListSteps{
				NewReply: func(instance legacy.Text) (any, error) {
					if instance.String() != "saved" {
						t.Fatal(instance)
					}
					events = append(events, "new")
					return "reply", nil
				},
				GetListVo: func(owner any, n, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPBBSReplyList, error) {
					want := size
					if want < 1 {
						want = 10
					}
					if want > 100 {
						want = 100
					}
					if owner != "reply" || n != want || page != 1 || where.String() != "  devid='42' and bookid=568 and ischeck=0 and book_top=0 " || fields.String() != "*" || order.String() != "id" || total != 123 || direction != 1 {
						t.Fatal(owner, n, page, where, total, direction)
					}
					events = append(events, "ordinary")
					return nil, nil
				},
				OpenCache:       func() (legacy.Text, error) { events = append(events, "policy"); return x("1"), nil },
				CacheDictionary: func() (any, error) { return "cache", nil },
				CacheAdd: func(owner any, key legacy.Text, value any) error {
					if owner != "cache" || key.String() != "bbsRe00420568" || value != s.ReplyList || wapNullModelReference(value) {
						t.Fatal(owner, key, value)
					}
					events = append(events, "cache")
					return nil
				},
				FaceGetter: func(current *WAPBookViewState, user, ad, bbs any, class *WAPClassModel) error {
					if current != s || user != "u" || ad != "a" || bbs != "b" || class != s.Class {
						t.Fatal("owners")
					}
					events = append(events, "face")
					return nil
				},
			}
			err := LoadWAPReferenceBookViewReplies(s, "u", "a", "b", p, func(owner any, where legacy.Text, direction int32) (*WAPBBSReplyList, error) {
				if owner != "reply" || where.String() != "  devid='42' and bookid=568 and ischeck=0 and book_top=1 " || direction != 1 {
					t.Fatal(owner, where, direction)
				}
				events = append(events, "top")
				if count == 0 {
					return nil, nil
				}
				return top, nil
			})
			list, castErr := wapBookViewReplyListReference(s.ReplyList)
			if err != nil || castErr != nil || list == nil || len(list.Rows) != min(count, 10) || len(top.Rows) != count || !reflect.DeepEqual(events, []string{"new", "top", "ordinary", "policy", "cache", "face"}) {
				t.Fatal(err, castErr, events, list)
			}
			for i, row := range list.Rows {
				if row != top.Rows[min(count, 10)-1-i] {
					t.Fatal("top direction")
				}
			}
		}
	}
}

func TestReferenceBookViewRepliesCacheFailureScope(t *testing.T) {
	for _, sentinel := range []error{errors.New("dictionary failure"), ErrWAPBookViewPending, ErrWAPBBSAccessPending} {
		s := &WAPBookViewState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("42")}}, ID: legacy.TextFromString("568"), Book: &WAPBBSModel{}}
		s.Class = &WAPClassModel{IsModel: 1}
		faces := 0
		p := WAPBookViewReplyListSteps{NewReply: func(legacy.Text) (any, error) { return "r", nil }, GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
			return nil, nil
		}, OpenCache: func() (legacy.Text, error) { return legacy.TextFromString("1"), nil }, CacheDictionary: func() (any, error) { return nil, sentinel }, CacheAdd: func(any, legacy.Text, any) error { t.Fatal("add after dictionary error"); return nil }, FaceGetter: func(*WAPBookViewState, any, any, any, *WAPClassModel) error { faces++; return nil }}
		err := LoadWAPReferenceBookViewReplies(s, nil, nil, nil, p, func(any, legacy.Text, int32) (*WAPBBSReplyList, error) { return nil, nil })
		pending := errors.Is(sentinel, ErrWAPBookViewPending) || errors.Is(sentinel, ErrWAPBBSAccessPending)
		if pending && (!errors.Is(err, sentinel) || faces != 0) || !pending && (err != nil || faces != 1) {
			t.Fatal(err, faces)
		}
	}
}
