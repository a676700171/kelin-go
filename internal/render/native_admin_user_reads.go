package render

import (
	_ "embed"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

const nativeAdminUserReadPath = "/admin/usermanage.html"

const nativeAdminUserReadStyles = `<style>
body.native-user-read-page{box-sizing:border-box;min-width:0}
.native-user-read{width:100%;min-width:0}
.native-user-read table{max-width:100%}
.native-user-read form{margin:0}
.native-user-read-query-row{line-height:36px}
.native-user-read-query-row label{display:inline-block;white-space:nowrap;margin-right:3px}
.native-user-read input[type=text],.native-user-read select{box-sizing:border-box;max-width:100%;height:32px;font-size:12px;vertical-align:middle}
.native-user-read .bt{box-sizing:border-box;height:32px;min-height:32px;max-width:100%;vertical-align:middle}
.native-user-read-toolbar{line-height:36px}
.native-user-read-toolbar .bt{margin-right:3px}
.native-user-read-disabled-link{color:#68778a;text-decoration:underline;cursor:not-allowed}
.native-user-read-pagination{line-height:36px}
.native-user-read-pagination a{margin-right:6px}
.native-user-read-table-wrap{display:block;width:100%;max-width:100%;min-width:0;overflow-x:auto;overscroll-behavior-x:contain}
.native-user-read-table{width:100%;font-size:9pt}
/* Keep all 15 columns legible in the existing horizontal-scroll region. */
.native-user-read .native-user-read-table{min-width:1080px;max-width:none}
.native-user-read-table th,.native-user-read-table td{padding:3px;vertical-align:top}
.native-user-read-table th{background-color:#78ABDE;background-image:url(/netimages/tab.gif);background-repeat:repeat-x;color:black;font-weight:bold;font-size:9pt}
.native-user-read-table tbody tr{background:#DDEEFF}
.native-user-read-table tbody tr:nth-child(even){background:white}
.native-user-read-table .native-user-read-person{white-space:normal;overflow-wrap:anywhere}
.native-user-read-table .native-user-read-empty{white-space:normal;text-align:center}
.native-user-read-warning{color:red;overflow-wrap:anywhere}
.native-user-read-time{text-align:center}
.native-user-read-alert{padding:10px;border:1px solid #c44141;background:#fff2f2;color:#8d2020}
.native-user-read-null{color:#7b8591}
</style>`

// Scope and capabilities come from the admitted native producer. Display never
// infers a writer from an actor role, a visible target, or a successful read.
type NativeAdminUserReadScope struct {
	ActorRole           string
	UserDeleteToken     string
	SiteID              int64
	Feedback            string
	ElapsedMilliseconds *int64
	Navigation          map[string]NativeAdminUserReadNavigation
	RowLinks            map[int64]NativeAdminUserReadRowLinks
	AccessExpiry        map[int64]string
}

type NativeAdminUserReadNavigation struct {
	URL                string
	SelectionParameter string
	SingleSelection    bool
}

type NativeAdminUserReadRowLinks struct {
	UserURL, SiteURL, DetailsURL string
	RMBAdjustURL, RMBLogURL      string
	MoneyAdjustURL, MoneyLogURL  string
}

//go:embed assets/native_admin_user_delete_button.js
var nativeAdminUserDeleteButtonScript string

const nativeAdminUserReadSelectionScript = `<script>
(function(){
  var root=document.querySelector('.native-user-read');
  if(!root)return;
  var form=root.querySelector('#form1');
  if(!form)return;
  var all=root.querySelector('#chkAll');
  var rows=Array.prototype.slice.call(root.querySelectorAll('input[name="chkSelect"]'));
  var command=form.elements.namedItem('CommandType');
  var selection=form.elements.namedItem('hidHangBiaoShis');
  var csrf=form.elements.namedItem('csrf');
  var index=root.querySelector('#native-user-page-index');
  var page=form.elements.namedItem('tb_page');
  var search=root.querySelector('#bt_DoSearch');
  var go=root.querySelector('#bt_go');
  function selectedRows(){return rows.filter(function(row){return row.checked;});}
  function sync(){if(all)all.checked=rows.length>0&&rows.every(function(row){return row.checked;});}
  if(all)all.addEventListener('change',function(){rows.forEach(function(row){row.checked=all.checked;});});
  rows.forEach(function(row){row.addEventListener('change',sync);});
  function readSubmit(submitter){
    form.method='get';
    command.disabled=true;selection.disabled=true;csrf.disabled=true;
    if(all)all.disabled=true;
    rows.forEach(function(row){row.disabled=true;});
    if(submitter===search&&page)page.value=form.getAttribute('data-user-page');
  }
  form.addEventListener('submit',function(event){readSubmit(event.submitter);});
  function submitRead(submitter){
    if(form.requestSubmit)form.requestSubmit(submitter);
    else{readSubmit(submitter);form.submit();}
  }
  if(index&&page)index.addEventListener('change',function(){
    page.value=index.value;submitRead(go);
  });
  form.addEventListener('keydown',function(event){
    if(event.key!=='Enter'||event.target.tagName!=='INPUT'||event.target.type!=='text')return;
    event.preventDefault();
    submitRead(event.target.name==='tb_page'||event.target.name==='tb_pagecount'?go:search);
  });
  root.querySelectorAll('[data-user-command]').forEach(function(button){
    button.addEventListener('click',function(){
      if(button.disabled||!csrf.value)return;
      var chosen=selectedRows();
      var locking=button.getAttribute('data-user-command')==='Lock';
      if(!chosen.length){window.alert(locking?'请选择需要锁定的用户！':'请选择需要解锁的用户！');return;}
      if(!window.confirm(locking?'确认要锁定的所选用户，否则选择取消?':'确认要解锁的所选用户，否则选择取消?'))return;
      // Preserve DOM order and duplicate entries; the server owns partial effects.
      selection.value=chosen.map(function(row){return row.value;}).join(',');
      command.value=locking?'Lock':'UnLock';
      command.disabled=false;selection.disabled=false;csrf.disabled=false;
      form.method='post';form.action='/admin/usermanage.html';
      form.submit();
    });
  });
  root.querySelectorAll('[data-user-navigation]').forEach(function(button){
    button.addEventListener('click',function(){
      if(button.disabled)return;
      var destination=new URL(button.getAttribute('data-user-navigation'),window.location.href);
      var parameter=button.getAttribute('data-user-selection');
      if(parameter){
        var chosen=selectedRows();
        var single=button.getAttribute('data-user-single')==='1';
        if(!chosen.length){window.alert(button.id==='Button5'?'请选择需要分配权限的用户！':'请选择需要修改的用户！');return;}
        if(single&&chosen.length!==1){window.alert(button.id==='Button5'?'修改分配权限时不能多选！':'修改数据时不能多选！');return;}
        destination.searchParams.set(parameter,chosen.map(function(row){return row.value;}).join(','));
      }
      var popup=button.getAttribute('data-user-window');
      if(popup)window.open(destination.href,popup,button.getAttribute('data-user-window-features')||'');
      else window.location.assign(destination.href);
    });
  });
  window.addEventListener('pageshow',function(){
    form.method='get';command.value='';selection.value='';
    command.disabled=true;selection.disabled=true;csrf.disabled=true;
    if(all)all.disabled=false;
    rows.forEach(function(row){row.disabled=false;});sync();
  });
})();
</script>`

func nativeAdminUserReadSearchText(name, value string) string {
	switch name {
	case "TextBox2", "TextBox3", "TextBox5", "TextBox7", "TextBox8":
		return html.UnescapeString(value)
	}
	return value
}

func nativeAdminUserReadSort(fields map[string]string) (string, string) {
	sort := "userid"
	for _, column := range []string{"userid", "siteid", "username", "nickname", "managerlvl", "SessionTimeout", "LockUser", "sex", "RMB", "money", "myBankMoney", "expr", "mobile", "LastLoginTime", "RegTime", "endTime", "LoginTimes"} {
		if strings.EqualFold(fields["sort"], column) {
			sort = column
			break
		}
	}
	direction := "desc"
	if strings.EqualFold(fields["direction"], "asc") {
		direction = "asc"
	}
	return sort, direction
}

func nativeAdminUserReadQuery(p AdminUserManagePage, sort, direction string) url.Values {
	query := url.Values{}
	for _, name := range []string{"DropDownList1", "DropDownList2", "DropDownList3", "TextBox1", "TextBox2", "TextBox3", "TextBox4", "TextBox5", "TextBox6", "TextBox7", "TextBox8"} {
		if value := p.Fields[name]; value != "" {
			query.Set(name, nativeAdminUserReadSearchText(name, value))
		}
	}
	query.Set("tb_page", strconv.Itoa(p.Page))
	query.Set("tb_pagecount", strconv.Itoa(p.PageSize))
	query.Set("sort", sort)
	query.Set("direction", direction)
	return query
}

func nativeAdminUserReadLink(query url.Values) string {
	return nativeAdminUserReadPath + "?" + query.Encode()
}

func nativeAdminUserReadStored(user repository.AdminManagedUser, column string) string {
	value, present := user.Values[column]
	if !present {
		return `<span class="native-user-read-null" aria-label="空值">—</span>`
	}
	if adminUserStoredToHtmColumn(column) {
		value = html.UnescapeString(value)
	}
	return html.EscapeString(value)
}

func nativeAdminUserReadRole(value string) string {
	switch value {
	case "00":
		return "超级管理员"
	case "01":
		return "站长"
	case "02":
		return "普通"
	case "03":
		return "总编辑"
	case "04":
		return "总版主"
	}
	return value
}

func nativeAdminUserReadRMB(user repository.AdminManagedUser) string {
	value, present := user.Values["RMB"]
	if !present {
		return nativeAdminUserReadStored(user, "RMB")
	}
	decimal, err := legacy.ParseDecimal(value)
	if err == nil {
		var formatted legacy.Text
		formatted, err = legacy.FormatCLRDecimalFixed2ZhCN(decimal)
		if err == nil {
			return html.EscapeString(formatted.String())
		}
	}
	// The direct reader rejects malformed decimals. Never invent a numeric
	// zero if an incomplete/error DTO is passed to this pure renderer.
	return html.EscapeString(value)
}

func nativeAdminUserReadIdentityLabel(identity repository.AdminUserIdentity) string {
	// The mapped MySQL RIGHT(name,8) counts utf8mb4 characters, not CLR
	// UTF-16 units. Keep valid supplementary characters intact.
	name := []rune(identity.Name)
	if len(name) > 8 {
		name = name[len(name)-8:]
	}
	return strconv.FormatInt(identity.ID, 10) + "_" + string(name)
}

func NativeAdminUserRead(p AdminUserManagePage) string {
	return NativeAdminUserReadWithScope(p, NativeAdminUserReadScope{})
}

func nativeAdminUserReadInput(name, value string, width, maxlength int) string {
	limit := ""
	if maxlength > 0 {
		limit = ` maxlength="` + strconv.Itoa(maxlength) + `"`
	}
	return `<input type="text" id="` + name + `" name="` + name + `" style="width:` + strconv.Itoa(width) + `px"` + limit + ` value="` + html.EscapeString(value) + `">`
}

func nativeAdminUserReadDisabledLink(label string) string {
	return `<span class="native-user-read-disabled-link" role="link" aria-disabled="true" title="` + "\u529f\u80fd\u5c1a\u672a\u63a5\u5165" + `">` + label + `</span>`
}

func nativeAdminUserReadNativeURL(raw string) bool {
	if raw == "" || strings.TrimSpace(raw) != raw || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.ContainsAny(raw, "\\\r\n\t") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" || !strings.HasSuffix(strings.ToLower(u.Path), ".html") {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	for key, values := range query {
		if len(values) != 1 {
			return false
		}
		switch strings.ToLower(key) {
		case "sid", "csrf", "password", "needpassword", "token", "__eventtarget", "__eventargument", "__viewstate":
			return false
		}
	}
	return true
}

