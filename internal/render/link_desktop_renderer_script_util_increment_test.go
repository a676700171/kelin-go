package render

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopRendererScriptUtilAssertText(t *testing.T, got, want legacy.Text) {
	t.Helper()
	if (got == nil) != (want == nil) || !slices.Equal(got, want) {
		t.Fatalf("UTF16 result got=%#v want=%#v", got, want)
	}
}

func TestLinkDesktopRendererScriptSemiColonNullEmptyUnchanged(t *testing.T) {
	for _, input := range []legacy.Text{nil, {}, {';'}, {';', ';'}} {
		got, err := EnsureLinkDesktopRendererScriptSemiColon(input)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererScriptUtilAssertText(t, got, input)
		if len(input) != 0 && &got[0] != &input[0] {
			t.Fatal("unchanged branch copied the input")
		}
	}
}

func TestLinkDesktopRendererScriptSemiColonOnlyLastUnit(t *testing.T) {
	for _, vector := range []struct{ input, want string }{
		{"run()", "run();"}, {"run(); ", "run(); ;"},
		{"run();\r\n", "run();\r\n;"}, {" ", " ;"},
		{"javascript:run()", "javascript:run();"},
	} {
		got, err := EnsureLinkDesktopRendererScriptSemiColon(legacy.TextFromString(vector.input))
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererScriptUtilAssertText(t, got, legacy.TextFromString(vector.want))
	}
}

func TestLinkDesktopRendererScriptSemiColonUTF16FreshConcat(t *testing.T) {
	backing := legacy.Text{0xd800, 0, 0xdc00, 0x7777}
	input := backing[:3]
	got, err := EnsureLinkDesktopRendererScriptSemiColon(input)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererScriptUtilAssertText(t, got, legacy.Text{0xd800, 0, 0xdc00, ';'})
	if backing[3] != 0x7777 || &got[0] == &input[0] {
		t.Fatal("concat reused or mutated caller capacity")
	}
}

func TestLinkDesktopRendererScriptMergeNonemptyFirstSkipsHosts(t *testing.T) {
	p := LinkDesktopRendererScriptMergeSteps{
		TrimStart: func(legacy.Text, legacy.Text) (legacy.Text, error) {
			t.Fatal("nonempty-first branch called TrimStart")
			return nil, nil
		},
		StartsWith: func(legacy.Text, legacy.Text, int32) (bool, error) {
			t.Fatal("nonempty-first branch called StartsWith")
			return false, nil
		},
	}
	got, err := MergeLinkDesktopRendererScript(legacy.TextFromString("run()"), legacy.TextFromString("next()"), p)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererScriptUtilAssertText(t, got, legacy.TextFromString("run()next()"))
}

func TestLinkDesktopRendererScriptMergeNonemptyFirstNullUTF16(t *testing.T) {
	first := legacy.Text{0xd800, 0}
	for _, second := range []legacy.Text{nil, {}, {0xdc00, ';'}} {
		got, err := MergeLinkDesktopRendererScript(first, second, LinkDesktopRendererScriptMergeSteps{})
		if err != nil {
			t.Fatal(err)
		}
		want := append(append(legacy.Text{}, first...), second...)
		linkDesktopRendererScriptUtilAssertText(t, got, want)
		if &got[0] == &first[0] {
			t.Fatal("concat alias")
		}
	}
}

func TestLinkDesktopRendererScriptMergePrefixPreservesUntrimmedSecond(t *testing.T) {
	second := legacy.TextFromString(" \tjavascript:run()")
	trimmed := second[2:]
	var calls []string
	p := LinkDesktopRendererScriptMergeSteps{
		TrimStart: func(value, trimChars legacy.Text) (legacy.Text, error) {
			calls = append(calls, "trim")
			linkDesktopRendererScriptUtilAssertText(t, value, second)
			if trimChars == nil || len(trimChars) != 0 {
				t.Fatal("expected newly supplied nonnull empty Char[]")
			}
			return trimmed, nil
		},
		StartsWith: func(value, prefix legacy.Text, comparison int32) (bool, error) {
			calls = append(calls, "prefix")
			linkDesktopRendererScriptUtilAssertText(t, value, trimmed)
			linkDesktopRendererScriptUtilAssertText(t, prefix, legacy.TextFromString("javascript:"))
			if comparison != 4 {
				t.Fatal("expected original comparison operand4")
			}
			return true, nil
		},
	}
	for _, first := range []legacy.Text{nil, {}} {
		calls = nil
		got, err := MergeLinkDesktopRendererScript(first, second, p)
		if err != nil {
			t.Fatal(err)
		}
		linkDesktopRendererScriptUtilAssertText(t, got, second)
		if &got[0] != &second[0] || !slices.Equal(calls, []string{"trim", "prefix"}) {
			t.Fatal("wrong returned identity or call order")
		}
	}
}

