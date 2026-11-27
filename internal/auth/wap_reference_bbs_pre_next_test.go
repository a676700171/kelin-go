package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func referencePreNextData(id, title legacy.Text) *WAPCounterDataset {
	if id == nil {
		return NewWAPCounterDataset(nil)
	}
	return NewWAPCounterDataset([]*WAPCounterRow{{Cells: map[string]any{"id": &WAPCountString{Value: id}, "book_title": &WAPCountString{Value: title}}}})
}

func TestWAPReferencePreNextExactBranches(t *testing.T) {
	x := legacy.TextFromString
	for _, ver := range []legacy.Text{nil, x("1"), x("2"), x("5")} {
		for _, order := range []legacy.Text{nil, x("desc"), x("DESC"), x("asc")} {
			for _, rewrite := range []string{"0", "1"} {
				p := WAPReferenceBBSPreNextSteps{Rewrite: func() (legacy.Text, error) { return x(rewrite), nil }}
				p.Formatting = WAPBBSListFormattingZhCN()
				p.Connection = func() (any, error) { return "saved", nil }
				queries := 0
				p.ExecuteDataset = func(owner any, command int32, sql legacy.Text, parameters []*WAPCounterParameter) (*WAPCounterDataset, error) {
					queries++
					if owner != "saved" || command != 1 || parameters == nil || len(parameters) != 0 {
						t.Fatal(owner, command, parameters)
					}
					if queries == 1 {
						return referencePreNextData(x("98"), x("A[img]face/1.gif[/img]")), nil
					}
					return referencePreNextData(x("102"), x("B")), nil
				}
				base := "/bbs/view.aspx?siteid=1000"
				u1, u2 := base+"&amp;id=98", base+"&amp;id=102"
				if rewrite == "1" {
					base = "/bbs-[id].html?lpage=4&x=[id]"
					u1 = "/bbs-98.html?lpage=4&x=98"
					u2 = "/bbs-102.html?lpage=4&x=102"
				}
				first, second := "nextpre", "nextgo"
				if order.String() == "desc" {
					first, second = second, first
				}
				want := `<a href="` + u1 + `"><span id="` + first + `">&nbsp;</span> A[img]/bbs/face/1.gif[/img]</a><br/>` + `<a href="` + u2 + `"><span id="` + second + `">&nbsp;</span> B</a>`
				if ver.String() == "1" {
					want += "<br/>"
				} else {
					want = `<div class="nexttitle">` + want + "</div>"
				}
				got, err := WAPReferenceBBSGetPreNextTitle(ver, x("unused"), x(base), x("1000"), x("873 and topic=4"), x("101"), order, p)
				if err != nil || got.String() != want || queries != 2 {
					t.Fatal(ver, order, rewrite, got.String(), want, err, queries)
				}
			}
		}
	}
}

func TestWAPReferencePreNextKeepsTwoSQLCommandsAndEmptyPaths(t *testing.T) {
	x := legacy.TextFromString
	var queries []string
	p := WAPReferenceBBSPreNextSteps{WAPBBSPreNextSteps: WAPBBSPreNextSteps{Formatting: WAPBBSListFormattingZhCN(), Connection: func() (any, error) { return nil, nil }, ExecuteDataset: func(_ any, _ int32, s legacy.Text, _ []*WAPCounterParameter) (*WAPCounterDataset, error) {
		queries = append(queries, s.String())
		return referencePreNextData(nil, nil), nil
	}}}
	got, err := WAPReferenceBBSGetPreNextTitle(nil, nil, nil, x("+01000"), x("873 and topic=4"), x("00101"), nil, p)
	want := []string{"select  top 1 id,userid,book_classid,book_title from wap_bbs where ischeck=0 and  userid=1000 and book_classid=873 and topic=4 and id<101 order by book_top,redate desc", "select  top 1 id,userid,book_classid,book_title from wap_bbs where ischeck=0 and userid=1000 and book_classid=873 and topic=4 and id>101 order by book_top,redate asc"}
	if err != nil || got == nil || len(got) != 0 || !reflect.DeepEqual(queries, want) {
		t.Fatal(got, err, queries)
	}
}

