package frontend

import (
	"errors"
	"fmt"
	"html"
	"io"
	"strings"
)

type clanBodyWriter struct {
	strings.Builder
	v ClanPageView
}

func (b *clanBodyWriter) raw(s ClanSourceText)          { b.WriteString(string(clanRaw(s))) }
func (b *clanBodyWriter) link(l ClanLink, label string) { b.WriteString(string(clanLink(l, label))) }
func (b *clanBodyWriter) br()                           { b.WriteString("<br/>") }
func (b *clanBodyWriter) block(class, title string) {
	if clanIsText(b.v) {
		if title != "" {
			b.WriteString("<b>" + title + "</b><br/>")
		}
		return
	}
	if title != "" {
		b.WriteString(`<div class="subtitle">` + title + `</div>`)
	}
	b.WriteString(`<div class="` + class + `">`)
}
func (b *clanBodyWriter) endBlock() {
	if !clanIsText(b.v) {
		b.WriteString("</div>")
	}
}
func (b *clanBodyWriter) ad(s ClanSourceText) {
	if s.Value != nil && *s.Value != "" {
		b.raw(s)
		if clanIsText(b.v) {
			b.br()
		}
	}
}
func (b *clanBodyWriter) navigation(back, home ClanLink, backLabel, homeLabel string, down bool) {
	if !clanIsText(b.v) {
		b.WriteString(`<div class="btBox"><div class="bt2">`)
	}
	b.link(back, backLabel)
	if clanIsText(b.v) && backLabel == "返回家族" {
		b.WriteString("-")
	} else {
		b.WriteString(" ")
	}
	b.link(home, homeLabel)
	if clanIsText(b.v) {
		b.raw(b.v.GetVS)
	} else {
		b.WriteString("</div></div>")
	}
	if down && b.v.Chrome.DownTip.Value != nil && *b.v.Chrome.DownTip.Value != "" {
		if clanIsText(b.v) {
			b.br()
		}
		b.raw(b.v.Chrome.DownTip)
	}
}

func renderClanOtherBody(w io.Writer, v ClanPageView) error {
	if w == nil {
		return errors.New("clan source writer required")
	}
	b := &clanBodyWriter{v: v}
	if clanIsText(v) {
		switch v.Kind {
		case ClanMain, ClanList, ClanHome, ClanProfile, ClanRule, ClanApp:
			b.WriteString(`<p align="` + html.EscapeString(v.Text.Position) + `">`)
		default:
			b.WriteString("<p>")
		}
	}
	var err error
	switch v.Kind {
	case ClanMain:
		b.main()
	case ClanList:
		b.list()
	case ClanHome:
		b.home()
	case ClanProfile:
		b.profile()
	case ClanRule, ClanApp:
		b.simple()
	case ClanCreate, ClanJoin, ClanSetup:
		err = b.edit()
	case ClanConfig:
		err = b.config()
	case ClanDeleteMember, ClanQuit, ClanDeleteChat:
		b.confirmation()
	case ClanDissolve:
		err = b.dissolve()
	case ClanAttack:
		b.attack()
	case ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower:
		err = b.purchase()
	default:
		return errors.New("clan unsupported typed body kind")
	}
	if err != nil {
		return err
	}
	if clanIsText(v) {
		b.WriteString("</p>")
	}
	_, err = io.WriteString(w, b.String())
	return err
}

