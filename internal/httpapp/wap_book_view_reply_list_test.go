package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestBookViewReplyListBindingSameFrameOwnersAndActualCacheAdd(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name             string
		top, ordinary    int
		duplicate, alias bool
		pending          bool
	}{
		{name: "reversed-top-before-ordinary", top: 2, ordinary: 1},
		{name: "one-top-alias", top: 1, ordinary: -1, alias: true},
		{name: "both-null", top: -1, ordinary: -1},
		{name: "duplicate-add-keeps-old-value", top: 2, ordinary: 1, duplicate: true},
		{name: "original-unbounded-alias-pending", top: 2, ordinary: -1, alias: true, pending: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := runtimeWAPRender(t)
			if err := f.WAPCache.Fields().SetText("enabled", text("1")); err != nil {
				t.Fatal(err)
			}
			s := &auth.WAPBookViewState{WAPLoadBodyState: auth.NewWAPHomepageState()}
			s.SiteID, s.ID, s.InstanceName = text("1000"), text("101"), text("original instance")
			s.Class, s.Site, s.Book = auth.NewWAPClassModel(), auth.NewWAPUserModel(), auth.NewWAPBBSModel()
			s.Class.IsModel, s.Book.BookRe = 4, 11
			makeList := func(n int, base int64) *auth.WAPBBSReplyList {
				if n < 0 {
					return nil
				}
				list := &auth.WAPBBSReplyList{}
				for i := 0; i < n; i++ {
					list.Rows = append(list.Rows, &auth.WAPBBSReplyModel{ID: base + int64(i)})
				}
				return list
			}
			top, ordinary := makeList(tc.top, 20), makeList(tc.ordinary, 10)
			bbs, user, ad, reply := new(int), new(int), new(int), new(int)
			key := text("bbsRe1000101")
			oldCache, newCache := f.WAPCache.BBSRe.Load(), &auth.WAPDictionary[any]{}
			cached := new(int)
			if tc.duplicate {
				if err := oldCache.Add(key, cached); err != nil {
					t.Fatal(err)
				}
			}
			terminal := errors.New("face boundary")
			queries, constructors, faces := 0, 0, 0
			stores := []string{}
			body := auth.WAPBookViewBodySteps{Navigation: auth.WAPBookViewNavigationSteps{
				ReplyCache: auth.WAPBookViewReplyCacheSteps{
					OpenCache: func() (legacy.Text, error) { return text("0"), nil },
					FaceGetter: func(frame *auth.WAPBookViewState, u, a, owner any, class *auth.WAPClassModel) error {
						faces++
						if frame != s || u != user || a != ad || owner != bbs || class != s.Class || queries != 2 {
							t.Fatal("reply list continuation lost original frame/owners")
						}
						return terminal
					},
				},
				ReplyList: auth.WAPBookViewReplyListSteps{
					NewReply: func(instance legacy.Text) (any, error) {
						constructors++
						if instance.String() != "original instance" {
							t.Fatal("reply constructor changed instance")
						}
						return reply, nil
					},
					GetListVo: func(owner any, size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
						queries++
						wantWhere, wantSize, wantTotal := "  devid='1000' and bookid=101 and ischeck=0 and book_top=1 ", int64(10), int64(10)
						if queries == 2 {
							wantWhere, wantSize, wantTotal = "  devid='1000' and bookid=101 and ischeck=0 and book_top=0 ", 4, 11
						}
						if owner != reply || index != 1 || fields.String() != "*" || order.String() != "id" || direction != 1 || size != wantSize || total != wantTotal || where.String() != wantWhere {
							t.Fatal("saved reply BLL or original query parameters changed")
						}
						if queries == 1 {
							return top, nil
						}
						return ordinary, nil
					},
				},
			}}
			body = f.WAPBLL.BindBookViewBody(context.Background(), body)
			p := f.bindBookViewCharge(context.Background(), s, bbs, nil, auth.WAPHomepageSteps{}, body, auth.WAPBookViewChargeSteps{
				AfterStore: func(frame *auth.WAPBookViewState, name string, value any, offset int) error {
					if frame != s {
						t.Fatal("reply store replaced page frame")
					}
					stores = append(stores, name)
					return nil
				},
				AfterOperation: func(event *auth.WAPBookViewEvent) error {
					if event.Stage == "cache-dictionary" {
						if event.Value != oldCache {
							t.Fatal("cache Add did not capture reached dictionary")
						}
						f.WAPCache.BBSRe.Store(newCache)
					}
					return nil
				},
			})
			err := p.CachePolicy(s, user, ad)
			if constructors != 1 || queries != 2 || s.ReplyListTop != top {
				t.Fatal("reply constructor/query/store duplicated or changed", constructors, queries, err)
			}
			if tc.pending {
				if !errors.Is(err, auth.ErrWAPBookViewPending) || faces != 0 || s.ReplyList != top || len(top.Rows) != 2 {
					t.Fatal("unbounded original path was silently repaired", err, faces, s.ReplyList)
				}
				return
			}
			if err != terminal || faces != 1 {
				t.Fatal("unported face boundary became success", err, faces)
			}
			wantStores := []string{"relistVoTop", "relistVo"}
			if tc.alias {
				wantStores = append(wantStores, "relistVo")
				if s.ReplyList != top {
					t.Fatal("single top reply holder was cloned")
				}
			} else if s.ReplyList != ordinary {
				t.Fatal("ordinary holder was replaced")
			}
			if !reflect.DeepEqual(stores, wantStores) {
				t.Fatal("reply store order changed", stores, wantStores)
			}
			if tc.top == 2 && tc.ordinary == 1 {
				ids := []int64{}
				for _, row := range ordinary.Rows {
					ids = append(ids, row.ID)
				}
				if !reflect.DeepEqual(ids, []int64{21, 20, 10}) {
					t.Fatal("top Insert(0) order changed", ids)
				}
			}
			value, found, err := oldCache.TryGet(key)
			if err != nil || !found || tc.duplicate && value != cached || !tc.duplicate && value != s.ReplyList {
				t.Fatal("actual captured Add overwrote duplicate or lost null/list reference", value, found, err)
			}
			if _, found, err = newCache.TryGet(key); err != nil || found {
				t.Fatal("Add reloaded replacement dictionary", found, err)
			}
		})
	}
}
