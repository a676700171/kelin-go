package httpapp

import (
	"errors"
	"math"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

type linkDesktopEventViewStateException struct {
	Cause          error
	PersistedState legacy.Text
}

func (*linkDesktopEventViewStateException) Error() string {
	return "ViewStateException: invalid control state"
}
func (*linkDesktopEventViewStateException) isLinkDesktopViewStateException() {}
func (e *linkDesktopEventViewStateException) Unwrap() error                  { return e.Cause }

type linkDesktopEventStateError struct {
	Inner *linkDesktopEventViewStateException
}

func (*linkDesktopEventStateError) Error() string   { return "HttpException: invalid control state" }
func (e *linkDesktopEventStateError) Unwrap() error { return e.Inner }

// Original ThrowViewStateError has MAC=false and preserves the supplied
// exception as ViewStateException.InnerException, including request failures.
func linkDesktopEventThrowViewStateError(cause error, state legacy.Text) error {
	return &linkDesktopEventStateError{Inner: &linkDesktopEventViewStateException{Cause: cause, PersistedState: slices.Clone(state)}}
}

func (p *linkDesktopEventValidationPage) requestValues() (*linkDesktopPageValueCollection, error) {
	if p.Persister.RequestValues == nil {
		return nil, linkDesktopStateObjectPending("Page.RequestValueCollection")
	}
	value, err := p.Persister.RequestValues()
	if err != nil || value == nil {
		return nil, err
	}
	values, ok := value.(*linkDesktopPageValueCollection)
	if !ok {
		return nil, linkDesktopStateObjectPending("Page NameValueCollection binding")
	}
	return values, nil
}

func linkDesktopEventRequestGet(values *linkDesktopPageValueCollection, key legacy.Text) (legacy.Text, error) {
	if values == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "NameValueCollection.get_Item")
	}
	if values.Get == nil {
		return nil, linkDesktopStateObjectPending("NameValueCollection.get_Item")
	}
	return values.Get(key)
}

func linkDesktopEventInvariantCount(value legacy.Text) (int32, error) {
	if value == nil {
		return 0, nil
	}
	// NumberStyles.Integer has the same ASCII signs and numeric whitespace for
	// the captured invariant and zh-CN profiles; do not use Unicode Trim.
	number, err := legacy.ParseCLRInt64ZhCN(value)
	if errors.Is(err, legacy.ErrCLROverflow) || err == nil && (number < math.MinInt32 || number > math.MaxInt32) {
		return 0, linkDesktopStateFailure("OverflowException", "Convert.ToInt32 invariant")
	}
	if err != nil {
		return 0, linkDesktopStateFailure("FormatException", "Convert.ToInt32 invariant")
	}
	return int32(number), nil
}

func (p *linkDesktopEventValidationPage) requestViewStateString() (legacy.Text, error) {
	if p.CachedRequestViewState {
		return p.RequestViewState, nil
	}
	builder := legacy.Text{}
	err := func() error {
		values, err := p.requestValues()
		if err != nil {
			return err
		}
		if values != nil {
			values, err = p.requestValues()
			if err != nil {
				return err
			}
			countText, err := linkDesktopEventRequestGet(values, legacy.TextFromString("__VIEWSTATEFIELDCOUNT"))
			if err != nil {
				return err
			}
			if p.MaxPageStateFieldLength == -1 || countText == nil {
				p.CachedRequestViewState = true
				values, err = p.requestValues()
				if err != nil {
					return err
				}
				state, err := linkDesktopEventRequestGet(values, legacy.TextFromString("__VIEWSTATE"))
				if err != nil {
					return err
				}
				p.RequestViewState = state
				return nil
			}
			count, err := linkDesktopEventInvariantCount(countText)
			if err != nil {
				return err
			}
			if count < 0 {
				return &linkDesktopPageFrameworkFailure{Type: "System.Web.HttpException", Operation: "invalid ViewState field count"}
			}
			for i := int32(0); i < count; i++ {
				key := "__VIEWSTATE"
				if i > 0 {
					key += strconv.FormatInt(int64(i), 10)
				}
				values, err = p.requestValues()
				if err != nil {
					return err
				}
				part, err := linkDesktopEventRequestGet(values, legacy.TextFromString(key))
				if err != nil {
					return err
				}
				if part == nil {
					return &linkDesktopPageFrameworkFailure{Type: "System.Web.HttpException", Operation: "missing ViewState field " + key}
				}
				builder = append(builder, part...)
			}
		}
		p.CachedRequestViewState = true
		p.RequestViewState = builder
		return nil
	}()
	if err != nil {
		if errors.Is(err, errLinkDesktopStateObjectPending) {
			return nil, err
		}
		return nil, p.Persister.ThrowViewStateError(err, builder)
	}
	return p.RequestViewState, nil
}
