package render

import (
	"strings"
	"testing"
)

func TestVisiteIndexRendersOriginalWebFormsControls(t *testing.T) {
	body := VisiteIndex(VisiteIndexPage{
		VTotal: "748", SiteName: `A<&"`, HomeContent: `简介<&"`, Online: "3",
		VTotal2: "748", VTotal1: "81", DateCount: "5659", AverageCount: "0",
		GuessToday: "48.5", VStartTime: "2011/5/1", StatisticsDisabled: true,
		LoadPageTime: "1.25", StartupMessage: "保存成功！",
	})
	checks := []string{
		`<form method="post" action="./index.aspx" id="form1">`,
		`<input name="tb_vtotal" type="text" value="748" id="tb_vtotal" disabled="disabled" class="aspNetDisabled" />`,
		`<input name="tb_sitename" type="text" value="A&lt;&amp;&quot;" id="tb_sitename" />`,
		`<input name="tb_homecontent" type="text" value="简介&lt;&amp;&quot;" id="tb_homecontent" style="height:100px;width:200px;" />`,
		`<span id="fonline" style="color:Black;font-weight:normal;">3</span>`,
		`<input type="submit" name="btnSave" value=" 保存更新 " id="btnSave" class="bt" />`,
		`页面执行时间：1.25&nbsp;毫秒！`,
		`alert('保存成功！')`,
	}
	for _, check := range checks {
		if !strings.Contains(body, check) {
			t.Fatalf("missing rendered segment %q", check)
		}
	}
	for _, forbidden := range []string{"<%@", "<asp:", `runat="server"`, `<span id="vtotal"`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("unrendered WebForms segment %q", forbidden)
		}
	}
}