func nativeAdminUserReadRowLink(label, raw string, sameWindow ...bool) string {
	if !nativeAdminUserReadNativeURL(raw) {
		return nativeAdminUserReadDisabledLink(label)
	}
	target := "_blank"
	if len(sameWindow) != 0 && sameWindow[0] {
		target = "_self"
	}
	return `<a href="` + html.EscapeString(raw) + `" target="` + target + `" rel="noopener">` + label + `</a>`
}

func nativeAdminUserReadSelectionParameter(raw string) bool {
	if raw == "" {
		return true
	}
	for _, r := range raw {
		if r < 'a' || r > 'z' {
			if r < 'A' || r > 'Z' {
				if r < '0' || r > '9' {
					if r != '_' {
						return false
					}
				}
			}
		}
	}
	switch strings.ToLower(raw) {
	case "sid", "csrf", "password", "needpassword", "token", "__eventtarget", "__eventargument", "__viewstate":
		return false
	}
	return true
}

func nativeAdminUserReadBulkReady(p AdminUserManagePage, scope NativeAdminUserReadScope) bool {
	return p.Token != "" && scope.SiteID > 0 && (scope.ActorRole == "00" || scope.ActorRole == "01") && !p.ReadFailed && p.Total >= 0 && p.Page >= 1 && p.PageSize >= 1 &&
		len(p.Users) <= p.Total && len(p.Users) <= p.PageSize && (p.Total == 0 || len(p.Users) != 0) && p.Page <= max(1, (max(1, p.Total)-1)/p.PageSize+1)
}

