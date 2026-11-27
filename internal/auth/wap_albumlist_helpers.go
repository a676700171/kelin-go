package auth

import "kelin-go/internal/legacy"

// The reference WapTool rejects a trimmed leading minus before parsing,
// including -0; retained first-package IsNumeric still accepts it.
func WAPAlbumListReferenceIsNumeric(value legacy.Text) (bool, error) {
	if len(value) == 0 {
		return false, nil
	}
	trimmed, err := TrimWAPVersionAuto(value)
	if err != nil {
		return false, err
	}
	if len(trimmed) > 0 && trimmed[0] == '-' {
		return false, nil
	}
	return legacy.CLRIsNumericZhCN(value)
}

// Reference WapTool.cs:5468-5500 emits both boundary links, then suppresses
// the complete result for at most one page. Arithmetic must still run first.
func WAPAlbumListReferencePageLinkTOP(ver, lang legacy.Text, total, size, page int64, url legacy.Text) (legacy.Text, error) {
	count, err := wapPaginationPageCount(total, size)
	if err != nil {
		return nil, err
	}
	page = wapPaginationClamp(count, page)
	output := legacy.Text{}
	wml := textEqual(ver, "1")
	if !wml {
		output = legacy.TextFromString("<div class=\"btBox\"><div class=\"bt2\">")
	}
	output = wapPaginationAppendLink(output, url, page+1, "\u4e0b\u4e00\u9875")
	output = wapPaginationAppendLink(output, url, page-1, "\u4e0a\u4e00\u9875")
	if !wml {
		output = concatWAPGateText(output, legacy.TextFromString("</div></div>"))
	}
	if wml && len(output) != 0 {
		output = concatWAPGateText(output, legacy.TextFromString("<br/>"))
	}
	if count > 1 {
		return output, nil
	}
	return legacy.Text{}, nil
}
