package render

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed assets/visite_index.aspx
var visiteIndexTemplate string

var (
	visiteServerControl = regexp.MustCompile(`(?is)<asp:(Label|TextBox|Button|LinkButton)\b([^>]*?)(?:/>|>.*?</asp:(?:Label|TextBox|Button|LinkButton)\s*>)`)
	visiteControlID     = regexp.MustCompile(`(?i)\bID="([^"]+)"`)
	visitePageDirective = regexp.MustCompile(`(?is)<%@\s*Page\b.*?%>`)
)

type VisiteIndexPage struct {
	VTotal, VNowYear, VNowMonth, VPreMonth string
	VWeek, VToday, VYesterday, StartCount  string
	SiteName, HomeURL, HomeBanzhu          string
	HomeEmail, HomeContent, VStartTime     string
	Online, VTotal2, VTotal1               string
	DateCount, AverageCount, GuessToday    string
	StatisticsDisabled                     bool
	LoadPageTime, StartupMessage           string
}

func VisiteIndex(p VisiteIndexPage) string {
	values := map[string]string{
		"tb_vtotal": p.VTotal, "tb_vnowyear": p.VNowYear, "tb_vnowmonth": p.VNowMonth,
		"tb_vpremonth": p.VPreMonth, "tb_vweek": p.VWeek, "tb_vtoday": p.VToday,
		"tb_vyestaday": p.VYesterday, "tb_startcount": p.StartCount, "tb_sitename": p.SiteName,
		"tb_homeurl": p.HomeURL, "tb_homebanzhu": p.HomeBanzhu, "tb_homeemail": p.HomeEmail,
		"tb_homecontent": p.HomeContent, "vstarttime": p.VStartTime, "fonline": p.Online,
		"vtotal2": p.VTotal2, "vtotal1": p.VTotal1, "vdatecount": p.DateCount,
		"vavercount": p.AverageCount, "vguesstoday": p.GuessToday,
	}
	disabled := map[string]bool{
		"tb_vtotal": true, "tb_vnowyear": true, "tb_vnowmonth": true, "tb_vpremonth": true,
		"tb_vweek": true, "tb_vtoday": true, "tb_vyestaday": true, "tb_startcount": true,
		"vstarttime": true,
	}
	hiddenLabels := map[string]bool{
		"vtotal": true, "vnowyear": true, "vnowmonth": true, "vpremonth": true,
		"vweek": true, "vtoday": true, "vyestaday": true, "startcount": true,
	}
	body := visitePageDirective.ReplaceAllString(visiteIndexTemplate, "")
	body = strings.Replace(body, `<head runat="server">`, `<head>`, 1)
	body = strings.Replace(body, `</head>`, `<style type="text/css">
@media (max-width: 700px) {
    html, body { max-width: 100%; overflow-x: hidden; }
    body { margin: 2px; }
    table { max-width: 100%; }
    table.tableBorder > tbody > tr { display: grid; grid-template-columns: 96px minmax(0, 1fr); width: 100%; }
    table.tableBorder > tbody > tr > td { width: auto !important; min-width: 0; box-sizing: border-box; }
    table.tableBorder input[type="text"] { width: 100% !important; box-sizing: border-box; }
}
</style></head>`, 1)
	body = strings.Replace(body, `<form id="form1" runat="server">`, `<form method="post" action="./index.aspx" id="form1">`, 1)
	body = strings.Replace(body, `<%=loadpagetime %>`, p.LoadPageTime, 1)
	body = visiteServerControl.ReplaceAllStringFunc(body, func(control string) string {
		parts := visiteServerControl.FindStringSubmatch(control)
		idMatch := visiteControlID.FindStringSubmatch(control)
		if len(parts) < 2 || len(idMatch) < 2 {
			return control
		}
		kind, id := strings.ToLower(parts[1]), idMatch[1]
		switch kind {
		case "label":
			if hiddenLabels[id] {
				return ""
			}
			return `<span id="` + id + `" style="color:Black;font-weight:normal;">` + values[id] + `</span>`
		case "textbox":
			result := `<input name="` + id + `" type="text" value="` + visiteAttribute(values[id]) + `" id="` + id + `"`
			if p.StatisticsDisabled && disabled[id] {
				result += ` disabled="disabled" class="aspNetDisabled"`
			}
			if id == "tb_homecontent" {
				result += ` style="height:100px;width:200px;"`
			}
			return result + ` />`
		case "button":
			return `<input type="submit" name="btnSave" value=" 保存更新 " id="btnSave" class="bt" />`
		case "linkbutton":
			return `<a id="LinkButton1" onclick="CheckSave()" href="javascript:__doPostBack('LinkButton1','')"> 保存更新 </a>`
		default:
			return control
		}
	})
	if p.StartupMessage != "" {
		script := `<script language='javascript' defer>alert('` + messageBoxText(p.StartupMessage) + `');</script>`
		body = strings.Replace(body, "</form>", script+"\r\n    </form>", 1)
	}
	return adminCompatible(body)
}

func visiteAttribute(value string) string {
	return strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;").Replace(value)
}

func messageBoxText(value string) string {
	value = strings.ReplaceAll(value, `\`, "/")
	value = strings.ReplaceAll(value, "<br/>", "\n")
	if first, _, ok := strings.Cut(value, "\n"); ok {
		value = first
	}
	return strings.NewReplacer("&", "&amp;", "'", "“", "\r\n", `\n`, `\`, "/", `"`, "“").Replace(value)
}
