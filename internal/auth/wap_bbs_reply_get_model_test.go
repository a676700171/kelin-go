package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func replyModelDatasetTestRow() *WAPCounterRow {
	txt := func(v string) *WAPCountString { return &WAPCountString{Value: legacy.TextFromString(v)} }
	return &WAPCounterRow{Cells: map[string]any{
		"id": &WAPCountInt64{Value: 201}, "devid": txt("other-site"), "userid": &WAPCountInt64{Value: 23},
		"nickname": txt("nick"), "classid": &WAPCountInt64{Value: 42}, "bookid": &WAPCountInt64{Value: 101},
		"content": &WAPCountString{Value: append(legacy.TextFromString("raw<&>[br][sid]"), 0xd800)}, "redate": txt("2026/11/2 12:00:00"),
		"myGetMoney": &WAPCounterInt32{Value: 7}, "book_top": &WAPBBSListInt16{Value: 1}, "HangBiaoShi": &WAPCounterInt32{Value: 99},
		"isdown": &WAPCountInt64{Value: 8}, "reply": &WAPCountInt64{Value: 19},
	}}
}

func TestWAPBBSReplyModelDatasetOriginalProjectionSavedModelAndDoubleReads(t *testing.T) {
	row := replyModelDatasetTestRow()
	model := NewWAPBBSReplyModel()
	model.IsCheck = 77
	var events []*WAPBBSReplyEvent
	options := WAPBBSReplyDatasetOptions{Formatting: WAPBBSReplyFormattingZhCN(), Observe: func(e *WAPBBSReplyEvent) error {
		if e.Model != model || e.List != nil {
			t.Fatal("GetModel allocated a List or replaced saved model")
		}
		events = append(events, e)
		return nil
	}, NewModel: func(*WAPBBSReplyModel) { t.Fatal("GetModel must use original preallocated model") }, GetEnumerator: func(*WAPCounterRows) (WAPBBSReplyEnumerator, error) {
		t.Fatal("GetModel reads first row without list enumeration")
		return nil, nil
	}}
	data := NewWAPCounterDataset([]*WAPCounterRow{row, nil})
	got, err := MapWAPBBSReplyModelDataset(data, model, options)
	if err != nil || got != model || model.ID != 201 || model.DevID.String() != "other-site" || model.UserID != 23 || model.ClassID != 42 || model.BookID != 101 || model.MyGetMoney != 7 || model.BookTop != 1 || model.HangBiaoShi != 99 || model.IsDown != 8 || model.Reply != 19 || model.IsCheck != 77 || model.ReDate.Ticks == 0 || !reflect.DeepEqual(model.Content, row.Cells["content"].(*WAPCountString).Value) {
		t.Fatal("first-row/raw-content/projection/saved-model mapping changed", model, err)
	}
	var sets []string
	reads := map[string]int{}
	for _, event := range events {
		if !event.Completed {
			t.Fatal("successful mapper left an incomplete boundary", event)
		}
		if event.Stage == "cell" {
			reads[event.Name]++
		}
		if strings.HasPrefix(event.Stage, "set-") {
			sets = append(sets, event.Name)
		}
	}
	want := strings.Split("id,devid,userid,nickname,classid,bookid,content,redate,myGetMoney,book_top,HangBiaoShi,isdown,reply", ",")
	if !reflect.DeepEqual(sets, want) {
		t.Fatal("original setter order changed", sets)
	}
	for _, name := range want {
		count := 2
		if name == "devid" || name == "nickname" || name == "content" {
			count = 1
		}
		if reads[name] != count {
			t.Fatal("original optional test and assignment must read separately", name, reads[name], count)
		}
	}
	if reads["ischeck"] != 0 {
		t.Fatal("list-only ischeck getter was added")
	}
}

func TestWAPBBSReplyModelDatasetDBNullSkipsNumericAndReturnsEmptyText(t *testing.T) {
	row := replyModelDatasetTestRow()
	for name := range row.Cells {
		row.Cells[name] = &WAPCountDBNull{}
	}
	model := &WAPBBSReplyModel{ID: 201, UserID: 23, ClassID: 42, BookID: 101, MyGetMoney: 7, BookTop: 1, HangBiaoShi: 99, IsDown: 8, Reply: 19, IsCheck: 77, DevID: legacy.TextFromString("old"), Content: legacy.TextFromString("old"), Nickname: legacy.TextFromString("old")}
	reads := map[string]int{}
	got, err := MapWAPBBSReplyModelDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), model, WAPBBSReplyDatasetOptions{Formatting: WAPBBSReplyFormattingZhCN(), Observe: func(e *WAPBBSReplyEvent) error {
		if e.Stage == "cell" {
			reads[e.Name]++
		}
		return nil
	}})
	if err != nil || got != model || model.ID != 201 || model.UserID != 23 || model.HangBiaoShi != 99 || model.BookTop != 1 || model.IsCheck != 77 || model.DevID == nil || len(model.DevID) != 0 || model.Content == nil || len(model.Content) != 0 || model.Nickname == nil || len(model.Nickname) != 0 {
		t.Fatal("DBNull optional numbers or unconditional text setters changed", model, err)
	}
	for name, count := range reads {
		if count != 1 {
			t.Fatal("DBNull optional branch performed second read", name, count)
		}
	}
}

