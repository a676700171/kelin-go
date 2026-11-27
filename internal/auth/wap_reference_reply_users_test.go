package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceReplyUsersState() *WAPBookViewState {
	s := &WAPBookViewState{WAPLoadBodyState: NewWAPHomepageState(), Book: NewWAPBBSModel()}
	s.SiteID = legacy.TextFromString("1000")
	s.Site = &WAPUserModel{Version: legacy.TextFromString("version")}
	return s
}

func TestWAPReferenceReplyUsersFirstFiveDeduplicatedSingleBatch(t *testing.T) {
	s := referenceReplyUsersState()
	owner := new(int)
	s.BLL = owner
	s.ReplyList = &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{UserID: 9}, {UserID: 0}, {UserID: 9}, {UserID: -1}, {UserID: 7}, {UserID: 99}}}
	r := &WAPReferenceReplyUsers{Page: s}
	model := NewWAPUserModel()
	calls := 0
	p := WAPReferenceReplyUserSteps{SiteDefault: func(version legacy.Text, index int32) (legacy.Text, error) {
		if version.String() != "version" || index != 33 {
			t.Fatal(version, index)
		}
		return legacy.TextFromString("0"), nil
	}, LoadUsers: func(b any, site legacy.Text, ids []int64) ([]*WAPUserModel, error) {
		calls++
		if b != owner || site.String() != "1000" || !reflect.DeepEqual(ids, []int64{9, 7}) {
			t.Fatal(b, site, ids)
		}
		return []*WAPUserModel{model}, nil
	}}
	if err := r.Prepare(p); err != nil || calls != 1 || !r.Prepared || len(r.Users) != 1 || r.Users[0] != model {
		t.Fatal(err, r, calls)
	}
}

func TestWAPReferenceReplyUsersDisabledNullEmptyAndFailure(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		flag  string
		list  any
		empty bool
	}{{"1", &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{UserID: 9}}}, false}, {"0", nil, false}, {"0", &WAPBBSReplyList{}, true}, {"0", &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{UserID: 0}}}, true}} {
		s := referenceReplyUsersState()
		s.ReplyList = tc.list
		r := &WAPReferenceReplyUsers{Page: s}
		err := r.Prepare(WAPReferenceReplyUserSteps{SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { return x(tc.flag), nil }, LoadUsers: func(any, legacy.Text, []int64) ([]*WAPUserModel, error) {
			t.Fatal("unreached batch query")
			return nil, nil
		}})
		if err != nil || !r.Prepared || (r.Users != nil) != tc.empty {
			t.Fatal(tc, err, r)
		}
	}
	s := referenceReplyUsersState()
	s.ReplyList = &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{{UserID: 7}}}
	r := &WAPReferenceReplyUsers{Page: s}
	p := WAPReferenceReplyUserSteps{SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { return x("0"), nil }}
	if err := r.Prepare(p); !errors.Is(err, ErrWAPBookViewPending) || r.Prepared {
		t.Fatal(err, r)
	}
	stop := errors.New("batch failure")
	p.LoadUsers = func(any, legacy.Text, []int64) ([]*WAPUserModel, error) { return nil, stop }
	if err := r.Prepare(p); err != stop || r.Prepared {
		t.Fatal(err, r)
	}
	s.ReplyList = &WAPBBSReplyList{Rows: []*WAPBBSReplyModel{nil}}
	if err := r.Prepare(p); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPReferenceReplyUsersPrepareAfterVotesBeforeVisit(t *testing.T) {
	s := referenceReplyUsersState()
	s.Book.IsVote = 1
	r := &WAPReferenceReplyUsers{Page: s}
	vote := &WAPBBSVoteList{}
	var trace []string
	p := WAPBookViewTailSteps{NewVote: func(legacy.Text) (any, error) { trace = append(trace, "vote-new"); return "vote", nil }, GetVoteListVo: func(any, int32, int32, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSVoteList, error) {
		trace = append(trace, "vote-query")
		return vote, nil
	}, BeforeVisit: func(current *WAPBookViewState) error {
		if current != s || s.VoteList != vote {
			t.Fatal("preparation preceded votes")
		}
		trace = append(trace, "users")
		return r.Prepare(WAPReferenceReplyUserSteps{SiteDefault: func(legacy.Text, int32) (legacy.Text, error) { return legacy.TextFromString("1"), nil }})
	}, Visit: func(legacy.Text) error {
		if !r.Prepared {
			t.Fatal("visit preceded user preparation")
		}
		trace = append(trace, "visit")
		return nil
	}}
	if err := LoadWAPBookViewTail(s, nil, nil, nil, p); err != nil || !reflect.DeepEqual(trace, []string{"vote-new", "vote-query", "users", "visit"}) {
		t.Fatal(err, trace)
	}
	stop := errors.New("prepare failure")
	p.BeforeVisit = func(*WAPBookViewState) error { return stop }
	p.Visit = func(legacy.Text) error { t.Fatal("visited after prepare failure"); return nil }
	if err := LoadWAPBookViewTail(s, nil, nil, nil, p); err != stop {
		t.Fatal(err)
	}
}
