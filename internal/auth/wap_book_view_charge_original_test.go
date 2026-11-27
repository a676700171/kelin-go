package auth

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type viewChargeGateProbeError struct {
	Stage    string
	Terminal bool
}

func (e *viewChargeGateProbeError) Error() string { return "controlled original charge: " + e.Stage }

func viewChargeGateErrorType(err error) string {
	var probe *viewChargeGateProbeError
	if errors.As(err, &probe) {
		if probe.Terminal {
			return "LegacyWapBBSViewChargeGateOracle+Terminal"
		}
		return "System.InvalidOperationException"
	}
	return viewContentErrorType(err)
}

func viewChargeGateValue(t *testing.T, value any) any {
	t.Helper()
	model, ok := value.(*WAPClassModel)
	if !ok || model == nil {
		return viewTitleValue(t, value)
	}
	properties := []map[string]any{}
	v := reflect.ValueOf(model).Elem()
	for i := 0; i < v.NumField(); i++ {
		field := v.Type().Field(i)
		name := field.Tag.Get("legacy")
		if name == "" {
			t.Fatalf("unmapped charge class model field %s", field.Name)
		}
		properties = append(properties, map[string]any{"name": name, "value": viewTitleValue(t, v.Field(i).Interface())})
	}
	sort.Slice(properties, func(i, j int) bool { return properties[i]["name"].(string) < properties[j]["name"].(string) })
	return map[string]any{"kind": "model", "type": "KeLin.ClassManager.Model.class_Model", "properties": properties}
}

func viewChargeGateSnapshot(t *testing.T, s *WAPBookViewState, schema viewChargeOriginalState, main any) viewChargeOriginalState {
	t.Helper()
	fields := viewTitleSnapshot(t, s, viewTitleState{Fields: schema.Fields}, s.Book, nil, s.WML).Fields
	out := viewChargeOriginalState{Fields: fields, MainSame: s.BLL == main}
	inputs := map[string]any{"siteid": s.SiteID, "classid": s.ClassID, "userid": s.UserID, "IP": s.IP, "UA": s.UA, "sid": s.SID, "http_start": s.HTTPStart}
	for _, field := range schema.Inputs {
		value, ok := inputs[field.Name]
		if !ok {
			t.Fatalf("unmapped charge inherited input %s", field.Name)
		}
		field.Value = viewPreludeJSON(t, viewChargeGateValue(t, value))
		out.Inputs = append(out.Inputs, field)
	}
	out.User = viewPreludeJSON(t, viewChargeGateValue(t, s.User))
	out.Site = viewPreludeJSON(t, viewChargeGateValue(t, s.Site))
	out.Column = viewPreludeJSON(t, viewChargeGateValue(t, s.Class))
	return out
}

