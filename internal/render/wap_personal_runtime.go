package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPPersonalRenderError struct{ Kind string }

func (e *WAPPersonalRenderError) Error() string   { return e.Kind }
func (e *WAPPersonalRenderError) CLRType() string { return e.Kind }

type wapPersonalRenderFailure struct{ err error }

func personalRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapPersonalRenderFailure{err})
	}
	return v
}

func recoverPersonalRender(err *error) {
	if r := recover(); r != nil {
		if f, ok := r.(wapPersonalRenderFailure); ok {
			*err = f.err
		} else {
			panic(r)
		}
	}
}

func personalRenderNull() {
	panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.NullReferenceException"}})
}

type wapPersonalRenderRuntime struct {
	s       *auth.WAPLoadBodyState
	p       WAPBookLockRenderSteps
	pending error
}

func newPersonalRenderRuntime(s *auth.WAPLoadBodyState, p WAPBookLockRenderSteps, pending error) wapPersonalRenderRuntime {
	if s == nil || s.SIDReadState == nil {
		personalRenderNull()
	}
	return wapPersonalRenderRuntime{s: s, p: p, pending: pending}
}

func (r wapPersonalRenderRuntime) need(ok bool) {
	if !ok {
		panic(wapPersonalRenderFailure{r.pending})
	}
}

func (r wapPersonalRenderRuntime) lang(v legacy.Text) legacy.Text {
	if r.p.GetLang != nil {
		return personalRenderMust(r.p.GetLang(v))
	}
	return personalRenderMust(auth.GetWAPLang(v, r.s.Lang))
}

func (r wapPersonalRenderRuntime) response() func(legacy.Text) error {
	if r.p.Response != nil {
		return personalRenderMust(r.p.Response())
	}
	r.need(r.p.Write != nil)
	return r.p.Write
}

func (r wapPersonalRenderRuntime) write(expr func() legacy.Text) {
	receiver := r.response()
	value := expr()
	if receiver == nil {
		personalRenderNull()
	}
	personalRenderMust(true, receiver(value))
}

func (r wapPersonalRenderRuntime) literal(v string) {
	r.write(func() legacy.Text { return legacy.TextFromString(v) })
}

func (r wapPersonalRenderRuntime) top(v string) {
	r.write(func() legacy.Text {
		title := r.lang(legacy.TextFromString(v))
		r.need(r.p.Top != nil)
		return personalRenderMust(r.p.Top(title, r.s.WML))
	})
}

func (r wapPersonalRenderRuntime) clear() {
	if r.response() == nil {
		personalRenderNull()
	}
	r.need(r.p.Clear != nil)
	personalRenderMust(true, r.p.Clear())
}

func (r wapPersonalRenderRuntime) end() error {
	if r.response() == nil {
		personalRenderNull()
	}
	r.need(r.p.End != nil)
	return r.p.End()
}

func (r wapPersonalRenderRuntime) convert(v legacy.Text) legacy.Text {
	r.need(r.p.Convert != nil)
	return personalRenderMust(r.p.Convert(v, r.s.WML))
}

func personalRenderEqual(v legacy.Text, text string) bool {
	return v != nil && slices.Equal(v, legacy.TextFromString(text))
}

func personalRenderReplace(source legacy.Text, slot string, body legacy.Text) legacy.Text {
	if source == nil {
		personalRenderNull()
	}
	find, result := legacy.TextFromString(slot), legacy.Text{}
	for i := 0; i < len(source); {
		if i+len(find) <= len(source) && slices.Equal(source[i:i+len(find)], find) {
			result = append(result, body...)
			i += len(find)
		} else {
			result = append(result, source[i])
			i++
		}
	}
	return result
}
