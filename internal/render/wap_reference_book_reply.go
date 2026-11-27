package render

import (
	"reflect"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceBookReplyRenderSteps struct {
	WAPBookReplyRenderSteps
	SynchronizeReplyToken                                  bool
	ShowAjax, REB, ReplyID, ToUserID, MainUserID           func(*auth.WAPBookReplyState) (legacy.Text, error)
	ReplyActionToken, MaxContentLength, MoneyCost, GetMyID func(*auth.WAPBookReplyState) (legacy.Text, error)
	NeedSecret                                             func(*auth.WAPBookReplyState) (bool, error)
	GetMoneyPercent, GetExprPercent, UserMoney             func(*auth.WAPBookReplyState) (int64, error)
	ReplyText                                              func(*auth.WAPBBSReplyModel, string) (legacy.Text, error)
	HeadImage, ColorNickname                               func(legacy.Text, legacy.Text) (legacy.Text, error)
	GetURLQuery                                            func() (legacy.Text, error)
	URLEncode                                              func(legacy.Text) (legacy.Text, error)
	Counter, CurrentPage, PageSize                         func(*auth.WAPBookReplyState) (int64, error)
	SetCounter                                             func(*auth.WAPBookReplyState, int64) error
}

type wapReferenceBookReplyRun struct {
	s *auth.WAPBookReplyState
	p WAPReferenceBookReplyRenderSteps
}

func referenceBookReplyNull() {
	panic(wapBookReplyRenderFailure{&WAPBookReplyRenderError{"System.NullReferenceException"}})
}
func referenceBookReplyPending() { panic(wapBookReplyRenderFailure{auth.ErrWAPBookReplyPending}) }

func (r wapReferenceBookReplyRun) append(expr func() legacy.Text) {
	// CLR captures the Append receiver before evaluating its argument.
	receiver := r.s.HTML
	value := expr()
	if receiver == nil {
		referenceBookReplyNull()
	}
	*receiver = append(*receiver, value...)
}

func (r wapReferenceBookReplyRun) raw(value string) {
	r.append(func() legacy.Text { return legacy.TextFromString(value) })
}
func (r wapReferenceBookReplyRun) text(get func(*auth.WAPBookReplyState) (legacy.Text, error)) legacy.Text {
	if get == nil {
		referenceBookReplyPending()
	}
	return bookReplyRenderMust(get(r.s))
}
func (r wapReferenceBookReplyRun) number(get func(*auth.WAPBookReplyState) (int64, error)) int64 {
	if get == nil {
		referenceBookReplyPending()
	}
	return bookReplyRenderMust(get(r.s))
}
func (r wapReferenceBookReplyRun) setCounter(value int64) {
	if r.p.SetCounter == nil {
		referenceBookReplyPending()
	}
	bookReplyRenderMust(true, r.p.SetCounter(r.s, value))
}
func (r wapReferenceBookReplyRun) book() *auth.WAPBBSModel {
	if r.s.Book == nil {
		referenceBookReplyNull()
	}
	return r.s.Book
}
func (r wapReferenceBookReplyRun) classText(name string) legacy.Text {
	if r.s.Class == nil {
		referenceBookReplyNull()
	}
	if r.p.ClassText != nil {
		return bookReplyRenderMust(r.p.ClassText(r.s.Class, name))
	}
	switch name {
	case "smallimg":
		return r.s.Class.SmallImg
	case "adminusername":
		return r.s.Class.Admin
	}
	referenceBookReplyPending()
	return nil
}
func (r wapReferenceBookReplyRun) site() any {
	v := r.s.Site
	if v == nil || reflect.ValueOf(v).Kind() == reflect.Pointer && reflect.ValueOf(v).IsNil() {
		referenceBookReplyNull()
	}
	return v
}
func (r wapReferenceBookReplyRun) siteText(name string) legacy.Text {
	v := r.site()
	if r.p.SiteText != nil {
		return bookReplyRenderMust(r.p.SiteText(v, name))
	}
	return bookReplyRenderMust(auth.WAPUserModelAccessors().UserText(v, name))
}
func (r wapReferenceBookReplyRun) siteNumber(name string) int64 {
	v := r.site()
	if r.p.SiteNumber != nil {
		return bookReplyRenderMust(r.p.SiteNumber(v, name))
	}
	return bookReplyRenderMust(auth.WAPUserModelAccessors().UserNumber(v, name))
}
func (r wapReferenceBookReplyRun) moneyName() legacy.Text {
	name, lang := r.siteText("sitemoneyname"), r.s.Lang
	if r.p.SiteMoneyName == nil {
		referenceBookReplyPending()
	}
	return bookReplyRenderMust(r.p.SiteMoneyName(name, lang))
}
func (r wapReferenceBookReplyRun) list() *auth.WAPBBSReplyList {
	if r.s.ReplyList == nil {
		return nil
	}
	v, ok := r.s.ReplyList.(*auth.WAPBBSReplyList)
	if !ok {
		referenceBookReplyPending()
	}
	return v
}
func (r wapReferenceBookReplyRun) row(i int) *auth.WAPBBSReplyModel {
	v := r.list()
	if v == nil {
		referenceBookReplyNull()
	}
	if i < 0 || i >= len(v.Rows) {
		panic(wapBookReplyRenderFailure{&WAPBookReplyRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if v.Rows[i] == nil {
		referenceBookReplyNull()
	}
	return v.Rows[i]
}
func (r wapReferenceBookReplyRun) replyText(i int, name string) legacy.Text {
	v := r.row(i)
	if r.p.ReplyText == nil {
		referenceBookReplyPending()
	}
	return bookReplyRenderMust(r.p.ReplyText(v, name))
}
func (r wapReferenceBookReplyRun) backURL() legacy.Text {
	if r.p.GetURLQuery == nil {
		referenceBookReplyPending()
	}
	v := bookReplyRenderMust(r.p.GetURLQuery())
	if r.p.URLEncode == nil {
		referenceBookReplyPending()
	}
	return bookReplyRenderMust(r.p.URLEncode(v))
}
func (r wapReferenceBookReplyRun) response() func(legacy.Text) error {
	if r.p.Response != nil {
		return bookReplyRenderMust(r.p.Response())
	}
	if r.p.Write == nil {
		referenceBookReplyPending()
	}
	return r.p.Write
}
func (r wapReferenceBookReplyRun) write(expr func() legacy.Text) {
	w := r.response()
	v := expr()
	if w == nil {
		referenceBookReplyNull()
	}
	bookReplyRenderMust(true, w(v))
}
func (r wapReferenceBookReplyRun) convert(value legacy.Text) legacy.Text {
	if r.p.Convert == nil {
		referenceBookReplyPending()
	}
	return bookReplyRenderMust(r.p.Convert(value, r.s.WML))
}

// Reference Book_Re.aspx:2-15 and 262-635. Only prepared HTML/list data is
// rendered here; submission, token reset, model loading and Visit stay outside.
func RenderWAPReferenceBookReply(s *auth.WAPBookReplyState, p WAPReferenceBookReplyRenderSteps) (ended bool, err error) {
	defer func() {
		if v := recover(); v != nil {
			if f, ok := v.(wapBookReplyRenderFailure); ok {
				err = f.err
			} else {
				panic(v)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		referenceBookReplyNull()
	}
	t, c := legacy.TextFromString, bookReplyRenderConcat
	n := func(v int64) legacy.Text { return t(strconv.FormatInt(v, 10)) }
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	if eq(s.Ver, "1") {
		return false, auth.ErrWAPBookReplyPending
	}
	r := wapReferenceBookReplyRun{s, p}
	if eq(s.INFO, "OK") {
		value := r.classText("smallimg")
		var flag legacy.Text
		if p.ArrayPart != nil {
			flag = bookReplyRenderMust(p.ArrayPart(value, '|', 1))
		} else {
			flag = auth.BasePageArrayPart(value, '|', 1)
		}
		if s.WML == nil {
			referenceBookReplyNull()
		}
		s.WML.Timer = t("3")
		path := "bbs/book_re.aspx?siteid="
		if eq(flag, "1") {
			path = "bbs/book_view.aspx?siteid="
		}
		s.WML.URL = c(t(path), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage)
	}
	r.write(func() legacy.Text {
		var title legacy.Text
		value := t("\u67e5\u770b\u56de\u590d|\u67e5\u770b\u56de\u8907|View Reply")
		if p.GetLang != nil {
			title = bookReplyRenderMust(p.GetLang(value))
		} else {
			title = bookReplyRenderMust(auth.GetWAPLang(value, s.Lang))
		}
		if p.Top == nil {
			referenceBookReplyPending()
		}
		return bookReplyRenderMust(p.Top(title, s.WML))
	})
	if p.WEB == nil {
		referenceBookReplyPending()
	}
	web := bookReplyRenderMust(p.WEB(s.ClassID))
	r.raw("<!--web-->")
	if !eq(s.ERROR, "") {
		r.append(func() legacy.Text { return c(t("<!--listX-->"), s.ERROR, t("<!--listY-->")) })
	}
	if eq(s.INFO, "OK") {
		r.raw(`<div class="tip">`)
		r.raw("<!--listX--><b>\u56de\u590d\u6210\u529f\uff01</b> ")
		if r.siteNumber("isCheck") == 1 {
			r.raw("<b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> ")
		}
		r.append(func() legacy.Text {
			return c(t("\u83b7\u5f97"), r.moneyName(), t(":"), n(s.AllMoney), t(",\u7ecf\u9a8c:"), s.GetExpr)
		})
		if r.number(p.GetMoneyPercent) != 0 {
			r.append(func() legacy.Text {
				return c(t("\uff0c"), r.text(p.GetMyID), t("\u8eab\u4efd\uff0c\u989d\u5916\u83b7\u5f97"), r.moneyName(), t(":"), n(r.number(p.GetMoneyPercent)))
			})
		}
		if r.number(p.GetExprPercent) != 0 {
			r.raw("\uff0c")
			if r.number(p.GetMoneyPercent) == 0 {
				r.append(func() legacy.Text { return c(r.text(p.GetMyID), t("\u8eab\u4efd\uff0c\u989d\u5916")) })
			}
			r.append(func() legacy.Text { return c(t("\u83b7\u5f97\u7ecf\u9a8c:"), n(r.number(p.GetExprPercent))) })
		}
		r.raw("\u3002")
		r.append(func() legacy.Text {
			prefix := c(t("<!--listY--><br/>\u8df3\u8f6c\u4e2d...<a href=\""), s.HTTPStart)
			if s.WML == nil {
				referenceBookReplyNull()
			}
			return c(prefix, s.WML.URL, t("\">\u8fd4\u56de</a><br/>"))
		})
		r.raw(`</div>`)
		r.append(func() legacy.Text {
			prefix := c(t("<script type='text/javascript'> setInterval(function(){ window.location.href='"), s.HTTPStart)
			if s.WML == nil || s.WML.URL == nil {
				referenceBookReplyNull()
			}
			return c(prefix, replaceReferenceReplyText(s.WML.URL, t("&amp;"), t("&")), t("';},4000); </script>"))
		})
	} else {
		switch {
		case eq(s.INFO, "NULL"):
			r.raw(`<div class="tip">`)
			r.append(func() legacy.Text {
				return c(t("<!--listX--><b>\u56de\u590d\u5185\u5bb9\u6700\u5c11"), s.ContentMax, t("\u5b57\uff01</b><!--listY--><br/>"))
			})
			r.raw(`</div>`)
		case eq(s.INFO, "TITLEMAX"):
			r.raw(`<div class="tip">`)
			r.append(func() legacy.Text {
				return c(t("<!--listX--><b>\u5185\u5bb9\u6700\u5927"), r.text(p.MaxContentLength), t("\u5b57\u3002</b><!--listY--></div>"))
			})
		case eq(s.INFO, "ERR_FORMAT"):
			r.raw(`<div class="tip">`)
			r.raw("<!--listX--><b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><!--listY--><br/>")
			r.raw(`</div>`)
		case eq(s.INFO, "REPEAT"):
			r.raw(`<div class="tip">`)
			r.raw("<!--listX--><b>\u8bf7\u4e0d\u8981\u53d1\u91cd\u590d\u5185\u5bb9\uff01</b><!--listY--><br/>")
			r.raw(`</div>`)
		case eq(s.INFO, "ERROR_Secret"):
			r.raw("<div class=\"tip\"><!--listX--><b>\u6697\u53f7\u9519\u8bef\uff0c\u5982\u679c\u5fd8\u8bb0\u8054\u7cfb\u7ad9\u957f\u7d22\u53d6\uff01</b><!--listY--><br/></div>")
		case eq(s.INFO, "WAITING"):
			r.raw(`<div class="tip">`)
			r.append(func() legacy.Text {
				return c(t("<!--listX--><b>\u8bf7\u518d\u8fc7"), s.CheckIPTime, t("\u79d2\u540e\u64cd\u4f5c\uff01</b><!--listY--><br/>"))
			})
			r.raw(`</div>`)
		case eq(s.INFO, "MAX"):
			r.raw(`<div class="tip">`)
			r.append(func() legacy.Text {
				return c(t("<!--listX--><b>\u4eca\u5929\u4f60\u5df2\u8d85\u8fc7\u56de\u5e16\u9650\u5236\uff1a"), s.CheckBBSReCount, t(" \u4e2a\u56de\u5e16\u4e86\uff0c\u8bf7\u660e\u5929\u518d\u6765\uff01</b><!--listY--><br/>"))
			})
			r.raw(`</div>`)
		case eq(s.INFO, "LOCK"):
			r.raw(`<div class="tip">`)
			r.raw("<!--listX--><b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1\u5e16\u89c4\u5219\uff01</b><!--listY--><br/>")
			r.raw(`</div>`)
		case eq(s.INFO, "NOMONEY"):
			r.append(func() legacy.Text {
				return c(t("<div class=\"tip\"><!--listX--><b>\u4f60\u5f53\u524d\u7684\u53ea\u6709:"), n(r.number(p.UserMoney)), t("\u4e2a\uff0c\u53d1\u5e16\u9700\u8981\u6263\u6389\uff1a"), r.text(p.MoneyCost), t("\u4e2a</b><!--listY--></div>"))
			})
		}
	}
	if eq(s.INFO, "") || eq(r.text(p.ShowAjax), "1") {
		r.content()
	}
	r.raw("<script type=\"text/javascript\">\n")
	if p.SynchronizeReplyToken {
		r.raw(referenceReplyTokenSyncScript)
	}
	r.raw(referenceBookReplyCallbackBeforeSync)
	if p.SynchronizeReplyToken {
		r.raw("klSyncReplyActionToken(num);")
	}
	r.raw(referenceBookReplyCallbackAfterSync)
	if !eq(web, "") {
		if s.HTML == nil {
			referenceBookReplyNull()
		}
		body := slices.Clone(*s.HTML)
		if p.IndexOf == nil {
			referenceBookReplyPending()
		}
		index := bookReplyRenderMust(p.IndexOf(body, t("<!--web-->")))
		if index < 0 || index > len(body) {
			return false, &WAPBookReplyRenderError{"System.ArgumentOutOfRangeException"}
		}
		body = body[index:]
		if p.Clear == nil {
			referenceBookReplyPending()
		}
		bookReplyRenderMust(true, p.Clear())
		r.write(func() legacy.Text {
			if web == nil {
				referenceBookReplyNull()
			}
			return r.convert(replaceReferenceReplyText(web, t("[view]"), body))
		})
		if p.End == nil {
			referenceBookReplyPending()
		}
		ended = true
		return true, p.End()
	}
	r.raw(`<div class="btBox"><div class="bt2">`)
	r.links()
	r.raw(`</div></div>`)
	r.write(func() legacy.Text {
		if s.HTML == nil {
			referenceBookReplyNull()
		}
		return r.convert(slices.Clone(*s.HTML))
	})
	r.write(func() legacy.Text {
		if p.Down == nil {
			referenceBookReplyPending()
		}
		return bookReplyRenderMust(p.Down(s.WML))
	})
	// The original file ends with a literal CRLF after the closing ASPX block.
	r.write(func() legacy.Text { return t("\r\n") })
	return false, nil
}

func replaceReferenceReplyText(value, old, replacement legacy.Text) legacy.Text {
	result := legacy.Text{}
	for i := 0; i < len(value); {
		if i+len(old) <= len(value) && slices.Equal(value[i:i+len(old)], old) {
			result = append(result, replacement...)
			i += len(old)
		} else {
			result = append(result, value[i])
			i++
		}
	}
	return result
}

func (r wapReferenceBookReplyRun) links() {
	s, t, c := r.s, legacy.TextFromString, bookReplyRenderConcat
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_view.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t("\">\u8fd4\u56de\u4e3b\u9898</a> "))
	})
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_list.aspx?action=class&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), s.LPage, t("\">\u8fd4\u56de\u5217\u8868</a> "))
	})
}

