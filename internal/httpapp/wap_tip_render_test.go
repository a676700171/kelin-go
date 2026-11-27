package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const wapTipRenderFixtureSHA256 = "08C78078F3D17575F4B8E3DD04A1F87CE33152B58C405763139F6A4DA59A6B70"

type wapTipSnapshot struct {
	Text                          map[string]legacy.Text `json:"text"`
	Numbers                       map[string]int64       `json:"numbers"`
	SiteSame, UserSame, ClassSame bool
	SiteNull, UserNull, ClassNull bool
}

// Explicit tags preserve the original underscored snapshot property names.
func (s *wapTipSnapshot) UnmarshalJSON(raw []byte) error {
	var v struct {
		Text      map[string]legacy.Text `json:"text"`
		Numbers   map[string]int64       `json:"numbers"`
		SiteSame  bool                   `json:"site_same"`
		UserSame  bool                   `json:"user_same"`
		ClassSame bool                   `json:"class_same"`
		SiteNull  bool                   `json:"site_null"`
		UserNull  bool                   `json:"user_null"`
		ClassNull bool                   `json:"class_null"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	*s = wapTipSnapshot{v.Text, v.Numbers, v.SiteSame, v.UserSame, v.ClassSame, v.SiteNull, v.UserNull, v.ClassNull}
	return nil
}

type wapTipRenderCall struct {
	Name, Key, Column string
	Text, CS          legacy.Text
	Site              json.RawMessage
	Context           json.RawMessage
	Index             int
	Bootstrap         bool
}

type wapTipRenderCase struct {
	Ver, Lang, Message, Back, Open, Global legacy.Text
	ErrorConfig                            legacy.Text `json:"error_config"`
	Failure, Result                        string
	Exception                              *string
	Reuse                                  bool
	EndReturns                             bool `json:"end_returns"`
	Profile                                int
	TemplateProfile                        int `json:"template_profile"`
	Before, After                          *wapTipSnapshot
	WMLSame                                bool `json:"wml_same"`
	Events, Stages                         []string
	Clocks, Randoms                        int
	Calls                                  []wapTipRenderCall
	NicknameAfter                          legacy.Text `json:"nickname_after"`
}

type wapTipErrorCase struct {
	Value, Config, Result legacy.Text
	Fail                  bool
	Exception             *string
	Events                []string
	Calls                 []wapTipRenderCall
}

func loadWAPTipRenderFixture(t *testing.T) ([]wapTipRenderCase, []wapTipErrorCase) {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_wap_tip_render.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != wapTipRenderFixtureSHA256 {
		t.Fatal("original composed ShowTip evidence missing or changed", err)
	}
	var f struct {
		Assembly, Page, UBB, WWW string
		ClassHash                string `json:"assembly_sha256"`
		PageHash                 string `json:"page_sha256"`
		UBBHash                  string `json:"ubb_sha256"`
		WWWHash                  string `json:"www_sha256"`
		TipInstructions          int    `json:"tip_instructions"`
		TipHandlers              int    `json:"tip_handlers"`
		ListInstructions         int    `json:"list_instructions"`
		ListHandlers             int    `json:"list_handlers"`
		Cases                    []wapTipRenderCase
		ErrorCases               []wapTipErrorCase `json:"error_cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil || len(f.Cases) != 654 || len(f.ErrorCases) != 120 || f.TipInstructions != 783 || f.TipHandlers != 1 || f.ListInstructions != 506 || f.ListHandlers != 0 ||
		f.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || f.PageHash != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		f.UBBHash != "FE9FB1A16493722938588BFFECF24F00A95E1010363E89CB8D740A021235FDDD" || f.WWWHash != "8C5700A731FBE72B7C82BEFD566988D209CE93DC4C5D690964B2826727E409C9" {
		t.Fatal("incomplete original composed ShowTip evidence", err)
	}
	return f.Cases, f.ErrorCases
}

func tipNullModel(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

func snapshotWAPTip(s *auth.WAPLoadBodyState) *wapTipSnapshot {
	if s.WML == nil {
		return nil
	}
	w := s.WML
	same := func(a, b any) bool { return tipNullModel(a) && tipNullModel(b) || a == b }
	result := &wapTipSnapshot{Text: map[string]legacy.Text{}, Numbers: map[string]int64{}, SiteSame: same(w.Site, s.Site), UserSame: same(w.User, s.User), ClassSame: same(w.Class, s.Class), SiteNull: tipNullModel(w.Site), UserNull: tipNullModel(w.User), ClassNull: tipNullModel(w.Class)}
	v := reflect.ValueOf(w).Elem()
	for i := 0; i < v.NumField(); i++ {
		field, name := v.Field(i), v.Type().Field(i).Tag.Get("legacy")
		if field.Type() == reflect.TypeOf(legacy.Text{}) {
			result.Text[name] = field.Interface().(legacy.Text)
		} else if field.Kind() == reflect.Int64 {
			result.Numbers[name] = field.Int()
		}
	}
	return result
}

func tipCLRType(err error) *string {
	if err == nil {
		return nil
	}
	name := "unclassified:" + err.Error()
	var clr interface{ CLRType() string }
	if errors.As(err, &clr) {
		name = clr.CLRType()
	}
	switch {
	case errors.Is(err, legacy.ErrCLRNullString), errors.Is(err, auth.ErrWAPMessageModel), errors.Is(err, auth.ErrWAPWebTemplateNull):
		name = "System.NullReferenceException"
	case errors.Is(err, auth.ErrWAPMessageRange):
		name = "System.ArgumentOutOfRangeException"
	case errors.Is(err, auth.ErrWAPCultureValueNull), errors.Is(err, auth.ErrWAPWebTemplateArgumentNull):
		name = "System.ArgumentNullException"
	case errors.Is(err, legacy.ErrCLRFormat):
		name = "System.FormatException"
	case errors.Is(err, legacy.ErrCLROverflow):
		name = "System.OverflowException"
	}
	return &name
}

func tipSnapshotDifference(got, want *wapTipSnapshot) string {
	if got == nil || want == nil {
		return fmt.Sprintf("WML nil got=%v want=%v", got == nil, want == nil)
	}
	keys := make([]string, 0, len(want.Text))
	for name := range want.Text {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		if !reflect.DeepEqual(got.Text[name], want.Text[name]) {
			return fmt.Sprintf("text.%s got=%v want=%v", name, got.Text[name], want.Text[name])
		}
	}
	for _, name := range []string{"expR", "id", "money"} {
		if got.Numbers[name] != want.Numbers[name] {
			return fmt.Sprintf("numbers.%s got=%d want=%d", name, got.Numbers[name], want.Numbers[name])
		}
	}
	return fmt.Sprintf("refs got=[%v %v %v %v %v %v] want=[%v %v %v %v %v %v]", got.SiteSame, got.UserSame, got.ClassSame, got.SiteNull, got.UserNull, got.ClassNull, want.SiteSame, want.UserSame, want.ClassSame, want.SiteNull, want.UserNull, want.ClassNull)
}

func tipSequenceDifference(got, want []string) string {
	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			return fmt.Sprintf("index=%d got=%q want=%q (length %d/%d)", i, got[i], want[i], len(got), len(want))
		}
	}
	return fmt.Sprintf("length got=%d want=%d", len(got), len(want))
}

