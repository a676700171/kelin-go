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
	"sort"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type bookClassOriginalInput struct {
	bookNewOriginalInput
	STypeName       legacy.Text   `json:"stype_name"`
	STypeLink       legacy.Text   `json:"stype_link"`
	SmallImage      legacy.Text   `json:"small_image"`
	SmallTypeResult legacy.Text   `json:"small_type_result"`
	ArrayResult     legacy.Text   `json:"array_result"`
	CachedTotal     legacy.Text   `json:"cached_total"`
	SType           []legacy.Text `json:"stype"`
	OpenCache       []legacy.Text `json:"open_cache"`
	IsModel         string        `json:"ismodel"`
	CachePage       string        `json:"cache_page"`
	InitialList     int           `json:"initial_list"`
	InitialTop      int           `json:"initial_top"`
	ReturnedList    int           `json:"returned_list"`
	ReturnedTop     int           `json:"returned_top"`
	CachedList      int           `json:"cached_list"`
	CachedTop       int           `json:"cached_top"`
	TotalProfile    int           `json:"total_profile"`
	BBSProfile      int           `json:"bbs_profile"`
	TopProfile      int           `json:"top_profile"`
	Numeric         bool
}

type bookClassOriginalValue struct {
	Kind     string      `json:"kind"`
	Text     legacy.Text `json:"text"`
	Number   *string     `json:"number,omitempty"`
	Identity *string     `json:"identity,omitempty"`
	Boolean  *bool       `json:"boolean,omitempty"`
}

type bookClassOriginalEvent struct {
	Stage, Name                 *string
	Number, Identity, Exception *string
	Text                        legacy.Text
	Boolean                     *bool
	Args                        []bookClassOriginalValue
	OutValue                    *bookClassOriginalValue `json:"out_value"`
	Completed                   bool
}

type bookClassOriginalTotalEntry struct {
	Key   legacy.Text `json:"key"`
	Value legacy.Text `json:"value"`
}
type bookClassOriginalBBSEntry struct {
	Key   legacy.Text            `json:"key"`
	Value bookClassOriginalValue `json:"value"`
}
type bookClassOriginalState struct {
	Fields     map[string]bookClassOriginalValue `json:"fields"`
	Objects    map[string]json.RawMessage        `json:"objects"`
	TotalCache []bookClassOriginalTotalEntry     `json:"cache_total"`
	BBSCache   []bookClassOriginalBBSEntry       `json:"cache_bbs"`
}
type bookClassOriginalCacheResult struct {
	Stage    string                 `json:"stage"`
	Key      legacy.Text            `json:"key"`
	Found    bool                   `json:"found"`
	OutValue bookClassOriginalValue `json:"out_value"`
}
type bookClassOriginalCase struct {
	Name         string
	Input        bookClassOriginalInput
	Exception    *string
	Events       []bookClassOriginalEvent
	State        bookClassOriginalState
	CacheResults []bookClassOriginalCacheResult `json:"cache_results"`
	STypeReads   int                            `json:"stype_reads"`
	TotalReads   int                            `json:"get_total_reads"`
	PageReads    int                            `json:"page_reads"`
	OpenReads    int                            `json:"open_reads"`
}

var errBookClassOriginalDuplicate = errors.New("controlled CLR Dictionary.Add duplicate key")

func bookClassOriginalError(err error) *string {
	if errors.Is(err, errBookClassOriginalDuplicate) {
		name := "System.ArgumentException"
		return &name
	}
	return bookNewOriginalError(err)
}

func bookClassOriginalKey(text legacy.Text) string {
	bytes, err := json.Marshal(text)
	if err != nil {
		panic(err)
	}
	return string(bytes)
}
func bookClassOriginalLess(left, right legacy.Text) bool {
	for i := 0; i < len(left) && i < len(right); i++ {
		if left[i] != right[i] {
			return left[i] < right[i]
		}
	}
	return len(left) < len(right)
}

