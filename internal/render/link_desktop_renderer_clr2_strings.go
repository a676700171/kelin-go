package render

import "kelin-go/internal/legacy"

// Original String .cctor34 initializes this25-Char array from field04002CEE,
// RVA37888/50 bytes. It is NOT Go's or a current CLR's Unicode whitespace set.
var linkDesktopRendererCLR2WhitespaceChars = [...]uint16{
	0x0009, 0x000a, 0x000b, 0x000c, 0x000d, 0x0020, 0x0085, 0x00a0,
	0x1680, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006,
	0x2007, 0x2008, 0x2009, 0x200a, 0x200b, 0x2028, 0x2029, 0x3000,
	0xfeff,
}

// Original String.TrimStart24 selects WhitespaceChars for null/empty Char[];
// TrimHelper175 with trimType0 scans only the leading UTF16 code units.
func LinkDesktopRendererCLR2TrimStart(value, trimChars legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if len(trimChars) == 0 {
		trimChars = linkDesktopRendererCLR2WhitespaceChars[:]
	}
	start := 0
	for start < len(value) {
		matched := false
		for _, c := range trimChars {
			if value[start] == c {
				matched = true
				break
			}
		}
		if !matched {
			break
		}
		start++
	}
	if start == 0 {
		return value, nil
	}
	if start == len(value) {
		return legacy.Text{}, nil
	}
	// InternalSubString61(false) allocates and copies the exact remaining units.
	out := make(legacy.Text, len(value)-start)
	copy(out, value[start:])
	return out, nil
}

// The selected String.StartsWith263 ordinal4 branch compares exactly the
// prefix's UTF16 length through nativeCompareOrdinalEx. Other culture modes
// stay pending;this is not a generic StringComparison/CompareInfo host.
func LinkDesktopRendererCLR2OrdinalStartsWith(value, prefix legacy.Text, comparison int32) (bool, error) {
	if value == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if prefix == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "ArgumentNullException", Parameter: "value"}
	}
	if comparison < 0 || comparison > 5 {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "ArgumentException", Parameter: "comparisonType", Resource: "NotSupported_StringComparison"}
	}
	if len(prefix) == 0 {
		return true, nil
	}
	if comparison != 4 {
		return false, linkDesktopStandardControlPending("renderer CLR2 StartsWith non-Ordinal comparison")
	}
	if len(value) < len(prefix) {
		return false, nil
	}
	for i, c := range prefix {
		if value[i] != c {
			return false, nil
		}
	}
	return true, nil
}

// Select these exact dependencies explicitly;existing supplied renderer hosts
// and attribute/Page/Writer state are not replaced or rebound automatically.
func LinkDesktopRendererCLR2ScriptMergeSteps() LinkDesktopRendererScriptMergeSteps {
	return LinkDesktopRendererScriptMergeSteps{
		TrimStart:  LinkDesktopRendererCLR2TrimStart,
		StartsWith: LinkDesktopRendererCLR2OrdinalStartsWith,
	}
}
