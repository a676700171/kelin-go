package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPBookViewState struct {
	*WAPLoadBodyState
	InstanceName, ShowPreNextTitle, ID legacy.Text
	Ad                                 *WAPAdShowModel
	Book                               *WAPBBSModel
	ReplyList, ReplyListTop, VoteList  any
	Faces, FaceImages                  []legacy.Text
	ReplyShowInfo                      legacy.Text
	HTML, PreNextTitle                 *legacy.Text
	LPage, Content, View, ViewLeave    legacy.Text
	ERROR, SType, STypeLink            legacy.Text
	ThreePageType, LinkURL             legacy.Text
	HTTPStartURL, State, Type          legacy.Text
	DownLink                           legacy.Text
	K, TotalPage, PageSize             int64
	CurrentPage                        int64
	ToUser                             any
}

var ErrWAPBookViewPending = errors.New("original Book_View dependency is pending")

func wapBookViewPending(name string) error {
	return fmt.Errorf("%w: %s", ErrWAPBookViewPending, name)
}

type wapBookViewConstructorHooks struct {
	BeforeConfig func(*WAPBookViewState) error
	Store        func(*WAPBookViewState, string, any) error
	Base         func(*WAPBookViewState) (*WAPLoadBodyState, error)
}

func NewWAPBookViewState(config func(legacy.Text) (legacy.Text, error)) (*WAPBookViewState, error) {
	return newWAPBookViewState(config, nil)
}

// Both derived configuration reads precede the original PageWap constructor.
func newWAPBookViewState(config func(legacy.Text) (legacy.Text, error), hooks *wapBookViewConstructorHooks) (*WAPBookViewState, error) {
	s := &WAPBookViewState{WAPLoadBodyState: &WAPLoadBodyState{SIDReadState: &SIDReadState{}}}
	if hooks != nil && hooks.BeforeConfig != nil {
		if err := hooks.BeforeConfig(s); err != nil {
			return s, err
		}
	}
	store := func(name string, value any, assign func()) error {
		assign()
		if hooks != nil && hooks.Store != nil {
			return hooks.Store(s, name, value)
		}
		return nil
	}
	t := legacy.TextFromString
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"InstanceName", &s.InstanceName}, {"KL_ShowPreNextTitle_bbs", &s.ShowPreNextTitle}} {
		if config == nil {
			return s, wapBookViewPending("GetAppString(" + f.name + ")")
		}
		value, err := config(t(f.name))
		if err != nil {
			return s, err
		}
		name := f.name
		if name == "InstanceName" {
			name = "a"
		}
		if err := store(name, value, func() { *f.out = value }); err != nil {
			return s, err
		}
	}
	if err := store("id", t("0"), func() { s.ID = t("0") }); err != nil {
		return s, err
	}
	ad := NewWAPAdShowModel()
	if err := store("adVo", ad, func() { s.Ad = ad }); err != nil {
		return s, err
	}
	book := NewWAPBBSModel()
	if err := store("bookVo", book, func() { s.Book = book }); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *any
	}{{"relistVo", &s.ReplyList}, {"relistVoTop", &s.ReplyListTop}, {"vlistVo", &s.VoteList}} {
		if err := store(f.name, nil, func() { *f.out = nil }); err != nil {
			return s, err
		}
	}
	empty := t("")
	if err := store("reShowInfo", empty, func() { s.ReplyShowInfo = empty }); err != nil {
		return s, err
	}
	html := make(legacy.Text, 0, 16)
	if err := store("strhtml", &html, func() { s.HTML = &html }); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"lpage", &s.LPage}, {"content", &s.Content}, {"view", &s.View}, {"viewLeave", &s.ViewLeave}} {
		if err := store(f.name, empty, func() { *f.out = empty }); err != nil {
			return s, err
		}
	}
	preNext := make(legacy.Text, 0, 16)
	if err := store("preNextTitle", &preNext, func() { s.PreNextTitle = &preNext }); err != nil {
		return s, err
	}
	if err := store("ERROR", empty, func() { s.ERROR = empty }); err != nil {
		return s, err
	}
	if err := store("k", int64(0), func() { s.K = 0 }); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{
		{"stype", &s.SType}, {"stypelink", &s.STypeLink}, {"threePageType", &s.ThreePageType},
		{"linkURL", &s.LinkURL}, {"http_start_url", &s.HTTPStartURL},
	} {
		if err := store(f.name, empty, func() { *f.out = empty }); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name  string
		out   *int64
		value int64
	}{{"totalPage", &s.TotalPage, 0}, {"pageSize", &s.PageSize, 1000}, {"CurrentPage", &s.CurrentPage, 1}} {
		if err := store(f.name, f.value, func() { *f.out = f.value }); err != nil {
			return s, err
		}
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{{"state", &s.State}, {"type", &s.Type}} {
		if err := store(f.name, empty, func() { *f.out = empty }); err != nil {
			return s, err
		}
	}
	if err := store("toUserVo", nil, func() { s.ToUser = nil }); err != nil {
		return s, err
	}
	if err := store("downLink", empty, func() { s.DownLink = empty }); err != nil {
		return s, err
	}
	if hooks != nil && hooks.Base != nil {
		base, err := hooks.Base(s)
		if err != nil {
			return s, err
		}
		s.WAPLoadBodyState = base
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, nil
}

type WAPBookViewEvent struct {
	Stage, Name string
	Args        []any
	Value       any
	Completed   bool
}

type wapBookViewFailure struct{ err error }

func wapBookViewMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookViewFailure{err})
	}
	return v
}

func wapBookViewOp[T any](p WAPBookViewPageSteps, stage, name string, args []any, action func() (T, error)) T {
	e := &WAPBookViewEvent{Stage: stage, Name: name, Args: args}
	if p.Observe != nil {
		wapBookViewMust(true, p.Observe(e))
	}
	v := wapBookViewMust(action())
	e.Value, e.Completed = v, true
	return v
}

func wapBookViewRead[T any](p WAPBookViewPageSteps, name string, field *T) T {
	return wapBookViewOp(p, "field-get", name, nil, func() (T, error) { return *field, nil })
}

func wapBookViewSet[T any](p WAPBookViewPageSteps, name string, field *T, value T) {
	wapBookViewOp(p, "field-set", name, []any{value}, func() (T, error) { *field = value; return value, nil })
}
