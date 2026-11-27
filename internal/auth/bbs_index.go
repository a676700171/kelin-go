package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrBBSIndexPending = errors.New("original bbs/index boundary is pending")

// This page inherits System.Web.UI.Page directly, not PageWap or BasePage.
type BBSIndexState struct{ HiddenQuery legacy.Text }

type bbsIndexConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*BBSIndexState) error
	Base   func(*BBSIndexState) error
}

func NewBBSIndexState(config func(legacy.Text) (legacy.Text, error)) (*BBSIndexState, error) {
	return newBBSIndexState(bbsIndexConstructorHooks{Config: config})
}

func newBBSIndexState(h bbsIndexConstructorHooks) (*BBSIndexState, error) {
	s := &BBSIndexState{}
	if h.Config == nil {
		return s, fmt.Errorf("%w: GetAppString(KL_HiddenQuery)", ErrBBSIndexPending)
	}
	value, err := h.Config(legacy.TextFromString("KL_HiddenQuery"))
	if err != nil {
		return s, err
	}
	s.HiddenQuery = value
	if h.Store != nil {
		if err := h.Store(s); err != nil {
			return s, err
		}
	}
	if h.Base != nil {
		return s, h.Base(s)
	}
	return s, nil
}

type BBSIndexSteps struct {
	QueryGet, ServerVariable func(legacy.Text) (legacy.Text, error)
	Redirect                 func(legacy.Text) error
}

func LoadBBSIndex(s *BBSIndexState, p BBSIndexSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if p.QueryGet == nil {
		return fmt.Errorf("%w: QueryString.Get", ErrBBSIndexPending)
	}
	values := make([]legacy.Text, 4)
	for i, name := range []string{"siteid", "classid", "sid", "action"} {
		value, err := p.QueryGet(legacy.TextFromString(name))
		if err != nil {
			return err
		}
		values[i] = value
	}
	if p.ServerVariable == nil {
		return fmt.Errorf("%w: ServerVariables[HTTP_HOST]", ErrBBSIndexPending)
	}
	host, err := p.ServerVariable(legacy.TextFromString("HTTP_HOST"))
	if err != nil {
		return err
	}
	x := legacy.TextFromString
	root := concatWAPGateText(x("http://"), host, x("/"))
	var target legacy.Text
	switch {
	case textEqual(values[3], "webAdmin"):
		target = concatWAPGateText(x("userlist.aspx?classid="), values[1])
	case textEqual(values[3], "webAdmin00"):
		target = concatWAPGateText(x("admin_userlist.aspx?classid="), values[1])
	default:
		path := "bbs/book_list.aspx?action=class&siteid="
		if textEqual(values[3], "wapAdmin") {
			path = "bbs/admin_userlistWAP.aspx?siteid="
		} else if textEqual(values[3], "wapAdmin00") {
			path = "bbs/admin_userlistWAP00.aspx?siteid="
		}
		target = concatWAPGateText(root, x(path), values[0], x("&classid="), values[1], x("&sid="), values[2])
	}
	if p.Redirect == nil {
		return fmt.Errorf("%w: Response.Redirect", ErrBBSIndexPending)
	}
	return p.Redirect(target)
}
