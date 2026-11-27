package httpapp

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/dlclark/regexp2"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkDesktopFTBBindingTestOwner(t *testing.T, raw string) *linkDesktopFreeTextBoxStateBinding {
	t.Helper()
	c := &linkDesktopControlState{}
	c.track()
	b := newLinkDesktopFreeTextBoxStateBinding(c)
	b.ID = func() (legacy.Text, error) { return legacy.TextFromString("FreeTextBox1"), nil }
	if err := b.setText(legacy.TextFromString(raw)); err != nil {
		t.Fatal(err)
	}
	return b
}

func linkDesktopFTBBindingTestFlag(t *testing.T, b *linkDesktopFreeTextBoxStateBinding, name string, value any) {
	t.Helper()
	if err := b.Configuration.StateSet(b.Control.Bag, legacy.TextFromString(name), value); err != nil {
		t.Fatal(err)
	}
}

func linkDesktopFTBBindingTestRequest(trace *[]string) linkDesktopFreeTextBoxTextRequest {
	add := func(s string) {
		if trace != nil {
			*trace = append(*trace, s)
		}
	}
	page, request := new(int), new(int)
	server := &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
		add(key.String())
		if key.String() == "HTTP_HOST" {
			return legacy.TextFromString("probe.host.test"), nil
		}
		return legacy.TextFromString("/link/addUser.aspx"), nil
	}}
	query := &linkDesktopPageValueCollection{}
	return linkDesktopFreeTextBoxTextRequest{
		Page: func() (any, error) { add("page"); return page, nil },
		Request: func(p any) (any, error) {
			if p != page {
				panic("wrong Page owner")
			}
			add("request")
			return request, nil
		},
		ServerVariables: func(r any) (*linkDesktopPageValueCollection, error) {
			if r != request {
				panic("wrong Request owner")
			}
			add("server-vars")
			return server, nil
		},
		QueryString: func(r any) (*linkDesktopPageValueCollection, error) {
			if r != request {
				panic("wrong Query owner")
			}
			add("query")
			return query, nil
		},
		CollectionToString: func(q *linkDesktopPageValueCollection) (legacy.Text, error) {
			if q != query {
				panic("wrong collection owner")
			}
			add("to-string")
			return legacy.TextFromString("a=1&b=2"), nil
		},
	}
}

type linkDesktopFTBBindingNativeText struct {
	Null   bool   `json:"is_null"`
	Length int    `json:"length_utf16"`
	Hex    string `json:"utf16_hex"`
}

func (value linkDesktopFTBBindingNativeText) text(t *testing.T) legacy.Text {
	t.Helper()
	data, err := hex.DecodeString(value.Hex)
	if err != nil || len(data) != value.Length*2 {
		t.Fatal("Native UTF16 text fixture differs", err)
	}
	if value.Null {
		if value.Length != 0 {
			t.Fatal("Invalid null fixture")
		}
		return nil
	}
	text := make(legacy.Text, value.Length)
	for i := range text {
		text[i] = binary.BigEndian.Uint16(data[i*2:])
	}
	return text
}

// Test-only engine seam for the four exact saved ASCII-host patterns. This
// does not establish general CLR syntax/culture/exception equivalence and is
// deliberately not supplied as a default production Regex adapter.
func linkDesktopFTBBindingSavedRegex(t *testing.T) func(legacy.Text, legacy.Text, legacy.Text, int32) (legacy.Text, error) {
	t.Helper()
	return func(input, pattern, replacement legacy.Text, options int32) (legacy.Text, error) {
		if options != 1 || !slices.Contains([]string{"HREF=", "HREF=\"", "src=", "src=\""}, replacement.String()) || pattern.String() != replacement.String()+"http://probe.host.test" {
			t.Fatal("Regex seam escaped its saved fixture domain")
		}
		re, err := regexp2.Compile(pattern.String(), regexp2.IgnoreCase)
		if err != nil {
			t.Fatal(err)
		}
		units := make([]rune, len(input))
		for i, unit := range input {
			units[i] = rune(unit)
		}
		match, err := re.FindRunesMatch(units)
		if err != nil {
			t.Fatal(err)
		}
		out, copied := legacy.Text{}, 0
		for match != nil {
			out = append(out, input[copied:match.Index]...)
			out = append(out, replacement...)
			copied = match.Index + match.Length
			match, err = re.FindNextMatch(match)
			if err != nil {
				t.Fatal(err)
			}
		}
		return append(out, input[copied:]...), nil
	}
}

