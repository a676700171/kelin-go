package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"sort"
	"strconv"
	"sync"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type bookPageOriginalField struct {
	Owner, Name, Type string
	Value             json.RawMessage
}

type bookPageOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   []bookPageOriginalField
}

type bookPageOriginalCase struct {
	Column, Path, Action, Image, User, Level legacy.Text
	ManagerMode                              string      `json:"manager_mode"`
	DispatchSType                            legacy.Text `json:"dispatch_stype"`
	ClassNull                                bool        `json:"class_null"`
	UserNull                                 bool        `json:"user_null"`
	Failure                                  string
	Error                                    wapPaginationOriginalError
	Events                                   []bookPageOriginalEvent
	State                                    []bookPageOriginalField
	SameClassReference                       bool `json:"same_class_reference"`
}

type bookPageOriginalConstructor struct {
	ConfigMode  string      `json:"config_mode"`
	ConfigValue legacy.Text `json:"config_value"`
	Failure     string
	Error       wapPaginationOriginalError
	Events      []bookPageOriginalEvent
	State       []bookPageOriginalField
}

type bookPageOriginalFixture struct {
	Version       int
	WebsiteSHA256 string `json:"website_sha256"`
	ClassSHA256   string `json:"class_sha256"`
	Constructors  []bookPageOriginalConstructor
	Cases         []bookPageOriginalCase
}

var bookPageOriginalOnce sync.Once
var bookPageOriginalData bookPageOriginalFixture
var bookPageOriginalLoadError error

func loadBookPageOriginal(t *testing.T) *bookPageOriginalFixture {
	t.Helper()
	bookPageOriginalOnce.Do(func() {
		file, err := os.Open("testdata/csharp_wap_bbs_page_load.json.gz")
		if err != nil {
			bookPageOriginalLoadError = err
			return
		}
		defer file.Close()
		reader, err := gzip.NewReader(file)
		if err != nil {
			bookPageOriginalLoadError = err
			return
		}
		defer reader.Close()
		hash := sha256.New()
		stream := io.TeeReader(reader, hash)
		if err := json.NewDecoder(stream).Decode(&bookPageOriginalData); err != nil {
			bookPageOriginalLoadError = err
			return
		}
		if _, err := io.Copy(io.Discard, stream); err != nil {
			bookPageOriginalLoadError = err
			return
		}
		if fmt.Sprintf("%X", hash.Sum(nil)) != "B38B83CCFA1910E69D61AD951A66DA39EB2D29BD946FE21C6BF843302A987B79" {
			bookPageOriginalLoadError = fmt.Errorf("complete uncompressed Book_List evidence hash changed")
		}
	})
	if bookPageOriginalLoadError != nil {
		t.Fatal(bookPageOriginalLoadError)
	}
	f := &bookPageOriginalData
	if f.Version != 1 || f.WebsiteSHA256 != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || f.ClassSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(f.Constructors) != 15 || len(f.Cases) != 787 {
		t.Fatal("original Book_List dispatcher fixture identity/count differs")
	}
	return f
}

func bookPageOriginalJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func bookPageOriginalValue(t *testing.T, value any) any {
	t.Helper()
	if wapNullModelReference(value) {
		return nil
	}
	switch v := value.(type) {
	case legacy.Text:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case legacy.Decimal:
		return v.String()
	case time.Time:
		date, err := legacy.CLRBusinessDateTime(v, 0)
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(date.Ticks, 10)
	case *legacy.Text:
		return struct {
			Text     legacy.Text `json:"text"`
			Length   int         `json:"length"`
			Capacity int         `json:"capacity"`
		}{*v, len(*v), cap(*v)}
	case *WAPUserModel, *WAPClassModel, *WAPAdShowModel:
		return bookPageOriginalProperties(t, v)
	default:
		t.Fatalf("unmapped original snapshot type %T", value)
		return nil
	}
}

