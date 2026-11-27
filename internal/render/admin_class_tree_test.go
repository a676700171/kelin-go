package render

import (
	"database/sql"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestClassGridAgainstNativeWebForms(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_class_tree_grid.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		Cases []struct {
			Page int
			Rows [][]string
			HTML string
		}
	}
	if err = json.Unmarshal(data, &evidence); err != nil {
		t.Fatal(err)
	}
	for _, c := range evidence.Cases {
		var rows []repository.ClassTreeRow
		for _, values := range c.Rows {
			row := repository.ClassTreeRow{Name: sql.NullString{String: values[1], Valid: true}, TypeName: sql.NullString{String: values[2], Valid: true}}
			id, err := strconv.ParseInt(values[0], 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			row.ID = id
			if err := row.Rank.Scan(values[3]); err != nil {
				t.Fatal(err)
			}
			if err := row.Hits.Scan(values[4]); err != nil {
				t.Fatal(err)
			}
			if values[5] != "" {
				value, err := time.ParseInLocation("2006/1/2 15:04:05", values[5], legacy.Shanghai())
				if err != nil {
					t.Fatal(err)
				}
				row.Created = sql.NullTime{Time: value, Valid: true}
			}
			rows = append(rows, row)
		}
		if got := RenderClassGrid(rows, c.Page, 30); got != c.HTML {
			t.Fatalf("native DataGrid mismatch for page %d (got %d bytes, expected %d)", c.Page, len(got), len(c.HTML))
		}
	}
}

func TestClassTreeOriginalNavigationAndAssets(t *testing.T) {
	p := AdminClassTreePage{SiteID: "1000", ParentID: "15", Page: 1, PageSize: 30, LoadPageTime: "1.5", Tree: []repository.ClassTreeRow{{ID: 16, Parent: sql.NullInt64{Int64: 15, Valid: true}, Name: sql.NullString{String: "子栏目", Valid: true}}}}
	body := AdminClassTree(p)
	for _, token := range []string{`d.add('16','15','子栏目','ClassTree.aspx?classid=16&childid=15');`, `上级ID:15`, `addClass.aspx?siteid=1000&classid=15&backurl=ClassTree.aspx`, `modifyClass.aspx?backurl=ClassTree.aspx%3Fclassid=15&classid=`, `name="tb_itemid"`, `name="txtKeyword"`, `name="bt_find"`, `name="tb_pagecount"`, `name="CommandType"`, `../NetCSS/classtree.js`, `../NetCSS/teamdtree.css`} {
		if !strings.Contains(body, token) {
			t.Fatalf("original ClassTree token missing: %s", token)
		}
	}
	if strings.Contains(body, "<%") || strings.Contains(body, "<asp:") || strings.Contains(body, "<webdiyer:") {
		t.Fatal("untranslated server control remains")
	}
	if !strings.Contains(AdminClassTreeEnhanced(p), `name="viewport"`) {
		t.Fatal("mobile viewport missing")
	}
}

func TestClassPagerAgainstSuppliedNativeAssembly(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_class_pager.json")
	if err != nil {
		t.Fatal(err)
	}
	var evidence struct {
		Cases []struct {
			Total, Requested, Page int
			HTML                   string
		}
	}
	if err := json.Unmarshal(data, &evidence); err != nil {
		t.Fatal(err)
	}
	for _, c := range evidence.Cases {
		got := classTreePageLinks(AdminClassTreePage{Total: c.Total, Page: c.Requested, PageSize: 30})
		if got != c.HTML {
			t.Fatalf("native pager mismatch: total=%d requested=%d got=%d expected=%d", c.Total, c.Requested, len(got), len(c.HTML))
		}
	}
}