func (b *clanBodyWriter) main() {
	p := b.v.Main
	if b.v.Chrome.ShowLogo {
		b.WriteString(`<img src="` + html.EscapeString(b.v.Chrome.LogoURL) + `" alt="LOGO"/><br/>`)
	}
	if b.v.Chrome.ShowIntroduction {
		b.raw(b.v.Chrome.Introduction)
		b.br()
	}
	b.ad(b.v.Chrome.AdTop)
	hot, mine, arena := "最热家族", "我的家族", "家族争霸"
	if clanIsText(b.v) {
		hot, mine, arena = "+"+hot, "+"+mine, "+"+arena
	}
	b.block("content", hot)
	for _, r := range p.Hot {
		b.link(r.Link, r.Name)
		fmt.Fprintf(b, "(%s/%s人)<br/>", r.MemberCount, r.MaxMemberCount)
	}
	if p.HotNull {
		b.WriteString("暂无家族！<br/>")
	}
	b.endBlock()
	if clanIsText(b.v) {
		b.WriteString("----------<br/>")
	}
	b.block("content", mine)
	for _, r := range p.Mine {
		b.link(r.Link, r.Name)
		fmt.Fprintf(b, "(%s/%s人)<br/>", r.MemberCount, r.MaxMemberCount)
	}
	if p.MineNull {
		b.WriteString("我还没有加入家族，快加入或创建一个！<br/>")
	}
	if !clanIsText(b.v) {
		b.WriteString("----------<br/>")
	}
	b.link(p.Create, "创建家族")
	fmt.Fprintf(b, "(最多%s个)<br/>", p.MaxClan)
	b.link(p.Join, "加入家族")
	fmt.Fprintf(b, "(最多%s个)", p.MaxClanAdd)
	if clanIsText(b.v) {
		b.WriteString("<br/>----------<br/>")
	}
	b.endBlock()
	b.block("content", arena)
	b.link(p.MyInfo, "我的战绩")
	b.WriteString(".")
	b.link(p.Rules, "游戏规则")
	b.br()
	b.link(p.Rank, "家族排行")
	b.WriteString(".")
	b.link(p.Arena, "进入争霸")
	fmt.Fprintf(b, "<br/>新成员默认战斗力:%s", p.DefaultPower)
	if clanIsText(b.v) {
		b.br()
	}
	b.endBlock()
	b.ad(b.v.Chrome.AdDown)
	if p.IsManager {
		if clanIsText(b.v) {
			b.WriteString("----------<br/>")
		} else {
			b.WriteString(`<div class="tip">`)
		}
		b.WriteString("【")
		b.link(p.Config, "管理员配制家族")
		b.WriteString("】")
		if clanIsText(b.v) {
			b.WriteString("<br/>----------<br/>")
		} else {
			b.WriteString("</div>")
		}
	}
	b.navigation(p.Return, p.Home, "返回上级", "返回首页", true)
}

func (b *clanBodyWriter) list() {
	p := b.v.List
	b.raw(b.v.Error)
	b.block("content", func() string {
		if clanIsText(b.v) {
			return ""
		}
		return "家族列表"
	}())
	if p.Type == "0" || p.Type == "1" || p.Type == "2" {
		b.WriteString("排列:")
		for i, label := range []string{"最新", "热门", "实力"} {
			if i > 0 {
				b.WriteString(".")
			}
			if p.Type == fmt.Sprint(i) {
				b.WriteString(label)
			} else {
				b.link(p.Sort[i], label)
			}
		}
	}
	b.endBlock()
	if clanIsText(b.v) {
		b.WriteString("<br/>--------<br/>")
	}
	for i, r := range p.Rows {
		if !clanIsText(b.v) {
			fmt.Fprintf(b, `<div class="line%d">`, i%2+1)
		}
		b.link(r.Link, r.Name)
		fmt.Fprintf(b, "(%s/%s人)", r.MemberCount, r.MaxMemberCount)
		if p.Type != "0" && p.Type != "1" {
			fmt.Fprintf(b, "[积分:%s]", r.Mark)
		}
		b.br()
		b.endBlock()
	}
	if p.ListNull {
		if clanIsText(b.v) {
			b.WriteString("暂无记录！<br/>")
		} else {
			b.WriteString(`<div class="tip">暂无记录！</div>`)
		}
	}
	b.raw(p.Pagination)
	b.navigation(p.Return, p.Home, "返回家族", "游戏中心", false)
}

