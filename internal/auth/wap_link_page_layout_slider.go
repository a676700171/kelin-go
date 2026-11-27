package auth

import "kelin-go/internal/legacy"

func (r wapLinkPageLayoutRun) renderSlider(kind string, parts []legacy.Text) (legacy.Text, error) {
	width, height := r.dimensions(parts, 320, 200)
	if r.w == nil {
		return nil, legacy.ErrCLRNullString
	}
	if textEqual(r.w.Ver, "1") {
		return r.wmlImages(), nil
	}
	x, c := linkLayoutText, linkLayoutConcat
	p := r.w.Parameter2
	if kind == "9" {
		if textEqual(r.w.Width, "0") {
			r.w.Width = x("100%")
		}
		out := c(x("<div id=\"demo\" style=\"overflow:hidden;height:"), linkLayoutNum(height), x(";width:"), r.w.Width, x(";color:#ffffff\"> <table align=\"left\" cellpadding=\"0\" cellspace=\"0\" border=\"0\"><tr><td id=\"demo1\" valign=\"top\"><table border=\"0\" cellpadding=\"0\" cellspacing=\"0\"> <tr> <td> <TABLE cellSpacing=\"0\" cellPadding=\"2\" border=\"0\"> <TBODY><TR align=\"middle\"> "))
		for i := range r.items {
			item := r.item(i)
			out = c(out, x("<td><a href=\""), item.LinkURL, x("\"><img src=\""), item.ImageURL, x("\" alt=\""), item.Title, x("\"/></a></td>"))
		}
		return c(out, x("</TR></TBODY></TABLE></td></tr> </table> </td><td id=\"demo2\" valign=\"top\"></td> </tr> </table> </div> <script type=\"text/javascript\"> var speed=30 \r\ndemo2.innerHTML=demo1.innerHTML  \r\nfunction Marquee(){   \r\nif(demo2.offsetWidth-demo.scrollLeft<=0)    \r\ndemo.scrollLeft-=demo1.offsetWidth    \r\nelse{    \r\ndemo.scrollLeft++    \r\n} \r\n}   \r\nvar MyMar=setInterval(Marquee,speed)    \r\n</script>   \r\n")), nil
	}
	if kind == "11" {
		out := x("<script type=\"text/javascript\" src=\"/NetCSS/TouchSlide.1.1.js\"></script><style type=\"text/css\"> body,  ul, li { margin: 0; padding: 0; list-style: none; vertical-align: middle; font-weight:normal; }img { border:0; margin: 0; padding: 0;   }.slideBox{ position:relative; overflow:hidden; margin:10px auto;  max-width:560px; }.slideBox .hd{ position:absolute; height:28px; line-height:28px; bottom:0; right:0; z-index:1; }.slideBox .hd li{ display:inline-block; width:5px; height:5px; -webkit-border-radius:5px; -moz-border-radius:5px; border-radius:5px; background:#333; text-indent:-9999px; overflow:hidden; margin:0 6px;   }.slideBox .hd li.on{ background:#fff;  }.slideBox .bd{ position:relative; z-index:0; }.slideBox .bd li{ position:relative; text-align:center;  }.slideBox .bd li img{ background:url(/NetImages/loading.gif) center center no-repeat;  vertical-align:top; width:100%;}.slideBox .bd li a{ -webkit-tap-highlight-color:rgba(0,0,0,0);  } .slideBox .bd li .tit{ display:block; width:100%;  position:absolute; bottom:0; text-indent:10px; height:28px; line-height:28px;background:url(/NetImages/focusBg.png) repeat-x; color:#fff;  text-align:left;  }</style><div id=\"slideBox\" class=\"slideBox\"><div class=\"bd\"><ul>")
		for i := range r.items {
			item := r.item(i)
			image := r.image(i, false, true)
			out = c(out, x("<li><a class=\"pic\" href=\""), item.LinkURL, x("\"><img src=\""), image, x("\" alt=\"load\" /></a><a class=\"tit\" href=\"#\">"), item.Title, x("</a></li>"))
		}
		// The original emits both closing ul tags.
		return c(out, x("</ul></ul></div><div class=\"hd\"><ul></ul></div></div><script type=\"text/javascript\">TouchSlide({slideCell:\"#slideBox\",titCell:\".hd ul\",mainCell:\".bd ul\",effect:\"leftLoop\", autoPage:true,autoPlay:true});</script>")), nil
	}
	out := c(x("<style type=\"text/css\"> .container"+kind), p, x(", .container"+kind), p, x(" *{margin:0; padding:0;}.container"+kind), p, x("{width:"), linkLayoutNum(width), x("px; height:"), linkLayoutNum(height), x("px; overflow:hidden;position:relative;}.slider{position:absolute;}.slider li{ list-style:none;display:inline;}.slider img{ width:"), linkLayoutNum(width), x("px; height:"), linkLayoutNum(height), x("px; display:block;}.slider"), p)
	count := int32(len(r.items))
	if r.items != nil {
		out = c(out, x("{width:"), linkLayoutNum(width*count), x("px;}"))
	} else {
		out = c(out, x("{width:320px;}"))
	}
	out = c(out, x(".slider"), p, x(" li{float:left;}"))
	numClass := "num"
	if kind == "10" {
		if r.items == nil {
			return nil, legacy.ErrCLRNullString
		}
		numClass = "numline"
		out = c(out, x(".numline{ position:absolute; right:"), linkLayoutNum(width/2-count*10/2), x("px; bottom:13px;}.numline li{float: left; color: #FF7300; text-align: center; line-height: 16px; width: 10px; height: 16px; font-family: Arial; font-size: 12px; cursor: pointer; overflow: hidden; margin: 3px 1px; border: 0px solid #FF7300; }.numline li.on{ color: #1CA7E1; line-height: 21px; width: 10px; height: 21px; font-size: 16px; margin: 0 1px; border: 0;font-weight: bold;}"))
	} else {
		out = c(out, x(".num{ position:absolute; right:5px; bottom:5px;}.num li{float: left; color: #FF7300; text-align: center; line-height: 16px; width: 16px; height: 16px; font-family: Arial; font-size: 12px; cursor: pointer; overflow: hidden; margin: 3px 1px; border: 1px solid #FF7300; background-color: #fff;}.num li.on{ color: #fff; line-height: 21px; width: 21px; height: 21px; font-size: 16px; margin: 0 1px; border: 0;background-color: #FF7300;font-weight: bold;}"))
	}
	out = c(out, x("</style><div class=\"container"+kind), p, x("\" id=\"idTransformView"), p, x("\"> <ul class=\"slider slider"), p, x("\" id=\"idSlider"), p, x("\">"))
	for i := range r.items {
		item := r.item(i)
		image := r.image(i, false, true)
		out = c(out, x("<li><a href=\""), item.LinkURL, x("\"><img src=\""), image, x("\" alt=\""), item.Title, x("\""))
		if kind == "10" {
			out = c(out, x(" style=\"width:100%\""))
		}
		out = c(out, x("/></a></li>"))
	}
	out = c(out, x("</ul><ul class=\""+numClass+"\" id=\"idNum"), p, x("\">"))
	for i := range r.items {
		value := linkLayoutNum(int32(i) + 1)
		if kind == "10" {
			value = x("●")
		}
		out = c(out, x("<li>"), value, x("</li>"))
	}
	return c(out, x("</ul></div><input type='hidden' id='KL_COUNT"), p, x("' value='"), linkLayoutNum(count), x("'/><input type='hidden' id='KL_COUNT_WITH"), p, x("' value='"), linkLayoutNum(width), x("'/><script type=\"text/javascript\" src=\"/NetCSS/PicAndNum2.js\"></script>")), nil
}