func TestLinkDesktopFTBStateBindingIncrementNativePostDataFlow(t *testing.T) {
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		page, originalPayload := linkDesktopObjectPageFixture(t, profile, "01-get", "__VIEWSTATE")
		edited, editedPayload := linkDesktopObjectPageFixture(t, profile, "03-post-edited", "__VIEWSTATE")
		editor := linkDesktopLoadingEditor(t, page)
		c := &linkDesktopControlState{}
		c.track()
		lifecycle := bindLinkDesktopFreeTextBoxState(auth.LinkDesktopFreeTextBoxLifecycleSteps{}, c)
		styles := &auth.LinkDesktopFreeTextBoxStyleOwner{}
		if err := auth.LinkDesktopFreeTextBoxLoadViewState(lifecycle, styles, editor.First); err != nil {
			t.Fatal(err)
		}
		binding := newLinkDesktopFreeTextBoxStateBinding(c)
		binding.ID = func() (legacy.Text, error) { return legacy.TextFromString("FreeTextBox1"), nil }
		raw, err := binding.rawText()
		if err != nil {
			t.Fatal(err)
		}
		item := c.Bag.Entries[0].Item
		form := &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
			if key.String() != "FreeTextBox1" {
				t.Fatal("Post used wrong ID")
			}
			return slices.Clone(raw), nil
		}}
		changed, err := binding.loadPostData(legacy.TextFromString("ignored-name"), form)
		if err != nil || changed || c.Bag.Entries[0].Item != item {
			t.Fatal("Unchanged postdata rewrote Text", err)
		}
		editor.First, err = auth.LinkDesktopFreeTextBoxSaveViewState(lifecycle, styles)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := encodeLinkDesktopStateObject(page)
		if err != nil || !bytes.Equal(encoded, originalPayload) {
			t.Fatal("Unchanged restored/postdata/save payload differs", err)
		}
		newRaw := linkDesktopLoadingEditor(t, edited).First.(*linkDesktopStateArray).at(0).(*linkDesktopStateList).Items[1].(legacy.Text)
		if slices.Equal(raw, newRaw) {
			t.Fatal("Edited native fixture must actually differ")
		}
		form.Get = func(legacy.Text) (legacy.Text, error) { return slices.Clone(newRaw), nil }
		changed, err = binding.loadPostData(nil, form)
		if err != nil || !changed || c.Bag.Entries[0].Item != item {
			t.Fatal("Edited postdata did not update the same StateItem", err)
		}
		editor.First, err = auth.LinkDesktopFreeTextBoxSaveViewState(lifecycle, styles)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err = encodeLinkDesktopStateObject(page)
		if err != nil || !bytes.Equal(encoded, editedPayload) {
			t.Fatal("Restored/postdata/save native edited payload differs", err)
		}
	}
}

func TestLinkDesktopFTBStateBindingIncrementNativeProcessedText(t *testing.T) {
	for _, profile := range []string{"ie6-canonical-path-first", "netscape7-canonical-path-first", "lynx-canonical-path-first"} {
		for _, stage := range []string{"01-get", "02-post-unchanged", "03-post-edited"} {
			var fixture struct {
				Name   string                          `json:"name"`
				Raw    linkDesktopFTBBindingNativeText `json:"raw"`
				Text   linkDesktopFTBBindingNativeText `json:"text"`
				Server struct {
					Host   string `json:"HTTP_HOST"`
					Script string `json:"SCRIPT_NAME"`
					Query  string `json:"query_string"`
				} `json:"server_variables"`
			}
			readLinkDesktopStateGraphFixture(t, os.Getenv("KELIN_TEST_LINK_CANONICAL_DIR"), profile+"/"+stage+".observations.json", &fixture)
			if fixture.Name != stage || fixture.Server.Host != "probe.host.test" || fixture.Server.Script != "/link/addUser.aspx" || fixture.Server.Query != "a=1&b=2" {
				t.Fatal("Native context fixture differs")
			}
			binding := linkDesktopFTBBindingTestOwner(t, "")
			if err := binding.setText(fixture.Raw.text(t)); err != nil {
				t.Fatal(err)
			}
			request := linkDesktopFTBBindingTestRequest(nil)
			request.DefaultProcessor = auth.LinkDesktopFreeTextBoxPostProcessorSteps{TraceWrite: func(legacy.Text, legacy.Text) error { return nil }, RegexReplace: linkDesktopFTBBindingSavedRegex(t)}
			actual, err := binding.text(request)
			if err != nil || !reflect.DeepEqual(actual, fixture.Text.text(t)) {
				t.Fatalf("%s/%s same-owner processed text differs: %v", profile, stage, err)
			}
			stillRaw, err := binding.rawText()
			if err != nil || !reflect.DeepEqual(stillRaw, fixture.Raw.text(t)) {
				t.Fatal("Processed getter overwrote persisted raw text")
			}
		}
	}
}