func (b *clanBodyWriter) home() {
	p := b.v.Home
	b.ad(b.v.Chrome.AdTop)
	if p.LogoURL != "" && p.LogoURL != "http://" {
		if clanIsText(b.v) {
			b.WriteString(`<img src="` + html.EscapeString(p.LogoURL) + `" alt="LOGO"/><br/>`)
		} else {
			b.WriteString(`<div class="logo"><img src="` + html.EscapeString(p.LogoURL) + `" alt="LOGO"/></div>`)
		}
	}
	notice, info := "家族公告", "家族信息"
	if clanIsText(b.v) {
		notice, info = "+"+notice, "+"+info
	}
	b.block("content", notice)
	if p.Notice.Value != nil && *p.Notice.Value != "" {
		b.raw(p.Notice)
	} else {
		b.WriteString("暂无公告！")
	}
	b.endBlock()
	if clanIsText(b.v) {
		b.WriteString("<br/>----------<br/>")
	}
	b.block("content", info)
	fmt.Fprintf(b, "名称：%s<br/>成员：%s/%s人<br/>待审：", p.Name, p.MemberCount, p.MaxMemberCount)
	b.link(p.JoiningList, p.Joining)
	b.WriteString("人<br/>基金：" + p.Money + " [")
	b.link(p.App, "应用")
	b.WriteString("]<br/>积分：" + p.Mark + " <br/>创建人：")
	if p.HasFounder {
		b.WriteString(string(clanContentLink(p.Founder, p.FounderName)))
		fmt.Fprintf(b, "(ID:%s)<br/>", p.CreateID)
	} else {
		b.link(p.Founder, p.CreateID)
		b.WriteString("(此族长已去西天了)<br/>")
	}
	fmt.Fprintf(b, "创建时间：%s<br/>开放加入：", p.CreatedDate)
	if p.OpenJoin {
		b.WriteString("开放中")
	} else {
		b.WriteString("关闭中")
	}
	b.br()
	for _, pair := range []struct {
		a, z ClanLink
		x, y string
	}{
		{p.Members, p.MemberRank, "家族成员", "成员排行"}, {p.Join, p.Quit, "申请加入", "退出家族"},
		{p.Setup, p.Requests, "家族设定", "审核加入"}, {p.ManageMembers, p.Dissolve, "成员管理", "解除家族"},
		{p.MyInfo, p.BuyPower, "我的信息", "购买能量"}, {p.Chat, p.Forum, "家族聊天", "家族论坛"},
		{p.Admins, p.Arena, "管理人员", "进入争霸"},
	} {
		b.link(pair.a, pair.x)
		b.WriteString(".")
		b.link(pair.z, pair.y)
		b.br()
	}
	b.endBlock()
	b.ad(b.v.Chrome.AdDown)
	b.navigation(p.Return, p.Home, "返回上级", "返回首页", true)
}

func (b *clanBodyWriter) profile() {
	p := b.v.Profile
	b.ad(b.v.Chrome.AdTop)
	title := "用户战绩"
	if clanIsText(b.v) {
		title = ""
	}
	b.block("content", title)
	if p.ListNull {
		b.WriteString("您还没有加入任何一个家族，快去加入吧。<br/>")
	} else {
		b.WriteString("昵称：" + p.Nickname + "<br/>[")
		b.link(p.Details, "查看详细资料")
		b.WriteString("]<br/>所属家族：<br/>")
		for _, r := range p.Clans {
			b.link(r.Link, r.Name)
			b.br()
		}
		b.WriteString("家族族长：")
		if p.IsMaster {
			b.WriteString("是")
		} else {
			b.WriteString("否")
		}
		b.br()
		fmt.Fprintf(b, "加入时间：%s<br/>战斗能量：%s<br/>战斗积分：%s<br/>攻击次数：%s<br/>受攻击次数：%s<br/>", p.JoinDate, p.Power, p.Mark, p.Attacks, p.Attacked)
	}
	b.endBlock()
	b.ad(b.v.Chrome.AdDown)
	b.navigation(p.Return, p.Home, "返回家族", "游戏中心", true)
}

func (b *clanBodyWriter) simple() {
	b.ad(b.v.Chrome.AdTop)
	title := clanTitle(b.v)
	if clanIsText(b.v) {
		title = ""
	}
	b.block("content", title)
	var back, home ClanLink
	if b.v.Kind == ClanRule {
		back, home = b.v.Rule.Return, b.v.Rule.Home
		seconds := "10"
		if clanIsText(b.v) {
			seconds = "5"
		}
		b.WriteString("游戏介绍:<br/>家族间进行争斗,胜者为王,败者为寇!<br/>游戏规则:<br/>")
		fmt.Fprintf(b, "1.进行游戏%s秒后方可进行攻击!<br/>2.每一次攻击相隔至少%s秒!<br/>3.距离上一次攻击%s秒后方可以退出争霸!<br/>", seconds, seconds, seconds)
		b.WriteString("4.家族内部成员不可以互相攻击!<br/>5.攻击力按照个人等级计算!<br/>6.玩家在两分钟内没有刷新页面会自动离线!<br/>")
	} else {
		p := b.v.App
		back, home = p.Return, p.Home
		b.WriteString("目前有以下应用:<br/>1.")
		b.link(p.BuyMembers, "购买最大成员人数")
		b.WriteString("<br/>2.")
		b.link(p.BuyAdminPower, "购买能量分给成员")
		b.br()
	}
	b.endBlock()
	b.ad(b.v.Chrome.AdDown)
	b.navigation(back, home, "返回家族", "游戏中心", true)
}

