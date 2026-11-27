package render

import (
	"html"
	"html/template"
	"strconv"
	"strings"
)

type AdminNativeDefaultsPage struct {
	AvailableOnly                                               bool
	SiteID, MoneyName, Token, Revision, Message, Error, Pending string
	BackURL                                                     string
	Params                                                      [67]string
	Loaded, ReadOnly, ForceAudit                                bool
}

type nativeAdminDefaultsOption struct {
	Value, Label string
	Selected     bool
}

type nativeAdminDefaultsField struct {
	Name, Label, Value, Hint, Display string
	Prefix, Suffix                    string
	Options                           []nativeAdminDefaultsOption
	Size                              int
	Unknown, Short, Inline            bool
}

type nativeAdminDefaultsGroup struct {
	Class, Note, Footer string
	Fields              []nativeAdminDefaultsField
}

type nativeAdminDefaultsView struct {
	AdminNativeDefaultsPage
	Fields, Hidden       []nativeAdminDefaultsField
	Groups               []nativeAdminDefaultsGroup
	CanSave, ShowMessage bool
	FormUnavailable      string
}

// Only a loaded controller view supplies configuration and confirmed messages.
// This renderer does not select a protocol, normalize values, or expose par64.
func NativeAdminDefaults(p AdminNativeDefaultsPage) string {
	view := nativeAdminDefaultsView{AdminNativeDefaultsPage: p}
	if p.BackURL != "/admin/basesitemodifywml.html" && p.BackURL != "/admin/sitebasetree.html" {
		view.BackURL = ""
	}
	view.CanSave = p.Loaded && !p.ReadOnly && p.Pending == "" && p.Token != "" && p.Revision != ""
	view.ShowMessage = p.Loaded && p.Message != "" && p.Error == "" && p.Pending == ""
	if p.Loaded {
		view.Fields, view.Hidden = nativeAdminDefaultsFields(p.Params, p.MoneyName)
		view.Groups = nativeAdminDefaultsGroups(view.Fields, p.ForceAudit)
		if !p.ReadOnly && p.Pending == "" {
			if p.Token == "" {
				view.FormUnavailable = "未取得有效表单令牌，暂不能保存；请重新读取本页。"
			} else if p.Revision == "" {
				view.FormUnavailable = "未取得配置版本，暂不能保存；请重新读取本页。"
			}
		}
	}
	var out strings.Builder
	if err := nativeAdminDefaultsTemplate.Execute(&out, view); err != nil {
		return "<!doctype html><html><body>Unable to render site defaults.</body></html>"
	}
	return out.String()
}

