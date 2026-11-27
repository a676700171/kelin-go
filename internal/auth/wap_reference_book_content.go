package auth

import "kelin-go/internal/legacy"

// This reference-only preparation ends before the existing download/permission
// gates. AJAX boundaries must pass through those gates with the selected text,
// not be added around a final denial message by the renderer.
func PrepareWAPReferenceBookViewContent(s *WAPBookViewState, p WAPBookViewContentSteps) (err error) {
	defer referenceBookURLRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := referenceBookContentRun{s: s, p: p, q: WAPBookViewPageSteps{Observe: p.Observe}}
	t := legacy.TextFromString
	book := wapBookViewRead(r.q, "bookVo", &s.Book)
	content := wapBookViewContentOp(p, "model-get", "book_content", []any{book}, func() (legacy.Text, error) {
		if p.BookText != nil {
			return p.BookText(book, "book_content")
		}
		if book == nil {
			return nil, legacy.ErrCLRNullString
		}
		return book.BookContent, nil
	})
	r.content(content)
	r.content(r.replace("[id]", wapBookViewRead(r.q, "id", &s.ID)))
	if textEqual(wapBookViewRead(r.q, "view", &s.View), "all") {
		return nil
	}
	value := wapBookViewRead(r.q, "content", &s.Content)
	index := wapBookViewContentOp(p, "index", "", []any{value, t("[next]")}, func() (int, error) {
		if value == nil {
			return 0, legacy.ErrCLRNullString
		}
		if p.IndexOf == nil {
			return 0, wapBookViewPending("reference content String.IndexOf culture")
		}
		return p.IndexOf(value, t("[next]"))
	})
	if index > 0 {
		r.marked()
	} else {
		r.sized()
	}
	if !textEqual(wapBookViewRead(r.q, "content", &s.Content), "") {
		r.content(concatWAPGateText(t("<!--listS-->"), wapBookViewRead(r.q, "content", &s.Content), t("<!--listE-->")))
	}
	r.content(concatWAPGateText(wapBookViewRead(r.q, "content", &s.Content), t(`<span id="KL_show_next_list"></span>`)))
	if p.BuildPageLink == nil {
		return wapBookViewPending("reference content URL builder")
	}
	link := wapBookViewMust(p.BuildPageLink(s, p))
	wapBookViewSet(r.q, "linkURL", &s.LinkURL, link)
	r.stored("linkURL", link)
	return nil
}

type referenceBookContentRun struct {
	s *WAPBookViewState
	p WAPBookViewContentSteps
	q WAPBookViewPageSteps
}

func (r referenceBookContentRun) stored(name string, value any) {
	if r.p.AfterStore != nil {
		wapBookViewMust(true, r.p.AfterStore(r.s, name, value))
	}
}

func (r referenceBookContentRun) content(value legacy.Text) {
	wapBookViewSet(r.q, "content", &r.s.Content, value)
	r.stored("content", value)
}

func (r referenceBookContentRun) setNumber(name string, target *int64, value int32) {
	wapBookViewSet(r.q, name, target, int64(value))
	r.stored(name, int64(value))
}

func (r referenceBookContentRun) number(name string, target *int64) int32 {
	n := wapBookViewRead(r.q, name, target)
	if n < -2147483648 || n > 2147483647 {
		panic(wapBookViewFailure{wapBookViewPending("reference content Int32 field: " + name)})
	}
	return int32(n)
}

func (r referenceBookContentRun) length() int32 {
	v := wapBookViewRead(r.q, "content", &r.s.Content)
	if v == nil {
		panic(wapBookViewFailure{legacy.ErrCLRNullString})
	}
	if int64(len(v)) > 2147483647 {
		panic(wapBookViewFailure{wapBookViewPending("reference content String.Length domain")})
	}
	return int32(len(v))
}

func (r referenceBookContentRun) replace(pattern string, value legacy.Text) legacy.Text {
	v := wapBookViewRead(r.q, "content", &r.s.Content)
	return wapBookViewContentOp(r.p, "replace", "", []any{v, legacy.TextFromString(pattern), value}, func() (legacy.Text, error) {
		if v == nil {
			return nil, legacy.ErrCLRNullString
		}
		return replaceWAPMessageText(v, pattern, value), nil
	})
}

func (r referenceBookContentRun) parse(convert bool) int32 {
	v := wapBookViewRead(r.q, "viewLeave", &r.s.ViewLeave)
	name := "parse-int32"
	if convert {
		name = "convert-int32"
	}
	return wapBookViewContentOp(r.p, name, "", []any{v}, func() (int32, error) {
		if convert {
			if r.p.ConvertInt32 != nil {
				return r.p.ConvertInt32(v)
			}
			if v == nil {
				return 0, nil
			}
		} else if r.p.ParseInt32 != nil {
			return r.p.ParseInt32(v)
		}
		return wapBookViewParseInt32(v)
	})
}

