package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func replyListBasicState() *WAPBookViewState {
	return &WAPBookViewState{
		WAPLoadBodyState: &WAPLoadBodyState{
			SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("1000")},
			Site:         NewWAPUserModel(), Class: NewWAPClassModel(),
		},
		InstanceName: legacy.TextFromString("instance-A"), ID: legacy.TextFromString("101"), Book: NewWAPBBSModel(),
	}
}

func TestWAPBookViewReplyListSelfInsertDefaultRemainsPending(t *testing.T) {
	for _, queryAlias := range []bool{false, true} {
		s := replyListBasicState()
		top := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}, {}}}
		original := append([]*WAPBBSReplyModel(nil), top.Rows...)
		queries, insertions, faces := 0, 0, 0
		p := WAPBookViewReplyListSteps{
			NewReply: func(legacy.Text) (any, error) { return &struct{}{}, nil },
			GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
				queries++
				if queries == 1 || queryAlias {
					return top, nil
				}
				return nil, nil
			},
			Observe: func(e *WAPBookViewEvent) error {
				if e.Stage == "merge-insert" {
					insertions++
				}
				return nil
			},
			FaceGetter: func(*WAPBookViewState, any, any, any, *WAPClassModel) error { faces++; return nil },
		}
		err := LoadWAPBookViewReplyList(s, nil, nil, nil, p)
		if !errors.Is(err, ErrWAPBookViewPending) || s.ReplyList != top || s.ReplyListTop != top || !reflect.DeepEqual(top.Rows, original) || queries != 2 || insertions != 0 || faces != 0 {
			t.Fatal("default non-returning domain was silently fixed or executed", queryAlias, err)
		}
	}
}

func TestWAPBookViewReplyListOneTopAliasStillCompletes(t *testing.T) {
	s := replyListBasicState()
	top := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}}}
	queries, faces := 0, 0
	p := WAPBookViewReplyListSteps{
		NewReply: func(legacy.Text) (any, error) { return &struct{}{}, nil },
		GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
			queries++
			if queries == 1 {
				return top, nil
			}
			return nil, nil
		},
		OpenCache:  func() (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		FaceGetter: func(*WAPBookViewState, any, any, any, *WAPClassModel) error { faces++; return nil },
	}
	if err := LoadWAPBookViewReplyList(s, nil, nil, nil, p); err != nil || faces != 1 || s.ReplyList != top || len(top.Rows) != 1 {
		t.Fatal("single-top direct alias was changed", err)
	}
}

func TestWAPBookViewReplyListCachePendingIsNotBusinessCatch(t *testing.T) {
	s := replyListBasicState()
	faces, catches := 0, 0
	p := WAPBookViewReplyListSteps{
		NewReply: func(legacy.Text) (any, error) { return &struct{}{}, nil },
		GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
			return nil, nil
		},
		OpenCache: func() (legacy.Text, error) { return legacy.TextFromString("1"), nil },
		Observe: func(e *WAPBookViewEvent) error {
			if e.Stage == "cache-add-catch" {
				catches++
			}
			return nil
		},
		FaceGetter: func(*WAPBookViewState, any, any, any, *WAPClassModel) error { faces++; return nil },
	}
	if err := LoadWAPBookViewReplyList(s, nil, nil, nil, p); !errors.Is(err, ErrWAPBookViewPending) || faces != 0 || catches != 0 {
		t.Fatal("unfinished cache leaf was swallowed as original System.Exception", err)
	}
}

func TestWAPBookViewReplyListTopNullCheckRepeatsEachIteration(t *testing.T) {
	s := replyListBasicState()
	top := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}, {}}}
	ordinary := &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{}}}
	queries, counts, insertions, faces := 0, 0, 0, 0
	p := WAPBookViewReplyListSteps{
		NewReply: func(legacy.Text) (any, error) { return &struct{}{}, nil },
		GetListVo: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSReplyList, error) {
			queries++
			if queries == 1 {
				return top, nil
			}
			return ordinary, nil
		},
		Observe: func(e *WAPBookViewEvent) error {
			if e.Stage == "merge-count" {
				counts++
			}
			return nil
		},
		AfterOperation: func(e *WAPBookViewEvent) error {
			if e.Stage == "merge-insert" {
				insertions++
				s.ReplyListTop = (*WAPBBSReplyList)(nil)
			}
			return nil
		},
		OpenCache:  func() (legacy.Text, error) { return legacy.TextFromString("0"), nil },
		FaceGetter: func(*WAPBookViewState, any, any, any, *WAPClassModel) error { faces++; return nil },
	}
	if err := LoadWAPBookViewReplyList(s, nil, nil, nil, p); err != nil || counts != 1 || insertions != 1 || faces != 1 || s.ReplyList != ordinary || len(ordinary.Rows) != 2 || ordinary.Rows[0] != top.Rows[0] {
		t.Fatal("reached top-null check was cached outside original loop", err, counts, insertions, faces)
	}
}
