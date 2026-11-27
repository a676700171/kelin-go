package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceListPresentationFixture() (*WAPReferenceBookListPresentation, WAPReferenceBookListPresentationSteps) {
	x := legacy.TextFromString
	s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{
		SIDReadState: &SIDReadState{SiteID: x("1000")},
		Site:         &WAPUserModel{Version: x("settings")}, Class: &WAPClassModel{}, BLL: new(int),
	}}
	p := WAPReferenceBookListPresentationSteps{
		SiteDefault: func(_ legacy.Text, index int32) (legacy.Text, error) {
			if index == 41 {
				return x("500"), nil
			}
			return x("0"), nil
		}, Numeric: legacy.CLRIsNumericZhCN,
	}
	return NewWAPReferenceBookListPresentation(s), p
}

func TestWAPReferenceBookListPresentationSourcePhases(t *testing.T) {
	x := legacy.TextFromString
	r, p := referenceListPresentationFixture()
	var calls []string
	p.SiteText = func(owner any, name string) (legacy.Text, error) {
		if owner != r.Page.Site || name != "Version" {
			t.Fatal("wrong source site receiver")
		}
		calls = append(calls, "version")
		return x("settings"), nil
	}
	p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
		if value.String() != "settings" {
			t.Fatal("wrong version")
		}
		if index == 41 {
			calls = append(calls, "hot-default")
			return x("not-number"), nil
		}
		if index != 33 {
			t.Fatal("unexpected source default index")
		}
		calls = append(calls, "nickname-policy")
		return x("0"), nil
	}
	p.Numeric = func(value legacy.Text) (bool, error) {
		if value.String() != "not-number" || r.Hots.String() != "not-number" {
			t.Fatal("numeric check preceded source assignment")
		}
		calls = append(calls, "numeric")
		return false, nil
	}
	p.ClassText = func(owner *WAPClassModel, name string) (legacy.Text, error) {
		if owner != r.Page.Class || name != "smallimg" {
			t.Fatal("wrong source class receiver")
		}
		calls = append(calls, "smallimg")
		return x(strings.Repeat("|", 42) + " AAbb "), nil
	}
	if r.Hots.String() != "500" || len(r.TitleColor) != 0 {
		t.Fatal("reference constructor defaults")
	}
	if err := r.Begin(p); err != nil {
		t.Fatal(err)
	}
	if err := r.PrepareStyle(p); err != nil {
		t.Fatal(err)
	}
	if err := r.PrepareUsers(p); err != nil {
		t.Fatal(err)
	}
	want := []string{"version", "hot-default", "numeric", "smallimg", "version", "nickname-policy"}
	if !reflect.DeepEqual(calls, want) || r.Hots.String() != "5000" || r.TitleColor.String() != " AAbb " || !r.UsersPrepared {
		t.Fatalf("calls=%v hot=%q color=%q prepared=%v", calls, r.Hots.String(), r.TitleColor.String(), r.UsersPrepared)
	}
}

func TestWAPReferenceBookListPresentationDefaultClassField(t *testing.T) {
	r, p := referenceListPresentationFixture()
	r.Page.Class.SmallImg = legacy.TextFromString(strings.Repeat("|", 42) + "00aAff")
	if err := r.Begin(p); err != nil {
		t.Fatal(err)
	}
	if err := r.PrepareStyle(p); err != nil || r.TitleColor.String() != "00aAff" || !r.StylePrepared {
		t.Fatalf("default class field err=%v color=%q", err, r.TitleColor.String())
	}
}

func TestWAPReferenceBookListPresentationUserCondition(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name      string
		list, top *WAPBBSList
		want      string
	}{
		{"empty-list", &WAPBBSList{}, nil, "siteid=1000 and userid in(0)"},
		{"both-lists", &WAPBBSList{Rows: []*WAPBBSModel{{BookPub: x("1000")}, {BookPub: x("")}, {BookPub: x("1000")}}},
			&WAPBBSList{Rows: []*WAPBBSModel{{BookPub: x(" 1058 ")}}}, "siteid=1000 and userid in(1000,1000, 1058 ,0)"},
		{"raw-null", &WAPBBSList{Rows: []*WAPBBSModel{{BookPub: nil}}}, nil, "siteid=1000 and userid in(,0)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, p := referenceListPresentationFixture()
			r.Begun, r.StylePrepared = true, true
			r.Page.List, r.Page.ListTop = tc.list, tc.top
			var condition legacy.Text
			users := []*WAPUserModel{{UserID: 1000}}
			p.LoadUsers = func(owner any, where legacy.Text) ([]*WAPUserModel, error) {
				if owner != r.Page.BLL {
					t.Fatal("replaced saved BLL")
				}
				condition = where
				return users, nil
			}
			if err := r.PrepareUsers(p); err != nil {
				t.Fatal(err)
			}
			if condition.String() != tc.want || len(r.Users) != 1 || r.Users[0] != users[0] || !r.UsersPrepared {
				t.Fatalf("condition=%q prepared=%v", condition.String(), r.UsersPrepared)
			}
		})
	}
}