func TestWAPBBSReplyModelDatasetEmptyNullShapeAndFailureOrder(t *testing.T) {
	options := WAPBBSReplyDatasetOptions{Formatting: WAPBBSReplyFormattingZhCN()}
	model := &WAPBBSReplyModel{ID: 77}
	if got, err := MapWAPBBSReplyModelDataset(NewWAPCounterDataset(nil), model, options); err != nil || got != nil || model.ID != 77 {
		t.Fatal("empty row collection became non-null model", got, err)
	}
	for _, data := range []*WAPCounterDataset{nil, {}, {Tables: &WAPCounterTables{Values: []*WAPCounterTable{nil}}}, {Tables: &WAPCounterTables{Values: []*WAPCounterTable{{}}}}, NewWAPCounterDataset([]*WAPCounterRow{nil})} {
		if got, err := MapWAPBBSReplyModelDataset(data, NewWAPBBSReplyModel(), options); got != nil || !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("null shape boundary changed", got, err)
		}
	}
	if _, err := MapWAPBBSReplyModelDataset(NewWAPCounterDataset(nil), nil, options); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("nil preallocated model was fabricated", err)
	}
	if _, err := MapWAPBBSReplyModelDataset(&WAPCounterDataset{Tables: &WAPCounterTables{}}, NewWAPBBSReplyModel(), options); err == nil || errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("missing Tables[0] lost original index error", err)
	}
	row := replyModelDatasetTestRow()
	delete(row.Cells, "devid")
	model = NewWAPBBSReplyModel()
	if _, err := MapWAPBBSReplyModelDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), model, options); err == nil || model.ID != 201 || model.UserID != 0 {
		t.Fatal("failure preempted already completed setter or continued after missing cell", model, err)
	}
	stop := errors.New("stop at original getter boundary")
	options.Observe = func(e *WAPBBSReplyEvent) error {
		if e.Stage == "cell" && e.Name == "nickname" {
			return stop
		}
		return nil
	}
	model = NewWAPBBSReplyModel()
	if _, err := MapWAPBBSReplyModelDataset(NewWAPCounterDataset([]*WAPCounterRow{replyModelDatasetTestRow()}), model, options); err != stop || model.UserID != 23 || model.ClassID != 0 || model.Nickname != nil {
		t.Fatal("observer error swallowed or setter order changed", model, err)
	}
}

func TestWAPBBSReplyModelDatasetLiveHangReadAndASCIICells(t *testing.T) {
	row := replyModelDatasetTestRow()
	row.Cells["HangBiaoShi"] = &WAPCounterInt32{Value: 17}
	reads := 0
	options := WAPBBSReplyDatasetOptions{Formatting: WAPBBSReplyFormattingZhCN(), Observe: func(e *WAPBBSReplyEvent) error {
		if e.Stage == "cell" && e.Name == "HangBiaoShi" {
			reads++
			if reads == 2 {
				row.Cells["HangBiaoShi"] = &WAPCounterInt32{Value: 99}
			}
		}
		return nil
	}}
	got, err := MapWAPBBSReplyModelDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), NewWAPBBSReplyModel(), options)
	if err != nil || got.HangBiaoShi != 99 || reads != 2 {
		t.Fatal("HangBiaoShi cached its first optional test value", got, reads, err)
	}
	row = replyModelDatasetTestRow()
	upper := make(map[string]any, len(row.Cells))
	for key, value := range row.Cells {
		upper[strings.ToUpper(key)] = value
	}
	row.Cells = upper
	if got, err := MapWAPBBSReplyModelDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), NewWAPBBSReplyModel(), WAPBBSReplyDatasetOptions{Formatting: WAPBBSReplyFormattingZhCN()}); err != nil || got.HangBiaoShi != 99 || got.ID != 201 {
		t.Fatal("ASCII DataColumn fallback changed", got, err)
	}
}