func (r wapReferenceBookReplyRun) content() {
	s, t, c := r.s, legacy.TextFromString, bookReplyRenderConcat
	n := func(v int64) legacy.Text { return t(strconv.FormatInt(v, 10)) }
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	r.raw(`<div class="btBox"><div class="bt4">`)
	order := "1"
	label := "\u6309\u6700\u65e9\u56de\u590d"
	if eq(s.OT, "1") {
		order, label = "0", "\u6309\u6700\u65b0\u56de\u590d"
	}
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_re.aspx?action=class&amp;id=`), s.ID, t(`&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), n(r.number(r.p.CurrentPage)), t(`&amp;lpage=`), s.LPage, t(`&amp;ot=`+order+`&amp;go=`), s.R, t(`">`+label+`</a> `))
	})
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_re.aspx?action=class&amp;id=`), s.ID, t(`&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), n(r.number(r.p.CurrentPage)), t(`&amp;lpage=`), s.LPage, t(`&amp;ot=`), s.OT, t(`&amp;mainuserid=`), r.text(r.p.MainUserID), t(`&amp;go=`), s.R, t("\">\u697c\u4e3b\u56de\u590d</a> "))
	})
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_view.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t("\">\u8fd4\u56de\u4e3b\u9898</a> "))
	})
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/book_re.aspx?action=class&amp;id=`), s.ID, t(`&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), n(r.number(r.p.CurrentPage)), t(`&amp;lpage=`), s.LPage, t(`&amp;ot=`), s.OT, t(`&amp;go=`), s.R, t("\">\u5237\u65b0</a> "))
	})
	r.raw(`</div>`)
	r.raw(`</div>`)
	if r.book().IsLock == 0 {
		r.form()
	}
	r.raw(`<div id="bbsrelist">`)
	r.raw(`<!--listS-->`)
	// The reference source uses independent Int64 page counters, not the
	// retained original frame's Int32 fields. Preserve live getter order.
	current := r.number(r.p.Counter)
	page := r.number(r.p.CurrentPage)
	size := r.number(r.p.PageSize)
	r.setCounter(current + (page-1)*size - 1)
	for i := int32(0); r.list() != nil && int64(i) < int64(len(r.list().Rows)); i++ {
		r.reply(int(i))
	}
	if r.list() == nil {
		r.raw(`<div class="tip">`)
		r.raw("\u6682\u65e0\u56de\u590d\u8bb0\u5f55\uff01")
		r.raw(`</div>`)
	}
	r.raw(`<!--listE-->`)
	r.raw(`</div>`)
	r.append(func() legacy.Text { return s.LinkURL })
}