func TestLinkDesktopFTBStateBindingIncrementPostDataKeyAndOrdering(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "before")
	trace := []string{}
	b.Control.ViewStateGetter = func() (*linkDesktopStateBag, error) { trace = append(trace, "state"); return b.Control.Bag, nil }
	b.ID = func() (legacy.Text, error) {
		trace = append(trace, "ID")
		return legacy.TextFromString("server-ID"), nil
	}
	form := &linkDesktopPageValueCollection{Get: func(key legacy.Text) (legacy.Text, error) {
		if key.String() != "server-ID" {
			t.Fatal("postDataKey/ClientID incorrectly substituted")
		}
		trace = append(trace, "form")
		return legacy.TextFromString("after"), nil
	}}
	changed, err := b.loadPostData(legacy.TextFromString("not-server-ID"), form)
	if err != nil || !changed || !reflect.DeepEqual(trace, []string{"state", "ID", "form", "state"}) {
		t.Fatal("Original postdata order differs", trace, err)
	}
	trace = nil
	if _, err := b.loadPostData(nil, nil); linkDesktopLoadingFailureType(err) != "System.NullReferenceException" || !reflect.DeepEqual(trace, []string{"state", "ID"}) {
		t.Fatal("Null collection rejected before ID", trace, err)
	}
}

func TestLinkDesktopFTBStateBindingIncrementPostDataFailurePreservesState(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "before")
	marker := errors.New("form read failed")
	form := &linkDesktopPageValueCollection{Get: func(legacy.Text) (legacy.Text, error) { return nil, marker }}
	if _, err := b.loadPostData(nil, form); err != marker {
		t.Fatal(err)
	}
	if raw, _ := b.rawText(); raw.String() != "before" {
		t.Fatal("Failed form read changed Text")
	}
	second := &linkDesktopStateBag{Tracking: true}
	form.Get = func(legacy.Text) (legacy.Text, error) {
		b.Control.Bag = second
		return legacy.TextFromString("after"), nil
	}
	first := b.Control.Bag
	if changed, err := b.loadPostData(nil, form); err != nil || !changed || second.Entries[0].Item.Value.(legacy.Text).String() != "after" || first.Entries[0].Item.Value.(legacy.Text).String() != "before" {
		t.Fatal("Setter did not observe fresh ViewState after form mutation", err)
	}
}

func TestLinkDesktopFTBStateBindingIncrementNullAndEmptyAssignments(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "before")
	form := &linkDesktopPageValueCollection{Get: func(legacy.Text) (legacy.Text, error) { return nil, nil }}
	if changed, err := b.loadPostData(nil, form); err != nil || !changed || b.Control.Bag.Entries[0].Item.Value != nil {
		t.Fatal("Null POST must write tracked null", err)
	}
	if raw, err := b.rawText(); err != nil || raw == nil || len(raw) != 0 {
		t.Fatal("Null persisted Text getter must return nonnull empty")
	}
	if changed, err := b.loadPostData(nil, form); err != nil || !changed {
		t.Fatal("Empty previous.Equals(null) must remain false")
	}
	form.Get = func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, nil }
	if changed, err := b.loadPostData(nil, form); err != nil || changed {
		t.Fatal("Empty previous.Equals(empty) must be true")
	}
	untracked := newLinkDesktopFreeTextBoxStateBinding(&linkDesktopControlState{})
	if err := untracked.setText(nil); err != nil || len(untracked.Control.Bag.Entries) != 0 {
		t.Fatal("Untracked null must not allocate StateItem")
	}
}

