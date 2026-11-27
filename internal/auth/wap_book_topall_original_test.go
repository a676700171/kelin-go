package auth

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

const topAllOriginalGzipSHA = "5C83A28BF449D7BF7C99DD4717DAA065525A2A7B9B03B64546B5DF197999A3F5"
const topAllOriginalReceiptSHA = "4EA24D8B54EF8479CA7894014D2CF21C41A21AC66222F62C8AB3DEAD819A9B6B"

type topAllOriginalMutation struct {
	Stage      string
	Occurrence int
	Texts      map[string]legacy.Text
	SwapBook   bool `json:"swap_book"`
	SwapMain   bool `json:"swap_main"`
}

type topAllOriginalInput struct {
	Name                              string
	SourcePrefix                      *string `json:"source_prefix"`
	Instance, Action, ID, LPage, Tops legacy.Text
	Site, Column, User, Nickname, IP  legacy.Text
	TypePath                          legacy.Text `json:"type_path"`
	BookTitle                         legacy.Text `json:"book_title"`
	BookPub                           legacy.Text `json:"book_pub"`
	WhyLock                           legacy.Text
	UserNickname                      legacy.Text `json:"user_nickname"`
	MoneyRule                         legacy.Text `json:"money_rule"`
	LevelRule                         legacy.Text `json:"level_rule"`
	MoneyName                         legacy.Text `json:"money_name"`
	Fcount                            legacy.Text
	BookID                            string `json:"book_id"`
	BookClassID                       string `json:"book_classid"`
	BookTop                           string `json:"book_top"`
	IsCheck, IsLock                   string
	UserNumber                        string `json:"user_number"`
	Money, Experience                 string
	Now                               []string
	WriteReturns                      []string `json:"write_returns"`
	Requests                          map[string][]legacy.Text
	TextReads                         map[string][]legacy.Text `json:"text_reads"`
	NumberReads                       map[string][]string      `json:"number_reads"`
	Mutations                         []topAllOriginalMutation
	ClassNull                         bool        `json:"class_null"`
	SiteNull                          bool        `json:"site_null"`
	UserNull                          bool        `json:"user_null"`
	BookNull                          bool        `json:"book_null"`
	NewBLLNull                        bool        `json:"new_bll_null"`
	MainNull                          bool        `json:"main_null"`
	ApplicationNull                   bool        `json:"application_null"`
	TipEnd                            bool        `json:"tip_end"`
	FailAt                            int         `json:"fail_at"`
	FailOccurrence                    int         `json:"fail_occurrence"`
	FailStage                         *string     `json:"fail_stage"`
	CustomExceptionText               bool        `json:"custom_exception_text"`
	ExceptionText                     legacy.Text `json:"exception_text"`
}

type topAllOriginalSnapshot struct {
	Texts              map[string]legacy.Text
	BookRef            *string `json:"book_ref"`
	MainRef            *string `json:"main_ref"`
	ClassRef           *string `json:"class_ref"`
	SiteRef            *string `json:"site_ref"`
	UserRef            *string `json:"user_ref"`
	BLLRef             *string `json:"bll_ref"`
	ApplicationRef     *string `json:"application_ref"`
	BaseCalled         bool    `json:"base_called"`
	ApplicationCleared bool    `json:"application_cleared"`
}

type topAllOriginalEvent struct {
	Stage           string
	Owner           *string
	ResultKind      *string `json:"result_kind"`
	Occurrence      int
	Values          []legacy.Text
	State           topAllOriginalSnapshot
	Result          legacy.Text
	Returned        bool
	InjectedFailure bool `json:"injected_failure"`
}

type topAllOriginalCase struct {
	Input               topAllOriginalInput
	Events              []topAllOriginalEvent
	State               topAllOriginalSnapshot
	Exception           *string
	CaughtExceptionType *string `json:"caught_exception_type"`
	FailureInjected     bool    `json:"failure_injected"`
}

