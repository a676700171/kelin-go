package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPLoadInputPending = errors.New("PageWap live input dependency is pending")
	ErrWAPSIDReadRange     = errors.New("original SID read array index out of range")
)

func wapLoadInputPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPLoadInputPending, name)
}

func isWAPLoadInputPending(err error) bool { return errors.Is(err, ErrWAPLoadInputPending) }

type WAPLoadInputVariables struct {
	Get func(legacy.Text) (legacy.Text, error)
}

type WAPLoadInputRequest struct {
	ServerVariables func() (*WAPLoadInputVariables, error)
	Cookies         func() (*WAPLoadTailCookies, error)
}

type WAPLoadSourceSteps struct {
	RequestValue func(legacy.Text) (legacy.Text, error)
	Request      func() (*WAPLoadInputRequest, error)
	IndexOf      WAPCultureIndexOf
}

type WAPLoadInputSteps struct {
	Source    WAPLoadSourceSteps
	Prelude   SIDPrelude
	SID       WAPSIDReadSteps
	NewRandom func() (WAPChromeRandom, error)
	// Isolated interval fixtures may provide an existing Random. Full Load
	// requires the constructor boundary at state170, after cache invalidation.
	randomRequired bool
}

// State106 through the original normalization entry. Request/Cookie receivers
// are reacquired where the IL does so, not captured before request-value reads.
func LoadWAPSource(s *WAPLoadBodyState, p WAPLoadSourceSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.RequestValue == nil {
		return wapLoadInputPending("GetRequestValue")
	}
	for _, field := range []struct {
		name string
		out  *legacy.Text
	}{{"siteid", &s.SiteID}, {"classid", &s.ClassID}, {"sid", &s.SIDTemp}} {
		value, err := p.RequestValue(legacy.TextFromString(field.name))
		if err != nil {
			return err
		}
		*field.out = value
	}
	request := func() (*WAPLoadInputRequest, error) {
		if p.Request == nil {
			return nil, wapLoadInputPending("Request")
		}
		r, err := p.Request()
		if err == nil && r == nil {
			return nil, legacy.ErrCLRNullString
		}
		return r, err
	}
	r, err := request()
	if err != nil {
		return err
	}
	if r.ServerVariables == nil {
		return wapLoadInputPending("Request.ServerVariables")
	}
	variables, err := r.ServerVariables()
	if err != nil {
		return err
	}
	if variables == nil {
		return legacy.ErrCLRNullString
	}
	if variables.Get == nil {
		return wapLoadInputPending("ServerVariables[HTTP_HOST]")
	}
	host, err := variables.Get(legacy.TextFromString("HTTP_HOST"))
	if err != nil {
		return err
	}
	if host == nil {
		return legacy.ErrCLRNullString
	}
	hostPrefix := splitUnits(host, '.')[0]
	s.HostPrefix = hostPrefix
	if textEqual(s.SIDTemp, "") {
		get := func() (*WAPLoadTailCookie, error) {
			r, err := request()
			if err != nil {
				return nil, err
			}
			if r.Cookies == nil {
				return nil, wapLoadInputPending("Request.Cookies")
			}
			cookies, err := r.Cookies()
			if err != nil {
				return nil, err
			}
			if cookies == nil {
				return nil, legacy.ErrCLRNullString
			}
			if cookies.Get == nil {
				return nil, wapLoadInputPending("Cookies[sid+host]")
			}
			return cookies.Get(concatWAPGateText(legacy.TextFromString("sid"), hostPrefix))
		}
		cookie, err := get()
		if err != nil {
			return err
		}
		if cookie != nil {
			cookie, err = get()
			if err != nil {
				return err
			}
			if cookie == nil {
				return legacy.ErrCLRNullString
			}
			if cookie.Value == nil {
				return wapLoadInputPending("Cookie.Value")
			}
			value, err := cookie.Value()
			if err != nil {
				return err
			}
			s.SIDTemp = value
		}
	}
	if s.SIDTemp == nil {
		return legacy.ErrCLRNullString
	}
	if p.IndexOf == nil {
		return wapLoadInputPending("sidtemp.IndexOf(comma)")
	}
	index, err := p.IndexOf(s.SIDTemp, legacy.TextFromString(","))
	if err != nil {
		return err
	}
	if index >= 0 {
		s.SIDTemp = splitUnits(s.SIDTemp, ',')[0]
	}
	return nil
}

// Earlier constructor/configuration gates and the later class/tail/rendering
// are mandatory. This returns only the untrusted original input-stage state.
func LoadWAPInput(s *WAPLoadBodyState, p WAPLoadInputSteps) error {
	if err := LoadWAPSource(s, p.Source); err != nil {
		return err
	}
	nonce := func() (int, error) {
		if p.NewRandom != nil {
			random, err := p.NewRandom()
			if err != nil {
				return 0, err
			}
			s.Random = random
		} else if p.randomRequired {
			return 0, wapLoadInputPending("Random constructor")
		}
		if s.Random == nil || wapNullModelReference(s.Random) {
			return 0, legacy.ErrCLRNullString
		}
		return s.Random.NextRange(5000, 99999)
	}
	if err := p.Prelude.prepareFields(s.SIDReadState, &s.ClassID, &s.R, p.Source.RequestValue, nonce); err != nil {
		return err
	}
	return ReadWAPSIDFields(s.SIDReadState, p.SID)
}

func LoadWAPInputBody(s *WAPLoadBodyState, input WAPLoadInputSteps, defaults WAPLoadDefaultsSteps, body WAPLoadBodySteps) error {
	if err := LoadWAPInput(s, input); err != nil {
		return err
	}
	// Both original intervals call the same page GetRequestValue helper; do not
	// silently switch to a differently filtered/cached parameter view mid-load.
	body.RequestValue = input.Source.RequestValue
	return LoadWAPDefaultsBody(s, s.HostPrefix, defaults, body)
}
