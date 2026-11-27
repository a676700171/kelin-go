package render

import "kelin-go/internal/legacy"

// CLR2 TrimStart(empty Char[]) and StartsWith(StringComparison.Ordinal) stay
// explicit hosts; Go's Unicode whitespace table is not a CLR2 substitute.
type LinkDesktopRendererScriptMergeSteps struct {
	TrimStart  func(value, trimChars legacy.Text) (legacy.Text, error)
	StartsWith func(value, prefix legacy.Text, comparison int32) (bool, error)
}

// Original Util.EnsureEndWithSemiColon RVA963460/41 checks only the final UTF16
// code unit. Null, empty and already-terminated strings return unchanged.
func EnsureLinkDesktopRendererScriptSemiColon(value legacy.Text) (legacy.Text, error) {
	if len(value) == 0 || value[len(value)-1] == ';' {
		return value, nil
	}
	out := make(legacy.Text, len(value)+1)
	copy(out, value)
	out[len(value)] = ';'
	return out, nil
}

func linkDesktopRendererScriptConcat(first, second legacy.Text) legacy.Text {
	out := make(legacy.Text, len(first)+len(second))
	copy(out, first)
	copy(out[len(first):], second)
	return out
}

// Original Util.MergeScript RVA963513/55: a nonempty first string concatenates
// immediately. Otherwise only the prefix check trims;the returned second
// string retains its original whitespace and UTF16 units. No semicolon stage.
func MergeLinkDesktopRendererScript(first, second legacy.Text, p LinkDesktopRendererScriptMergeSteps) (legacy.Text, error) {
	if len(first) != 0 {
		return linkDesktopRendererScriptConcat(first, second), nil
	}
	if p.TrimStart == nil {
		return nil, linkDesktopStandardControlPending("Util.MergeScript callvirt String.TrimStart(empty Char[])")
	}
	trimmed, err := p.TrimStart(second, legacy.Text{})
	if err != nil {
		return nil, err
	}
	if p.StartsWith == nil {
		return nil, linkDesktopStandardControlPending("Util.MergeScript callvirt String.StartsWith(string,4)")
	}
	prefix := legacy.TextFromString("javascript:")
	matched, err := p.StartsWith(trimmed, prefix, 4)
	if err != nil {
		return nil, err
	}
	if matched {
		return second, nil
	}
	return linkDesktopRendererScriptConcat(prefix, second), nil
}

// Fits existing ListControl/TextBox/Button renderer callbacks without changing
// their attribute removals, Page registrations, owner or writer identities.
func LinkDesktopRendererScriptMergeBinding(p LinkDesktopRendererScriptMergeSteps) func(first, second legacy.Text) (legacy.Text, error) {
	return func(first, second legacy.Text) (legacy.Text, error) {
		return MergeLinkDesktopRendererScript(first, second, p)
	}
}
