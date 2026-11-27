package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPLoginWapRenderSteps = WAPMobileAdminRenderSteps

// Each original literal and expression retains its separate Response receiver.
func RenderWAPLoginWap(s *auth.WAPLoginWapState, p WAPLoginWapRenderSteps) (ended bool, err error) {
	defer recoverPersonalRender(&err)
	if s == nil {
		personalRenderNull()
	}
	r := newPersonalRenderRuntime(s.WAPLoadBodyState, p.WAPBookLockRenderSteps, auth.ErrWAPLoginWapPending)

	r.top("\u624b\u673a\u7ba1\u7406\u540e\u53f0|\u624b\u6a5f\u7ba1\u7406\u5f8c\u53f0|Mobile Admin")
	if personalRenderEqual(s.Ver, "1") {
		r.literal("\r\n<p>\r\n<a href=\"login.aspx\">")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7535\u8111IE\u7ba1\u7406\u540e\u53f0|\u96fb\u8166IE\u7ba1\u7406\u5f8c\u53f0|WEB Admin Login"))
		})
		r.literal("</a><br />\r\n\u767b\u5f55WEB\u7ba1\u7406\u540e\u53f0\u66f4\u76f4\u89c2\uff0c\u529f\u80fd\u66f4\u5f3a\u5927\uff01<br />\r\n----------<br/>\r\n")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u624b\u673a\u7ba1\u7406\u540e\u53f0|\u624b\u6a5f\u7ba1\u7406\u5f8c\u53f0|Mobile WAP Admin"))
		})
		r.literal("<br />\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/basesitemodifywml00.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u8d85\u7ea7\u7ba1\u7406\u5458\u7ba1\u7406\u540e\u53f0</a><br />\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/basesitemodifywml.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u7ad9\u957f\u7ba1\u7406\u540e\u53f0</a><br/>\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/admin_waplist.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u603b\u7f16\u8f91\u7ba1\u7406\u540e\u53f0</a><br/>\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/admin_waplist.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u680f\u76ee\u7ba1\u7406\u5458\u540e\u53f0</a><br/>\r\n----------<br/>\r\n")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7f51\u7ad9\u7ba1\u7406\u89d2\u8272\u8bf4\u660e|\u7f51\u7ad9\u7ba1\u7406\u89d2\u8272\u8bf4\u660e|WEBmaster"))
		})
		r.literal("<br/>\r\n<b>[00]\u8d85\u7ea7\u7ba1\u7406\u5458</b>\uff1a\u7ba1\u7406\u6240\u6709\u7f51\u7ad9\u53ca\u6240\u6709\u6570\u636e\u3002\u5206\u6b63\u8d85\u7ea7\u7ba1\u7406\u5458(\u7f51\u7ad9ID\u7b49\u4e8e\u4f1a\u5458ID)\u548c\u526f\u8d85\u7ea7\u7ba1\u7406\u5458(\u7f51\u7ad9ID\u4e0d\u7b49\u4e8e\u4f1a\u5458ID)\uff0c\u6743\u9650\u4e00\u6837\u3002 <br />\r\n<b>[01]\u7ad9\u957f</b>\uff1a\u7ba1\u7406\u81ea\u5df1\u7f51\u7ad9\u5185\u7684\u6240\u6709\u6570\u636e\uff0c\u5206\u6b63\u7ad9\u957f(\u7f51\u7ad9ID\u7b49\u4e8e\u4f1a\u5458ID)\u548c\u526f\u7ad9\u957f(\u7f51\u7ad9ID\u4e0d\u7b49\u4e8e\u4f1a\u5458ID)\uff0c\u6743\u9650\u4e00\u6837\u3002  <br />\r\n<b>[03]\u603b\u7f16\u8f91</b>\uff1a\u7ba1\u7406\u81ea\u5df1\u7f51\u7ad9\u5185\u7684\u6240\u6709\u680f\u76ee\u5185\u5bb9\u3002\u4e0d\u5305\u6392\u7248\uff0c\u7f51\u7ad9\u8bbe\u7f6e\u7b49\uff0c\u53ea\u7ba1\u7406\u680f\u76ee\u5185\u5bb9\u3002  <br />\r\n<b>[04]\u603b\u7248\u4e3b</b>\uff1a\u7ba1\u7406\u81ea\u5df1\u7f51\u7ad9\u5185\u7684\u8bba\u575b\u680f\u76ee\u5185\u5bb9\u3002WAP\u524d\u53f0\u7ba1\u7406\u8d34\u5b50\u3002  <br />\r\n<b>[02]\u666e\u901a</b>\uff1a\u67d0\u7f51\u7ad9\u4e0b\u7684\u4f1a\u5458\uff0c\u53ef\u8bbe\u4e3a\u81ea\u5b9a\u4e49\u8bbf\u95ee\u89d2\u8272\u6216VIP1\uff0cVIP2\u7b49\u3002  <br />\r\n<b>[**]\u680f\u76ee\u7ba1\u7406\u5458(\u7248\u4e3b)</b>\uff1a\u53ea\u7ba1\u7406\u8bbe\u5b9a\u7684\u680f\u76ee\u5185\u5bb9\u3002\u6b64\u6743\u9650\u9700\u8981\u5728\u4fee\u6539\u680f\u76ee\u5c5e\u6027\u5904\u6dfb\u52a0\u3002 <br/>\r\n<b>\u63d0\u793a:\u53ea\u6709\u6b63\u7684\u624d\u80fd\u5206\u914d\u6743\u9650\uff01\u526f\u7684\u80fd\u5206\u914d\u680f\u76ee\u7ba1\u7406\u5458\uff01</b><br />\r\n----------<br/>\r\n")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7f51\u7ad9\u5ba1\u6838\u903b\u8f91\u8bf4\u660e|\u7f51\u7ad9\u5ba1\u6838\u903b\u8f91\u8bf4\u660e|WEBmaster check"))
		})
		r.literal("\r\n<br />\r\n[0]\u5185\u5bb9\u5ba1\u6838\u5206\u4e3a\uff1a\u6587\u5b57\u5185\u5bb9\u5ba1\u6838 + \u4e0a\u4f20\u6587\u4ef6\u5e95\u5c42\u5ba1\u6838(WEB\u540e\u53f0\u2192\u4e0a\u4f20\u6587\u4ef6\u7ba1\u7406\u6709\u8be6\u7ec6\u914d\u7f6e\u8bf4\u660e)\u3002<br />\r\n[1]\u8d85\u7ea7\u7ba1\u7406\u5458\uff0c\u53ef\u8bbe\u7f6e\u521a\u6ce8\u518c\u7f51\u7ad9\u662f\u5426\u9700\u8981\u5ba1\u6838\u5185\u5bb9(WEB\u540e\u53f0\u2192\u8d85\u7ea7\u7ba1\u7406\u5458\u533a\u2192\u7cfb\u7edf\u5168\u5c40\u8bbe\u7f6e\u2192\u4e3b\u57df\u540d)<br />\r\n[2]\u8d85\u7ea7\u7ba1\u7406\u5458\uff0c\u53ef\u8bbe\u7f6eA\u7f51\u7ad9\u662f\u5426\u9700\u8981\u5ba1\u6838\u5185\u5bb9(WEB\u540e\u53f0\u2192\u8d85\u7ea7\u7ba1\u7406\u5458\u533a\u2192\u914d\u7f6e\u7f51\u7ad9)\u3002<br />\r\n[3]A\u7f51\u7ad9\u7ad9\u957f\uff0c\u53ef\u8bbe\u7f6e\u81ea\u5df1\u7f51\u7ad9\u662f\u5426\u9700\u8981\u5ba1\u6838\u5185\u5bb9(WEB/WAP\u540e\u53f0\u2192\u7f51\u7ad9\u9ed8\u8ba4\u914d\u7f6e)\u3002<br />\r\n[4]<b>\u6761\u4ef6\u4e00:</b>\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbeA\u7f51\u7ad9\u9700\u8981\u5ba1\u6838\u5185\u5bb9\u3002A\u7f51\u7ad9\u6240\u6709\u7528\u6237\u53d1\u5e03\u5185\u5bb9\u548c\u4e0a\u4f20\u7684\u6587\u4ef6\u90fd\u53ea\u80fd\u7531\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\u901a\u8fc7\u3002<br />\r\n[5]<b>\u6761\u4ef6\u4e8c:</b>\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbeA\u7f51\u7ad9\u4e0d\u9700\u8981\u5ba1\u6838\u5185\u5bb9 + A\u7ad9\u957f\u8bbe\u7f6eA\u7f51\u7ad9\u9700\u8981\u5ba1\u6838\uff0cA\u7ad9\u957f\u6743\u9650\u4ee5\u4e0b\u7684\u6240\u6709\u7528\u6237\u53d1\u5e03\u5185\u5bb9\u548c\u4e0a\u4f20\u7684\u6587\u4ef6\u53ea\u80fd\u7531A\u7ad9\u957f\u6216\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\u901a\u8fc7\u3002<br />\r\n[6]<b>\u6761\u4ef6\u4e09:</b>\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbeA\u7f51\u7ad9\u4e0d\u9700\u8981\u5ba1\u6838\u5185\u5bb9 + A\u7ad9\u957f\u8bbe\u7f6eA\u7f51\u7ad9\u4e0d\u9700\u8981\u5ba1\u6838\uff0c\u6b64\u60c5\u51b5\u65e0\u9700\u901a\u8fc7\u5ba1\u6838\u540e\u663e\u793a\u3002<br />\r\n[7]\u6ce8\u610f:\u90e8\u5206\u6a21\u5757\u5ba1\u6838\u540e\u8fd8\u9700\u8981\u66f4\u65b0\u7f13\u5b58\u624d\u4f1a\u663e\u793a\u51fa\u6765\u3002<br />\r\n[8]\u6587\u4ef6\u5e95\u5c42\u5ba1\u6838\u6307\uff0c\u5982\u6587\u4ef6\u5730\u5740http://abc.com/1.gif\uff0c\u5982\u679c\u672a\u5ba1\u6838\u901a\u8fc7\u76f4\u63a5\u663e\u793a\u672a\u5ba1\u6838\u56fe\u7247\uff1b\u5982\u679c\u5f00\u542f\u5e95\u5c42\u9632\u76d7\uff0c\u76d7\u94fe\u65f6\u76f4\u63a5\u663e\u793a\u9632\u76d7\u94fe\u56fe\u7247\u3002\r\n<br/>----------<br/>\r\n")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7ba1\u7406\u5458\u5fc5\u914d\u8f6f\u4ef6|\u7ba1\u7406\u5458\u5fc5\u914d\u8f6f\u4ef6|WEBmaster need Soft"))
		})
		r.literal("<br/>\r\n1.<a href=\"http://www.kelink.com/download/opera8.rar\">opera8\u624b\u673a\u6a21\u62df\u5668(\u6709\u4e2d\u6587\u9519\u8bef\u63d0\u793a)</a><br />\r\n2.<a href=\"http://www.kelink.com/download/m3gate12.rar\">M3gate\u624b\u673a\u6a21\u62df\u5668(\u4e25\u683c\u6d4b\u8bd5WAP1.0)</a><br />\r\n3.<a href=\"http://www.kelink.com/download/flashfxp.rar\">FTP\u6587\u4ef6\u4f20\u8f93\u8f6f\u4ef6</a><br />\r\n4.<a href=\"http://www.kelink.com/download/ue.rar\">\u4ee3\u7801\u7f16\u8f91\u5de5\u5177(UE)</a>\r\n<br/>----------<br/>\r\n<a href=\"")
		r.write(func() legacy.Text { return bookReplyRenderConcat(s.HTTPStart, s.BackURL) })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u8fd4\u56de\u4e0a\u7ea7</a>-<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("wapindex.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u8fd4\u56de\u9996\u9875</a>\t\r\n")
		r.write(func() legacy.Text {
			r.need(p.VS != nil)
			return personalRenderMust(p.VS(s.WML))
		})
		r.literal("\r\n</p>\r\n\r\n")
	} else {
		r.literal("\r\n<div class=\"title\"><a name=\"top\"></a>")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7535\u8111IE\u7ba1\u7406\u540e\u53f0|\u96fb\u8166IE\u7ba1\u7406\u5f8c\u53f0|WEB Admin Login"))
		})
		r.literal("</div>\r\n<div class=\"content\"><a href=\"login.aspx\">")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u70b9\u51fb\u767b\u5f55WEB\u540e\u53f0|\u9ede\u64ca\u767b\u9304WEB\u5f8c\u53f0|Click here"))
		})
		r.literal("</a><br />\u7535\u8111IE\u6d4f\u89c8\u5668\u767b\u5f55WEB\u7ba1\u7406\u540e\u53f0\u66f4\u76f4\u89c2\uff0c\u529f\u80fd\u66f4\u5f3a\u5927\uff01\u5efa\u8bae\u7535\u8111\u7528\u6237\u4f7f\u7528\uff01</div>\r\n<div class=\"title\">")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u624b\u673a\u7ba1\u7406\u540e\u53f0|\u624b\u6a5f\u7ba1\u7406\u5f8c\u53f0|Mobile WAP Admin"))
		})
		r.literal("</div>\r\n<div class=\"content\">\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/basesitemodifywml00.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u8d85\u7ea7\u7ba1\u7406\u5458\u7ba1\u7406\u540e\u53f0</a><br />\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/basesitemodifywml.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u7ad9\u957f\u7ba1\u7406\u540e\u53f0</a><br/>\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/admin_waplist.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u603b\u7f16\u8f91\u7ba1\u7406\u540e\u53f0</a><br/>\r\n<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("admin/admin_waplist.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u680f\u76ee\u7ba1\u7406\u5458\u540e\u53f0</a><br/>\r\n</div>\r\n<div class=\"title\">")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7f51\u7ad9\u7ba1\u7406\u89d2\u8272\u8bf4\u660e|\u7f51\u7ad9\u7ba1\u7406\u89d2\u8272\u8bf4\u660e|WEBmaster"))
		})
		r.literal("</div>\r\n<div class=\"content\">\r\n<b>[00]\u8d85\u7ea7\u7ba1\u7406\u5458</b>\uff1a\u7ba1\u7406\u6240\u6709\u7f51\u7ad9\u53ca\u6240\u6709\u6570\u636e\u3002\u5206\u6b63\u8d85\u7ea7\u7ba1\u7406\u5458(\u7f51\u7ad9ID\u7b49\u4e8e\u4f1a\u5458ID)\u548c\u526f\u8d85\u7ea7\u7ba1\u7406\u5458(\u7f51\u7ad9ID\u4e0d\u7b49\u4e8e\u4f1a\u5458ID)\uff0c\u6743\u9650\u4e00\u6837\u3002 <br />\r\n<b>[01]\u7ad9\u957f</b>\uff1a\u7ba1\u7406\u81ea\u5df1\u7f51\u7ad9\u5185\u7684\u6240\u6709\u6570\u636e\uff0c\u5206\u6b63\u7ad9\u957f(\u7f51\u7ad9ID\u7b49\u4e8e\u4f1a\u5458ID)\u548c\u526f\u7ad9\u957f(\u7f51\u7ad9ID\u4e0d\u7b49\u4e8e\u4f1a\u5458ID)\uff0c\u6743\u9650\u4e00\u6837\u3002  <br />\r\n<b>[03]\u603b\u7f16\u8f91</b>\uff1a\u7ba1\u7406\u81ea\u5df1\u7f51\u7ad9\u5185\u7684\u6240\u6709\u680f\u76ee\u5185\u5bb9\u3002\u4e0d\u5305\u6392\u7248\uff0c\u7f51\u7ad9\u8bbe\u7f6e\u7b49\uff0c\u53ea\u7ba1\u7406\u680f\u76ee\u5185\u5bb9\u3002  <br />\r\n<b>[04]\u603b\u7248\u4e3b</b>\uff1a\u7ba1\u7406\u81ea\u5df1\u7f51\u7ad9\u5185\u7684\u8bba\u575b\u680f\u76ee\u5185\u5bb9\u3002WAP\u524d\u53f0\u7ba1\u7406\u8d34\u5b50\u3002  <br />\r\n<b>[02]\u666e\u901a</b>\uff1a\u67d0\u7f51\u7ad9\u4e0b\u7684\u4f1a\u5458\uff0c\u53ef\u8bbe\u4e3a\u81ea\u5b9a\u4e49\u8bbf\u95ee\u89d2\u8272\u6216VIP1\uff0cVIP2\u7b49\u3002  <br />\r\n<b>[**]\u680f\u76ee\u7ba1\u7406\u5458(\u7248\u4e3b)</b>\uff1a\u53ea\u7ba1\u7406\u8bbe\u5b9a\u7684\u680f\u76ee\u5185\u5bb9\u3002\u6b64\u6743\u9650\u9700\u8981\u5728\u4fee\u6539\u680f\u76ee\u5c5e\u6027\u5904\u6dfb\u52a0\u3002<br />\r\n<b>\u63d0\u793a:\u53ea\u6709\u6b63\u7684\u624d\u80fd\u5206\u914d\u6743\u9650\uff01\u526f\u7684\u80fd\u5206\u914d\u680f\u76ee\u7ba1\u7406\u5458\uff01</b><br />\r\n<br /><a name=\"check\"></a> \r\n</div>\r\n<div class=\"title\">")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7f51\u7ad9\u5ba1\u6838\u903b\u8f91\u8bf4\u660e|\u7f51\u7ad9\u5ba1\u6838\u903b\u8f91\u8bf4\u660e|WEBmaster check"))
		})
		r.literal("</div>\r\n<div class=\"content\">\r\n[0]\u5185\u5bb9\u5ba1\u6838\u5206\u4e3a\uff1a\u6587\u5b57\u5185\u5bb9\u5ba1\u6838 + \u4e0a\u4f20\u6587\u4ef6\u5e95\u5c42\u5ba1\u6838(WEB\u540e\u53f0\u2192\u4e0a\u4f20\u6587\u4ef6\u7ba1\u7406\u6709\u8be6\u7ec6\u914d\u7f6e\u8bf4\u660e)\u3002<br />\r\n[1]\u8d85\u7ea7\u7ba1\u7406\u5458\uff0c\u53ef\u8bbe\u7f6e\u521a\u6ce8\u518c\u7f51\u7ad9\u662f\u5426\u9700\u8981\u5ba1\u6838\u5185\u5bb9(WEB\u540e\u53f0\u2192\u8d85\u7ea7\u7ba1\u7406\u5458\u533a\u2192\u7cfb\u7edf\u5168\u5c40\u8bbe\u7f6e\u2192\u4e3b\u57df\u540d)<br />\r\n[2]\u8d85\u7ea7\u7ba1\u7406\u5458\uff0c\u53ef\u8bbe\u7f6eA\u7f51\u7ad9\u662f\u5426\u9700\u8981\u5ba1\u6838\u5185\u5bb9(WEB\u540e\u53f0\u2192\u8d85\u7ea7\u7ba1\u7406\u5458\u533a\u2192\u914d\u7f6e\u7f51\u7ad9)\u3002<br />\r\n[3]A\u7f51\u7ad9\u7ad9\u957f\uff0c\u53ef\u8bbe\u7f6e\u81ea\u5df1\u7f51\u7ad9\u662f\u5426\u9700\u8981\u5ba1\u6838\u5185\u5bb9(WEB/WAP\u540e\u53f0\u2192\u7f51\u7ad9\u9ed8\u8ba4\u914d\u7f6e)\u3002<br />\r\n[4]<b>\u6761\u4ef6\u4e00:</b>\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbeA\u7f51\u7ad9\u9700\u8981\u5ba1\u6838\u5185\u5bb9\u3002A\u7f51\u7ad9\u6240\u6709\u7528\u6237\u53d1\u5e03\u5185\u5bb9\u548c\u4e0a\u4f20\u7684\u6587\u4ef6\u90fd\u53ea\u80fd\u7531\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\u901a\u8fc7\u3002<br />\r\n[5]<b>\u6761\u4ef6\u4e8c:</b>\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbeA\u7f51\u7ad9\u4e0d\u9700\u8981\u5ba1\u6838\u5185\u5bb9 + A\u7ad9\u957f\u8bbe\u7f6eA\u7f51\u7ad9\u9700\u8981\u5ba1\u6838\uff0cA\u7ad9\u957f\u6743\u9650\u4ee5\u4e0b\u7684\u6240\u6709\u7528\u6237\u53d1\u5e03\u5185\u5bb9\u548c\u4e0a\u4f20\u7684\u6587\u4ef6\u53ea\u80fd\u7531A\u7ad9\u957f\u6216\u8d85\u7ea7\u7ba1\u7406\u5458\u5ba1\u6838\u901a\u8fc7\u3002<br />\r\n[6]<b>\u6761\u4ef6\u4e09:</b>\u8d85\u7ea7\u7ba1\u7406\u5458\u8bbeA\u7f51\u7ad9\u4e0d\u9700\u8981\u5ba1\u6838\u5185\u5bb9 + A\u7ad9\u957f\u8bbe\u7f6eA\u7f51\u7ad9\u4e0d\u9700\u8981\u5ba1\u6838\uff0c\u6b64\u60c5\u51b5\u65e0\u9700\u901a\u8fc7\u5ba1\u6838\u540e\u663e\u793a\u3002<br />\r\n[7]\u6ce8\u610f:\u90e8\u5206\u6a21\u5757\u5ba1\u6838\u540e\u8fd8\u9700\u8981\u66f4\u65b0\u7f13\u5b58\u624d\u4f1a\u663e\u793a\u51fa\u6765\u3002<br />\r\n[8]\u6587\u4ef6\u5e95\u5c42\u5ba1\u6838\u6307\uff0c\u5982\u6587\u4ef6\u5730\u5740http://abc.com/1.gif\uff0c\u5982\u679c\u672a\u5ba1\u6838\u901a\u8fc7\u76f4\u63a5\u663e\u793a\u672a\u5ba1\u6838\u56fe\u7247\uff1b\u5982\u679c\u5f00\u542f\u5e95\u5c42\u9632\u76d7\uff0c\u76d7\u94fe\u65f6\u76f4\u63a5\u663e\u793a\u9632\u76d7\u94fe\u56fe\u7247\u3002\r\n</div>\r\n<div class=\"title\">")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u7ba1\u7406\u5458\u5fc5\u914d\u8f6f\u4ef6|\u7ba1\u7406\u5458\u5fc5\u914d\u8f6f\u4ef6|WEBmaster need Soft"))
		})
		r.literal("</div>\r\n<div class=\"content\">\r\n1.<a href=\"http://www.kelink.com/download/opera8.rar\">opera8\u624b\u673a\u6a21\u62df\u5668(\u6709\u4e2d\u6587\u9519\u8bef\u63d0\u793a)</a><br />\r\n2.<a href=\"http://www.kelink.com/download/m3gate12.rar\">M3gate\u624b\u673a\u6a21\u62df\u5668(\u4e25\u683c\u6d4b\u8bd5WAP1.0)</a><br />\r\n3.<a href=\"http://www.kelink.com/download/flashfxp.rar\">FTP\u6587\u4ef6\u4f20\u8f93\u8f6f\u4ef6</a><br />\r\n4.<a href=\"http://www.kelink.com/download/ue.rar\">\u4ee3\u7801\u7f16\u8f91\u5de5\u5177(UE)</a>\r\n</div>\r\n<div class=\"title\"><a href=\"#top\">")
		r.write(func() legacy.Text {
			return r.lang(legacy.TextFromString("\u8fd4\u56de\u9876\u90e8|\u8fd4\u56de\u9876\u90e8|TOP"))
		})
		r.literal("</a></div>\r\n<div class=\"mylink\">\r\n<a href=\"")
		r.write(func() legacy.Text { return bookReplyRenderConcat(s.HTTPStart, s.BackURL) })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u8fd4\u56de\u4e0a\u7ea7</a>-<a href=\"")
		r.write(func() legacy.Text { return s.HTTPStart })
		r.literal("wapindex.aspx?siteid=")
		r.write(func() legacy.Text { return s.SiteID })
		r.literal("&amp;sid=")
		r.write(func() legacy.Text { return s.SID })
		r.literal("\">\u8fd4\u56de\u9996\u9875</a>\t\r\n")
		r.write(func() legacy.Text {
			r.need(p.VS != nil)
			return personalRenderMust(p.VS(s.WML))
		})
		r.literal("\r\n</div>\r\n\r\n\r\n")
	}
	r.write(func() legacy.Text {
		r.need(p.Down != nil)
		return personalRenderMust(p.Down(s.WML))
	})
	r.literal("\r\n")
	return false, nil
}
