package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPBookViewFaceSteps struct {
	ClassText               func(*WAPClassModel, string) (legacy.Text, error)
	ClassSetText            func(*WAPClassModel, string, legacy.Text) error
	NewRandom               func() (WAPChromeRandom, error)
	Next                    func(*WAPBookViewState, any, any, any) error
	Observe, AfterOperation func(*WAPBookViewEvent) error
	AfterStore              func(*WAPBookViewState, string, any, int) error
}

func wapBookViewFaceDependencyPending(err error) bool {
	return errors.Is(err, ErrWAPBookViewPending) || errors.Is(err, ErrWAPLoadInputPending) || errors.Is(err, ErrWAPBootstrapPending) || errors.Is(err, legacy.ErrLegacyTickCountPending)
}

// Only the original nested face try is handled here. Its completed array and
// model stores survive caught exceptions; the isVote continuation is outside it.
func LoadWAPBookViewFaces(s *WAPBookViewState, user, ad, bbs any, p WAPBookViewFaceSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapBookViewFailure); ok {
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	observe := WAPBookViewChargeSteps{Observe: p.Observe, AfterOperation: p.AfterOperation}
	get := func(name string, offset int) legacy.Text {
		column := s.Class
		return wapBookViewChargeOp(observe, "face-class-get", name, []any{column, offset}, func() (legacy.Text, error) {
			if column == nil {
				return nil, legacy.ErrCLRNullString
			}
			if p.ClassText != nil {
				return p.ClassText(column, name)
			}
			if name == "bbsFace" {
				return column.BBSFace, nil
			}
			return column.BBSType, nil
		})
	}
	set := func(name string, value legacy.Text, offset int) {
		column := s.Class
		wapBookViewChargeOp(observe, "face-class-set", name, []any{column, value, offset}, func() (bool, error) {
			if column == nil {
				return false, legacy.ErrCLRNullString
			}
			if p.ClassSetText != nil {
				return true, p.ClassSetText(column, name, value)
			}
			if name == "bbsFace" {
				column.BBSFace = value
			} else {
				column.BBSType = value
			}
			return true, nil
		})
	}
	indexOf := func(value legacy.Text, offset int) int32 {
		return wapBookViewChargeOp(observe, "face-index-of", "", []any{value, uint16('_'), offset}, func() (int32, error) {
			if value == nil {
				return 0, legacy.ErrCLRNullString
			}
			for i, unit := range value {
				if unit == '_' {
					return int32(i), nil
				}
			}
			return -1, nil
		})
	}
	split := func(value legacy.Text, delimiter uint16, offset int) []legacy.Text {
		return wapBookViewChargeOp(observe, "face-split", "", []any{value, delimiter, offset}, func() ([]legacy.Text, error) {
			if value == nil {
				return nil, legacy.ErrCLRNullString
			}
			return splitUnits(value, delimiter), nil
		})
	}
	part := func(values []legacy.Text, index, offset int) legacy.Text {
		return wapBookViewChargeOp(observe, "face-array-part", "", []any{values, index, offset}, func() (legacy.Text, error) {
			if values == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || index >= len(values) {
				return nil, &WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}
			}
			return values[index], nil
		})
	}
	store := func(name string, value any, offset int) {
		switch name {
		case "facelist":
			s.Faces = value.([]legacy.Text)
		case "facelistImg":
			s.FaceImages = value.([]legacy.Text)
		case "reShowInfo":
			s.ReplyShowInfo = value.(legacy.Text)
		}
		if p.AfterStore != nil {
			wapBookViewMust(true, p.AfterStore(s, name, value, offset))
		}
	}
	func() {
		defer func() {
			if caught := recover(); caught != nil {
				failure, ok := caught.(wapBookViewFailure)
				if !ok {
					panic(caught)
				}
				if wapBookViewFaceDependencyPending(failure.err) {
					panic(wapBookViewFailure{fmt.Errorf("%w: %w", ErrWAPBookViewPending, failure.err)})
				}
				if p.Observe != nil {
					wapBookViewMust(true, p.Observe(&WAPBookViewEvent{Stage: "face-inner-catch", Args: []any{failure.err}}))
				}
			}
		}()
		if indexOf(get("bbsFace", 0x2b29), 0x2b30) < 0 {
			set("bbsFace", legacy.TextFromString("_"), 0x2c41)
		}
		store("facelist", split(part(split(get("bbsFace", 0x2b84), '_', 0x2b99), 0, 0x2b9f), '|', 0x2bb0), 0x2bb5)
		store("facelistImg", split(part(split(get("bbsFace", 0x2bc1), '_', 0x2bd6), 1, 0x2bdc), '|', 0x2bed), 0x2bf2)
		if indexOf(get("bbsType", 0x2bfd), 0x2c04) < 0 {
			set("bbsType", legacy.TextFromString("_"), 0x2b67)
		}
		choices := split(part(split(get("bbsType", 0x2c60), '_', 0x2c75), 1, 0x2c7b), '|', 0x2c8c)
		// The reference creates a separate parameterless Random here. It does
		// not consume PageWap's already-created random instance.
		random := wapBookViewChargeOp(observe, "face-random-new", "", nil, func() (WAPChromeRandom, error) {
			if p.NewRandom == nil {
				return nil, wapBookViewPending("face independent Random constructor")
			}
			return p.NewRandom()
		})
		index := wapBookViewChargeOp(observe, "face-random-next", "", []any{random, 0, len(choices) - 1}, func() (int, error) {
			if wapNullModelReference(random) {
				return 0, legacy.ErrCLRNullString
			}
			return random.NextRange(0, len(choices)-1)
		})
		store("reShowInfo", part(choices, index, 0x2cab), 0x2cac)
	}()
	wapBookViewChargeOp(observe, "face-next", "", []any{bbs}, func() (bool, error) {
		if p.Next == nil {
			return false, wapBookViewPending("face isVote continuation")
		}
		return true, p.Next(s, user, ad, bbs)
	})
	return nil
}
