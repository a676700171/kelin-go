package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// WEB is ShowWEB_view. Only its replacement branch calls Convert.
type WAPAlbumUploadRenderSteps struct {
	WAPBookLockRenderSteps
	ReferenceTemplate bool
	SiteText          func(any, string) (legacy.Text, error)
	SiteNumber        func(any, string) (int64, error)
	GetVS             func(*auth.WAPWMLContext) (legacy.Text, error)
	Trim              func(legacy.Text) (legacy.Text, error)
}

type wapAlbumUploadRenderRuntime struct {
	s *auth.WAPAlbumUploadState
	p WAPAlbumUploadRenderSteps
	r wapPersonalRenderRuntime
}

func (r wapAlbumUploadRenderRuntime) append(build func() legacy.Text) {
	receiver := r.s.HTML
	value := build()
	if receiver == nil {
		personalRenderNull()
	}
	*receiver = append(*receiver, value...)
}

func (r wapAlbumUploadRenderRuntime) raw(v string) {
	r.append(func() legacy.Text { return legacy.TextFromString(v) })
}

func (r wapAlbumUploadRenderRuntime) body() legacy.Text {
	if r.s.HTML == nil {
		personalRenderNull()
	}
	return append(legacy.Text{}, (*r.s.HTML)...)
}

func albumUploadRenderNumber(v int64) legacy.Text {
	return personalRenderMust(legacy.FormatCLRMembershipInt64ZhCN(v))
}

func (r wapAlbumUploadRenderRuntime) siteNumber(key string) legacy.Text {
	r.r.need(r.p.SiteNumber != nil)
	return albumUploadRenderNumber(personalRenderMust(r.p.SiteNumber(r.s.Site, key)))
}

func (r wapAlbumUploadRenderRuntime) sid() legacy.Text {
	if r.p.ReferenceTemplate {
		return legacy.TextFromString("")
	}
	return bookReplyRenderConcat(legacy.TextFromString("&amp;sid="), r.s.SID)
}

func (r wapAlbumUploadRenderRuntime) listLink(open, label, close string) {
	t, cat, s := legacy.TextFromString, bookReplyRenderConcat, r.s
	r.append(func() legacy.Text {
		prefix := cat(t(open), s.HTTPStart, t("album/albumlist.aspx?siteid="), s.SiteID,
			t("&amp;classid="), s.ClassID, t("&amp;smalltypeid="), s.SmallTypeID, r.sid(), t("\">"))
		return cat(prefix, r.r.lang(t(label)), t(close))
	})
}

func (r wapAlbumUploadRenderRuntime) copyImages() {
	t, cat := legacy.TextFromString, bookReplyRenderConcat
	if r.s.FileImages == nil {
		personalRenderNull()
	}
	parts, start := []legacy.Text{}, 0
	for i, unit := range r.s.FileImages {
		if unit == '|' {
			parts = append(parts, r.s.FileImages[start:i])
			start = i + 1
		}
	}
	parts = append(parts, r.s.FileImages[start:])
	for _, image := range parts {
		trim := r.p.Trim
		if trim == nil {
			trim = auth.TrimWAPVersionAuto
		}
		if personalRenderEqual(personalRenderMust(trim(image)), "") {
			continue
		}
		r.append(func() legacy.Text {
			return cat(t("<input type='text' value='/album/"), image,
				t("' style='width:180px'>&nbsp;&nbsp;<span onclick=\"copyContent('/album/"), image,
				t("');\" >\u70b9\u51fb\u590d\u5236</span><br/><br/>"))
		})
	}
	r.raw("<input id=\"copy_content\" type=\"text\" value=\"\"  style=\"position: absolute;top: 0;left: 0;opacity: 0;z-index: -10;\"/>")
	r.raw("<script type=\"text/javascript\">")
	r.raw("function copyContent(ElementObj){")
	r.raw("var clickContent = ElementObj;  ")
	r.raw("var inputElement =  document.getElementById(\"copy_content\");")
	r.raw("inputElement.value = clickContent;")
	r.raw("inputElement.select();")
	r.raw("document.execCommand(\"Copy\");")
	r.raw("alert('\u5df2\u590d\u5236');")
	r.raw(" }")
	r.raw("</script>")
}

