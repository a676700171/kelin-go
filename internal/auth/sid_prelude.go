package auth

import (
	"errors"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

// SIDPreludeState holds original mutable page fields, not an identity.
type SIDPreludeState struct {
	SIDRequestState
	R legacy.Text
}

// SIDCacheState models the three original process-wide WapTool fields. Callers
// must supply the real cache owner; this is not a per-request replacement cache.
type SIDCacheState struct {
	Enabled, Interval legacy.Text
	LastHour          int32
}

type SIDCacheFields struct {
	Text    func(name string) (legacy.Text, error)
	SetText func(name string, value legacy.Text) error
	Hour    func() (int32, error)
	SetHour func(int32) error
}

type SIDCacheKind string

const (
	SIDCacheTemp    SIDCacheKind = "ClearDataTemp"
	SIDCacheArticle SIDCacheKind = "ClearDataArticle"
	SIDCacheBBS     SIDCacheKind = "ClearDataBBS"
	SIDCacheBBSRe   SIDCacheKind = "ClearDataBBSRe"
	SIDCacheClass   SIDCacheKind = "ClearDataClass"
)

// SIDPrelude ports the interval between request source selection and SID read.
// Cache invalidation, clock and nonce boundaries preserve original call order.
type SIDPrelude struct {
	Cache      *SIDCacheState
	Fields     *SIDCacheFields
	Now        func() time.Time
	Clock      func() (time.Time, error)
	ClearCache func(SIDCacheKind, string) error
	Nonce      func() (int, error)
}

func (p SIDPrelude) Prepare(values legacy.RequestValues, filter legacy.InputFilter, state *SIDPreludeState) error {
	if state == nil || p.Cache == nil && p.Fields == nil || p.Now == nil && p.Clock == nil || p.ClearCache == nil || p.Nonce == nil {
		return errors.New("SID prelude dependencies are missing")
	}
	return p.prepareFields(&state.SIDReadState, &state.ClassID, &state.R, func(name legacy.Text) (legacy.Text, error) {
		return values.GetRequestValue(name.String(), filter, false)
	}, p.Nonce)
}

func (p SIDPrelude) prepareFields(state *SIDReadState, classID, r *legacy.Text, value func(legacy.Text) (legacy.Text, error), nonce func() (int, error)) error {
	for _, field := range []*legacy.Text{&state.SiteID, classID} {
		if _, numeric := legacy.ParseNumeric(field.String()); !numeric {
			*field = legacy.TextFromString("0")
		}
		// Numeric text is deliberately not canonicalized: "00" is not "0".
	}
	f := p.Fields
	if f == nil && p.Cache != nil {
		f = &SIDCacheFields{
			Text: func(name string) (legacy.Text, error) {
				if name == "enabled" {
					return p.Cache.Enabled, nil
				}
				return p.Cache.Interval, nil
			},
			SetText: func(name string, value legacy.Text) error {
				if name == "enabled" {
					p.Cache.Enabled = value
				} else {
					p.Cache.Interval = value
				}
				return nil
			},
			Hour:    func() (int32, error) { return p.Cache.LastHour, nil },
			SetHour: func(hour int32) error { p.Cache.LastHour = hour; return nil },
		}
	}
	if f == nil || f.Text == nil || f.SetText == nil || f.Hour == nil || f.SetHour == nil {
		return wapLoadInputPending("process-wide SID cache owner")
	}
	for _, name := range []string{"enabled", "interval"} {
		value, err := f.Text(name)
		if err != nil {
			return err
		}
		if value == nil {
			if err := f.SetText(name, legacy.TextFromString("1")); err != nil {
				return err
			}
		}
	}
	enabled, err := f.Text("enabled")
	if err != nil {
		return err
	}
	if textEqual(enabled, "1") {
		interval, err := f.Text("interval")
		if err != nil {
			return err
		}
		if !textEqual(interval, "0") {
			clock := func() (time.Time, error) {
				if p.Clock != nil {
					return p.Clock()
				}
				if p.Now == nil {
					return time.Time{}, wapLoadInputPending("DateTime.Now")
				}
				return p.Now(), nil
			}
			now, err := clock()
			if err != nil {
				return err
			}
			hour, err := f.Hour()
			if err != nil {
				return err
			}
			difference := int32(now.In(legacy.Shanghai()).Hour()) - hour
			interval, err = f.Text("interval")
			if err != nil {
				return err
			}
			if textEqual(interval, strconv.FormatInt(int64(difference), 10)) {
				// The original reads Now again, then updates its checkpoint BEFORE
				// any clear. A partial failure retains that update and earlier clears.
				now, err = clock()
				if err != nil {
					return err
				}
				if err := f.SetHour(int32(now.In(legacy.Shanghai()).Hour())); err != nil {
					return err
				}
				for _, kind := range []SIDCacheKind{SIDCacheTemp, SIDCacheArticle, SIDCacheBBS, SIDCacheBBSRe, SIDCacheClass} {
					if p.ClearCache == nil {
						return wapLoadInputPending(string(kind))
					}
					if err := p.ClearCache(kind, "0"); err != nil {
						return err
					}
				}
			}
		}
	}
	if nonce == nil {
		return wapLoadInputPending("Random.Next")
	}
	n, err := nonce()
	if err != nil {
		return err
	}
	if n < 5000 || n >= 99999 {
		return errors.New("SID prelude nonce violated Random.Next bounds")
	}
	*r = legacy.TextFromString(strconv.Itoa(n))
	state.FID = *r
	if value == nil {
		return wapLoadInputPending("GetRequestValue(TJ)")
	}
	tj, err := value(legacy.TextFromString("TJ"))
	if err != nil {
		return err
	}
	if !textEqual(tj, "") {
		tj, err = value(legacy.TextFromString("TJ"))
		if err != nil {
			return err
		}
		if _, numeric := legacy.ParseNumeric(tj.String()); numeric {
			state.TJ, err = value(legacy.TextFromString("TJ"))
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// ReadRequestSID composes only the now-verified source/prelude/read interval.
// Earlier lifecycle gates and subsequent site/account/SidTimeOut verification
// remain mandatory. sessionSID1 must come from the original session backend.
func (p SIDPrelude) ReadRequestSID(values legacy.RequestValues, filter legacy.InputFilter, host, cookies, sessionSID1 legacy.Text, state *SIDPreludeState) error {
	if state == nil {
		return errors.New("SID request state is missing")
	}
	if err := SelectRequestSID(values, filter, host, cookies, &state.SIDRequestState); err != nil {
		return err
	}
	if err := p.Prepare(values, filter, state); err != nil {
		return err
	}
	ReadSIDFields(&state.SIDReadState, sessionSID1)
	return nil
}
