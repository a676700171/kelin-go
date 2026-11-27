package render

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

//go:embed assets/visite_system.aspx
var visiteSystemTemplate string

var (
	visiteSystemDirective = regexp.MustCompile(`(?is)<%@.*?%>`)
	visiteSystemList      = regexp.MustCompile(`(?is)<asp:DataList\b.*?</asp:DataList>\s*<webdiyer:AspNetPager\b.*?</webdiyer:AspNetPager>`)
	visiteSystemButton    = regexp.MustCompile(`(?is)<asp:LinkButton\b[^>]*ID="(LinkButton[12])"[^>]*>.*?</asp:LinkButton>`)
)

type VisiteSystemPage struct {
	Items        []repository.VisitStat
	Total        int64
	LoadPageTime string
}

func VisiteSystem(p VisiteSystemPage) string {
	body := visiteSystemDirective.ReplaceAllString(visiteSystemTemplate, "")
	body = strings.Replace(body, `<head runat="server">`, `<head>`, 1)
	body = strings.Replace(body, `<form id="form1" runat="server">`, `<form method="get" action="./fysystem.aspx" id="form1">`, 1)
	body = strings.Replace(body, `<%=total %>`, strconv.FormatInt(p.Total, 10), 1)
	body = strings.Replace(body, `<%=loadpagetime %>`, p.LoadPageTime, 1)
	body = visiteSystemButton.ReplaceAllStringFunc(body, func(control string) string {
		match := visiteSystemButton.FindStringSubmatch(control)
		if len(match) == 2 && match[1] == "LinkButton2" {
			return `<a id="LinkButton2" class="bt" href="?view=browser">按浏览器统计</a>`
		}
		return `<a id="LinkButton1" class="bt" href="?view=system">按操作系统统计</a>`
	})
	body = visiteSystemList.ReplaceAllString(body, renderSystemStats(p))
	return adminCompatible(body)
}

func renderSystemStats(p VisiteSystemPage) string {
	denominator := p.Total
	if denominator == 0 {
		denominator = 1
	}
	var out strings.Builder
	out.WriteString(`<table id="tblManageRanks" class="tableBorder" cellspacing="1" cellpadding="3" border="0" width="100%">`)
	out.WriteString(`<tr><td class="column" width="160px">操作系统/浏览器</td><td class="column" width="80px">访问人数</td><td class="column">比例图--报表</td></tr>`)
	for i, item := range p.Items {
		className := "f"
		if i%2 == 1 {
			className = "fh"
		}
		count := strconv.FormatInt(item.Count, 10)
		percent := float64(item.Count) / float64(denominator) * 100
		out.WriteString(`<tr><td class="` + className + `">` + item.Value + `</td><td class="` + className + `">` + count + `</td>`)
		out.WriteString(`<td class="` + className + `"><img src="image/b3.gif" width="` + count + `" height="10px" /> ` + fmt.Sprintf("%.2f", percent) + ` %</td></tr>`)
	}
	out.WriteString(`<tr><td class="column"></td><td class="column"></td><td class="column"></td></tr></table>`)
	return out.String()
}