func viewChargeGatePrepare(t *testing.T, input viewChargeOriginalInput) (*WAPBookViewState, any) {
	t.Helper()
	s, err := NewWAPBookViewState(func(name legacy.Text) (legacy.Text, error) {
		if textEqual(name, "InstanceName") {
			return legacy.TextFromString("instance-A"), nil
		}
		return legacy.TextFromString("1"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	number := func(value string) int64 {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal("invalid original prepared model number", err)
		}
		return n
	}
	book := NewWAPBBSModel()
	book.ID, book.BookPub = 101, input.Pub
	book.IsDown, book.ViewType, book.ViewMoney = number(input.IsDown), number(input.ViewType), number(input.ViewMoney)
	book.BookTitle = legacy.TextFromString("title-already-processed")
	if input.BookNull {
		book = nil
	}
	user := NewWAPUserModel()
	user.UserID, user.Money, user.Expr = 23, number(input.Money), number(input.Expr)
	user.RMB, err = legacy.ParseDecimal(input.RMB.String())
	if err != nil {
		t.Fatal("invalid original prepared RMB", err)
	}
	user.Nickname = legacy.TextFromString("buyer-fixture")
	if input.UserNull {
		user = nil
	}
	site := NewWAPUserModel()
	site.Version = concatWAPGateText(legacy.TextFromString(strings.Repeat("|", 22)), input.Cap)
	site.SiteMoneyName = input.MoneyName
	column := NewWAPClassModel()
	column.SmallImg, column.Admin = input.SmallImg, input.Admin
	if input.ClassNull {
		column = nil
	}
	var main any
	if !input.MainNull {
		main = &struct{ Name string }{"prepared-user-BLL"}
	}
	s.Book, s.User, s.Site, s.Class, s.BLL = book, user, site, column, main
	s.WML = nil // Original prepared PageWap base constructor is a controlled no-op.
	s.Content, s.UserID, s.IP, s.UA = input.Content, input.UserID, input.IP, input.UA
	s.InstanceName, s.ID = legacy.TextFromString("instance-A"), legacy.TextFromString("101")
	s.SiteID, s.ClassID = legacy.TextFromString("1000"), legacy.TextFromString("42")
	s.SID, s.HTTPStart = legacy.TextFromString("fixture-sid"), legacy.TextFromString("/fixture/")
	s.LPage, s.STypeLink = legacy.TextFromString("7"), legacy.TextFromString("&amp;stype=9")
	s.HTTPStartURL = legacy.TextFromString("/fixture/bbs/book_view.aspx?siteid=1000&amp;classid=42&amp;lpage=7&amp;stype=9&amp;sid=fixture-sid")
	s.ShowPreNextTitle = input.ShowPreNext
	s.Ver, s.Lang = legacy.TextFromString("2"), legacy.TextFromString("zh-cn")
	return s, main
}

func TestWAPBookViewChargeOriginalPreparedFrames(t *testing.T) {
	cases, _ := readViewChargeOriginal(t)
	if len(cases) != 74 {
		t.Fatal("complete charge original case count")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			s, main := viewChargeGatePrepare(t, c.Input)
			viewPreludeEqual(t, viewChargeGateSnapshot(t, s, c.State, main), c.Events[0].State, "independent charge prepared frame")
		})
	}
}

func viewChargeGateOperation(t *testing.T, e *WAPBookViewEvent, after bool) (string, any, bool) {
	t.Helper()
	stage := e.Stage
	if after {
		stage += "-completed"
	}
	if after && e.Stage != "getter" && e.Stage != "setter" && e.Stage != "admin-password" {
		switch e.Stage {
		case "parse-int64":
			return stage, map[string]any{"result": fmt.Sprint(e.Value)}, true
		case "array-part", "numeric", "merge-config", "fcount-flag", "has-reply", "manager", "allow-ua", "allow-ip", "request", "to-wml", "format-now":
			return stage, map[string]any{"result": e.Value}, true
		}
	}
	switch e.Stage {
	case "getter":
		receiver := e.Args[1]
		if after {
			return stage, map[string]any{"name": e.Name, "value": viewChargeGateValue(t, e.Value), "receiver": receiver}, true
		}
		return stage, map[string]any{"name": e.Name, "receiver": receiver, "receiver_null": wapNullModelReference(e.Args[0])}, true
	case "setter":
		if after {
			return stage, map[string]any{"name": e.Name, "value": viewChargeGateValue(t, e.Value)}, true
		}
		return stage, map[string]any{"name": e.Name, "value": viewChargeGateValue(t, e.Args[len(e.Args)-1]), "receiver_null": wapNullModelReference(e.Args[0])}, true
	case "array-part":
		return stage, map[string]any{"value": e.Args[0], "delimiter": e.Args[1], "index": e.Args[2]}, true
	case "numeric", "parse-int64":
		return stage, map[string]any{"value": e.Args[0]}, true
	case "merge-config":
		return stage, map[string]any{"system": e.Args[0], "local": e.Args[1]}, true
	case "fcount-flag":
		return stage, map[string]any{"siteid": e.Args[0], "userid": e.Args[1], "IP": e.Args[2]}, true
	case "has-reply":
		return stage, map[string]any{"siteid": e.Args[0], "userid": e.Args[1], "id": e.Args[2]}, true
	case "manager":
		return stage, map[string]any{"level": e.Args[0], "names": e.Args[1]}, true
	case "allow-ua":
		return stage, map[string]any{"UA": e.Args[0]}, true
	case "allow-ip":
		return stage, map[string]any{"IP": e.Args[0]}, true
	case "request":
		return stage, map[string]any{"name": e.Args[0]}, true
	case "admin-password":
		return stage, map[string]any{"mode": "controlled-return"}, !after
	case "to-wml":
		return stage, map[string]any{"content": e.Args[0], "context_null": wapNullModelReference(e.Args[1])}, true
	case "format-now":
		return stage, map[string]any{"format": e.Args[0]}, true
	default:
		return "", nil, false
	}
}

