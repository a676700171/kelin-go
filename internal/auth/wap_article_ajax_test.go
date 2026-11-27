package auth

import (
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPArticleAjaxOriginalGoodOrderAndRawID(t *testing.T) {
	x := legacy.TextFromString
	events := []string{}
	owner := new(int)
	s := &WAPArticleAjaxState{Instance: x("saved")}
	p := WAPArticleAjaxSteps{Query: func(k legacy.Text) (legacy.Text, error) {
		events = append(events, "query:"+k.String())
		if k.String() == "type" {
			return x("good"), nil
		}
		return x("+0007"), nil
	}, NewArticle: func(v legacy.Text) (any, error) { events = append(events, "new:"+v.String()); return owner, nil }, GetModel: func(o any, id int64) (*WAPArticleAjaxModel, error) {
		if o != owner || id != 7 {
			t.Fatal(o, id)
		}
		events = append(events, "model")
		return &WAPArticleAjaxModel{UserID: 1000, Xi: math.MaxInt64}, nil
	}, IncrementGood: func(o any, site, id legacy.Text) error {
		events = append(events, "update")
		if o != owner || site.String() != "1000" || id.String() != "+0007" {
			t.Fatal(o, site, id)
		}
		return nil
	}, WriteNumber: func(n int64) error {
		events = append(events, "write")
		if n != math.MinInt64 {
			t.Fatal("unchecked response increment changed", n)
		}
		return nil
	}}
	if e := LoadWAPArticleAjax(s, p); e != nil || !reflect.DeepEqual(events, []string{"query:type", "query:id", "new:saved", "model", "update", "write"}) {
		t.Fatal(events, e)
	}
	stop := errors.New("update failed")
	p.IncrementGood = func(any, legacy.Text, legacy.Text) error { return stop }
	p.WriteNumber = func(int64) error { t.Fatal("write after failed update"); return nil }
	if e := LoadWAPArticleAjax(s, p); e != stop {
		t.Fatal(e)
	}
	p.GetModel = func(any, int64) (*WAPArticleAjaxModel, error) { return nil, nil }
	p.Write = func(v legacy.Text) error {
		if v == nil || len(v) != 0 {
			t.Fatal(v)
		}
		return nil
	}
	if e := LoadWAPArticleAjax(s, p); e != nil || s.Book != nil {
		t.Fatal(s, e)
	}
}

func TestWAPArticleAjaxUnknownTypeStillReadsID(t *testing.T) {
	x := legacy.TextFromString
	for _, kind := range []legacy.Text{nil, x(""), x("bad"), x("GOOD"), x("good,bad")} {
		reads := []string{}
		p := WAPArticleAjaxSteps{Query: func(k legacy.Text) (legacy.Text, error) { reads = append(reads, k.String()); return kind, nil }, NewArticle: func(legacy.Text) (any, error) { t.Fatal("unknown branch created BLL"); return nil, nil }}
		if e := LoadWAPArticleAjax(&WAPArticleAjaxState{}, p); e != nil || !reflect.DeepEqual(reads, []string{"type", "id"}) {
			t.Fatal(kind, reads, e)
		}
	}
}

func TestWAPArticleAjaxFullMapperOrderAndOutsideFieldFailure(t *testing.T) {
	x := legacy.TextFromString
	row := &WAPCounterRow{Cells: map[string]any{}}
	for _, name := range []string{"id", "userid", "book_classid", "book_re", "book_click", "sysid", "ischeck", "xi", "nu", "han"} {
		row.Cells[name] = &WAPCountInt64{Value: 7}
	}
	for _, name := range []string{"book_title", "book_author", "book_pub", "book_content", "book_file", "book_fileINFO", "makerid", "book_img", "keywords", "descriptions"} {
		row.Cells[name] = &WAPCountDBNull{}
	}
	row.Cells["book_date"] = &WAPCountDBNull{}
	p := WAPLinkListDatasetSteps(WAPCounterFormattingZhCN())
	cell := p.Cell
	reads := []string{}
	p.Cell = func(row *WAPCounterRow, name string) (any, error) {
		reads = append(reads, name)
		return cell(row, name)
	}
	m, e := MapWAPArticleAjaxDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p)
	want := []string{"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_re", "book_click", "book_click", "book_date", "sysid", "sysid", "ischeck", "ischeck", "xi", "xi", "nu", "nu", "han", "han", "book_file", "book_fileINFO", "makerid", "book_img", "keywords", "descriptions"}
	if e != nil || m.Xi != 7 || m.Title == nil || len(m.Title) != 0 || !reflect.DeepEqual(reads, want) {
		t.Fatal(m, reads, e)
	}
	row.Cells["descriptions"] = &WAPCountString{Value: x("D")}
	delete(row.Cells, "book_author")
	if _, e := MapWAPArticleAjaxDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p); e == nil {
		t.Fatal("short mapper ignored unrelated original field")
	}
	if m, e := MapWAPArticleAjaxDataset(NewWAPCounterDataset(nil), p); m != nil || e != nil {
		t.Fatal(m, e)
	}
}
