package auth

import "kelin-go/internal/legacy"

type WAPReferenceIndexJSONSteps struct {
	RequestValue func(legacy.Text) (legacy.Text, error)
	Convert      func(legacy.Text, *WAPWMLContext) (legacy.Text, error)
	Clear        func() error
	Serialize    func(*WAPClassList) (legacy.Text, error)
	Write        func(legacy.Text) error
	End          func() error
}

// WapIndex's reference output branch mutates the shared child models, then
// clears the response before serialization. Completed mutations are not undone.
func WriteWAPReferenceIndexJSON(s *WAPLoadBodyState, p WAPReferenceIndexJSONSteps) (bool, error) {
	if p.RequestValue == nil {
		return false, wapIndexPending("reference output GetRequestValue")
	}
	output, err := p.RequestValue(legacy.TextFromString("output"))
	if err != nil || !textEqual(output, "json") {
		return false, err
	}
	if s == nil {
		return true, legacy.ErrCLRNullString
	}
	for i := 0; s.Children != nil && i < len(s.Children.Rows); i++ {
		for field := 0; field < 3; field++ {
			// Re-read each receiver between statements, but retain it across
			// ToWML, which can change the live list or model fields.
			if s.Children == nil {
				return true, legacy.ErrCLRNullString
			}
			if i >= len(s.Children.Rows) {
				return true, ErrWAPIndexRange
			}
			model := s.Children.Rows[i]
			if model == nil {
				return true, legacy.ErrCLRNullString
			}
			var target *legacy.Text
			switch field {
			case 0:
				target = &model.Introduce
			case 1:
				target = &model.DownTip
			case 2:
				target = &model.RowRemark
			}
			if p.Convert == nil {
				return true, wapIndexPending("reference output ToWML")
			}
			value, err := p.Convert(*target, s.WML)
			if err != nil {
				return true, err
			}
			*target = value
		}
	}
	if p.Clear == nil {
		return true, wapIndexPending("reference output Clear")
	}
	if err := p.Clear(); err != nil {
		return true, err
	}
	if p.Serialize == nil {
		return true, wapIndexPending("reference output SerializeObject")
	}
	encoded, err := p.Serialize(s.Children)
	if err != nil {
		return true, err
	}
	if p.Write == nil {
		return true, wapIndexPending("reference output Write")
	}
	if err := p.Write(encoded); err != nil {
		return true, err
	}
	if p.End == nil {
		return true, wapIndexPending("reference output End")
	}
	return true, p.End()
}