type wapTipRenderPanic struct{ err error }

func guardWAPTipRender(run func() (legacy.Text, error)) (value legacy.Text, err error) {
	defer func() {
		if p := recover(); p != nil {
			if signal, ok := p.(wapTipRenderPanic); ok {
				value, err = nil, signal.err
			} else {
				panic(p)
			}
		}
	}()
	return run()
}

type wapTipResponse struct {
	write func(legacy.Text, string) error
	end   func() error
}

func (r wapTipResponse) WriteObject(value *auth.WAPTextBuffer) error {
	if value == nil {
		return r.write(nil, "object")
	}
	return r.write(value.Text, "object")
}
func (r wapTipResponse) WriteString(value legacy.Text) error { return r.write(value, "string") }
func (r wapTipResponse) End() error                          { return r.end() }

func tipTemplateModel(profile int) *auth.WAPWebTemplateModel {
	if profile == 0 {
		return nil
	}
	m := auth.NewWAPWebTemplateModel()
	v := reflect.ValueOf(m).Elem()
	for i := 0; i < v.NumField(); i++ {
		field, name := v.Field(i), v.Type().Field(i).Tag.Get("legacy")
		if field.Type() != reflect.TypeOf(legacy.Text{}) || !strings.HasPrefix(name, "html") && !strings.HasPrefix(name, "config") {
			continue
		}
		value := legacy.TextFromString("[view]|[classname]|[view]")
		if strings.HasPrefix(name, "config") {
			value = legacy.TextFromString("<html><head>template-" + name[len("config"):] + "</head><body>")
			if profile == 5 {
				value = nil
			} else if profile == 6 {
				value = legacy.Text{}
			}
		} else {
			switch profile {
			case 1:
				value = legacy.Text{}
			case 3:
				value = legacy.TextFromString("<P>&nbsp;</P>")
			case 4:
				value = nil
			case 7:
				value = append(legacy.TextFromString("x"), append(legacy.Text{0xd800}, legacy.TextFromString("[view][classname]</bo\u00addy>")...)...)
			}
		}
		field.Set(reflect.ValueOf(value))
	}
	return m
}

