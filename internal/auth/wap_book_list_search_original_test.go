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

type bookSearchOriginalInput struct {
	KeyValues                                     []legacy.Text `json:"key"`
	TypeValues                                    []legacy.Text `json:"type"`
	KeySeed                                       legacy.Text   `json:"key_seed"`
	TypeSeed                                      legacy.Text   `json:"type_seed"`
	FullSearch                                    legacy.Text   `json:"full_search"`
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

type bookSearchOriginalValue struct {
	Kind     string
	Text     legacy.Text
	Number   *string
	Identity *string
	Boolean  *bool
}

type bookSearchOriginalEvent struct {
	Stage, Name *string
	Number      *string
	Identity    *string
	Exception   *string
	Text        legacy.Text
	Args        []bookSearchOriginalValue
	Completed   bool
	Boolean     *bool
}

type bookSearchOriginalClass struct {
	ClassID, ChildID             string
	ClassName, Position, SiteImg legacy.Text
	Introduce, SiteDownTip       legacy.Text
	TypePath                     legacy.Text
}

type bookSearchOriginalState struct {
	Fields        map[string]bookSearchOriginalValue
	Column        *bookSearchOriginalClass
	InitialColumn *bookSearchOriginalClass `json:"initial_column"`
	ClassSame     bool                     `json:"class_same"`
	ListSame      bool                     `json:"list_same"`
	AdSame        bool                     `json:"ad_same"`
}

type bookSearchOriginalCase struct {
	Name          string
	Input         bookSearchOriginalInput
	Exception     *string
	Events        []bookSearchOriginalEvent
	State         bookSearchOriginalState
	GetTotalReads int `json:"get_total_reads"`
	PageReads     int `json:"page_reads"`
	KeyReads      int `json:"key_reads"`
	TypeReads     int `json:"type_reads"`
}

var errBookSearchOriginalProbe = errors.New("original showsearch probe")

func bookSearchOriginalError(err error) *string {
	if err == nil {
		return nil
	}
	name := ""
	switch {
	case errors.Is(err, errBookSearchOriginalProbe):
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

// Filled only from independent, identical fresh original CLR receipts.
const bookSearchOriginalSHA = "691EE407A5BBFB4B1DC9C9625D86A61AC096308858D1CA14FC8C41DF37334689"
const bookSearchOriginalCases = 1210

func TestWAPBookListSearchOriginal(t *testing.T) {
	file, err := os.Open("testdata/csharp_wap_bbs_search_page.json.gz")
	if err != nil {
		t.Fatal("requires parent-frozen original search receipt", err)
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
	if bookSearchOriginalSHA == "" || fmt.Sprintf("%X", sha256.Sum256(data)) != bookSearchOriginalSHA {
		t.Fatal("original search raw evidence has not been frozen or has changed")
	}
	var oracle struct {
		SourceHash string `json:"source_sha256"`
		ClassHash  string `json:"class_sha256"`
		Shape      struct {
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
			Numeric struct {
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
		RootEvents   int `json:"root_events"`
		BranchEvents int `json:"branch_events"`
		Cases        []bookSearchOriginalCase
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.SourceHash != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		oracle.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" ||
		bookSearchOriginalCases == 0 || len(oracle.Cases) != bookSearchOriginalCases {
		t.Fatal("original search evidence identity/count changed")
	}
	shape := oracle.Shape.Original
	if shape.Method != "System.Void KeLin.WebSite.bbs.Book_List::showsearch()" ||
		shape.ILHash != "9558555C37B549C802D02AAA93ADA7A770C8C913B2AC6B3BD95411696B4E0AB4" ||
		shape.Instructions != 670 || len(shape.IL) != shape.Instructions || len(shape.Handlers) != 1 ||
		shape.Handlers[0].Kind != "Catch" || shape.Handlers[0].TryStart != 0x27b || shape.Handlers[0].TryEnd != 0x573 ||
		shape.Handlers[0].HandlerStart != 0x573 || shape.Handlers[0].HandlerEnd != 0x587 ||
		oracle.RootEvents != 89 || oracle.BranchEvents != 93 {
		t.Fatal("original search IL/catch changed")
	}
	numeric := oracle.Shape.Numeric
	if numeric.Method != "System.Boolean KeLin.ClassManager.Tool.WapTool::IsNumeric(System.String)" ||
		numeric.ILHash != "235346CB01E5D1891775C1A2B522DBD7E71B4836E9B1627F43DF7C955D3A09A7" ||
		numeric.Instructions != 64 || len(numeric.IL) != numeric.Instructions || len(numeric.Handlers) != 1 || numeric.Handlers[0].Kind != "Catch" ||
		numeric.Handlers[0].TryStart != 0xa6 || numeric.Handlers[0].TryEnd != 0xb2 ||
		numeric.Handlers[0].HandlerStart != 0xb2 || numeric.Handlers[0].HandlerEnd != 0xb8 {
		t.Fatal("original pure numeric leaf/catch changed")
	}
	for _, c := range oracle.Cases {
		t.Run(c.Name, func(t *testing.T) { testBookSearchOriginalCase(t, c) })
	}
}

func testBookSearchOriginalCase(t *testing.T, c bookSearchOriginalCase) {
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
		Total: number(x.Total), PageSize: number(x.PageSize), CurrentPage: number(x.CurrentPage), Index: number(x.Index), List: initialList, Ad: initialAd, Key: x.KeySeed, Type: x.TypeSeed}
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
	arg := func(value any) bookSearchOriginalValue {
		if isNull(value) {
			return bookSearchOriginalValue{Kind: "text"}
		}
		switch value := value.(type) {
		case bool:
			return bookSearchOriginalValue{Kind: "boolean", Boolean: &value}
		case legacy.Text:
			return bookSearchOriginalValue{Kind: "text", Text: value}
		case int64:
			n := strconv.FormatInt(value, 10)
			return bookSearchOriginalValue{Kind: "number", Number: &n}
		case int32:
			n := strconv.FormatInt(int64(value), 10)
			return bookSearchOriginalValue{Kind: "number", Number: &n}
		default:
			id := identity(value)
			return bookSearchOriginalValue{Kind: "reference", Identity: &id}
		}
	}
	var events []*WAPBookListEvent
	exceptions := make(map[*WAPBookListEvent]*string)
	getTotalReads, pageReads, keyReads, typeReads := 0, 0, 0, 0
	p := WAPBookListNewSteps{
		Model: WAPBodyUserSteps{UserNumber: func(model any, property string) (int64, error) { return model.(*WAPUserModel).MaxPerPageDefault, nil }},
		ClassText: func(model *WAPClassModel, property string) (legacy.Text, error) {
			if model == nil {
				return nil, legacy.ErrCLRNullString
			}
			return model.Name, nil
		},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			var values []legacy.Text
			var n int
			switch name.String() {
			case "getTotal":
				values, n = x.GetTotal, getTotalReads
				getTotalReads++
			case "page":
				values, n = x.Page, pageReads
				pageReads++
			case "key":
				values, n = x.KeyValues, keyReads
				keyReads++
			case "type":
				values, n = x.TypeValues, typeReads
				typeReads++
			default:
				t.Fatal("unexpected original search request", name)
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
		Query:   func() (legacy.Text, error) { t.Fatal("original search does not read Query"); return nil, nil },
		Visit:   func(legacy.Text) error { return nil },
		ExceptionString: func(err error) (legacy.Text, error) {
			exceptions[events[len(events)-1]] = bookSearchOriginalError(err)
			if x.ExceptionProfile == 2 {
				return nil, errBookSearchOriginalProbe
			}
			if x.ExceptionProfile == 1 {
				return nil, nil
			}
			return text("caught:" + *bookSearchOriginalError(err)), nil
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
				case "key":
					s.Key = x.MutateText
				case "type":
					s.Type = x.MutateText
				case "full_search":
					x.FullSearch = x.MutateText
				case "request-key":
					x.KeyValues = []legacy.Text{x.MutateText}
				case "request-type":
					x.TypeValues = []legacy.Text{x.MutateText}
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
				return errBookSearchOriginalProbe
			}
			return nil
		},
	}
	err := ShowWAPBookListSearch(s, WAPBookListSearchSteps{
		Common: p,
		Config: func(name legacy.Text) (legacy.Text, error) {
			if name.String() != "KL_FULLSEARCH_bbs" {
				t.Fatal("unexpected search config", name)
			}
			return x.FullSearch, nil
		},
		Numeric: legacy.CLRIsNumericZhCN,
		URLEncode: func(value legacy.Text) (legacy.Text, error) {
			if value == nil {
				return nil, nil
			}
			return text(legacy.URLEncode(value)), nil
		},
	})
	if !reflect.DeepEqual(bookSearchOriginalError(err), c.Exception) {
		t.Fatalf("exception got %v want %v", bookSearchOriginalError(err), c.Exception)
	}
	actualEvents := make([]bookSearchOriginalEvent, len(events))
	for i, event := range events {
		e := bookSearchOriginalEvent{Stage: &event.Stage, Completed: event.Completed, Exception: exceptions[event]}
		if event.Name != "" {
			name := event.Name
			e.Name = &name
		}
		// Exception object is observed by its CLR type; Visit has a void result.
		if event.Stage != "exception-text" && len(event.Args) > 0 {
			e.Args = make([]bookSearchOriginalValue, len(event.Args))
			for j, value := range event.Args {
				e.Args[j] = arg(value)
			}
		}
		if event.Completed && event.Stage != "visit" {
			v := arg(event.Value)
			e.Text, e.Number, e.Identity, e.Boolean = v.Text, v.Number, v.Identity, v.Boolean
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
	classState := func(model *WAPClassModel) *bookSearchOriginalClass {
		if model == nil {
			return nil
		}
		return &bookSearchOriginalClass{ClassID: strconv.FormatInt(model.ClassID, 10), ChildID: strconv.FormatInt(model.ParentID, 10),
			ClassName: model.Name, Position: model.Position, SiteImg: model.SiteImg, Introduce: model.Introduce, SiteDownTip: model.DownTip, TypePath: model.TypePath}
	}
	state := bookSearchOriginalState{Fields: make(map[string]bookSearchOriginalValue), Column: classState(s.Class), InitialColumn: classState(class),
		ClassSame: s.Class == class, ListSame: s.List == returnedList, AdSame: s.Ad == returnedAd}
	for name, value := range map[string]any{"siteid": s.SiteID, "classid": s.ClassID, "sid": s.SID, "http_start": s.HTTPStart, "ver": s.Ver, "lang": s.Lang,
		"a": s.InstanceName, "condition": s.Condition, "linkTOP": s.LinkTOP, "linkURL": s.LinkURL, "ERROR": s.ERROR, "total": s.Total, "pageSize": s.PageSize,
		"CurrentPage": s.CurrentPage, "index": s.Index, "key": s.Key, "type": s.Type, "classVo": s.Class, "siteVo": s.Site, "listVo": s.List, "adVo": s.Ad} {
		state.Fields[name] = arg(value)
	}
	if !reflect.DeepEqual(state, c.State) {
		got, _ := json.Marshal(state)
		want, _ := json.Marshal(c.State)
		t.Fatalf("partial state got %s want %s", got, want)
	}
	// Counters independently check actual callback calls, not just event shape.
	expectedReads := map[string]int{"getTotal": 0, "page": 0, "key": 0, "type": 0}
	for _, event := range c.Events {
		if event.Stage != nil && *event.Stage == "request" && event.Completed && event.Name != nil {
			expectedReads[*event.Name]++
		}
	}
	if getTotalReads != expectedReads["getTotal"] || pageReads != expectedReads["page"] || keyReads != expectedReads["key"] || typeReads != expectedReads["type"] ||
		getTotalReads != c.GetTotalReads || pageReads != c.PageReads || keyReads != c.KeyReads || typeReads != c.TypeReads {
		t.Fatalf("request reads got %d/%d/%d/%d want %d/%d/%d/%d", getTotalReads, pageReads, keyReads, typeReads, c.GetTotalReads, c.PageReads, c.KeyReads, c.TypeReads)
	}
}