func bookPageOriginalProperties(t *testing.T, model any) any {
	t.Helper()
	type property struct {
		Name  string `json:"name"`
		Type  string `json:"type"`
		Value any    `json:"value"`
	}
	v := reflect.ValueOf(model).Elem()
	properties := []property{}
	adNames := map[string]string{"ID": "id", "SiteID": "siteid", "SysType": "systype", "SecondShowTop": "secondShowTop", "SecondShowDown": "secondShowDown", "ThreeShowTop": "threeShowTop", "ThreeShowDown": "threeShowDown", "HangBiaoShi": "HangBiaoShi", "MakerID": "makerid"}
	for n := 0; n < v.NumField(); n++ {
		field := v.Type().Field(n)
		name := field.Tag.Get("legacy")
		if _, ok := model.(*WAPAdShowModel); ok {
			name = adNames[field.Name]
		}
		if name == "" {
			t.Fatalf("model field %s lacks original property mapping", field.Name)
		}
		value := v.Field(n).Interface()
		if user, ok := model.(*WAPUserModel); ok {
			var err error
			value, err = user.Get(name)
			if err != nil {
				t.Fatal(err)
			}
		}
		kind := ""
		switch value.(type) {
		case legacy.Text:
			kind = "System.String"
		case int64:
			kind = "System.Int64"
		case legacy.Decimal:
			kind = "System.Decimal"
		case time.Time:
			kind = "System.DateTime"
		default:
			t.Fatalf("unmapped model property CLR type %T", value)
		}
		properties = append(properties, property{name, kind, bookPageOriginalValue(t, value)})
	}
	sort.Slice(properties, func(i, j int) bool { return properties[i].Name < properties[j].Name })
	return properties
}

func bookPageOriginalSnapshot(t *testing.T, s *WAPBookListState, schema []bookPageOriginalField) []bookPageOriginalField {
	t.Helper()
	base := s.WAPLoadBodyState
	if base == nil {
		base = &WAPLoadBodyState{SIDReadState: &SIDReadState{}}
	}
	if base.SIDReadState == nil {
		copyBase := *base
		copyBase.SIDReadState = &SIDReadState{}
		base = &copyBase
	}
	derived := map[string]any{
		"a": s.InstanceName, "action": s.Action, "linkURL": s.LinkURL, "linkTOP": s.LinkTOP,
		"condition": s.Condition, "stype": s.SType, "stypename": s.STypeName, "ERROR": s.ERROR,
		"stypelink": s.STypeLink, "type": s.Type, "key": s.Key, "downLink": s.DownLink,
		"listVo": s.List, "listVoTop": s.ListTop, "strhtml": s.HTML, "adVo": s.Ad,
		"kk": s.KK, "index": s.Index, "total": s.Total, "pageSize": s.PageSize, "CurrentPage": s.CurrentPage,
	}
	inherited := map[string]any{
		"IP": base.IP, "UA": base.UA, "MainBll": base.BLL, "TJ": base.TJ, "classVo": base.Class,
		"classid": base.ClassID, "cs": base.CS, "e": base.VersionValues, "fid": base.FID,
		"http_start": base.HTTPStart, "lang": base.Lang, "myCss": base.CSS, "myua": base.MyUA,
		"nickname": base.Nickname, "r": base.R, "sessionid": base.SessionID, "sid": base.SID,
		"sid1": base.SID1, "sid1Session": base.SID1Session,
		"sid2": base.SID2, "sidtemp": base.SIDTemp, "siteVo": base.Site, "siteid": base.SiteID,
		"userVo": base.User, "userid": base.UserID, "ver": base.Ver, "width": base.Width, "wmlVo": base.WML,
		// These original instance deployment literals are never accessed by Page_Load.
		"KL_ISREG": nil, "KL_SITEID": nil, "KL_VERSION": nil,
	}
	result := make([]bookPageOriginalField, 0, len(schema))
	for _, f := range schema {
		values := inherited
		if f.Owner == "KeLin.WebSite.bbs.Book_List" {
			values = derived
		}
		value, ok := values[f.Name]
		if !ok {
			t.Fatalf("original page field not mapped: %s::%s", f.Owner, f.Name)
		}
		if reflect.ValueOf(value).IsValid() && reflect.ValueOf(value).Kind() == reflect.Slice && reflect.ValueOf(value).IsNil() {
			value = nil
		}
		f.Value = bookPageOriginalJSON(t, bookPageOriginalValue(t, value))
		result = append(result, f)
	}
	return result
}

