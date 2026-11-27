package render

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

//go:embed assets/visite_month.aspx
var visiteMonthTemplate string

var (
	visiteMonthDirective = regexp.MustCompile(`(?is)<%@.*?%>`)
	visiteMonthList      = regexp.MustCompile(`(?is)<asp:DataList\b.*?</asp:DataList>\s*<webdiyer:aspnetpager\b.*?</webdiyer:aspnetpager>`)
	visiteMonthButton    = regexp.MustCompile(`(?is)<asp:LinkButton\b[^>]*ID="(LinkButton[12])"[^>]*>.*?</asp:LinkButton>`)
)

type VisiteMonthPage struct {
	Items []repository.VisitStat
	Total int64
	All   bool
}

func VisiteMonth(p VisiteMonthPage) string {
	body := visiteMonthDirective.ReplaceAllString(visiteMonthTemplate, "")
	body = strings.Replace(body, `<head runat="server">`, `<head>`, 1)
	body = strings.Replace(body, `<form id="form1" runat="server">`, `<form method="get" action="./fymonth.aspx" id="form1">`, 1)
	body = strings.Replace(body, `<%=total %>`, strconv.FormatInt(p.Total, 10), 1)
	body = visiteMonthButton.ReplaceAllStringFunc(body, func(control string) string {
		match := visiteMonthButton.FindStringSubmatch(control)
		if len(match) == 2 && match[1] == "LinkButton2" {
			return `<a id="LinkButton2" class="bt" href="?scope=all"> 所有年份统计 </a>`
		}
		return `<a id="LinkButton1" class="bt" href="?scope=current"> 当前年份统计 </a>`
	})
	body = visiteMonthList.ReplaceAllString(body, renderMonthStats(p))
	return adminCompatible(body)
}

func renderMonthStats(p VisiteMonthPage) string {
	denominator := p.Total
	if denominator == 0 {
		denominator = 1
	}
	var out strings.Builder
	out.WriteString(`<table id="tblManageRanks" class="tableBorder" cellspacing="1" cellpadding="3" border="0" width="100%">`)
	out.WriteString(`<tr><td class="column" width="100px">月份</td><td class="column" width="120px">访问人数</td><td class="column" width="460px">比例图--报表</td></tr>`)
	for i, item := range p.Items {
		className := "f"
		if i%2 == 1 {
			className = "fh"
		}
		percent := float64(item.Count) / float64(denominator) * 100
		out.WriteString(`<tr><td class="` + className + `">` + item.Label + `</td><td class="` + className + `">` + strconv.FormatInt(item.Count, 10) + `</td>`)
		out.WriteString(`<td class="` + className + `"><img src="image/b3.gif" width="` + strconv.FormatInt(item.Count, 10) + `" height="10px" /> ` + fmt.Sprintf("%.2f", percent) + ` %</td></tr>`)
	}
	out.WriteString(`<tr><td class="column"></td><td class="column"></td><td class="column"></td></tr></table>`)
	return out.String()
}
