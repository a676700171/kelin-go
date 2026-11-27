package auth

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceReplyDataset() *WAPCounterDataset {
	values := map[string]string{"id": "7", "devid": "1000", "userid": "9", "nickname": "nick", "classid": "873", "bookid": "568", "content": "prepared", "redate": "2026/11/8 12:30:00", "book_top": "1", "myGetMoney": "8", "isdown": "0", "ischeck": "0", "reply": "0", "sex": "1", "city": "city", "money": "72", "expr": "81", "headimg": "pic.gif", "idname": "role#f00", "isonline": "1"}
	row := &WAPCounterRow{Cells: map[string]any{}}
	for name, value := range values {
		row.Cells[name] = &WAPCountString{Value: legacy.TextFromString(value)}
	}
	return NewWAPCounterDataset([]*WAPCounterRow{row})
}

func mapReferenceReplyTest(t *testing.T, data *WAPCounterDataset, reference bool) (*WAPBBSReplyList, error) {
	t.Helper()
	x := legacy.TextFromString
	p := WAPBBSReplyListSteps{Formatting: WAPBBSReplyFormattingZhCN(), Connection: func() (any, error) { return "saved", nil }, ExecuteDataset: func(owner any, _ int32, _ legacy.Text, args []*WAPBBSReplyParameter) (*WAPCounterDataset, error) {
		want := "wap_bbsre"
		if reference {
			want = "wap_bbsre_VIEW"
		}
		if owner != "saved" || args[0].Value.(legacy.Text).String() != want {
			t.Fatal(owner, args[0])
		}
		return data, nil
	}}
	if reference {
		return WAPReferenceBBSReplyGetListVo(5, 1, x("where"), x("*"), x("id"), 5, 1, p)
	}
	return WAPBBSReplyGetListVo(5, 1, x("where"), x("*"), x("id"), 5, 1, p)
}

func TestWAPReferenceBookDataReplyMappingsAndOldProfile(t *testing.T) {
	data := referenceReplyDataset()
	list, err := mapReferenceReplyTest(t, data, true)
	if err != nil || list == nil || len(list.Rows) != 1 {
		t.Fatal(err, list)
	}
	m := list.Rows[0]
	want := &WAPReferenceReplyData{Sex: legacy.TextFromString("1"), City: legacy.TextFromString("city"), HeadImg: legacy.TextFromString("pic.gif"), IDName: legacy.TextFromString("role#f00"), IsOnline: legacy.TextFromString("1"), Money: 72, Expr: 81}
	if !reflect.DeepEqual(m.Reference, want) || m.ID != 7 || m.BookTop != 1 || m.MyGetMoney != 8 || m.Content.String() != "prepared" {
		t.Fatal(m)
	}
	old, err := mapReferenceReplyTest(t, data, false)
	if err != nil || old.Rows[0].Reference != nil {
		t.Fatal(err, old)
	}
	b1, _ := json.Marshal(old.Rows[0])
	b2, _ := json.Marshal(m)
	if string(b1) != string(b2) {
		t.Fatal("reference metadata leaked into old JSON contract")
	}
	for name, want := range map[string]string{"sex": "1", "city": "city", "headimg": "pic.gif", "idname": "role#f00", "isonline": "1"} {
		got, err := ReadWAPReferenceReplyText(m, name)
		if err != nil || got.String() != want {
			t.Fatal(name, got, err)
		}
	}
}

func TestWAPReferenceBookDataNullAndMissingAreNotFabricated(t *testing.T) {
	data := referenceReplyDataset()
	row := data.Tables.Values[0].Rows.Values[0]
	for _, name := range []string{"sex", "city", "headimg", "idname", "isonline", "money", "expr"} {
		row.Cells[name] = &WAPCountDBNull{}
	}
	list, err := mapReferenceReplyTest(t, data, true)
	if err != nil || list.Rows[0].Reference.HeadImg == nil || list.Rows[0].Reference.HeadImg.String() != "" || list.Rows[0].Reference.Money != 0 {
		t.Fatal(err, list)
	}
	delete(row.Cells, "headimg")
	if _, err := mapReferenceReplyTest(t, data, true); err == nil {
		t.Fatal("missing reference column silently treated as empty")
	}
	if _, err := ReadWAPReferenceReplyText(&WAPBBSReplyModel{}, "sex"); !errors.Is(err, ErrWAPBookViewPending) {
		t.Fatal(err)
	}
	m := &WAPBBSModel{}
	if _, err := ReadWAPReferenceBookMoney(nil, m); !errors.Is(err, ErrWAPBookViewPending) {
		t.Fatal(err)
	}
	reference := &WAPReferenceBookModel{Model: m, Data: WAPReferenceBookData{MyGetMoney: 42}}
	if got, err := ReadWAPReferenceBookMoney(reference, m); err != nil || got != 42 {
		t.Fatal(got, err)
	}
	reference.Data.MyGetMoney = 43
	if got, _ := ReadWAPReferenceBookMoney(reference, m); got != 43 {
		t.Fatal("reward was cached by getter")
	}
}

