package render

import (
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPReferenceBookViewActionsSteps struct {
	Common                WAPBookViewUpperRenderSteps
	CheckManager          func(legacy.Text, legacy.Text) (bool, error)
	IsNeedSecret          func(*auth.WAPBookViewState) (bool, error)
	ReplyActionToken      func(*auth.WAPBookViewState) (legacy.Text, error)
	ShowAjax              func(*auth.WAPBookViewState) (legacy.Text, error)
	ReplyBeforeLogin      func(*auth.WAPBookViewState) (legacy.Text, error)
	SynchronizeReplyToken bool
}

// This is the reference HTML fragment, not the AJAX executor or reply writer.
// New page fields remain explicit dependencies at their original read points.
func AppendWAPReferenceBookViewActions(s *auth.WAPBookViewState, p WAPReferenceBookViewActionsSteps) (err error) {
	defer bookViewRenderRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		bookViewRenderNull()
	}
	r := wapBookViewUpperRun{s: s, p: p.Common}
	t, c, n := legacy.TextFromString, viewText, viewNumber
	r.raw(`<div class="share-area">`)
	r.append(func() legacy.Text {
		return c(t(`<a href="javascript:;" onclick="getgood('bbs`), n(r.book().ID),
			t(`','/bbs/ajax.aspx?type=good&id=`), n(r.book().ID),
			t(`')" class="share-total" id="share-area"><span class="active" id="bbs`), n(r.book().ID),
			t(`">`), n(r.book().Suport), t(`</span></a>`))
	})
	r.raw(`<script type="text/javascript" src="/Template/default/js/cookies.js"></script>`)
	r.raw("<script type=\"text/javascript\">\n")
	if p.SynchronizeReplyToken {
		r.raw(referenceReplyTokenSyncScript)
	}
	r.raw("function getgood(messageid,gourl){\n")
	r.raw("var ck='KL_'+messageid;\n")
	r.raw("var s=getCookie(ck);\n")
	r.raw("if(s!=null){showBox('\u5df2\u8d5e');return;}\n")
	r.raw("myajax('GET',gourl,messageid);\n")
	r.raw("}\n")
	r.raw("function fnTrue(num,messageid){\n")
	r.raw("if(messageid=='bbsface') {\n")
	r.raw("if(num.indexOf(\"SmohanFaceBox\") > 0){ document.getElementById('showfacelist').innerHTML = num; }\n")
	r.raw("}else if(messageid=='bbsre'){\n")
	if p.SynchronizeReplyToken {
		r.raw("klSyncReplyActionToken(num);\n")
	}
	r.raw("document.getElementById('submit').disabled = ''; document.getElementById('submit').value='\u5feb\u901f\u56de\u590d'; ")
	r.raw("\n var st1 = num.indexOf('<!--listX-->');\n var et1 = num.indexOf('<!--listY-->');")
	r.raw("\n var st = num.indexOf('<!--listS-->');\n var et = num.indexOf('<!--listE-->');")
	r.raw("\n if(st1 < 0 || et1 < 0){}else{showBox(num.substring(st1 + 12,et1)); } ")
	r.raw("\n if(st < 0 || et < 0){}else{document.getElementById('bbsrelist').innerHTML = num.substring(st + 12,et); } ")
	r.raw("}else{\n")
	r.raw("if(num.length > 0){\n")
	r.raw("  setCookie2('KL_'+messageid, 'wxcs', 's3600');  document.getElementById(messageid).innerHTML = num;  showBox('  +1  ');}else{\n")
	r.raw("showBox('\u7f51\u7edc\u95ee\u9898\uff0c\u63d0\u4ea4\u5931\u8d25\uff01');}\n")
	r.raw("}\n")
	r.raw("}\n")
	r.raw("function fnFalse(messageid){showBox('\u7f51\u7edc\u95ee\u9898\uff0c\u63d0\u4ea4\u5931\u8d25\uff01');if(messageid=='bbsre'){document.getElementById('submit').disabled = ''; document.getElementById('submit').value='\u5feb\u901f\u56de\u590d';} }\n")
	r.raw("</script>\n")
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/Share.aspx?action=fav&amp;siteid=`), s.SiteID,
			t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;vpage=`), viewCurrent(s.CurrentPage),
			t(`&amp;lpage=`), s.LPage, t("\" class=\"fav-link add\">\u6536\u85cf</a>"))
	})
	r.raw(`<div class="bbs-data" id="bbsviewdata"> </div>`)
	r.raw(`<div class="bbs-more" id="myfilejb"> </div>`)
	r.raw(`</div>`)
	r.raw(`<div class="listcd" id="Money">`)
	admin := r.column().Admin
	if p.CheckManager == nil {
		bookViewRenderPending()
	}
	if bookViewRenderMust(p.CheckManager(t("|00|01|03|04|"), admin)) {
		r.append(func() legacy.Text {
			return c(t(` <a href="`), s.HTTPStart, t(`bbs/SendMoney_freeMain.aspx?action=sendmoney&amp;classid=`),
				s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;touserid=`), r.book().BookPub,
				t(`&amp;siteid=`), s.SiteID, t("\">\u6253\u8d4f</a> "))
		})
	} else {
		r.raw(" <a href=\"#\">\u56de\u9876</a>")
	}
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/Report_add.aspx?siteid=`), s.SiteID,
			t(`&amp;classid=`), s.ClassID, t(`&amp;page=`), s.LPage, t(`&amp;id=`), s.ID, t("\">\u4e3e\u62a5</a>"))
	})
	r.append(func() legacy.Text {
		prefix := c(t(`<a href="/bbs/FriendList.aspx?action=addfriend&friendtype=0&siteid=`), s.SiteID,
			t(`&touserid=`), n(r.user().UserID), t(`&backurl=`))
		back := r.encode(r.query())
		return c(prefix, back, t("\">\u5173\u6ce8</a>"))
	})
	r.append(func() legacy.Text {
		return c(t(`<a href="`), s.HTTPStart, t(`bbs/Book_View_admin.aspx?siteid=`), s.SiteID,
			t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage, t("\">\u7ba1\u7406</a>"))
	})
	r.raw(`</div>`)
	r.append(func() legacy.Text {
		if s.PreNextTitle == nil {
			return nil
		}
		return *s.PreNextTitle
	})
	r.raw(`</div>`)
	if r.book().IsLock != 0 {
		return nil
	}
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
		return c(t(`<textarea name="content" id="content"  onselect="storeCaret();" onclick="storeCaret();" onkeyup="storeCaret();" rows="5" class="KL_textarea" style="width:99%; color:#999;">`),
			s.ReplyShowInfo, t(`</textarea><br/>`))
	})
	if p.IsNeedSecret == nil {
		bookViewRenderPending()
	}
	if bookViewRenderMust(p.IsNeedSecret(s)) {
		r.raw("\u672c\u7248\u6697\u53f7*:<input type=\"text\" name=\"secret\" value=\"\" size=\"10\" /><br/>")
	}
	r.raw(`<input type="hidden" name="action" value="add"/>`)
	r.append(func() legacy.Text {
		if p.ReplyActionToken == nil {
			bookViewRenderPending()
		}
		token := bookViewRenderMust(p.ReplyActionToken(s))
		return c(t(`<input type="hidden" name="actiontoken" value="`), token, t(`"/>`))
	})
	// The token callback may change the page; these hidden fields are read later.
	for _, field := range []string{"id", "siteid", "lpage", "classid", "sid"} {
		r.append(func() legacy.Text {
			var value legacy.Text
			switch field {
			case "id":
				value = s.ID
			case "siteid":
				value = s.SiteID
			case "lpage":
				value = s.LPage
			case "classid":
				value = s.ClassID
			case "sid":
				value = s.SID
			}
			return c(t(`<input type="hidden"  name="`+field+`" value="`), value, t(`"/>`))
		})
	}
	r.raw(`<div class="gdpl">`)
	r.raw("<span id=\"showfacelist\"></span><a href=\"javascript:showface();\" class=\"bbsface\" title=\"\u8868\u60c5\"></a>&nbsp;&nbsp;<input type=\"checkbox\" value=\"0\" onclick=\"this.value=(this.value==0)?1:0\" style=\"top:0px;width:14px; height: 14px;\" name=\"sendmsg\"><y style=\"font-size: 12px;color:#777;\">\u901a\u77e5\u697c\u4e3b</y>")
	r.raw("\n<script type=\"text/javascript\"> ")
	r.raw("var closes = 1;")
	r.raw("\n function showface() { ")
	r.raw("\nvar obj = document.createElement('div');")
	r.raw("\nobj.id = \"faceRe\";")
	r.raw("\nobj.style.cssText = 'position:fixed; top:0px; right:0px; bottom:0px; left:0px; z-index:98;';")
	r.raw("\nobj.onclick = function() {")
	r.raw("\n\tdocument.getElementById(\"SmohanFaceBox\").style['dis'+'play'] = \"none\";")
	r.raw("\n\tdocument.body.removeChild(this);")
	r.raw("\n}")
	r.raw("\ndocument.body.appendChild(obj);")
	r.raw("\nif (document.getElementById(\"SmohanFaceBox\")) {")
	r.raw("\n\tdocument.getElementById(\"SmohanFaceBox\").style['dis'+'play'] = \"block\";")
	r.raw("\n} else {")
	r.append(func() legacy.Text {
		return c(t("\n var strhtml =\"<div id='SmohanFaceBox' onClick='hiddenface(1)'><span class='Corner'></span><div class='Content'><h3><span>\u5e38\u7528\u8868\u60c5</span><a class='close' href='javascript:hiddenface(1);' title='\u5173\u95ed'></a></h3><ul><img src='/Template/default/img/loads.gif' alt='.'/>\u6b63\u5728\u52a0\u8f7d\u4e2d...</ul></div></div>\" ;\n  document.getElementById('showfacelist').innerHTML = strhtml; closes = 0; myajax('GET','/bbs/ajax.aspx?type=face&siteid="),
			s.SiteID, t("&classid="), s.ClassID, t("','bbsface');"))
	})
	r.raw("\ndocument.getElementById(\"faceLoad\").style['dis'+'play'] = 'none';")
	r.raw("\n}")
	r.raw("\n}")
	r.raw("\n function hiddenface(a) { if(a==1){ document.getElementById('SmohanFaceBox').style['dis'+'play'] = 'none'; closes = 1 ;}else {document.getElementById('SmohanFaceBox').style['dis'+'play'] = 'block'; closes = 0 ;} }")
	r.raw("\n function storeCaret() { \n var textEl = f.content; \n if (textEl.createTextRange) \n textEl.caretPos = document.selection.createRange().duplicate(); \n }")
	r.raw("\n function addubb(ubb) {")
	r.raw("\nvar textEl = f.content;")
	r.raw("\nvar text = ubb;")
	r.raw("\nif (textEl.createTextRange && textEl.caretPos) {")
	r.raw("\n   var caretPos = textEl.caretPos;")
	r.raw("\n   caretPos.text = caretPos.text.charAt(caretPos.text.length - 1) == ' ' ? text + ' ' : text;")
	r.raw("\n }")
	r.raw("\n else {")
	r.raw("\n   textEl.value = textEl.value + text; }")
	r.raw("\n} ")
	r.raw("\n</script>\n")
	if p.ShowAjax == nil {
		bookViewRenderPending()
	}
	if slices.Equal(bookViewRenderMust(p.ShowAjax(s)), t("0")) {
		r.raw("<input type=\"submit\" name=\"g\" class=\"open2\" id=\"submit\" value=\"\u5feb\u901f\u56de\u590d\"/>")
	} else {
		r.raw("<input type=\"button\" name=\"g\" class=\"open2\" id=\"submit\" onClick=\"gosubmit();\" value=\"\u5feb\u901f\u56de\u590d\"/>")
	}
	r.append(func() legacy.Text {
		return c(t(`<div class="fujian" id="reset"><a href="`), s.HTTPStart, t(`bbs/book_re_addfile.aspx?action=class&amp;siteid=`),
			s.SiteID, t(`&amp;classid=`), s.ClassID, t(`&amp;id=`), s.ID, t(`&amp;lpage=`), s.LPage,
			t("\">\u9644\u4ef6</a></div>"))
	})
	r.raw(`</div></form>`)
	r.raw(`</div></div></div>`)
	r.append(func() legacy.Text {
		if p.ReplyBeforeLogin == nil {
			bookViewRenderPending()
		}
		reb := bookViewRenderMust(p.ReplyBeforeLogin(s))
		userID := s.UserID
		return c(t("\n<script type=\"text/javascript\"> \n function gosubmit() \n{ \n if('"), reb,
			t("'=='0' && '"), userID,
			t("'=='0'){showBox('\u8bf7\u5148\u767b\u5f55\u7f51\u7ad9\uff01');return;}; if(document.getElementById('content').value==''){showBox('\u56de\u590d\u4e0d\u80fd\u4e3a\u7a7a\uff01');return;}; document.getElementById('submit').disabled = 'disabled'; document.getElementById('submit').value='\u63d0\u4ea4\u4e2d...'; \n myajax('POST',getFormUrl(f),'bbsre'); \n}  \n"))
	})
	r.raw("\n</script>\n")
	return nil
}
