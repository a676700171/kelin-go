package auth

import (
	"context"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type linkContinuationTransport struct {
	query func() (*WAPLinkListDataset, error)
}

func (c *linkContinuationTransport) QueryWAPLinkList(context.Context, int32, legacy.Text, []*WAPLinkListParameter) (*WAPLinkListDataset, error) {
	return c.query()
}

func TestWAPLinkListContinuationVo(t *testing.T) {
	x := legacy.TextFromString
	call := func(d *WAPLinkListDAL, o WAPLinkListVoOptions) ([]*WAPLinkModel, error) {
		return d.GetListVo(context.Background(), 2, 1, x("raw"), x("*"), x("id"), 2, 1, o)
	}
	t.Run("prequery-buffer-and-closed-transport", func(t *testing.T) {
		var buffer *WAPLinkListBuffer
		var stages []string
		closed, queries, creates := false, 0, 0
		d := &WAPLinkListDAL{Connection: &linkContinuationTransport{query: func() (*WAPLinkListDataset, error) {
			queries++
			if buffer == nil || buffer.Values == nil || len(buffer.Values) != 0 {
				t.Fatal("buffer must exist before transport")
			}
			defer func() { closed = true }()
			return NewWAPCounterDataset([]*WAPCounterRow{linkListDatasetRow(t), linkListDatasetRow(t)}), nil
		}}}
		mapper := WAPLinkListDatasetSteps(WAPCounterFormattingZhCN())
		enumerate, cell, model := mapper.Enumerator, mapper.Cell, mapper.NewModel
		mapper.Enumerator = func(rows *WAPCounterRows) (*WAPLinkListEnumerator, error) {
			if !closed {
				t.Fatal("enumeration before provider return")
			}
			return enumerate(rows)
		}
		mapper.NewModel = func() (*WAPLinkModel, error) {
			if !closed {
				t.Fatal("model before provider return")
			}
			return model()
		}
		mapper.Cell = func(row *WAPCounterRow, name string) (any, error) {
			if !closed {
				t.Fatal("cell before provider return")
			}
			return cell(row, name)
		}
		result, err := call(d, WAPLinkListVoOptions{Query: WAPLinkListQueryOptions{Observe: func(e *WAPLinkListQueryEvent) error { stages = append(stages, e.Stage); return nil }}, Mapper: mapper,
			NewList: func() (*WAPLinkListBuffer, error) {
				creates++
				return &WAPLinkListBuffer{Values: []*WAPLinkModel{}}, nil
			}, ListCreated: func(b *WAPLinkListBuffer) { buffer = b }})
		if err != nil || len(result) != 2 || creates != 1 || queries != 1 || !reflect.DeepEqual(stages[:3], []string{"new-builder", "new-list", "append"}) {
			t.Fatal(result, err, creates, queries, stages)
		}
		if &result[0] != &buffer.Values[0] || result[0] != buffer.Values[0] || result[1] != buffer.Values[1] {
			t.Fatal("mapper replaced the prequery buffer")
		}
		if slices.Contains(stages[1:], "new-builder") {
			t.Fatal("second builder")
		}
	})
	t.Run("failed-row-keeps-private-buffer-not-result", func(t *testing.T) {
		var buffer *WAPLinkListBuffer
		d := &WAPLinkListDAL{Connection: &linkContinuationTransport{query: func() (*WAPLinkListDataset, error) {
			return NewWAPCounterDataset([]*WAPCounterRow{linkListDatasetRow(t), linkListDatasetRow(t)}), nil
		}}}
		failure := errors.New("second model")
		mapper := WAPLinkListDatasetSteps(WAPCounterFormattingZhCN())
		newModel, count := mapper.NewModel, 0
		mapper.NewModel = func() (*WAPLinkModel, error) {
			count++
			if count == 2 {
				return nil, failure
			}
			return newModel()
		}
		result, err := call(d, WAPLinkListVoOptions{Mapper: mapper, ListCreated: func(b *WAPLinkListBuffer) { buffer = b }})
		if !errors.Is(err, failure) || result != nil || len(buffer.Values) != 1 {
			t.Fatal(result, buffer, err)
		}
	})
	t.Run("new-list-failure-stops-before-command", func(t *testing.T) {
		failure := errors.New("list creation")
		var stages []string
		result, err := call(&WAPLinkListDAL{Connection: &linkContinuationTransport{query: func() (*WAPLinkListDataset, error) { t.Fatal("transport after new-list failure"); return nil, nil }}},
			WAPLinkListVoOptions{NewList: func() (*WAPLinkListBuffer, error) { return nil, failure }, Query: WAPLinkListQueryOptions{Observe: func(e *WAPLinkListQueryEvent) error { stages = append(stages, e.Stage); return nil }}})
		if !errors.Is(err, failure) || result != nil || !reflect.DeepEqual(stages, []string{"new-builder", "new-list"}) {
			t.Fatal(result, err, stages)
		}
	})
	t.Run("query-failure-never-maps", func(t *testing.T) {
		failure := errors.New("query")
		created := 0
		d := &WAPLinkListDAL{Connection: &linkContinuationTransport{query: func() (*WAPLinkListDataset, error) {
			return NewWAPCounterDataset([]*WAPCounterRow{linkListDatasetRow(t)}), failure
		}}}
		result, err := call(d, WAPLinkListVoOptions{ListCreated: func(*WAPLinkListBuffer) { created++ }, Mapper: WAPLinkListMapperSteps{Enumerator: func(*WAPCounterRows) (*WAPLinkListEnumerator, error) {
			t.Fatal("map after query error")
			return nil, nil
		}}})
		if !errors.Is(err, failure) || result != nil || created != 1 {
			t.Fatal(result, err, created)
		}
	})
	t.Run("empty-transport-still-creates-list", func(t *testing.T) {
		created := 0
		d := &WAPLinkListDAL{Connection: &linkContinuationTransport{query: func() (*WAPLinkListDataset, error) { return nil, nil }}}
		result, err := call(d, WAPLinkListVoOptions{ListCreated: func(*WAPLinkListBuffer) { created++ }})
		if err != nil || result != nil || created != 1 {
			t.Fatal(result, err, created)
		}
	})
}

func linkContinuationPage(t *testing.T) (*WAPLinkListState, WAPLinkListPageSteps, map[string]legacy.Text, *[]string) {
	t.Helper()
	x := legacy.TextFromString
	s := NewWAPLinkListState(x("saved"))
	s.SiteID, s.ClassID, s.SID, s.HTTPStart, s.Ver, s.Lang = x("1000"), x("891"), x("rawSID"), x("http://host/"), x("2"), x("0")
	s.Class = &WAPClassModel{Name: x("Links"), SmallImg: x("||||class||  <raw>  "), IsModel: 2, ParentID: 9, SiteImg: x("NetImages/no.gif")}
	s.Site = &struct{}{}
	values := map[string]legacy.Text{"action": x("class"), "getTotal": x("4"), "page": x("3")}
	stages := []string{}
	owner := &struct{}{}
	p := WAPLinkListPageSteps{
		RequestValue: func(k legacy.Text) (legacy.Text, error) {
			if v, ok := values[k.String()]; ok {
				return v, nil
			}
			return x(""), nil
		},
		ArrayPart: WAPLinkListArrayPart, Trim: TrimWAPLinkListText, SiteNumber: func(any, string) (int64, error) { return 2, nil },
		NewLink: func(legacy.Text) (any, error) { return owner, nil }, Count: func(any, legacy.Text) (int32, error) { return 4, nil },
		ListVo: func(b any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*WAPLinkModel, error) {
			if b != owner {
				t.Fatal("lost BLL")
			}
			return []*WAPLinkModel{{ID: 42, Title: x("raw<title>")}}, nil
		},
		NewAd: func(legacy.Text) (any, error) { return owner, nil }, AdModel: func(b any, where legacy.Text) (*WAPAdShowModel, error) {
			if where.String() != " and systype='link' and siteid=1000" {
				t.Fatal(where.String())
			}
			return NewWAPAdShowModel(), nil
		},
		ParseInt64: legacy.ParseCLRInt64ZhCN, ParseInt32: ParseWAPLinkListInt32, ConvertInt32: ConvertWAPLinkListInt32,
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN, CheckCurrent: WAPCheckCurrentPage,
		CheckFunction: func(fun legacy.Text, page int64) error {
			if fun.String() != "lin" || page != 3 {
				t.Fatal(fun, page)
			}
			return nil
		},
		PageTOP: WAPGetPageLinkShowTOP, PageLink: WAPGetPageLink,
		UrlEncode: func(v legacy.Text) (legacy.Text, error) { return x(legacy.URLEncode(v)), nil }, IsNumeric: legacy.CLRIsNumericZhCN,
		ExceptionString: func(error) (legacy.Text, error) { return x("captured&\r\nline"), nil }, ErrorToString: func(v legacy.Text) (legacy.Text, error) {
			return ErrorToWAPString(v, func(legacy.Text) (legacy.Text, error) { return x("1"), nil })
		},
		Observe: func(e *WAPLinkListPageEvent) error { stages = append(stages, e.Stage); return nil },
	}
	return s, p, values, &stages
}

func TestWAPLinkListContinuationPage(t *testing.T) {
	t.Run("class-caller-into-vo", func(t *testing.T) {
		s, p, _, stages := linkContinuationPage(t)
		var buffer *WAPLinkListBuffer
		d := &WAPLinkListDAL{Connection: &linkContinuationTransport{query: func() (*WAPLinkListDataset, error) {
			return NewWAPCounterDataset([]*WAPCounterRow{linkListDatasetRow(t)}), nil
		}}}
		p.Count = func(any, legacy.Text) (int32, error) { t.Fatal("getTotal must skip Count"); return 0, nil }
		p.ListVo = func(_ any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) ([]*WAPLinkModel, error) {
			if size != 2 || page != 2 || total != 4 || where.String() != " ishidden=0 and userid=1000 and book_classid=891" || order.String() != "book_top desc,last_time" {
				t.Fatal(size, page, total, where, order)
			}
			return d.GetListVo(context.Background(), size, page, where, fields, order, total, direction, WAPLinkListVoOptions{Mapper: WAPLinkListDatasetSteps(WAPCounterFormattingZhCN()), ListCreated: func(b *WAPLinkListBuffer) { buffer = b }})
		}
		if err := LoadWAPLinkListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.CurrentPage != 2 || s.Index != 2 || s.DownLink.String() != "<raw>" || len(s.Models) != 1 || &s.Models[0] != &buffer.Values[0] {
			t.Fatal(s, buffer)
		}
		if slices.Index(*stages, "check-function") > slices.Index(*stages, "convert-int32") || slices.Contains(*stages, "count") {
			t.Fatal(*stages)
		}
	})
	t.Run("eight-actions-keep-caller-differences", func(t *testing.T) {
		for _, mode := range []string{"class", "new", "hot", "search", "smalltype", "back", "good", "checking"} {
			s, p, values, stages := linkContinuationPage(t)
			values["action"] = legacy.TextFromString(mode)
			values["key"], values["type"] = legacy.TextFromString("x%_["), legacy.TextFromString("content")
			var order string
			p.ListVo = func(_ any, _, _ int64, _, _, v legacy.Text, _ int64, _ int32) ([]*WAPLinkModel, error) {
				order = v.String()
				return nil, nil
			}
			if err := LoadWAPLinkListPage(s, p); err != nil {
				t.Fatal(mode, err)
			}
			if slices.Contains(*stages, "check-function") != (mode == "class") {
				t.Fatal(mode, *stages)
			}
			wantOrder := map[string]string{"class": "book_top desc,last_time", "new": "id", "hot": "book_click", "search": "id", "smalltype": "smalltype", "back": "book_re", "good": "id", "checking": "id"}[mode]
			if order != wantOrder {
				t.Fatal(mode, order)
			}
			if mode == "back" || mode == "good" || mode == "checking" {
				if !strings.Contains(s.LinkTOP.String(), "action=new&amp;") {
					t.Fatal(mode, s.LinkTOP.String())
				}
			}
			if mode == "checking" && (!strings.HasPrefix(s.Condition.String(), " userid=1000") || !strings.HasSuffix(s.Condition.String(), " and ishidden=1 ")) {
				t.Fatal(s.Condition.String())
			}
			if mode == "search" && strings.Contains(s.Condition.String(), "like") {
				t.Fatal("content must not add filter")
			}
		}
	})
	t.Run("first-slot-is-raw-and-unknown-keeps-action", func(t *testing.T) {
		s, p, values, _ := linkContinuationPage(t)
		s.Class.SmallImg = legacy.TextFromString("|||| hot || down ")
		values["go"] = legacy.TextFromString("first")
		if err := LoadWAPLinkListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.Action.String() != " hot " || s.DownLink.String() != "down" || s.Class.Name.String() != "Links" {
			t.Fatal(s.Action, s.DownLink, s.Class.Name)
		}
	})
	t.Run("caught-ad-failure-preserves-stores", func(t *testing.T) {
		s, p, _, _ := linkContinuationPage(t)
		initialAd := s.Ad
		p.AdModel = func(any, legacy.Text) (*WAPAdShowModel, error) { return nil, errors.New("ad failure") }
		if err := LoadWAPLinkListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if len(s.Models) != 1 || s.Ad != initialAd || s.ERROR.String() != "captured&amp;<br/>line" || s.CurrentPage != 2 || s.Index != 2 {
			t.Fatal(s)
		}
	})
	t.Run("top-store-precedes-nonclass-overflow", func(t *testing.T) {
		s, p, values, _ := linkContinuationPage(t)
		values["action"], values["getTotal"] = legacy.TextFromString("new"), legacy.TextFromString("2147483648")
		p.PageTOP = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return legacy.TextFromString("TOP"), nil
		}
		p.PageLink = func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			t.Fatal("pager after Int32 overflow")
			return nil, nil
		}
		if err := LoadWAPLinkListPage(s, p); err != nil {
			t.Fatal(err)
		}
		if s.LinkTOP.String() != "TOP" || s.Total != 2147483648 || s.Models != nil || s.ERROR.String() == "" {
			t.Fatal(s)
		}
	})
	t.Run("search-preparation-is-outside-catch", func(t *testing.T) {
		s, p, values, _ := linkContinuationPage(t)
		values["action"], values["key"], values["type"] = legacy.TextFromString("search"), nil, legacy.TextFromString("days")
		if err := LoadWAPLinkListPage(s, p); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
		if s.ERROR.String() != "" || s.PageSize != 10 {
			t.Fatal(s.ERROR, s.PageSize)
		}
	})
	t.Run("int32-layer-and-unicode-trim-pending", func(t *testing.T) {
		for _, n := range []int64{math.MinInt32, -1, 0, 1, math.MaxInt32} {
			v, e := ConvertWAPLinkListInt32(n)
			if e != nil || int64(v) != n {
				t.Fatal(v, e)
			}
		}
		for _, n := range []int64{math.MinInt32 - 1, math.MaxInt32 + 1} {
			if _, e := ConvertWAPLinkListInt32(n); !errors.Is(e, legacy.ErrCLROverflow) {
				t.Fatal(e)
			}
		}
		if _, e := ParseWAPLinkListInt32(nil); !errors.Is(e, legacy.ErrCLRInt64ArgumentNull) {
			t.Fatal(e)
		}
		if v, e := TrimWAPLinkListText(legacy.TextFromString(" \t\u4e2d\u6587\r\n")); e != nil || v.String() != "\u4e2d\u6587" {
			t.Fatal(v, e)
		}
		if _, e := TrimWAPLinkListText(legacy.TextFromString("\u200bkey")); !errors.Is(e, ErrWAPLinkPending) {
			t.Fatal(e)
		}
	})
}

func TestWAPLinkListNativePathsPreserveSearchPaging(t *testing.T) {
	s, p, values, _ := linkContinuationPage(t)
	s.LinkPaths = WAPLinkPagePaths{List: "/link/book_list.html"}
	values["action"], values["key"], values["type"], values["page"], values["getTotal"] = legacy.TextFromString("search"), legacy.TextFromString("A&B"), legacy.TextFromString("author"), legacy.TextFromString("2"), legacy.TextFromString("17")
	if err := LoadWAPLinkListPage(s, p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"/link/book_list.html?action=search&amp;siteid=1000&amp;classid=891", "&amp;type=author&amp;key=A%26B", "&amp;getTotal=17", "&amp;sid=rawSID"} {
		if !strings.Contains(s.LinkURL.String(), want) {
			t.Fatalf("native list continuation lost %q: %s", want, s.LinkURL)
		}
	}
	if s.CurrentPage != 2 || s.Total != 17 || s.Action.String() != "search" {
		t.Fatal("native paths changed parsed pager state", s.CurrentPage, s.Total, s.Action)
	}
}
