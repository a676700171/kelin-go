package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func facesBasicState() *WAPBookViewState {
	s := replyListBasicState()
	s.Class.BBSFace = legacy.TextFromString("one|| three_a.png|b.png")
	s.Class.BBSType = legacy.TextFromString("type_first|second|last")
	s.ReplyShowInfo = legacy.TextFromString("old-reply")
	return s
}

func TestWAPBookViewFacesNilFrame(t *testing.T) {
	for _, s := range []*WAPBookViewState{nil, {}, {WAPLoadBodyState: &WAPLoadBodyState{}}} {
		if err := LoadWAPBookViewFaces(s, nil, nil, nil, WAPBookViewFaceSteps{}); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("missing prepared frame did not preserve CLR null", err)
		}
	}
}

func TestWAPBookViewFacesPreservesArraysAndIndependentRandomBounds(t *testing.T) {
	s := facesBasicState()
	s.Random = chromeTestRandom(func(int, int) (int, error) { t.Fatal("consumed PageWap Random"); return 0, nil })
	constructors, calls, next := 0, 0, 0
	user, ad, bbs := &struct{}{}, &struct{}{}, &struct{}{}
	p := WAPBookViewFaceSteps{
		NewRandom: func() (WAPChromeRandom, error) {
			constructors++
			return chromeTestRandom(func(min, max int) (int, error) {
				calls++
				if min != 0 || max != 2 {
					t.Fatal("changed original exclusive bound", min, max)
				}
				return 1, nil
			}), nil
		},
		Next: func(frame *WAPBookViewState, u, a, b any) error {
			next++
			if frame != s || u != user || a != ad || b != bbs {
				t.Fatal("continuation lost original frame")
			}
			return nil
		},
	}
	if err := LoadWAPBookViewFaces(s, user, ad, bbs, p); err != nil {
		t.Fatal(err)
	}
	if constructors != 1 || calls != 1 || next != 1 || !reflect.DeepEqual(s.Faces, []legacy.Text{legacy.TextFromString("one"), legacy.TextFromString(""), legacy.TextFromString(" three")}) || !reflect.DeepEqual(s.FaceImages, []legacy.Text{legacy.TextFromString("a.png"), legacy.TextFromString("b.png")}) || !textEqual(s.ReplyShowInfo, "second") {
		t.Fatal("trimmed empty items, repaired mismatched arrays or changed original choice", constructors, calls, next, s.Faces, s.FaceImages, s.ReplyShowInfo)
	}
}

func TestWAPBookViewFacesNoDelimiterSetsOriginalUnderscores(t *testing.T) {
	s := facesBasicState()
	s.Class.BBSFace, s.Class.BBSType = legacy.TextFromString("plain"), legacy.TextFromString("")
	calls, next := 0, 0
	p := WAPBookViewFaceSteps{
		NewRandom: func() (WAPChromeRandom, error) {
			return chromeTestRandom(func(min, max int) (int, error) {
				calls++
				if min != 0 || max != 0 {
					t.Fatal("original singleton Next(0,0) was repaired", min, max)
				}
				return 0, nil
			}), nil
		},
		Next: func(*WAPBookViewState, any, any, any) error { next++; return nil },
	}
	if err := LoadWAPBookViewFaces(s, nil, nil, nil, p); err != nil || calls != 1 || next != 1 || !textEqual(s.Class.BBSFace, "_") || !textEqual(s.Class.BBSType, "_") || len(s.Faces) != 1 || len(s.FaceImages) != 1 || !textEqual(s.Faces[0], "") || !textEqual(s.FaceImages[0], "") || !textEqual(s.ReplyShowInfo, "") {
		t.Fatal("default setters or empty split differ", err, calls, next)
	}
}

func TestWAPBookViewFacesNullFieldsCatchAndKeepPartialStores(t *testing.T) {
	for _, field := range []string{"face", "type"} {
		t.Run(field, func(t *testing.T) {
			s := facesBasicState()
			oldFaces := []legacy.Text{legacy.TextFromString("old-name")}
			oldImages := []legacy.Text{legacy.TextFromString("old-image")}
			s.Faces, s.FaceImages = oldFaces, oldImages
			if field == "face" {
				s.Class.BBSFace = nil
			} else {
				s.Class.BBSType = nil
			}
			catches, next, constructors := 0, 0, 0
			p := WAPBookViewFaceSteps{
				Observe: func(e *WAPBookViewEvent) error {
					if e.Stage == "face-inner-catch" {
						catches++
						if !errors.Is(e.Args[0].(error), legacy.ErrCLRNullString) {
							t.Fatal("wrong null exception")
						}
					}
					return nil
				},
				NewRandom: func() (WAPChromeRandom, error) { constructors++; return legacy.NewFrameworkRandom(0), nil },
				Next:      func(*WAPBookViewState, any, any, any) error { next++; return nil },
			}
			if err := LoadWAPBookViewFaces(s, nil, nil, nil, p); err != nil || catches != 1 || next != 1 || constructors != 0 || !textEqual(s.ReplyShowInfo, "old-reply") {
				t.Fatal("inner null catch or continuation differs", err)
			}
			if field == "face" {
				if &s.Faces[0] != &oldFaces[0] || &s.FaceImages[0] != &oldImages[0] {
					t.Fatal("null face reset arrays")
				}
			} else if len(s.Faces) != 3 || len(s.FaceImages) != 2 {
				t.Fatal("caught null type rolled back completed face stores")
			}
		})
	}
}

