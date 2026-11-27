package render

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestOriginalAddClassRender(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_add_class.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Renders []struct {
			Fields map[string]string
			Jump   *string
			HTML   string
		}
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Renders) != 18 {
		t.Fatal("original render oracle is incomplete")
	}
	for i, c := range v.Renders {
		p := AdminAddClassPage{First: c.Fields["strFirst"], Second: c.Fields["strSecond"], ParentName: c.Fields["strCN"], ParentID: c.Fields["strClassID"], SiteID: c.Fields["strUserId"], SID: c.Fields["SID"], Javascript: c.Fields["strJavascript"], Stat: c.Fields["stat"], Message: c.Fields["strMessage"], BackURL: c.Fields["backurl"]}
		if c.Jump != nil {
			p.RefreshJump = *c.Jump
		}
		if got := AdminAddClass(p); got != c.HTML {
			t.Fatalf("original inline render case %d differs", i)
		}
		got := AdminAddClassEnhanced(p)
		if strings.Contains(got, "<%") || strings.Contains(got, `document.all("panel")`) || !strings.Contains(got, `accept-charset="utf-8"`) {
			t.Fatal("live preview adapter incomplete")
		}
	}
}

func TestEnhancedAddClassResponsiveTable(t *testing.T) {
	body := AdminAddClassEnhanced(AdminAddClassPage{})
	// All table levels must become blocks; a table-row-group still divides
	// the width into anonymous cells around the original colspan header.
	for _, want := range []string{
		"form > table, form > table > tbody, form > table > tbody > tr { display:block;width:100%; }",
		"form > table > tbody > tr > td { display:block;width:100%!important;box-sizing:border-box;",
		"form > table > tbody > tr.title > td { min-height:2px;padding:0; }",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("responsive add-class table missing %q", want)
		}
	}
}
