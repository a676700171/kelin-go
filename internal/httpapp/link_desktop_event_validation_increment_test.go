package httpapp

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopEventNativeText struct {
	UTF16 []uint16 `json:"utf16"`
}

func linkDesktopEventText(text *linkDesktopEventNativeText) legacy.Text {
	if text == nil {
		return nil
	}
	return append(legacy.Text{}, text.UTF16...)
}

type linkDesktopEventNativeError struct {
	Types []string `json:"types"`
	MAC   bool     `json:"mac"`
}
type linkDesktopEventNativeCache struct {
	Cached bool                        `json:"cached"`
	Text   *linkDesktopEventNativeText `json:"text"`
}
type linkDesktopEventNativeSnapshot struct {
	Loaded     bool    `json:"loaded"`
	References []int32 `json:"references"`
	Keys       []int32 `json:"table_keys"`
	Count      int     `json:"table_count"`
}
type linkDesktopEventNativeEntry struct {
	ID       *linkDesktopEventNativeText `json:"id"`
	Argument *linkDesktopEventNativeText `json:"argument"`
	Hash     int32                       `json:"hash"`
}
type linkDesktopEventNativeFlow struct {
	Mode           int                            `json:"mode"`
	Label          string                         `json:"label"`
	Number         int32                          `json:"number"`
	Wire           string                         `json:"wire"`
	ViewState      string                         `json:"view_state"`
	Modifier       string                         `json:"modifier"`
	Events         []linkDesktopEventNativeEntry  `json:"events"`
	Generated      linkDesktopEventNativeSnapshot `json:"generated"`
	GeneratedField string                         `json:"generated_field"`
	EventState     string                         `json:"event_state"`
	Hidden         string                         `json:"hidden"`
	Error          *linkDesktopEventNativeError   `json:"error"`
	First          linkDesktopEventNativeSnapshot `json:"after_first"`
	SecondError    *linkDesktopEventNativeError   `json:"second_error"`
	Second         linkDesktopEventNativeSnapshot `json:"after_second"`
	Cache          linkDesktopEventNativeCache    `json:"view_cache"`
	CallbackField  string                         `json:"callback_field"`
}
type linkDesktopEventNativeCacheCase struct {
	Mode        int                          `json:"mode"`
	Count       *linkDesktopEventNativeText  `json:"count"`
	Error       *linkDesktopEventNativeError `json:"error"`
	Text        *linkDesktopEventNativeText  `json:"text"`
	First       linkDesktopEventNativeCache  `json:"after_first"`
	SecondError *linkDesktopEventNativeError `json:"second_error"`
	Again       *linkDesktopEventNativeText  `json:"again"`
	Second      linkDesktopEventNativeCache  `json:"after_second"`
	Trace       []string                     `json:"trace"`
}
type linkDesktopEventNative struct {
	Complete      bool   `json:"complete"`
	Public        bool   `json:"public_fixture_keys"`
	Live          bool   `json:"live_keys_read"`
	Requests      int    `json:"page_requests"`
	Phase         string `json:"phase"`
	ValidationKey string `json:"validation_key"`
	DecryptionKey string `json:"decryption_key"`
	Hashes        []struct {
		Text  *linkDesktopEventNativeText  `json:"text"`
		Hash  *int32                       `json:"hash"`
		Error *linkDesktopEventNativeError `json:"error"`
	} `json:"hashes"`
	Flows  []linkDesktopEventNativeFlow      `json:"flows"`
	Caches []linkDesktopEventNativeCacheCase `json:"caches"`
	Gates  struct {
		Early       *linkDesktopEventNativeError   `json:"too_early"`
		Disabled    linkDesktopEventNativeSnapshot `json:"disabled"`
		NullOptions *linkDesktopEventNativeError   `json:"null_options"`
		Callback    linkDesktopEventNativeSnapshot `json:"callback_empty"`
		Field       string                         `json:"callback_field"`
	} `json:"gates"`
}