func nativeAdminDefaultsFields(params [67]string, moneyName string) ([]nativeAdminDefaultsField, []nativeAdminDefaultsField) {
	labels := [67]string{
		0: "访问进入版本", 1: "默认语言", 2: "默认屏宽(像素)", 3: "会员转虚拟币功能", 4: "上传图片加水印",
		5: "一元（RMB）等于多少个站点币", 7: "只能手机访问", 8: "缩放图宽", 9: "缩放图高", 12: "图片水印",
		13: "网址水印大小", 14: "新会员多久才能发帖", 15: "新会员多久才能回帖", 16: "水印字体颜色",
		17: "页面链接地址使用", 18: "允许版主发签到帖", 19: "论坛公告权限给版主", 20: "首页选电脑版(ver=3)时跳转至",
		21: "首页选平板电脑版(ver=4)时跳转至", 22: "论坛签到/赏/购买/转币等最大币值", 23: "下载文件加入域名", 24: "下载文件名编码",
		25: "论坛更多属性给版主", 26: "普通会员删主题/回帖", 27: "会员等级/头衔按", 28: "总版主/版主将主题推送下载",
		29: "会员默认个性签名", 30: "网站内容审核", 31: "发帖回帖发短信等是否首次需要密码验证", 32: "短信发送校验码",
		33: "论坛昵称颜色", 34: "聊天室昵称颜色", 35: "查看会员联系方式需身份级别ID", 36: "完成任务数量", 37: "完成任务送币",
		38: "完成任务送经验", 39: "显示微信帐号登录按钮", 41: "论坛帖子浏览量大于", 46: "游戏短信通知",
		47: "大于多少个勋章显示更多按钮", 48: "昵称最大长度", 49: "备注最大长度", 50: "城市最大长度",
		51: "显示QQ帐号登录按钮", 52: "隐藏绑定会员ID", 53: "发短信看短信是否首次需要密码验证", 54: "进入我的地盘首次需要密码验证",
		55: "参数保存方式", 56: "注册成功后进入界面", 57: "客户端页面缓存时间", 58: "除首页外标题后显示内容(默认显示网站标题，如太长请下面自己定义，如果输入一个空格，即不显示)",
		59: "商店订单接收邮箱地址", 60: "站内搜索是否需登录", 61: "身份级别奖励币最高限制", 62: "身份级别奖励经验最高限制",
		63: "显示申请自助建站按钮", 65: "文章论坛等模块的点击量每次点击一次增加", 66: "论坛发贴显示HTML编辑器",
	}
	if moneyName == "" {
		moneyName = "站点币"
	}
	moneyName = html.UnescapeString(moneyName)
	labels[5] = "一元(RMB)等于多少个" + moneyName
	hints := map[int]string{
		2: "(0为自动)", 5: "(0关闭转换)", 4: "(非gif且宽大于100像素)",
		12: "(相对地址“/”开始，如/bbs/upload/123.gif。建议用透明gif图。留空默认为网址水印)", 13: "(显示网址字体大小)",
		16: "(例黄色#FFFF00，红色#FF0000，蓝色#0000FF)",
		21: "如已有非柯林WEB版站，用http开头录入URL地址。", 24: "(以上先要开启防盗链功能)",
		32: "(英文或数字,功能进入WEB后台【网站管理】→【短信发送】查看)",
		52: "(注意:在QQ帐号未通过审核之前请先隐藏邦定会员ID功能)",
		58: "(手机版有效)", 59: "(多个;区分)",
	}
	options := map[int][]nativeAdminDefaultsOption{
		0:  {{"0", "0_自动识别", false}, {"1", "1_WAP1.0(淘汰)", false}, {"2", "2_WAP2.0(触屏)", false}, {"3", "3_电脑界面", false}, {"4", "4_预留", false}, {"5", "5_预留", false}},
		1:  {{"0", "0_简单中文", false}, {"1", "1_繁体中文", false}, {"2", "2_英文", false}},
		3:  {{"0", "0_禁用会员", false}, {"2", "2_禁用会员和站长", false}, {"3", "3_启用所有", false}},
		4:  {{"0", "0_禁用", false}, {"1", "1_启用", false}},
		7:  {{"0", "0_关闭", false}, {"1", "1_开启(按UA判断)", false}, {"2", "2_开启(按IP判断)", false}, {"3", "3_开启(按UA+IP判断)", false}},
		17: {{"0", "0_绝对地址(域名开头)", false}, {"1", "1_相对地址(/开头)", false}},
		18: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
		19: {{"0", "0_开启", false}, {"1", "1_关闭", false}},
		23: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
		24: {{"0", "0_自动判断", false}, {"1", "1_关闭", false}, {"2", "2_开启", false}},
		25: {{"0", "0_开启", false}, {"1", "1_关闭", false}},
		26: {{"0", "0_开启", false}, {"1", "1_关闭", false}},
		27: {{"0", "0_经验升级", false}, {"1", "1_" + moneyName + "升级", false}},
		28: {{"0", "0_开启", false}, {"1", "1_关闭", false}},
		30: {{"0", "0_不需要", false}, {"1", "1_需要", false}},
		31: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
		33: {{"0", "0_开启", false}, {"1", "1_关闭提升性能", false}},
		34: {{"0", "0_开启", false}, {"1", "1_关闭提升性能", false}},
		39: {{"0", "0_显示", false}, {"1", "1_隐藏", false}},
		46: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
		51: {{"0", "0_显示", false}, {"1", "1_隐藏", false}},
		52: {{"0", "0_隐藏", false}, {"1", "1_显示", false}},
		53: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
		54: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
		55: {{"0", "0_服务器保存(不定时回收，常登录)", false}, {"1", "1_本地保存(cookies保存常久)", false}},
		56: {{"1", "1_进入我的地盘", false}, {"2", "2_进入网站首页", false}, {"0", "0_显示注册成功信息", false}},
		60: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
		63: {{"0", "0_显示", false}, {"1", "1_隐藏", false}},
		66: {{"0", "0_关闭", false}, {"1", "1_开启", false}},
	}
	// This is the original visible order; hidden/unused slots have no fake UI.
	order := []int{30, 0, 1, 2, 7, 3, 5, 4, 12, 13, 16, 8, 9, 14, 15, 18, 19, 25, 26, 28, 27, 29, 22, 31, 53, 54, 17, 20, 21, 23, 24, 32, 33, 34, 35, 36, 37, 38, 39, 59, 41, 46, 47, 48, 49, 50, 51, 52, 63, 55, 56, 57, 58, 60, 61, 62, 65, 66}
	fields := make([]nativeAdminDefaultsField, 0, len(order))
	for _, index := range order {
		value := html.UnescapeString(params[index])
		dot := ""
		switch index {
		case 17, 18, 19, 20, 21, 23, 24, 25, 26, 27, 28, 31, 32, 33, 34, 35, 39, 46, 51, 52, 53, 54, 55, 56, 59, 60, 63, 66:
			dot = "."
		}
		field := nativeAdminDefaultsField{Name: "par" + strconv.Itoa(index), Label: "[" + strconv.Itoa(index) + "]" + dot + labels[index] + "：", Value: value, Display: value, Hint: hints[index], Options: options[index]}
		switch index {
		case 8, 9, 13, 14, 15, 36, 37, 38, 47, 48, 49, 50, 57:
			field.Size = 3
		case 16:
			field.Size, field.Prefix = 7, "#"
		case 41, 65:
			field.Size = 5
		case 61, 62:
			field.Size = 6
		}
		field.Short = field.Size > 0
		switch index {
		case 8, 9, 36, 37, 38, 47, 48, 49, 50, 57, 58, 65:
			field.Inline = true
		}
		field.Suffix = map[int]string{8: " (130或以上)", 9: " (0为默认)", 14: "分钟", 15: "分钟", 35: "(多个用,号隔开,0所有)", 41: "显示火图标", 48: "(0默认16)", 49: "(0默认50)", 50: "(0默认50)", 57: "(分钟)", 61: "(默认1000)", 62: "(默认1000)"}[index]
		if index == 9 {
			field.Hint = "(缩放图体显示在图片/相册等列表中，建议130)"
		} else if index == 15 {
			field.Hint = "(默认0不限制。)"
		} else if index == 17 {
			field.Hint = "(相对地址可减小页面容量，加快显示速度，省流量，缺点低端手机可能不太支持)"
		}
		if len(field.Options) > 0 {
			// The original first option displays the stored value even when it
			// matches a named option. It must not normalize legacy values.
			field.Unknown = true
		}
		fields = append(fields, field)
	}
	hidden := make([]nativeAdminDefaultsField, 0, 8)
	for _, index := range []int{6, 10, 11, 40, 42, 43, 44, 45} {
		value := html.UnescapeString(params[index])
		if index == 6 {
			value = "0"
		} else if index == 40 {
			value = "1"
		}
		hidden = append(hidden, nativeAdminDefaultsField{Name: "par" + strconv.Itoa(index), Value: value})
	}
	return fields, hidden
}

