package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPLayoutCharReplacePending       = errors.New("new PageWap CharReplaceToChar dependency is pending")
	ErrWAPLayoutCharReplaceInvalidCast   = errors.New("new PageWap CharReplaceToChar System.InvalidCastException")
	ErrWAPLayoutCharReplaceNullReference = errors.New("new PageWap CharReplaceToChar System.NullReferenceException")
	ErrWAPLayoutCharReplaceArgumentNull  = errors.New("new PageWap CharReplaceToChar System.ArgumentNullException: oldValue")
)

type WAPLayoutCharReplaceListReader func(where legacy.Text) ([]*WAPAdShowModel, error)

type WAPLayoutCharReplaceSteps struct {
	GetApplication func(key legacy.Text) (any, error)
	SetApplication func(key legacy.Text, list []*WAPAdShowModel) error
	NewAdBLL       func() (WAPLayoutCharReplaceListReader, error)
}

// SOURCE: new-bbs-list-20261108/PageWap.cs:2559-2595. Cache ownership stays
// with the caller; a cache hit intentionally reads the same key twice.
func RenderWAPLayoutCharReplace(tositeid, content legacy.Text, p WAPLayoutCharReplaceSteps) (legacy.Text, error) {
	numeric, err := legacy.CLRIsNumericZhCN(tositeid)
	if err != nil {
		return nil, err
	}
	if !numeric {
		return content, nil
	}
	targetSiteID, err := legacy.ParseCLRInt64ZhCN(tositeid)
	if err != nil {
		return nil, err
	}
	key := append(legacy.TextFromString("CharReplaceToChar"), tositeid...)
	if p.GetApplication == nil {
		return nil, fmt.Errorf("%w: Application get", ErrWAPLayoutCharReplacePending)
	}
	cached, err := p.GetApplication(key)
	if err != nil {
		return nil, err
	}
	var list []*WAPAdShowModel
	if wapLayoutCharReplaceCacheNull(cached) {
		if p.NewAdBLL == nil {
			return nil, fmt.Errorf("%w: new sys_ad_show_BLL", ErrWAPLayoutCharReplacePending)
		}
		read, err := p.NewAdBLL()
		if err != nil {
			return nil, err
		}
		if read == nil {
			return nil, ErrWAPLayoutCharReplaceNullReference
		}
		where := legacy.TextFromString(" systype='charReplace' and  siteid=" + strconv.FormatInt(targetSiteID, 10))
		list, err = read(where)
		if err != nil {
			return nil, err
		}
		if list == nil {
			model := NewWAPAdShowModel()
			model.SecondShowTop = legacy.TextFromString("")
			model.SecondShowDown = legacy.TextFromString("")
			list = []*WAPAdShowModel{model}
		}
		if p.SetApplication == nil {
			return nil, fmt.Errorf("%w: Application set", ErrWAPLayoutCharReplacePending)
		}
		// The original persists even a list whose later Replace throws.
		if err := p.SetApplication(key, list); err != nil {
			return nil, err
		}
	} else {
		cached, err = p.GetApplication(key)
		if err != nil {
			return nil, err
		}
		if !wapLayoutCharReplaceCacheNull(cached) {
			var ok bool
			list, ok = cached.([]*WAPAdShowModel)
			if !ok {
				return nil, ErrWAPLayoutCharReplaceInvalidCast
			}
		}
	}
	for _, model := range list {
		if model == nil {
			return nil, ErrWAPLayoutCharReplaceNullReference
		}
		top := model.SecondShowTop
		if top != nil && len(top) == 0 {
			continue
		}
		// CLR instance-call null checking precedes String.Replace's oldValue
		// validation. A null replacement, unlike a null oldValue, deletes.
		if content == nil {
			return nil, ErrWAPLayoutCharReplaceNullReference
		}
		if top == nil {
			return nil, ErrWAPLayoutCharReplaceArgumentNull
		}
		out := make(legacy.Text, 0, len(content))
		for i := 0; i < len(content); {
			if len(top) <= len(content)-i && slices.Equal(content[i:i+len(top)], top) {
				out = append(out, model.SecondShowDown...)
				i += len(top)
			} else {
				out = append(out, content[i])
				i++
			}
		}
		content = out
	}
	return content, nil
}

func wapLayoutCharReplaceCacheNull(value any) bool {
	if value == nil {
		return true
	}
	list, ok := value.([]*WAPAdShowModel)
	return ok && list == nil
}