type topAllOriginalReceipt struct {
	Complete              bool
	Framework, Culture    string
	UICulture             string `json:"ui_culture"`
	AuditSHA              string `json:"audit_sha256"`
	WebsiteCopySHA        string `json:"website_copy_sha256"`
	ManagerCopySHA        string `json:"manager_copy_sha256"`
	Constructors, Pages   []topAllOriginalCase
	BaseProfiles          int            `json:"base_profiles"`
	FailurePrefixCounts   map[string]int `json:"failure_prefix_counts"`
	NoDatabase            bool           `json:"no_database"`
	NoHTTP                bool           `json:"no_http"`
	BaseConstructor       bool           `json:"base_constructor_executed"`
	OriginalInitializers  bool           `json:"original_static_initializers_executed"`
	OriginalModelGetters  bool           `json:"original_model_getters_executed"`
	OriginalApplication   bool           `json:"original_application_getter_or_clear_executed"`
	NativeApplicationNull bool           `json:"application_clear_null_receiver_is_native_callvirt"`
	OldCapture            bool           `json:"old_capture_replayed"`
	FixturePromoted       bool           `json:"fixture_promoted"`
	Scope                 string
}

type topAllOriginalFailure struct{}

func (*topAllOriginalFailure) Error() string   { return "controlled TopAll boundary failure" }
func (*topAllOriginalFailure) CLRType() string { return "LegacyWAPBookTopAllPage+BoundaryFailure" }

type topAllOriginalTipEnd struct{}

func (*topAllOriginalTipEnd) Error() string   { return "controlled TopAll tip termination" }
func (*topAllOriginalTipEnd) CLRType() string { return "LegacyWAPBookTopAllPage+TipEnd" }

type topAllOriginalObject struct{ Name string }

func topAllOriginalPointer(value string) *string { return &value }

func topAllReadOriginal(t *testing.T) topAllOriginalReceipt {
	t.Helper()
	compressed, err := os.ReadFile("testdata/csharp_wap_book_topall_page.json.gz")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(compressed)) != topAllOriginalGzipSHA {
		t.Fatal("closed TopAll compressed fixture differs", err)
	}
	z, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(z)
	closeErr := z.Close()
	if err != nil || closeErr != nil || len(raw) != 2838968 || fmt.Sprintf("%X", sha256.Sum256(raw)) != topAllOriginalReceiptSHA {
		t.Fatal("TopAll fixture must contain the exact saved native receipt bytes", err, closeErr)
	}
	var receipt topAllOriginalReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if !receipt.Complete || receipt.Framework != "4.0.30319.42000" || receipt.Culture != "zh-CN" || receipt.UICulture != "en-US" ||
		receipt.AuditSHA != "DDD8F65ED2AA24E6877363CA87E3AFA61AD463D811043E07F642FF33FE099C64" ||
		receipt.WebsiteCopySHA != "5C5A3321BF53DBB5BE9651DD1BE311613915E110F9B100BA9091B90FAD9A8794" ||
		receipt.ManagerCopySHA != "F45AE8827B41A3FA52D46CE0658DDB740D7E761BDDB0DF192894F9C9359C90A3" ||
		receipt.BaseProfiles != 75 || len(receipt.Constructors) != 13 || len(receipt.Pages) != 177 ||
		!receipt.NoDatabase || !receipt.NoHTTP || receipt.BaseConstructor || receipt.OriginalInitializers || receipt.OriginalModelGetters ||
		receipt.OriginalApplication || !receipt.NativeApplicationNull || receipt.OldCapture || receipt.FixturePromoted {
		t.Fatal("original TopAll capture scope/provenance differs")
	}
	wantPrefixes := map[string]int{"view": 13, "add": 38, "cancel": 31, "add-repeat-tip": 20}
	if !reflect.DeepEqual(receipt.FailurePrefixCounts, wantPrefixes) {
		t.Fatal("original TopAll failure prefix inventory differs")
	}
	seen := map[string]bool{}
	base, failures := 0, map[string]int{}
	for _, group := range [][]topAllOriginalCase{receipt.Constructors, receipt.Pages} {
		for _, c := range group {
			if seen[c.Input.Name] {
				t.Fatal("duplicate original TopAll case", c.Input.Name)
			}
			seen[c.Input.Name] = true
		}
	}
	for _, c := range receipt.Pages {
		if c.Input.SourcePrefix == nil {
			base++
			continue
		}
		limit, ok := wantPrefixes[*c.Input.SourcePrefix]
		if !ok || c.Input.FailAt < 1 || c.Input.FailAt > limit || len(c.Events) < c.Input.FailAt || !c.FailureInjected || !c.Events[c.Input.FailAt-1].InjectedFailure {
			t.Fatal("invalid native TopAll injected prefix", c.Input.Name)
		}
		failures[*c.Input.SourcePrefix]++
	}
	if base != 75 || !reflect.DeepEqual(failures, wantPrefixes) {
		t.Fatal("native base/failure case accounting differs")
	}
	return receipt
}

