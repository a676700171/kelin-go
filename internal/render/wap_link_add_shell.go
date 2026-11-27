package render

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPLinkAddShellPending = errors.New("original link Add page shell dependency is pending")

type WAPLinkAddShellSteps struct {
	Response    func() (func(legacy.Text) error, error)
	Lang        func(legacy.Text) (legacy.Text, error)
	WML         func() (*auth.WAPWMLContext, error)
	Top         func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error)
	GetVS, Down func(*auth.WAPWMLContext) (legacy.Text, error)
	ClassNumber func(*auth.WAPClassModel, string) (int64, error)
	ClassText   func(*auth.WAPClassModel, string) (legacy.Text, error)
	Int64Text   func(int64) (legacy.Text, error)
}

type linkAddShellFailure struct{ err error }
type linkAddShellRuntime struct {
	s *auth.WAPLinkAddState
	p WAPLinkAddShellSteps
}

func linkAddShellMust[T any](v T, err error) T {
	if err != nil {
		panic(linkAddShellFailure{err})
	}
	return v
}
func (r linkAddShellRuntime) need(ok bool) {
	if !ok {
		panic(linkAddShellFailure{ErrWAPLinkAddShellPending})
	}
}
func linkAddShellConcat(parts ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}
func (r linkAddShellRuntime) lang(v string) legacy.Text {
	r.need(r.p.Lang != nil)
	return linkAddShellMust(r.p.Lang(legacy.TextFromString(v)))
}
func (r linkAddShellRuntime) wml() *auth.WAPWMLContext {
	r.need(r.p.WML != nil)
	return linkAddShellMust(r.p.WML())
}

// Original Response receiver precedes argument helpers. Do not buffer the
// complete body or discard earlier fragments on a later helper/write error.
func (r linkAddShellRuntime) write(build func() legacy.Text) {
	r.need(r.p.Response != nil)
	writer := linkAddShellMust(r.p.Response())
	v := build()
	if writer == nil {
		panic(linkAddShellFailure{legacy.ErrCLRNullString})
	}
	if err := writer(v); err != nil {
		panic(linkAddShellFailure{err})
	}
}
func (r linkAddShellRuntime) raw(v string) {
	r.write(func() legacy.Text { return legacy.TextFromString(v) })
}

