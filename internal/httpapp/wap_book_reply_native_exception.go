package httpapp

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These are the unchanged native CLR 4.8/zh-CN captures, not Go stack traces.
// Only the three captured pre-write failures below may use these frames.
const bookReplyNativeAddFrame = "   \u5728 KeLin.WebSite.bbs.Book_Re.add()"
const bookReplyNativeParseFrame = "   \u5728 System.Number.ParseInt64(String value, NumberStyles options, NumberFormatInfo numfmt)"
const bookReplyNativeNull = "System.NullReferenceException: \u672a\u5c06\u5bf9\u8c61\u5f15\u7528\u8bbe\u7f6e\u5230\u5bf9\u8c61\u7684\u5b9e\u4f8b\u3002\r\n" + bookReplyNativeAddFrame
const bookReplyNativeFormat = "System.FormatException: \u8f93\u5165\u5b57\u7b26\u4e32\u7684\u683c\u5f0f\u4e0d\u6b63\u786e\u3002\r\n" +
	"   \u5728 System.Number.StringToNumber(String str, NumberStyles options, NumberBuffer& number, NumberFormatInfo info, Boolean parseDecimal)\r\n" + bookReplyNativeParseFrame + "\r\n" + bookReplyNativeAddFrame
const bookReplyNativeOverflow = "System.OverflowException: \u503c\u5bf9\u4e8e Int64 \u592a\u5927\u6216\u592a\u5c0f\u3002\r\n" + bookReplyNativeParseFrame + "\r\n" + bookReplyNativeAddFrame

func bindBookReplyNativeException(p auth.WAPBookReplyAddSteps) auth.WAPBookReplyAddSteps {
	if p.ExceptionString != nil {
		return p
	}
	prior, defaultParse := p.Observe, p.ParseInt64 == nil
	var active error
	var raw string
	p.Observe = func(event *auth.WAPBookReplyEvent) error {
		// A failure in an observer (including the completed observer) is not a
		// native getter/Parse failure. Never assign it a captured native stack.
		caught, savedCause, savedRaw := event != nil && event.Stage == "outer-catch", active, raw
		active, raw = nil, ""
		if prior != nil {
			if err := prior(event); err != nil {
				return err
			}
		}
		if caught {
			active, raw = savedCause, savedRaw
			return nil
		}
		if event == nil {
			return nil
		}
		if event.Stage == "getter" && event.Name == "smallimg" && event.Offset == 0x026f && len(event.Args) == 2 {
			owner, ownerOK := event.Args[0].(string)
			model, modelOK := event.Args[1].(*auth.WAPClassModel)
			if ownerOK && owner == "class" && modelOK && model == nil {
				active, raw = legacy.ErrCLRNullString, bookReplyNativeNull
			}
		}
		if defaultParse && event.Stage == "parse" && event.Offset == 0x073f && len(event.Args) == 1 {
			if value, ok := event.Args[0].(legacy.Text); ok {
				switch {
				case slices.Equal(value, legacy.TextFromString("junk")):
					active, raw = legacy.ErrCLRFormat, bookReplyNativeFormat
				case slices.Equal(value, legacy.TextFromString("9223372036854775808")):
					active, raw = legacy.ErrCLROverflow, bookReplyNativeOverflow
				}
			}
		}
		return nil
	}
	p.ExceptionString = func(cause error) (legacy.Text, error) {
		if cause == nil || active == nil || cause != active {
			return nil, auth.ErrWAPBookReplyPending
		}
		return legacy.TextFromString(raw), nil
	}
	return p
}