func TestWAPBookListClassOriginal(t *testing.T) {
	file, err := os.Open("testdata/csharp_wap_bbs_class_page.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	hash := sha256.New()
	stream := io.TeeReader(reader, hash)
	var fixture struct {
		SourceHash string `json:"source_sha256"`
		ClassHash  string `json:"class_sha256"`
		Cases      []bookClassOriginalCase
	}
	if err := json.NewDecoder(stream).Decode(&fixture); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", hash.Sum(nil)) != "DDB328F29C3FABF3D45C2FE6BB55F7AB0A3F9814EFA6B0F15CF6511BECF65CF5" {
		t.Fatal("original retained showclass receipt hash changed")
	}
	if fixture.SourceHash != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || fixture.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Cases) != 758 {
		t.Fatal("original showclass source identity differs")
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) { testBookClassOriginalCase(t, c) })
	}
}

func testBookClassOriginalCase(t *testing.T, c bookClassOriginalCase) {
	t.Helper()
	x := c.Input
	text := legacy.TextFromString
	number := func(value string) int64 {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	class := NewWAPClassModel()
	class.ClassID, class.ParentID = 42, 19
	class.Name, class.Position = x.ClassName, text("right")
	class.SiteImg, class.Introduce, class.DownTip, class.TypePath = text("logo.gif"), text("intro"), text("down"), text("bbs/index.aspx")
	class.IsModel, class.SmallImg = number(x.IsModel), x.SmallImage
	if x.ClassNull {
		class = nil
	}
	var site *WAPUserModel
	if !x.SiteNull {
		site = NewWAPUserModel()
		site.MaxPerPageDefault = number(x.Max)
	}
	makeList := func(profile int) *WAPBBSList {
		if profile < 0 {
			return nil
		}
		list := &WAPBBSList{Rows: []*WAPBBSModel{}}
		if profile > 0 {
			var row *WAPBBSModel
			if profile != 2 {
				row = NewWAPBBSModel()
			}
			list.Rows = append(list.Rows, row)
		}
		return list
	}
	initialList, initialTop := makeList(x.InitialList), makeList(x.InitialTop)
	returnedList, returnedTop := makeList(x.ReturnedList), makeList(x.ReturnedTop)
	cachedList, cachedTop := makeList(x.CachedList), makeList(x.CachedTop)
	initialAd, returnedAd := NewWAPAdShowModel(), NewWAPAdShowModel()
	if x.AdNull {
		returnedAd = nil
	}
	html := text("seed-html")
	s := &WAPBookListState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: x.Site, Ver: x.Ver, Lang: x.Lang}, ClassID: x.Column, SID: x.SID, HTTPStart: x.HTTPStart, Class: class, Site: site}, InstanceName: x.Instance, Action: text(""), LinkURL: x.LinkURL, LinkTOP: x.LinkTOP, Condition: x.Condition, SType: text(""), STypeName: x.STypeName, ERROR: x.Error, STypeLink: x.STypeLink, Type: text(""), Key: text(""), DownLink: text(""), List: initialList, ListTop: initialTop, HTML: &html, Ad: initialAd, KK: 1, Index: number(x.Index), Total: number(x.Total), PageSize: number(x.PageSize), CurrentPage: number(x.CurrentPage)}
	bbs, ad := &struct{ Name string }{"bbs"}, &struct{ Name string }{"ad"}
	totalOwner, bbsOwner := &struct{ Name string }{"total-cache"}, &struct{ Name string }{"bbs-cache"}
	var totalWrapper *WAPBookListTotalCache
	var bbsWrapper *WAPBookListCache
	identity := func(value any) string {
		for _, entry := range []struct {
			Value any
			Name  string
		}{{class, "class-initial"}, {site, "site-initial"}, {&html, "html-initial"}, {initialList, "list-initial"}, {initialTop, "top-initial"}, {returnedList, "list-return"}, {returnedTop, "top-return"}, {cachedList, "list-cached"}, {cachedTop, "top-cached"}, {initialAd, "ad-initial"}, {returnedAd, "ad-return"}, {bbs, "bbs-bll"}, {ad, "ad-bll"}, {totalOwner, "total-cache"}, {bbsOwner, "bbs-cache"}, {totalWrapper, "total-cache"}, {bbsWrapper, "bbs-cache"}} {
			if value == entry.Value {
				return entry.Name
			}
		}
		t.Fatalf("unidentified showclass reference %T", value)
		return ""
	}
	arg := func(value any) bookClassOriginalValue {
		if wapNullModelReference(value) {
			return bookClassOriginalValue{Kind: "text"}
		}
		switch v := value.(type) {
		case legacy.Text:
			return bookClassOriginalValue{Kind: "text", Text: v}
		case int64:
			n := strconv.FormatInt(v, 10)
			return bookClassOriginalValue{Kind: "number", Number: &n}
		case int32:
			n := strconv.FormatInt(int64(v), 10)
			return bookClassOriginalValue{Kind: "number", Number: &n}
		case int:
			n := strconv.Itoa(v)
			return bookClassOriginalValue{Kind: "number", Number: &n}
		case uint16:
			n := strconv.FormatUint(uint64(v), 10)
			return bookClassOriginalValue{Kind: "number", Number: &n}
		case bool:
			return bookClassOriginalValue{Kind: "boolean", Boolean: &v}
		default:
			id := identity(v)
			return bookClassOriginalValue{Kind: "reference", Identity: &id}
		}
	}
	totalEntries := map[string]bookClassOriginalTotalEntry{}
	type bbsEntry struct {
		Key   legacy.Text
		Value *WAPBBSList
	}
	bbsEntries := map[string]bbsEntry{}
	suffix := bookRenderOriginalConcat(x.Site, x.Column)
	if x.TotalProfile > 0 && x.TotalProfile != 3 {
		key := bookRenderOriginalConcat(text("bbsTotal"), suffix)
		if x.TotalProfile == 2 {
			key = text("unrelated-total-key")
		}
		totalEntries[bookClassOriginalKey(key)] = bookClassOriginalTotalEntry{key, x.CachedTotal}
	}
	if x.BBSProfile != 4 && x.TopProfile != 4 {
		if x.BBSProfile > 0 {
			key := bookRenderOriginalConcat(text("bbs"), suffix, text(x.CachePage))
			if x.BBSProfile == 3 {
				key = text("unrelated-list-key")
			}
			value := cachedList
			if x.BBSProfile == 2 {
				value = nil
			}
			bbsEntries[bookClassOriginalKey(key)] = bbsEntry{key, value}
		}
		if x.TopProfile > 0 {
			key := bookRenderOriginalConcat(text("bbsTop"), suffix)
			if x.TopProfile == 3 {
				key = text("unrelated-top-key")
			}
			value := cachedTop
			if x.TopProfile == 2 {
				value = nil
			}
			bbsEntries[bookClassOriginalKey(key)] = bbsEntry{key, value}
		}
	}
	var events []*WAPBookListEvent
	exceptions := map[*WAPBookListEvent]*string{}
	outValues := map[*WAPBookListEvent]bookClassOriginalValue{}
	cacheResults := []bookClassOriginalCacheResult{}
	stypeReads, totalReads, pageReads, openReads := 0, 0, 0, 0
	if x.TotalProfile != 3 {
		totalWrapper = &WAPBookListTotalCache{Owner: totalOwner, Get: func(key legacy.Text, out *legacy.Text) error {
			entry, found := totalEntries[bookClassOriginalKey(key)]
			*out = nil
			if found {
				*out = entry.Value
			}
			value := arg(*out)
			outValues[events[len(events)-1]] = value
			cacheResults = append(cacheResults, bookClassOriginalCacheResult{"cache-total-get", append(legacy.Text{}, key...), found, value})
			return nil
		}, Add: func(key, value legacy.Text) error {
			encoded := bookClassOriginalKey(key)
			if _, exists := totalEntries[encoded]; exists {
				return errBookClassOriginalDuplicate
			}
			totalEntries[encoded] = bookClassOriginalTotalEntry{append(legacy.Text{}, key...), value}
			return nil
		}}
	}
	if x.BBSProfile != 4 && x.TopProfile != 4 {
		bbsWrapper = &WAPBookListCache{Owner: bbsOwner, Get: func(key legacy.Text, out **WAPBBSList) error {
			entry, found := bbsEntries[bookClassOriginalKey(key)]
			*out = nil
			if found {
				*out = entry.Value
			}
			value := arg(*out)
			outValues[events[len(events)-1]] = value
			cacheResults = append(cacheResults, bookClassOriginalCacheResult{"cache-bbs-get", append(legacy.Text{}, key...), found, value})
			return nil
		}, Add: func(key legacy.Text, value *WAPBBSList) error {
			encoded := bookClassOriginalKey(key)
			if _, exists := bbsEntries[encoded]; exists {
				return errBookClassOriginalDuplicate
			}
			bbsEntries[encoded] = bbsEntry{append(legacy.Text{}, key...), value}
			return nil
		}}
	}
	read := func(values []legacy.Text, counter *int) legacy.Text {
		n := *counter
		*counter++
		if n >= len(values) {
			n = len(values) - 1
		}
		return values[n]
	}
	common := WAPBookListNewSteps{
		Model: WAPBodyUserSteps{UserNumber: func(model any, property string) (int64, error) {
			if property != "MaxPerPage_Default" {
				t.Fatalf("unexpected real site property %s", property)
			}
			return model.(*WAPUserModel).MaxPerPageDefault, nil
		}},
		ClassText: func(model *WAPClassModel, property string) (legacy.Text, error) {
			switch property {
			case "classname":
				return model.Name, nil
			case "smallimg":
				return model.SmallImg, nil
			default:
				t.Fatalf("unexpected real class property %s", property)
				return nil, nil
			}
		},
		RequestValue: func(name legacy.Text) (legacy.Text, error) {
			switch name.String() {
			case "stype":
				return read(x.SType, &stypeReads), nil
			case "getTotal":
				return read(x.GetTotal, &totalReads), nil
			case "page":
				return read(x.Page, &pageReads), nil
			default:
				t.Fatalf("unexpected request %s", name.String())
				return nil, nil
			}
		},
		NewBBS: func(legacy.Text) (any, error) { return bbs, nil }, Count: func(any, legacy.Text) (int32, error) { return x.Count, nil },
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
		NewAd: func(legacy.Text) (any, error) { return ad, nil }, AdModel: func(any, legacy.Text) (*WAPAdShowModel, error) { return returnedAd, nil }, Query: func() (legacy.Text, error) { return x.Query, nil }, Visit: func(legacy.Text) error { return nil },
		ExceptionString: func(err error) (legacy.Text, error) {
			exceptions[events[len(events)-1]] = bookClassOriginalError(err)
			if x.ExceptionProfile == 2 {
				return nil, errBookNewOriginalProbe
			}
			if x.ExceptionProfile == 1 {
				return nil, nil
			}
			return text("caught:" + *bookClassOriginalError(err)), nil
		},
		Observe: func(event *WAPBookListEvent) error {
			events = append(events, event)
			if len(events) == x.MutateAt {
				switch x.MutateField {
				case "total":
					s.Total = number(x.MutateNumber)
				case "CurrentPage":
					s.CurrentPage = number(x.MutateNumber)
				case "a":
					s.InstanceName = x.MutateText
				case "classVo":
					s.Class = nil
				case "listVo":
					s.List = nil
				case "listVoTop":
					s.ListTop = nil
				default:
					t.Fatalf("unknown mutation %s", x.MutateField)
				}
			}
			if len(events) == x.FailAt {
				return errBookNewOriginalProbe
			}
			return nil
		},
	}
	p := WAPBookListClassSteps{Common: common,
		ClassNumber: func(model *WAPClassModel, property string) (int64, error) {
			if property != "ismodel" {
				t.Fatalf("unexpected class number property %s", property)
			}
			return model.IsModel, nil
		},
		ShowTip: func(legacy.Text, legacy.Text) error { return nil }, Numeric: func(legacy.Text) (bool, error) { return x.Numeric, nil },
		SmallTypeName: func(legacy.Text, legacy.Text) (legacy.Text, error) { return x.SmallTypeResult, nil }, ArrayPart: func(legacy.Text, uint16, int) (legacy.Text, error) { return x.ArrayResult, nil },
		CheckFunction: func(legacy.Text, int64) error { return nil }, OpenCache: func() (legacy.Text, error) { return read(x.OpenCache, &openReads), nil },
		TotalCache: func() (*WAPBookListTotalCache, error) { return totalWrapper, nil }, BBSCache: func() (*WAPBookListCache, error) { return bbsWrapper, nil }, GetTop: func(any, legacy.Text) (*WAPBBSList, error) { return returnedTop, nil },
	}
	err := ShowWAPBookListClass(s, p)
	if !reflect.DeepEqual(bookClassOriginalError(err), c.Exception) {
		t.Fatalf("exception mismatch: got %v want %v", bookClassOriginalError(err), c.Exception)
	}
	actualEvents := make([]bookClassOriginalEvent, len(events))
	for i, event := range events {
		e := bookClassOriginalEvent{Stage: &event.Stage, Completed: event.Completed, Exception: exceptions[event]}
		if event.Name != "" {
			name := event.Name
			e.Name = &name
		}
		if event.Stage != "exception-text" && len(event.Args) > 0 {
			e.Args = make([]bookClassOriginalValue, len(event.Args))
			for n, value := range event.Args {
				e.Args[n] = arg(value)
			}
		}
		if out, ok := outValues[event]; ok {
			e.OutValue = &out
		}
		void := event.Stage == "tip" || event.Stage == "func-check" || event.Stage == "cache-total-add" || event.Stage == "cache-bbs-add" || event.Stage == "visit"
		if event.Completed && !void {
			value := arg(event.Value)
			e.Text, e.Number, e.Identity, e.Boolean = value.Text, value.Number, value.Identity, value.Boolean
		}
		actualEvents[i] = e
		if i < len(c.Events) && !reflect.DeepEqual(e, c.Events[i]) {
			got, _ := json.Marshal(e)
			want, _ := json.Marshal(c.Events[i])
			t.Fatalf("first original showclass mismatch event %d: got %s want %s", i+1, got, want)
		}
	}
	if len(actualEvents) != len(c.Events) {
		t.Fatalf("original event count differs: %d != %d", len(actualEvents), len(c.Events))
	}
	state := bookClassOriginalState{Fields: map[string]bookClassOriginalValue{}, Objects: map[string]json.RawMessage{}}
	for name, value := range map[string]any{"siteid": s.SiteID, "classid": s.ClassID, "sid": s.SID, "http_start": s.HTTPStart, "ver": s.Ver, "lang": s.Lang, "classVo": s.Class, "siteVo": s.Site, "a": s.InstanceName, "action": s.Action, "linkURL": s.LinkURL, "linkTOP": s.LinkTOP, "condition": s.Condition, "stype": s.SType, "stypename": s.STypeName, "ERROR": s.ERROR, "stypelink": s.STypeLink, "type": s.Type, "key": s.Key, "downLink": s.DownLink, "listVo": s.List, "listVoTop": s.ListTop, "strhtml": s.HTML, "adVo": s.Ad, "kk": s.KK, "index": s.Index, "total": s.Total, "pageSize": s.PageSize, "CurrentPage": s.CurrentPage} {
		state.Fields[name] = arg(value)
	}
	for _, value := range []any{class, site, &html, initialList, initialTop, returnedList, returnedTop, cachedList, cachedTop, initialAd, returnedAd} {
		if !wapNullModelReference(value) {
			state.Objects[identity(value)] = bookPageOriginalJSON(t, bookRenderOriginalValue(t, value))
		}
	}
	if totalWrapper != nil {
		state.TotalCache = []bookClassOriginalTotalEntry{}
		for _, entry := range totalEntries {
			state.TotalCache = append(state.TotalCache, entry)
		}
		sort.Slice(state.TotalCache, func(i, j int) bool { return bookClassOriginalLess(state.TotalCache[i].Key, state.TotalCache[j].Key) })
	}
	if bbsWrapper != nil {
		state.BBSCache = []bookClassOriginalBBSEntry{}
		for _, entry := range bbsEntries {
			state.BBSCache = append(state.BBSCache, bookClassOriginalBBSEntry{entry.Key, arg(entry.Value)})
		}
		sort.Slice(state.BBSCache, func(i, j int) bool { return bookClassOriginalLess(state.BBSCache[i].Key, state.BBSCache[j].Key) })
	}
	bookRenderOriginalEqual(t, "showclass full model/derived/cache final state", state, c.State)
	bookRenderOriginalEqual(t, "showclass real cache ignored bool/out facts", cacheResults, c.CacheResults)
	if stypeReads != c.STypeReads || totalReads != c.TotalReads || pageReads != c.PageReads || openReads != c.OpenReads {
		t.Fatalf("request/cache reads differ: got %d/%d/%d/%d want %d/%d/%d/%d", stypeReads, totalReads, pageReads, openReads, c.STypeReads, c.TotalReads, c.PageReads, c.OpenReads)
	}
}