func (r wapAlbumUploadRenderRuntime) info() {
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	modern := r.p.ReferenceTemplate
	if modern && !eq(r.s.ERROR, "") {
		r.raw("<div class=\"tip\">")
		r.append(func() legacy.Text { return r.s.ERROR })
		r.raw("</div>")
	}
	if !modern {
		r.raw("<div class=\"tip\">")
		r.append(func() legacy.Text { return r.s.ERROR })
	}
	known := eq(r.s.INFO, "OK") || eq(r.s.INFO, "EXTERR") || eq(r.s.INFO, "NOTSPACE") ||
		eq(r.s.INFO, "MAXFILE") || eq(r.s.INFO, "NULL") || eq(r.s.INFO, "ERR_FORMAT") || eq(r.s.INFO, "LOCK")
	if modern && known {
		r.raw("<div class=\"tip\">")
	}
	switch {
	case eq(r.s.INFO, "OK"):
		if modern {
			r.raw("<b>\u4e0a\u4f20\u6210\u529f\uff01\u56fe\u7247\u5730\u5740\uff1a</b><br/><br/> ")
			r.copyImages()
		} else {
			r.raw("<b>\u4e0a\u4f20\u6210\u529f\uff01</b> ")
		}
		r.r.need(r.p.SiteNumber != nil)
		if personalRenderMust(r.p.SiteNumber(r.s.Site, "isCheck")) == 1 {
			r.raw("<b>\u5ba1\u6838\u540e\u663e\u793a\uff01</b> ")
		}
		if modern {
			r.listLink(" <a class=\"urlbtn\" href=\"", "\u8fd4\u56de|\u8fd4\u56de|Back to list", "</a>")
		} else {
			r.listLink("<br/><a href=\"", "\u8fd4\u56de|\u8fd4\u56de|Back to list", "</a>")
		}
	case eq(r.s.INFO, "EXTERR"):
		r.append(func() legacy.Text {
			r.r.need(r.p.SiteText != nil)
			return cat(t("<b>\u4e0a\u4f20\u6587\u4ef6\u683c\u5f0f\u9519\u8bef\uff0c\u53ea\u5141\u8bb8\u4e0a\u4f20\uff1a"),
				personalRenderMust(r.p.SiteText(r.s.Site, "UpFileType")), t("</b><br/>"))
		})
	case eq(r.s.INFO, "NOTSPACE"):
		r.append(func() legacy.Text {
			prefix := cat(t("<b>\u7f51\u7ad9\u603b\u7a7a\u95f4\u5df2\u7ecf\u5927\u4e8e\u7cfb\u7edf\u5206\u914d\u7ed9\u6b64\u7f51\u7ad9\u7684\u6700\u5927\u7a7a\u95f4\u4e86\uff0c\u7f51\u7ad9\u7a7a\u95f4\uff1a"), r.siteNumber("sitespace"))
			return cat(prefix, t("M\uff1b\u6b64\u7f51\u7ad9\u5df2\u4f7f\u7528\uff1a"), r.siteNumber("myspace"), t("KB</b><br/>"))
		})
	case eq(r.s.INFO, "MAXFILE"):
		r.append(func() legacy.Text {
			return cat(t("<b>\u4f60\u4e0a\u4f20\u7684\u5355\u4e2a\u6587\u4ef6\u603b\u5927\u5c0f\u8d85\u51fa\u4e86\u6700\u5927\u9650\u5236"), r.siteNumber("MaxFileSize"), t("KB</b><br/>"))
		})
	case eq(r.s.INFO, "NULL"):
		r.raw("<b>\u6807\u9898\u4e0d\u80fd\u5c0f\u4e8e2\u4e2a\u5b57\u7b26\uff01</b><br/>")
	case eq(r.s.INFO, "ERR_FORMAT"):
		r.raw("<b>\u53d6\u5230\u975e\u6cd5\u503c:\u201c$$(\u201d\u8bf7\u66f4\u6362\u624b\u673a\u6d4f\u89c8\u5668\u6216\u91cd\u65b0\u7f16\u8f91\uff01</b><br/>")
	case eq(r.s.INFO, "LOCK"):
		word := "\u8d34"
		if modern {
			word = "\u5e16"
		}
		r.raw("<b>\u62b1\u6b49\uff0c\u60a8\u5df2\u7ecf\u88ab\u52a0\u5165\u9ed1\u540d\u5355\uff0c\u8bf7\u6ce8\u610f\u53d1" + word + "\u89c4\u5219\uff01</b><br/>")
	}
	if !modern || known {
		r.raw("</div>")
	}
}