func TestWAPBookViewFacesDependencyPendingEscapesInnerCatch(t *testing.T) {
	for _, dependency := range []error{ErrWAPBookViewPending, ErrWAPLoadInputPending, ErrWAPBootstrapPending, legacy.ErrLegacyTickCountPending} {
		t.Run(dependency.Error(), func(t *testing.T) {
			s := facesBasicState()
			next, catches := 0, 0
			p := WAPBookViewFaceSteps{
				NewRandom: func() (WAPChromeRandom, error) { return nil, dependency },
				Observe: func(e *WAPBookViewEvent) error {
					if e.Stage == "face-inner-catch" {
						catches++
					}
					return nil
				},
				Next: func(*WAPBookViewState, any, any, any) error { next++; return nil },
			}
			if err := LoadWAPBookViewFaces(s, nil, nil, nil, p); !errors.Is(err, ErrWAPBookViewPending) || !errors.Is(err, dependency) || catches != 0 || next != 0 || len(s.Faces) != 3 || !textEqual(s.ReplyShowInfo, "old-reply") {
				t.Fatal("unfinished dependency was swallowed or completed stores lost", err)
			}
		})
	}
	s := facesBasicState()
	if err := LoadWAPBookViewFaces(s, nil, nil, nil, WAPBookViewFaceSteps{}); !errors.Is(err, ErrWAPBookViewPending) || !textEqual(s.ReplyShowInfo, "old-reply") {
		t.Fatal("missing independent factory invented Random", err)
	}
}

func TestWAPBookViewFacesNextRemainsOutsideCatch(t *testing.T) {
	for _, missing := range []bool{false, true} {
		s := facesBasicState()
		failure := errors.New("continuation failure")
		catches := 0
		p := WAPBookViewFaceSteps{
			NewRandom: func() (WAPChromeRandom, error) { return legacy.NewFrameworkRandom(0), nil },
			Observe: func(e *WAPBookViewEvent) error {
				if e.Stage == "face-inner-catch" {
					catches++
				}
				return nil
			},
		}
		if !missing {
			p.Next = func(*WAPBookViewState, any, any, any) error { return failure }
		}
		err := LoadWAPBookViewFaces(s, nil, nil, nil, p)
		if catches != 0 || (missing && !errors.Is(err, ErrWAPBookViewPending)) || (!missing && err != failure) {
			t.Fatal("Next swallowed as face catch", missing, err)
		}
	}
}

func TestWAPBookViewFacesCapturesReceiverOnlyForReachedCall(t *testing.T) {
	s := facesBasicState()
	initial := s.Class
	alternate := NewWAPClassModel()
	alternate.BBSFace, alternate.BBSType = legacy.TextFromString("replacement_r.png"), legacy.TextFromString("type_reply")
	getters, next := 0, 0
	p := WAPBookViewFaceSteps{
		Observe: func(e *WAPBookViewEvent) error {
			if e.Stage == "face-class-get" {
				getters++
				if getters == 1 {
					s.Class = alternate
				}
			}
			return nil
		},
		ClassText: func(receiver *WAPClassModel, name string) (legacy.Text, error) {
			if getters == 1 && receiver != initial {
				t.Fatal("first getter did not retain captured receiver")
			}
			if getters > 1 && receiver != alternate {
				t.Fatal("later getters reused stale class")
			}
			if name == "bbsFace" {
				return receiver.BBSFace, nil
			}
			return receiver.BBSType, nil
		},
		NewRandom: func() (WAPChromeRandom, error) { return legacy.NewFrameworkRandom(0), nil },
		Next:      func(*WAPBookViewState, any, any, any) error { next++; return nil },
	}
	if err := LoadWAPBookViewFaces(s, nil, nil, nil, p); err != nil || next != 1 || getters != 5 || !textEqual(s.Faces[0], "replacement") || !textEqual(s.FaceImages[0], "r.png") {
		t.Fatal("dynamic receiver capture differs", err)
	}
}
