package auth

import (
	"context"
	"errors"

	"kelin-go/internal/legacy"
)

var ErrWAPSigninPagePending = errors.New("original signin Page dependency is pending")

type WAPSigninPageInput struct {
	SiteID legacy.Text
	Size   int64
}

type WAPSigninPageState struct {
	Page, Total, Size int64
	Where             legacy.Text
	Models            []*WAPSigninModel
}

type WAPSigninPageSteps struct {
	GetRequestValue func(string) (legacy.Text, error)
	FormGet         func(string) (legacy.Text, error)
	ToHtm           func(legacy.Text) (legacy.Text, error)
	ParseInt64      func(legacy.Text) (int64, error)
	GetListCount    func(context.Context, legacy.Text) (int32, error)
	GetListCount2   func(context.Context, legacy.Text) (int32, error)
	CheckCurrpage   func(total, size, page int64) (int64, error)
	GetListVo       func(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPSigninModel, error)
	GetListVo2      func(context.Context, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) ([]*WAPSigninModel, error)
}

// These are the F Page producer branches. Request/property acquisition and
// rendering are separate: every request read here stays fresh, never cached.
func LoadWAPSigninNewPage(ctx context.Context, input WAPSigninPageInput, steps WAPSigninPageSteps) (*WAPSigninPageState, error) {
	return loadWAPSigninPage(ctx, input, steps, false)
}

func LoadWAPSigninFengYunPage(ctx context.Context, input WAPSigninPageInput, steps WAPSigninPageSteps) (*WAPSigninPageState, error) {
	return loadWAPSigninPage(ctx, input, steps, true)
}

// String.op_Inequality against String.Empty treats null as unequal too.
func signinPageNotEmpty(text legacy.Text) bool { return text == nil || len(text) != 0 }

func loadWAPSigninPage(ctx context.Context, input WAPSigninPageInput, steps WAPSigninPageSteps, feng bool) (*WAPSigninPageState, error) {
	state := &WAPSigninPageState{Page: 1, Size: input.Size, Where: append(legacy.TextFromString(" siteid="), input.SiteID...)}
	request := func(key string) (legacy.Text, error) {
		if steps.GetRequestValue == nil {
			return nil, ErrWAPSigninPagePending
		}
		return steps.GetRequestValue(key)
	}
	form := func() (legacy.Text, error) {
		if steps.FormGet == nil {
			return nil, ErrWAPSigninPagePending
		}
		return steps.FormGet("page")
	}
	parse := func(text legacy.Text) (int64, error) {
		if steps.ParseInt64 == nil {
			return 0, ErrWAPSigninPagePending
		}
		return steps.ParseInt64(text)
	}
	text, err := request("page")
	if err != nil {
		return state, err
	}
	if signinPageNotEmpty(text) {
		text, err = request("page")
		if err != nil {
			return state, err
		}
		page, err := parse(text)
		if err != nil {
			return state, err
		}
		state.Page = page
	}
	text, err = form()
	if err != nil {
		return state, err
	}
	if text != nil {
		text, err = form()
		if err != nil {
			return state, err
		}
		if signinPageNotEmpty(text) {
			text, err = form()
			if err != nil {
				return state, err
			}
			if steps.ToHtm == nil {
				return state, ErrWAPSigninPagePending
			}
			text, err = steps.ToHtm(text)
			if err != nil {
				return state, err
			}
			page, err := parse(text)
			if err != nil {
				return state, err
			}
			state.Page = page
		}
	}
	text, err = request("getTotal")
	if err != nil {
		return state, err
	}
	if signinPageNotEmpty(text) {
		text, err = request("getTotal")
		if err != nil {
			return state, err
		}
		total, err := parse(text)
		if err != nil {
			return state, err
		}
		state.Total = total
	} else {
		count := steps.GetListCount
		if feng {
			count = steps.GetListCount2
		}
		if count == nil {
			return state, ErrWAPSigninPagePending
		}
		n, err := count(ctx, state.Where)
		if err != nil {
			return state, err
		}
		state.Total = int64(n)
	}
	if steps.CheckCurrpage == nil {
		return state, ErrWAPSigninPagePending
	}
	page, err := steps.CheckCurrpage(state.Total, state.Size, state.Page)
	if err != nil {
		return state, err
	}
	state.Page = page
	list, order := steps.GetListVo, "id"
	if feng {
		list, order = steps.GetListVo2, "Total"
	}
	if list == nil {
		return state, ErrWAPSigninPagePending
	}
	models, err := list(ctx, state.Size, state.Page, state.Where, legacy.TextFromString("*"), legacy.TextFromString(order), state.Total, 1)
	if err != nil {
		return state, err
	}
	state.Models = models
	return state, nil
}
