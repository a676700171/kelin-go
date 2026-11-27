package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func referenceViewTestSteps(t *testing.T, raw string, events *[]string) WAPReferenceViewSteps {
	t.Helper()
	x := legacy.TextFromString
	return WAPReferenceViewSteps{
		IsNumeric: func(v legacy.Text) (bool, error) {
			*events = append(*events, "numeric:"+v.String())
			return legacy.CLRIsNumericZhCN(v)
		},
		Collection: func() (legacy.Values, error) {
			v, err := legacy.ParseRequestValues(raw, nil, "utf-8")
			return v.Query, err
		},
		NewBook: func() (any, error) { *events = append(*events, "new-book"); return "book", nil },
		GetBook: func(owner any, id int64) (*WAPBBSModel, error) {
			if owner != "book" || id != 568 {
				t.Fatal(owner, id)
			}
			*events = append(*events, "book")
			return &WAPBBSModel{UserID: 42, BookClassID: 73}, nil
		},
		ApplicationGet: func(k legacy.Text) (any, error) { *events = append(*events, "get:"+k.String()); return nil, nil },
		ApplicationSet: func(k legacy.Text, v any) error {
			*events = append(*events, "set:"+k.String())
			if v != nil {
				t.Fatal("nil list converted to nonnull cache", v)
			}
			return nil
		},
		NewPageModels: func() (any, error) { *events = append(*events, "new-pm"); return "pm", nil },
		GetPageModels: func(owner any, site int64) ([]*WAPReferencePageModel, error) {
			if owner != "pm" || site != 42 {
				t.Fatal(owner, site)
			}
			*events = append(*events, "models")
			return nil, nil
		},
		AutoVersion: func() (legacy.Text, error) { *events = append(*events, "version"); return x("2"), nil },
	}
}

func TestReferenceViewResolvesActualBoardAndOrderedCollection(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		var events []string
		p := referenceViewTestSteps(t, "id=568&siteid=999&A=hello+world&ignored=&a=%2b&unnamed&b=%u4e2d&=last", &events)
		target, body, err := ResolveWAPReferenceView(method, p)
		if err != nil || body != nil || target.String() != "/bbs/book_view.aspx?siteid=42&classid=73&id=568&A=hello+world%2c%2b&b=%e4%b8%ad&=last" {
			t.Fatal(target.String(), body, err)
		}
		want := []string{"numeric:", "new-book", "book", "numeric:42", "get:PM42", "new-pm", "models", "set:PM42", "version"}
		if !reflect.DeepEqual(events, want) {
			t.Fatal(events)
		}
	}
}

func TestReferenceViewKeepsExplicitIDsAndSecondCacheRead(t *testing.T) {
	x := legacy.TextFromString
	var events []string
	p := referenceViewTestSteps(t, "ID=9&id=8&SITEID=0042&CLASSID=0073&x=a%26b", &events)
	p.NewBook = func() (any, error) { t.Fatal("explicit board queried book"); return nil, nil }
	reads := 0
	p.ApplicationGet = func(key legacy.Text) (any, error) {
		reads++
		if key.String() != "PM0042" {
			t.Fatal(key)
		}
		if reads == 1 {
			return []*WAPReferencePageModel{{PageName: x("/irrelevant")}}, nil
		}
		return []*WAPReferencePageModel{
			{PageName: x("/bbs/book_view.aspx"), Ver: x("5"), HTMLCode: x("/wrong")},
			{PageName: x("/BBS/BOOK_VIEW.ASPX"), Ver: x("2"), HTMLCode: x("/custom/first.aspx")},
			{PageName: x("/bbs/book_view.aspx"), Ver: x("2"), HTMLCode: x("/custom/second.aspx")},
		}, nil
	}
	p.NewPageModels = func() (any, error) { t.Fatal("cache hit queried models"); return nil, nil }
	target, body, err := ResolveWAPReferenceView("GET", p)
	if err != nil || body != nil || reads != 2 || target.String() != "/custom/first.aspx?route=1&siteid=0042&classid=0073&id=9,8&x=a%26b" {
		t.Fatal(target.String(), reads, err)
	}
}

func TestReferenceViewMissingRecordStopsBeforeCacheAndVersion(t *testing.T) {
	var events []string
	p := referenceViewTestSteps(t, "id=568", &events)
	p.GetBook = func(any, int64) (*WAPBBSModel, error) { return nil, nil }
	target, body, err := ResolveWAPReferenceView("GET", p)
	want := "<html><title>\u63d0\u793a</title><body>\u62b1\u6b49\uff0c\u627e\u4e0d\u5230ID=568\u6b64\u8bb0\u5f55\uff01<br/><br/><a href=\"javascript:;\" onClick=\"javascript:history.back(-1);\">\u8fd4\u56de\u4e0a\u7ea7</a>-<a href=\"/\">\u8fd4\u56de\u9996\u9875</a></body></html>"
	if err != nil || target != nil || body.String() != want || !reflect.DeepEqual(events, []string{"numeric:", "new-book"}) {
		t.Fatal(target, body.String(), events, err)
	}
}

func TestReferenceViewParseAndCacheFailuresAreNotFallbacks(t *testing.T) {
	for _, raw := range []string{"id=bad", "id=9223372036854775808", "id=568&id=499"} {
		var events []string
		p := referenceViewTestSteps(t, raw, &events)
		target, body, err := ResolveWAPReferenceView("GET", p)
		if err == nil || target != nil || body != nil || !reflect.DeepEqual(events, []string{"numeric:", "new-book"}) {
			t.Fatal(raw, events, err)
		}
	}
	var events []string
	p := referenceViewTestSteps(t, "id=568&siteid=42&classid=73", &events)
	p.ApplicationGet = func(legacy.Text) (any, error) { return "wrong holder", nil }
	if _, _, err := ResolveWAPReferenceView("GET", p); !errors.Is(err, ErrWAPReferenceViewPending) {
		t.Fatal(err)
	}
	p = referenceViewTestSteps(t, "id=568&%u212aid=1", &events)
	if _, _, err := ResolveWAPReferenceView("GET", p); !errors.Is(err, ErrWAPReferenceViewPending) {
		t.Fatal(err)
	}
}