type topAllOriginalRun struct {
	t                                       *testing.T
	input                                   topAllOriginalInput
	s                                       *WAPBookTopAllState
	bookA, bookB                            *WAPBBSModel
	class                                   *WAPClassModel
	site, user, bbs, mainA, mainB, app      *topAllOriginalObject
	events                                  []topAllOriginalEvent
	reads, stages                           map[string]int
	clockReads, writeReads                  int
	baseCalled, appCleared, failureInjected bool
	caught                                  *string
}

func newTopAllOriginalRun(t *testing.T, input topAllOriginalInput) *topAllOriginalRun {
	return &topAllOriginalRun{t: t, input: input, s: &WAPBookTopAllState{}, events: []topAllOriginalEvent{}, reads: map[string]int{}, stages: map[string]int{}}
}

func (r *topAllOriginalRun) label(owner any) *string {
	if wapNullModelReference(owner) {
		return nil
	}
	for _, pair := range []struct {
		owner any
		name  string
	}{
		{r.s, "page"}, {r.bookA, "book-a"}, {r.bookB, "book-b"}, {r.class, "class"}, {r.site, "site"}, {r.user, "user"},
		{r.bbs, "bbs"}, {r.mainA, "main-a"}, {r.mainB, "main-b"}, {r.app, "application"},
	} {
		if owner == pair.owner {
			return topAllOriginalPointer(pair.name)
		}
	}
	return topAllOriginalPointer("unknown")
}

func (r *topAllOriginalRun) snapshot() topAllOriginalSnapshot {
	s := r.s
	texts := map[string]legacy.Text{
		"a": slices.Clone(s.InstanceName), "action": slices.Clone(s.Action), "id": slices.Clone(s.ID), "lpage": slices.Clone(s.LPage),
		"INFO": slices.Clone(s.INFO), "ERROR": slices.Clone(s.ERROR), "tops": slices.Clone(s.Tops),
		"siteid": nil, "classid": nil, "userid": nil, "nickname": nil, "IP": nil,
	}
	out := topAllOriginalSnapshot{Texts: texts, BookRef: r.label(s.Book), BLLRef: r.label(r.bbs), ApplicationRef: r.label(r.app), BaseCalled: r.baseCalled, ApplicationCleared: r.appCleared}
	if s.WAPLoadBodyState != nil {
		out.MainRef, out.ClassRef, out.SiteRef, out.UserRef = r.label(s.BLL), r.label(s.Class), r.label(s.Site), r.label(s.User)
		texts["classid"], texts["nickname"], texts["IP"] = slices.Clone(s.ClassID), slices.Clone(s.Nickname), slices.Clone(s.IP)
		if s.SIDReadState != nil {
			texts["siteid"], texts["userid"] = slices.Clone(s.SiteID), slices.Clone(s.UserID)
		}
	}
	return out
}

func (r *topAllOriginalRun) setText(name string, value legacy.Text) {
	value = slices.Clone(value)
	switch name {
	case "a":
		r.s.InstanceName = value
	case "action":
		r.s.Action = value
	case "id":
		r.s.ID = value
	case "lpage":
		r.s.LPage = value
	case "INFO":
		r.s.INFO = value
	case "ERROR":
		r.s.ERROR = value
	case "tops":
		r.s.Tops = value
	case "siteid":
		r.s.SiteID = value
	case "classid":
		r.s.ClassID = value
	case "userid":
		r.s.UserID = value
	case "nickname":
		r.s.Nickname = value
	case "IP":
		r.s.IP = value
	default:
		r.t.Fatal("unknown controlled TopAll text mutation", name)
	}
}