func nativeAdminUserReadDeleteReady(p AdminUserManagePage, scope NativeAdminUserReadScope) bool {
	return scope.UserDeleteToken != "" && scope.SiteID > 0 && scope.ActorRole == "00" && !p.ReadFailed && p.Total >= 0 && p.Page >= 1 && p.PageSize >= 1 &&
		len(p.Users) <= p.Total && len(p.Users) <= p.PageSize && (p.Total == 0 || len(p.Users) != 0) && p.Page <= max(1, (max(1, p.Total)-1)/p.PageSize+1)
}

func nativeAdminUserReadToolbar(scope NativeAdminUserReadScope, fields map[string]string, bulkReady, deleteReady bool) string {
	var b strings.Builder
	for _, item := range []struct{ id, label string }{
		{"Button9", "\u6dfb\u52a0\u666e\u901a\u4f1a\u5458"}, {"Button6", "\u91cd\u7f6e\u4f1a\u5458ID\u5e8f\u53f7"},
		{"Button11", "\u8fc7\u671fVIP\u4f1a\u5458\u53d8\u666e\u901a\u4f1a\u5458"}, {"Button1", " \u4fee\u6539\u7528\u6237 "},
		{"Button3", " \u9501\u5b9a "}, {"Button13", " \u89e3\u9501 "}, {"Button5", " \u5206\u914d\u89d2\u8272 "},
		{"Button2", " \u5220\u9664\u666e\u901a\u4f1a\u5458 "}, {"Button4", "\u5220\u9664\u7f51\u7ad9"},
		{"Button12", "\u63a8\u8350\u7edf\u8ba1"}, {"Button7", "\u5bfc\u51fa\u7528\u6237\u540d"},
		{"Button8", "\u5bfc\u51fa\u624b\u673a"}, {"Button10", "\u5bfc\u51faEmail "},
	} {
		if item.id == "Button6" && scope.ActorRole != "00" {
			continue
		}
		if item.id == "Button4" && (scope.ActorRole != "00" || fields["DropDownList2"] != "00_01") {
			continue
		}
		attributes := ` disabled aria-disabled="true" title="` + "\u529f\u80fd\u5c1a\u672a\u63a5\u5165" + `"`
		if item.id == "Button2" && deleteReady {
			attributes = ` data-user-delete-token="` + html.EscapeString(scope.UserDeleteToken) + `"`
		} else if (item.id == "Button3" || item.id == "Button13") && bulkReady {
			command := "Lock"
			if item.id == "Button13" {
				command = "UnLock"
			}
			attributes = ` data-user-command="` + command + `"`
		} else if navigation, ok := scope.Navigation[item.id]; ok && nativeAdminUserReadNativeURL(navigation.URL) {
			// Popups/exports and future selected navigation require actual native
			// routes supplied by the producer; there are no guessed URL defaults.
			switch item.id {
			case "Button9", "Button6", "Button11", "Button12", "Button7", "Button8", "Button10", "Button1", "Button5":
				if navigation.SelectionParameter == "" && (item.id == "Button1" || item.id == "Button5") {
					break
				}
				if navigation.SelectionParameter != "" && (!navigation.SingleSelection || item.id != "Button1" && item.id != "Button5") {
					break
				}
				if !nativeAdminUserReadSelectionParameter(navigation.SelectionParameter) {
					break
				}
				attributes = ` data-user-navigation="` + html.EscapeString(navigation.URL) + `"`
				if navigation.SelectionParameter != "" {
					attributes += ` data-user-selection="` + html.EscapeString(navigation.SelectionParameter) + `" data-user-single="1"`
				}
				switch item.id {
				case "Button6":
					attributes += ` data-user-window="newwindow" data-user-window-features="height=300,width=350,toolbar=no,menubar=no,scrollbars=no,resizable=no,location=no,status=no"`
				case "Button9":
					attributes += ` data-user-window="newwindow" data-user-window-features="height=350,width=450,toolbar=no,menubar=no,scrollbars=yes,resizable=no,location=no,status=no"`
				case "Button11":
					attributes += ` data-user-window="vipwindow" data-user-window-features="height=350,width=450,toolbar=no,menubar=no,scrollbars=yes,resizable=no,location=no,status=no"`
				case "Button12":
					attributes += ` data-user-window="_blank"`
				}
			}
		}
		b.WriteString(`<input type="button" id="` + item.id + `" class="bt" value="` + html.EscapeString(item.label) + `"` + attributes + `>`)
	}
	return b.String()
}

