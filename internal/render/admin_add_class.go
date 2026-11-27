package render

import (
	_ "embed"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

//go:embed assets/admin_add_class.aspx
var adminAddClassTemplate string

type AdminAddClassPage struct {
	First, Second, ParentName, ParentID, SiteID, SID, Javascript string
	Stat, Message, BackURL, RefreshJump                          string
}

func ClassOptionMarkup(categories []repository.ClassCategory, templates []repository.ClassTemplate, submittedType string) (string, string, string, error) {
	var first, second, script strings.Builder
	for _, c := range categories {
		id := strconv.FormatInt(c.ID, 10)
		first.WriteString("<option value='" + id + "' ")
		if id == submittedType {
			first.WriteString("selected>")
		} else {
			first.WriteString(">")
		}
		first.WriteString(c.Name + "</option> ")
	}
	if len(templates) > 0 && len(categories) == 0 {
		return "", "", "", errors.New("original DataTable.Select category is empty")
	}
	for i, item := range templates {
		category := ""
		if item.Category.Valid {
			category = strconv.FormatInt(item.Category.Int64, 10)
		}
		id := strconv.FormatInt(item.ID, 10)
		script.WriteString("subcat[" + strconv.Itoa(i) + "] = new Array('" + item.Name.String + "','" + category + "','" + id + "');")
		if item.Category.Valid && len(categories) > 0 && item.Category.Int64 == categories[0].ID {
			second.WriteString("<option selected value='" + id + "'>" + item.Name.String + "</option>")
		}
	}
	return first.String(), second.String(), script.String(), nil
}

var addClassBack = regexp.MustCompile(`(?s)<%if \(backurl != ""\)\s*\{%>(.*?)<%}\s*%>`)
var addClassInline = regexp.MustCompile(`(?s)<%@.*?%>|<%(.*?)%>`)

func AdminAddClass(p AdminAddClassPage) string {
	body := addClassBack.ReplaceAllStringFunc(adminAddClassTemplate, func(block string) string {
		if p.BackURL == "" {
			return ""
		}
		return addClassBack.FindStringSubmatch(block)[1]
	})
	values := map[string]string{"strFirst": p.First, "strSecond": p.Second, "strCN": p.ParentName, "strClassID": p.ParentID, "strUserId": p.SiteID, "strJavascript": p.Javascript, "backurl": p.BackURL, "base.SiteId": p.SiteID, "base.SID": p.SID}
	return addClassInline.ReplaceAllStringFunc(body, func(block string) string {
		if strings.HasPrefix(block, "<%@") {
			return ""
		}
		code := addClassInline.FindStringSubmatch(block)[1]
		if strings.HasPrefix(code, "=") {
			return values[strings.TrimSpace(code[1:])]
		}
		if p.Stat == "1" {
			if p.RefreshJump == "class" {
				return "alert('" + p.Message + "');window.opener.location.reload();"
			}
			return "alert('" + p.Message + "');window.parent.preview1.location.reload();"
		}
		if p.Stat == "2" {
			return "alert('" + p.Message + "');window.history.back();"
		}
		return ""
	})
}

func AdminAddClassEnhanced(p AdminAddClassPage) string {
	body := adminCompatible(AdminAddClass(p))
	body = strings.Replace(body, `<meta http-equiv="Content-Type" content="text/html; charset=gb2312">`, `<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`, 1)
	body = strings.Replace(body, `<form name="Form1" action="addClass.aspx" method="post">`, `<form name="Form1" action="addClass.aspx" method="post" accept-charset="utf-8">`, 1)
	body = strings.ReplaceAll(body, `document.all("panel")`, `document.getElementById("panel")`)
	body = strings.Replace(body, `function gosubmit() {`, `function gosubmit() { var Form1 = document.forms.namedItem("Form1");`, 1)
	body = strings.Replace(body, `function showclass() {`, `function showclass() { alert("上级栏目选择窗口正在接入；目前可从栏目树进入对应上级栏目后新增。"); return;`, 1)
	body = strings.Replace(body, `function showID() {`, `function showID() { alert("会员身份列表正在接入；目前可填写原会员身份ID。"); return;`, 1)
	return strings.Replace(body, "</head>", `<style>
body { margin:0; }
form input:not([type=radio]):not([type=hidden]),form select { max-width:100%;box-sizing:border-box; }
@media(max-width:700px) {
  form > table, form > table > tbody, form > table > tbody > tr { display:block;width:100%; }
  form > table > tbody > tr > td { display:block;width:100%!important;box-sizing:border-box;text-align:left;padding:6px 10px;height:auto;overflow-wrap:anywhere; }
  form > table > tbody > tr.title > td { min-height:2px;padding:0; }
  form > table > tbody > tr:not(.title) > td:first-child { font-weight:bold; }
  form input.input,form select { width:100%;margin:3px 0; }
  .bt { min-height:36px; }
}
</style></head>`, 1)
}