func (r *topAllOriginalRun) record(stage string, owner any, values ...legacy.Text) (int, error) {
	r.stages[stage]++
	copyValues := make([]legacy.Text, len(values))
	for i, value := range values {
		copyValues[i] = slices.Clone(value)
	}
	i := len(r.events)
	r.events = append(r.events, topAllOriginalEvent{Stage: stage, Owner: r.label(owner), Occurrence: r.stages[stage], Values: copyValues, State: r.snapshot()})
	if i+1 == r.input.FailAt || r.input.FailStage != nil && *r.input.FailStage == stage && r.input.FailOccurrence == r.stages[stage] {
		r.events[i].InjectedFailure, r.failureInjected = true, true
		return i, &topAllOriginalFailure{}
	}
	for _, m := range r.input.Mutations {
		if m.Stage != stage || m.Occurrence != r.stages[stage] {
			continue
		}
		for name, value := range m.Texts {
			r.setText(name, value)
		}
		if m.SwapBook {
			r.s.Book = r.bookB
		}
		if m.SwapMain {
			r.s.BLL = r.mainB
		}
	}
	return i, nil
}

func (r *topAllOriginalRun) returned(index int, kind string, value legacy.Text) {
	r.events[index].Returned = true
	r.events[index].ResultKind = topAllOriginalPointer(kind)
	r.events[index].Result = slices.Clone(value)
}

func (r *topAllOriginalRun) resultText(index int, value legacy.Text) legacy.Text {
	r.returned(index, "text", value)
	return slices.Clone(value)
}

func (r *topAllOriginalRun) resultNumber(index int, value int64) int64 {
	r.returned(index, "int64", legacy.TextFromString(strconv.FormatInt(value, 10)))
	return value
}

func (r *topAllOriginalRun) resultRef(index int, value any) {
	var text legacy.Text
	if label := r.label(value); label != nil {
		text = legacy.TextFromString(*label)
	}
	r.returned(index, "reference", text)
}

func (r *topAllOriginalRun) readIndex(key string) int {
	i := r.reads[key]
	r.reads[key]++
	return i
}

func (r *topAllOriginalRun) modelText(owner any, name string) (legacy.Text, error) {
	if wapNullModelReference(owner) {
		r.t.Fatal("null model reached TopAll boundary", name)
	}
	i, err := r.record("model-text", owner, legacy.TextFromString(name))
	if err != nil {
		return nil, err
	}
	key := *r.label(owner) + "." + name
	index := r.readIndex(key)
	var value legacy.Text
	if values, exists := r.input.TextReads[key]; exists {
		if len(values) == 0 {
			r.t.Fatal("empty native text sequence", key)
		}
		value = values[min(index, len(values)-1)]
	} else {
		switch name {
		case "typePath":
			value = r.input.TypePath
		case "nickname":
			value = r.input.UserNickname
		case "moneyregular":
			value = r.input.MoneyRule
		case "lvlRegular":
			value = r.input.LevelRule
		case "sitemoneyname":
			value = r.input.MoneyName
		case "book_pub":
			value = r.input.BookPub
		case "book_title":
			value = r.input.BookTitle
		case "whylock":
			value = r.input.WhyLock
		default:
			r.t.Fatal("unknown original model-text property", name)
		}
	}
	return r.resultText(i, value), nil
}

func (r *topAllOriginalRun) modelNumber(owner any, name string) (int64, error) {
	if wapNullModelReference(owner) {
		r.t.Fatal("null model reached TopAll boundary", name)
	}
	i, err := r.record("model-number", owner, legacy.TextFromString(name))
	if err != nil {
		return 0, err
	}
	key := *r.label(owner) + "." + name
	index := r.readIndex(key)
	var raw string
	if values, exists := r.input.NumberReads[key]; exists {
		if len(values) == 0 {
			r.t.Fatal("empty native number sequence", key)
		}
		raw = values[min(index, len(values)-1)]
	} else {
		switch name {
		case "userid":
			raw = r.input.UserNumber
		case "id":
			raw = r.input.BookID
		case "book_classid":
			raw = r.input.BookClassID
		case "book_top":
			raw = r.input.BookTop
		case "ischeck":
			raw = r.input.IsCheck
		case "islock":
			raw = r.input.IsLock
		default:
			r.t.Fatal("unknown original model-number property", name)
		}
	}
	value, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw))
	if err != nil {
		return 0, err
	}
	return r.resultNumber(i, value), nil
}

