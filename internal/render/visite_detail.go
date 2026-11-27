package render

import (
	_ "embed"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/repository"
)

//go:embed assets/visite_detail.aspx
var visiteDetailTemplate string

var (
	visiteDetailDirective = regexp.MustCompile(`(?is)<%@.*?%>`)
	visiteDetailCode      = regexp.MustCompile(`(?is)<%\s*if\s*\(KL_DelOnlineTime.*?%>`)
	visiteDetailList      = regexp.MustCompile(`(?is)<asp:DataList\b.*?</asp:DataList>\s*<webdiyer:AspNetPager\b.*?</webdiyer:AspNetPager>`)
)

type VisiteDetailPage struct {
	Items         []repository.VisitDetail
	Total, Page   int
	PageSize      int
	OnlineMinutes string
	LoadPageTime  string
	All           bool
}

func VisiteDetail(p VisiteDetailPage) string {
	body := visiteDetailDirective.ReplaceAllString(visiteDetailTemplate, "")
	body = visiteDetailCode.ReplaceAllString(body, "")
	body = strings.Replace(body, `<head runat="server">`, `<head>`, 1)
	body = strings.Replace(body, `<form id="form1" runat="server">`, `<form method="post" action="./fydetal.aspx" id="form1">`, 1)
	body = strings.Replace(body, `<%=loadpagetime %>`, p.LoadPageTime, 1)
	body = visiteDetailList.ReplaceAllString(body, renderVisitDetailList(p))
	return adminCompatible(body)
}

func renderVisitDetailList(p VisiteDetailPage) string {
	var out strings.Builder
	out.WriteString(`<table id="tblManageRanks" class="tableBorder" cellspacing="1" cellpadding="3" border="0" width="100%"><tbody>`)
	out.WriteString(`<tr><td class="column" colspan="5" align="center">详细记录(只显示当前本站`)
	out.WriteString(p.OnlineMinutes)
	out.WriteString(`分钟内在线记录，在web.config中配置)</td></tr>`)
	out.WriteString(`<tr><td class="column" width="165px">时间</td><td class="column">操作系统</td><td class="column">浏览器</td><td class="column" width="130px">来访IP</td><td class="column">来源地址</td></tr>`)
	for i, item := range p.Items {
		className := "f"
		if i%2 == 1 {
			className = "fh"
		}
		out.WriteString(`<tr><td class="` + className + `">` + legacyVisitTime(item.Time) + `</td>`)
		out.WriteString(`<td class="` + className + `">` + item.Windows + `</td>`)
		out.WriteString(`<td class="` + className + `">` + item.System + `</td>`)
		out.WriteString(`<td class="` + className + `">` + item.IP + `</td>`)
		out.WriteString(`<td class="` + className + `"><a href='` + item.URL + `' target="_blank">` + item.URL + `</a></td></tr>`)
	}
	out.WriteString(`<tr><td class="column"></td><td class="column"></td><td class="column"></td><td class="column"></td><td class="column"></td></tr></tbody></table>`)
	if p.Total > p.PageSize && p.PageSize > 0 {
		pages := (p.Total + p.PageSize - 1) / p.PageSize
		out.WriteString(`<div class="pager">`)
		for page := 1; page <= pages; page++ {
			if page == p.Page {
				out.WriteString(`<span>` + strconv.Itoa(page) + `</span> `)
				continue
			}
			href := "?page=" + strconv.Itoa(page)
			if p.All {
				href += "&alls=yes"
			}
			out.WriteString(`<a href="` + href + `">` + strconv.Itoa(page) + `</a> `)
		}
		out.WriteString(`</div>`)
	}
	return out.String()
}

func legacyVisitTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return fmt.Sprintf("%d/%d/%d %d:%02d:%02d", value.Year(), value.Month(), value.Day(), value.Hour(), value.Minute(), value.Second())
}
