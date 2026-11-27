package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSiteSetDefaultRenderSteps struct {
	WAPMobileAdminRenderSteps
	UserText func(any, string) (legacy.Text, error)
}

// Mechanically transcribed from the hash-pinned complete original template.
// Keep original field dimensions/classes; stylesheet selection belongs to WML.
func RenderWAPSiteSetDefault(s *auth.WAPSiteSetDefaultState, p WAPSiteSetDefaultRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPSiteSetDefaultPending)
	c := wapProfileRenderHelpers{r: r, p: p.WAPMobileAdminRenderSteps}
	x := legacy.TextFromString
	money := func() legacy.Text {
		r.need(p.UserText != nil)
		return personalRenderMust(p.UserText(s.Site, "sitemoneyname"))
	}
	r.write(func() legacy.Text {
		return c.top(r.lang(x("\u7f51\u7ad9\u9ed8\u8ba4\u8bbe\u7f6e|\u7f51\u7ad9\u9ed8\u8ba4\u8bbe\u7f6e|site setup")))
	})
	if personalRenderEqual(s.Ver, "1") {
		r.write(func() legacy.Text { return x("<p>") })
		r.write(func() legacy.Text { return s.ERROR })
		if personalRenderEqual(s.INFO, "OK") {
			r.write(func() legacy.Text { return x("<b>") })
			r.write(func() legacy.Text {
				return r.lang(x("\u66f4\u65b0\u6210\u529f\uff01|\u66f4\u65b0\u6210\u529f\uff01|Successfully Update"))
			})
			r.write(func() legacy.Text { return x("</b><br/>") })
		}
		r.write(func() legacy.Text { return x("[30].\u7f51\u7ad9\u5185\u5bb9\u5ba1\u6838\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par30"), s.R, x("\" value=\""), s.Params[30], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u4e0d\u9700\u8981</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u9700\u8981</option>") })
		r.write(func() legacy.Text { return x("</select>") })
		r.write(func() legacy.Text { return s.IsCheckInfo })
		r.write(func() legacy.Text { return x("<br/>[0].\u8bbf\u95ee\u8fdb\u5165\u7248\u672c\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par0"), s.R, x("\" value=\""), s.Params[0], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u81ea\u52a8\u8bc6\u522b</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_WAP1.0</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_WAP2.0</option>") })
		r.write(func() legacy.Text { return x("<option value=\"3\">3_\u7535\u8111\u7248</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[1].\u9ed8\u8ba4\u8bed\u8a00\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par1"), s.R, x("\" value=\""), s.Params[1], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7b80\u5355\u4e2d\u6587</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u7e41\u4f53\u4e2d\u6587</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_\u82f1\u6587</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[2].\u9ed8\u8ba4\u5c4f\u5bbd(\u50cf\u7d20)\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par2"), s.R, x("\" value=\""), s.Params[2], x("\"/><br/>(0\u4e3a\u81ea\u52a8)<br/>"))
		})
		r.write(func() legacy.Text {
			return x("[6].\u5e95\u90e8\u76ae\u80a4\u8bed\u8a00\u5bfc\u822a\u5bf9\u5e94UBB\u4e3a[vs]\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par6"), s.R, x("\" value=\""), s.Params[6], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u4e0d\u663e\u793a</option>") })
		r.write(func() legacy.Text {
			return x("<option value=\"1\">1_\u6837\u5f0f\u4e00(\u663e\u793a\u6240\u6709)</option>")
		})
		r.write(func() legacy.Text {
			return x("<option value=\"2\">2_\u6837\u5f0f\u4e8c(\u53ea\u663e\u793a\u76ae\u80a4\u9009\u62e9)</option>")
		})
		r.write(func() legacy.Text {
			return x("<option value=\"3\">3_\u6837\u5f0f\u4e09(\u53ea\u663e\u793a\u8bed\u8a00\u9009\u62e9)</option>")
		})
		r.write(func() legacy.Text {
			return x("<option value=\"4\">4_\u6837\u5f0f\u56db(\u6570\u5b57\u76ae\u80a4\u9009\u62e9)</option>")
		})
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[7].\u53ea\u80fd\u624b\u673a\u8bbf\u95ee\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par7"), s.R, x("\" value=\""), s.Params[7], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f(\u6309UA\u5224\u65ad)</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_\u5f00\u542f(\u6309IP\u5224\u65ad)</option>") })
		r.write(func() legacy.Text { return x("<option value=\"3\">3_\u5f00\u542f(\u6309UA+IP\u5224\u65ad)</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("----------<br/>") })
		r.write(func() legacy.Text { return x("[3].\u4f1a\u5458\u8f6c\u5e01\u529f\u80fd\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par3"), s.R, x("\" value=\""), s.Params[3], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7981\u7528\u4f1a\u5458</option>") })
		r.write(func() legacy.Text {
			return x("<option value=\"2\">2_\u7981\u7528\u4f1a\u5458\u548c\u7ad9\u957f</option>")
		})
		r.write(func() legacy.Text { return x("<option value=\"3\">3_\u542f\u7528\u6240\u6709</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("[5].\u4e00\u5143(RMB)\u7b49\u4e8e\u591a\u5c11\u4e2a"), money(), x("\uff1a<br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par5"), s.R, x("\" value=\""), s.Params[5], x("\"/><br/>(0\u5173\u95ed\u8f6c\u6362)<br/>"))
		})
		r.write(func() legacy.Text { return x("----------<br/>") })
		r.write(func() legacy.Text { return x("[4].\u4e0a\u4f20\u56fe\u7247\u52a0\u6c34\u5370\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par4"), s.R, x("\" value=\""), s.Params[4], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7981\u7528</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u542f\u7528</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("(\u975egif\u4e14\u5bbd\u5927\u4e8e100\u50cf\u7d20)<br/>") })
		r.write(func() legacy.Text { return x("[12]\u56fe\u7247\u6c34\u5370\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par12"), s.R, x("\" value=\""), s.Params[12], x("\" /><br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u76f8\u5bf9\u5730\u5740\u201c/\u201d\u5f00\u59cb\uff0c\u5982/bbs/upload/123.gif\u3002\u5efa\u8bae\u7528\u900f\u660egif\u56fe\u3002\u7559\u7a7a\u9ed8\u8ba4\u4e3a\u7f51\u5740\u6c34\u5370)<br/>")
		})
		r.write(func() legacy.Text { return x("[13]\u7f51\u5740\u6c34\u5370\u5927\u5c0f\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par13"), s.R, x("\" value=\""), s.Params[13], x("\" size=\"3\"/><br/>"))
		})
		r.write(func() legacy.Text { return x("(\u663e\u793a\u7f51\u5740\u5b57\u4f53\u5927\u5c0f)<br/>") })
		r.write(func() legacy.Text { return x("[16]\u6c34\u5370\u5b57\u4f53\u989c\u8272\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("#<input type=\"text\" name=\"par16"), s.R, x("\" value=\""), s.Params[16], x("\" size=\"7\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u4f8b\u9ec4\u8272#FFFF00\uff0c\u7ea2\u8272#FF0000\uff0c\u84dd\u8272#0000FF)<br/>")
		})
		r.write(func() legacy.Text { return x("[8].\u7f29\u653e\u56fe\u5bbd\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("\u5bbd:<input type=\"text\" name=\"par8"), s.R, x("\" value=\""), s.Params[8], x("\" size=\"3\"/> (50\u4ee5\u4e0a)<br/>"))
		})
		r.write(func() legacy.Text { return x("9.\u7f29\u653e\u56fe\u9ad8\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("\u9ad8:<input type=\"text\" name=\"par9"), s.R, x("\" value=\""), s.Params[9], x("\" size=\"3\"/> (0\u4e3a\u9ed8\u8ba4)<br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u7f29\u653e\u56fe\u4f53\u663e\u793a\u5728\u56fe\u7247/\u76f8\u518c\u7b49\u5217\u8868\uff0c0-500)<br/>")
		})
		r.write(func() legacy.Text { return x("----------<br/>") })
		r.write(func() legacy.Text { return x("[10].\u7f51\u7ad9\u5168\u5c40\u9876\u90e8\u663e\u793a\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par10"), s.R, x("\" value=\""), s.Params[10], x("\"/><br/>"))
		})
		r.write(func() legacy.Text { return x("[11].\u7f51\u7ad9\u5168\u5c40\u5e95\u90e8\u663e\u793a\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par11"), s.R, x("\" value=\""), s.Params[11], x("\"/><br/>"))
		})
		r.write(func() legacy.Text { return x("(\u652f\u6301UBB\u5185\u5bb9)<br/>") })
		r.write(func() legacy.Text { return x("----------<br/>") })
		r.write(func() legacy.Text { return x("[14]\u65b0\u4f1a\u5458\u591a\u4e45\u624d\u80fd\u53d1\u8d34\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par14"), s.R, x("\" value=\""), s.Params[14], x("\" size=\"3\"/>\u5206\u949f<br/>"))
		})
		r.write(func() legacy.Text { return x("[15]\u65b0\u4f1a\u5458\u591a\u4e45\u624d\u80fd\u56de\u8d34<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par15"), s.R, x("\" value=\""), s.Params[15], x("\" size=\"3\"/>\u5206\u949f<br/>"))
		})
		r.write(func() legacy.Text { return x("(\u9ed8\u8ba40\u4e0d\u9650\u5236)<br/>") })
		r.write(func() legacy.Text { return x("[18].\u5141\u8bb8\u7248\u4e3b\u53d1\u7b7e\u5230\u8d34\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par18"), s.R, x("\" value=\""), s.Params[18], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[19].\u8bba\u575b\u516c\u544a\u6743\u9650\u7248\u4e3b\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par19"), s.R, x("\" value=\""), s.Params[19], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[25].\u8bba\u575b\u66f4\u591a\u5c5e\u6027\u7ed9\u7248\u4e3b\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par25"), s.R, x("\" value=\""), s.Params[25], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return x("[26].\u666e\u901a\u4f1a\u5458\u5220\u4e3b\u9898/\u56de\u8d34\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par26"), s.R, x("\" value=\""), s.Params[26], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return x("[28].\u603b\u7248\u4e3b/\u7248\u4e3b\u5c06\u4e3b\u9898\u63a8\u9001\u4e0b\u8f7d\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par28"), s.R, x("\" value=\""), s.Params[28], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[27].\u4f1a\u5458\u7b49\u7ea7/\u5934\u8854\u6309\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par27"), s.R, x("\" value=\""), s.Params[27], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7ecf\u9a8c\u5347\u7ea7</option>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\"1\">1_"), money(), x("\u5347\u7ea7</option>"))
		})
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[29]\u4f1a\u5458\u9ed8\u8ba4\u4e2a\u6027\u7b7e\u540d\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par29"), s.R, x("\" value=\""), s.Params[29], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("[22]\u8bba\u575b\u7b7e\u5230/\u8d4f/\u8d2d\u4e70/\u8f6c\u5e01\u7b49\u6700\u5927\u5e01\u503c\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par22"), s.R, x("\" value=\""), s.Params[22], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("[31].\u53d1\u8d34\u56de\u8d34\u53d1\u77ed\u4fe1\u7b49\u662f\u5426\u9996\u6b21\u9700\u8981\u5bc6\u7801\u9a8c\u8bc1\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par31"), s.R, x("\" value=\""), s.Params[31], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("----------<br/>") })
		r.write(func() legacy.Text { return x("[17].\u9875\u9762\u94fe\u63a5\u5730\u5740\u4f7f\u7528\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par17"), s.R, x("\" value=\""), s.Params[17], x("\">"))
		})
		r.write(func() legacy.Text {
			return x("<option value=\"0\">0_\u7edd\u5bf9\u5730\u5740(\u57df\u540d\u5f00\u5934)</option>")
		})
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u76f8\u5bf9\u5730\u5740(/\u5f00\u5934)</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return x("(\u76f8\u5bf9\u5730\u5740\u53ef\u51cf\u5c0f\u9875\u9762\u5bb9\u91cf,\u52a0\u5feb\u663e\u793a\u901f\u5ea6,\u7701\u6d41\u91cf,\u7f3a\u70b9\u6709\u4e9b\u624b\u673a\u53ef\u80fd\u4e0d\u592a\u652f\u6301)<br/>")
		})
		r.write(func() legacy.Text {
			return x("[20].\u9996\u9875\u9009\u7535\u8111\u7248(ver=3)\u65f6\u8df3\u8f6c\u81f3\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par20"), s.R, x("\" value=\""), s.Params[20], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("[21].\u9996\u9875\u9009\u5e73\u677f\u7535\u8111\u7248(ver=4)\u65f6\u8df3\u8f6c\u81f3\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par21"), s.R, x("\" value=\""), s.Params[21], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("\u5982\u5df2\u6709\u975e\u67ef\u6797WEB\u7248\u7ad9\uff0c\u7528http\u5f00\u5934\u5f55\u5165URL\u5730\u5740\u3002<br/>")
		})
		if !personalRenderEqual(s.OpenRedirect, "1") {
			r.write(func() legacy.Text {
				return x("<b>(\u8d85\u7ea7\u7ba1\u7406\u5458\u5df2\u5173\u95ed[20][21]\u5730\u5740\u8df3\u8f6c\u529f\u80fd\uff01)</b><br/>")
			})
		}
		r.write(func() legacy.Text { return x("----------<br/>") })
		r.write(func() legacy.Text { return x("[23].\u4e0b\u8f7d\u6587\u4ef6\u52a0\u5165\u57df\u540d\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par23"), s.R, x("\" value=\""), s.Params[23], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[24].\u4e0b\u8f7d\u6587\u4ef6\u540d\u7f16\u7801\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par24"), s.R, x("\" value=\""), s.Params[24], x("\">"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u81ea\u52a8\u5224\u65ad</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return x("(\u4ee5\u4e0a\u5148\u8981\u5f00\u542f\u9632\u76d7\u94fe\u529f\u80fd)<br/>")
		})
		r.write(func() legacy.Text { return x("[32].\u77ed\u4fe1\u53d1\u9001\u6821\u9a8c\u7801\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par32"), s.R, x("\" value=\""), s.Params[32], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u82f1\u6587\u6216\u6570\u5b57,\u529f\u80fd\u8fdb\u5165WEB\u540e\u53f0\u3010\u7f51\u7ad9\u7ba1\u7406\u3011\u2192\u3010\u77ed\u4fe1\u53d1\u9001\u3011\u67e5\u770b)<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<anchor><go href=\""), s.HTTPStart, x("admin/SiteSetDefault.aspx\" method=\"post\" accept-charset=\"utf-8\">"))
		})
		r.write(func() legacy.Text { return x("<postfield name=\"action\" value=\"gomod\"/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"siteid\" value=\""), s.SiteID, x("\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par0\" value=\"$(par0"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par1\" value=\"$(par1"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par2\" value=\"$(par2"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par3\" value=\"$(par3"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par4\" value=\"$(par4"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par5\" value=\"$(par5"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par6\" value=\"$(par6"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par7\" value=\"$(par7"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par8\" value=\"$(par8"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par9\" value=\"$(par9"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par10\" value=\"$(par10"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par11\" value=\"$(par11"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par12\" value=\"$(par12"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par13\" value=\"$(par13"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par14\" value=\"$(par14"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par15\" value=\"$(par15"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par16\" value=\"$(par16"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par17\" value=\"$(par17"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par18\" value=\"$(par18"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par19\" value=\"$(par19"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par20\" value=\"$(par20"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par21\" value=\"$(par21"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par22\" value=\"$(par22"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par23\" value=\"$(par23"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par24\" value=\"$(par24"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par25\" value=\"$(par25"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par26\" value=\"$(par26"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par27\" value=\"$(par27"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par28\" value=\"$(par28"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par29\" value=\"$(par29"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par30\" value=\"$(par30"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par31\" value=\"$(par31"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"par32\" value=\"$(par32"), s.R, x(")\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<postfield name=\"sid\" value=\""), s.SID, x("\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("</go>"), r.lang(x("\u4fdd \u5b58|\u4fdd \u5b58|Save")), x("</anchor>"))
		})
		r.write(func() legacy.Text { return x("<br/>------------<br/>") })
		r.write(func() legacy.Text {
			return x("\u5176\u5b83:\u662f\u5426\u9632\u76d7\u94fe\uff0c\u4e0b\u8f7d\u6587\u4ef6\u540d\u5e26\u6709\u672c\u7ad9\u57df\u540d\u7b49\u7b49\uff0c\u7531\u8d85\u7ea7\u7ba1\u7406\u5458\u914d\u7f6eweb.config\uff01<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<br/><a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), x("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
		r.write(func() legacy.Text { return x("</p>") })
	} else {
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<div class=\"title\">"), r.lang(x("\u7f51\u7ad9\u9ed8\u8ba4\u8bbe\u7f6e|\u7f51\u7ad9\u9ed8\u8ba4\u8bbe\u7f6e|site setup")), x("</div>"))
		})
		if personalRenderEqual(s.INFO, "OK") {
			r.write(func() legacy.Text { return x("<div class=\"tip\"><b>") })
			r.write(func() legacy.Text {
				return r.lang(x("\u66f4\u65b0\u6210\u529f\uff01|\u66f4\u65b0\u6210\u529f\uff01|Successfully Update"))
			})
			r.write(func() legacy.Text { return x("</b></div>") })
		}
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<form name=\"f\" action=\""), s.HTTPStart, x("admin/SiteSetDefault.aspx\" method=\"post\">"))
		})
		r.write(func() legacy.Text { return x("<div class=\"line2\">") })
		r.write(func() legacy.Text { return x("[30]\u7f51\u7ad9\u5185\u5bb9\u5ba1\u6838\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par30\" value=\""), s.Params[30], x("\">"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[30], x("\">"), s.Params[30], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u4e0d\u9700\u8981</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u9700\u8981</option>") })
		r.write(func() legacy.Text { return x("</select>") })
		r.write(func() legacy.Text { return s.IsCheckInfo })
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line1\">") })
		r.write(func() legacy.Text { return x("[0]\u8bbf\u95ee\u8fdb\u5165\u7248\u672c\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par0\" value=\""), s.Params[0], x("\">"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[0], x("\">"), s.Params[0], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u81ea\u52a8\u8bc6\u522b</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_WAP1.0</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_WAP2.0</option>") })
		r.write(func() legacy.Text { return x("<option value=\"3\">3_\u7535\u8111\u7248</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[1]\u9ed8\u8ba4\u8bed\u8a00\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par1\" value=\""), s.Params[1], x("\">"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[1], x("\">"), s.Params[1], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7b80\u5355\u4e2d\u6587</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u7e41\u4f53\u4e2d\u6587</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_\u82f1\u6587</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[2]\u9ed8\u8ba4\u5c4f\u5bbd(\u50cf\u7d20)\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par2\" value=\""), s.Params[2], x("\"/><br/>(0\u4e3a\u81ea\u52a8)<br/>"))
		})
		r.write(func() legacy.Text {
			return x("[6]\u5e95\u90e8\u76ae\u80a4\u8bed\u8a00\u5bfc\u822a\u5bf9\u5e94UBB\u4e3a[vs]\uff1a<br/>")
		})
		r.write(func() legacy.Text { return x("<select name=\"par6\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[6], x("\">"), s.Params[6], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u4e0d\u663e\u793a</option>") })
		r.write(func() legacy.Text {
			return x("<option value=\"1\">1_\u6837\u5f0f\u4e00(\u663e\u793a\u6240\u6709)</option>")
		})
		r.write(func() legacy.Text {
			return x("<option value=\"2\">2_\u6837\u5f0f\u4e8c(\u53ea\u663e\u793a\u76ae\u80a4\u9009\u62e9)</option>")
		})
		r.write(func() legacy.Text {
			return x("<option value=\"3\">3_\u6837\u5f0f\u4e09(\u53ea\u663e\u793a\u8bed\u8a00\u9009\u62e9)</option>")
		})
		r.write(func() legacy.Text {
			return x("<option value=\"4\">4_\u6837\u5f0f\u56db(\u6570\u5b57\u76ae\u80a4\u9009\u62e9)</option>")
		})
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[7]\u53ea\u80fd\u624b\u673a\u8bbf\u95ee\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par7\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[7], x("\">"), s.Params[7], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f(\u6309UA\u5224\u65ad)</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_\u5f00\u542f(\u6309IP\u5224\u65ad)</option>") })
		r.write(func() legacy.Text { return x("<option value=\"3\">3_\u5f00\u542f(\u6309UA+IP\u5224\u65ad)</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line2\">") })
		r.write(func() legacy.Text { return x("[3]\u4f1a\u5458\u8f6c\u865a\u62df\u5e01\u529f\u80fd\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par3\" value=\""), s.Params[3], x("\">"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[3], x("\">"), s.Params[3], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7981\u7528\u4f1a\u5458</option>") })
		r.write(func() legacy.Text {
			return x("<option value=\"2\">2_\u7981\u7528\u4f1a\u5458\u548c\u7ad9\u957f</option>")
		})
		r.write(func() legacy.Text { return x("<option value=\"3\">3_\u542f\u7528\u6240\u6709</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("[5]\u4e00\u5143(RMB)\u7b49\u4e8e\u591a\u5c11\u4e2a"), money(), x("\uff1a<br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par5\" value=\""), s.Params[5], x("\"/><br/>(0\u5173\u95ed\u8f6c\u6362)<br/>"))
		})
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line1\">") })
		r.write(func() legacy.Text { return x("[4]\u4e0a\u4f20\u56fe\u7247\u52a0\u6c34\u5370\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<select name=\"par4\" value=\""), s.Params[4], x("\">"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[4], x("\">"), s.Params[4], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7981\u7528</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u542f\u7528</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("(\u975egif\u4e14\u5bbd\u5927\u4e8e100\u50cf\u7d20)<br/>") })
		r.write(func() legacy.Text { return x("[12]\u56fe\u7247\u6c34\u5370\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par12\" value=\""), s.Params[12], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u76f8\u5bf9\u5730\u5740\u201c/\u201d\u5f00\u59cb\uff0c\u5982/bbs/upload/123.gif\u3002\u5efa\u8bae\u7528\u900f\u660egif\u56fe\u3002\u7559\u7a7a\u9ed8\u8ba4\u4e3a\u7f51\u5740\u6c34\u5370)<br/>")
		})
		r.write(func() legacy.Text { return x("[13]\u7f51\u5740\u6c34\u5370\u5927\u5c0f\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par13\" value=\""), s.Params[13], x("\" size=\"3\"/><br/>"))
		})
		r.write(func() legacy.Text { return x("(\u663e\u793a\u7f51\u5740\u5b57\u4f53\u5927\u5c0f)<br/>") })
		r.write(func() legacy.Text { return x("[16]\u6c34\u5370\u5b57\u4f53\u989c\u8272\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("#<input type=\"text\" name=\"par16\" value=\""), s.Params[16], x("\" size=\"7\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u4f8b\u9ec4\u8272#FFFF00\uff0c\u7ea2\u8272#FF0000\uff0c\u84dd\u8272#0000FF)<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("[8]\u7f29\u653e\u56fe\u5bbd:<input type=\"text\" name=\"par8\" value=\""), s.Params[8], x("\" size=\"3\"/> (50\u4ee5\u4e0a)<br/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("[9]\u7f29\u653e\u56fe\u9ad8:<input type=\"text\" name=\"par9\" value=\""), s.Params[9], x("\" size=\"3\"/> (0\u4e3a\u9ed8\u8ba4)<br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u7f29\u653e\u56fe\u4f53\u663e\u793a\u5728\u56fe\u7247/\u76f8\u518c\u7b49\u5217\u8868\u4e2d\uff0c0-500)<br/>")
		})
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line2\">") })
		r.write(func() legacy.Text { return x("[10].\u7f51\u7ad9\u5168\u5c40\u9876\u90e8\u663e\u793a\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par10\" value=\""), s.Params[10], x("\"/><br/>"))
		})
		r.write(func() legacy.Text { return x("[11]\u7f51\u7ad9\u5168\u5c40\u5e95\u90e8\u663e\u793a\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par11\" value=\""), s.Params[11], x("\"/><br/>"))
		})
		r.write(func() legacy.Text { return x("(\u652f\u6301UBB\u5185\u5bb9)<br/>") })
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line1\">") })
		r.write(func() legacy.Text { return x("[14]\u65b0\u4f1a\u5458\u591a\u4e45\u624d\u80fd\u53d1\u8d34\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par14\" value=\""), s.Params[14], x("\" size=\"3\"/>\u5206\u949f<br/>"))
		})
		r.write(func() legacy.Text { return x("[15]\u65b0\u4f1a\u5458\u591a\u4e45\u624d\u80fd\u56de\u8d34\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par15\" value=\""), s.Params[15], x("\" size=\"3\"/>\u5206\u949f<br/>"))
		})
		r.write(func() legacy.Text { return x("(\u9ed8\u8ba40\u4e0d\u9650\u5236\u3002)<br/>") })
		r.write(func() legacy.Text { return x("[18].\u5141\u8bb8\u7248\u4e3b\u53d1\u7b7e\u5230\u8d34\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par18\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[18], x("\">"), s.Params[18], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[19].\u8bba\u575b\u516c\u544a\u6743\u9650\u7ed9\u7248\u4e3b\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par19\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[19], x("\">"), s.Params[19], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[25].\u8bba\u575b\u66f4\u591a\u5c5e\u6027\u7ed9\u7248\u4e3b\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par25\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[25], x("\">"), s.Params[25], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return x("[26].\u666e\u901a\u4f1a\u5458\u5220\u4e3b\u9898/\u56de\u8d34\uff1a<br/>")
		})
		r.write(func() legacy.Text { return x("<select name=\"par26\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[26], x("\">"), s.Params[26], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return x("[28].\u603b\u7248\u4e3b/\u7248\u4e3b\u5c06\u4e3b\u9898\u63a8\u9001\u4e0b\u8f7d\uff1a<br/>")
		})
		r.write(func() legacy.Text { return x("<select name=\"par28\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[28], x("\">"), s.Params[28], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[27].\u4f1a\u5458\u7b49\u7ea7/\u5934\u8854\u6309\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par27\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[27], x("\">"), s.Params[27], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u7ecf\u9a8c\u5347\u7ea7</option>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\"1\">1_"), money(), x("\u5347\u7ea7</option>"))
		})
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[29]\u4f1a\u5458\u9ed8\u8ba4\u4e2a\u6027\u7b7e\u540d\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par29\" value=\""), s.Params[29], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("[22]\u8bba\u575b\u7b7e\u5230/\u8d4f/\u8d2d\u4e70/\u8f6c\u5e01\u7b49\u6700\u5927\u5e01\u503c\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par22\" value=\""), s.Params[22], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("[31].\u53d1\u8d34\u56de\u8d34\u53d1\u77ed\u4fe1\u7b49\u662f\u5426\u9996\u6b21\u9700\u8981\u5bc6\u7801\u9a8c\u8bc1\uff1a<br/>")
		})
		r.write(func() legacy.Text { return x("<select name=\"par31\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[31], x("\">"), s.Params[31], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select>") })
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line2\">") })
		r.write(func() legacy.Text { return x("[17].\u9875\u9762\u94fe\u63a5\u5730\u5740\u4f7f\u7528\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par17\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[17], x("\">"), s.Params[17], x("</option>"))
		})
		r.write(func() legacy.Text {
			return x("<option value=\"0\">0_\u7edd\u5bf9\u5730\u5740(\u57df\u540d\u5f00\u5934)</option>")
		})
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u76f8\u5bf9\u5730\u5740(/\u5f00\u5934)</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text {
			return x("(\u76f8\u5bf9\u5730\u5740\u53ef\u51cf\u5c0f\u9875\u9762\u5bb9\u91cf\uff0c\u52a0\u5feb\u663e\u793a\u901f\u5ea6\uff0c\u7701\u6d41\u91cf\uff0c\u7f3a\u70b9\u4f4e\u7aef\u624b\u673a\u53ef\u80fd\u4e0d\u592a\u652f\u6301)<br/>")
		})
		r.write(func() legacy.Text {
			return x("[20].\u9996\u9875\u9009\u7535\u8111\u7248(ver=3)\u65f6\u8df3\u8f6c\u81f3\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par20\" value=\""), s.Params[20], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("[21].\u9996\u9875\u9009\u5e73\u677f\u7535\u8111\u7248(ver=4)\u65f6\u8df3\u8f6c\u81f3\uff1a<br/>")
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par21\" value=\""), s.Params[21], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("\u5982\u5df2\u6709\u975e\u67ef\u6797WEB\u7248\u7ad9\uff0c\u7528http\u5f00\u5934\u5f55\u5165URL\u5730\u5740\u3002<br/>")
		})
		if !personalRenderEqual(s.OpenRedirect, "1") {
			r.write(func() legacy.Text {
				return x("<b>(\u8d85\u7ea7\u7ba1\u7406\u5458\u5df2\u5173\u95ed[20][21]\u5730\u5740\u8df3\u8f6c\u529f\u80fd\uff01)</b><br/>")
			})
		}
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line1\">") })
		r.write(func() legacy.Text { return x("[23].\u4e0b\u8f7d\u6587\u4ef6\u52a0\u5165\u57df\u540d\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par23\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[23], x("\">"), s.Params[23], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select><br/>") })
		r.write(func() legacy.Text { return x("[24].\u4e0b\u8f7d\u6587\u4ef6\u540d\u7f16\u7801\uff1a<br/>") })
		r.write(func() legacy.Text { return x("<select name=\"par24\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<option value=\""), s.Params[24], x("\">"), s.Params[24], x("</option>"))
		})
		r.write(func() legacy.Text { return x("<option value=\"0\">0_\u81ea\u52a8\u5224\u65ad</option>") })
		r.write(func() legacy.Text { return x("<option value=\"1\">1_\u5173\u95ed</option>") })
		r.write(func() legacy.Text { return x("<option value=\"2\">2_\u5f00\u542f</option>") })
		r.write(func() legacy.Text { return x("</select>") })
		r.write(func() legacy.Text {
			return x("<br/>(\u4ee5\u4e0a\u5148\u8981\u5f00\u542f\u9632\u76d7\u94fe\u529f\u80fd)<br/>")
		})
		r.write(func() legacy.Text { return x("[32].\u77ed\u4fe1\u53d1\u9001\u6821\u9a8c\u7801\uff1a<br/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"text\" name=\"par32\" value=\""), s.Params[32], x("\"/><br/>"))
		})
		r.write(func() legacy.Text {
			return x("(\u82f1\u6587\u6216\u6570\u5b57,\u529f\u80fd\u8fdb\u5165WEB\u540e\u53f0\u3010\u7f51\u7ad9\u7ba1\u7406\u3011\u2192\u3010\u77ed\u4fe1\u53d1\u9001\u3011\u67e5\u770b)<br/>")
		})
		r.write(func() legacy.Text { return x("</div>") })
		r.write(func() legacy.Text { return x("<div class=\"line2\">") })
		r.write(func() legacy.Text { return x("<input type=\"hidden\" name=\"action\" value=\"gomod\"/>") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"hidden\"  name=\"siteid\" value=\""), s.SiteID, x("\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"hidden\"  name=\"sid\" value=\""), s.SID, x("\"/>"))
		})
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<input type=\"submit\"  name=\"g\" value=\""), r.lang(x("\u4fdd \u5b58|\u4fdd \u5b58|Save")), x("\"/>"))
		})
		r.write(func() legacy.Text {
			return x("<br/>\u5176\u5b83:\u662f\u5426\u9632\u76d7\u94fe\uff0c\u4e0b\u8f7d\u6587\u4ef6\u540d\u5e26\u6709\u672c\u7ad9\u57df\u540d\u7b49\u7b49\uff0c\u7531\u8d85\u7ea7\u7ba1\u7406\u5458\u914d\u7f6eweb.config\uff01")
		})
		r.write(func() legacy.Text { return x("</div></form>") })
		r.write(func() legacy.Text { return x("<div class=\"mylink\">") })
		r.write(func() legacy.Text {
			return bookReplyRenderConcat(x("<a href=\""), s.HTTPStart, x("admin/basesitemodifywml.aspx?siteid="), s.SiteID, x("&amp;sid="), s.SID, x("\">"), r.lang(x("\u8fd4\u56de\u4e0a\u7ea7|\u8fd4\u56de\u4e0a\u7ea7|Back to set")), x("</a> "))
		})
		r.write(func() legacy.Text { return c.vs() })
		r.write(func() legacy.Text { return x("</div>") })
	}
	r.write(func() legacy.Text { return c.down() })
	r.literal("\u000d\u000a\u000d\u000a\u000d\u000a")
	return false, nil
}