func RenderWAPLinkAddShell(s *auth.WAPLinkAddState, p WAPLinkAddShellSteps) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if f, ok := v.(linkAddShellFailure); ok {
				err = f.err
			} else {
				panic(v)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := linkAddShellRuntime{s, p}
	x, cat := legacy.TextFromString, linkAddShellConcat
	eq := func(v legacy.Text, w string) bool { return v != nil && slices.Equal(v, x(w)) }
	r.write(func() legacy.Text {
		title := r.lang("\u52a0\u5165\u7f51\u7ad9|\u52a0\u5165\u7f51\u7ad9|content add")
		wml := r.wml()
		r.need(p.Top != nil)
		return linkAddShellMust(p.Top(title, wml))
	})
	raw := eq(s.Ver, "1")
	if raw {
		r.raw("<p>")
	} else {
		r.write(func() legacy.Text {
			return cat(x("<div class=\"title\">"), r.lang("\u52a0\u5165\u7f51\u7ad9|\u52a0\u5165\u7f51\u7ad9|Add operation"), x("</div>"))
		})
	}
	r.write(func() legacy.Text { return s.ERROR })
	message := ""
	switch s.INFO.String() {
	case "NULL":
		message = "\u6807\u9898\u548c\u5185\u5bb9\u4e0d\u80fd\u5c0f\u4e8e2\u4e2a\u5b57\u7b26\uff01  "
	case "REPEAT":
		message = "<b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><br/>"
	case "WAITING":
		if !raw {
			r.raw("<div class=\"tip\">")
		}
		r.write(func() legacy.Text {
			return cat(x("<b>\u8bf7\u518d\u8fc7"), s.CheckIPTime, x("\u79d2\u540e\u64cd\u4f5c\uff01</b><br/>"))
		})
		if !raw {
			r.raw("</div>")
		}
	case "LOCK":
		message = "<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u8d34\u89c4\u5219\uff01</b><br/>"
	case "OK":
		if raw {
			r.raw("<b>")
		} else {
			r.raw("<div class=\"tip\">")
		}
		r.raw("\u52a0\u5165\u6210\u529f\uff01  ")
		if eq(s.AutoCheck, "1") {
			r.raw(" \u5ba1\u6838\u540e\u663e\u793a\uff01  ")
		}
		r.write(func() legacy.Text {
			return cat(x("\u8bf7\u5c06\u4ee5\u4e0b\u5730\u5740\u52a0\u5165\u4f60\u7684\u7f51\u7ad9\uff1a<br/>"), s.ToMyLink)
		})
		if raw {
			r.raw("</b><br/>")
		} else {
			r.raw("</div>")
		}
	}
	if message != "" {
		if raw && eq(s.INFO, "NULL") {
			r.raw("<b>")
			r.raw(message)
			r.raw("</b><br/>")
		} else if raw {
			r.raw(message)
		} else {
			r.raw("<div class=\"tip\">")
			r.raw(message)
			r.raw("</div>")
		}
	}
	if !eq(s.INFO, "OK") {
		if !raw {
			r.raw("<div class=\"content\">")
		}
		r.raw("\u9009\u62e9\u5206\u7c7b:<br/>")
		if raw {
			r.write(func() legacy.Text {
				return cat(x("<select name=\"toclassid"), s.R, x("\" value=\""), s.ToClassID, x("\">"))
			})
		} else {
			r.write(func() legacy.Text {
				return cat(x("<form name=\"gt\" action=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AddPagePath()), x("\" method=\"post\">"))
			})
			r.raw("<select name=\"toclassid\">")
			r.write(func() legacy.Text {
				return cat(x("<option value=\""), s.ToClassID, x("\">"), s.ToClassID, x("</option>"))
			})
		}
		for i := 0; s.Classes != nil && i < len(s.Classes.Rows); i++ {
			index := i
			r.write(func() legacy.Text {
				row := func() *auth.WAPClassModel {
					if s.Classes == nil || index >= len(s.Classes.Rows) || s.Classes.Rows[index] == nil {
						panic(linkAddShellFailure{legacy.ErrCLRNullString})
					}
					return s.Classes.Rows[index]
				}
				r.need(p.ClassNumber != nil && p.Int64Text != nil && p.ClassText != nil)
				first := linkAddShellMust(p.Int64Text(linkAddShellMust(p.ClassNumber(row(), "classid"))))
				second := linkAddShellMust(p.Int64Text(linkAddShellMust(p.ClassNumber(row(), "classid"))))
				name := linkAddShellMust(p.ClassText(row(), "classname"))
				return cat(x("<option value=\""), first, x("\">"), second, x("_"), name, x("</option>"))
			})
		}
		r.raw("</select><br/>")
		field := func(label, key string, value func() legacy.Text) {
			r.write(func() legacy.Text { return cat(r.lang(label), x("*:<br/>")) })
			r.write(func() legacy.Text {
				suffix := legacy.Text{}
				if raw {
					suffix = s.R
				}
				return cat(x("<input type=\"text\" name=\""+key), suffix, x("\" value=\""), value(), x("\"/><br/>"))
			})
		}
		field("\u7f51\u7ad9\u540d\u79f0|\u7f51\u7ad9\u540d\u79f0|Title", "book_title", func() legacy.Text { return s.Title })
		field("\u7f51\u7ad9\u5730\u5740|\u7f51\u7ad9\u5730\u5740|address", "book_pub", func() legacy.Text { return s.Pub })
		r.write(func() legacy.Text { return cat(r.lang("\u7b80\u4ecb|\u7b80\u4ecb|Content"), x("*:<br/>")) })
		if raw {
			r.write(func() legacy.Text {
				return cat(x("<input type=\"text\"  name=\"book_content"), s.R, x("\" value=\""), s.Content, x("\" /><br/>"))
			})
		} else {
			r.write(func() legacy.Text {
				return cat(x("<textarea name=\"book_content\" rows=\"5\" style=\"width:100%\">"), s.Content, x("</textarea><br/>"))
			})
		}
		if raw {
			r.write(func() legacy.Text {
				return cat(x("<anchor><go href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.AddPagePath()), x("\" method=\"post\" accept-charset=\"utf-8\">"))
			})
			post := func(key string, v legacy.Text) {
				r.write(func() legacy.Text { return cat(x("<postfield name=\""+key+"\" value=\""), v, x("\"/>")) })
			}
			post("action", x("gomod"))
			post("id", s.ID)
			post("classid", s.ClassID)
			post("siteid", s.SiteID)
			post("page", s.Page)
			for _, key := range []string{"toclassid", "book_title", "book_content", "book_pub"} {
				post(key, cat(x("$("+key), s.R, x(")")))
			}
			post("sid", s.SID)
			r.write(func() legacy.Text {
				return cat(x("</go>"), r.lang("\u63d0 \u4ea4|\u63d0 \u4ea4|submit"), x("</anchor><br/><br/>"))
			})
		} else {
			for _, f := range []struct {
				key   string
				value legacy.Text
			}{{"action", x("gomod")}, {"classid", s.ClassID}, {"siteid", s.SiteID}, {"page", s.Page}, {"sid", s.SID}} {
				r.write(func() legacy.Text {
					return cat(x("<input type=\"hidden\" name=\""+f.key+"\" value=\""), f.value, x("\"/>"))
				})
			}
			r.write(func() legacy.Text {
				return cat(x("<input type=\"submit\"  name=\"bt\" value=\""), r.lang("\u63d0 \u4ea4|\u63d0 \u4ea4|submit"), x("\"/></form>"))
			})
			r.raw("</div>")
		}
	}
	if !raw {
		r.raw("<div class=\"mylink\">")
	}
	r.write(func() legacy.Text {
		return cat(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ListPagePath()), x("?siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;page="), s.Page, x("&amp;sid="), s.SID, x("\">"), r.lang("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to list"), x("</a> "))
	})
	r.write(func() legacy.Text {
		return cat(x("<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang("\u8fd4\u56de\u9996\u9875|\u8fd4\u56de\u9996\u9875|Back to list"), x("</a>"))
	})
	r.write(func() legacy.Text { wml := r.wml(); r.need(p.GetVS != nil); return linkAddShellMust(p.GetVS(wml)) })
	if raw {
		r.raw("</p>")
	} else {
		r.raw("</div>")
	}
	r.write(func() legacy.Text { wml := r.wml(); r.need(p.Down != nil); return linkAddShellMust(p.Down(wml)) })
	return nil
}