func bookPageOriginalCompare(t *testing.T, got, want any) {
	t.Helper()
	decode := func(value any) any {
		var decoded any
		if err := json.Unmarshal(bookPageOriginalJSON(t, value), &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	if !reflect.DeepEqual(decode(got), decode(want)) {
		t.Errorf("original complete page snapshot/events mismatch\ngot: %s\nwant: %s", bookPageOriginalJSON(t, got), bookPageOriginalJSON(t, want))
	}
}

func bookPageOriginalSeed(t *testing.T, c bookPageOriginalCase) (*WAPBookListState, *WAPClassModel) {
	t.Helper()
	s, err := NewWAPBookListState(func() (legacy.Text, error) { return legacy.TextFromString("instance-A"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.WAPLoadBodyState = &WAPLoadBodyState{SIDReadState: &SIDReadState{SiteID: legacy.TextFromString("1000"), UserID: c.User}, ClassID: c.Column}
	class := NewWAPClassModel()
	class.ClassID, class.ParentID = 7, 19
	class.Name, class.TypePath, class.SmallImg = legacy.TextFromString("column-name"), c.Path, c.Image
	class.Introduce, class.DownTip = legacy.TextFromString("intro-seed"), legacy.TextFromString("down-seed")
	if !c.ClassNull {
		s.Class = class
	}
	if !c.UserNull {
		user := NewWAPUserModel()
		user.ManagerLevel = c.Level
		s.User = user
	}
	return s, class
}

func TestWAPBookListPageOriginalDispatcher(t *testing.T) {
	f := loadBookPageOriginal(t)
	culture := testRuntimeWAPCulture(t)
	for index, want := range f.Cases {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			s, originalClass := bookPageOriginalSeed(t, want)
			events := []bookPageOriginalEvent{}
			event := func(stage string, details any) error {
				events = append(events, bookPageOriginalEvent{stage, bookPageOriginalJSON(t, details), bookPageOriginalSnapshot(t, s, want.State)})
				if want.Failure == stage {
					return &adShowOriginalPageBoundaryError{}
				}
				return nil
			}
			p := WAPBookListPageSteps{New: WAPBookListNewSteps{RequestValue: func(name legacy.Text) (legacy.Text, error) {
				return want.Action, event("request", map[string]any{"name": name, "result": want.Action})
			}}}
			p.Lower = func(value legacy.Text) (legacy.Text, error) {
				if err := event("lower", map[string]any{"value": value}); err != nil {
					return nil, err
				}
				result, err := legacy.CLRLowerZhCN(value)
				if err != nil {
					return nil, err
				}
				return result, event("lower-completed", map[string]any{"result": result})
			}
			p.IsManager = func(allowed, admin legacy.Text) (bool, error) {
				if err := event("manager", map[string]any{"allowed": allowed, "admin": admin, "mode": want.ManagerMode}); err != nil {
					return false, err
				}
				if want.ManagerMode == "throw" {
					return false, &adShowOriginalPageBoundaryError{}
				}
				result := want.ManagerMode == "true"
				if want.ManagerMode == "actual" {
					var err error
					result, err = IsWAPCheckManagerLevel(allowed, admin, WAPInputManagerFromState(s.WAPLoadBodyState, WAPInputManagerSteps{IndexOf: culture.IndexOf}))
					if err != nil {
						return false, err
					}
				}
				return result, event("manager-completed", map[string]any{"result": result})
			}
			p.ShowTip = func(message, url legacy.Text) error {
				return event("tip", map[string]any{"message": message, "url": url})
			}
			p.ArrayPart = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
				if err := event("array", map[string]any{"value": value, "delimiter": int(delimiter), "index": index}); err != nil {
					return nil, err
				}
				result := BasePageArrayPart(value, delimiter, index)
				return result, event("array-completed", map[string]any{"index": index, "result": result})
			}
			dispatch := func(name string) func(*WAPBookListState) error {
				return func(current *WAPBookListState) error {
					if current != s {
						t.Fatal("dispatch received a copied page frame")
					}
					if err := event(name, map[string]any{"stype": want.DispatchSType}); err != nil {
						return err
					}
					s.SType = want.DispatchSType
					return nil
				}
			}
			p.NewAction, p.Hot, p.Class, p.Good, p.Search = dispatch("shownew"), dispatch("showhot"), dispatch("showclass"), dispatch("showgood"), dispatch("showsearch")
			err := LoadWAPBookListPage(s, p)
			expected := make([]bookPageOriginalEvent, 0, len(want.Events))
			for _, e := range want.Events {
				// Replacing callvirt with an observer static call records nil before
				// its dereference; the actual original callvirt never enters Lower.
				if e.Stage == "lower" && want.Path == nil && !want.ClassNull {
					continue
				}
				expected = append(expected, e)
			}
			bookPageOriginalCompare(t, wapPaginationErrorSnapshot(err), want.Error)
			bookPageOriginalCompare(t, events, expected)
			bookPageOriginalCompare(t, bookPageOriginalSnapshot(t, s, want.State), want.State)
			if (s.Class == originalClass) != want.SameClassReference {
				t.Error("original class object identity differs")
			}
		})
	}
}

type adShowOriginalPageBoundaryError struct{}

func (*adShowOriginalPageBoundaryError) Error() string {
	return "synthetic Book_List page boundary failure"
}
func (*adShowOriginalPageBoundaryError) CLRType() string { return "System.InvalidOperationException" }

func TestWAPIsCheckManagerLevelOriginalLeaf(t *testing.T) {
	f := loadBookPageOriginal(t)
	culture := testRuntimeWAPCulture(t)
	count := 0
	for index, c := range f.Cases {
		if c.ManagerMode != "actual" {
			continue
		}
		count++
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			s, _ := bookPageOriginalSeed(t, c)
			got, err := IsWAPCheckManagerLevel(legacy.TextFromString("|00|01|"), legacy.Text{}, WAPInputManagerFromState(s.WAPLoadBodyState, WAPInputManagerSteps{IndexOf: culture.IndexOf}))
			bookPageOriginalCompare(t, wapPaginationErrorSnapshot(err), c.Error)
			for _, e := range c.Events {
				if e.Stage == "manager-completed" {
					bookPageOriginalCompare(t, map[string]any{"result": got}, e.Details)
				}
			}
		})
	}
	if count != 64 {
		t.Fatalf("original isolated manager leaf vectors = %d, want 64", count)
	}
}