func TestWAPTipErrorToStringOriginalLeaf(t *testing.T) {
	_, cases := loadWAPTipRenderFixture(t)
	for n, c := range cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			events, calls := []string{}, []wapTipRenderCall{}
			failure := &wapAllCountRenderBoundaryError{Type: "System.InvalidOperationException", Message: "controlled tip boundary:config:KL_ShowAllError"}
			got, err := auth.ErrorToWAPString(c.Value, func(name legacy.Text) (legacy.Text, error) {
				if !reflect.DeepEqual(name, legacy.TextFromString("KL_ShowAllError")) {
					t.Fatal("wrong diagnostic config key", name)
				}
				events = append(events, "config:KL_ShowAllError")
				calls = append(calls, wapTipRenderCall{Name: "config", Key: "KL_ShowAllError"})
				if c.Fail {
					return nil, failure
				}
				return c.Config, nil
			})
			if !reflect.DeepEqual(got, c.Result) || !reflect.DeepEqual(tipCLRType(err), c.Exception) || !reflect.DeepEqual(events, c.Events) || !reflect.DeepEqual(calls, c.Calls) {
				t.Fatal("original ErrorToString differs", got, c.Result, err, events, c.Events, calls, c.Calls)
			}
		})
	}
}

func TestWAPTipOriginalCompleteComposition(t *testing.T) {
	cases, _ := loadWAPTipRenderFixture(t)
	base := runtimeWAPRender(t)
	for n, c := range cases {
		t.Run(strconv.Itoa(n), func(t *testing.T) { replayWAPTipRender(t, base, c) })
	}
	if !t.Failed() {
		t.Log("654 original composed cases replayed through live frame and production message builder; URL/response/template data and actual CLR exception text remain oracle boundaries, not live HTTP or Go stacktrace proof")
	}
}