func TestWAPBookViewChargeOriginalFullGate(t *testing.T) {
	cases, audit := readViewChargeOriginal(t)
	if len(cases) != 74 || len(audit.Stores) != 25 || audit.Entry != 0x2559 {
		t.Fatal("complete original charge case/store/entry accounting")
	}
	stores := map[int]string{}
	for _, edge := range audit.Stores {
		_, name, ok := strings.Cut(edge.Field, "::")
		if !ok {
			t.Fatal("original charge store field identity")
		}
		stores[edge.Offset] = name
	}
	culture := WAPCultureSteps{}
	if os.Getenv("KELIN_TEST_NLS_TABLE") != "" {
		culture = testRuntimeWAPCulture(t)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) { viewChargeGateReplay(t, c, stores, culture) })
	}
}

func viewChargeGateReplay(t *testing.T, c viewChargeOriginalCase, stores map[int]string, culture WAPCultureSteps) {
	viewChargeGateReplayWithPurchase(t, c, stores, culture, nil)
}

func viewChargeGateReplayWithPurchase(t *testing.T, c viewChargeOriginalCase, stores map[int]string, culture WAPCultureSteps, purchase *viewPurchaseOriginalMetadata) {
	s, main := viewChargeGatePrepare(t, c.Input)
	if purchase != nil {
		value, err := strconv.ParseInt(purchase.UserModelID, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		s.User.(*WAPUserModel).UserID = value
	}
	if c.Completed || c.Forbidden != 0 || c.CatchEntries != 1 || len(c.Events) < 2 || c.Events[len(c.Events)-1].Stage != "original-outer-catch-entry" {
		t.Fatal("original charge scope/catch accounting")
	}
	snapshot := func() viewChargeOriginalState { return viewChargeGateSnapshot(t, s, c.State, main) }
	viewPreludeEqual(t, snapshot(), c.Events[0].State, "independent full charge prepared frame")
	events := []viewChargeOriginalEvent{}
	failures, terminals, callbacks := 0, 0, 0
	writesStarted, writesCompleted, purchaseCalls := 0, 0, 0
	lastTerminal := ""
	var sql legacy.Text
	var preNextArgs []any
	parses := []int64{}
	event := func(stage string, details any) error {
		events = append(events, viewChargeOriginalEvent{stage, viewPreludeJSON(t, details), snapshot()})
		if stage == c.Input.Failure.String() {
			failures++
			if failures == c.Input.FailureOrdinal {
				return &viewChargeGateProbeError{Stage: stage}
			}
		}
		return nil
	}
	userBLL, adBLL, bbsBLL := &struct{ Name string }{"caller-user-BLL"}, &struct{ Name string }{"caller-ad-BLL"}, &struct{ Name string }{"prepared-bbs-BLL"}
	checkCaller := func(frame *WAPBookViewState, user, ad any) {
		if frame != s || user != userBLL || ad != adBLL {
			t.Fatal("charge continuation lost caller frame/BLL identity")
		}
		callbacks++
	}
	p := WAPBookViewChargeSteps{BBS: bbsBLL}
	p.IndexOf = func(source, value legacy.Text) (int, error) {
		if culture.IndexOf != nil {
			return culture.IndexOf(source, value)
		}
		// All 74 inputs use literal marker/flag probes; linguistic edges are
		// covered by the separate culture suite and use its real resource above.
		return wapBookListIndexOfForBodyTest(t, source, value), nil
	}
	p.FcountFlag = func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return c.Input.Flag, nil }
	p.HasReply = func(legacy.Text, legacy.Text, legacy.Text) (bool, error) { return c.Input.HasReply, nil }
	p.CheckManagerLvl = func(legacy.Text, legacy.Text) (bool, error) { return c.Input.Manager, nil }
	p.AllowUA = func(legacy.Text) (bool, error) { return c.Input.AllowUA, nil }
	p.AllowIP = func(legacy.Text) (bool, error) { return c.Input.AllowIP, nil }
	p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
		if !textEqual(name, "buy") {
			t.Fatal("unexpected original charge request")
		}
		return c.Input.Buy, nil
	}
	p.AdminPassword = func() error { return nil }
	p.ToWML = func(value legacy.Text, context *WAPWMLContext) (legacy.Text, error) {
		if context != nil {
			t.Fatal("original prepared WML context was null")
		}
		if c.Input.ToWML == nil {
			return value, nil
		}
		return c.Input.ToWML, nil
	}
	// These are the same controlled dependency inputs as the original oracle.
	// Models, array/config/numeric/parse/string/regex/format/URL algorithms are not replaced.
	p.Observe = func(e *WAPBookViewEvent) error {
		if stage, details, ok := viewChargeGateOperation(t, e, false); ok {
			if e.Completed {
				t.Fatal("original charge before event observed after completion")
			}
			return event(stage, details)
		}
		switch e.Stage {
		case "write-sql":
			if purchase != nil {
				writesStarted++
				offsets := viewPurchaseOriginalOffsets(c.Input)
				if writesStarted > len(offsets) {
					t.Fatal("purchase escaped original five commands")
				}
				return event("write-sql", map[string]any{"sql": e.Args[1], "main_same": e.Args[0] == main, "main_null": wapNullModelReference(e.Args[0]), "original_offset": offsets[writesStarted-1], "ordinal": writesStarted})
			}
			lastTerminal, sql = "write-sql", e.Args[1].(legacy.Text)
			return event("write-sql-terminal", map[string]any{"sql": sql, "main_same": e.Args[0] == main, "main_null": wapNullModelReference(e.Args[0])})
		case "attachment-constructor":
			lastTerminal = "attachment-constructor"
			terminals++
			return event("attachment-constructor-terminal", map[string]any{"instance": e.Args[0]})
		case "pre-next":
			lastTerminal, preNextArgs = "pre-next", e.Args
			terminals++
			return event("pre-next-terminal", map[string]any{"ver": e.Args[1], "lang": e.Args[2], "url": e.Args[3], "siteid": e.Args[4], "column": e.Args[5], "id": e.Args[6], "order": e.Args[7], "bbs_null": wapNullModelReference(e.Args[0]), "bbs_same": e.Args[0] == bbsBLL})
		case "cache-policy":
			lastTerminal = "cache-policy"
			terminals++
			return event("cache-policy-terminal", map[string]any{"original_offset": e.Args[0]})
		}
		return nil
	}
	p.AfterOperation = func(e *WAPBookViewEvent) error {
		if !e.Completed {
			t.Fatal("charge AfterOperation before native result")
		}
		if e.Stage == "parse-int64" {
			parses = append(parses, e.Value.(int64))
		}
		if purchase != nil && e.Stage == "write-sql" {
			offsets := viewPurchaseOriginalOffsets(c.Input)
			return event("write-sql-completed", map[string]any{"result": strconv.FormatInt(e.Value.(int64), 10), "original_offset": offsets[writesStarted-1], "ordinal": writesStarted})
		}
		if stage, details, ok := viewChargeGateOperation(t, e, true); ok {
			return event(stage, details)
		}
		return nil
	}
	p.AfterStore = func(frame *WAPBookViewState, name string, value any, offset int) error {
		if frame != s || stores[offset] != name {
			t.Fatalf("charge actual store left original 25-edge map: %s IL_%04x", name, offset)
		}
		return event("store", map[string]any{"name": name, "original_offset": offset, "value": viewChargeGateValue(t, value)})
	}
	p.Purchase = func(frame *WAPBookViewState, user, ad any, next WAPBookViewPurchaseContinuation) error {
		checkCaller(frame, user, ad)
		if purchase != nil {
			purchaseCalls++
			if next.FirstBLL != main || writesStarted != 1 || !reflect.DeepEqual(next.FirstSQL, viewPurchaseFirstSQL(t, events)) {
				t.Fatal("original first purchase receiver/SQL not retained")
			}
			steps := WAPBookViewPurchaseSteps{Charge: p}
			steps.UpdateSQL = func(receiver any, _ legacy.Text) (int64, error) {
				if receiver != main || writesCompleted >= len(purchase.SQLResults) {
					t.Fatal("purchase UpdateSQL left original main or result inputs")
				}
				value, err := strconv.ParseInt(purchase.SQLResults[writesCompleted], 10, 64)
				writesCompleted++
				return value, err
			}
			steps.FormatNow = func(format legacy.Text) (legacy.Text, error) {
				ticks, err := strconv.ParseInt(purchase.ClockTicks, 10, 64)
				if err != nil {
					return nil, err
				}
				return legacy.FormatCLRPostPurchaseDateZhCN(format, legacy.CLRDateTimeValue{Ticks: ticks, Kind: purchase.ClockKind})
			}
			return LoadWAPBookViewPurchase(frame, user, ad, next, steps)
		}
		if main == nil || lastTerminal != "write-sql" || !reflect.DeepEqual(next.FirstSQL, sql) || next.Resume == nil {
			t.Fatal("purchase did not stop at its actual first-write boundary")
		}
		terminals++
		return &viewChargeGateProbeError{Stage: "write-sql", Terminal: true}
	}
	p.Attachment = func(frame *WAPBookViewState, user, ad any, instance legacy.Text) error {
		checkCaller(frame, user, ad)
		if !reflect.DeepEqual(instance, s.InstanceName) {
			t.Fatal("attachment continuation lost original instance")
		}
		return LoadWAPBookViewAttachment(frame, user, ad, WAPBookViewAttachmentSteps{
			Intrinsics: p,
			Construct: func(got legacy.Text) (any, error) {
				if lastTerminal != "attachment-constructor" || !reflect.DeepEqual(got, instance) || len(parses) != 2 {
					t.Fatal("attachment continuation lost original constructor/config order")
				}
				return nil, &viewChargeGateProbeError{Stage: "attachment-constructor", Terminal: true}
			},
		})
	}
	p.PreNext = func(frame *WAPBookViewState, user, ad, bbs any, ver, lang, url, site, column, id, order legacy.Text) error {
		checkCaller(frame, user, ad)
		if lastTerminal != "pre-next" || bbs != bbsBLL || !reflect.DeepEqual([]any{bbs, ver, lang, url, site, column, id, order}, preNextArgs) {
			t.Fatal("pre-next continuation lost original query arguments/BLL identity")
		}
		return &viewChargeGateProbeError{Stage: "pre-next", Terminal: true}
	}
	p.CachePolicy = func(frame *WAPBookViewState, user, ad any) error {
		checkCaller(frame, user, ad)
		if lastTerminal != "cache-policy" {
			t.Fatal("cache continuation ran before original policy read")
		}
		return &viewChargeGateProbeError{Stage: "cache-policy", Terminal: true}
	}
	err := LoadWAPBookViewChargeGate(s, userBLL, adBLL, p)
	if purchase != nil && (writesStarted != purchase.ExpectedStarted || writesCompleted != purchase.ExpectedCompleted) {
		t.Fatal("original purchase attempted/completed command counts", writesStarted, writesCompleted, purchase)
	}
	if viewChargeGateErrorType(err) != c.Error.Cause || terminals != c.TerminalBoundaries || callbacks != c.TerminalBoundaries+purchaseCalls {
		t.Fatalf("charge original error/boundary accounting: cause=%s terminals=%d callbacks=%d", viewChargeGateErrorType(err), terminals, callbacks)
	}
	if c.TerminalBoundaries == 1 {
		var probe *viewChargeGateProbeError
		if !errors.As(err, &probe) || !probe.Terminal || probe.Stage != c.Error.Terminal {
			t.Fatal("charge did not reach exact original downstream boundary")
		}
	}
	want := c.Events[:len(c.Events)-1]
	if len(events) != len(want) {
		stages := func(events []viewChargeOriginalEvent) []string {
			out := make([]string, len(events))
			for i, e := range events {
				out[i] = e.Stage
			}
			return out
		}
		t.Fatalf("charge original event count: got %d %v; want %d %v", len(events), stages(events), len(want), stages(want))
	}
	for i := range events {
		viewPreludeEqual(t, events[i], want[i], fmt.Sprintf("charge native event %d %s", i, want[i].Stage))
	}
	viewPreludeEqual(t, snapshot(), c.State, "charge complete final fields/inputs/models/Main identity")
}
