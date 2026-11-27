package render

import (
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func TestOriginalMobileAddClassBody(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_mobile_add_class.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Renders []struct {
			Ver, Lang, Info string
			Empty           bool `json:"empty_templates"`
			HTML            string
		}
	}
	if err := json.Unmarshal(raw, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Renders) != 72 {
		t.Fatal("mobile inline oracle incomplete")
	}
	for i, c := range oracle.Renders {
		p := MobileAddClassPage{Ver: c.Ver, Lang: c.Lang, Info: c.Info, HTTPStart: "http://wap.example.test/", SiteID: "1000", ClassID: "0", SID: "sid<&", R: "12345", ParentName: "栏目首页", ClassName: "栏目<&", TypeID: "4", IsModel: "10", AdminUsername: "1000|1001", Rank: "2", NeedMoney: "1", SubMoney: "2", AllowUser: "3|4", Password: "plain", RowRemark: "[br]", IsHidden: "1"}
		if !c.Empty {
			p.Templates = []repository.ClassTemplate{{ID: 4, Name: sql.NullString{String: "文章<&", Valid: true}}, {ID: 2, Name: sql.NullString{String: "普通栏目", Valid: true}}}
		}
		// The original oracle deliberately stubs these three outer helpers.
		got := "[TOP:" + getLang("新增栏目|新增栏目|add class", p.Lang) + "]" + MobileAddClassBody(p, "[VS]") + "[DOWN]"
		if got != c.HTML {
			t.Fatalf("mobile inline case %d (ver=%s lang=%s info=%s empty=%t) differs", i, c.Ver, c.Lang, c.Info, c.Empty)
		}
		if c.Info == "OK" && (strings.Contains(got, "<form") || strings.Contains(got, "<input")) {
			t.Fatal("success must not render the original form")
		}
	}
}

func TestMobileAddClassKeepsPreparedMarkupAndErrors(t *testing.T) {
	p := MobileAddClassPage{Ver: "2", ClassName: "&lt;already-filtered", Error: "failure<br/>detail", Templates: []repository.ClassTemplate{{ID: 4}}}
	body := MobileAddClassBody(p, "[VS]")
	if !strings.Contains(body, `value="&lt;already-filtered"`) || !strings.Contains(body, `<option value="4"></option>`) || !strings.HasSuffix(body, "[VS]</div>failure<br/>detail") {
		t.Fatal("prepared input, null template name or error placement changed")
	}
}
