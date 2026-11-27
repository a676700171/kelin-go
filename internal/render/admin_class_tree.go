package render

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/repository"
)

//go:embed assets/admin_class_tree.aspx
var adminClassTreeTemplate string

//go:embed assets/class_grid.json
var classGridStructureJSON []byte

//go:embed assets/class_pager.json
var classPagerStructureJSON []byte

var classPagerStructure = func() struct{ Empty, Prefix, Suffix string } {
	var s struct{ Empty, Prefix, Suffix string }
	if err := json.Unmarshal(classPagerStructureJSON, &s); err != nil {
		panic(err)
	}
	return s
}()

var classGridStructure = func() struct{ Empty, Prefix, Even, Odd, Suffix string } {
	var s struct{ Empty, Prefix, Even, Odd, Suffix string }
	if err := json.Unmarshal(classGridStructureJSON, &s); err != nil {
		panic(err)
	}
	return s
}()

var classTreeDirectives = regexp.MustCompile(`(?is)<%@.*?%>|<%\s*Session\["reflashJump"\].*?%>`)
var classTreeGrid = regexp.MustCompile(`(?is)<asp:DataGrid\b.*?</asp:DataGrid>`)
var classTreePager = regexp.MustCompile(`(?is)<webdiyer:AspNetPager\b.*?</webdiyer:AspNetPager>`)
var classTreeTextBox = regexp.MustCompile(`(?is)<asp:TextBox\b([^>]*?)>\s*</asp:TextBox>`)
var classTreeButton = regexp.MustCompile(`(?is)<asp:Button\b([^>]*?)(?:/>|>\s*</asp:Button>)`)
var classTreeAttr = regexp.MustCompile(`(?i)([a-z_][a-z0-9_-]*)=["']([^"']*)["']`)

type AdminClassTreePage struct {
	Tree, Items                             []repository.ClassTreeRow
	SiteID, ParentID, LoadPageTime, Command string
	Page, PageSize, Total                   int
}

func RenderClassGrid(items []repository.ClassTreeRow, page, pageSize int) string {
	if len(items) == 0 {
		return classGridStructure.Empty
	}
	var out strings.Builder
	out.WriteString(classGridStructure.Prefix)
	for i, item := range items {
		row := classGridStructure.Even
		if i%2 != 0 {
			row = classGridStructure.Odd
		}
		rank, hits, created := "", "", ""
		if item.Rank.Valid {
			rank = strconv.FormatInt(item.Rank.Int64, 10)
		}
		if item.Hits.Valid {
			hits = strconv.FormatInt(item.Hits.Int64, 10)
		}
		if item.Created.Valid {
			created = legacyVisitTime(item.Created.Time)
		}
		out.WriteString(strings.NewReplacer("{{CLASS_ID}}", strconv.FormatInt(item.ID, 10), "{{CLASSNAME}}", item.Name.String, "{{TYPENAME}}", item.TypeName.String, "{{RANK}}", rank, "{{HITS}}", hits, "{{CREATED}}", created, "{{SEQUENCE}}", strconv.Itoa(i+1+pageSize*(page-1))).Replace(row))
	}
	out.WriteString(classGridStructure.Suffix)
	return out.String()
}

func AdminClassTree(p AdminClassTreePage) string {
	body := classTreeDirectives.ReplaceAllString(adminClassTreeTemplate, "")
	body = strings.Replace(body, `<head runat="server">`, `<head>`, 1)
	body = strings.Replace(body, `<form id="form1" runat="server">`, `<form method="post" action="ClassTree.aspx`+classTreeQuery(p.ParentID)+`" id="form1">`, 1)
	var tree strings.Builder
	for _, row := range p.Tree {
		parent := ""
		if row.Parent.Valid {
			parent = strconv.FormatInt(row.Parent.Int64, 10)
		}
		id := strconv.FormatInt(row.ID, 10)
		tree.WriteString("d.add('" + id + "','" + parent + "','" + row.Name.String + "','ClassTree.aspx?classid=" + id + "&childid=" + parent + "');\n")
	}
	body = strings.NewReplacer("<%=strJavascript %>", tree.String(), "<% =childid%>", p.ParentID, "<%=childid %>", p.ParentID, "<%=base.SiteId %>", p.SiteID, "<%=strCommandType%>", p.Command, "<%=loadpagetime %>", p.LoadPageTime).Replace(body)
	// Use callback replacement: native DataGrid postback IDs contain $, which
	// regexp replacement strings would otherwise treat as capture references.
	body = classTreeGrid.ReplaceAllStringFunc(body, func(string) string { return RenderClassGrid(p.Items, p.Page, p.PageSize) })
	body = classTreePager.ReplaceAllStringFunc(body, func(string) string { return classTreePageLinks(p) })
	body = classTreeTextBox.ReplaceAllStringFunc(body, func(source string) string {
		attrs := classAttributes(source)
		id, width := attrs["id"], attrs["width"]
		value := ""
		if id == "tb_page" {
			value = strconv.Itoa(p.Page)
		}
		if id == "tb_pagecount" {
			value = strconv.Itoa(p.PageSize)
		}
		return `<input name="` + id + `" type="text" value="` + value + `" id="` + id + `" style="width:` + width + `;" />`
	})
	body = classTreeButton.ReplaceAllStringFunc(body, func(source string) string {
		attrs := classAttributes(source)
		style := ""
		if attrs["width"] != "" {
			style = ` style="width:` + attrs["width"] + `px;"`
		}
		return `<input type="submit" name="` + attrs["id"] + `" value="` + attrs["text"] + `" id="` + attrs["id"] + `" class="` + attrs["cssclass"] + `"` + style + ` />`
	})
	return body
}

