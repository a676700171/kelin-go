package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPBookReRenderError struct{ Kind string }

func (e *WAPBookReRenderError) Error() string   { return e.Kind }
func (e *WAPBookReRenderError) CLRType() string { return e.Kind }

type wapBookReRenderFailure struct{ err error }

func bookReRenderMust[T any](v T, err error) T {
	if err != nil {
		panic(wapBookReRenderFailure{err})
	}
	return v
}

func recoverBookReRender(err *error) {
	if r := recover(); r != nil {
		if f, ok := r.(wapBookReRenderFailure); ok {
			*err = f.err
		} else {
			panic(r)
		}
	}
}

func bookReRenderNull() {
	panic(wapBookReRenderFailure{&WAPBookReRenderError{"System.NullReferenceException"}})
}

type wapBookReRenderRuntime struct {
	s       *auth.WAPLoadBodyState
	p       WAPBookLockRenderSteps
	pending error
}

func newBookReRenderRuntime(s *auth.WAPLoadBodyState, p WAPBookLockRenderSteps, pending error) wapBookReRenderRuntime {
	if s == nil || s.SIDReadState == nil {
		bookReRenderNull()
	}
	return wapBookReRenderRuntime{s: s, p: p, pending: pending}
}

func (r wapBookReRenderRuntime) need(ok bool) {
	if !ok {
		panic(wapBookReRenderFailure{r.pending})
	}
}

func (r wapBookReRenderRuntime) lang(v legacy.Text) legacy.Text {
	if r.p.GetLang != nil {
		return bookReRenderMust(r.p.GetLang(v))
	}
	return bookReRenderMust(auth.GetWAPLang(v, r.s.Lang))
}

// ASPX evaluates Response before the argument, and writes each statement alone.
func (r wapBookReRenderRuntime) write(expr func() legacy.Text) {
	var receiver func(legacy.Text) error
	if r.p.Response != nil {
		receiver = bookReRenderMust(r.p.Response())
	} else {
		r.need(r.p.Write != nil)
		receiver = r.p.Write
	}
	value := expr()
	if receiver == nil {
		bookReRenderNull()
	}
	bookReRenderMust(true, receiver(value))
}

func (r wapBookReRenderRuntime) literal(v string) {
	r.write(func() legacy.Text { return legacy.TextFromString(v) })
}

func (r wapBookReRenderRuntime) top(title func() legacy.Text) {
	r.write(func() legacy.Text {
		value := title()
		r.need(r.p.Top != nil)
		return bookReRenderMust(r.p.Top(value, r.s.WML))
	})
}

func (r wapBookReRenderRuntime) down() {
	r.write(func() legacy.Text {
		r.need(r.p.Down != nil)
		return bookReRenderMust(r.p.Down(r.s.WML))
	})
	r.literal("\r\n\r\n\r\n")
}

func bookReRenderEqual(v legacy.Text, value string) bool {
	return v != nil && slices.Equal(v, legacy.TextFromString(value))
}