func (r wapAlbumUploadRenderRuntime) subject(i int) *auth.WAPMyAlbumSubject {
	if i < 0 || i >= len(r.s.Subjects) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if r.s.Subjects[i] == nil {
		personalRenderNull()
	}
	return r.s.Subjects[i]
}

func (r wapAlbumUploadRenderRuntime) class(i int) *auth.WAPClassModel {
	if i < 0 || i >= len(r.s.Classes) {
		panic(wapPersonalRenderFailure{&WAPPersonalRenderError{"System.ArgumentOutOfRangeException"}})
	}
	if r.s.Classes[i] == nil {
		personalRenderNull()
	}
	return r.s.Classes[i]
}

func (r wapAlbumUploadRenderRuntime) form() {
	t, cat, num, s := legacy.TextFromString, bookReplyRenderConcat, albumUploadRenderNumber, r.s
	modern := r.p.ReferenceTemplate
	if modern {
		r.append(func() legacy.Text {
			return cat(t("<div class=\"subtitle\">"), r.r.lang(t("\u4e0a\u4f20\u76f8\u7247|\u4e0a\u4f20\u76f8\u7247|Add operation")), t("</div>"))
		})
		r.raw("<div class=\"content\">")
	} else {
		r.raw("<div class=\"title\">")
	}
	r.append(func() legacy.Text {
		return cat(t("<form name=\"g1\" action=\""), s.HTTPStart, t("album/admin_WAPadd.aspx\" method=\"get\">"))
	})
	r.append(func() legacy.Text {
		return cat(r.r.lang(t("\u4e0a\u4f20\u6570\u91cf|\u4e0a\u4f20\u6570\u91cf|Upload Number")), t(" <input type=\"text\" name=\"num\" value=\""), num(int64(s.Num)), t("\" size=\"2\"/>"))
	})
	r.raw("<input type=\"hidden\" name=\"action\" value=\"go\"/>")
	for _, field := range []struct {
		name  string
		value func() legacy.Text
	}{
		{"classid", func() legacy.Text { return s.ClassID }},
		{"siteid", func() legacy.Text { return s.SiteID }},
		{"smalltypeid", func() legacy.Text { return s.SmallTypeID }},
		{"sid", func() legacy.Text { return s.SID }},
	} {
		r.append(func() legacy.Text {
			return cat(t("<input type=\"hidden\"  name=\""+field.name+"\" value=\""), field.value(), t("\"/>"))
		})
	}
	r.append(func() legacy.Text {
		return cat(t(" <input type=\"submit\"  name=\"bt\" value=\""), r.r.lang(t("\u786e\u5b9a|\u786e\u5b9a|GO")), t("\"/></form>"))
	})
	if modern {
		r.raw("<br/>")
	} else {
		r.raw("</div>")
		r.raw("<div class=\"content\">")
	}
	r.append(func() legacy.Text {
		return cat(t("<form name=\"gt\" action=\""), s.HTTPStart, t("album/admin_WAPadd.aspx\" enctype=\"multipart/form-data\" method=\"post\">"))
	})
	titleEnd, titleClass := "*:", ""
	if modern {
		titleEnd, titleClass = "*:<br/>", " class=\"txt\""
	}
	r.append(func() legacy.Text { return cat(r.r.lang(t("\u6807\u9898|\u6a19\u984c|Title")), t(titleEnd)) })
	r.append(func() legacy.Text {
		return cat(t("<input type=\"text\" name=\"book_title\""+titleClass+" value=\""), s.Title, t("\"/><br/>"))
	})
	r.append(func() legacy.Text {
		return cat(r.r.lang(t("\u76f8\u7247\u4ecb\u7ecd|\u76f8\u7247\u4ecb\u7ecd|Introduction")), t("*:<br/>"))
	})
	area := " rows=\"3\" cols=\"20\""
	if modern {
		area = " rows=\"5\" style=\"width:100%\""
	}
	r.append(func() legacy.Text {
		return cat(t("<textarea name=\"book_content\""+area+">"), s.Content, t("</textarea><br/>"))
	})
	r.append(func() legacy.Text {
		return cat(r.r.lang(t("\u56fe\u5bbd|\u56fe\u5bbd|Width")), t(":<input type=\"text\" name=\"swidth\" size=\"5\" value=\""), s.Width, t("\"/>"))
	})
	r.append(func() legacy.Text {
		return cat(r.r.lang(t("\u56fe\u9ad8|\u56fe\u9ad8|Height")), t(":<input type=\"text\" name=\"sheight\" size=\"5\" value=\""), s.Height, t("\"/><br/>"))
	})
	r.raw("(\u4e0d\u7f29\u653e,\u8bf7\u7559\u7a7a,\u53ea\u8f93\u5165\u5bbd\u6216\u9ad8,\u4e0d\u53d8\u578b)<br/>")
	r.append(func() legacy.Text {
		return cat(r.r.lang(t("\u6211\u7684\u5206\u7c7b|\u6211\u7684\u5206\u7c7b|Class of Album")), t("*:"))
	})
	selectClass := ""
	if modern {
		selectClass = " class=\"KL_select\""
	}
	r.raw("<select name=\"smalltypeid\"" + selectClass + ">")
	r.append(func() legacy.Text {
		return cat(t("<option value=\""), s.SmallTypeID, t("\">"), s.SmallTypeID, t("</option>"))
	})
	r.raw("<option value=\"0\">0_\u9ed8\u8ba4</option>")
	for k := 0; s.Subjects != nil && k < len(s.Subjects); k++ {
		r.append(func() legacy.Text {
			return cat(t("<option value=\""), num(r.subject(k).ID), t("\">"), num(r.subject(k).ID), t("_"), r.subject(k).Name, t("</option>"))
		})
	}
	r.raw("</select><br/>")
	r.append(func() legacy.Text {
		return cat(r.r.lang(t("\u7cfb\u7edf\u5206\u7c7b|\u7cfb\u7edf\u5206\u7c7b|Class")), t("*:"))
	})
	r.raw("<select name=\"toclassid\"" + selectClass + ">")
	r.append(func() legacy.Text { return cat(t("<option value=\""), s.ClassID, t("\">"), s.ClassID, t("</option>")) })
	r.raw("<option value=\"0\">0_\u9ed8\u8ba4</option>")
	for i := 0; s.Classes != nil && i < len(s.Classes); i++ {
		r.append(func() legacy.Text {
			return cat(t("<option value=\""), num(r.class(i).ClassID), t("\">"), num(r.class(i).ClassID), t("_"), r.class(i).Name, t("</option>"))
		})
	}
	r.raw("</select><br/>")
	r.append(func() legacy.Text { return cat(r.r.lang(t("\u516c\u5f00|\u516c\u5f00|\u516c\u5f00")), t("*:")) })
	if modern {
		r.raw("<select name=\"ishidden\" class=\"KL_select\">")
	} else {
		r.raw("<select name=\"ishidden\" value=\"0\">")
	}
	r.raw("<option value=\"0\">0_\u662f</option>")
	r.raw("<option value=\"1\">1_\u5426</option>")
	if modern {
		r.raw("</select> \u3010\u7528\u4e8e\u8bba\u575b\u6392\u7248\u5185\u5bb9\u53ef\u9009\uff1a\u5426\u3011<br/>")
	} else {
		r.raw("</select><br/>")
	}
	for i := int32(0); i < s.Num; i++ {
		r.append(func() legacy.Text {
			return cat(t("---"), r.r.lang(t("\u76f8\u7247|\u76f8\u7247|Source")), num(int64(int32(uint32(i)+1))), t("---<br/>"))
		})
		r.raw("<input type=\"file\" name=\"book_file\" value=\"\"/><br/>")
	}
	r.raw("<input type=\"hidden\" name=\"action\" value=\"gomod\"/>")
	for _, field := range []struct {
		name  string
		value func() legacy.Text
	}{
		{"classid", func() legacy.Text { return s.ClassID }},
		{"siteid", func() legacy.Text { return s.SiteID }},
		{"num", func() legacy.Text { return num(int64(s.Num)) }},
		{"sid", func() legacy.Text { return s.SID }},
	} {
		r.append(func() legacy.Text {
			return cat(t("<input type=\"hidden\" name=\""+field.name+"\" value=\""), field.value(), t("\"/>"))
		})
	}
	button := ""
	if modern {
		button = " class=\"btn\""
	}
	r.append(func() legacy.Text {
		return cat(t("<input type=\"submit\"  name=\"bt\""+button+" value=\""), r.r.lang(t("\u4e0a\u4f20|\u4e0a\u4f20|submit")), t("\"/></form>"))
	})
	r.raw("</div>")
}

