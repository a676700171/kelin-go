package auth

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type latestLinkListQueryFake struct {
	dataset *WAPLinkListDataset
	calls   int
}

func (f *latestLinkListQueryFake) QueryWAPLinkList(_ context.Context, kind int32, _ legacy.Text, _ []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
	f.calls++
	return f.dataset, nil
}

func TestWAPLinkListLatestDALUsesImageMapper(t *testing.T) {
	x := legacy.TextFromString
	row := linkListDatasetRow(t)
	row.Cells["book_img"] = &WAPCountString{Value: x("one.png")}
	f := &latestLinkListQueryFake{dataset: NewWAPCounterDataset([]*WAPCounterRow{row})}
	d := &WAPLinkListDAL{Connection: f}
	list, err := d.GetListVoLatest(context.Background(), 1, 1, x("userid=1000"), x("*"), x("id"), 1, 1, WAPLinkListVoOptions{Mapper: WAPLinkListDatasetSteps(WAPCounterFormattingZhCN())})
	if err != nil || len(list) != 1 || list[0].Image.String() != "one.png" || f.calls != 1 {
		t.Fatal(list, f.calls, err)
	}
}

func TestWAPLinkListLatestMapperImageOrderAndLegacyIsolation(t *testing.T) {
	row := linkListDatasetRow(t)
	row.Cells["book_img"] = &WAPCountString{Value: legacy.TextFromString("image.jpg")}
	p := WAPLinkListDatasetSteps(WAPCounterFormattingZhCN())
	cell := p.Cell
	var reads []string
	p.Cell = func(row *WAPCounterRow, name string) (any, error) {
		reads = append(reads, name)
		return cell(row, name)
	}
	list, err := MapWAPLinkListLatestDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p)
	if err != nil || len(list) != 1 || list[0].Image.String() != "image.jpg" {
		t.Fatal(list, err)
	}
	if !reflect.DeepEqual(reads, []string{"userid", "book_classid", "classname", "id", "book_title", "book_re", "book_click", "book_date", "book_good", "book_top", "ishidden", "smalltype", "smalltype", "book_img"}) {
		t.Fatal(reads)
	}
	delete(row.Cells, "book_img")
	reads = nil
	if list, err := MapWAPLinkListDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p); err != nil || len(list) != 1 || list[0].Image != nil {
		t.Fatal("retained mapper changed", list, err)
	}
	for _, name := range reads {
		if name == "book_img" {
			t.Fatal(reads)
		}
	}
}

func TestWAPLinkListLatestMapperDBNullFailureAndPartialBuffer(t *testing.T) {
	p := WAPLinkListDatasetSteps(WAPCounterFormattingZhCN())
	for _, value := range []any{&WAPCountDBNull{}, &WAPCountString{Value: legacy.Text{}}} {
		row := linkListDatasetRow(t)
		row.Cells["book_img"] = value
		list, err := MapWAPLinkListLatestDataset(NewWAPCounterDataset([]*WAPCounterRow{row}), p)
		if err != nil || len(list) != 1 || list[0].Image == nil || len(list[0].Image) != 0 {
			t.Fatal(list, err)
		}
	}
	first := linkListDatasetRow(t)
	first.Cells["book_img"] = &WAPCountString{Value: legacy.TextFromString("first.gif")}
	second := linkListDatasetRow(t)
	buffer := &WAPLinkListBuffer{Values: []*WAPLinkModel{}}
	if list, err := mapWAPLinkListLatestDataset(buffer, NewWAPCounterDataset([]*WAPCounterRow{first, second}), p); err == nil || list != nil || len(buffer.Values) != 1 || buffer.Values[0].Image.String() != "first.gif" {
		t.Fatal(list, buffer, err)
	}
	stop := errors.New("dispose failed")
	disposed := 0
	original := p.Enumerator
	p.Enumerator = func(rows *WAPCounterRows) (*WAPLinkListEnumerator, error) {
		e, err := original(rows)
		if err != nil {
			return nil, err
		}
		e.Dispose = func() error { disposed++; return stop }
		return e, nil
	}
	if list, err := MapWAPLinkListLatestDataset(NewWAPCounterDataset([]*WAPCounterRow{second}), p); list != nil || err != stop || disposed != 1 {
		t.Fatal(list, disposed, err)
	}
	if list, err := MapWAPLinkListLatestDataset(nil, p); list != nil || err != nil {
		t.Fatal(list, err)
	}
}