type clanFormWriter struct {
	b       *clanBodyWriter
	binding ClanFormBinding
}

func (b *clanBodyWriter) form(binding ClanFormBinding, order string) *clanFormWriter {
	b.WriteString(`<form name="f" action="` + html.EscapeString(binding.URL) + `" method="post"`)
	if clanIsText(b.v) {
		b.WriteString(` accept-charset="utf-8" data-original-postfield-order="` + html.EscapeString(order) + `"`)
	}
	b.WriteString(">")
	return &clanFormWriter{b: b, binding: binding}
}
func (f *clanFormWriter) input(kind, name, value, size string) {
	f.b.WriteString(`<input type="` + kind + `" name="` + name + `" value="` + html.EscapeString(value) + `"`)
	if size != "" {
		f.b.WriteString(` size="` + size + `"`)
	}
	if clanIsText(f.b.v) && kind == "text" {
		f.b.WriteString(` data-original-variable="` + name + html.EscapeString(f.b.v.Text.VariableSuffix) + `"`)
	}
	if !f.binding.Bound {
		f.b.WriteString(" disabled")
	}
	f.b.WriteString("/>")
}
func (f *clanFormWriter) hidden(fields ...string) {
	for i := 0; i < len(fields); i += 2 {
		f.input("hidden", fields[i], fields[i+1], "")
	}
}
func (f *clanFormWriter) text(label, name, value, size string) {
	f.b.WriteString(label + "<br/>")
	f.input("text", name, value, size)
	f.b.br()
}
func (f *clanFormWriter) end(label string) {
	f.hidden("csrf", f.binding.CSRF)
	if clanIsText(f.b.v) {
		f.b.WriteString(`<button type="submit"`)
		if !f.binding.Bound {
			f.b.WriteString(" disabled")
		}
		f.b.WriteString(">" + html.EscapeString(label) + "</button>")
	} else {
		f.input("submit", "g", label, "")
		switch f.b.v.Kind {
		case ClanBuyMembers, ClanBuyPower, ClanBuyAdminPower:
			f.b.br()
		}
	}
	f.b.WriteString("</form>")
	if !f.binding.Bound {
		f.b.WriteString(`<span data-clan-unavailable="` + html.EscapeString(f.binding.UnavailableReason) + `">` + html.EscapeString(f.binding.UnavailableReason) + `</span>`)
	}
}

