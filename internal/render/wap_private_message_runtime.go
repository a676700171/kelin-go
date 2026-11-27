package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPPrivateMessageRenderSteps struct {
	WAPMobileAdminRenderSteps
	Model        auth.WAPMessageModelSteps
	URLEncode    func(legacy.Text) (legacy.Text, error)
	Int64Text    func(int64) (legacy.Text, error)
	DateTimeText func(legacy.CLRDateTimeValue) (legacy.Text, error)
}

type WAPMessageListRenderSteps = WAPPrivateMessageRenderSteps
type WAPMessageListViewRenderSteps = WAPPrivateMessageRenderSteps

type wapPrivateMessageRenderHelpers struct {
	r wapPersonalRenderRuntime
	c wapProfileRenderHelpers
	p WAPPrivateMessageRenderSteps
}

func (h wapPrivateMessageRenderHelpers) text(m *auth.WAPMessageRecord, name string) legacy.Text {
	get := h.p.Model.Text
	if get == nil {
		get = auth.WAPMessageRecordAccessors().Text
	}
	return personalRenderMust(get(m, name))
}
func (h wapPrivateMessageRenderHelpers) number(m *auth.WAPMessageRecord, name string) int64 {
	get := h.p.Model.Number
	if get == nil {
		get = auth.WAPMessageRecordAccessors().Number
	}
	return personalRenderMust(get(m, name))
}
func (h wapPrivateMessageRenderHelpers) date(m *auth.WAPMessageRecord, name string) legacy.CLRDateTimeValue {
	get := h.p.Model.Date
	if get == nil {
		get = auth.WAPMessageRecordAccessors().Date
	}
	return personalRenderMust(get(m, name))
}
func (h wapPrivateMessageRenderHelpers) setText(m *auth.WAPMessageRecord, name string, value legacy.Text) {
	set := h.p.Model.SetText
	if set == nil {
		set = auth.WAPMessageRecordAccessors().SetText
	}
	personalRenderMust(true, set(m, name, value))
}
func (h wapPrivateMessageRenderHelpers) count(list *auth.WAPMessageList) int {
	get := h.p.Model.ListCount
	if get == nil {
		get = auth.WAPMessageRecordAccessors().ListCount
	}
	return personalRenderMust(get(list))
}
func (h wapPrivateMessageRenderHelpers) item(list *auth.WAPMessageList, index int) *auth.WAPMessageRecord {
	get := h.p.Model.ListItem
	if get == nil {
		get = auth.WAPMessageRecordAccessors().ListItem
	}
	return personalRenderMust(get(list, index))
}
func (h wapPrivateMessageRenderHelpers) intText(value int64) legacy.Text {
	format := h.p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	return personalRenderMust(format(value))
}
func (h wapPrivateMessageRenderHelpers) dateText(value legacy.CLRDateTimeValue) legacy.Text {
	format := h.p.DateTimeText
	if format == nil {
		format = legacy.FormatCLRVisitGeneralDateZhCN
	}
	return personalRenderMust(format(value))
}
func (h wapPrivateMessageRenderHelpers) encode(value legacy.Text) legacy.Text {
	if h.p.URLEncode != nil {
		return personalRenderMust(h.p.URLEncode(value))
	}
	return legacy.TextFromString(legacy.URLEncode(value))
}
func (h wapPrivateMessageRenderHelpers) length(value legacy.Text) int {
	if value == nil {
		personalRenderNull()
	}
	return len(value)
}
func (h wapPrivateMessageRenderHelpers) substring(value legacy.Text, start, count int) legacy.Text {
	if value == nil {
		personalRenderNull()
	}
	if start < 0 || count < 0 || start > len(value)-count {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	return append(legacy.Text{}, value[start:start+count]...)
}
