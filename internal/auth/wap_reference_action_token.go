package auth

import (
	"slices"

	"kelin-go/internal/legacy"
)

type WAPReferenceActionTokenSteps struct {
	Get      func(legacy.Text) (any, error)
	Set      func(legacy.Text, any) error
	ToString func(any) (legacy.Text, error)
	NewToken func() (legacy.Text, error)
}

type WAPReferenceActionTokenRequestSteps struct {
	Form  func(legacy.Text) (legacy.Text, error)
	Query func(legacy.Text) (legacy.Text, error)
}

func WAPReferenceActionTokenKey(action, object legacy.Text) legacy.Text {
	if len(action) > 80 {
		action = action[:80]
	}
	if len(object) > 180 {
		object = object[:180]
	}
	return concatWAPGateText(legacy.TextFromString("ActionToken:"), action, legacy.TextFromString(":"), object)
}

// PageWap.GetActionToken stores the actual token in the current session. The
// two ToString calls on an existing nonempty object are intentionally separate.
func GetWAPReferenceActionToken(action, object legacy.Text, p WAPReferenceActionTokenSteps) (legacy.Text, error) {
	key := WAPReferenceActionTokenKey(action, object)
	if p.Get == nil {
		return nil, wapBookViewPending("reference token Session read")
	}
	value, err := p.Get(key)
	if err != nil {
		return nil, err
	}
	missing := wapNullModelReference(value)
	if !missing {
		if p.ToString == nil {
			return nil, wapBookViewPending("reference token ToString")
		}
		text, err := p.ToString(value)
		if err != nil {
			return nil, err
		}
		missing = textEqual(text, "")
	}
	if missing {
		if p.NewToken == nil {
			return nil, wapBookViewPending("reference Guid.NewGuid")
		}
		token, err := p.NewToken()
		if err != nil {
			return nil, err
		}
		value = token
		if p.Set == nil {
			return nil, wapBookViewPending("reference token Session write")
		}
		if err := p.Set(key, value); err != nil {
			return nil, err
		}
	}
	if p.ToString == nil {
		return nil, wapBookViewPending("reference token ToString")
	}
	return p.ToString(value)
}

// The Session read precedes Form, even for a missing token. Only an empty or
// null Form value falls back to QueryString; comparison is ordinal, not Trim.
func IsValidWAPReferenceActionToken(action, object legacy.Text, p WAPReferenceActionTokenSteps, request WAPReferenceActionTokenRequestSteps) (bool, error) {
	key := WAPReferenceActionTokenKey(action, object)
	if p.Get == nil {
		return false, wapBookViewPending("reference token Session read")
	}
	value, err := p.Get(key)
	if err != nil {
		return false, err
	}
	if request.Form == nil {
		return false, wapBookViewPending("reference token Request.Form")
	}
	name := legacy.TextFromString("actiontoken")
	text, err := request.Form(name)
	if err != nil {
		return false, err
	}
	if len(text) == 0 {
		if request.Query == nil {
			return false, wapBookViewPending("reference token Request.QueryString")
		}
		text, err = request.Query(name)
		if err != nil {
			return false, err
		}
	}
	if wapNullModelReference(value) || text == nil {
		return false, nil
	}
	if p.ToString == nil {
		return false, wapBookViewPending("reference token ToString")
	}
	expected, err := p.ToString(value)
	if err != nil {
		return false, err
	}
	return expected != nil && slices.Equal(text, expected), nil
}

// Reset replaces the token, including when none was present. It is not a
// delete and does not read the old Session value or call GetActionToken.
func ResetWAPReferenceActionToken(action, object legacy.Text, p WAPReferenceActionTokenSteps) error {
	key := WAPReferenceActionTokenKey(action, object)
	if p.NewToken == nil {
		return wapBookViewPending("reference Guid.NewGuid")
	}
	token, err := p.NewToken()
	if err != nil {
		return err
	}
	if p.Set == nil {
		return wapBookViewPending("reference token Session write")
	}
	return p.Set(key, token)
}
