package httpapp

import (
	"context"
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func newBookReplyShowClassBindingFrame(t *testing.T) *auth.WAPBookReplyState {
	t.Helper()
	s, err := auth.NewWAPBookReplyState(func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("reply-instance"), nil })
	if err != nil {
		t.Fatal(err)
	}
	s.SiteID, s.ClassID, s.ID, s.OT = legacy.TextFromString("1000"), legacy.TextFromString("42"), legacy.TextFromString("101"), legacy.TextFromString("0")
	s.Class = &auth.WAPClassModel{IsModel: 0, BBSFace: legacy.TextFromString("a|b_img1|img2"), BBSType: legacy.TextFromString("kind_show1|show2")}
	s.Site = &auth.WAPUserModel{MaxPerPageDefault: 6}
	s.Book = &auth.WAPBBSModel{BookRe: 11}
	return s
}

type bookReplyShowClassBindingRandom struct{}

func (bookReplyShowClassBindingRandom) NextRange(min, max int) (int, error) { return min, nil }

func fakeBookReplyShowClassBindingLeaves(p auth.WAPBookReplyShowClassSteps) auth.WAPBookReplyShowClassSteps {
	p.NewReply = func(legacy.Text) (any, error) { return &struct{}{}, nil }
	p.GetListVo = func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*auth.WAPBBSReplyList, error) {
		return &auth.WAPBBSReplyList{}, nil
	}
	p.GetPageLink = func(_, _ legacy.Text, _, _, _ int64, link legacy.Text) (legacy.Text, error) { return link, nil }
	p.OpenCache = func() (legacy.Text, error) { return legacy.TextFromString("0"), nil }
	p.NewRandom = func() (auth.WAPChromeRandom, error) { return bookReplyShowClassBindingRandom{}, nil }
	return p
}

func TestWAPBookReplyAddShowClassBindingReadsSameRequestTwice(t *testing.T) {
	s := newBookReplyShowClassBindingFrame(t)
	reads, numbers, books, resolves := 0, 0, 0, 0
	stop := errors.Join(auth.ErrWAPBookReplyPending, errors.New("stop at second page read"))
	f := LegacyFlow{WAPBLL: &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolves++
		if instance.String() != "reply-instance" {
			t.Fatal("ShowClass resolved a different instance")
		}
		return &repository.WAPBLLConnection{}, nil
	}}}
	p := f.bindBookReplyAdd(context.Background(), s, nil, auth.WAPHomepageSteps{}, nil, auth.WAPBookReplyAddSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			reads++
			if key.String() != "page" {
				t.Fatal("different request key", key.String())
			}
			if reads == 1 {
				return legacy.TextFromString("1"), nil
			}
			return nil, stop
		},
		ClassNumber: func(model *auth.WAPClassModel, name string) (int64, error) {
			numbers++
			if model != s.Class || name != "ismodel" {
				t.Fatal("different class getter")
			}
			if numbers == 1 {
				return 1, nil
			}
			return 7, nil
		},
		BookNumber: func(model *auth.WAPBBSModel, name string) (int64, error) {
			books++
			if model != s.Book || name != "book_re" {
				t.Fatal("different book getter")
			}
			return 23, nil
		},
		Observe: func(*auth.WAPBookReplyEvent) error { t.Fatal("Add observer leaked into ShowClass"); return nil },
	})
	if reads != 0 || numbers != 0 || books != 0 || resolves != 0 {
		t.Fatal("binding eagerly read a dependency")
	}
	if err := p.ShowClass(s); !errors.Is(err, stop) {
		t.Fatal("lost same-request override or pending boundary", err)
	}
	if reads != 2 || numbers != 2 || books != 1 || resolves != 1 || s.PageSize != 7 || s.Total != 23 {
		t.Fatal("getter timing or dynamic values changed", reads, numbers, books, resolves, s.PageSize, s.Total)
	}
}