func TestLinkDesktopFTBStateBindingIncrementGetterFreshFlagReads(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "raw")
	for _, name := range []string{"RemoveServerNameFromUrls", "ConvertHtmlSymbolsToHtmlCodes", "RemoveScriptNameFromBookmarks"} {
		linkDesktopFTBBindingTestFlag(t, b, name, false)
	}
	trace := []string{}
	original := b.Configuration.StateItem
	b.Configuration.StateItem = func(bag any, key legacy.Text) (any, error) {
		trace = append(trace, key.String())
		return original(bag, key)
	}
	value, err := b.text(linkDesktopFreeTextBoxTextRequest{})
	if err != nil || value.String() != "raw" || !reflect.DeepEqual(trace, []string{"RemoveServerNameFromUrls", "ConvertHtmlSymbolsToHtmlCodes", "RemoveScriptNameFromBookmarks"}) {
		t.Fatal("Initial flag short-circuit order differs", trace, err)
	}
	trace = nil
	linkDesktopFTBBindingTestFlag(t, b, "RemoveServerNameFromUrls", true)
	p := linkDesktopFreeTextBoxTextRequest{NewPostProcessor: func() (*auth.LinkDesktopFreeTextBoxPostProcessor, error) {
		trace = append(trace, "ctor")
		linkDesktopFTBBindingTestFlag(t, b, "RemoveServerNameFromUrls", false)
		return &auth.LinkDesktopFreeTextBoxPostProcessor{}, nil
	}}
	value, err = b.text(p)
	if err != nil || value.String() != "raw" || !reflect.DeepEqual(trace, []string{"RemoveServerNameFromUrls", "ctor", "RemoveScriptNameFromBookmarks", "RemoveServerNameFromUrls", "ConvertHtmlSymbolsToHtmlCodes"}) {
		t.Fatal("Inside-catch flags were cached", trace, err)
	}
}

func TestLinkDesktopFTBStateBindingIncrementGetterRequestChain(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "raw")
	trace := []string{}
	p := linkDesktopFTBBindingTestRequest(&trace)
	p.NewPostProcessor = func() (*auth.LinkDesktopFreeTextBoxPostProcessor, error) {
		trace = append(trace, "ctor")
		return &auth.LinkDesktopFreeTextBoxPostProcessor{
			RemoveBookmarks: func(text, host, script, query legacy.Text) (legacy.Text, error) {
				trace = append(trace, "bookmark:"+query.String())
				return text, nil
			},
			RemoveServer:   func(text, host legacy.Text) (legacy.Text, error) { trace = append(trace, "server"); return text, nil },
			ConvertSymbols: func(text legacy.Text) (legacy.Text, error) { trace = append(trace, "symbols"); return text, nil },
		}, nil
	}
	if _, err := b.text(p); err != nil {
		t.Fatal(err)
	}
	want := []string{"ctor", "page", "request", "server-vars", "HTTP_HOST", "page", "request", "server-vars", "SCRIPT_NAME", "page", "request", "query", "to-string", "bookmark:a=1&b=2", "bookmark:a=1&amp;b=2", "page", "request", "server-vars", "HTTP_HOST", "server", "symbols"}
	if !reflect.DeepEqual(trace, want) {
		t.Fatal("Page/Request/collection chains were cached/reordered", trace)
	}
}

func TestLinkDesktopFTBStateBindingIncrementGetterErrorBoundary(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "raw")
	linkDesktopFTBBindingTestFlag(t, b, "RemoveServerNameFromUrls", int32(1))
	if _, err := b.text(linkDesktopFreeTextBoxTextRequest{}); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("Initial flag cast was incorrectly swallowed")
	}
	linkDesktopFTBBindingTestFlag(t, b, "RemoveServerNameFromUrls", true)
	p := linkDesktopFreeTextBoxTextRequest{NewPostProcessor: func() (*auth.LinkDesktopFreeTextBoxPostProcessor, error) {
		linkDesktopFTBBindingTestFlag(t, b, "RemoveScriptNameFromBookmarks", int32(1))
		return &auth.LinkDesktopFreeTextBoxPostProcessor{}, nil
	}}
	value, err := b.text(p)
	if err != nil || value.String() != "raw" {
		t.Fatal("Inside-catch flag cast did not retain getter local", err)
	}
	linkDesktopFTBBindingTestFlag(t, b, "RemoveScriptNameFromBookmarks", true)
	_ = b.Configuration.StateSet(b.Control.Bag, legacy.TextFromString("Text"), int32(1))
	if _, err := b.text(p); linkDesktopLoadingFailureType(err) != "System.InvalidCastException" {
		t.Fatal("Raw Text cast belongs outside catch")
	}
}