func TestWAPReferenceBookListPresentationLazyAndFailure(t *testing.T) {
	x := legacy.TextFromString
	r, p := referenceListPresentationFixture()
	stop := errors.New("numeric stopped")
	p.Numeric = func(legacy.Text) (bool, error) { return false, stop }
	if err := r.Begin(p); !errors.Is(err, stop) || r.Begun || r.Hots.String() != "500" {
		t.Fatalf("begin err=%v state=%+v", err, r)
	}
	if err := r.PrepareStyle(p); !errors.Is(err, ErrWAPBookListPending) {
		t.Fatalf("unprepared style err=%v", err)
	}
	r.Begun, r.StylePrepared = true, true
	r.Page.List = &WAPBBSList{Rows: []*WAPBBSModel{nil}}
	p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return x("1"), nil }
	if err := r.PrepareUsers(p); err != nil || !r.UsersPrepared {
		t.Fatalf("disabled nickname policy inspected rows: %v", err)
	}
	r.UsersPrepared = false
	p.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return x("0"), nil }
	if err := r.PrepareUsers(p); !errors.Is(err, legacy.ErrCLRNullString) || r.UsersPrepared {
		t.Fatalf("nil row err=%v prepared=%v", err, r.UsersPrepared)
	}
	r.Page.List = &WAPBBSList{}
	p.LoadUsers = func(any, legacy.Text) ([]*WAPUserModel, error) { return nil, stop }
	if err := r.PrepareUsers(p); !errors.Is(err, stop) || r.UsersPrepared {
		t.Fatalf("query failure err=%v prepared=%v", err, r.UsersPrepared)
	}
}

func TestWAPReferenceBookListPresentationRepeatedPublisherReads(t *testing.T) {
	x := legacy.TextFromString
	r, p := referenceListPresentationFixture()
	r.Begun, r.StylePrepared = true, true
	r.Page.List = &WAPBBSList{Rows: []*WAPBBSModel{{}}}
	reads := 0
	p.BBSText = func(*WAPBBSModel, string) (legacy.Text, error) {
		reads++
		if reads == 1 {
			return x("1000"), nil
		}
		return x("1058"), nil
	}
	p.LoadUsers = func(_ any, where legacy.Text) ([]*WAPUserModel, error) {
		if where.String() != "siteid=1000 and userid in(1058,0)" || reads != 2 {
			t.Fatalf("source read sequence: %d %q", reads, where.String())
		}
		return nil, nil
	}
	if err := r.PrepareUsers(p); err != nil {
		t.Fatal(err)
	}
}

func TestWAPReferenceBookListPresentationRereadsListOwner(t *testing.T) {
	x := legacy.TextFromString
	r, p := referenceListPresentationFixture()
	r.Begun, r.StylePrepared = true, true
	first := &WAPBBSModel{BookPub: x("1000")}
	replacement := &WAPBBSModel{BookPub: x("1058")}
	r.Page.List = &WAPBBSList{Rows: []*WAPBBSModel{first}}
	p.BBSText = func(row *WAPBBSModel, _ string) (legacy.Text, error) {
		if row == first {
			r.Page.List = &WAPBBSList{Rows: []*WAPBBSModel{replacement}}
		}
		return row.BookPub, nil
	}
	p.LoadUsers = func(_ any, where legacy.Text) ([]*WAPUserModel, error) {
		if where.String() != "siteid=1000 and userid in(1058,0)" {
			t.Fatalf("captured old row across separate source expressions: %q", where.String())
		}
		return nil, nil
	}
	if err := r.PrepareUsers(p); err != nil {
		t.Fatal(err)
	}
}