func TestWAPBookReplyAddShowClassBindingDynamicModelOverrides(t *testing.T) {
	s := newBookReplyShowClassBindingFrame(t)
	reads, sites, books := 0, 0, 0
	faceReads, typeReads := 0, 0
	p := bookReplyShowClassStepsForAdd(auth.WAPBookReplyAddSteps{
		RequestValue: func(legacy.Text) (legacy.Text, error) {
			reads++
			return legacy.TextFromString("2"), nil
		},
		ClassNumber: func(*auth.WAPClassModel, string) (int64, error) { return 0, nil },
		SiteNumber: func(model any, name string) (int64, error) {
			sites++
			if model != s.Site || name != "MaxPerPage_Default" {
				t.Fatal("different site getter")
			}
			return 9, nil
		},
		BookNumber: func(*auth.WAPBBSModel, string) (int64, error) { books++; return 29, nil },
		ClassText: func(model *auth.WAPClassModel, name string) (legacy.Text, error) {
			if model != s.Class {
				t.Fatal("different class owner")
			}
			if name == "bbsFace" {
				values := []string{"check_ignored", "smile|wink_ignored", "ignored_img-a|img-b"}
				value := values[faceReads]
				faceReads++
				return legacy.TextFromString(value), nil
			}
			values := []string{"type_probe", "ignored_show-a|show-b|show-c"}
			value := values[typeReads]
			typeReads++
			return legacy.TextFromString(value), nil
		},
	})
	p = fakeBookReplyShowClassBindingLeaves(p)
	queries := 0
	p.GetListVo = func(_ any, size, page int64, _, _, _ legacy.Text, total int64, _ int32) (*auth.WAPBBSReplyList, error) {
		queries++
		if size != 9 || page != 2 || total != 29 {
			t.Fatal("query did not retain fresh callback values", size, page, total)
		}
		return &auth.WAPBBSReplyList{}, nil
	}
	if err := auth.LoadWAPBookReplyShowClass(s, p); err != nil {
		t.Fatal(err)
	}
	if reads != 2 || sites != 1 || books != 1 || queries != 1 || faceReads != 3 || typeReads != 2 || s.Index != 9 {
		t.Fatal("dynamic getter/request timing changed", reads, sites, books, queries, faceReads, typeReads, s.Index)
	}
	if !slices.Equal(s.Faces[0], legacy.TextFromString("smile")) || !slices.Equal(s.FaceImages[0], legacy.TextFromString("img-a")) || s.ReplyShowInfo.String() != "show-a" {
		t.Fatal("class text override was replaced or cached")
	}
}

func TestWAPBookReplyAddShowClassBindingDefaultModelsAndFormatter(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(map[bool]string{false: "default", true: "override"}[custom], func(t *testing.T) {
			s := newBookReplyShowClassBindingFrame(t)
			showAll := "0"
			settings, err := legacy.NewAppSettings(map[string]*string{"KL_ShowAllError": &showAll})
			if err != nil {
				t.Fatal(err)
			}
			input := auth.WAPBookReplyAddSteps{RequestValue: func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString(""), nil }}
			formatterCalls := 0
			if custom {
				input.ErrorToString = func(value legacy.Text) (legacy.Text, error) {
					formatterCalls++
					return legacy.TextFromString("override:" + value.String()), nil
				}
			}
			bound := (LegacyFlow{WAPSettings: settings}).bindBookReplyAdd(context.Background(), s, nil, auth.WAPHomepageSteps{}, nil, input)
			p := fakeBookReplyShowClassBindingLeaves(bookReplyShowClassStepsForAdd(bound))
			if p.ExceptionString != nil || p.Observe != nil {
				t.Fatal("Add exception/observer boundary was copied to ShowClass")
			}
			if err := auth.LoadWAPBookReplyShowClass(s, p); err != nil || s.PageSize != 6 || s.Total != 11 || s.ReplyShowInfo.String() != "show1" {
				t.Fatal("default model path changed", err, s.PageSize, s.Total, s.ReplyShowInfo.String())
			}
			if formatterCalls != 0 {
				t.Fatal("formatter ran on successful ShowClass")
			}
			// This formatter is a controlled ShowClass-only leaf, not an Add native stack.
			failure := errors.New("controlled ShowClass request error")
			p.RequestValue = func(legacy.Text) (legacy.Text, error) { return nil, failure }
			p.ExceptionString = func(err error) (legacy.Text, error) {
				if !errors.Is(err, failure) {
					t.Fatal("different ShowClass exception")
				}
				return legacy.TextFromString("showclass&\r\nstack"), nil
			}
			if err := auth.LoadWAPBookReplyShowClass(s, p); err != nil {
				t.Fatal(err)
			}
			want := "showclass&amp;\r<br/>"
			if custom {
				want = "override:showclass&\r\nstack"
				if formatterCalls != 1 {
					t.Fatal("custom formatter lost")
				}
			}
			if s.ERROR.String() != want {
				t.Fatal("ShowClass lost Add's configured error formatter", s.ERROR.String(), want)
			}
		})
	}
}

func TestWAPBookReplyAddShowClassBindingExplicitContinuation(t *testing.T) {
	s := newBookReplyShowClassBindingFrame(t)
	calls := 0
	stop := errors.New("explicit ShowClass")
	p := (LegacyFlow{}).bindBookReplyAdd(context.Background(), s, nil, auth.WAPHomepageSteps{}, nil, auth.WAPBookReplyAddSteps{
		ShowClass: func(frame *auth.WAPBookReplyState) error {
			calls++
			if frame != s {
				t.Fatal("different continuation frame")
			}
			return stop
		},
	})
	if err := p.ShowClass(s); err != stop || calls != 1 {
		t.Fatal("explicit ShowClass overwritten", err, calls)
	}
}