func (r referenceBookContentRun) substring(start, size int32) legacy.Text {
	v := wapBookViewRead(r.q, "content", &r.s.Content)
	return wapBookViewContentOp(r.p, "substring", "", []any{v, start, size}, func() (legacy.Text, error) {
		return wapBookViewContentSubstring(v, start, size)
	})
}

func (r referenceBookContentRun) marked() {
	s, t := r.s, legacy.TextFromString
	r.content(r.replace("[next]", t("\uff3e")))
	v := wapBookViewRead(r.q, "content", &s.Content)
	parts := wapBookViewContentOp(r.p, "split", "", []any{v, uint16(0xff3e)}, func() ([]legacy.Text, error) {
		if v == nil {
			return nil, legacy.ErrCLRNullString
		}
		return wapPaginationSplit(v, 0xff3e), nil
	})
	r.setNumber("totalPage", &s.TotalPage, int32(len(parts)))
	if textEqual(parts[r.number("totalPage", &s.TotalPage)-1], "") {
		r.setNumber("totalPage", &s.TotalPage, r.number("totalPage", &s.TotalPage)-1)
	}
	if r.number("totalPage", &s.TotalPage) < 1 {
		r.content(t(""))
	} else if r.number("CurrentPage", &s.CurrentPage) > r.number("totalPage", &s.TotalPage) {
		r.setNumber("CurrentPage", &s.CurrentPage, r.number("totalPage", &s.TotalPage))
	}
	part := func(index int32) legacy.Text {
		if index < 0 || int64(index) >= int64(len(parts)) {
			panic(wapBookViewFailure{&WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}})
		}
		return parts[index]
	}
	if !textEqual(wapBookViewRead(r.q, "viewLeave", &s.ViewLeave), "") {
		if r.parse(false) < r.number("totalPage", &s.TotalPage) {
			remaining := t("")
			for i := r.parse(false); i < r.number("totalPage", &s.TotalPage); i++ {
				remaining = concatWAPGateText(remaining, part(i))
			}
			r.content(remaining)
		}
	} else {
		r.content(part(r.number("CurrentPage", &s.CurrentPage) - 1))
	}
}

func (r referenceBookContentRun) sized() {
	s := r.s
	defer func() {
		if caught := recover(); caught != nil {
			failure, ok := caught.(wapBookViewFailure)
			if !ok || wapBookViewBodyUnfinished(failure.err, r.p.IsPending) {
				panic(caught)
			}
			if r.p.LocalCatch != nil {
				wapBookViewMust(true, r.p.LocalCatch(failure.err))
			}
			r.content(legacy.TextFromString(""))
		}
	}()
	n, size := r.length(), r.number("pageSize", &s.PageSize)
	if size == 0 {
		panic(wapBookViewFailure{&WAPBookViewContentError{Kind: "System.DivideByZeroException"}})
	}
	if n == -2147483648 && size == -1 {
		panic(wapBookViewFailure{legacy.ErrCLROverflow})
	}
	r.setNumber("totalPage", &s.TotalPage, n/size)
	if r.length() > r.number("totalPage", &s.TotalPage)*r.number("pageSize", &s.PageSize) {
		r.setNumber("totalPage", &s.TotalPage, r.number("totalPage", &s.TotalPage)+1)
	}
	if !textEqual(wapBookViewRead(r.q, "viewLeave", &s.ViewLeave), "") {
		if r.parse(true)*r.number("pageSize", &s.PageSize) < r.length() {
			start := r.parse(true) * r.number("pageSize", &s.PageSize)
			left := r.length() - r.parse(true)*r.number("pageSize", &s.PageSize)
			r.content(r.substring(start, left))
		}
	} else if r.number("CurrentPage", &s.CurrentPage) > r.number("totalPage", &s.TotalPage) {
		r.content(legacy.TextFromString(""))
	} else if r.number("totalPage", &s.TotalPage) > 1 && r.number("CurrentPage", &s.CurrentPage) >= r.number("totalPage", &s.TotalPage) {
		r.setNumber("CurrentPage", &s.CurrentPage, r.number("totalPage", &s.TotalPage))
		start := (r.number("CurrentPage", &s.CurrentPage) - 1) * r.number("pageSize", &s.PageSize)
		left := r.length() - (r.number("CurrentPage", &s.CurrentPage)-1)*r.number("pageSize", &s.PageSize)
		r.content(r.substring(start, left))
	} else if r.number("totalPage", &s.TotalPage) > 1 && r.number("CurrentPage", &s.CurrentPage) < r.number("totalPage", &s.TotalPage) {
		r.content(r.substring((r.number("CurrentPage", &s.CurrentPage)-1)*r.number("pageSize", &s.PageSize), r.number("pageSize", &s.PageSize)))
	}
}
