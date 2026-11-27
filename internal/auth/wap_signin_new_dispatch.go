package auth

import (
	"context"

	"kelin-go/internal/legacy"
)

const WAPSigninDefaultConfigInsertPrefix = wapSigninDefaultConfigSQL

type WAPSigninNewDispatchSteps struct {
	GetRequestValue func(string) (legacy.Text, error)
	MainBLL         func() any
	ParseInt64      func(legacy.Text) (int64, error)
	ObjectConcat    func([]any) (legacy.Text, error)
	UpdateSQL       func(context.Context, any, legacy.Text) (int64, error)
}

type WAPSigninNewDispatchState struct {
	Models          []*WAPSigninModel
	Rows, Pager     legacy.Text
	PageNew         bool
	Mod2, ID        legacy.Text
	Receiver        any
	DeleteCommand   legacy.Text
	DeleteCompleted bool
}

// F IL20D0..21F0, before the existing New pagination producer. The caller
// has already run the shared prefix; this function never reads page twice.
func LoadWAPSigninNewDispatch(ctx context.Context, prefix *WAPSigninPrefixState, p WAPSigninNewDispatchSteps) (s *WAPSigninNewDispatchState, err error) {
	s = &WAPSigninNewDispatchState{Rows: legacy.Text{}, Pager: legacy.Text{}}
	defer func() {
		if failure := recover(); failure != nil {
			if stopped, ok := failure.(signinPrefixFailure); ok {
				err = stopped.err
			} else {
				panic(failure)
			}
		}
	}()
	signinPrefixNonNull(prefix != nil)
	if !signinPrefixEqual(prefix.Action, "Page") || !signinPrefixEqual(prefix.Mod, "New") {
		return s, nil
	}
	s.PageNew = true
	signinPrefixRequire(p.GetRequestValue != nil)
	s.Mod2 = signinPrefixValue(p.GetRequestValue("Mod2"))
	if !signinPrefixEqual(s.Mod2, "del") {
		return s, nil
	}
	s.ID = signinPrefixValue(p.GetRequestValue("id"))
	signinPrefixRequire(p.MainBLL != nil)
	s.Receiver = p.MainBLL()
	parts := []any{legacy.TextFromString("delete from [wap_qiandao] where siteid = "), prefix.SiteID,
		legacy.TextFromString(" and id = "), nil}
	signinPrefixRequire(p.ParseInt64 != nil)
	parts[3] = signinPrefixValue(p.ParseInt64(s.ID))
	signinPrefixRequire(p.ObjectConcat != nil)
	s.DeleteCommand = signinPrefixValue(p.ObjectConcat(parts))
	signinPrefixRequire(p.UpdateSQL != nil)
	signinPrefixValue(p.UpdateSQL(ctx, s.Receiver, s.DeleteCommand))
	s.DeleteCompleted = true
	return s, nil
}