func (r wapLinkPageLayoutRun) renderOther(kind string) (legacy.Text, error) {
	x, c := linkLayoutText, linkLayoutConcat
	out := legacy.Text{}
	for i := range r.items {
		item := r.item(i)
		switch kind {
		case "14", "15":
			class, value := "layout_bbsre", item.BookRe
			if kind == "15" {
				class, value = "layout_bbsht", item.BookClick
			}
			out = c(out, x("<a href=\""), item.LinkURL, x("\">"), item.Title, x("<span class=\""+class+"\">"), value, x("</span></a><br/>"))
		case "16":
			out = c(out, x("<div class=\"news-list \"><h3><a href=\""), item.LinkURL, x("\">"), item.Title, x("</a></h3><p>"), linkLayoutLeft(item.Content, 80), x("</p></div>"))
		case "1000":
			// Link Book_List does not assign id or book_good: their model defaults
			// are 0 and null. The DLL's case has no function==article gate.
			out = c(out, x("<div class=\"line"), linkLayoutNum(int32(i%2+1)), x("\">"), item.Title, x("<br/>&nbsp;<p class=\"right\"><img id=\"show_0\" src=\"/NetImages/good.png\" alt=\"good\" onclick=\"getgood('art0','"), r.articleGoodAction(), x("?type=good&id=0')\" style=\"width:22px;height:22px\"/> <span class=\"xi\" id=\"art0\"></span> &nbsp;&nbsp;&nbsp;&nbsp;<a href=\"sms:?body="), item.Title, x("\"><span class=\"urlbtn2\">发送</span></a></p></div>"))
		}
	}
	if kind == "1000" {
		out = c(out, x("<script type=\"text/javascript\" src=\"/Template/default/js/cookies.js\"></script><script type=\"text/javascript\">\nfunction getgood(messageid,gourl){\nvar ck='KL_'+messageid;\nvar s=getCookie(ck);\nif(s!=null){showBox('已赞');return;}\nmyajax('GET',gourl,messageid);\n}\nfunction fnTrue(num,messageid){\nif(num.length > 0){\n  setCookie2('KL_'+messageid, 'wxcs', 's3600');  document.getElementById(messageid).innerHTML = num;  showBox('  +1  ');}else{\nshowBox('网络问题，提交失败！');}\n}\nfunction fnFalse(messageid){showBox('网络问题，提交失败！');}\n</script>\n"))
	}
	return out, nil
}
