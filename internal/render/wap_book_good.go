package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookGoodRenderSteps = WAPBookLockRenderSteps

type WAPBookGoodRenderError struct{ Kind string }

func (e *WAPBookGoodRenderError) Error() string   { return e.Kind }
func (e *WAPBookGoodRenderError) CLRType() string { return e.Kind }

func RenderWAPBookGood(s *auth.WAPBookGoodState, p WAPBookGoodRenderSteps) (bool, error) {
	if s == nil {
		return false, &WAPBookGoodRenderError{"System.NullReferenceException"}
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
	return renderWAPBookTopGood(func() *auth.WAPLoadBodyState { return s.WAPLoadBodyState }, field, p, true, auth.ErrWAPBookGoodPending, &WAPBookGoodRenderError{"System.NullReferenceException"})
}
