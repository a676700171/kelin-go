package render

import (
	_ "embed"
	"strings"
)

//go:embed assets/admin_count_tree.html
var adminCountTreeHTML string

func AdminCountTree() string {
	return adminCountTreeHTML
}

func AdminCountTreeEnhanced() string {
	body := adminCountTreeHTML
	style := `<style type="text/css">
html, body, form { height: 100%; margin: 0; overflow: hidden; }
#Table1, #Table1 > tbody { display: block; width: 100%; height: calc(100vh - 28px); }
#Table1 > tbody > tr { display: flex; width: 100%; height: 100%; }
#Table1 .stats-nav { flex: 0 0 180px; height: 100% !important; overflow: auto; box-sizing: border-box; }
#Table1 .stats-content { flex: 1 1 auto; min-width: 0; height: 100%; padding: 0; }
#iframe { display: block; width: 100%; height: 100%; border: 0; }
.stats-mobile-nav { display: none; padding: 6px; background: #DDEEFF; border: 1px solid #7FCAFE; }
.stats-mobile-nav select { width: 100%; height: 30px; }
@media (max-width: 700px) {
    .stats-mobile-nav { display: block; }
    #Table1, #Table1 > tbody { height: calc(100vh - 68px); }
    #Table1 > tbody > tr > .stats-nav { display: none; }
    #Table1 > tbody > tr > .stats-content { width: 100%; height: 100%; }
}
</style>`
	mobile := `<div class="stats-mobile-nav">
<select aria-label="流量统计页面" onchange="gourl(this.value,'1278','1000')">
<option value="index.aspx">统计概况</option><option value="fydetal.aspx">详细统计</option>
<option value="fymonth.aspx">年统计</option><option value="fyday.aspx">月统计</option>
<option value="fyweek.aspx">周统计</option><option value="fyhour.aspx">日统计</option>
<option value="fysystem.aspx">终端统计</option><option value="fydetal.aspx">当前在线</option>
<option value="/admin/ClassTree.aspx">栏目统计</option><option value="systemindex.aspx">总系统统计</option>
<option value="fydetal.aspx?alls=yes">总详细统计</option>
</select></div>`
	body = strings.Replace(body, `</head>`, `<meta name="viewport" content="width=device-width, initial-scale=1" />`+style+`</head>`, 1)
	body = strings.Replace(body, `<div class="txt4">`, `<div class="txt4">`+mobile, 1)
	body = strings.Replace(body, `<td style="word-wrap: break-word; width: 180px; height: 520px;"`, `<td class="stats-nav" style="word-wrap: break-word; width: 180px; height: 520px;"`, 1)
	body = strings.Replace(body, `<td colspan="4" valign="top" align="left">`, `<td class="stats-content" colspan="4" valign="top" align="left">`, 1)
	return adminCompatible(body)
}
