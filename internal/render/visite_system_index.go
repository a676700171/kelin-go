package render

import (
	_ "embed"
	"strings"
)

//go:embed assets/visite_system_index.aspx
var visiteSystemIndexTemplate string

type VisiteSystemIndexPage struct {
	VTotal, VTotal1, VNowYear, VNowMonth string
	VPreMonth, VWeek, VToday, VYesterday string
	AverageCount, Online, StartCount     string
	VTotal2, VStartTime, DateCount       string
	GuessToday, LoadPageTime             string
}

func VisiteSystemIndex(p VisiteSystemIndexPage) string {
	values := map[string]string{
		"vtotal": p.VTotal, "vtotal1": p.VTotal1, "vnowyear": p.VNowYear,
		"vnowmonth": p.VNowMonth, "vpremonth": p.VPreMonth, "vweek": p.VWeek,
		"vtoday": p.VToday, "vyestaday": p.VYesterday, "vavercount": p.AverageCount,
		"fonline": p.Online, "startcount": p.StartCount, "vtotal2": p.VTotal2,
		"vstarttime": p.VStartTime, "vdatecount": p.DateCount, "vguesstoday": p.GuessToday,
	}
	body := visitePageDirective.ReplaceAllString(visiteSystemIndexTemplate, "")
	body = strings.Replace(body, `<head runat="server">`, `<head>`, 1)
	body = strings.Replace(body, `<form id="form1" runat="server">`, `<form method="post" action="./systemindex.aspx" id="form1">`, 1)
	body = strings.Replace(body, `<%=loadpagetime %>`, p.LoadPageTime, 1)
	body = visiteServerControl.ReplaceAllStringFunc(body, func(control string) string {
		idMatch := visiteControlID.FindStringSubmatch(control)
		if len(idMatch) < 2 {
			return control
		}
		id := idMatch[1]
		return `<span id="` + id + `">` + visiteAttribute(values[id]) + `</span>`
	})
	return adminCompatible(body)
}