func RenderWAPAlbumUpload(s *auth.WAPAlbumUploadState, p WAPAlbumUploadRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	base := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPAlbumUploadPending)
	r := wapAlbumUploadRenderRuntime{s: s, p: p, r: base}
	t, cat, eq := legacy.TextFromString, bookReplyRenderConcat, personalRenderEqual
	base.top("\u4e0a\u4f20\u76f8\u7247|\u4e0a\u4f20\u76f8\u7247|content add")
	if eq(s.Ver, "1") {
		r.raw("<p>")
		r.append(func() legacy.Text { return s.ERROR })
		r.append(func() legacy.Text {
			// The inherited viewport width is distinct from the upload swidth.
			prefix := cat(t("<a href=\""), s.HTTPStart, t("album/admin_wapadd.aspx?action=class&amp;siteid="), s.SiteID,
				t("&amp;classid="), s.ClassID, t("&amp;smalltypeid="), s.SmallTypeID, t("&amp;sid="), s.SID1,
				t("-2-"), s.CS, t("-"), s.Lang, t("-"), s.MyUA, t("-"), s.WAPLoadBodyState.Width, t("\">"))
			return cat(prefix, base.lang(t("\u8fdb\u5165WAP2.0\u754c\u9762\u4e0a\u4f20|\u8fdb\u5165WAP2.0\u754c\u9762\u4e0a\u4f20|wap2.0 add upfile")), t("</a><br/>"))
		})
		r.listLink("<a href=\"", "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", "</a><br/>")
		r.raw("</p>")
	} else {
		if !p.ReferenceTemplate {
			r.append(func() legacy.Text {
				return cat(t("<div class=\"title\">"), base.lang(t("\u4e0a\u4f20\u76f8\u7247|\u4e0a\u4f20\u76f8\u7247|Add operation")), t("</div>"))
			})
		}
		r.info()
		r.form()
		base.need(p.WEB != nil)
		web := personalRenderMust(p.WEB(s.ClassID))
		if p.ReferenceTemplate {
			r.raw("<div class=\"btBox\"><div class=\"bt1\">")
		} else {
			r.raw("<div class=\"mylink\">")
		}
		r.listLink("<a href=\"", "\u8fd4\u56de\u5217\u8868|\u8fd4\u56de\u5217\u8868|Back to list", "</a>")
		if !p.ReferenceTemplate && eq(web, "") {
			r.append(func() legacy.Text { base.need(p.GetVS != nil); return personalRenderMust(p.GetVS(s.WML)) })
		}
		if p.ReferenceTemplate {
			r.raw("</div></div>")
		} else {
			r.raw("</div>")
		}
		if !eq(web, "") {
			body := r.body()
			base.clear()
			base.write(func() legacy.Text { return base.convert(personalRenderReplace(web, "[view]", body)) })
			return true, base.end()
		}
	}
	base.write(r.body)
	base.write(func() legacy.Text { base.need(p.Down != nil); return personalRenderMust(p.Down(s.WML)) })
	return false, nil
}
