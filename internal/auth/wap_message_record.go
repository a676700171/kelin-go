package auth

import (
	"kelin-go/internal/legacy"
)

// The original constructor keeps null strings, zero numbers and DateTime ticks.
type WAPMessageRecord struct {
	ID, SiteID, UserID, ToUserID, IsNew, IsSystem, HangBiaoShi int64
	Nickname, Title, Content, ToNickname                       legacy.Text
	AddTime                                                    legacy.CLRDateTimeValue
}

func NewWAPMessageRecord() *WAPMessageRecord { return &WAPMessageRecord{} }

type WAPMessageList struct{ Rows []*WAPMessageRecord }

type WAPMessageModelSteps struct {
	Text      func(*WAPMessageRecord, string) (legacy.Text, error)
	Number    func(*WAPMessageRecord, string) (int64, error)
	Date      func(*WAPMessageRecord, string) (legacy.CLRDateTimeValue, error)
	SetText   func(*WAPMessageRecord, string, legacy.Text) error
	SetNumber func(*WAPMessageRecord, string, int64) error
	SetDate   func(*WAPMessageRecord, string, legacy.CLRDateTimeValue) error
	ListCount func(*WAPMessageList) (int, error)
	ListItem  func(*WAPMessageList, int) (*WAPMessageRecord, error)
}

func wapMessageTextSlot(m *WAPMessageRecord, name string) (*legacy.Text, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "nickname":
		return &m.Nickname, nil
	case "title":
		return &m.Title, nil
	case "content":
		return &m.Content, nil
	case "tonickname":
		return &m.ToNickname, nil
	}
	return nil, wapMessageListPending("message text field " + name)
}

func wapMessageNumberSlot(m *WAPMessageRecord, name string) (*int64, error) {
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	switch name {
	case "id":
		return &m.ID, nil
	case "siteid":
		return &m.SiteID, nil
	case "userid":
		return &m.UserID, nil
	case "touserid":
		return &m.ToUserID, nil
	case "isnew":
		return &m.IsNew, nil
	case "issystem":
		return &m.IsSystem, nil
	case "HangBiaoShi":
		return &m.HangBiaoShi, nil
	}
	return nil, wapMessageListPending("message number field " + name)
}

func WAPMessageRecordAccessors() WAPMessageModelSteps {
	return WAPMessageModelSteps{
		Text: func(m *WAPMessageRecord, name string) (legacy.Text, error) {
			p, err := wapMessageTextSlot(m, name)
			if err != nil {
				return nil, err
			}
			return *p, nil
		},
		SetText: func(m *WAPMessageRecord, name string, v legacy.Text) error {
			p, err := wapMessageTextSlot(m, name)
			if err == nil {
				*p = v
			}
			return err
		},
		Number: func(m *WAPMessageRecord, name string) (int64, error) {
			p, err := wapMessageNumberSlot(m, name)
			if err != nil {
				return 0, err
			}
			return *p, nil
		},
		SetNumber: func(m *WAPMessageRecord, name string, v int64) error {
			p, err := wapMessageNumberSlot(m, name)
			if err == nil {
				*p = v
			}
			return err
		},
		Date: func(m *WAPMessageRecord, name string) (legacy.CLRDateTimeValue, error) {
			if m == nil {
				return legacy.CLRDateTimeValue{}, legacy.ErrCLRNullString
			}
			if name != "addtime" {
				return legacy.CLRDateTimeValue{}, wapMessageListPending("message date field " + name)
			}
			return m.AddTime, nil
		},
		SetDate: func(m *WAPMessageRecord, name string, v legacy.CLRDateTimeValue) error {
			if m == nil {
				return legacy.ErrCLRNullString
			}
			if name != "addtime" {
				return wapMessageListPending("message date field " + name)
			}
			m.AddTime = v
			return nil
		},
		ListCount: func(list *WAPMessageList) (int, error) {
			if list == nil {
				return 0, legacy.ErrCLRNullString
			}
			return len(list.Rows), nil
		},
		ListItem: func(list *WAPMessageList, index int) (*WAPMessageRecord, error) {
			if list == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || index >= len(list.Rows) {
				return nil, wapMessageListPending("List index out-of-range exception domain")
			}
			return list.Rows[index], nil
		},
	}
}