func replayWAPTipRender(t *testing.T, f LegacyFlow, c wapTipRenderCase) {
	t.Helper()
	text := legacy.TextFromString
	site, user, column := auth.NewWAPUserModel(), auth.NewWAPUserModel(), auth.NewWAPClassModel()
	site.UserID, site.SiteName, site.Nickname, site.SessionTimeout, site.IDName, site.SiteVIP = 1000, text("site[view][classname]<&"), text("owner<&"), 2, text("member"), text("1")
	user.UserID, user.ManagerLevel, user.Nickname = 123, text("00"), text("member<&")
	column.ClassID, column.Name = 7, text("column<&")
	if c.Profile == 4 {
		site.SiteName = nil
	}
	if c.Profile == 5 {
		user.ManagerLevel = nil
	}
	s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{Ver: c.Ver, Lang: c.Lang, CS: text("page:cs"), MyUA: text("page:myua"), Width: text("page:width"), SiteID: text("1000"), UserID: text("page:userid"), SID1: text("token")},
		Site: site, User: user, Class: column, Nickname: text("page:nickname"), ClassID: text("7"), SID: text("token-4-0-0-0-390"), SID2: text("-4-0-0-0-390"), HTTPStart: text("http://site.test/"), IP: text("page:IP"), UA: text("page:UA"), GlobalTop: c.Global, GlobalDown: c.Global,
		CSS: &auth.WAPCSSBuffer{Text: append(text("page-css"), 0xd800)}}
	switch c.Profile {
	case 1:
		s.Site = nil
	case 2:
		s.User = nil
	case 3:
		s.Class = nil
	case 6:
		s.CSS = nil
	}
	if c.Reuse {
		s.WML = &auth.WAPWMLContext{}
		v := reflect.ValueOf(s.WML).Elem()
		for i := 0; i < v.NumField(); i++ {
			field := v.Field(i)
			if field.Type() == reflect.TypeOf(legacy.Text{}) {
				field.Set(reflect.ValueOf(text("old:" + v.Type().Field(i).Tag.Get("legacy"))))
			} else if field.Kind() == reflect.Int64 {
				field.SetInt(987)
			}
		}
	}
	initial := s.WML
	if !reflect.DeepEqual(snapshotWAPTip(s), c.Before) {
		t.Fatal("original initial complete WML differs", tipSnapshotDifference(snapshotWAPTip(s), c.Before))
	}
	events, stages := []string{}, []string{}
	counts, at, clocks, randoms := map[string]int{}, 0, 0, 0
	terminal := errors.New("test original Response.End nonlocal termination")
	failure := &wapAllCountRenderBoundaryError{Type: "System.InvalidOperationException", Message: "controlled tip boundary:" + c.Failure}
	event := func(name string) error {
		events = append(events, name)
		if c.Failure == name {
			return failure
		}
		return nil
	}
	number := func(name string) string { counts[name]++; return name + ":" + strconv.Itoa(counts[name]) }
	next := func(name string) wapTipRenderCall {
		if at >= len(c.Calls) {
			t.Fatalf("unexpected call %s at %d", name, at)
		}
		want := c.Calls[at]
		at++
		if want.Name != name {
			t.Fatalf("call %d name %s != %s", at-1, name, want.Name)
		}
		if len(want.Context) > 0 {
			var expected *wapTipSnapshot
			if err := json.Unmarshal(want.Context, &expected); err != nil {
				t.Fatal(err)
			}
			if got := snapshotWAPTip(s); !reflect.DeepEqual(got, expected) {
				t.Fatalf("call %d/%s full WML differs: %s", at-1, name, tipSnapshotDifference(got, expected))
			}
		}
		return want
	}
	record := func(name string, value legacy.Text) error {
		want := next(name)
		if !reflect.DeepEqual(value, want.Text) {
			t.Fatalf("call %d/%s UTF16 differs: got=%v expected=%v", at-1, name, value, want.Text)
		}
		return event(name)
	}
	config := func(name legacy.Text) (legacy.Text, error) {
		want := next("config")
		if want.Bootstrap || !reflect.DeepEqual(name, text(want.Key)) {
			t.Fatal("config lookup differs", name, want)
		}
		if err := event("config:" + want.Key); err != nil {
			return nil, err
		}
		if want.Key == "KL_ShowAllError" {
			return c.ErrorConfig, nil
		}
		if want.Key != "InstanceName" {
			t.Fatal("unexpected tip config", want.Key)
		}
		return text("tip-instance"), nil
	}
	index := func(source, value legacy.Text) (int, error) {
		if err := record("index", source); err != nil {
			return 0, err
		}
		got, err := auth.NewWAPCultureSteps(f.Culture).IndexOf(source, value)
		if err != nil {
			return got, err
		}
		want := next("index-result")
		if !reflect.DeepEqual(value, want.Text) || got != want.Index {
			t.Fatal("real culture IndexOf differs", value, got, want)
		}
		return got, nil
	}
	now := f.Now
	f.Now = func() time.Time {
		clocks++
		if err := event("clock:" + strconv.Itoa(clocks)); err != nil {
			panic(wapTipRenderPanic{err})
		}
		return now()
	}
	f.TickCount = func() (int32, error) {
		randoms++
		return 42, event("random:" + strconv.Itoa(randoms))
	}
	render := f.wapRendering(context.Background())
	render.Observe = func(name string) {
		stages = append(stages, name)
		if err := event("render:" + name); err != nil {
			panic(wapTipRenderPanic{err})
		}
	}
	p := auth.WAPHomepageSteps{}.WithUserModelAccessors()
	p.Page.Top, p.Page.Down, p.Page.Convert = render.Top, render.Down, render.Convert
	p.Page.WebTemplate = &auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return c.Open, nil }, Template: auth.WAPWebTemplateSteps{
		Config:  config,
		Factory: func(instance legacy.Text) error { return record("factory", instance) },
		Lookup: func(site, column int64) (*auth.WAPWebTemplateModel, error) {
			want := next("lookup")
			var expected string
			if err := json.Unmarshal(want.Site, &expected); err != nil || expected != strconv.FormatInt(site, 10) || want.Column != strconv.FormatInt(column, 10) {
				t.Fatal("template typed lookup input differs", site, column, want)
			}
			return tipTemplateModel(c.TemplateProfile), event("lookup")
		},
		CSS: func(site, css legacy.Text) (legacy.Text, error) {
			want := next("css")
			var expected legacy.Text
			if err := json.Unmarshal(want.Site, &expected); err != nil || !reflect.DeepEqual(site, expected) || !reflect.DeepEqual(css, want.CS) {
				t.Fatal("template CSS input differs", site, css, want)
			}
			value := text("<style>web-css</style>")
			if c.Profile == 8 {
				value = nil
			}
			return value, event("css")
		}, IndexOf: index,
	}}
	message := f.homepageMessageSteps(p, s, nil)
	message.ObserveContext = func(name string) {
		if err := event(name); err != nil {
			t.Fatal("matrix unexpectedly injects setter failure", err)
		}
	}
	message.URL = func() (legacy.Text, error) {
		if err := record("url", nil); err != nil {
			return nil, err
		}
		if c.Profile == 7 {
			return nil, nil
		}
		return text("page-url?x=1&sid=old"), nil
	}
	lang, top, down, convert, list := message.GetLang, message.Top, message.Down, message.ToWML, message.List
	message.GetLang = func(value legacy.Text) (legacy.Text, error) {
		if err := record(number("lang"), value); err != nil {
			return nil, err
		}
		return lang(value)
	}
	message.Top = func(title legacy.Text, w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
		if w != s.WML {
			t.Fatal("Top received copied WML")
		}
		if err := record("top", title); err != nil {
			return nil, err
		}
		value, err := guardWAPTipRender(func() (legacy.Text, error) {
			b, err := top(title, w)
			if b == nil {
				return nil, err
			}
			return b.Text, err
		})
		return &auth.WAPTextBuffer{Text: value}, err
	}
	message.Down = func(w *auth.WAPWMLContext) (*auth.WAPTextBuffer, error) {
		if w != s.WML {
			t.Fatal("Down received copied WML")
		}
		if err := record("down", nil); err != nil {
			return nil, err
		}
		value, err := guardWAPTipRender(func() (legacy.Text, error) {
			b, err := down(w)
			if b == nil {
				return nil, err
			}
			return b.Text, err
		})
		return &auth.WAPTextBuffer{Text: value}, err
	}
	message.ToWML = func(value legacy.Text, w *auth.WAPWMLContext) (legacy.Text, error) {
		if w != s.WML {
			t.Fatal("ToWML received copied WML")
		}
		if err := record(number("wml"), value); err != nil {
			return nil, err
		}
		return guardWAPTipRender(func() (legacy.Text, error) { return convert(value, w) })
	}
	message.List = func(column legacy.Text) (legacy.Text, error) {
		if !reflect.DeepEqual(column, s.ClassID) {
			t.Fatal("List did not read live column")
		}
		value, err := list(column)
		if err != nil {
			return nil, err
		}
		return value, record("list-result", value)
	}
	message.IndexOf = index
	message.ExceptionText = func(err error) (legacy.Text, error) {
		if wapHomepageMessagePending(err) {
			t.Fatal("migration pending reached original catch", err)
		}
		if at >= len(c.Calls) || c.Calls[at].Name != "exception-text" {
			t.Fatal("unexpected catch", err)
		}
		actualCLRText := c.Calls[at].Text
		expectedType := strings.SplitN(actualCLRText.String(), ":", 2)[0]
		if got := tipCLRType(err); got == nil || *got != expectedType {
			t.Fatal("original caught error type differs", err, got, expectedType)
		}
		// Captured actual CLR text is an oracle input, never generated from Go.
		return actualCLRText, record("exception-text", actualCLRText)
	}
	message.Diagnose = func(value legacy.Text) (legacy.Text, error) {
		if err := record("diagnose", value); err != nil {
			return nil, err
		}
		return auth.ErrorToWAPString(value, config)
	}
	message.Response = func() (auth.WAPMessageResponse, error) {
		if err := record(number("response"), nil); err != nil {
			return nil, err
		}
		return wapTipResponse{write: func(value legacy.Text, kind string) error { return record(number("write")+":"+kind, value) }, end: func() error {
			if err := record("end", nil); err != nil {
				return err
			}
			if c.EndReturns {
				return nil
			}
			return terminal
		}}, nil
	}
	err := auth.ShowWAPLiveTipInfo(s, c.Message, c.Back, message)
	result, exception := "returned", tipCLRType(err)
	if errors.Is(err, terminal) {
		result, exception = "ended", nil
	} else if err != nil {
		result = "error"
	}
	if result != c.Result || !reflect.DeepEqual(exception, c.Exception) || at != len(c.Calls) {
		t.Fatalf("original result/calls differ: result=%s/%s err=%v/%v underlying=%v calls=%d/%d", result, c.Result, exception, c.Exception, err, at, len(c.Calls))
	}
	if !reflect.DeepEqual(events, c.Events) {
		t.Fatal("original event order differs", tipSequenceDifference(events, c.Events))
	}
	if !reflect.DeepEqual(stages, c.Stages) {
		t.Fatal("original renderer stages differ", tipSequenceDifference(stages, c.Stages))
	}
	if clocks != c.Clocks || randoms != c.Randoms {
		t.Fatalf("original clock/Random count differs: clocks=%d/%d randoms=%d/%d", clocks, c.Clocks, randoms, c.Randoms)
	}
	if got := snapshotWAPTip(s); !reflect.DeepEqual(got, c.After) {
		t.Fatal("original final WML differs", tipSnapshotDifference(got, c.After))
	}
	if (initial == s.WML) != c.WMLSame {
		t.Fatalf("original WML reuse differs: got=%v want=%v", initial == s.WML, c.WMLSame)
	}
	// The original capture reads the nickname property while building its final
	// observation. That real getter itself replaces ampersands; it is not proof
	// that ShowTipInfo mutated nickname. Replay this observer boundary explicitly.
	nickname, nicknameErr := site.Get("nickname")
	if nicknameErr != nil || !reflect.DeepEqual(nickname, c.NicknameAfter) {
		t.Fatalf("final original nickname getter differs: got=%v want=%v err=%v", nickname, c.NicknameAfter, nicknameErr)
	}
}
