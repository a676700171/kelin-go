package auth

import "kelin-go/internal/legacy"

// The second-package WapIndex center branch bypasses default body construction,
// but not child loading or the common Visit. Keep each completed output prefix
// if a later conversion fails, as with the original three assignments.
func RenderWAPReferenceIndexCenter(s *WAPLoadBodyState, center legacy.Text, p WAPLiveIndexSteps) (bool, error) {
	if center != nil && len(center) == 0 {
		return false, nil
	}
	if s == nil || s.SIDReadState == nil || s.Class == nil {
		return true, legacy.ErrCLRNullString
	}
	classText := p.ClassText
	if classText == nil {
		classText = wapIndexClassText
	}
	title, err := classText(s.Class, "classname")
	if err != nil {
		return true, err
	}
	if p.Top == nil {
		return true, wapIndexPending("reference center showTop")
	}
	top, err := p.Top(title, s.WML)
	if err != nil {
		return true, err
	}
	if top == nil {
		return true, legacy.ErrCLRNullString
	}
	s.Output = top
	previous := s.Output
	if p.Convert == nil {
		return true, wapIndexPending("reference center ToWML")
	}
	body, err := p.Convert(center, s.WML)
	if err != nil {
		return true, err
	}
	s.Output = concatWAPGateText(previous, body)
	previous = s.Output
	if p.Down == nil {
		return true, wapIndexPending("reference center showDown")
	}
	down, err := p.Down(s.WML)
	if err != nil {
		return true, err
	}
	s.Output = concatWAPGateText(previous, down)
	return true, nil
}
