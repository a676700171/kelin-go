package auth

import (
	"errors"
	"fmt"
	"regexp"

	"kelin-go/internal/legacy"
)

var ErrWAPLayoutUIPending = errors.New("restored layout UI field adapter is missing")

// This extension is separate from the fixed original UBB regex catalog. The
// supplied newer source runs it in getExtendFun, before login/layout wrappers.
var wapLayoutUIRegex = &WAPUBBRegex{regex: regexp.MustCompile(`(\[ui\])(.[^\[]*)(\[\/ui\])`)}

func RenderWAPLayoutUI(source legacy.Text, w *WAPWMLContext, c WAPCultureSteps) (legacy.Text, error) {
	text := legacy.TextFromString
	if c.IndexOf == nil || c.StartsWith == nil {
		return nil, ErrWAPLayoutUIPending
	}
	index, err := c.IndexOf(source, text("[/ui]"))
	if err != nil || index <= 0 {
		return source, err
	}
	matches, err := wapLayoutUIRegex.Matches(source)
	if err != nil {
		return nil, err
	}
	formatError := text("{ui\u683c\u5f0f\u9519\u8bef}")
	fail := func() (legacy.Text, error) { return wapLayoutUIRegex.Replace(source, formatError, -1) }
	for _, match := range matches {
		if !match.Success {
			break
		}
		id := match.Groups[2].Value
		negative, err := c.StartsWith(id.Trim(), text("-"))
		if err != nil {
			return nil, err
		}
		_, parseError := legacy.ParseCLRInt64ZhCN(id)
		value := formatError
		if !negative && parseError == nil {
			value, err = WAPLayoutUIValue(id, w, c)
			if errors.Is(err, ErrWAPLayoutUIPending) || errors.Is(err, ErrWAPLoadBodyPending) {
				return nil, err
			}
			if err != nil {
				return fail()
			}
		}
		source, err = wapLayoutUIRegex.Replace(source, value, 1)
		if err != nil {
			return fail()
		}
	}
	return source, nil
}

// Only fields needed by the restored layout and their direct companion fields
// are enabled. Other known extension fields stay explicit pending, not fake data.
func WAPLayoutUIValue(id legacy.Text, w *WAPWMLContext, c WAPCultureSteps) (legacy.Text, error) {
	text := legacy.TextFromString
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	if textEqual(id, "0") {
		if w.UserID == nil {
			return nil, legacy.ErrCLRNullString
		}
		return w.UserID, nil
	}
	if wapNullModelReference(w.User) {
		if textEqual(id, "1") {
			return text("\u6e38\u5ba2888"), nil
		}
		return text(""), nil
	}
	access := WAPUserModelAccessors()
	switch id.String() {
	case "1":
		return access.UserText(w.User, "nickname")
	case "2":
		sex, err := access.UserNumber(w.User, "sex")
		if err != nil {
			return nil, err
		}
		if sex == 0 {
			return text("\u5973"), nil
		}
		return text("\u7537"), nil
	case "18", "31":
		head, err := access.UserText(w.User, "headimg")
		if err != nil {
			return nil, err
		}
		if head == nil && textEqual(id, "18") {
			return text(""), nil
		}
		lower, err := legacy.CLRLowerZhCN(head)
		if err != nil {
			return nil, err
		}
		if c.StartsWith == nil || c.IndexOf == nil {
			return nil, ErrWAPLayoutUIPending
		}
		external, err := c.StartsWith(lower, text("http"))
		if err != nil {
			return nil, err
		}
		url := head
		if !external {
			input := head
			if textEqual(id, "31") {
				input = lower
			}
			slash, err := c.IndexOf(input, text("/"))
			if err != nil {
				return nil, err
			}
			prefix := text("")
			if slash < 0 {
				prefix = text("bbs/head/")
			}
			url = concatWAPGateText(w.HTTPStart, prefix, head)
		}
		if textEqual(id, "31") {
			return url, nil
		}
		return concatWAPGateText(text(`<img src="`), url, text(`" alt="`), text("\u5934\u50cf"), text(`"/>`)), nil
	}
	// The newer helper compares the literal id, so +2 and 02 are not field 2.
	for n := 3; n <= 32; n++ {
		if id.String() == fmt.Sprint(n) {
			return nil, fmt.Errorf("%w: %s", ErrWAPLayoutUIPending, id.String())
		}
	}
	return text(""), nil
}
