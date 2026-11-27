package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

// Book_Re owns a separate frame; it is not Book_View's embedded reply list.
type WAPBookReplyState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, INFO, ID, LPage, OT legacy.Text
	Faces, FaceImages                                                    []legacy.Text
	ReplyShowInfo                                                        legacy.Text
	ReplyList, ReplyListTop, BBSBLL                                      any
	Book                                                                 *WAPBBSModel
	HTML                                                                 *legacy.Text
	K, PageSize, CurrentPage                                             int32
	Index, Total, GetTodayMoney, AllMoney                                int64
	GetMoney, GetExpr, Reply                                             legacy.Text
	CheckBBSReCount, CheckIPTime, NeedPasswordFlag, ContentMax, SendMsg  legacy.Text
}

var ErrWAPBookReplyPending = errors.New("original Book_Re dependency is pending")

func wapBookReplyPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookReplyPending, name)
}

type WAPBookReplyEvent struct {
	Stage, Name string
	Offset      int
	Value       any
	Args        []any
}

type wapBookReplyFailure struct{ err error }

func wapBookReplyMust[T any](value T, err error) T {
	if err != nil {
		panic(wapBookReplyFailure{err})
	}
	return value
}

func wapBookReplyOp[T any](observe func(*WAPBookReplyEvent) error, stage, name string, args []any, action func() (T, error)) T {
	if observe != nil {
		wapBookReplyMust(true, observe(&WAPBookReplyEvent{Stage: stage, Name: name, Args: args}))
	}
	value := wapBookReplyMust(action())
	if observe != nil {
		wapBookReplyMust(true, observe(&WAPBookReplyEvent{Stage: stage + "-completed", Name: name, Args: nil, Value: value}))
	}
	return value
}

type wapBookReplyConstructorHooks struct {
	Before  func(*WAPBookReplyState)
	Observe func(*WAPBookReplyEvent) error
	Base    func(*WAPBookReplyState) (*WAPLoadBodyState, error)
}

func NewWAPBookReplyState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookReplyState, error) {
	return newWAPBookReplyState(config, nil)
}

// All three derived configuration reads precede PageWap construction. Leave
// a partial frame inspectable when a constructor dependency throws.
func newWAPBookReplyState(config func(legacy.Text) (legacy.Text, error), hooks *wapBookReplyConstructorHooks) (s *WAPBookReplyState, err error) {
	s = &WAPBookReplyState{}
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookReplyFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	var observe func(*WAPBookReplyEvent) error
	if hooks != nil {
		observe = hooks.Observe
		if hooks.Before != nil {
			hooks.Before(s)
		}
	}
	t := legacy.TextFromString
	read := func(name string) legacy.Text {
		return wapBookReplyOp(observe, "config", name, nil, func() (legacy.Text, error) {
			if config == nil {
				return nil, wapBookReplyPending("GetAppString(" + name + ")")
			}
			return config(t(name))
		})
	}
	s.InstanceName = read("InstanceName")
	for _, out := range []*legacy.Text{&s.Action, &s.LinkURL, &s.Condition, &s.ERROR, &s.INFO} {
		*out = t("")
	}
	s.ID, s.LPage, s.OT, s.ReplyShowInfo = t("0"), t(""), t("0"), t("")
	html := make(legacy.Text, 0, 16)
	s.HTML = &html
	s.K, s.PageSize, s.CurrentPage = 1, 10, 1
	s.GetMoney, s.GetExpr, s.Reply = t("0"), t("0"), t("")
	s.CheckBBSReCount = read("KL_CheckBBSreCount")
	s.CheckIPTime = read("KL_CheckIPTime")
	s.NeedPasswordFlag, s.ContentMax, s.SendMsg = t(""), t("2"), t("")
	if observe != nil {
		wapBookReplyMust(true, observe(&WAPBookReplyEvent{Stage: "base"}))
	}
	if hooks != nil && hooks.Base != nil {
		s.WAPLoadBodyState = wapBookReplyMust(hooks.Base(s))
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}