func linkDesktopEventTestNative(t *testing.T) *linkDesktopEventNative {
	t.Helper()
	dir := os.Getenv("KELIN_TEST_LINK_EVENT_NATIVE_DIR")
	if dir == "" {
		t.Fatal("Requires NEW complete CLR2 event oracle; never skip or replay old states")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f linkDesktopEventNative
	if err := json.Unmarshal(raw, &f); err != nil || !f.Complete || !f.Public || f.Live || f.Requests != 0 || f.Phase != "complete" || len(f.Hashes) != 13 || len(f.Flows) != 10 || len(f.Caches) != 9 {
		t.Fatal("New native event fixture incomplete", err)
	}
	return &f
}

func linkDesktopEventTestError(t *testing.T, err error, expected *linkDesktopEventNativeError) {
	t.Helper()
	if expected == nil {
		if err != nil {
			t.Fatal("Unexpected framework failure", err)
		}
		return
	}
	var types []string
	mac := false
	switch value := err.(type) {
	case *linkDesktopPageFrameworkFailure:
		types = []string{value.Type}
	case *linkDesktopEventStateError:
		types = []string{"System.Web.HttpException", "System.Web.UI.ViewStateException"}
	case *linkDesktopObjectFormatterMACError:
		types = []string{"System.Web.HttpException", "System.Web.UI.ViewStateException"}
		mac = value.Inner.MACValidation
	default:
		t.Fatal("Missing/unqualified framework exception", err)
	}
	if !reflect.DeepEqual(types, expected.Types) || mac != expected.MAC {
		t.Fatal("Actual CLR exception graph differs", types, mac, expected)
	}
}

func linkDesktopEventTestPage(t *testing.T, f *linkDesktopEventNative, row *linkDesktopEventNativeFlow) (*linkDesktopEventValidationPage, *linkDesktopEventValidation) {
	t.Helper()
	o := linkDesktopPersisterTestOwner(t)
	p := linkDesktopPersisterTestPage(t, o)
	owner, err := newLinkDesktopEventValidationOwner(o)
	if err != nil {
		t.Fatal(err)
	}
	page, err := owner.bindPage(p)
	if err != nil {
		t.Fatal(err)
	}
	vk, _ := hex.DecodeString(f.ValidationKey)
	dk, _ := hex.DecodeString(f.DecryptionKey)
	keys, err := newLinkDesktopMachineKey(1, vk, dk, "AES", 1, false)
	if err != nil {
		t.Fatal(err)
	}
	modifier, err := hex.DecodeString(row.Modifier)
	if err != nil || len(modifier) != 4 {
		t.Fatal("Requires actual SERVER fixture modifier", err)
	}
	// Declared native server identifier provider, not a client generator or a
	// replacement for the still-pending original deployment's invariant hash.
	policy := &linkDesktopObjectFormatterPage{Page: p, Keys: keys, RequiresEncryption: func() (bool, error) { return false, nil }, ContainsEncrypted: func() (bool, error) { return false, nil }, EnableMAC: func() (bool, error) { return true, nil }, ClientIdentifier: func() (uint32, error) { return binary.LittleEndian.Uint32(modifier), nil }, ViewStateUserKey: func() (legacy.Text, error) { return nil, nil }}
	if err := bindLinkDesktopPageObjectFormatter(p, policy); err != nil {
		t.Fatal(err)
	}
	p.RequestValues = func() (any, error) { return nil, nil }
	page.ShouldSuppressMAC = func(error) (bool, error) { return false, nil }
	e, err := page.clientScript()
	if err != nil {
		t.Fatal(err)
	}
	return page, e
}

func linkDesktopEventTestReady(t *testing.T, p *linkDesktopEventValidationPage) {
	t.Helper()
	r := p.Persister.ControlState.Page.Control.Runtime
	r.VisibleGetter = func() (bool, error) { return true, nil }
	r.EnsureChildren = func() error { return nil }
	r.OnPreRender = func() error { return nil }
	if err := r.preRender(); err != nil {
		t.Fatal(err)
	}
	if r.Life.Loading.Node.Control.State != 6 {
		t.Fatal("Actual shared PreRender state did not commit")
	}
}

func linkDesktopEventTestSnapshot(t *testing.T, e *linkDesktopEventValidation, n linkDesktopEventNativeSnapshot) {
	t.Helper()
	var refs []int32
	if e.ValidReferences != nil {
		refs = make([]int32, 0, len(e.ValidReferences.Items))
		for _, item := range e.ValidReferences.Items {
			value, ok := item.(int32)
			if !ok {
				t.Fatal("Non Int32 registered event")
			}
			refs = append(refs, value)
		}
	}
	count := -1
	var keys []int32
	if e.ValidatedEventTable != nil {
		count = len(e.ValidatedEventTable)
		keys = make([]int32, 0, count)
		for key := range e.ValidatedEventTable {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	}
	if e.FieldLoaded != n.Loaded || count != n.Count || !reflect.DeepEqual(refs, n.References) || !reflect.DeepEqual(keys, n.Keys) {
		t.Fatal("Native registration/table/partial snapshot differs", e.FieldLoaded, count, refs, keys, n)
	}
}

func linkDesktopEventTestTarget(p *linkDesktopEventValidationPage, row *linkDesktopEventNativeFlow) {
	p.Callback = row.Mode == 7
	p.Persister.RequestValues = func() (any, error) {
		return &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
			switch key.String() {
			case "__VIEWSTATE":
				if row.Mode == 2 {
					return legacy.TextFromString("different-event-body-2"), nil
				}
				return legacy.TextFromString(row.ViewState), nil
			case "__EVENTVALIDATION":
				if row.Mode == 1 {
					return nil, nil
				}
				return legacy.TextFromString(row.EventState), nil
			}
			return nil, nil
		}}, nil
	}
}

