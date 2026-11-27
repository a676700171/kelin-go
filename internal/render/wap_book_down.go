package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookDownRenderSteps = WAPBookLockRenderSteps

type WAPBookDownRenderError struct{ Kind string }

func (e *WAPBookDownRenderError) Error() string   { return e.Kind }
func (e *WAPBookDownRenderError) CLRType() string { return e.Kind }

func RenderWAPBookDown(s *auth.WAPBookDownState, p WAPBookDownRenderSteps) (bool, error) {
	if s == nil {
		return false, &WAPBookDownRenderError{"System.NullReferenceException"}
	}
	field := func(name string) legacy.Text {
		switch name {
		case "id":
			return s.ID
		case "lpage":
			return s.LPage
		case "tops":
			return s.Tops
		case "INFO":
			return s.INFO
		case "ERROR":
			return s.ERROR
		}
		return nil
	}
	return renderWAPBookEndDown(func() *auth.WAPLoadBodyState { return s.WAPLoadBodyState }, field, p, true, auth.ErrWAPBookDownPending, &WAPBookDownRenderError{"System.NullReferenceException"})
}
