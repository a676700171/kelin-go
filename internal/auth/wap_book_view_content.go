package auth

import "kelin-go/internal/legacy"

type WAPBookViewContentSteps struct {
	PrepareContent  func(*WAPBookViewState, WAPBookViewContentSteps) error
	BuildPageLink   func(*WAPBookViewState, WAPBookViewContentSteps) (legacy.Text, error)
	BookText        func(*WAPBBSModel, string) (legacy.Text, error)
	IndexOf         WAPCultureIndexOf
	ParseInt32      func(legacy.Text) (int32, error)
	ConvertInt32    func(legacy.Text) (int32, error)
	PageLink        func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error)
	ExceptionString func(error) (legacy.Text, error)
	ErrorToString   func(legacy.Text) (legacy.Text, error)
	Next            func(*WAPBookViewState, any, any) error
	Observe         func(*WAPBookViewEvent) error
	AfterOperation  func(*WAPBookViewEvent) error
	AfterStore      func(*WAPBookViewState, string, any) error
	LocalCatch      func(error) error
	IsPending       func(error) bool
}

type WAPBookViewContentError struct {
	Kind, Parameter string
}

func (e *WAPBookViewContentError) Error() string {
	return "original Book_View content: " + e.Kind + " " + e.Parameter
}
func (e *WAPBookViewContentError) CLRType() string { return e.Kind }

func wapBookViewContentOp[T any](p WAPBookViewContentSteps, stage, name string, args []any, action func() (T, error)) T {
	e := &WAPBookViewEvent{Stage: stage, Name: name, Args: args}
	if p.Observe != nil {
		wapBookViewMust(true, p.Observe(e))
	}
	v := wapBookViewMust(action())
	e.Value, e.Completed = v, true
	if p.AfterOperation != nil {
		wapBookViewMust(true, p.AfterOperation(e))
	}
	return v
}

func wapBookViewParseInt32(value legacy.Text) (int32, error) {
	n, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if n < -2147483648 || n > 2147483647 {
		return 0, legacy.ErrCLROverflow
	}
	return int32(n), nil
}

func wapBookViewContentSubstring(value legacy.Text, start, length int32) (legacy.Text, error) {
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	if start < 0 || int64(start) > int64(len(value)) {
		return nil, &WAPBookViewContentError{Kind: "System.ArgumentOutOfRangeException", Parameter: "startIndex"}
	}
	if length < 0 || int64(length) > int64(len(value))-int64(start) {
		return nil, &WAPBookViewContentError{Kind: "System.ArgumentOutOfRangeException", Parameter: "length"}
	}
	return concatWAPGateText(value[int(start) : int(start)+int(length)]), nil
}