func (b *clanBodyWriter) edit() error {
	compact := clanIsText(b.v)
	if compact || b.v.Kind == ClanSetup {
		b.raw(b.v.Error)
	}
	if !compact {
		b.WriteString(`<div class="subtitle">` + html.EscapeString(clanTitle(b.v)) + `</div>`)
	}
	message := ""
	var binding ClanFormBinding
	var back ClanLink
	switch b.v.Kind {
	case ClanCreate:
		p := b.v.Create
		binding, back = p.Form, p.Return
		switch b.v.Info {
		case "OK":
			message = clanLang(b.v, "创建成功！", "创建成功！", "Successfully Update")
		case "NUMBER":
			message = "所有项不能为空，币数只能数值！"
			if compact {
				message = "所有项不能为空间，币数只能数值！"
			}
		case "MAXCLAN":
			message = "最多创建:" + p.MaxClan + "个家族，您已经创建:" + p.AlreadyCreated + "个了！"
		case "NOMONEY":
			message = "创建需要币:" + p.CreateMoney + "个，您只有:" + p.Balance + "个了！"
		}
	case ClanJoin:
		p := b.v.Join
		binding, back = p.Form, p.Return
		switch b.v.Info {
		case "OK":
			message = "您已经成功发送请求,请耐心等候族长审核!"
		case "NUMBER":
			message = "验证信息不能为空！"
		case "MAXCLAN":
			message = "最多申请:" + p.MaxClanAdd + "个家族，您已经申请:" + p.AlreadyApplied + "个了！"
		case "NOMONEY":
			message = "申请需要币:" + p.JoinMoney + "个，您只有:" + p.Balance + "个了！"
		case "HASEXIT":
			message = "已经是该家族成员,你无需重复加入！"
		}
	case ClanSetup:
		p := b.v.Setup
		binding, back = p.Form, p.Return
		if b.v.Info == "OK" {
			message = clanLang(b.v, "设定成功！", "设定成功！", "Successfully Update")
		}
		if b.v.Info == "NUMBER" {
			message = "所有项不能为空，币数只能数值！"
			if compact {
				message = "所有项不能为空间，币数只能数值！"
			}
		}
	}
	if message != "" {
		b.block("tip", "")
		b.WriteString("<b>" + message + "</b>")
		if compact {
			b.br()
		}
		b.endBlock()
	}
	if b.v.Info != "OK" {
		b.block("content", "")
		order := "action,siteid,classid,backtype,clan_name,joinmoney,sid"
		if b.v.Kind == ClanJoin {
			order = "action,siteid,classid,backtype,id,remark,sid"
		}
		if b.v.Kind == ClanSetup {
			order = "action,siteid,classid,backtype,id,clan_name,clan_joinmoney,clan_img,clan_notice,adminstrator,clan_bbs,sid"
		}
		f := b.form(binding, order)
		if compact {
			f.hidden("action", "gomod", "siteid", b.v.SiteID, "classid", b.v.ClassID, "backtype", b.v.BackType)
			if b.v.Kind != ClanCreate {
				f.hidden("id", b.v.ID)
			}
		}
		switch b.v.Kind {
		case ClanCreate:
			p := b.v.Create
			fmt.Fprintf(b, "创建家族我的经验需要大于%s，需要扣%s币!<br/>", p.NeedLevels, p.CreateMoney)
			f.text("家族名称:", "clan_name", p.Name, "")
			f.text("加入家族所需币数:", "joinmoney", p.JoinMoney, "8")
		case ClanJoin:
			p := b.v.Join
			fmt.Fprintf(b, "家族名称:%s<br/>需要支付%s个%s!<br/>", p.Name, p.JoinMoney, p.MoneyName)
			f.text("验证信息:", "remark", p.Remark, "")
		case ClanSetup:
			p := b.v.Setup
			f.text("家族名称:", "clan_name", p.Name, "")
			f.text("加入家族所需币数:", "clan_joinmoney", p.JoinMoney, "8")
			f.text("家族LOGO:", "clan_img", p.Logo, "")
			b.WriteString("(http://开头或/开头)<br/>")
			f.text("家族公告:", "clan_notice", p.Notice, "")
			f.text("家族管理员:", "adminstrator", p.Administrators, "")
			b.WriteString("(填会员ID,多个用|隔开)<br/>开放加入:<br/>")
			b.WriteString("<select")
			if !compact {
				b.WriteString(` name="clan_join"`)
			} else {
				b.WriteString(` data-original-variable="clan_join` + html.EscapeString(b.v.Text.VariableSuffix) + `" value="True"`)
			}
			if !binding.Bound {
				b.WriteString(" disabled")
			}
			b.WriteString(">")
			if !compact {
				b.WriteString(`<option value="` + html.EscapeString(p.OpenJoinValue) + `">` + html.EscapeString(p.OpenJoinValue) + `</option>`)
			}
			b.WriteString(`<option value="True">True_是</option><option value="False">False_否</option></select><br/>`)
			f.text("绑定论坛栏目ID:", "clan_bbs", p.BBS, "")
			b.WriteString("(可以向站长索取)<br/>")
		}
		if compact {
			f.hidden("sid", b.v.SID)
		} else {
			f.hidden("action", "gomod", "classid", b.v.ClassID, "siteid", b.v.SiteID)
			if b.v.Kind == ClanSetup {
				f.hidden("id", b.v.ID, "backtype", b.v.BackType)
			} else {
				f.hidden("backtype", b.v.BackType)
				if b.v.Kind == ClanJoin {
					f.hidden("id", b.v.ID)
				}
			}
			f.hidden("sid", b.v.SID)
		}
		label := clanLang(b.v, "保 存", "保 存", "save")
		if compact {
			label = clanLang(b.v, "保 存", "保 存", "Save")
			if b.v.Kind == ClanJoin {
				label = "确认申请"
			}
		}
		f.end(label)
		b.endBlock()
	}
	if !compact {
		b.WriteString(`<div class="btBox"><div class="bt1">`)
	}
	if compact || b.v.Kind == ClanJoin {
		b.br()
	}
	b.link(back, clanLang(b.v, "返回上级", "返回上级", "Back to set"))
	b.WriteString(" ")
	if compact || b.v.Kind == ClanJoin {
		b.raw(b.v.GetVS)
	}
	if !compact {
		if b.v.Kind == ClanSetup {
			b.WriteString("</div>")
		} else {
			b.WriteString("</div></div>")
		}
	}
	return nil
}

