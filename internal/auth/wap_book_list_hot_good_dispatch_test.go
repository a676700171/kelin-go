package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookListHotGoodDefaultDispatchKeepsOriginalCommonFlow(t *testing.T) {
	text := legacy.TextFromString
	for _, action := range []string{"hot", "good"} {
		t.Run(action, func(t *testing.T) {
			s, common, list, ad := bookListPendingFixture(t)
			s.Class.IsModel = 7
			common.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "action" {
					return text(action), nil
				}
				return text(""), nil
			}
			stages := []string{}
			common.Observe = func(e *WAPBookListEvent) error {
				if e.Stage == "bbs-count" || e.Stage == "bbs-list" || e.Stage == "ad-query" || e.Stage == "visit" {
					stages = append(stages, e.Stage)
				}
				if strings.HasPrefix(e.Stage, "cache-") || e.Stage == "func-check" || e.Stage == "bbs-top" {
					t.Fatal("hot/good inherited a class-only branch", e.Stage)
				}
				return nil
			}
			getList := common.GetList
			common.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*WAPBBSList, error) {
				wantSize, wantOrder, wantWhere := int64(10), "book_click", " ischeck=0 and userid=1000"
				if action == "good" {
					wantSize, wantOrder, wantWhere = 7, "id", " ischeck=0 and book_good=1 and userid=1000"
				}
				if size != wantSize || page != 2 || total != 27 || direction != 1 || where.String() != wantWhere || order.String() != wantOrder || fields.String() != wapBookListNewFields {
					t.Fatal("changed original hot/good list arguments", size, page, where, fields, order, total, direction)
				}
				return getList(owner, size, page, where, fields, order, total, direction)
			}
			page := WAPBookListPageSteps{
				New: common, IsManager: func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
				ClassSteps: WAPBookListClassSteps{CheckFunction: func(legacy.Text, int64) error {
					t.Fatal("hot/good invoked class function authorization")
					return nil
				}},
			}
			if err := LoadWAPBookListPage(s, page); err != nil || s.List != list || s.Ad != ad || !textEqual(s.ERROR, "untouched-error") {
				t.Fatal("default action did not preserve common frame/list/ad", err, s.ERROR)
			}
			if !reflect.DeepEqual(stages, []string{"bbs-count", "bbs-list", "ad-query", "visit"}) {
				t.Fatal("original count/list/ad/visit order changed", stages)
			}
			stop := errors.New("explicit action")
			called := false
			override := func(current *WAPBookListState) error { called = current == s; return stop }
			if action == "hot" {
				page.Hot = override
			} else {
				page.Good = override
			}
			if err := LoadWAPBookListPage(s, page); err != stop || !called {
				t.Fatal("explicit action override was replaced", err, called)
			}
		})
	}
}

func TestWAPBookListHotGoodPendingDoesNotBecomeOriginalERROR(t *testing.T) {
	for _, action := range []string{"hot", "good"} {
		for _, boundary := range []string{"NewBBS", "Count", "GetList", "NewAd", "AdModel", "Query", "Visit"} {
			t.Run(action+"/"+boundary, func(t *testing.T) {
				s, p, returnedList, returnedAd := bookListPendingFixture(t)
				initialList, initialAd, initialError := s.List, s.Ad, s.ERROR
				stage := ""
				switch boundary {
				case "NewBBS":
					p.NewBBS, stage = nil, "bbs-new"
				case "Count":
					p.Count, stage = nil, "bbs-count"
				case "GetList":
					p.GetList, stage = nil, "bbs-list"
				case "NewAd":
					p.NewAd, stage = nil, "ad-new"
				case "AdModel":
					p.AdModel, stage = nil, "ad-query"
				case "Query":
					p.Query, stage = nil, "query"
				case "Visit":
					p.Visit, stage = nil, "visit"
				}
				var last *WAPBookListEvent
				p.Observe = func(e *WAPBookListEvent) error { last = e; return nil }
				p.ExceptionString = func(error) (legacy.Text, error) {
					t.Fatal("migration pending was formatted as a CLR business failure")
					return nil, nil
				}
				run := ShowWAPBookListHot
				if action == "good" {
					run = ShowWAPBookListGood
				}
				if err := run(s, p); !errors.Is(err, ErrWAPBookListPending) || !reflect.DeepEqual(s.ERROR, initialError) || last == nil || last.Stage != stage || last.Completed {
					t.Fatal("pending dependency did not stop at its original boundary", err, last)
				}
				wantList, wantAd := initialList, initialAd
				if boundary == "NewAd" || boundary == "AdModel" || boundary == "Query" || boundary == "Visit" {
					wantList = returnedList
				}
				if boundary == "Query" || boundary == "Visit" {
					wantAd = returnedAd
				}
				if s.List != wantList || s.Ad != wantAd {
					t.Fatal("partial list/ad state was rolled back or overwritten")
				}
			})
		}
	}
}