func nativeAdminUserReadFinish(b *strings.Builder, scope NativeAdminUserReadScope) {
	b.WriteString(`</div></td></tr></tbody></table></td></tr><tr><td class="native-user-read-time">` + "\u9875\u9762\u6267\u884c\u65f6\u95f4\uff1a")
	if scope.ElapsedMilliseconds != nil && *scope.ElapsedMilliseconds >= 0 {
		b.WriteString(strconv.FormatInt(*scope.ElapsedMilliseconds, 10))
	} else {
		b.WriteString("\u2014")
	}
	b.WriteString(`&nbsp;&nbsp;` + "\u6beb\u79d2\uff01" + `</td></tr></tbody></table></form></div>` + strings.TrimSuffix(nativeAdminUserReadSelectionScript, "</script>") + nativeAdminUserDeleteButtonScript + `</script></body></html>`)
}

func nativeAdminUserReadPageIndexes(current, last int) []int {
	if last <= 1000 {
		pages := make([]int, last)
		for i := range pages {
			pages[i] = i + 1
		}
		return pages
	}
	first, end := current-5, last-1
	if first < 2 {
		first = 2
	}
	if last-current > 5 {
		end = current + 5
	}
	pages := []int{1}
	for page := first; page <= end; page++ {
		pages = append(pages, page)
	}
	return append(pages, last)
}

