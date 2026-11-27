package auth

import (
	"math"
	"strconv"

	"kelin-go/internal/legacy"
)

// WAPPaginationArithmeticError represents the original CLR rem/div boundary.
type WAPPaginationArithmeticError struct{ Kind string }

func (e *WAPPaginationArithmeticError) Error() string {
	return "original pagination arithmetic: " + e.Kind
}
func (e *WAPPaginationArithmeticError) CLRType() string { return e.Kind }

type WAPPaginationIndexError struct{}

func (*WAPPaginationIndexError) Error() string {
	return "original pagination URL split index was outside the array"
}
func (*WAPPaginationIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

func wapPaginationPageCount(total, size int64) (int64, error) {
	if size == 0 {
		return 0, &WAPPaginationArithmeticError{Kind: "System.DivideByZeroException"}
	}
	if total == math.MinInt64 && size == -1 {
		return 0, &WAPPaginationArithmeticError{Kind: "System.OverflowException"}
	}
	count := total / size
	if total%size != 0 {
		count++ // Original IL add is unchecked, including negative parameters.
	}
	return count, nil
}

func wapPaginationClamp(count, page int64) int64 {
	if page > count {
		return count
	}
	if page < 1 {
		return 1
	}
	return page
}

// WAPCheckCurrentPage is WapTool.CheckCurrpage's Int64 leaf. Caller-side
// Convert.ToInt32, where present, must run before this function.
func WAPCheckCurrentPage(total, size, page int64) (int64, error) {
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return 0, err
	}
	return wapPaginationClamp(count, page), nil
}

func wapPaginationNumber(number int64) legacy.Text {
	return legacy.TextFromString(strconv.FormatInt(number, 10))
}

func wapPaginationSplit(value legacy.Text, delimiter uint16) []legacy.Text {
	parts := []legacy.Text{}
	start := 0
	for index, character := range value {
		if character == delimiter {
			parts = append(parts, value[start:index])
			start = index + 1
		}
	}
	return append(parts, value[start:])
}

func wapPaginationAppendLink(output, url legacy.Text, page int64, label string) legacy.Text {
	return concatWAPGateText(output, legacy.TextFromString("<a href=\""), url,
		legacy.TextFromString("&amp;page="), wapPaginationNumber(page), legacy.TextFromString("\">"+label+"</a> "))
}

func WAPGetPageLinkShowTOP(version, language legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	output := legacy.Text{}
	wml := textEqual(version, "1")
	if !wml {
		output = legacy.TextFromString("<div class=\"showpage\">")
	}
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return nil, err
	}
	page = wapPaginationClamp(count, page)
	if page != count && count > 1 {
		output = wapPaginationAppendLink(output, url, page+1, "\u4e0b\u4e00\u9875")
	}
	if page > 1 {
		output = wapPaginationAppendLink(output, url, page-1, "\u4e0a\u4e00\u9875")
	}
	if wml {
		if len(output) != 0 {
			output = concatWAPGateText(output, legacy.TextFromString("<br/>"))
		}
	} else {
		output = concatWAPGateText(output, legacy.TextFromString("</div>"))
	}
	return output, nil
}

func WAPGetPageLink(version, language legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	output := legacy.Text{}
	wml := textEqual(version, "1")
	if !wml {
		output = legacy.TextFromString("<div class=\"showpage\">")
	}
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return nil, err
	}
	page = wapPaginationClamp(count, page)
	if count > 0 {
		output = concatWAPGateText(output, legacy.TextFromString("\u7b2c "), wapPaginationNumber(page),
			legacy.TextFromString("/"), wapPaginationNumber(count), legacy.TextFromString(" \u9875,\u5171 "),
			wapPaginationNumber(total), legacy.TextFromString(" \u6761<br/>"))
	}
	if page != count && count > 1 {
		output = wapPaginationAppendLink(output, url, page+1, "\u4e0b\u4e00\u9875")
	}
	if page > 1 {
		output = wapPaginationAppendLink(output, url, page-1, "\u4e0a\u4e00\u9875")
	}
	if count > 1 {
		if wml {
			output = concatWAPGateText(output,
				legacy.TextFromString("<input title=\"\u8f93\u5165\u9875\u7801\" name=\"page\" format=\"*N\" size=\"3\" maxlength=\"8\" value=\""),
				wapPaginationNumber(page), legacy.TextFromString("\"/><anchor><go href=\""), url,
				legacy.TextFromString("\" method=\"get\" accept-charset=\"utf-8\"><postfield name=\"page\" value=\"$(page)\"/></go>\u7ffb\u9875</anchor><br/>"))
		} else {
			if url == nil {
				return nil, legacy.ErrCLRNullString
			}
			url = url.Replace("&amp;", "&")
			parts := wapPaginationSplit(url, '?')
			if len(parts) < 2 {
				return nil, &WAPPaginationIndexError{}
			}
			output = concatWAPGateText(output, legacy.TextFromString("<form name=\"go\" method=\"get\" action=\""), parts[0],
				legacy.TextFromString("\"><input type=\"text\" name=\"page\" value=\""), wapPaginationNumber(page), legacy.TextFromString("\" size=\"3\"/>"))
			for _, parameter := range wapPaginationSplit(parts[1], '&') {
				pair := wapPaginationSplit(parameter, '=')
				if len(pair) < 2 {
					return nil, &WAPPaginationIndexError{}
				}
				// Original Split uses only [0] and [1], without URL decoding/escaping.
				output = concatWAPGateText(output, legacy.TextFromString("<input type=\"hidden\" name=\""), pair[0],
					legacy.TextFromString("\" value=\""), pair[1], legacy.TextFromString("\" />"))
			}
			output = concatWAPGateText(output, legacy.TextFromString("<input type=\"submit\" name=\"go\" value=\"\u7ffb\u9875\"/></form>"))
		}
	}
	if !wml {
		output = concatWAPGateText(output, legacy.TextFromString("</div>"))
	}
	return output, nil
}
