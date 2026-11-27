package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPRequestValuePending = errors.New("original GetRequestValue/ToHtm dependency is pending")

func wapRequestValuePending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPRequestValuePending, name)
}

type WAPValueCollection struct {
	Get func(legacy.Text) (legacy.Text, error)
}

type WAPValueRequest struct {
	Form, Query func() (*WAPValueCollection, error)
}

type WAPRequestValueSteps struct {
	Request func() (*WAPValueRequest, error)
	Lower   func(legacy.Text) (legacy.Text, error)
	Numeric func(legacy.Text) (bool, error)
	ShowTip func(message, back legacy.Text) error
	ToHtm   func(legacy.Text) (legacy.Text, error)
}

// Preserve the original two Request acquisitions, repeated ToLower calls and
// non-terminal tip continuation. This is not the ParameterError facade used by
// isolated legacy input tests; a missing tip/filter is explicitly pending.
func ReadWAPRequestValue(name legacy.Text, p WAPRequestValueSteps) (legacy.Text, error) {
	get := func(form bool) (legacy.Text, error) {
		if p.Request == nil {
			return nil, wapRequestValuePending("Request")
		}
		r, err := p.Request()
		if err != nil {
			return nil, err
		}
		if r == nil {
			return nil, legacy.ErrCLRNullString
		}
		collection := r.Query
		if form {
			collection = r.Form
		}
		if collection == nil {
			return nil, wapRequestValuePending("Request collection")
		}
		c, err := collection()
		if err != nil {
			return nil, err
		}
		if c == nil {
			return nil, legacy.ErrCLRNullString
		}
		if c.Get == nil {
			return nil, wapRequestValuePending("collection.Get")
		}
		return c.Get(name)
	}
	value, err := get(true)
	if err != nil {
		return nil, err
	}
	if len(value) == 0 {
		value, err = get(false)
		if err != nil {
			return nil, err
		}
	}
	if value == nil {
		value = legacy.Text{}
	}
	for _, numericName := range []string{"id", "classid", "siteid", "tositeid", "touserid"} {
		if name == nil {
			return nil, legacy.ErrCLRNullString
		}
		if p.Lower == nil {
			return nil, wapRequestValuePending("RequestName.ToLower")
		}
		lower, err := p.Lower(name)
		if err != nil {
			return nil, err
		}
		if !textEqual(lower, numericName) {
			continue
		}
		if len(value.Trim()) != 0 {
			if p.Numeric == nil {
				return nil, wapRequestValuePending("WapTool.IsNumeric")
			}
			valid, err := p.Numeric(value.Replace("-", "").Replace("_", "").Replace(",", "").Replace("|", ""))
			if err != nil {
				return nil, err
			}
			if !valid {
				if p.ShowTip == nil {
					return nil, wapRequestValuePending("ShowTipInfo")
				}
				message := concatWAPGateText(legacy.TextFromString("\u53c2\u6570\u9519\u8bef "), name, legacy.TextFromString(":"), value,
					legacy.TextFromString(" \u6b64\u503c\u53ea\u80fd\u662f\u6570\u5b57\uff0c\u5982\u7a0b\u5e8f\u9519\u8bef\u8bf7\u8054\u7cfb\u5f00\u53d1\u5546\u4fee\u6b63\u3002[\u5168\u5c40\u5f3a\u529b\u9632\u6ce8]"))
				if err := p.ShowTip(message, legacy.Text{}); err != nil {
					return nil, err
				}
			}
		}
		break
	}
	if p.ToHtm == nil {
		return nil, wapRequestValuePending("ToHtm")
	}
	return p.ToHtm(value)
}

// Transport parsing is already separately replayed against hosted System.Web.
// Names here are restricted to the observed ASCII, non-null request-name domain.
func WAPRequestValueFromValues(values legacy.RequestValues, p WAPRequestValueSteps) WAPRequestValueSteps {
	collection := func(v legacy.Values) func() (*WAPValueCollection, error) {
		return func() (*WAPValueCollection, error) {
			return &WAPValueCollection{Get: func(name legacy.Text) (legacy.Text, error) {
				if name == nil {
					return nil, wapRequestValuePending("null collection-name transport domain")
				}
				for _, c := range name {
					if c > 127 {
						return nil, wapRequestValuePending("non-ASCII collection-name comparer")
					}
				}
				for _, parameter := range v {
					for _, c := range parameter.Name {
						if c > 127 {
							return nil, wapRequestValuePending("non-ASCII collection-key comparer")
						}
					}
				}
				return v.Get(name.String()), nil
			}}, nil
		}
	}
	r := &WAPValueRequest{Form: collection(values.Form), Query: collection(values.Query)}
	p.Request = func() (*WAPValueRequest, error) { return r, nil }
	return p
}

func WAPRequestNumeric(value legacy.Text) (bool, error) {
	_, valid := legacy.ParseNumeric(value.String())
	return valid, nil
}