func nativeAdminDefaultsGroups(fields []nativeAdminDefaultsField, forceAudit bool) []nativeAdminDefaultsGroup {
	byName := make(map[string]nativeAdminDefaultsField, len(fields))
	for _, field := range fields {
		byName[field.Name] = field
	}
	sets := [][]int{{30}, {0, 1, 2, 7}, {3, 5}, {4, 12, 13, 16, 8, 9}, {}, {14, 15, 18, 19, 25, 26, 28, 27, 29, 22, 31, 53, 54}, {17, 20, 21}, {23, 24, 32}, {33, 34, 35}, {36, 37, 38}, {39, 59, 41}, {46}, {47, 48, 49, 50}, {51, 52, 63}, {55, 56, 57, 58, 60}, {61, 62, 65, 66}}
	groups := make([]nativeAdminDefaultsGroup, 0, len(sets))
	for i, set := range sets {
		group := nativeAdminDefaultsGroup{}
		if i < len(sets)-1 {
			group.Class = "line2"
			if i%2 == 1 {
				group.Class = "line1"
			}
		}
		for _, index := range set {
			group.Fields = append(group.Fields, byName["par"+strconv.Itoa(index)])
		}
		if i == 0 && forceAudit {
			group.Footer = "当前站点被超级管理员设为需要审核，保存时不能关闭内容审核。"
		} else if i == 4 {
			group.Note = "[10].[11]网站全局顶部/底部整合至“页面综合排版”"
		} else if i == 8 {
			group.Footer = "([33][34][35]设置颜色或查看身份ID)"
		}
		groups = append(groups, group)
	}
	return groups
}

