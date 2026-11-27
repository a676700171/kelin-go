package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type bookHotGoodOriginalInput struct {
	Method                                        string
	IsModel                                       string `json:"ismodel"`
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

type bookHotGoodOriginalValue struct {
	Kind     string
	Text     legacy.Text
	Number   *string
	Identity *string
}

type bookHotGoodOriginalEvent struct {
	Stage, Name *string
	Number      *string
	Identity    *string
	Exception   *string
	Text        legacy.Text
	Args        []bookHotGoodOriginalValue
	Completed   bool
}

type bookHotGoodOriginalClass struct {
	IsModel                      string `json:"ismodel"`
	ClassID, ChildID             string
	ClassName, Position, SiteImg legacy.Text
	Introduce, SiteDownTip       legacy.Text
	TypePath                     legacy.Text
}

type bookHotGoodOriginalState struct {
	SiteMax       *string `json:"site_max"`
	Fields        map[string]bookHotGoodOriginalValue
	Column        *bookHotGoodOriginalClass
	InitialColumn *bookHotGoodOriginalClass `json:"initial_column"`
	ClassSame     bool                      `json:"class_same"`
	ListSame      bool                      `json:"list_same"`
	AdSame        bool                      `json:"ad_same"`
}

type bookHotGoodOriginalCase struct {
	Name                     string
	Input                    bookHotGoodOriginalInput
	Exception                *string
	Events                   []bookHotGoodOriginalEvent
	State                    bookHotGoodOriginalState
	GetTotalReads, PageReads int
}

var errBookHotGoodOriginalProbe = errors.New("original showhot/showgood probe")

func bookHotGoodOriginalError(err error) *string {
	if err == nil {
		return nil
	}
	name := ""
	switch {
	case errors.Is(err, errBookHotGoodOriginalProbe):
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

const bookHotGoodOriginalSHA = "5380E925CE9B9B2E124FFCA58A558AD55F19CEAFE1CA38452B857D6BD5442568"
const bookHotGoodOriginalCases = 1247

func TestWAPBookListHotGoodOriginal(t *testing.T) {
	file, err := os.Open("testdata/csharp_wap_bbs_hot_good_page.json.gz")
	if err != nil {
		t.Fatal("requires the parent-frozen original hot/good receipt", err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != bookHotGoodOriginalSHA {
		t.Fatal("original hot/good raw receipt changed")
	}
	var oracle struct {
		SourceHash string `json:"source_sha256"`
		ClassHash  string `json:"class_sha256"`
		Shape      struct {
			Methods []struct {
				Original struct {
					Method       string
					Instructions int
					ILHash       string `json:"il_sha256"`
					IL           []string
					Handlers     []struct {
						Kind         string
						TryStart     int `json:"try_start"`
						TryEnd       int `json:"try_end"`
						HandlerStart int `json:"handler_start"`
						HandlerEnd   int `json:"handler_end"`
					}
				}
			}
		}
		Profiles []struct {
			Method       string
			RootEvents   int `json:"root_events"`
			BranchEvents int `json:"branch_events"`
		}
		Cases []bookHotGoodOriginalCase
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.SourceHash != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		oracle.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		len(oracle.Cases) != bookHotGoodOriginalCases ||
		len(oracle.Shape.Methods) != 2 || len(oracle.Profiles) != 2 {
		t.Fatal("original hot/good evidence identity/count changed")
	}
	for i, expected := range []struct {
		Name, ILHash                           string
		Instructions, RootEvents, BranchEvents int
		TryStart, TryEnd, HandlerEnd           int
	}{
		{"showhot", "2A5503523EF4798B511148FED331E5D10D6CA8BA3CC54248F88E2093A0717793", 385, 73, 72, 81, 861, 881},
		{"showgood", "A00BC0554819A425A40B133D623329116EA36C357E19B8C4B5F4D9675FC2E650", 422, 75, 74, 89, 1011, 1031},
	} {
		shape, profile := oracle.Shape.Methods[i].Original, oracle.Profiles[i]
		if shape.Method != "System.Void KeLin.WebSite.bbs.Book_List::"+expected.Name+"()" ||
			shape.Instructions != expected.Instructions || len(shape.IL) != expected.Instructions ||
			shape.ILHash != expected.ILHash || len(shape.Handlers) != 1 ||
			profile.Method != expected.Name || profile.RootEvents != expected.RootEvents || profile.BranchEvents != expected.BranchEvents {
			t.Fatal("original method/handler/profile changed", expected.Name)
		}
		handler := shape.Handlers[0]
		if handler.Kind != "Catch" || handler.TryStart != expected.TryStart || handler.TryEnd != expected.TryEnd ||
			handler.HandlerStart != expected.TryEnd || handler.HandlerEnd != expected.HandlerEnd {
			t.Fatal("original catch boundary changed", expected.Name)
		}
	}
	initialQueries := make(map[string]legacy.Text)
	for _, c := range oracle.Cases {
		if c.Name == c.Input.Method+"-root" {
			initialQueries[c.Input.Method] = c.Input.Query
		}
	}
	for _, c := range oracle.Cases {
		if c.Input.Method != "showhot" && c.Input.Method != "showgood" {
			t.Fatal("unexpected original hot/good method", c.Input.Method)
		}
		if c.Input.MutateField == "query" {
			// The oracle serializes its live Input after Query mutation. Restore
			// only the replay seed; recorded events/results remain unchanged.
			query, ok := initialQueries[c.Input.Method]
			if !ok {
				t.Fatal("missing original query baseline", c.Input.Method)
			}
			c.Input.Query = query
		}
		t.Run(c.Name, func(t *testing.T) { testBookHotGoodOriginalCase(t, c) })
	}
}

func testBookHotGoodOriginalCase(t *testing.T, c bookHotGoodOriginalCase) {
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
	class := &WAPClassModel{ClassID: 42, ParentID: 19, IsModel: number(x.IsModel), Name: x.ClassName, Position: text("right"),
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
	arg := func(value any) bookHotGoodOriginalValue {
		if isNull(value) {
			return bookHotGoodOriginalValue{Kind: "text"}
		}
		switch value := value.(type) {
		case legacy.Text:
			return bookHotGoodOriginalValue{Kind: "text", Text: value}
		case int64:
			n := strconv.FormatInt(value, 10)
			return bookHotGoodOriginalValue{Kind: "number", Number: &n}
		case int32:
			n := strconv.FormatInt(int64(value), 10)
			return bookHotGoodOriginalValue{Kind: "number", Number: &n}
		default:
			id := identity(value)
			return bookHotGoodOriginalValue{Kind: "reference", Identity: &id}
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
		ClassNumber: func(model *WAPClassModel, property string) (int64, error) {
			if property != "ismodel" {
				t.Fatal("unexpected original hot/good class number", property)
			}
			if model == nil {
				return 0, legacy.ErrCLRNullString
			}
			return model.IsModel, nil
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
			exceptions[events[len(events)-1]] = bookHotGoodOriginalError(err)
			if x.ExceptionProfile == 2 {
				return nil, errBookHotGoodOriginalProbe
			}
			if x.ExceptionProfile == 1 {
				return nil, nil
			}
			return text("caught:" + *bookHotGoodOriginalError(err)), nil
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
				case "class.ismodel":
					class.IsModel = number(x.MutateNumber)
				case "site.max":
					site.(*WAPUserModel).MaxPerPageDefault = number(x.MutateNumber)
				case "query":
					x.Query = x.MutateText
				case "siteid":
					s.SiteID = x.MutateText
				case "classid":
					s.ClassID = x.MutateText
				case "http_start":
					s.HTTPStart = x.MutateText
				case "ver":
					s.Ver = x.MutateText
				case "lang":
					s.Lang = x.MutateText
				case "sid":
					s.SID = x.MutateText
				case "condition":
					s.Condition = x.MutateText
				case "linkURL":
					s.LinkURL = x.MutateText
				default:
					t.Fatalf("unknown mutation %q", x.MutateField)
				}
			}
			if len(events) == x.FailAt {
				return errBookHotGoodOriginalProbe
			}
			return nil
		},
	}
	var err error
	if x.Method == "showhot" {
		err = ShowWAPBookListHot(s, p)
	} else {
		err = ShowWAPBookListGood(s, p)
	}
	if !reflect.DeepEqual(bookHotGoodOriginalError(err), c.Exception) {
		t.Fatalf("exception got %v want %v", bookHotGoodOriginalError(err), c.Exception)
	}
	actualEvents := make([]bookHotGoodOriginalEvent, len(events))
	for i, event := range events {
		e := bookHotGoodOriginalEvent{Stage: &event.Stage, Completed: event.Completed, Exception: exceptions[event]}
		if event.Name != "" {
			name := event.Name
			e.Name = &name
		}
		// Exception object is observed by its CLR type; Visit has a void result.
		if event.Stage != "exception-text" && len(event.Args) > 0 {
			e.Args = make([]bookHotGoodOriginalValue, len(event.Args))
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
	classState := func(model *WAPClassModel) *bookHotGoodOriginalClass {
		if model == nil {
			return nil
		}
		return &bookHotGoodOriginalClass{IsModel: strconv.FormatInt(model.IsModel, 10), ClassID: strconv.FormatInt(model.ClassID, 10), ChildID: strconv.FormatInt(model.ParentID, 10),
			ClassName: model.Name, Position: model.Position, SiteImg: model.SiteImg, Introduce: model.Introduce, SiteDownTip: model.DownTip, TypePath: model.TypePath}
	}
	var siteMax *string
	if site != nil {
		value := strconv.FormatInt(site.(*WAPUserModel).MaxPerPageDefault, 10)
		siteMax = &value
	}
	state := bookHotGoodOriginalState{SiteMax: siteMax, Fields: make(map[string]bookHotGoodOriginalValue), Column: classState(s.Class), InitialColumn: classState(class),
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
