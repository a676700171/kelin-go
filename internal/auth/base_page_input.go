package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrBasePageInputPending = errors.New("original BasePage input dependency is pending")

func basePageInputPending(name string) error {
	return fmt.Errorf("%w: %s", ErrBasePageInputPending, name)
}

type BasePageInputResponse struct {
	Write    func(legacy.Text) error
	End      func() error
	Redirect func(legacy.Text) error
}

type BasePageInputSteps struct {
	Request  func() (*WAPValueRequest, error)
	Lower    func(legacy.Text) (legacy.Text, error)
	Numeric  func(legacy.Text) (bool, error)
	ToHtm    func(legacy.Text) (legacy.Text, error)
	Response func() (*BasePageInputResponse, error)
}

type BasePageSessionBox struct {
	ToString func() (legacy.Text, error)
}

type BasePageInputSession struct {
	Get func(legacy.Text) (*BasePageSessionBox, error)
}

type BasePageManagerSteps struct {
	Session   func() (*BasePageInputSession, error)
	HTTPStart func() (legacy.Text, error)
	Response  func() (*BasePageInputResponse, error)
}

func basePageResponse(get func() (*BasePageInputResponse, error)) (*BasePageInputResponse, error) {
	if get == nil {
		return nil, basePageInputPending("Response")
	}
	r, err := get()
	if err != nil {
		return nil, err
	}
	return r, nil
}

// ReadBasePageRequestValue retains BasePage's two Request acquisitions and
// numeric rejection through Write then a second Response acquisition/End.
// A controlled returning End continues to ToHtm, as the original IL does.
func ReadBasePageRequestValue(name legacy.Text, p BasePageInputSteps) (legacy.Text, error) {
	get := func(form bool) (legacy.Text, error) {
		if p.Request == nil {
			return nil, basePageInputPending("Request")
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
			return nil, basePageInputPending("Request collection")
		}
		c, err := collection()
		if err != nil {
			return nil, err
		}
		if c == nil {
			return nil, legacy.ErrCLRNullString
		}
		if c.Get == nil {
			return nil, basePageInputPending("collection.Get")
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
			return nil, basePageInputPending("RequestName.ToLower")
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
				return nil, basePageInputPending("WapTool.IsNumeric")
			}
			valid, err := p.Numeric(value.Replace("-", "").Replace("_", "").Replace(",", "").Replace("|", ""))
			if err != nil {
				return nil, err
			}
			if !valid {
				r, err := basePageResponse(p.Response)
				if err != nil {
					return nil, err
				}
				if r == nil {
					return nil, legacy.ErrCLRNullString
				}
				if r.Write == nil {
					return nil, basePageInputPending("Response.Write")
				}
				message := concatWAPGateText(legacy.TextFromString("\u53c2\u6570\u9519\u8bef "), name, legacy.TextFromString(":"), value,
					legacy.TextFromString(" \u6b64\u503c\u53ea\u80fd\u662f\u6570\u5b57\uff0c\u5982\u7a0b\u5e8f\u9519\u8bef\u8bf7\u8054\u7cfb\u5f00\u53d1\u5546\u4fee\u6b63\u3002[\u5168\u5c40\u5f3a\u529b\u9632\u6ce8]"))
				if err := r.Write(message); err != nil {
					return nil, err
				}
				r, err = basePageResponse(p.Response)
				if err != nil {
					return nil, err
				}
				if r == nil {
					return nil, legacy.ErrCLRNullString
				}
				if r.End == nil {
					return nil, basePageInputPending("Response.End")
				}
				if err := r.End(); err != nil {
					return nil, err
				}
			}
		}
		break
	}
	if p.ToHtm == nil {
		return nil, basePageInputPending("BasePage.ToHtm")
	}
	return p.ToHtm(value)
}

// CheckBasePageManagerLvl is the string overload, not PageWap's membership
// gate. Only exact 00/01/03/04 requested levels impose a role restriction.
// Every comparison reacquires Session/key/object.ToString, including after a
// controlled returning Redirect; real Redirect(string) normally terminates.
func CheckBasePageManagerLvl(level legacy.Text, p BasePageManagerSteps) error {
	get := func() (*BasePageSessionBox, error) {
		if p.Session == nil {
			return nil, basePageInputPending("Session")
		}
		session, err := p.Session()
		if err != nil {
			return nil, err
		}
		if session == nil {
			return nil, legacy.ErrCLRNullString
		}
		if session.Get == nil {
			return nil, basePageInputPending("Session.Get")
		}
		return session.Get(legacy.TextFromString("Cache:ManagerLvl"))
	}
	text := func() (legacy.Text, error) {
		box, err := get()
		if err != nil {
			return nil, err
		}
		if box == nil {
			return nil, legacy.ErrCLRNullString
		}
		if box.ToString == nil {
			return nil, basePageInputPending("Session object.ToString")
		}
		return box.ToString()
	}
	redirect := func(suffix string) error {
		r, err := basePageResponse(p.Response)
		if err != nil {
			return err
		}
		if p.HTTPStart == nil {
			return basePageInputPending("http_start")
		}
		start, err := p.HTTPStart()
		if err != nil {
			return err
		}
		if r == nil {
			return legacy.ErrCLRNullString
		}
		if r.Redirect == nil {
			return basePageInputPending("Response.Redirect(string)")
		}
		return r.Redirect(concatWAPGateText(start, legacy.TextFromString("admin/sessiontimeout.aspx"+suffix)))
	}
	box, err := get()
	if err != nil {
		return err
	}
	loggedIn := false
	if box != nil {
		value, err := text()
		if err != nil {
			return err
		}
		loggedIn = !textEqual(value, "")
	}
	if !loggedIn {
		if err := redirect(""); err != nil {
			return err
		}
	}
	for _, check := range []struct {
		level   string
		allowed []string
	}{
		{"00", []string{"00"}}, {"01", []string{"00", "01"}},
		{"03", []string{"00", "01", "03"}}, {"04", []string{"00", "01", "03", "04"}},
	} {
		if !textEqual(level, check.level) {
			continue
		}
		allowed := false
		for _, role := range check.allowed {
			value, err := text()
			if err != nil {
				return err
			}
			if textEqual(value, role) {
				allowed = true
				break
			}
		}
		if !allowed {
			if err := redirect("?type=" + check.level); err != nil {
				return err
			}
		}
	}
	return nil
}