func (r *topAllOriginalRun) construct() error {
	s, err := newWAPBookTopAllState(func(key legacy.Text) (legacy.Text, error) {
		i, err := r.record("config", nil, key)
		if err != nil {
			return nil, err
		}
		return r.resultText(i, r.input.Instance), nil
	}, &wapBookTopAllConstructorHooks{
		Store: func(s *WAPBookTopAllState, name string, _ any) error {
			r.s = s
			i, err := r.record("store", s, legacy.TextFromString(name))
			if err == nil {
				r.returned(i, "void", nil)
			}
			return err
		},
		Base: func(s *WAPBookTopAllState) (*WAPLoadBodyState, error) {
			r.s = s
			i, err := r.record("base", s)
			if err != nil {
				return nil, err
			}
			r.baseCalled = true
			r.returned(i, "void", nil)
			return &WAPLoadBodyState{SIDReadState: &SIDReadState{}}, nil
		},
	})
	r.s = s
	return err
}

func (r *topAllOriginalRun) initializePage() {
	failAt, failStage := r.input.FailAt, r.input.FailStage
	r.input.FailAt, r.input.FailStage = 0, nil
	if err := r.construct(); err != nil {
		r.t.Fatal("non-failing constructor setup", err)
	}
	r.input.FailAt, r.input.FailStage = failAt, failStage
	r.events, r.reads, r.stages = []topAllOriginalEvent{}, map[string]int{}, map[string]int{}
	r.clockReads, r.writeReads = 0, 0
	r.failureInjected, r.caught = false, nil
	r.bookA, r.bookB, r.class = &WAPBBSModel{}, &WAPBBSModel{}, &WAPClassModel{}
	r.site, r.user, r.bbs = &topAllOriginalObject{"site"}, &topAllOriginalObject{"user"}, &topAllOriginalObject{"bbs"}
	r.mainA, r.mainB, r.app = &topAllOriginalObject{"main-a"}, &topAllOriginalObject{"main-b"}, &topAllOriginalObject{"application"}
	r.s.SiteID, r.s.ClassID, r.s.UserID = slices.Clone(r.input.Site), slices.Clone(r.input.Column), slices.Clone(r.input.User)
	r.s.Nickname, r.s.IP = slices.Clone(r.input.Nickname), slices.Clone(r.input.IP)
	r.s.Class, r.s.Site, r.s.User, r.s.BLL = r.class, r.site, r.user, r.mainA
	if r.input.ClassNull {
		r.s.Class = nil
	}
	if r.input.SiteNull {
		r.s.Site = nil
	}
	if r.input.UserNull {
		r.s.User = nil
	}
	if r.input.MainNull {
		r.s.BLL = nil
	}
}