func TestWAPBookListConstructorOriginalRetainedIL(t *testing.T) {
	f := loadBookPageOriginal(t)
	seenPage, seenHTML, seenAd := map[*WAPBookListState]bool{}, map[*legacy.Text]bool{}, map[*WAPAdShowModel]bool{}
	for index, want := range f.Constructors {
		t.Run(strconv.Itoa(index), func(t *testing.T) {
			events := []bookPageOriginalEvent{}
			var active *WAPBookListState
			event := func(stage string, details any) error {
				events = append(events, bookPageOriginalEvent{stage, bookPageOriginalJSON(t, details), bookPageOriginalSnapshot(t, active, want.State)})
				if want.Failure == stage {
					return &adShowOriginalPageBoundaryError{}
				}
				return nil
			}
			configCalls := 0
			hooks := &wapBookListConstructorHooks{
				BeforeConfig: func(s *WAPBookListState) error {
					active = s
					return event("config", map[string]any{"name": legacy.TextFromString("InstanceName"), "mode": want.ConfigMode})
				},
				Store: func(s *WAPBookListState, name string, value any) error {
					if s != active {
						t.Fatal("constructor Store received a different frame")
					}
					return event("ctor-store", map[string]any{"field": name, "value": bookPageOriginalValue(t, value)})
				},
				Base: func(s *WAPBookListState) (*WAPLoadBodyState, error) {
					if s != active {
						t.Fatal("constructor Base received a different frame")
					}
					if err := event("base-constructor", map[string]any{"page_null": s == nil}); err != nil {
						return nil, err
					}
					return s.WAPLoadBodyState, nil
				},
			}
			s, err := newWAPBookListState(func() (legacy.Text, error) {
				configCalls++
				if want.ConfigMode == "throw" {
					return nil, &adShowOriginalPageBoundaryError{}
				}
				if want.ConfigMode == "null" {
					return nil, nil
				}
				return want.ConfigValue, nil
			}, hooks)
			if s == nil || s != active {
				t.Fatal("constructor did not preserve its actual partial object")
			}
			if configCalls != 1 && !(want.Failure == "config" && configCalls == 0) {
				t.Errorf("original Config boundary calls = %d", configCalls)
			}
			bookPageOriginalCompare(t, wapPaginationErrorSnapshot(err), want.Error)
			bookPageOriginalCompare(t, events, want.Events)
			bookPageOriginalCompare(t, bookPageOriginalSnapshot(t, s, want.State), want.State)
			if err == nil {
				if seenPage[s] || seenHTML[s.HTML] || seenAd[s.Ad] {
					t.Error("successful constructors reused page/builder/model objects")
				}
				seenPage[s], seenHTML[s.HTML], seenAd[s.Ad] = true, true, true
			}
		})
	}
	if len(seenPage) != 8 || len(seenHTML) != 8 || len(seenAd) != 8 {
		t.Errorf("independent successful constructor objects = %d/%d/%d, want 8 each", len(seenPage), len(seenHTML), len(seenAd))
	}
	public, err := NewWAPBookListState(func() (legacy.Text, error) { return nil, &adShowOriginalPageBoundaryError{} })
	if public != nil || err == nil {
		t.Error("public failed constructor exposed the partially initialized object")
	}
}