func (b *clanBodyWriter) config() error {
	p := b.v.Config
	compact := clanIsText(b.v)
	if compact {
		b.raw(b.v.Error)
	} else {
		b.WriteString(`<div class="subtitle">` + html.EscapeString(clanTitle(b.v)) + `</div>`)
	}
	if b.v.Info == "OK" || b.v.Info == "NUMBER" {
		message := "只能数值！"
		if b.v.Info == "OK" {
			message = clanLang(b.v, "更新成功！", "更新成功！", "Successfully Update")
		}
		b.block("tip", "")
		b.WriteString("<b>" + message + "</b>")
		if compact {
			b.br()
		}
		b.endBlock()
	}
	if compact && p.Form.Bound && b.v.Text.ConfigChkAll == nil {
		return errors.New("clan compact config requires actual unresolved chkall binding")
	}
	b.block("content", "")
	f := b.form(p.Form, "action,siteid,classid,backtype,createmoney,weekmenber,addMenberNeedMoney,power,transfermoney,needlvls,maxclan,maxclanadd,addPowerNeedMoney,chkall,sid")
	if compact {
		f.hidden("action", "gomod", "siteid", b.v.SiteID, "classid", b.v.ClassID, "backtype", b.v.BackType)
	}
	names := []string{"createmoney", "weekmenber", "addMenberNeedMoney", "power", "addPowerNeedMoney", "transfermoney", "needlvls", "maxclan", "maxclanadd"}
	labels := []string{"[0]创建家族需要币:", "[1]默认最大人数:", "[2]每增加一个人需要币:", "[3]默认战斗力", "[4]一个币能购买多少战斗能量:", "[5]转让家族需要币:", "[6]创建家族需要经验大于:", "[7]每人最多创建族数", "[8]每人最多加入家族数"}
	if !compact {
		labels[5] = "[4]转让家族需要币:"
		labels[6] = "[5]创建家族需要经验大于:"
		labels[7] = "[6]每人最多创建家族数"
		labels[8] = "[7]每人最多加入家族数"
	}
	for i, name := range names {
		b.WriteString(labels[i] + "<br/>")
		f.input("text", name, p.Parameters[i], "8")
		if i >= 7 {
			b.WriteString("个")
		}
		b.br()
	}
	if compact {
		value := ""
		if b.v.Text.ConfigChkAll != nil {
			value = *b.v.Text.ConfigChkAll
		}
		f.hidden("chkall", value, "sid", b.v.SID)
	} else {
		f.hidden("action", "gomod", "classid", b.v.ClassID, "siteid", b.v.SiteID, "backtype", b.v.BackType, "sid", b.v.SID)
	}
	label := clanLang(b.v, "保 存", "保 存", "save")
	if compact {
		label = clanLang(b.v, "保 存", "保 存", "Save")
	}
	f.end(label)
	if !compact {
		b.WriteString("</form>")
	}
	b.endBlock()
	if compact {
		b.br()
	} else {
		b.WriteString(`<div class="btBox"><div class="bt1">`)
	}
	b.link(p.Return, clanLang(b.v, "返回上级", "返回上级", "Back to set"))
	b.WriteString(" ")
	b.raw(b.v.GetVS)
	if !compact {
		b.WriteString("</div></div>")
	}
	return nil
}

func (b *clanBodyWriter) confirmation() {
	compact := clanIsText(b.v)
	var p *ClanConfirmationPage
	confirm, success, backLabel := clanLang(b.v, "确定要删除此条记录吗？是！", "確定要刪除此條記錄嗎？是！", "Are you sure? YES"), clanLang(b.v, "删除成功！", "刪除成功！", "Deleted successfully!"), clanLang(b.v, "返回列表", "返回列表", "Back to list")
	title := clanLang(b.v, "删除操作", "刪除操作", "delete")
	switch b.v.Kind {
	case ClanDeleteMember:
		p = b.v.DeleteMember
	case ClanDeleteChat:
		p = b.v.DeleteChat
	case ClanQuit:
		p = b.v.Quit
		confirm = "确定退出"
		success = clanLang(b.v, "退出成功！", "退出成功！", "Deleted successfully!")
		backLabel = "返回家族"
		title = clanLang(b.v, "退出操作", "退出操作", "delete")
	}
	if !compact {
		b.WriteString(`<div class="subtitle">` + title + `</div>`)
	}
	switch b.v.Info {
	case "":
		b.block("content", "")
		b.link(p.Confirm, confirm)
		if compact {
			b.br()
		}
		b.endBlock()
	case "OK":
		b.block("tip", "")
		b.WriteString("<b>" + success + "</b>")
		if compact {
			b.br()
		}
		b.endBlock()
	default:
		if !compact {
			b.WriteString(`<div class="tip">`)
		}
		b.raw(ClanSourceText{Value: &b.v.Info})
		if !compact {
			b.WriteString("</div>")
		}
	}
	if compact {
		b.br()
	} else {
		b.WriteString(`<div class="bt1">`)
	}
	b.link(p.Return, backLabel)
	if compact {
		b.raw(b.v.GetVS)
	} else {
		b.WriteString("</div>")
	}
}