func (r *topAllOriginalRun) steps(culture WAPCultureSteps) WAPBookTopAllPageSteps {
	p := WAPBookTopAllPageSteps{}
	p.Lower, p.IndexOf = legacy.CLRLowerZhCN, culture.IndexOf
	p.FormatShort = func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
		return legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), value)
	}
	p.FormatGeneral = legacy.FormatCLRVisitGeneralDateZhCN
	p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		i, err := r.record("request", r.s, key)
		if err != nil {
			return nil, err
		}
		name := key.String()
		index := r.readIndex("request." + name)
		var value legacy.Text
		if values, exists := r.input.Requests[name]; exists {
			if len(values) == 0 {
				r.t.Fatal("empty native request sequence", name)
			}
			value = values[min(index, len(values)-1)]
		} else {
			switch name {
			case "action":
				value = r.input.Action
			case "id":
				value = r.input.ID
			case "lpage":
				value = r.input.LPage
			case "tops":
				value = r.input.Tops
			default:
				r.t.Fatal("unknown TopAll request key", name)
			}
		}
		return r.resultText(i, value), nil
	}
	p.CheckManager = func(allowed, admin, back legacy.Text) error {
		i, err := r.record("manager", r.s, allowed, admin, back)
		if err == nil {
			r.returned(i, "void", nil)
		}
		return err
	}
	p.ShowTip = func(message, back legacy.Text) error {
		i, err := r.record("tip", r.s, message, back)
		if err != nil {
			return err
		}
		if r.input.TipEnd {
			return &topAllOriginalTipEnd{}
		}
		r.returned(i, "void", nil)
		return nil
	}
	p.NewBLL = func(instance legacy.Text) (any, error) {
		i, err := r.record("new-bbs", nil, instance)
		if err != nil {
			return nil, err
		}
		var value any = r.bbs
		if r.input.NewBLLNull {
			value = nil
		}
		r.resultRef(i, value)
		return value, nil
	}
	p.ParseInt64 = func(value legacy.Text) (int64, error) {
		i, err := r.record("parse", nil, value)
		if err != nil {
			return 0, err
		}
		number, err := legacy.ParseCLRInt64ZhCN(value)
		if err != nil {
			return 0, err
		}
		return r.resultNumber(i, number), nil
	}
	p.GetModel = func(owner any, id int64) (*WAPBBSModel, error) {
		if owner != r.bbs {
			r.t.Fatal("original saved BLL receiver differs", r.label(owner))
		}
		i, err := r.record("get-model", owner, legacy.TextFromString(strconv.FormatInt(id, 10)))
		if err != nil {
			return nil, err
		}
		value := r.bookA
		if r.input.BookNull {
			value = nil
		}
		r.resultRef(i, value)
		return value, nil
	}
	p.ClassText = func(owner *WAPClassModel, name string) (legacy.Text, error) { return r.modelText(owner, name) }
	p.BookText = func(owner *WAPBBSModel, name string) (legacy.Text, error) { return r.modelText(owner, name) }
	p.BookNumber = func(owner *WAPBBSModel, name string) (int64, error) { return r.modelNumber(owner, name) }
	p.UserText, p.SiteText, p.UserNumber = r.modelText, r.modelText, r.modelNumber
	p.ClearCache = func(key legacy.Text) error {
		i, err := r.record("clear-data", nil, key)
		if err == nil {
			r.returned(i, "void", nil)
		}
		return err
	}
	p.ClearTemp = func(legacy.Text) error { r.t.Fatal("TopAll must not call ClearTemp"); return nil }
	p.FcountFlag = func(site, user, ip legacy.Text) (legacy.Text, error) {
		i, err := r.record("fcount", nil, site, user, ip)
		if err != nil {
			return nil, err
		}
		return r.resultText(i, r.input.Fcount), nil
	}
	regular := func(stage, raw string) func(legacy.Text, int32) (int64, error) {
		return func(rule legacy.Text, index int32) (int64, error) {
			i, err := r.record(stage, nil, rule, legacy.TextFromString(strconv.FormatInt(int64(index), 10)))
			if err != nil {
				return 0, err
			}
			value, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw))
			if err != nil {
				return 0, err
			}
			return r.resultNumber(i, value), nil
		}
	}
	p.MoneyRegular, p.LevelRegular = regular("money-rule", r.input.Money), regular("level-rule", r.input.Experience)
	p.Now = func() (legacy.CLRDateTimeValue, error) {
		i, err := r.record("now", nil)
		if err != nil {
			return legacy.CLRDateTimeValue{}, err
		}
		if len(r.input.Now) == 0 {
			r.t.Fatal("empty native clock sequence")
		}
		raw := r.input.Now[min(r.clockReads, len(r.input.Now)-1)]
		r.clockReads++
		date, err := time.ParseInLocation("2006-01-02T15:04:05.0000000", raw, legacy.Shanghai())
		if err != nil {
			r.t.Fatal("native deterministic clock input", err)
		}
		value, err := legacy.CLRBusinessDateTime(date, 2)
		if err != nil {
			r.t.Fatal(err)
		}
		r.returned(i, "datetime-local", legacy.TextFromString(strconv.FormatInt(value.Ticks, 10)))
		return value, nil
	}
	p.UpdateSQL = func(owner any, sql legacy.Text) error {
		if wapNullModelReference(owner) {
			r.t.Fatal("null SQL receiver reached TopAll write boundary")
		}
		i, err := r.record("update-sql", owner, sql)
		if err != nil {
			return err
		}
		if len(r.input.WriteReturns) == 0 {
			r.t.Fatal("empty native write-return sequence")
		}
		raw := r.input.WriteReturns[min(r.writeReads, len(r.input.WriteReturns)-1)]
		r.writeReads++
		value, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(raw))
		if err != nil {
			return err
		}
		// The original page pops every Int64 result; this adapter also ignores it.
		r.resultNumber(i, value)
		return nil
	}
	p.Application = func() (any, error) {
		i, err := r.record("application", r.s)
		if err != nil {
			return nil, err
		}
		var value any = r.app
		if r.input.ApplicationNull {
			value = nil
		}
		r.resultRef(i, value)
		return value, nil
	}
	p.ClearApplication = func(owner any) error {
		if owner != r.app || wapNullModelReference(owner) {
			r.t.Fatal("null/wrong Application receiver entered Clear boundary")
		}
		i, err := r.record("application-clear", owner)
		if err != nil {
			return err
		}
		r.appCleared = true
		r.returned(i, "void", nil)
		return nil
	}
	p.ExceptionText = func(cause error) (legacy.Text, error) {
		kind := viewContentErrorType(cause)
		r.caught = topAllOriginalPointer(kind)
		i, err := r.record("exception-text", nil, legacy.TextFromString(kind))
		if err != nil {
			return nil, err
		}
		value := legacy.TextFromString("EX:" + kind)
		if r.input.CustomExceptionText {
			value = r.input.ExceptionText
		}
		return r.resultText(i, value), nil
	}
	return p
}