func (r wapReferenceBookReplyRun) form() {
	s, t, c := r.s, legacy.TextFromString, bookReplyRenderConcat
	r.raw(`<div class="pj">`)
	r.raw(`<div id="comments">`)
	r.raw(`<div class="comment-post" id="comment-post">`)
	r.raw("<h3 style=\"margin-bottom:-20px; padding-top:5px;\">\u53d1\u8868\u56de\u590d</h3>")
	r.append(func() legacy.Text {
		return c(t(`<form name="f" action="`), s.HTTPStart, t(`bbs/book_re.aspx" method="post">`))
	})
	r.raw(`<p class="num">&nbsp; &nbsp;`)
	r.raw(`</p>`)
	r.append(func() legacy.Text {
		return c(t(`<textarea name="content" id="content"  onselect="storeCaret();" onclick="storeCaret();" onkeyup="storeCaret();" rows="5" class="KL_textarea" style="width:99%; color:#999;">`), s.ReplyShowInfo, t(`</textarea><br/>`))
	})
	if r.p.NeedSecret == nil {
		referenceBookReplyPending()
	}
	if bookReplyRenderMust(r.p.NeedSecret(s)) {
		r.raw("\u672c\u7248\u6697\u53f7*:<input type=\"text\" name=\"secret\" value=\"\" size=\"10\" /><br/>")
	}
	r.raw(`<input type="hidden" name="action" value="add"/>`)
	r.append(func() legacy.Text {
		return c(t(`<input type="hidden" name="actiontoken" value="`), r.text(r.p.ReplyActionToken), t(`"/>`))
	})
	field := func(name string, value func() legacy.Text) {
		r.append(func() legacy.Text { return c(t(`<input type="hidden" name="`+name+`" value="`), value(), t(`"/>`)) })
	}
	field("id", func() legacy.Text { return s.ID })
	field("siteid", func() legacy.Text { return s.SiteID })
	field("lpage", func() legacy.Text { return s.LPage })
	field("classid", func() legacy.Text { return s.ClassID })
	field("reply", func() legacy.Text { return s.Reply })
	field("replyid", func() legacy.Text { return r.text(r.p.ReplyID) })
	field("touserid", func() legacy.Text { return r.text(r.p.ToUserID) })
	field("sid", func() legacy.Text { return s.SID })
	r.raw(`<div class="gdpl">`)
	r.raw("<span id=\"showfacelist\"></span><a href=\"javascript:showface();\" class=\"bbsface\" title=\"\u8868\u60c5\"></a>&nbsp;&nbsp;<input type=\"checkbox\" value=\"0\" onclick=\"this.value=(this.value==0)?1:0\" style=\"top:0px;width:14px; height: 14px;\" name=\"sendmsg\"><y style=\"font-size: 12px;color:#777;\">\u901a\u77e5\u697c\u4e3b</y>")
	if !bookReplyRenderEqual(s.Reply, t("0")) {
		r.append(func() legacy.Text {
			return c(t("&nbsp;&nbsp;<input type=\"checkbox\" value=\"0\" onclick=\"this.value=(this.value==0)?1:0\" style=\"top:0px;width:14px; height: 14px;\" name=\"sendmsg2\"><y style=\"font-size: 12px;color:#777;\">\u901a\u77e5"), s.Reply, t("\u697c</y>"))
		})
	}
	r.append(func() legacy.Text {
		return c(t("\n<script type=\"text/javascript\"> \n function showface() \n{ \n var strhtml =\"<div id='SmohanFaceBox'><span class='Corner'></span><div class='Content'><h3><span>\u5e38\u7528\u8868\u60c5</span><a class='close' href='javascript:hiddenface(1);' title='\u5173\u95ed'></a></h3><ul><img src='/Template/default/img/loads.gif' alt='.'/>\u6b63\u5728\u52a0\u8f7d\u4e2d...</ul></div></div>\" ;\n  document.getElementById('showfacelist').innerHTML = strhtml; myajax('GET','/bbs/ajax.aspx?type=face&siteid="), s.SiteID, t("&classid="), s.ClassID, t("','bbsface'); \n}  \n"))
	})
	r.raw(referenceBookReplyCaretJS)
	if bookReplyRenderEqual(r.text(r.p.ShowAjax), t("0")) {
		r.raw("<input type=\"submit\" name=\"g\" class=\"open2\" id=\"submit\"   value=\"\u5feb\u901f\u56de\u590d\"/>")
	} else {
		r.raw("<input type=\"button\" name=\"g\" class=\"open2\" id=\"submit\"  onClick=\"gosubmit();\"  value=\"\u5feb\u901f\u56de\u590d\"/>")
	}
	r.append(func() legacy.Text {
		return c(t(`<div class="fujian" id="reset"><a href="`), s.HTTPStart, t(`bbs/book_re_addfile.aspx?action=class&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t("\">\u9644\u4ef6</a></div>"))
	})
	r.raw(`</div></form>`)
	r.raw(`</div></div></div>`)
	r.append(func() legacy.Text {
		return c(t("\n<script type=\"text/javascript\"> \n function gosubmit() \n{ \n  if( '"), r.text(r.p.REB), t("'=='0' && '"), s.UserID, t("'=='0'){showBox('\u8bf7\u5148\u767b\u5f55\u7f51\u7ad9\uff01');return;}; if(document.getElementById('content').value==''){showBox('\u56de\u590d\u4e0d\u80fd\u4e3a\u7a7a\uff01');return;}; document.getElementById('submit').disabled = 'disabled'; document.getElementById('submit').value='\u63d0\u4ea4\u4e2d...'; \n myajax('POST',getFormUrl(f),'bbsre'); \n}  \n"))
	})
	r.raw("\n</script>\n")
}

func (r wapReferenceBookReplyRun) reply(i int) {
	s, t, c := r.s, legacy.TextFromString, bookReplyRenderConcat
	n := func(v int64) legacy.Text { return t(strconv.FormatInt(v, 10)) }
	eq := func(v legacy.Text, text string) bool { return v != nil && slices.Equal(v, t(text)) }
	if i%2 == 0 {
		r.raw(`<div class="line4">`)
	} else {
		r.raw(`<div class="line5">`)
	}
	r.append(func() legacy.Text {
		prefix := c(t(`<table><tbody><tr><td valign="top" align="center" style="width:50px;"><a href="`), s.HTTPStart, t(`bbs/userinfo.aspx?siteid=`), s.SiteID, t(`&amp;touserid=`), n(r.row(i).UserID), t(`&amp;backurl=`))
		back := r.backURL()
		prefix = c(prefix, back, t(`"><div style="width:50px;height:50px;border-width: 0px;-moz-border-radius: 25px;-khtml-border-radius: 25px;-webkit-border-radius: 25px;border-radius: 25px;padding:0px; margin-top:5px; background:url(`))
		start, head := s.HTTPStart, r.replyText(i, "headimg")
		if r.p.HeadImage == nil {
			referenceBookReplyPending()
		}
		return c(prefix, bookReplyRenderMust(r.p.HeadImage(start, head)), t(`); background-size:100% 100%"></div></a><p align="center" style="font-size:14px">`))
	})
	if eq(s.OT, "1") {
		s.Index = r.number(r.p.Counter) + 1
	} else {
		total := s.Total
		counter := r.number(r.p.Counter)
		s.Index = total - counter
	}
	if r.row(i).BookTop == 1 && r.number(r.p.CurrentPage) == 1 {
		r.raw("[\u9876\u697c]")
	} else {
		switch s.Index {
		case 1:
			r.raw("\u6c99\u53d1")
		case 2:
			r.raw("\u6905\u5b50")
		case 3:
			r.raw("\u5730\u677f")
		default:
			r.append(func() legacy.Text { return c(n(s.Index), t("\u697c")) })
		}
	}
	r.append(func() legacy.Text {
		prefix := c(t(`</p></td><td style="width:100%;padding-left:5px"><a href="`), s.HTTPStart, t(`bbs/userinfo.aspx?siteid=`), s.SiteID, t(`&amp;touserid=`), n(r.row(i).UserID), t(`&amp;backurl=`))
		back := r.backURL()
		id, nick := n(r.row(i).UserID), r.row(i).Nickname
		if r.p.ColorNickname == nil {
			referenceBookReplyPending()
		}
		return c(prefix, back, t(`">`), bookReplyRenderMust(r.p.ColorNickname(id, nick)), t(`</a>`))
	})
	if eq(r.replyText(i, "sex"), "1") && eq(r.replyText(i, "isonline"), "1") {
		r.raw(`<img class="Sex" src="/Template/default/useinfo/mr.png" alt="." />`)
	} else if eq(r.replyText(i, "sex"), "1") && eq(r.replyText(i, "isonline"), "0") {
		r.raw(`<img class="Sex" src="/Template/default/useinfo/mr-off.png" alt="." />`)
	} else if eq(r.replyText(i, "sex"), "0") && eq(r.replyText(i, "isonline"), "1") {
		r.raw(`<img class="Sex" src="/Template/default/useinfo/miss.png" alt="." />`)
	} else {
		r.raw(`<img class="Sex" src="/Template/default/useinfo/miss-off.png" alt="." />`)
	}
	r.append(func() legacy.Text {
		date := r.row(i).ReDate
		var formatted legacy.Text
		if r.p.FormatDate != nil {
			formatted = bookReplyRenderMust(r.p.FormatDate(date))
		} else {
			formatted = bookReplyRenderMust(legacy.FormatCLRReplyDateZhCN(t("{0:MM-dd HH:mm}"), date))
		}
		return c(t(`<span class="right">`), formatted, t(`</span><br>`))
	})
	r.append(func() legacy.Text { return r.row(i).Content })
	if r.row(i).IsDown > 0 {
		r.append(func() legacy.Text {
			return c(t(`{<a href="`), s.HTTPStart, t(`bbs/book_re_addfileshow.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;reid=`), n(r.row(i).ID), t(`&amp;lpage=`), s.LPage, t("\">\u67e5\u770b"), n(r.row(i).IsDown), t("\u4e2a\u9644\u4ef6</a>}"))
		})
	}
	r.raw(`<p align="right">`)
	if r.row(i).MyGetMoney > 0 {
		r.append(func() legacy.Text { return c(t("<b>\u5f97\u91d1:"), n(r.row(i).MyGetMoney), t(`</b>`)) })
	}
	if bookReplyRenderEqual(s.UserID, r.book().BookPub) && r.book().SendMoney > 0 && r.row(i).MyGetMoney == 0 {
		r.append(func() legacy.Text {
			return c(t(`&nbsp;<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/SendMoney.aspx?action=sendmoney&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;reid=`), n(r.row(i).ID), t(`&amp;siteid=`), s.SiteID, t("\">\u8d4f\u5206</a>"))
		})
	}
	admin := r.classText("adminusername")
	if r.p.CheckManager == nil {
		referenceBookReplyPending()
	}
	if bookReplyRenderMust(r.p.CheckManager(t("|00|01|03|04|"), admin)) {
		r.append(func() legacy.Text {
			return c(t(`<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/SendMoney_free.aspx?action=sendmoney&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;reid=`), n(r.row(i).ID), t(`&amp;touserid=`), n(r.row(i).UserID), t(`&amp;siteid=`), s.SiteID, t("\">\u9001\u5e01</a>"))
		})
		r.adminLink(i, "Book_re_del.aspx?action=go", "\u5220\u9664")
		r.adminLink(i, "Book_re_mod.aspx?action=go", "\u5ba1\u6838")
		if r.row(i).BookTop == 1 {
			r.adminLink(i, "Book_re_top.aspx?action=go&amp;tops=0", "\u6d88\u9876")
		} else {
			r.adminLink(i, "Book_re_top.aspx?action=go&amp;tops=1", "\u7f6e\u9876")
		}
	} else if bookReplyRenderEqual(s.UserID, n(r.row(i).UserID)) {
		r.adminLink(i, "Book_re_del.aspx?action=go", "\u5220\u6211")
	}
	r.append(func() legacy.Text {
		return c(t(`<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/Book_re.aspx?siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;lpage=`), s.LPage, t(`&amp;page=`), n(r.number(r.p.CurrentPage)), t(`&amp;reply=`), n(s.Index), t(`&amp;replyid=`), n(r.row(i).ID), t(`&amp;id=`), s.ID, t(`&amp;touserid=`), n(r.row(i).UserID), t("&amp;ot=0\">\u56de\u590d</a><a class=\"urlbtn\" href=\""), s.HTTPStart, t(`bbs/book_re.aspx?action=class&amp;id=`), s.ID, t(`&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;mainuserid=`), n(r.row(i).UserID), t(`&go=`), s.R, t("\">\u53ea\u770bTA</a></p></td></tr></tbody></table>"))
	})
	r.setCounter(r.number(r.p.Counter) + 1)
	r.raw(`</div>`)
}

func (r wapReferenceBookReplyRun) adminLink(i int, action, label string) {
	s, t, c := r.s, legacy.TextFromString, bookReplyRenderConcat
	r.append(func() legacy.Text {
		return c(t(`<a class="urlbtn" href="`), s.HTTPStart, t(`bbs/`+action+`&amp;siteid=`), s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;lpage=`), s.LPage, t(`&amp;page=`), t(strconv.FormatInt(r.number(r.p.CurrentPage), 10)), t(`&amp;reid=`), t(strconv.FormatInt(r.row(i).ID, 10)), t(`&amp;id=`), s.ID, t(`&amp;ot=0">`+label+`</a>`))
	})
}

const referenceBookReplyCaretJS = "\n function hiddenface(a) { if(a==1){ document.getElementById('SmohanFaceBox').style['dis'+'play'] = 'none'; }else {document.getElementById('SmohanFaceBox').style['dis'+'play'] = 'block';} }" +
	"\n function storeCaret() { \n var textEl = f.content; \n if (textEl.createTextRange) \n textEl.caretPos = document.selection.createRange().duplicate(); \n }" +
	"\n function addubb(ubb) {" + "\nvar textEl = f.content;" + "\nvar text = ubb;" + "\nif (textEl.createTextRange && textEl.caretPos) {" +
	"\n   var caretPos = textEl.caretPos;" + "\n   caretPos.text = caretPos.text.charAt(caretPos.text.length - 1) == ' ' ? text + ' ' : text;" +
	"\n }" + "\n else {" + "\n   textEl.value = textEl.value + text; }" + "\n} " + "\n</script>\n"

const referenceBookReplyCallbackBeforeSync = "function fnTrue(num,messageid){\n" +
	"if(messageid=='bbsface') {\n" + "if(num.indexOf(\"SmohanFaceBox\") > 0){ document.getElementById('showfacelist').innerHTML = num; }\n" +
	"}else if(messageid=='bbsre'){\n"

const referenceBookReplyCallbackAfterSync = " document.getElementById('submit').disabled = ''; \n document.getElementById('submit').value='\u5feb\u901f\u56de\u590d';" +
	"\n var st1 = num.indexOf('<!--list' + 'X-->');\n var et1 = num.indexOf('<!--list' + 'Y-->');" +
	"\n var st = num.indexOf('<!--list' + 'S-->');\n var et = num.indexOf('<!--list' + 'E-->');" +
	"\n if(st1 < 0 || et1 < 0){}else{showBox(num.substring(st1 + 12,et1)); } " +
	"\n if(st < 0 || et < 0){}else{document.getElementById('bbsrelist').innerHTML = num.substring(st + 12,et); } " +
	"\n}" + "\n}" + "\n function fnFalse(messageid){showBox('\u7f51\u7edc\u4e0d\u7ed9\u529b\uff0c\u63d0\u4ea4\u5931\u8d25\uff01');}\n" + "</script>\n"