func classAttributes(source string) map[string]string {
	attrs := make(map[string]string)
	for _, m := range classTreeAttr.FindAllStringSubmatch(source, -1) {
		attrs[strings.ToLower(m[1])] = m[2]
	}
	return attrs
}

func classTreeQuery(parent string) string {
	query := url.Values{}
	if parent != "" && parent != "0" {
		query.Set("classid", parent)
	}
	if len(query) == 0 {
		return ""
	}
	return "?" + query.Encode()
}

func classTreePageLinks(p AdminClassTreePage) string {
	if p.Total == 0 {
		return classPagerStructure.Empty
	}
	var out strings.Builder
	out.WriteString(classPagerStructure.Prefix)
	pages := (p.Total + p.PageSize - 1) / p.PageSize
	pageIndex := min(pages, max(1, p.Page))
	out.WriteString("共" + strconv.Itoa(p.Total) + "条记录！共" + strconv.Itoa(pages) + "页，第" + strconv.Itoa(pageIndex) + "页，每页" + strconv.Itoa(p.PageSize) + "条。&nbsp;&nbsp;&nbsp;&nbsp;")
	link := func(page int, label string) string {
		return `<a class href="javascript:__doPostBack(&#39;AspNetPager1&#39;,&#39;` + strconv.Itoa(page) + `&#39;)">` + label + `</a>`
	}
	button := func(page int, label string, disabled bool) {
		if disabled {
			out.WriteString(`<a disabled="true">` + label + `</a>`)
		} else {
			out.WriteString(link(page, label))
		}
		out.WriteString("&nbsp;&nbsp;")
	}
	button(1, `<font face="webdings">9</font>`, pageIndex <= 1)
	button(pageIndex-1, `<font face="webdings">3</font>`, pageIndex <= 1)
	first := (pageIndex - 1) / 10 * 10
	last := min(first+10, pages)
	if pageIndex > 10 {
		out.WriteString(link(first, "...") + "&nbsp;")
	}
	for page := first + 1; page <= last; page++ {
		if page == pageIndex {
			out.WriteString(`<font color="Red"><b>` + strconv.Itoa(page) + `</b></font>`)
		} else {
			out.WriteString(link(page, strconv.Itoa(page)))
		}
		out.WriteString("&nbsp;")
	}
	if pages > 10 && last < pages {
		out.WriteString(link(last+1, "..."))
	}
	out.WriteString("&nbsp;&nbsp;")
	button(pageIndex+1, `<font face="webdings">4</font>`, pageIndex >= pages)
	button(pages, `<font face="webdings">:</font>`, pageIndex >= pages)
	if pages >= 30 {
		out.WriteString(`&nbsp;&nbsp;&nbsp;&nbsp;<input type="text" value="" name="AspNetPager1_input" style="width:30px;" /><input type="Submit" value="GO" name="AspNetPager1" onclick="return docheck(document.all[&#39;AspNetPager1_input&#39;])" />`)
	}
	out.WriteString("&nbsp;&nbsp;&nbsp;&nbsp;" + classPagerStructure.Suffix)
	return out.String()
}

func AdminClassTreeEnhanced(p AdminClassTreePage) string {
	body := adminCompatible(AdminClassTree(p))
	body = strings.Replace(body, `<form method="post"`, `<div class="migration-status" role="status">栏目树、列表和新增栏目已接入。查询、排序、翻页、修改、删除正在接入，暂不可提交。</div><form method="post"`, 1)
	// Incomplete controls are visibly disabled only in the preview adapter;
	// the recovered original rendering remains separately testable.
	body = regexp.MustCompile(`(?i)<input\b([^>]*\btype="(?:button|submit|checkbox)"[^>]*)>`).ReplaceAllStringFunc(body, func(tag string) string {
		if strings.Contains(tag, "window.history.back()") || strings.Contains(tag, "addClass.aspx") {
			return tag
		}
		return strings.Replace(tag, "<input", "<input disabled", 1)
	})
	body = regexp.MustCompile(`(?i)<a\b([^>]*\bhref="javascript:__doPostBack[^"]*"[^>]*)>`).ReplaceAllString(body, `<a aria-disabled="true" class="migration-pending">`)
	body = strings.Replace(body, `<meta http-equiv="Content-Type" content="text/html; charset=gb2312" />`, `<meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">`, 1)
	return strings.Replace(body, "</head>", `<style>
body { margin:0; }
.migration-status { padding:10px 14px;color:#5e4508;background:#fff4d5;border-bottom:1px solid #dfce94;font-size:13px;line-height:1.6; }
.migration-pending { color:#666;cursor:default; }
#Table1 > tbody > tr:first-child > td:first-child { width:180px; }
#Table1 > tbody > tr:first-child > td:last-child { min-width:0; }
@media(max-width:700px) {
  form > table > tbody > tr > td > table, .TABLE6 { table-layout:fixed; }
  #Table1, #Table1 > tbody { display:block;width:100%; }
  #Table1 > tbody > tr:first-child, #Table1 > tbody > tr:first-child > td { display:block;width:100%;box-sizing:border-box; }
  #Table1 > tbody > tr:first-child > td:first-child, #Table1 > tbody > tr:first-child > td:last-child { width:100%!important; }
  #Table1 > tbody > tr:first-child > td:last-child { overflow-x:auto;max-width:100%; }
  #tblManageRanks .fh { display:block;width:auto!important; }
}
</style></head>`, 1)
}
