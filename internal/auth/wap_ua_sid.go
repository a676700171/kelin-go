package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPUASIDState = WAPLoadBodyState

type WAPUASIDSteps struct {
	// Implements original getters, including nickname's in-memory '&' to
	// fullwidth ampersand mutation. It must not simply return a raw field.
	UserText func(model any, property string) (legacy.Text, error)
	// nil uses the verified original zh-CN predicate, not a Go regexp.
	IsNotChinese func(legacy.Text) (bool, error)
}

var ErrWAPUASIDPending = errors.New("PageWap member UA/SID dependency is pending")

// ApplyWAPUASID runs the member exits 32/85/122 or guest exit 223 from the
// original account gate, stopping before state201's sid assignment/class gate.
// It is neither authentication nor a substitute for preceding site/user gates.
func ApplyWAPUASID(s *WAPUASIDState, next WAPUserGateNext, p WAPUASIDSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	switch next {
	case WAPUserGateMemberUA:
		get := func(property string) (legacy.Text, error) {
			if wapNullModelReference(s.User) {
				return nil, legacy.ErrCLRNullString
			}
			if p.UserText == nil {
				return nil, fmt.Errorf("%w: user.%s", ErrWAPUASIDPending, property)
			}
			return p.UserText(s.User, property)
		}
		if textEqual(s.MyUA, "0") {
			value, err := get("MailServerUserName")
			if err != nil {
				return err
			}
			s.MyUA = value
		}
		value, err := get("nickname")
		if err != nil {
			return err
		}
		s.Nickname = value
	case WAPUserGateGuestNext:
	default:
		return fmt.Errorf("%w: no original UA entry", ErrWAPUASIDPending)
	}
	predicate := p.IsNotChinese
	if predicate == nil {
		predicate = legacy.CLRIsNotChineseZhCN
	}
	valid, err := predicate(s.MyUA)
	if err != nil {
		return err
	}
	if !valid {
		s.MyUA = legacy.TextFromString("0")
	}
	// Validation lowercases a temporary string. The original stored MyUA and
	// SID retain their case; null TJ is not the same branch as empty TJ.
	var sid2 legacy.Text
	for _, value := range []legacy.Text{s.Ver, s.CS, s.Lang, s.MyUA, s.Width} {
		sid2 = append(sid2, '-')
		sid2 = append(sid2, value...)
	}
	s.SID2 = sid2
	if !textEqual(s.TJ, "") {
		s.SID2 = append(s.SID2, '-')
		s.SID2 = append(s.SID2, s.TJ...)
	}
	return nil
}
