package render

import (
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceActivityRenderSteps struct {
	WAPBookLockRenderSteps
	GetVS     func(*auth.WAPWMLContext) (legacy.Text, error)
	ClassText func(*auth.WAPClassModel, string) (legacy.Text, error)
	DateText  func(legacy.CLRDateTimeValue, legacy.Text, int32) (legacy.Text, error)
}

type WAPReferenceActivityRenderError struct{ Kind string }

func (e *WAPReferenceActivityRenderError) Error() string   { return e.Kind }
func (e *WAPReferenceActivityRenderError) CLRType() string { return e.Kind }

type wapReferenceActivityRenderFailure struct{ err error }

func referenceActivityRenderMust[T any](value T, err error) T {
	if err != nil {
		panic(wapReferenceActivityRenderFailure{err})
	}
	return value
}

// Only the final CRLF is outside the ASPX directives and executable block.
var wapReferenceActivityLiterals = [4]string{"", "", "", "\r\n"}

func RenderWAPReferenceActivity(s *auth.WAPReferenceActivityState, p WAPReferenceActivityRenderSteps) (ended bool, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if failure, ok := caught.(wapReferenceActivityRenderFailure); ok {
				err = failure.err
			} else {
				panic(caught)
			}
		}
	}()
	fail := func(kind string) {
		panic(wapReferenceActivityRenderFailure{&WAPReferenceActivityRenderError{Kind: kind}})
	}
	null := func() { fail("System.NullReferenceException") }
	pending := func() { panic(wapReferenceActivityRenderFailure{auth.ErrWAPReferenceActivityPending}) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		null()
	}
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	eq := func(value legacy.Text, literal string) bool {
		return value != nil && slices.Equal(value, t(literal))
	}
	write := func(expression func() legacy.Text) {
		receiver := p.Write
		if p.Response != nil {
			receiver = referenceActivityRenderMust(p.Response())
		} else if receiver == nil {
			pending()
		}
		// C# evaluates the method receiver before the argument, even if null.
		value := expression()
		if receiver == nil {
			null()
		}
		referenceActivityRenderMust(true, receiver(value))
	}
	put := func(values ...legacy.Text) { s.StrHTML = append(s.StrHTML, cat(values...)...) }
	item := func(index int) *auth.WAPReferenceActivityItem {
		if s.List == nil {
			null()
		}
		if index < 0 || index >= len(s.List) {
			fail("System.ArgumentOutOfRangeException")
		}
		row := s.List[index]
		if row == nil {
			null()
		}
		return row
	}
	replaceSID := func(value legacy.Text) legacy.Text {
		if value == nil {
			null()
		}
		result, slot := legacy.Text{}, t("[sid]")
		for i := 0; i < len(value); {
			if i+len(slot) <= len(value) && slices.Equal(value[i:i+len(slot)], slot) {
				result = append(result, s.SID...)
				i += len(slot)
			} else {
				result = append(result, value[i])
				i++
			}
		}
		return result
	}
	write(func() legacy.Text {
		if p.Top == nil {
			pending()
		}
		return referenceActivityRenderMust(p.Top(cat(s.Whos, t("\u6700\u8fd1\u52a8\u6001")), s.WML))
	})
	wml := eq(s.Ver, "1")
	if wml {
		if s.Class == nil {
			null()
		}
		position := s.Class.Position
		if p.ClassText != nil {
			position = referenceActivityRenderMust(p.ClassText(s.Class, "position"))
		}
		put(t("<p align=\""), position, t("\">"))
	} else {
		put(t("<div class=\"subtitle\">"))
	}
	tab := func(action string, label legacy.Text) {
		if eq(s.Action, action) {
			put(label)
		} else {
			put(t("<a href=\""), s.HTTPStart, t("bbs/book_list_log.aspx?action="+action+"&amp;siteid="),
				s.SiteID, t("&amp;classid=0&amp;touserid="), s.ToUserID, t("\">"), label, t("</a>"))
		}
	}
	tab("friends", t("\u597d\u53cb\u52a8\u6001"))
	put(t("."))
	tab("my", cat(s.Whos, t("\u52a8\u6001")))
	if wml {
		put(t("<br/>"))
	} else {
		put(t("</div>"))
	}
	for i := 0; s.List != nil && i < len(s.List); i++ {
		s.Index += s.KK
		if !wml {
			if i%2 == 0 {
				put(t("<div class=\"line1\">"))
			} else {
				put(t("<div class=\"line2\">"))
			}
		}
		if eq(s.Action, "friends") {
			userID := t(strconv.FormatInt(item(i).OperUserID, 10))
			put(t("<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
				t("&amp;touserid="), userID, t("\">"), item(i).OperNickname, t("</a>\u4e8e"))
		} else {
			put(t("*"))
		}
		date := item(i).OperTime
		if p.DateText == nil {
			pending()
		}
		text := referenceActivityRenderMust(p.DateText(date, s.Lang, 1))
		log := replaceSID(item(i).LogInfo)
		ending := "</div>"
		if wml {
			ending = "<br/>"
		}
		put(text, t("\u524d"), log, t(ending))
	}
	if s.List == nil {
		if wml {
			put(t("\u6682\u65e0\u52a8\u6001\uff01<br/>"))
		} else {
			put(t("<div class=\"tip\">\u6682\u65e0\u52a8\u6001\uff01</div>"))
		}
	}
	put(s.LinkURL)
	if !wml {
		put(t("<div class=\"btBox\"><div class=\"bt2\">"))
	}
	put(t("<a href=\""), s.HTTPStart, t("bbs/userinfo.aspx?siteid="), s.SiteID,
		t("&amp;touserid="), s.ToUserID, t("\">\u8fd4\u56de\u4e0a\u7ea7</a> "))
	put(t("<a href=\""), s.HTTPStart, t("wapindex.aspx?siteid="), s.SiteID,
		t("&amp;classid=0\">\u8fd4\u56de\u9996\u9875</a>"))
	if wml {
		if p.GetVS == nil {
			pending()
		}
		put(referenceActivityRenderMust(p.GetVS(s.WML)))
	} else {
		put(t("</div></div>"))
	}
	write(func() legacy.Text { return s.ERROR })
	if wml {
		put(t("</p>"))
	}
	write(func() legacy.Text {
		if p.Convert == nil {
			pending()
		}
		return referenceActivityRenderMust(p.Convert(slices.Clone(s.StrHTML), s.WML))
	})
	write(func() legacy.Text {
		if p.Down == nil {
			pending()
		}
		return referenceActivityRenderMust(p.Down(s.WML))
	})
	write(func() legacy.Text { return t(wapReferenceActivityLiterals[3]) })
	return false, nil
}
