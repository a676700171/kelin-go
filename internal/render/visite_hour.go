package render

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

//go:embed assets/visite_hour.aspx
var visiteHourTemplate string

var (
	visiteHourDirective = regexp.MustCompile(`(?is)<%@.*?%>`)
	visiteHourList      = regexp.MustCompile(`(?is)<asp:DataList\b.*?</asp:DataList>\s*<webdiyer:AspNetPager\b.*?</webdiyer:AspNetPager>`)
	visiteHourButton    = regexp.MustCompile(`(?is)<asp:LinkButton\b[^>]*ID="(LinkButton[12])"[^>]*>.*?</asp:LinkButton>`)
)

type VisiteHourPage struct {
	Items        []repository.VisitStat
	Total        int64
	LoadPageTime string
}

func VisiteHour(p VisiteHourPage) string {
	body := visiteHourDirective.ReplaceAllString(visiteHourTemplate, "")
	body = strings.Replace(body, `<head runat="server">`, `<head>`, 1)
	body = strings.Replace(body, `<form id="form1" runat="server">`, `<form method="get" action="./fyhour.aspx" id="form1">`, 1)
	body = strings.Replace(body, `<%=total %>`, strconv.FormatInt(p.Total, 10), 1)
	body = strings.Replace(body, `<%=loadpagetime %>`, p.LoadPageTime, 1)
	body = visiteHourButton.ReplaceAllStringFunc(body, func(control string) string {
		match := visiteHourButton.FindStringSubmatch(control)
		if len(match) == 2 && match[1] == "LinkButton2" {
			return `<a id="LinkButton2" class="bt" href="?scope=all">所有按时段统计</a>`
		}
		return `<a id="LinkButton1" class="bt" href="?scope=current">当天按时段统计</a>`
	})
	body = visiteHourList.ReplaceAllString(body, renderHourStats(p))
	return adminCompatible(body)
}

func renderHourStats(p VisiteHourPage) string {
	denominator := p.Total
	if denominator == 0 {
		denominator = 1
	}
	var out strings.Builder
	out.WriteString(`<table id="tblManageRanks" class="tableBorder" cellspacing="1" cellpadding="3" border="0" width="100%">`)
	out.WriteString(`<tr><td class="column" width="100px">小时</td><td class="column" width="120px">访问人数</td><td class="column" width="460px">比例图--报表</td></tr>`)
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
