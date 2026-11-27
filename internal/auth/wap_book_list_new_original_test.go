package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type bookNewOriginalInput struct {
	Site, Column, SID, Ver, Lang, Instance, Query legacy.Text
	HTTPStart                                     legacy.Text `json:"http_start"`
	Condition                                     legacy.Text
	LinkTOP                                       legacy.Text `json:"link_top"`
	LinkURL                                       legacy.Text `json:"link_url"`
	Error                                         legacy.Text
	ClassName                                     legacy.Text   `json:"class_name"`
	GetTotal                                      []legacy.Text `json:"get_total"`
	Page                                          []legacy.Text
	Max, Total, Index                             string
	PageSize                                      string `json:"page_size"`
	CurrentPage                                   string `json:"current_page"`
	CheckedPage                                   string `json:"checked_page"`
	Count                                         int32
	ListProfile                                   int         `json:"list_profile"`
	ClassNull                                     bool        `json:"class_null"`
	SiteNull                                      bool        `json:"site_null"`
	AdNull                                        bool        `json:"ad_null"`
	FailAt                                        int         `json:"fail_at"`
	MutateAt                                      int         `json:"mutate_at"`
	ExceptionProfile                              int         `json:"exception_profile"`
	MutateField                                   string      `json:"mutate_field"`
	MutateNumber                                  string      `json:"mutate_number"`
	MutateText                                    legacy.Text `json:"mutate_text"`
	TopResult                                     legacy.Text `json:"top_result"`
	LinkResult                                    legacy.Text `json:"link_result"`
}

type bookNewOriginalValue struct {
	Kind     string
	Text     legacy.Text
	Number   *string
	Identity *string
}

type bookNewOriginalEvent struct {
	Stage, Name *string
	Number      *string
	Identity    *string
	Exception   *string
	Text        legacy.Text
	Args        []bookNewOriginalValue
	Completed   bool
}

type bookNewOriginalClass struct {
	ClassID, ChildID             string
	ClassName, Position, SiteImg legacy.Text
	Introduce, SiteDownTip       legacy.Text
	TypePath                     legacy.Text
}

type bookNewOriginalState struct {
	Fields        map[string]bookNewOriginalValue
	Column        *bookNewOriginalClass
	InitialColumn *bookNewOriginalClass `json:"initial_column"`
	ClassSame     bool                  `json:"class_same"`
	ListSame      bool                  `json:"list_same"`
	AdSame        bool                  `json:"ad_same"`
}

type bookNewOriginalCase struct {
	Name                     string
	Input                    bookNewOriginalInput
	Exception                *string
	Events                   []bookNewOriginalEvent
	State                    bookNewOriginalState
	GetTotalReads, PageReads int
}

var errBookNewOriginalProbe = errors.New("original shownew probe")

func bookNewOriginalError(err error) *string {
	if err == nil {
		return nil
	}
	name := ""
	switch {
	case errors.Is(err, errBookNewOriginalProbe):
		name = "System.InvalidOperationException"
	case errors.Is(err, legacy.ErrCLRNullString):
		name = "System.NullReferenceException"
	case errors.Is(err, legacy.ErrCLRInt64ArgumentNull):
		name = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	default:
		name = fmt.Sprintf("unmapped:%T:%v", err, err)
	}
	return &name
}

func TestWAPBookListNewOriginal(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_wap_bbs_new_page.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		SourceHash   string `json:"source_sha256"`
		ClassHash    string `json:"class_sha256"`
		RootEvents   int    `json:"root_events"`
		BranchEvents int    `json:"branch_events"`
		Cases        []bookNewOriginalCase
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.SourceHash != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		oracle.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		len(oracle.Cases) != 484 || oracle.RootEvents != 73 || oracle.BranchEvents != 72 {
		t.Fatal("original shownew evidence identity/count changed")
	}
	for _, c := range oracle.Cases {
		t.Run(c.Name, func(t *testing.T) { testBookNewOriginalCase(t, c) })
	}
}

