package legacy

import "strconv"

var mobileAddClassKeys = []string{"classname", "typeid", "adminusername", "ismodel", "ishidden", "password", "siterowremark", "needMoney", "subMoney", "allowUser", "rank"}

// MobileAddClassState is the Page_Load state around the separate manager gate.
// It contains only the original recognized fields; INFO is not request input.
type MobileAddClassState struct {
	Action, Info string
	Values       map[string]Text
	ready        bool
}

func PrepareMobileAddClass(values RequestValues, filter InputFilter, managerGate func() error) (MobileAddClassState, error) {
	s := MobileAddClassState{Values: make(map[string]Text, len(mobileAddClassKeys))}
	action, err := values.GetRequestValue("action", filter, false)
	if err != nil {
		return s, err
	}
	s.Action = action.String()
	if err := managerGate(); err != nil {
		return s, err
	}
	for _, key := range mobileAddClassKeys {
		s.Values[key] = nil
	}
	s.Values["ismodel"], s.Values["ishidden"] = TextFromString("10"), TextFromString("0")
	if s.Action != "gomod" {
		return s, nil
	}
	for _, key := range mobileAddClassKeys {
		value, err := values.GetRequestValue(key, filter, false)
		if err != nil {
			return s, err
		}
		s.Values[key] = value
	}
	for _, key := range []string{"classname", "typeid", "ismodel", "ishidden"} {
		if len(s.Values[key].Trim()) == 0 {
			s.Info = "NULL"
			break
		}
	}
	s.ready = s.Info == ""
	return s, nil
}

func (s MobileAddClassState) NeedsTemplates() bool { return s.Info != "OK" }

// Save preserves INSERT/identity -> independent rank UPDATE without rollback.
// Callback errors are returned to the caller, which must separately reproduce
// the original ERROR formatting rather than fabricating a success response.
func (s *MobileAddClassState) Save(insert func() (*int64, error), update func(string, int64) error) error {
	if !s.ready || s.Action != "gomod" || s.Info != "" {
		return nil
	}
	id, err := insert()
	if err != nil {
		return err
	}
	if id == nil {
		s.Info = "ERR"
		return nil
	}
	rank := s.Values["rank"]
	if len(rank.Trim()) == 0 {
		if err := update(strconv.FormatInt(*id, 10), *id); err != nil {
			return err
		}
	} else if _, numeric := ParseNumeric(rank.String()); numeric {
		// The original passes the rank literal, including its whitespace/NUL,
		// to SQL. Its dialect/storage translation is a separate boundary.
		if err := update(rank.String(), *id); err != nil {
			return err
		}
	}
	s.Info = "OK"
	return nil
}