func (r *topAllOriginalRun) compare(c topAllOriginalCase, err error) {
	r.t.Helper()
	var exception *string
	if err != nil {
		exception = topAllOriginalPointer(viewContentErrorType(err))
	}
	if !reflect.DeepEqual(exception, c.Exception) || !reflect.DeepEqual(r.caught, c.CaughtExceptionType) || r.failureInjected != c.FailureInjected {
		r.t.Errorf("exception/catch/injection Go=%v/%v/%v CLR=%v/%v/%v err=%v", exception, r.caught, r.failureInjected, c.Exception, c.CaughtExceptionType, c.FailureInjected, err)
	}
	if !reflect.DeepEqual(r.events, c.Events) {
		r.t.Errorf("event count Go=%d CLR=%d", len(r.events), len(c.Events))
		for i := 0; i < max(len(r.events), len(c.Events)); i++ {
			var got, want any
			if i < len(r.events) {
				got = r.events[i]
			}
			if i < len(c.Events) {
				want = c.Events[i]
			}
			if !reflect.DeepEqual(got, want) {
				actual, _ := json.Marshal(got)
				expected, _ := json.Marshal(want)
				r.t.Errorf("event %d\nGo: %s\nCLR: %s", i+1, actual, expected)
				break
			}
		}
	}
	if got := r.snapshot(); !reflect.DeepEqual(got, c.State) {
		actual, _ := json.Marshal(got)
		expected, _ := json.Marshal(c.State)
		r.t.Errorf("final state\nGo: %s\nCLR: %s", actual, expected)
	}
}

func TestWAPBookTopAllConstructorOriginalIL(t *testing.T) {
	for _, c := range topAllReadOriginal(t).Constructors {
		t.Run(c.Input.Name, func(t *testing.T) {
			r := newTopAllOriginalRun(t, c.Input)
			err := r.construct()
			r.compare(c, err)
		})
	}
}

func TestWAPBookTopAllPageOriginalIL(t *testing.T) {
	receipt := topAllReadOriginal(t)
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Fatal("TopAll original page comparison requires explicit KELIN_TEST_NLS_TABLE; no ordinal fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culture := NewWAPCultureSteps(engine)
	for _, c := range receipt.Pages {
		t.Run(c.Input.Name, func(t *testing.T) {
			r := newTopAllOriginalRun(t, c.Input)
			r.initializePage()
			err := LoadWAPBookTopAllPage(r.s, r.steps(culture))
			r.compare(c, err)
		})
	}
}