func testBookNewOriginalCase(t *testing.T, c bookNewOriginalCase) {
	t.Helper()
	x := c.Input
	text := legacy.TextFromString
	number := func(value string) int64 {
		t.Helper()
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	class := &WAPClassModel{ClassID: 42, ParentID: 19, Name: x.ClassName, Position: text("right"),
		SiteImg: text("logo.gif"), Introduce: text("intro"), DownTip: text("down"), TypePath: text("bbs/index.aspx")}
	if x.ClassNull {
		class = nil
	}
	var site any = &WAPUserModel{MaxPerPageDefault: number(x.Max)}
	if x.SiteNull {
		site = nil
	}
	initialList, initialAd := &WAPBBSList{Rows: []*WAPBBSModel{NewWAPBBSModel()}}, NewWAPAdShowModel()
	var returnedList *WAPBBSList
	if x.ListProfile >= 0 {
		returnedList = &WAPBBSList{Rows: make([]*WAPBBSModel, 0)}
		if x.ListProfile > 0 {
			var row *WAPBBSModel
			if x.ListProfile != 2 {
				row = NewWAPBBSModel()
			}
			returnedList.Rows = append(returnedList.Rows, row)
		}
	}
	returnedAd := NewWAPAdShowModel()
	if x.AdNull {
		returnedAd = nil
	}
	s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: x.Site, Ver: x.Ver, Lang: x.Lang},
		ClassID: x.Column, SID: x.SID, HTTPStart: x.HTTPStart, Class: class, Site: site},
		InstanceName: x.Instance, Condition: x.Condition, LinkTOP: x.LinkTOP, LinkURL: x.LinkURL, ERROR: x.Error,
		Total: number(x.Total), PageSize: number(x.PageSize), CurrentPage: number(x.CurrentPage), Index: number(x.Index), List: initialList, Ad: initialAd}
	bbs, ad := &struct{ Name string }{"bbs"}, &struct{ Name string }{"ad"}
	identity := func(value any) string {
		for _, entry := range []struct {
			Value any
			Name  string
		}{
			{class, "class-initial"}, {site, "site-initial"}, {initialList, "list-initial"}, {initialAd, "ad-initial"},
			{returnedList, "list-return"}, {returnedAd, "ad-return"}, {bbs, "bbs-bll"}, {ad, "ad-bll"},
		} {
			if value == entry.Value {
				return entry.Name
			}
		}
		t.Fatalf("unidentified reference %T", value)
		return ""
	}
	isNull := func(value any) bool {
		return value == nil || reflect.ValueOf(value).Kind() == reflect.Pointer && reflect.ValueOf(value).IsNil()
	}
	arg := func(value any) bookNewOriginalValue {
		if isNull(value) {
			return bookNewOriginalValue{Kind: "text"}
		}
		switch value := value.(type) {
		case legacy.Text:
			return bookNewOriginalValue{Kind: "text", Text: value}
		case int64:
			n := strconv.FormatInt(value, 10)
			return bookNewOriginalValue{Kind: "number", Number: &n}
		case int32:
			n := strconv.FormatInt(int64(value), 10)
			return bookNewOriginalValue{Kind: "number", Number: &n}
		default:
			id := identity(value)
			return bookNewOriginalValue{Kind: "reference", Identity: &id}
		}
	}
	var events []*WAPBookListEvent
	exceptions := make(map[*WAPBookListEvent]*string)
	getTotalReads, pageReads := 0, 0
	p := WAPBookListNewSteps{
		Model: WAPBodyUserSteps{UserNumber: func(model any, property string) (int64, error) { return model.(*WAPUserModel).MaxPerPageDefault, nil }},
		ClassText: func(model *WAPClassModel, property string) (legacy.Text, error) {
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			return model.Name, nil
		},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			values, n := x.Page, pageReads
			if name.String() == "getTotal" {
				values, n = x.GetTotal, getTotalReads
				getTotalReads++
			} else {
				pageReads++
			}
			if n >= len(values) {
				n = len(values) - 1
			}
			return values[n], nil
		},
		NewBBS: func(legacy.Text) (any, error) { return bbs, nil },
		Count:  func(any, legacy.Text) (int32, error) { return x.Count, nil },
		GetList: func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPBBSList, error) {
			return returnedList, nil
		},
		CheckCurrentPage: func(int64, int64, int64) (int64, error) { return number(x.CheckedPage), nil },
		LinkTOP: func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return x.TopResult, nil
		},
		Link: func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return x.LinkResult, nil
		},
		NewAd:   func(legacy.Text) (any, error) { return ad, nil },
		AdModel: func(any, legacy.Text) (*WAPAdShowModel, error) { return returnedAd, nil },
		Query:   func() (legacy.Text, error) { return x.Query, nil },
		Visit:   func(legacy.Text) error { return nil },
		ExceptionString: func(err error) (legacy.Text, error) {
			exceptions[events[len(events)-1]] = bookNewOriginalError(err)
			if x.ExceptionProfile == 2 {
				return nil, errBookNewOriginalProbe
			}
			if x.ExceptionProfile == 1 {
				return nil, nil
			}
			return text("caught:" + *bookNewOriginalError(err)), nil
		},
		Observe: func(event *WAPBookListEvent) error {
			events = append(events, event)
			if len(events) == x.MutateAt {
				switch x.MutateField {
				case "total":
					s.Total = number(x.MutateNumber)
				case "pageSize":
					s.PageSize = number(x.MutateNumber)
				case "a":
					s.InstanceName = x.MutateText
				case "classVo":
					s.Class = nil
				default:
					t.Fatalf("unknown mutation %q", x.MutateField)
				}
			}
			if len(events) == x.FailAt {
				return errBookNewOriginalProbe
			}
			return nil
		},
	}
	err := ShowWAPBookListNew(s, p)
	if !reflect.DeepEqual(bookNewOriginalError(err), c.Exception) {
		t.Fatalf("exception got %v want %v", bookNewOriginalError(err), c.Exception)
	}
	actualEvents := make([]bookNewOriginalEvent, len(events))
	for i, event := range events {
		e := bookNewOriginalEvent{Stage: &event.Stage, Completed: event.Completed, Exception: exceptions[event]}
		if event.Name != "" {
			name := event.Name
			e.Name = &name
		}
		// Exception object is observed by its CLR type; Visit has a void result.
		if event.Stage != "exception-text" && len(event.Args) > 0 {
			e.Args = make([]bookNewOriginalValue, len(event.Args))
			for j, value := range event.Args {
				e.Args[j] = arg(value)
			}
		}
		if event.Completed && event.Stage != "visit" {
			v := arg(event.Value)
			e.Text, e.Number, e.Identity = v.Text, v.Number, v.Identity
		}
		actualEvents[i] = e
		if i < len(c.Events) && !reflect.DeepEqual(e, c.Events[i]) {
			got, _ := json.Marshal(e)
			want, _ := json.Marshal(c.Events[i])
			t.Fatalf("first mismatch event %d: got %s want %s", i+1, got, want)
		}
	}
	if len(actualEvents) != len(c.Events) {
		t.Fatalf("event count got %d want %d", len(actualEvents), len(c.Events))
	}
	classState := func(model *WAPClassModel) *bookNewOriginalClass {
		if model == nil {
			return nil
		}
		return &bookNewOriginalClass{ClassID: strconv.FormatInt(model.ClassID, 10), ChildID: strconv.FormatInt(model.ParentID, 10),
			ClassName: model.Name, Position: model.Position, SiteImg: model.SiteImg, Introduce: model.Introduce, SiteDownTip: model.DownTip, TypePath: model.TypePath}
	}
	state := bookNewOriginalState{Fields: make(map[string]bookNewOriginalValue), Column: classState(s.Class), InitialColumn: classState(class),
		ClassSame: s.Class == class, ListSame: s.List == returnedList, AdSame: s.Ad == returnedAd}
	for name, value := range map[string]any{"siteid": s.SiteID, "classid": s.ClassID, "sid": s.SID, "http_start": s.HTTPStart, "ver": s.Ver, "lang": s.Lang,
		"a": s.InstanceName, "condition": s.Condition, "linkTOP": s.LinkTOP, "linkURL": s.LinkURL, "ERROR": s.ERROR, "total": s.Total, "pageSize": s.PageSize,
		"CurrentPage": s.CurrentPage, "index": s.Index, "classVo": s.Class, "siteVo": s.Site, "listVo": s.List, "adVo": s.Ad} {
		state.Fields[name] = arg(value)
	}
	if !reflect.DeepEqual(state, c.State) {
		got, _ := json.Marshal(state)
		want, _ := json.Marshal(c.State)
		t.Fatalf("partial state got %s want %s", got, want)
	}
	// Decode snake_case counters explicitly, independent of the event sequence.
	wantGetTotal, wantPage := 0, 0
	for _, event := range c.Events {
		if event.Stage != nil && *event.Stage == "request" && event.Completed {
			if event.Name != nil && *event.Name == "getTotal" {
				wantGetTotal++
			} else {
				wantPage++
			}
		}
	}
	if getTotalReads != wantGetTotal || pageReads != wantPage {
		t.Fatalf("request reads got %d/%d want %d/%d", getTotalReads, pageReads, wantGetTotal, wantPage)
	}
}