func TestLinkDesktopFTBStateBindingIncrementGetterPartialLocal(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "raw")
	p := linkDesktopFTBBindingTestRequest(nil)
	calls := 0
	failure := error(&auth.LinkDesktopAddUserSaveException{TypeName: "System.ArgumentException", Stage: "second bookmark"})
	p.NewPostProcessor = func() (*auth.LinkDesktopFreeTextBoxPostProcessor, error) {
		return &auth.LinkDesktopFreeTextBoxPostProcessor{RemoveBookmarks: func(text, host, script, query legacy.Text) (legacy.Text, error) {
			calls++
			if calls%2 == 0 {
				return nil, failure
			}
			return legacy.TextFromString("first-committed"), nil
		}}, nil
	}
	value, err := b.text(p)
	if err != nil || value.String() != "first-committed" {
		t.Fatal("Completed first processor result lost", err)
	}
	if raw, _ := b.rawText(); raw.String() != "raw" {
		t.Fatal("Getter local was stored back")
	}
	failure = errors.New("adapter failed")
	if _, err := b.text(p); err != failure {
		t.Fatal("Tool/adapter error silently treated as CLR catch")
	}
}

func TestLinkDesktopFTBStateBindingIncrementGetterFlagsMutatedByProcessor(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "raw")
	p := linkDesktopFTBBindingTestRequest(nil)
	calls := 0
	p.NewPostProcessor = func() (*auth.LinkDesktopFreeTextBoxPostProcessor, error) {
		return &auth.LinkDesktopFreeTextBoxPostProcessor{RemoveBookmarks: func(text, host, script, query legacy.Text) (legacy.Text, error) {
			calls++
			linkDesktopFTBBindingTestFlag(t, b, "RemoveServerNameFromUrls", false)
			linkDesktopFTBBindingTestFlag(t, b, "ConvertHtmlSymbolsToHtmlCodes", false)
			return legacy.TextFromString("bookmark-only"), nil
		}, RemoveServer: func(legacy.Text, legacy.Text) (legacy.Text, error) {
			t.Fatal("Fresh server flag was ignored")
			return nil, nil
		}, ConvertSymbols: func(legacy.Text) (legacy.Text, error) { t.Fatal("Fresh symbols flag was ignored"); return nil, nil }}, nil
	}
	value, err := b.text(p)
	if err != nil || calls != 2 || value.String() != "bookmark-only" {
		t.Fatal("Postprocessor flag mutations not observed", err)
	}
}

func TestLinkDesktopFTBStateBindingIncrementGetterIsReadOnly(t *testing.T) {
	b := linkDesktopFTBBindingTestOwner(t, "raw")
	linkDesktopFTBBindingTestFlag(t, b, "RemoveServerNameFromUrls", false)
	linkDesktopFTBBindingTestFlag(t, b, "RemoveScriptNameFromBookmarks", false)
	b.Control.Bag.setDirty(false)
	item := b.Control.Bag.Entries[0].Item
	p := linkDesktopFreeTextBoxTextRequest{NewPostProcessor: func() (*auth.LinkDesktopFreeTextBoxPostProcessor, error) {
		return &auth.LinkDesktopFreeTextBoxPostProcessor{ConvertSymbols: func(text legacy.Text) (legacy.Text, error) { text[0] = 'X'; return text, nil }}, nil
	}}
	actual, err := b.text(p)
	if err != nil || actual.String() != "Xaw" || item.Dirty || item.Value.(legacy.Text).String() != "raw" || b.Control.Bag.save() != nil {
		t.Fatal("Getter aliased immutable string or dirtied persisted state", err)
	}
}

func TestLinkDesktopFTBStateBindingIncrementNilReceiverAndPending(t *testing.T) {
	var missing *linkDesktopFreeTextBoxStateBinding
	if _, err := missing.text(linkDesktopFreeTextBoxTextRequest{}); linkDesktopLoadingFailureType(err) != "System.NullReferenceException" {
		t.Fatal("Null control receiver not surfaced")
	}
	b := linkDesktopFTBBindingTestOwner(t, "raw")
	if _, err := b.text(linkDesktopFreeTextBoxTextRequest{}); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("Missing Page adapter was swallowed")
	}
	p := linkDesktopFreeTextBoxTextRequest{Page: func() (any, error) { return nil, nil }}
	if value, err := b.text(p); err != nil || value.String() != "raw" {
		t.Fatal("Actual null Page CLR failure not caught", err)
	}
	marker := errors.New("request lookup failed")
	p.Page = func() (any, error) { return nil, marker }
	if _, err := b.text(p); err != marker {
		t.Fatal("Ordinary lookup error was swallowed")
	}
}