func TestLinkDesktopRendererScriptMergeMissingPrefixUsesRawSecond(t *testing.T) {
	second := legacy.Text{0x20, 0xd800, 0, 0xdc00}
	p := LinkDesktopRendererScriptMergeSteps{
		TrimStart: func(legacy.Text, legacy.Text) (legacy.Text, error) { return second[1:], nil },
		StartsWith: func(value, _ legacy.Text, _ int32) (bool, error) {
			linkDesktopRendererScriptUtilAssertText(t, value, second[1:])
			return false, nil
		},
	}
	got, err := MergeLinkDesktopRendererScript(nil, second, p)
	if err != nil {
		t.Fatal(err)
	}
	want := append(legacy.TextFromString("javascript:"), second...)
	linkDesktopRendererScriptUtilAssertText(t, got, want)
}

func TestLinkDesktopRendererScriptMergeEmptySecondStillCallsHosts(t *testing.T) {
	var calls []string
	p := LinkDesktopRendererScriptMergeSteps{
		TrimStart: func(value, _ legacy.Text) (legacy.Text, error) {
			calls = append(calls, "trim")
			linkDesktopRendererScriptUtilAssertText(t, value, legacy.Text{})
			return value, nil
		},
		StartsWith: func(legacy.Text, legacy.Text, int32) (bool, error) {
			calls = append(calls, "prefix")
			return false, nil
		},
	}
	got, err := MergeLinkDesktopRendererScript(nil, legacy.Text{}, p)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererScriptUtilAssertText(t, got, legacy.TextFromString("javascript:"))
	if !slices.Equal(calls, []string{"trim", "prefix"}) {
		t.Fatal("empty second was optimized away")
	}
}

func TestLinkDesktopRendererScriptMergeNullSecondHostFailure(t *testing.T) {
	throw := errors.New("declared synthetic CLR null receiver throw")
	p := LinkDesktopRendererScriptMergeSteps{
		TrimStart: func(value, chars legacy.Text) (legacy.Text, error) {
			if value != nil || chars == nil || len(chars) != 0 {
				t.Fatal("null receiver or Char[] changed")
			}
			return nil, throw
		},
		StartsWith: func(legacy.Text, legacy.Text, int32) (bool, error) {
			t.Fatal("continued after trim failure")
			return false, nil
		},
	}
	got, err := MergeLinkDesktopRendererScript(nil, nil, p)
	if got != nil || err != throw {
		t.Fatalf("got=%#v error=%v", got, err)
	}
}

func TestLinkDesktopRendererScriptMergePrefixFailurePreservesEarlierEffect(t *testing.T) {
	throw := errors.New("declared synthetic prefix throw")
	trimCalls := 0
	p := LinkDesktopRendererScriptMergeSteps{
		TrimStart: func(value, _ legacy.Text) (legacy.Text, error) {
			trimCalls++
			return value, nil
		},
		StartsWith: func(legacy.Text, legacy.Text, int32) (bool, error) { return false, throw },
	}
	got, err := MergeLinkDesktopRendererScript(nil, legacy.TextFromString("next()"), p)
	if got != nil || err != throw || trimCalls != 1 {
		t.Fatalf("got=%#v error=%v trimCalls=%d", got, err, trimCalls)
	}
}

func TestLinkDesktopRendererScriptMergePendingOnlyOnExecutedHost(t *testing.T) {
	got, err := MergeLinkDesktopRendererScript(nil, legacy.TextFromString("next()"), LinkDesktopRendererScriptMergeSteps{})
	if got != nil || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
		t.Fatal("missing trim host must be pending")
	}
	trimCalls := 0
	p := LinkDesktopRendererScriptMergeSteps{TrimStart: func(value, _ legacy.Text) (legacy.Text, error) {
		trimCalls++
		return value, nil
	}}
	got, err = MergeLinkDesktopRendererScript(nil, legacy.TextFromString("next()"), p)
	if got != nil || !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || trimCalls != 1 {
		t.Fatal("missing prefix host did not preserve trim prefix")
	}
}

func TestLinkDesktopRendererScriptMergeBindingKeepsExactHosts(t *testing.T) {
	second := legacy.TextFromString("JAVASCRIPT:next()")
	var calls []string
	merge := LinkDesktopRendererScriptMergeBinding(LinkDesktopRendererScriptMergeSteps{
		TrimStart: func(value, _ legacy.Text) (legacy.Text, error) {
			calls = append(calls, "trim")
			return value, nil
		},
		StartsWith: func(value, prefix legacy.Text, comparison int32) (bool, error) {
			calls = append(calls, "prefix")
			linkDesktopRendererScriptUtilAssertText(t, value, second)
			linkDesktopRendererScriptUtilAssertText(t, prefix, legacy.TextFromString("javascript:"))
			if comparison != 4 {
				t.Fatal("comparison changed")
			}
			return false, nil
		},
	})
	got, err := merge(nil, second)
	if err != nil {
		t.Fatal(err)
	}
	linkDesktopRendererScriptUtilAssertText(t, got, legacy.TextFromString("javascript:JAVASCRIPT:next()"))
	if !slices.Equal(calls, []string{"trim", "prefix"}) {
		t.Fatal("binding replaced hosts")
	}
}
