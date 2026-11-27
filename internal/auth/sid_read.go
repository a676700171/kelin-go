package auth

import "kelin-go/internal/legacy"

// SIDReadState contains untrusted page fields, not an authenticated Principal.
// Text retains original UTF-16 code units; nil means a CLR null string.
type SIDReadState struct {
	SIDTemp, SiteID, SID1, SID1Session legacy.Text
	Ver, CS, Lang, MyUA, Width, TJ     legacy.Text
	FID, UserID, SessionID             legacy.Text
}

// ReadSIDFields restores only the SID try/catch in PageWap's Load handler.
// Upstream cookie/query selection and downstream database/lock/site/SID checks
// are separate and still required. Original caught errors retain partial fields.
// sessionSID1 must come from the original session backend, not a posted value.
func ReadSIDFields(s *SIDReadState, sessionSID1 legacy.Text) {
	// Fixed-value facade for isolated vectors. Full loading reacquires the
	// session object/item and calls its actual ToString at the original point.
	_ = ReadWAPSIDFields(s, WAPSIDReadSteps{Session: func() (*WAPLoadTailSession, error) {
		return &WAPLoadTailSession{Get: func(legacy.Text) (*WAPLoadTailObject, error) {
			if sessionSID1 == nil {
				return nil, nil
			}
			return &WAPLoadTailObject{ToString: func() (legacy.Text, error) { return sessionSID1, nil }}, nil
		}}, nil
	}})
}

type WAPSIDReadSteps struct {
	Session func() (*WAPLoadTailSession, error)
	Decode  func(legacy.Text) (legacy.Text, error)
}

// The original catch retains partial fields and continues to site defaults;
// nil is not an authenticated identity. Missing adapters are not CLR exceptions
// and must escape instead of being turned into caught-success by that catch.
func ReadWAPSIDFields(s *SIDReadState, p WAPSIDReadSteps) error {
	err := readWAPSIDFields(s, p)
	if isWAPLoadInputPending(err) {
		return err
	}
	return nil
}

func readWAPSIDFields(s *SIDReadState, p WAPSIDReadSteps) error {
	if s == nil || s.SIDTemp == nil {
		return legacy.ErrCLRNullString
	}
	if containsUnit(s.SIDTemp, '-') {
		parts := splitUnits(s.SIDTemp, '-')
		for i, field := range []*legacy.Text{&s.SID1, &s.Ver, &s.CS, &s.Lang, &s.MyUA, &s.Width} {
			if i >= len(parts) {
				return ErrWAPSIDReadRange
			}
			*field = parts[i]
		}
		if len(parts) > 6 && textEqual(s.TJ, "") {
			s.TJ = parts[6]
		}
	}
	if textEqual(s.SID1, "") {
		get := func() (*WAPLoadTailObject, error) {
			if p.Session == nil {
				return nil, wapLoadInputPending("Session")
			}
			session, err := p.Session()
			if err != nil {
				return nil, err
			}
			if session == nil {
				return nil, legacy.ErrCLRNullString
			}
			if session.Get == nil {
				return nil, wapLoadInputPending("Session[sid1]")
			}
			return session.Get(legacy.TextFromString("sid1"))
		}
		object, err := get()
		if err != nil {
			return err
		}
		if object != nil {
			object, err = get()
			if err != nil {
				return err
			}
			if object == nil {
				return legacy.ErrCLRNullString
			}
			if object.ToString == nil {
				return wapLoadInputPending("Session[sid1].ToString")
			}
			value, err := object.ToString()
			if err != nil {
				return err
			}
			s.SID1 = value
			s.SID1Session = s.SID1
		}
	}
	if !textEqual(s.SID1, "") {
		decode := p.Decode
		if decode == nil {
			decode = legacy.DecodeSIDText
		}
		decoded, err := decode(s.SID1)
		if err != nil {
			return err
		}
		if decoded == nil {
			return legacy.ErrCLRNullString
		}
		parts := splitUnits(decoded, '_')
		if textEqual(s.SiteID, "0") {
			s.SiteID = parts[0]
		}
		if len(parts) < 2 {
			return ErrWAPSIDReadRange
		}
		s.FID = parts[1]
		if len(parts) < 3 {
			return ErrWAPSIDReadRange
		}
		s.UserID = parts[2]
		if len(parts) < 5 {
			return ErrWAPSIDReadRange
		}
		s.SessionID = parts[4]
	}
	if s.SID1Session != nil && !textEqual(s.SID1Session, "") {
		s.SID1 = legacy.Text{}
	}
	return nil
}

func textEqual(text legacy.Text, ascii string) bool {
	if text == nil || len(text) != len(ascii) {
		return false
	}
	for i := range len(text) {
		if text[i] != uint16(ascii[i]) {
			return false
		}
	}
	return true
}

func containsUnit(text legacy.Text, unit uint16) bool {
	for _, c := range text {
		if c == unit {
			return true
		}
	}
	return false
}

func splitUnits(text legacy.Text, separator uint16) []legacy.Text {
	parts := []legacy.Text{}
	start := 0
	for i, c := range text {
		if c == separator {
			parts = append(parts, text[start:i])
			start = i + 1
		}
	}
	return append(parts, text[start:])
}