func TestLinkDesktopEventValidationIncrementHashCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for _, row := range f.Hashes {
		got, err := linkDesktopEventStringHash(linkDesktopEventText(row.Text))
		linkDesktopEventTestError(t, err, row.Error)
		if row.Hash != nil && got != *row.Hash {
			t.Fatal("Actual signed/padded UTF16 StringUtil hash", got, *row.Hash)
		}
	}
}
func TestLinkDesktopEventValidationIncrementKeysCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for _, row := range f.Flows {
		for _, entry := range row.Events {
			hash, err := linkDesktopEventHashKey(linkDesktopEventText(entry.ID), linkDesktopEventText(entry.Argument))
			if err != nil || hash != entry.Hash {
				t.Fatal("Actual ComputeHashKey", hash, entry.Hash, err)
			}
		}
	}
}
func TestLinkDesktopEventValidationIncrementHiddenBodyAndWireCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for i := range f.Flows {
		row := &f.Flows[i]
		p, _ := linkDesktopEventTestPage(t, f, row)
		h := linkDesktopPersisterTestHidden(t, p.Persister)
		h.ViewState = legacy.TextFromString(row.Label)
		h.ControlState = row.Number
		if err := h.Save(); err != nil {
			t.Fatal(err)
		}
		wire, err := encodeLinkDesktopStateObject(&linkDesktopStatePair{First: h.ViewState, Second: h.ControlState})
		expected, _ := hex.DecodeString(row.Wire)
		if err != nil || !bytes.Equal(wire, expected) || p.Persister.ClientState.String() != row.ViewState {
			t.Fatal("Actual shared HiddenField Pair/MAC/native body", err)
		}
	}
}
func TestLinkDesktopEventValidationIncrementGeneratedFieldCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for i := range f.Flows {
		row := &f.Flows[i]
		p, e := linkDesktopEventTestPage(t, f, row)
		p.Persister.ClientState = legacy.TextFromString(row.ViewState)
		linkDesktopEventTestReady(t, p)
		for _, entry := range row.Events {
			if err := e.register(linkDesktopEventText(entry.ID), linkDesktopEventText(entry.Argument)); err != nil {
				t.Fatal(err)
			}
		}
		linkDesktopEventTestSnapshot(t, e, row.Generated)
		field, err := e.fieldValue()
		if err != nil || field.String() != row.GeneratedField {
			t.Fatal("Actual ArrayList event field", err)
		}
		if row.Mode == 8 {
			if err := e.registerHidden(legacy.TextFromString("__EVENTVALIDATION"), legacy.TextFromString("first-hidden-event-fixture")); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.saveField(); err != nil {
			t.Fatal(err)
		}
		if len(e.HiddenFields) != 1 || e.HiddenFields[0].Value.String() != row.Hidden {
			t.Fatal("Actual saved hidden field first wins")
		}
	}
}
func TestLinkDesktopEventValidationIncrementValidateAndCacheCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for i := range f.Flows {
		row := &f.Flows[i]
		p, e := linkDesktopEventTestPage(t, f, row)
		linkDesktopEventTestTarget(p, row)
		id := linkDesktopEventText(row.Events[0].ID)
		argument := linkDesktopEventText(row.Events[0].Argument)
		linkDesktopEventTestError(t, e.validate(id, argument), row.Error)
		linkDesktopEventTestSnapshot(t, e, row.First)
		linkDesktopEventTestError(t, e.validate(id, argument), row.SecondError)
		if row.Mode != 7 {
			linkDesktopEventTestSnapshot(t, e, row.Second)
		}
		if p.CachedRequestViewState != row.Cache.Cached || !reflect.DeepEqual(p.RequestViewState, linkDesktopEventText(row.Cache.Text)) {
			t.Fatal("Actual same-owner request cache")
		}
	}
}
func TestLinkDesktopEventValidationIncrementViewStateSplitCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for _, row := range f.Caches {
		p, _ := linkDesktopEventTestPage(t, f, &f.Flows[0])
		p.MaxPageStateFieldLength = 4
		if row.Mode == 0 || row.Mode == 7 || row.Mode == 8 {
			p.MaxPageStateFieldLength = -1
		}
		trace := []string{}
		throw := row.Mode == 7
		p.Persister.RequestValues = func() (any, error) {
			return &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
				name := key.String()
				trace = append(trace, name)
				if name == "__VIEWSTATEFIELDCOUNT" {
					return linkDesktopEventText(row.Count), nil
				}
				if name == "__VIEWSTATE" {
					if throw {
						throw = false
						return nil, linkDesktopStateFailure("InvalidOperationException", "new event view getter fixture")
					}
					if row.Mode == 8 {
						return nil, nil
					}
					return legacy.TextFromString("cache-event-" + strconv.Itoa(row.Mode) + "-a"), nil
				}
				if name == "__VIEWSTATE1" {
					if row.Mode == 6 {
						return nil, nil
					}
					return legacy.TextFromString("cache-event-" + strconv.Itoa(row.Mode) + "-b"), nil
				}
				if name == "__VIEWSTATE2" {
					return legacy.TextFromString("cache-event-" + strconv.Itoa(row.Mode) + "-c"), nil
				}
				return nil, nil
			}}, nil
		}
		text, err := p.Persister.RequestViewState()
		linkDesktopEventTestError(t, err, row.Error)
		if !reflect.DeepEqual(text, linkDesktopEventText(row.Text)) || p.CachedRequestViewState != row.First.Cached || !reflect.DeepEqual(p.RequestViewState, linkDesktopEventText(row.First.Text)) {
			t.Fatal("Actual first request split/cache", row.Mode)
		}
		again, err := p.Persister.RequestViewState()
		linkDesktopEventTestError(t, err, row.SecondError)
		if !reflect.DeepEqual(again, linkDesktopEventText(row.Again)) || p.CachedRequestViewState != row.Second.Cached || !reflect.DeepEqual(p.RequestViewState, linkDesktopEventText(row.Second.Text)) || !reflect.DeepEqual(trace, row.Trace) {
			t.Fatal("Actual cache partial commit/retry/get order", row.Mode, trace, row.Trace)
		}
	}
}
func TestLinkDesktopEventValidationIncrementEarlyAndDisabledCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	p, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
	p.Persister.ControlState.Page.Control.Runtime.Life.Loading.Node.Control.State = 0
	linkDesktopEventTestError(t, e.register(legacy.TextFromString("early_event_20261114"), legacy.TextFromString("new_arg")), f.Gates.Early)
	if err := e.register(nil, legacy.TextFromString("ignored_event_arg")); err != nil {
		t.Fatal(err)
	}
	p.Enabled = false
	if err := e.validate(nil, legacy.TextFromString("ignored_event_arg")); err != nil {
		t.Fatal(err)
	}
	linkDesktopEventTestSnapshot(t, e, f.Gates.Disabled)
	linkDesktopEventTestError(t, e.registerOptions(nil), f.Gates.NullOptions)
}
func TestLinkDesktopEventValidationIncrementCallbackCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	row := &f.Flows[7]
	p, e := linkDesktopEventTestPage(t, f, row)
	linkDesktopEventTestTarget(p, row)
	if err := e.validate(linkDesktopEventText(row.Events[0].ID), legacy.Text{}); err != nil {
		t.Fatal(err)
	}
	old := e.ValidReferences
	if err := e.register(legacy.TextFromString("callback_event_7"), legacy.TextFromString("callback_value_7")); err != nil {
		t.Fatal(err)
	}
	if e.ValidReferences != old {
		t.Fatal("Callback replaced loaded ArrayList identity")
	}
	linkDesktopEventTestSnapshot(t, e, row.Second)
	field, err := e.fieldValue()
	if err != nil || field.String() != row.CallbackField {
		t.Fatal("Actual callback echo field", err)
	}
	empty, other := linkDesktopEventTestPage(t, f, &f.Flows[0])
	empty.Callback = true
	if err := other.register(legacy.TextFromString("empty_callback_event"), legacy.TextFromString("new_empty_callback_argument")); err != nil {
		t.Fatal(err)
	}
	linkDesktopEventTestSnapshot(t, other, f.Gates.Callback)
	field, err = other.fieldValue()
	if err != nil || field.String() != f.Gates.Field {
		t.Fatal("Native callback without incoming header", err)
	}
}
func TestLinkDesktopEventValidationIncrementPartialTableCommitCLR(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for _, mode := range []int{4, 5} {
		row := &f.Flows[mode]
		p, e := linkDesktopEventTestPage(t, f, row)
		linkDesktopEventTestTarget(p, row)
		id := linkDesktopEventText(row.Events[0].ID)
		linkDesktopEventTestError(t, e.validate(id, legacy.Text{}), row.Error)
		if !e.FieldLoaded || len(e.ValidatedEventTable) != 1 {
			t.Fatal("Original unbox failure was rolled back")
		}
		if err := e.validate(id, legacy.Text{}); err != nil {
			t.Fatal("Original partial table membership lost", err)
		}
	}
}
func TestLinkDesktopEventValidationIncrementOwnerAndLazyCache(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	p, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
	again, err := p.clientScript()
	if err != nil || again != e || e.Page != p {
		t.Fatal("Same Page client cache")
	}
	if _, err := p.Owner.bindPage(p.Persister); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Owner/getter duplicate overwritten")
	}
	other := linkDesktopPersisterTestOwner(t)
	foreign := linkDesktopPersisterTestPage(t, other)
	if _, err := p.Owner.bindPage(foreign); !errors.Is(err, errLinkDesktopStateObjectPending) || foreign.RequestViewState != nil {
		t.Fatal("Foreign Page owner overwritten")
	}
}
func TestLinkDesktopEventValidationIncrementHiddenFirstWins(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	_, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
	for _, text := range []legacy.Text{nil, legacy.TextFromString("second")} {
		if err := e.registerHidden(legacy.Text{}, text); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.HiddenFields) != 1 || e.HiddenFields[0].Name == nil || e.HiddenFields[0].Value != nil {
		t.Fatal("ListDictionary empty key/null/first value")
	}
	linkDesktopEventTestError(t, e.registerHidden(nil, legacy.Text{}), &linkDesktopEventNativeError{Types: []string{"System.ArgumentNullException"}})
	e.Page.Persister.CreateFormatter = nil
	if err := e.saveField(); err != nil {
		t.Fatal("Empty refs requested formatter", err)
	}
}
func TestLinkDesktopEventValidationIncrementPartialCachingCommit(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	p, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
	linkDesktopEventTestReady(t, p)
	calls := []string{}
	stack := &linkDesktopEventCachingStack{}
	stack.Items = []*linkDesktopEventCachingControl{{RegisterEvent: func(legacy.Text, legacy.Text) error { calls = append(calls, "bottom"); return nil }}, {RegisterEvent: func(legacy.Text, legacy.Text) error { calls = append(calls, "top"); stack.Version++; return nil }}}
	p.PartialCaching = stack
	linkDesktopEventTestError(t, e.register(legacy.TextFromString("partial_cache_ev"), legacy.TextFromString("arg_new")), &linkDesktopEventNativeError{Types: []string{"System.InvalidOperationException"}})
	if !slices.Equal(calls, []string{"top"}) || len(e.ValidReferences.Items) != 2 {
		t.Fatal("Stack version failure lost own registration/order")
	}
}
func TestLinkDesktopEventValidationIncrementOptionsOrder(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	p, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
	p.Enabled = false
	r := p.Persister.ControlState.Page.Control.Runtime
	calls := []string{}
	r.UniqueIDGetter = func() (legacy.Text, error) {
		calls = append(calls, "id")
		return legacy.TextFromString("ev_options_new"), nil
	}
	options := &linkDesktopEventOptions{Control: func() (*linkDesktopControlRuntime, error) { calls = append(calls, "target"); return r, nil }, Argument: func() (legacy.Text, error) {
		calls = append(calls, "argument")
		return legacy.TextFromString("option_arg_new"), nil
	}}
	if err := e.registerOptions(options); err != nil || !slices.Equal(calls, []string{"target", "id", "argument"}) {
		t.Fatal("Original options evaluation before disabled gate", calls, err)
	}
}
func TestLinkDesktopEventValidationIncrementMACFailureBranches(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	for _, suppress := range []bool{false, true} {
		p, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
		row := f.Flows[0]
		row.EventState = "A" + row.EventState[1:]
		linkDesktopEventTestTarget(p, &row)
		p.ShouldSuppressMAC = func(err error) (bool, error) {
			failure, ok := err.(*linkDesktopObjectFormatterMACError)
			if !ok || !failure.Inner.MACValidation {
				t.Fatal("Unauthenticated bytes reached event graph")
			}
			return suppress, nil
		}
		err := e.validate(linkDesktopEventText(row.Events[0].ID), legacy.Text{})
		if suppress {
			linkDesktopEventTestError(t, err, &linkDesktopEventNativeError{Types: []string{"System.ArgumentException"}})
		} else {
			linkDesktopEventTestError(t, err, &linkDesktopEventNativeError{Types: []string{"System.Web.HttpException", "System.Web.UI.ViewStateException"}})
		}
		if !e.FieldLoaded || e.ValidatedEventTable != nil {
			t.Fatal("MAC failure commit")
		}
	}
}
func TestLinkDesktopEventValidationIncrementLoadFlagCommit(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	p, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
	gets := 0
	p.Persister.RequestValues = func() (any, error) {
		return &linkDesktopPageValueCollection{Get: func(legacy.Text) (legacy.Text, error) {
			gets++
			return nil, linkDesktopStateFailure("InvalidOperationException", "new EV getter failure")
		}}, nil
	}
	id := legacy.TextFromString("get_failure_ev")
	linkDesktopEventTestError(t, e.validate(id, legacy.Text{}), &linkDesktopEventNativeError{Types: []string{"System.InvalidOperationException"}})
	linkDesktopEventTestError(t, e.validate(id, legacy.Text{}), &linkDesktopEventNativeError{Types: []string{"System.ArgumentException"}})
	if gets != 1 || !e.FieldLoaded {
		t.Fatal("FieldLoaded getter failure was retried")
	}
}
func TestLinkDesktopEventValidationIncrementMissingBindings(t *testing.T) {
	f := linkDesktopEventTestNative(t)
	p, e := linkDesktopEventTestPage(t, f, &f.Flows[0])
	e.ValidReferences = &linkDesktopStateList{Items: []any{int32(42)}}
	p.Persister.CreateFormatter = nil
	if _, err := e.fieldValue(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing formatter substituted", err)
	}
	p.Persister.RequestValues = func() (any, error) { return &struct{}{}, nil }
	if _, err := p.Persister.RequestViewState(); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Unknown collection substituted", err)
	}
}