// This renders the original control positions with safe native data. It does
// not execute an ASPX template, reuse its postback state or enable unwired writes.
func NativeAdminUserReadWithScope(p AdminUserManagePage, scope NativeAdminUserReadScope) string {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = 15
	}
	sort, direction := nativeAdminUserReadSort(p.Fields)
	query := nativeAdminUserReadQuery(p, sort, direction)
	bulkReady := nativeAdminUserReadBulkReady(p, scope)
	deleteReady := nativeAdminUserReadDeleteReady(p, scope)
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>注册会员网站管理</title><link href="/NetCSS/style.css" rel="stylesheet" type="text/css">` + nativeAdminUserReadStyles + `</head><body class="native-user-read-page"><div class="native-user-read"><form id="form1" method="get" action="` + nativeAdminUserReadPath + `" data-user-page="` + strconv.Itoa(p.Page) + `"><input type="hidden" id="CommandType" name="CommandType" value="" disabled><input type="hidden" id="hidHangBiaoShis" name="hidHangBiaoShis" value="" disabled>`)
	token := ""
	if bulkReady {
		token = p.Token
	}
	b.WriteString(`<input type="hidden" id="native-user-csrf" name="csrf" value="` + html.EscapeString(token) + `" disabled><table width="100%" border="0" cellpadding="0" cellspacing="0"><tbody><tr><td><table class="native-user-read-title" width="100%" border="0" cellpadding="0" cellspacing="0"><tbody><tr><td width="12"><img src="/NetImages/main_title_01.gif" width="12" height="24" alt=""></td><td width="100%" background="/NetImages/main_title_02.gif"><table width="100%" border="0" cellpadding="0" cellspacing="0"><tbody><tr><td width="2%" align="center"><img src="/NetImages/i08.gif" width="16" height="16" alt=""></td><td width="98%" height="24" valign="middle">用户管理 &gt;&gt; 用户资料管理</td></tr></tbody></table></td><td width="13"><img src="/NetImages/main_title_03.gif" width="13" height="24" alt=""></td></tr></tbody></table></td></tr><tr><td valign="top"><table class="TABLE6" cellspacing="1" cellpadding="3" width="100%" border="0"><tbody><tr><td valign="top" align="left"><div class="txt4">`)
	if p.Message != "" {
		b.WriteString(`<p role="status" class="native-user-bulk-feedback">` + html.EscapeString(p.Message) + `</p>`)
	}
	if scope.Feedback != "" {
		if scope.Feedback != p.Message {
			b.WriteString(`<p role="status">` + html.EscapeString(scope.Feedback) + `</p>`)
		}
	}
	b.WriteString(`<table id="tblManageRanks" class="tableBorder" cellspacing="1" cellpadding="3" border="0" width="100%"><tbody><tr><td class="column" colspan="4">查询条件</td></tr><tr><td class="fh" colspan="4"><div id="native-user-query"><div class="native-user-read-query-row">`)
	b.WriteString(adminUserSelect("DropDownList2", p.Fields["DropDownList2"], [][2]string{{"", "所有管理权限"}, {"00", "超级管理员"}, {"00_01", "所有站长"}, {"01", "本站站长"}, {"03", "本站总编辑"}, {"04", "本站总版主"}, {"classadmin", "本站栏目管理员/版主"}, {"02", "本站用户"}}))
	b.WriteString(adminUserSelect("DropDownList1", p.Fields["DropDownList1"], [][2]string{{"", "所有状态"}, {"0", "正常"}, {"1", "锁定"}}))
	identities := [][2]string{{"", "所有身份级别"}}
	for _, identity := range p.Identities {
		identities = append(identities, [2]string{strconv.FormatInt(identity.ID, 10), nativeAdminUserReadIdentityLabel(identity)})
	}
	identities = append(identities, [2]string{"0", "0_普通会员"})
	b.WriteString(adminUserSelect("DropDownList3", p.Fields["DropDownList3"], identities))
	for _, field := range []struct {
		name, label string
		width       int
	}{{"TextBox1", "用户ID", 50}, {"TextBox2", "用户名", 50}, {"TextBox3", "昵称", 50}, {"TextBox8", "QQ", 80}, {"TextBox5", "邮箱", 80}, {"TextBox7", "手机号码", 80}} {
		b.WriteString(`<label>` + field.label + `：` + nativeAdminUserReadInput(field.name, nativeAdminUserReadSearchText(field.name, p.Fields[field.name]), field.width, 20) + `</label>`)
	}
	b.WriteString(`</div><div class="native-user-read-query-row">`)
	for _, field := range [][2]string{{"TextBox4", "已过期天数"}, {"TextBox6", "离到期天数"}} {
		b.WriteString(`<label>` + field[1] + `：` + nativeAdminUserReadInput(field[0], p.Fields[field[0]], 40, 20) + `</label>`)
	}
	b.WriteString(`<input type="hidden" name="sort" value="` + html.EscapeString(sort) + `"><input type="hidden" name="direction" value="` + html.EscapeString(direction) + `"><input type="submit" class="bt" id="bt_DoSearch" name="bt_DoSearch" style="width:60px" value="查 询"></div></div></td></tr><tr><td class="fh native-user-read-toolbar" colspan="4">` + nativeAdminUserReadToolbar(scope, p.Fields, bulkReady, deleteReady) + `</td></tr><tr><td class="fh" colspan="3" style="width:624px"></td><td class="fh" style="width:117px"></td></tr></tbody></table>`)
	last := 1
	if p.Total > 0 {
		last = (p.Total-1)/p.PageSize + 1
	}
	if p.ReadFailed || p.Total < 0 || p.Page > last || len(p.Users) > p.Total || len(p.Users) > p.PageSize || p.Total > 0 && len(p.Users) == 0 {
		b.WriteString(`<input type="hidden" name="tb_page" value="1"><input type="hidden" name="tb_pagecount" value="` + strconv.Itoa(p.PageSize) + `">`)
		b.WriteString(`<p role="alert" class="native-user-read-alert">读取用户列表失败，未展示未确认的用户或分页统计。请重新查询。</p>`)
		nativeAdminUserReadFinish(&b, scope)
		return b.String()
	}
	fmt.Fprintf(&b, `<div class="native-user-read-table-wrap" tabindex="0" role="region" aria-label="用户查询结果，可横向滚动"><table id="DataGrid1" class="tableBorder native-user-read-table" width="100%%" cellspacing="1" cellpadding="3" data-total="%d" data-page="%d" data-page-size="%d"><thead><tr><th class="column" scope="col" width="20"><input type="checkbox" id="chkAll" name="chkAll" value="checkbox" aria-label="全选用户"></th><th class="column" scope="col">序号</th>`, p.Total, p.Page, p.PageSize)
	for _, column := range [][2]string{{"userid", "会员ID"}, {"siteid", "网站ID"}, {"username", "用户名"}, {"managerlvl", "管理权限"}, {"managerlvl", "访问级别"}, {"LockUser", "状态"}, {"RMB", "RMB￥"}, {"money", "虚拟币"}, {"myBankMoney", "银行存款"}, {"expr", "经验"}, {"mobile", "手机"}, {"LastLoginTime", "登录时间"}, {"LoginTimes", "在线(秒)"}} {
		q := cloneAdminUserQuery(query)
		q.Set("sort", column[0])
		q.Set("direction", direction)
		if sort == column[0] && direction == "desc" {
			q.Set("direction", "asc")
		} else if sort == column[0] {
			q.Set("direction", "desc")
		}
		aria := ""
		if sort == column[0] {
			ariaDirection := "descending"
			if direction == "asc" {
				ariaDirection = "ascending"
			}
			aria = ` aria-sort="` + ariaDirection + `"`
		}
		// Latest markup explicitly sorts its access-level header by managerlvl.
		// Preserve that expression instead of inventing a new display rule.
		b.WriteString(`<th class="column" scope="col"` + aria + `><a href="` + html.EscapeString(nativeAdminUserReadLink(q)) + `">` + column[1] + `</a></th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for i, user := range p.Users {
		links := scope.RowLinks[user.UserID]
		fmt.Fprintf(&b, `<tr><td width="20"><input type="checkbox" name="chkSelect" value="%d" aria-label="选择用户 %d"></td><td>%d</td><td>%s</td><td>%s</td>`, user.UserID, user.UserID, (p.Page-1)*p.PageSize+i+1, nativeAdminUserReadRowLink(strconv.FormatInt(user.UserID, 10), links.UserURL, true), nativeAdminUserReadRowLink(strconv.FormatInt(user.SiteID, 10), links.SiteURL))
		sex := nativeAdminUserReadStored(user, "sex")
		if user.Values["sex"] == "0" {
			sex = "女"
		} else if user.Values["sex"] == "1" {
			sex = "男"
		}
		b.WriteString(`<td class="native-user-read-person">用户名:` + nativeAdminUserReadStored(user, "username") + `<br>昵 称:<b>` + nativeAdminUserReadStored(user, "nickname") + `</b><br>性别：<b>` + sex + `</b>[` + nativeAdminUserReadRowLink("详细", links.DetailsURL) + `]</td>`)
		role := nativeAdminUserReadStored(user, "managerlvl")
		if value, present := user.Values["managerlvl"]; present {
			role = html.EscapeString(nativeAdminUserReadRole(value))
		}
		expiry := nativeAdminUserReadStored(user, "endTime")
		if displayed, ok := scope.AccessExpiry[user.UserID]; ok {
			expiry = html.EscapeString(displayed)
		}
		b.WriteString(`<td>` + role + `</td><td>` + nativeAdminUserReadStored(user, "SessionTimeout") + `<br>` + expiry + `</td>`)
		state := nativeAdminUserReadStored(user, "LockUser")
		if value, present := user.Values["LockUser"]; present && value == "0" {
			state = "正常"
		} else if present && value == "1" {
			state = "锁定"
		}
		rmbLinks := `<br><br>` + nativeAdminUserReadRowLink("增减", links.RMBAdjustURL) + `｜` + nativeAdminUserReadRowLink("日志", links.RMBLogURL)
		moneyLinks := `<br><br>` + nativeAdminUserReadRowLink("增减", links.MoneyAdjustURL) + `｜` + nativeAdminUserReadRowLink("日志", links.MoneyLogURL)
		b.WriteString(`<td>` + state + `</td><td>` + nativeAdminUserReadRMB(user) + rmbLinks + `</td><td>` + nativeAdminUserReadStored(user, "money") + moneyLinks + `</td><td>` + nativeAdminUserReadStored(user, "myBankMoney") + `</td><td>` + nativeAdminUserReadStored(user, "expr") + `</td><td>` + nativeAdminUserReadStored(user, "mobile") + `</td><td>` + nativeAdminUserReadStored(user, "LastLoginTime") + `<br>-<br>` + nativeAdminUserReadStored(user, "RegTime") + `</td><td>` + nativeAdminUserReadStored(user, "LoginTimes") + `</td></tr>`)
	}
	if len(p.Users) == 0 {
		b.WriteString(`<tr><td colspan="15" class="native-user-read-empty">没有符合条件的用户。</td></tr>`)
	}
	b.WriteString(`</tbody><tfoot><tr><td colspan="15"></td></tr></tfoot></table></div><div id="native-user-pager" class="native-user-read-pagination">`)
	for _, link := range []struct {
		label string
		page  int
	}{{"首页", 1}, {"上一页", p.Page - 1}, {"下一页", p.Page + 1}, {"末页", last}} {
		if link.page < 1 || link.page > last || link.page == p.Page {
			continue
		}
		q := cloneAdminUserQuery(query)
		q.Set("tb_page", strconv.Itoa(link.page))
		b.WriteString(`<a href="` + html.EscapeString(nativeAdminUserReadLink(q)) + `">` + link.label + `</a>`)
	}
	b.WriteString(`<label for="native-user-page-index">Go To Page: </label><select id="native-user-page-index" aria-label="跳转页码">`)
	// Keep large legitimate counts navigable without allocating an unbounded
	// dropdown; the numeric Go input can still reach every page.
	for _, page := range nativeAdminUserReadPageIndexes(p.Page, last) {
		selected := ""
		if page == p.Page {
			selected = ` selected`
		}
		fmt.Fprintf(&b, `<option value="%d"%s>%d</option>`, page, selected, page)
	}
	b.WriteString(`</select></div><div class="native-user-read-pagination"><label>转到:` + nativeAdminUserReadInput("tb_page", query.Get("tb_page"), 30, 0) + `</label> <label>每页:` + nativeAdminUserReadInput("tb_pagecount", query.Get("tb_pagecount"), 30, 0) + `</label> <input type="submit" id="bt_go" name="bt_go" class="bt" value="Go"></div><br><br><div class="native-user-read-warning">提示：网站ID300以下为网站模板，请不要删除！ID300以下的站长无法用帐号登录电脑后台，只能通过超级管理员进入【超级管理员区】-【配置网站】-【切换网站】进入。此处无法删除站长会员，如有需要向超级管理员申请删除！建议用锁定功能！</div>`)
	nativeAdminUserReadFinish(&b, scope)
	return b.String()
}