func TestWAPReferencePreNextReachedRewriteAndNullReceiverOrder(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	p := WAPReferenceBBSPreNextSteps{Rewrite: func() (legacy.Text, error) { events = append(events, "rewrite"); return x("1"), nil }, WAPBBSPreNextSteps: WAPBBSPreNextSteps{
		Formatting: WAPBBSListFormattingZhCN(), Connection: func() (any, error) { events = append(events, "connection"); return nil, nil },
		ExecuteDataset: func(any, int32, legacy.Text, []*WAPCounterParameter) (*WAPCounterDataset, error) {
			events = append(events, "query")
			return referencePreNextData(x("9"), x("T")), nil
		},
		ToString: func(v any) (legacy.Text, error) {
			events = append(events, "string")
			return v.(*WAPCountString).Value, nil
		},
	}}
	_, err := WAPReferenceBBSGetPreNextTitle(nil, nil, nil, x("1000"), x("873"), x("10"), nil, p)
	if !errors.Is(err, legacy.ErrCLRNullString) || strings.Join(events, ",") != "connection,query,rewrite,string" {
		t.Fatal(err, events)
	}
	p.Rewrite = nil
	if _, err := WAPReferenceBBSGetPreNextTitle(nil, nil, x("u"), x("1000"), x("873"), x("10"), nil, p); !errors.Is(err, ErrWAPBBSPreNextPending) {
		t.Fatal(err)
	}
	if _, err := WAPReferenceBBSGetPreNextTitle(nil, nil, nil, x("bad"), nil, nil, nil, WAPReferenceBBSPreNextSteps{}); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal(err)
	}
}

func TestWAPReferencePreNextPartialFailureAndDynamicRewrite(t *testing.T) {
	x := legacy.TextFromString
	queries, rewrites := 0, 0
	stop := errors.New("second query")
	var partial legacy.Text
	p := WAPReferenceBBSPreNextSteps{Rewrite: func() (legacy.Text, error) {
		rewrites++
		if rewrites == 1 {
			return x("0"), nil
		}
		return x("1"), nil
	}, WAPBBSPreNextSteps: WAPBBSPreNextSteps{
		Formatting: WAPBBSListFormattingZhCN(), Connection: func() (any, error) { return nil, nil },
		ExecuteDataset: func(any, int32, legacy.Text, []*WAPCounterParameter) (*WAPCounterDataset, error) {
			queries++
			if queries == 2 {
				return nil, stop
			}
			return referencePreNextData(x("9"), x("title")), nil
		},
		Observe: func(e *WAPBBSPreNextEvent) error { partial = append(legacy.Text{}, e.Builder...); return nil },
	}}
	got, err := WAPReferenceBBSGetPreNextTitle(x("2"), nil, x("/x[id]"), x("1000"), x("873"), x("10"), x("desc"), p)
	if got != nil || err != stop || rewrites != 1 || partial.String() != `<a href="/x[id]&amp;id=9"><span id="nextgo">&nbsp;</span> title</a><br/>` {
		t.Fatal(got, err, partial.String(), rewrites)
	}
	queries, rewrites = 0, 0
	p.ExecuteDataset = func(any, int32, legacy.Text, []*WAPCounterParameter) (*WAPCounterDataset, error) {
		queries++
		return referencePreNextData(x("9"), x("title")), nil
	}
	got, err = WAPReferenceBBSGetPreNextTitle(x("2"), nil, x("/x[id]"), x("1000"), x("873"), x("10"), x("desc"), p)
	if err != nil || queries != 2 || rewrites != 2 || !strings.Contains(got.String(), `href="/x[id]&amp;id=9"`) || !strings.Contains(got.String(), `href="/x9"`) {
		t.Fatal(got, err, queries, rewrites)
	}
}