func (b *clanBodyWriter) dissolve() error {
	p := b.v.Dissolve
	compact := clanIsText(b.v)
	if b.v.Info == "" {
		b.block("content", "")
		b.WriteString("家族：" + p.Name + "<br/>我是本家族族长。<br/>")
		b.endBlock()
		if compact {
			b.WriteString("----------<br/>")
		}
		b.block("content", func() string {
			if compact {
				return ""
			}
			return "转让家族"
		}())
		f := b.form(p.Transfer, "action,siteid,classid,id,touserid,sid")
		if compact {
			f.hidden("action", "chang", "siteid", b.v.SiteID, "classid", b.v.ClassID, "id", b.v.ID)
		}
		f.text("输入要转让给会员ID:", "touserid", p.ToUserID, "")
		b.WriteString("转让家族需要" + p.TransferMoney + "个" + p.MoneyName + "。<br/>")
		if compact {
			f.hidden("sid", b.v.SID)
		} else {
			f.hidden("action", "chang", "classid", b.v.ClassID, "siteid", b.v.SiteID, "id", b.v.ID, "sid", b.v.SID)
		}
		f.end("确定转让")
		b.endBlock()
		if compact {
			b.WriteString("<br/>----------<br/>")
		}
		b.block("content", func() string {
			if compact {
				return ""
			}
			return clanLang(b.v, "解除家族", "解除家族", "delete")
		}())
		f = b.form(p.Dissolve, "action,siteid,classid,id,why,sid")
		if compact {
			f.hidden("action", "godel", "siteid", b.v.SiteID, "classid", b.v.ClassID, "id", b.v.ID)
		}
		f.text("解除原因:", "why", p.Why, "")
		if compact {
			f.hidden("sid", b.v.SID)
		} else {
			f.hidden("action", "godel", "classid", b.v.ClassID, "siteid", b.v.SiteID, "id", b.v.ID, "sid", b.v.SID)
		}
		label := "确定解除"
		if compact {
			label = "确认解除"
		}
		f.end(label)
		b.endBlock()
		if compact {
			b.WriteString("<br/>----------<br/>")
		}
	} else {
		message := b.v.Info
		if b.v.Info == "CHANGOK" {
			message = "转让家族成功！"
		}
		if b.v.Info == "DELOK" {
			message = "解除家族成功！"
		}
		b.block("tip", "")
		if b.v.Info == "CHANGOK" || b.v.Info == "DELOK" {
			b.WriteString("<b>" + message + "</b>")
			if compact {
				b.br()
			}
		} else {
			b.WriteString(message)
		}
		b.endBlock()
	}
	if compact {
		b.br()
	} else {
		b.WriteString(`<div class="bt1">`)
	}
	b.link(p.Return, "家族首页")
	if compact {
		b.raw(b.v.GetVS)
	} else {
		b.WriteString("</div>")
	}
	return nil
}

func (b *clanBodyWriter) attack() {
	compact := clanIsText(b.v)
	if compact {
		b.raw(b.v.Error)
	} else {
		b.WriteString(`<div class="subtitle">` + html.EscapeString(clanTitle(b.v)) + `</div>`)
	}
	if b.v.Info == "OK" {
		b.block("tip", "")
		b.WriteString("<b>" + clanLang(b.v, "攻击成功！", "攻击成功！", "Successfully Update") + "</b>")
		if compact {
			b.br()
		}
		b.endBlock()
	}
	if compact {
		b.br()
	} else {
		b.WriteString(`<div class="btBox"><div class="bt1">`)
	}
	b.link(b.v.Attack.Return, clanLang(b.v, "返回上级", "返回上级", "Back to set"))
	b.WriteString(" ")
	if compact {
		b.raw(b.v.GetVS)
	} else {
		b.WriteString("</div></div>")
	}
}