var nativeAdminDefaultsTemplate = template.Must(template.New("native-admin-defaults").Parse(`<!doctype html>
<html lang="zh-CN" data-kelin-unified="1"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>网站默认设置</title><link rel="stylesheet" href="/Template/default/default.css"><link rel="stylesheet" href="/Template/unified/kelin-compact.css?v=20261115-compact-go-v3">
<style>.native-defaults input,.native-defaults select{max-width:100%;box-sizing:border-box}.native-defaults input[type=text]{width:auto;display:inline-block}.native-defaults .field{overflow-wrap:anywhere}.native-defaults .stored-value{white-space:pre-wrap;overflow-wrap:anywhere}.message{color:#176329}.error{color:#a31414}.pending{color:#765200}</style>
</head><body><main class="native-defaults"><div class="subtitle">网站默认设置</div><div class="tip">电脑上 Ctrl+F 进行搜索</div>
{{if .Error}}<p class="error" role="alert">{{.Error}}</p>{{end}}{{if .Pending}}<p class="pending" role="status">{{.Pending}}</p>{{end}}{{if .ShowMessage}}<p class="message" role="status">{{.Message}}</p>{{end}}
{{if .Loaded}}
{{if .ReadOnly}}<p class="pending" role="status">当前配置只读；本页不提供保存操作。</p>{{end}}{{if .FormUnavailable}}<p class="pending" role="status">{{.FormUnavailable}}</p>{{end}}
{{if .CanSave}}<form name="f" method="post" action="/admin/sitedefaults.html" accept-charset="utf-8"><input type="hidden" name="action" value="gomod"><input type="hidden" name="csrf" value="{{.Token}}"><input type="hidden" name="revision" value="{{.Revision}}">
{{range .Hidden}}<input type="hidden" name="{{.Name}}" value="{{.Value}}">{{end}}
{{end}}
{{range .Groups}}<div{{if .Class}} class="{{.Class}}"{{end}}>{{if .Note}}{{.Note}}<br>{{end}}{{range .Fields}}<div class="field"><label{{if $.CanSave}} for="{{.Name}}"{{end}}>{{.Label}}</label>{{if not .Inline}}<br>{{end}}{{.Prefix}}{{if $.CanSave}}{{if .Options}}<select id="{{.Name}}" name="{{.Name}}"><option value="{{.Value}}" selected>{{.Value}}</option>{{range .Options}}<option value="{{.Value}}">{{.Label}}</option>{{end}}</select>{{else}}<input id="{{.Name}}" name="{{.Name}}" type="text"{{if .Size}} size="{{.Size}}"{{end}} value="{{.Value}}">{{end}}{{else}}<span class="stored-value">{{.Value}}</span>{{end}}{{.Suffix}}<br>{{if .Hint}}{{.Hint}}<br>{{end}}</div>{{end}}{{if .Footer}}<span>{{.Footer}}</span><br>{{end}}</div>{{end}}
<div class="line1">{{if .CanSave}}<input type="submit" class="btn" value="保 存"><br>{{end}}其它:是否防盗链，下载文件名带有本站域名等等，由超级管理员配置web.config！</div>{{if .CanSave}}</form>{{end}}
{{else}}{{if not .Pending}}<p class="pending" role="status">尚未读取有效的完整默认参数；未展示默认配置或保存操作。</p>{{end}}{{end}}
<div class="btBox"><div class="bt1">{{if .BackURL}}<a href="{{.BackURL}}">返回上级</a>{{else}}<span aria-disabled="true" title="上级设置页面尚未接入">返回上级</span>{{end}}</div></div></main></body></html>`))