// Only ordinary length-based paging has the original local try/catch. Marker
// paging, URL generation, and continuation errors belong to the outer body.
func LoadWAPBookViewContent(s *WAPBookViewState, user, ad any, p WAPBookViewContentSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookViewFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if p.PrepareContent != nil {
		if err := p.PrepareContent(s, p); err != nil {
			return err
		}
		if p.Next == nil {
			return wapBookViewPending("Book_View isdown/viewtype/hidden-content/response continuation")
		}
		return p.Next(s, user, ad)
	}
	q, t := WAPBookViewPageSteps{Observe: p.Observe}, legacy.TextFromString
	store := func(name string, value any) {
		if p.AfterStore != nil {
			wapBookViewMust(true, p.AfterStore(s, name, value))
		}
	}
	setText := func(name string, target *legacy.Text, value legacy.Text) {
		wapBookViewSet(q, name, target, value)
		store(name, value)
	}
	setNumber := func(name string, target *int64, value int32) {
		wapBookViewSet(q, name, target, int64(value))
		store(name, int64(value))
	}
	number := func(name string, target *int64) int32 {
		value := wapBookViewRead(q, name, target)
		if value < -2147483648 || value > 2147483647 {
			panic(wapBookViewFailure{wapBookViewPending("content field outside original Int32: " + name)})
		}
		return int32(value)
	}
	length := func() int32 {
		value := wapBookViewRead(q, "content", &s.Content)
		if value == nil {
			panic(wapBookViewFailure{legacy.ErrCLRNullString})
		}
		if int64(len(value)) > 2147483647 {
			panic(wapBookViewFailure{wapBookViewPending("content exceeds original String.Length domain")})
		}
		return int32(len(value))
	}
	replace := func(source legacy.Text, pattern string, value legacy.Text) legacy.Text {
		return wapBookViewContentOp(p, "replace", "", []any{source, t(pattern), value}, func() (legacy.Text, error) {
			if source == nil {
				return nil, legacy.ErrCLRNullString
			}
			return replaceWAPMessageText(source, pattern, value), nil
		})
	}
	substring := func(start, size int32) legacy.Text {
		value := wapBookViewRead(q, "content", &s.Content)
		return wapBookViewContentOp(p, "substring", "", []any{value, start, size}, func() (legacy.Text, error) {
			return wapBookViewContentSubstring(value, start, size)
		})
	}
	parse := func(convert bool) int32 {
		value := wapBookViewRead(q, "viewLeave", &s.ViewLeave)
		stage := "parse-int32"
		if convert {
			stage = "convert-int32"
		}
		return wapBookViewContentOp(p, stage, "", []any{value}, func() (int32, error) {
			if convert {
				if p.ConvertInt32 != nil {
					return p.ConvertInt32(value)
				}
				if value == nil {
					return 0, nil
				}
			} else if p.ParseInt32 != nil {
				return p.ParseInt32(value)
			}
			return wapBookViewParseInt32(value)
		})
	}
	book := wapBookViewRead(q, "bookVo", &s.Book)
	content := wapBookViewContentOp(p, "model-get", "book_content", []any{book}, func() (legacy.Text, error) {
		if p.BookText != nil {
			return p.BookText(book, "book_content")
		}
		if book == nil {
			return nil, legacy.ErrCLRNullString
		}
		return book.BookContent, nil
	})
	setText("content", &s.Content, content)
	setText("content", &s.Content, replace(wapBookViewRead(q, "content", &s.Content), "[id]", wapBookViewRead(q, "id", &s.ID)))
	if !textEqual(wapBookViewRead(q, "view", &s.View), "all") {
		value := wapBookViewRead(q, "content", &s.Content)
		index := wapBookViewContentOp(p, "index", "", []any{value, t("[next]")}, func() (int, error) {
			if value == nil {
				return 0, legacy.ErrCLRNullString
			}
			if p.IndexOf == nil {
				return 0, wapBookViewPending("content String.IndexOf culture")
			}
			return p.IndexOf(value, t("[next]"))
		})
		if index > 0 {
			setText("content", &s.Content, replace(wapBookViewRead(q, "content", &s.Content), "[next]", t("\uff3e")))
			value = wapBookViewRead(q, "content", &s.Content)
			parts := wapBookViewContentOp(p, "split", "", []any{value, uint16(0xff3e)}, func() ([]legacy.Text, error) {
				if value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return wapPaginationSplit(value, 0xff3e), nil
			})
			setNumber("totalPage", &s.TotalPage, int32(len(parts)))
			if textEqual(parts[number("totalPage", &s.TotalPage)-1], "") {
				setNumber("totalPage", &s.TotalPage, number("totalPage", &s.TotalPage)-1)
			}
			if textEqual(wapBookViewRead(q, "viewLeave", &s.ViewLeave), "") {
				position := number("CurrentPage", &s.CurrentPage) - 1
				if position < 0 || int64(position) >= int64(len(parts)) {
					return &WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}
				}
				setText("content", &s.Content, parts[position])
			} else if parse(false) < number("totalPage", &s.TotalPage) {
				remaining := t("")
				for position := parse(false); position < number("totalPage", &s.TotalPage); position++ {
					if position < 0 || int64(position) >= int64(len(parts)) {
						return &WAPBookViewContentError{Kind: "System.IndexOutOfRangeException"}
					}
					remaining = concatWAPGateText(remaining, parts[position])
				}
				setText("content", &s.Content, remaining)
			}
		} else {
			func() {
				defer func() {
					if caught := recover(); caught != nil {
						f, ok := caught.(wapBookViewFailure)
						if !ok || wapBookViewBodyUnfinished(f.err, p.IsPending) {
							panic(caught)
						}
						if p.LocalCatch != nil {
							wapBookViewMust(true, p.LocalCatch(f.err))
						}
						text := wapBookViewContentOp(p, "exception-text", "", []any{f.err}, func() (legacy.Text, error) {
							if p.ExceptionString == nil {
								return nil, wapBookViewPending("content local Exception.ToString")
							}
							return p.ExceptionString(f.err)
						})
						text = wapBookViewContentOp(p, "error-to-string", "", []any{text}, func() (legacy.Text, error) {
							if p.ErrorToString == nil {
								return nil, wapBookViewPending("content local ErrorToString")
							}
							return p.ErrorToString(text)
						})
						setText("content", &s.Content, concatWAPGateText(wapBookViewRead(q, "content", &s.Content), text))
					}
				}()
				n, size := length(), number("pageSize", &s.PageSize)
				if size == 0 {
					panic(wapBookViewFailure{&WAPBookViewContentError{Kind: "System.DivideByZeroException"}})
				}
				if n == -2147483648 && size == -1 {
					panic(wapBookViewFailure{legacy.ErrCLROverflow})
				}
				setNumber("totalPage", &s.TotalPage, n/size)
				if length() > number("totalPage", &s.TotalPage)*number("pageSize", &s.PageSize) {
					setNumber("totalPage", &s.TotalPage, number("totalPage", &s.TotalPage)+1)
				}
				if !textEqual(wapBookViewRead(q, "viewLeave", &s.ViewLeave), "") {
					if parse(true)*number("pageSize", &s.PageSize) < length() {
						start := parse(true) * number("pageSize", &s.PageSize)
						remaining := length() - parse(true)*number("pageSize", &s.PageSize)
						setText("content", &s.Content, substring(start, remaining))
					}
				} else if number("totalPage", &s.TotalPage) > 1 {
					if number("CurrentPage", &s.CurrentPage) >= number("totalPage", &s.TotalPage) {
						setNumber("CurrentPage", &s.CurrentPage, number("totalPage", &s.TotalPage))
						start := (number("CurrentPage", &s.CurrentPage) - 1) * number("pageSize", &s.PageSize)
						remaining := length() - (number("CurrentPage", &s.CurrentPage)-1)*number("pageSize", &s.PageSize)
						setText("content", &s.Content, substring(start, remaining))
					} else {
						setText("content", &s.Content, substring((number("CurrentPage", &s.CurrentPage)-1)*number("pageSize", &s.PageSize), number("pageSize", &s.PageSize)))
					}
				}
			}()
		}
		var link legacy.Text
		if p.BuildPageLink != nil {
			link = wapBookViewMust(p.BuildPageLink(s, p))
		} else {
			url := concatWAPGateText(wapBookViewRead(q, "http_start_url", &s.HTTPStartURL), t("&amp;id="), wapBookViewRead(q, "id", &s.ID))
			version, language := wapBookViewRead(q, "ver", &s.Ver), wapBookViewRead(q, "lang", &s.Lang)
			total, size, current := number("totalPage", &s.TotalPage), number("pageSize", &s.PageSize), number("CurrentPage", &s.CurrentPage)
			link = wapBookViewContentOp(p, "page-link", "", []any{version, language, int64(total), int64(size), int64(current), url}, func() (legacy.Text, error) {
				if p.PageLink != nil {
					return p.PageLink(version, language, int64(total), int64(size), int64(current), url)
				}
				return WAPGetPageContentLink(version, language, int64(total), int64(size), int64(current), url)
			})
		}
		setText("linkURL", &s.LinkURL, link)
	}
	if p.Next == nil {
		return wapBookViewPending("Book_View isdown/viewtype/hidden-content/response continuation")
	}
	return p.Next(s, user, ad)
}