func clanPurchase(v ClanPageView) *ClanPurchasePage {
	switch v.Kind {
	case ClanBuyMembers:
		return v.BuyMembers
	case ClanBuyPower:
		return v.BuyPower
	case ClanBuyAdminPower:
		return v.BuyAdminPower
	}
	return nil
}

func (b *clanBodyWriter) purchase() error {
	p := clanPurchase(b.v)
	compact := clanIsText(b.v)
	if !compact {
		title := "购买能量"
		if b.v.Kind == ClanBuyMembers {
			title = "购买成员数"
		}
		b.WriteString(`<div class="subtitle">` + title + `</div><div class="tip">`)
	}
	b.raw(b.v.Error)
	message := ""
	switch b.v.Info {
	case "OK":
		message = clanLang(b.v, "操作成功！", "操作成功！", "Successfully Update")
	case "CLOSE":
		message = "站长关闭此功能！"
	case "PWERR":
		message = "密码错误！"
	case "NUM":
		message = "金额需要数字！"
	case "NOTUSER":
		message = "用户不存！"
	case "MAXMONEY":
		message = "每次不能大于￥:1000.00！"
	case "WAITING":
		if compact {
			message = "请再过" + b.v.WaitingSeconds + "秒后操作！"
		}
	case "NOTMONEY":
		switch b.v.Kind {
		case ClanBuyMembers:
			message = "家族基金只有" + p.ClanMoney + "！"
			if !compact {
				message += "不够呢。"
			}
		case ClanBuyPower:
			message = "我的随身有有" + p.Balance + "！"
			if !compact {
				message = "我随身有" + p.Balance + "！不够呢。"
			}
		case ClanBuyAdminPower:
			message = "家族基金只有" + p.ClanMoney + "！不够呢。至少要" + p.MinimumSpend
		}
	}
	if message != "" {
		b.WriteString("<b>" + message + "</b><br/>")
	}
	if !compact {
		b.WriteString("</div>")
	}
	if b.v.Info != "OK" && b.v.Info != "CLOSE" {
		if compact && p.Form.Bound && b.v.Text.PurchaseToUserID == nil {
			return errors.New("clan compact purchase requires actual unresolved touserid binding")
		}
		b.block("content", "")
		f := b.form(p.Form, "action,siteid,backurl,id,touserid,tomoney,changePW,sid")
		if compact {
			f.hidden("action", "add", "siteid", b.v.SiteID, "backurl", p.BackURL, "id", b.v.ID)
			value := ""
			if b.v.Text.PurchaseToUserID != nil {
				value = *b.v.Text.PurchaseToUserID
			}
			f.hidden("touserid", value)
		}
		switch b.v.Kind {
		case ClanBuyMembers:
			fmt.Fprintf(b, "当前允许加入最大成员数 %s 个<br/>当前家族基金：%s 个<br/><b>每增加一个成员 = %s 个%s</b><br/>", p.MaxMemberCount, p.ClanMoney, p.State, p.MoneyName)
		case ClanBuyPower:
			fmt.Fprintf(b, "我当前有%s个%s<br/>我当前战斗能量：%s <br/><b>1 个%s = %s 个战斗能量</b><br/>", p.Balance, p.MoneyName, p.Power, p.MoneyName, p.State)
		case ClanBuyAdminPower:
			fmt.Fprintf(b, "当前成员数 %s 个<br/>当前家族基金：%s 个<br/><b>每增加一个能量 = %s 个%s</b><br/>购买总能量后平均分配给每个成员。<br/>", p.MemberCount, p.ClanMoney, p.State, p.MoneyName)
		}
		f.text("输入"+p.MoneyName+"：", "tomoney", p.ToMoney, "")
		f.text("我的密码：", "changePW", "", "")
		if compact {
			f.hidden("sid", b.v.SID)
		} else {
			f.hidden("siteid", b.v.SiteID, "backurl", p.BackURL, "sid", b.v.SID, "id", b.v.ID, "action", "add")
		}
		f.end(clanLang(b.v, "确定", "确定", "submit"))
		if compact {
			b.WriteString("<br/><br/>")
		}
		b.endBlock()
	}
	b.navigation(p.Return, p.Home, "返回源来页", "返回首页", false)
	return nil
}