func TestWAPReferenceBookDataFieldFailureAndEmptyList(t *testing.T) {
	data := referenceReplyDataset()
	data.Tables.Values[0].Rows.Values[0].Cells["money"] = &WAPCountString{Value: legacy.TextFromString("bad")}
	if _, err := mapReferenceReplyTest(t, data, true); err == nil {
		t.Fatal("invalid money accepted")
	}
	if old, err := mapReferenceReplyTest(t, data, false); err != nil || old.Rows[0].Reference != nil {
		t.Fatal("new column changed old profile", err)
	}
	for _, data := range []*WAPCounterDataset{nil, NewWAPCounterDataset(nil)} {
		if list, err := mapReferenceReplyTest(t, data, true); err != nil || list != nil {
			t.Fatal(err, list)
		}
	}
}

func TestWAPReferenceBookPreparationConstructorAndTiming(t *testing.T) {
	x := legacy.TextFromString
	var config []string
	r, err := NewWAPReferenceBookViewPreparation(func(key legacy.Text) (legacy.Text, error) { config = append(config, key.String()); return x("1"), nil })
	if err != nil || !reflect.DeepEqual(config, []string{"InstanceName", "KL_ShowPreNextTitle_bbs", "KL_BBSRE_Anonymous_Open"}) || r.ShowAjax.String() != "1" || r.ReplyBeforeLogin.String() != "0" || r.IsNeedSecret {
		t.Fatal(err, config, r)
	}
	s, p := bookViewPendingFixture(t)
	r.Page = s
	s.UserID = x("0")
	s.Class.TopicID = x("secret-topic")
	var trace []string
	extra := WAPReferenceBookPreparationSteps{ArrayPart: func(_ legacy.Text, _ uint16, i int) (legacy.Text, error) {
		trace = append(trace, map[int]string{47: "ajax", 12: "reb"}[i])
		return x("1"), nil
	}, CheckManager: func(levels, admin legacy.Text) (bool, error) {
		if levels.String() != "|00|01|03|04|" || admin.String() != "" {
			t.Fatal(levels, admin)
		}
		trace = append(trace, "secret")
		return true, nil
	}}
	p.CheckViewSubMoney = func(legacy.Text, legacy.Text, legacy.Text) error {
		trace = append(trace, "charge")
		if !r.IsNeedSecret || r.ShowAjax.String() != "1" {
			t.Fatal(r)
		}
		return nil
	}
	p.CheckFunction = func(legacy.Text, int64) error { trace = append(trace, "function"); return nil }
	p.Body = func(got *WAPBookViewState) error {
		if got != s {
			t.Fatal("page cloned")
		}
		trace = append(trace, "body")
		return nil
	}
	if err := LoadWAPBookViewPage(s, r.BindPage(p, extra)); err != nil || !reflect.DeepEqual(trace, []string{"ajax", "reb", "secret", "charge", "function", "body"}) {
		t.Fatal(err, trace)
	}
}

func TestWAPReferenceBookPreparationBranchesAndFailures(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct{ anon, user, reb, want string }{{"1", "0", "1", "1"}, {"0", "0", "1", "0"}, {"0", "4", "0", "1"}, {"1", "0", "", ""}} {
		s, _ := bookViewPendingFixture(t)
		s.UserID = x(tc.user)
		r := &WAPReferenceBookViewPreparation{Page: s, AnonymousOpen: x(tc.anon)}
		err := r.PrepareReplyFields(WAPReferenceBookPreparationSteps{ArrayPart: func(_ legacy.Text, _ uint16, i int) (legacy.Text, error) {
			if i == 47 {
				return x("2"), nil
			}
			return x(tc.reb), nil
		}})
		if err != nil || r.ShowAjax.String() != "0" || r.ReplyBeforeLogin.String() != tc.want {
			t.Fatal(tc, err, r)
		}
	}
	s, _ := bookViewPendingFixture(t)
	s.Class.TopicID = x("0")
	r := &WAPReferenceBookViewPreparation{Page: s}
	if err := r.PrepareSecret(WAPReferenceBookPreparationSteps{}); err != nil {
		t.Fatal(err)
	}
	s.Class.TopicID = x("x")
	if err := r.PrepareSecret(WAPReferenceBookPreparationSteps{}); !errors.Is(err, ErrWAPBookViewPending) {
		t.Fatal(err)
	}
	stop := errors.New("stop")
	s, p := bookViewPendingFixture(t)
	r.Page = s
	p.Body = func(*WAPBookViewState) error { t.Fatal("body after preparation failure"); return nil }
	p.CheckViewSubMoney = func(legacy.Text, legacy.Text, legacy.Text) error {
		t.Fatal("charge after preparation failure")
		return nil
	}
	extra := WAPReferenceBookPreparationSteps{ArrayPart: func(legacy.Text, uint16, int) (legacy.Text, error) { return nil, stop }}
	if err := LoadWAPBookViewPage(s, r.BindPage(p, extra)); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	configCalls := 0
	r, err := NewWAPReferenceBookViewPreparation(func(key legacy.Text) (legacy.Text, error) {
		configCalls++
		if strings.Contains(key.String(), "Anonymous") {
			return nil, stop
		}
		return x("config"), nil
	})
	if !errors.Is(err, stop) || configCalls != 3 || r.Page.ID != nil {
		t.Fatal(err, configCalls, r.Page.ID)
	}
}
