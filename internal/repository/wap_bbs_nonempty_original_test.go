package repository

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These expectations were measured by the unchanged native SQL procedure,
// complete original DAL mapper, verbatim ASPX and original pagination leaves.
// This contract does not execute MySQL/Go rendering or infer their answers.
func TestWAPBBSNonemptyOriginalFrozenLedger(t *testing.T) {
	nativeRaw, err := os.ReadFile("testdata/sql_wap_bbs_nonempty_v1.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(nativeRaw)) != "1D84C5CBE82F95350022B23D10F5BA5A295C8E5D46F12224961C7CEF97726768" {
		t.Fatal("independent native nonempty receipt changed", err)
	}
	archive, err := os.Open("../auth/testdata/csharp_wap_bbs_nonempty_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	reader, err := gzip.NewReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	renderRaw, err := io.ReadAll(reader)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(renderRaw)) != "58B7496B48968CBCA1DDDA4894FE24E0ECAE3EBF8FD9079A6909277BD3188592" {
		t.Fatal("independent original nonempty ASPX/pager receipt changed", err)
	}
	type modelCell struct {
		Kind, Number string
		Text         legacy.Text
	}
	type nativeCase struct {
		Name, Action, ClassID string
		Page                  int                    `json:"page_index"`
		PageSize              int                    `json:"page_size"`
		Count                 int                    `json:"count"`
		CountIDs              []string               `json:"count_ids"`
		PageIDs               []string               `json:"page_ids"`
		Models                []map[string]modelCell `json:"original_models"`
		Predicate             legacy.Text            `json:"original_condition_utf16"`
	}
	var native struct {
		Version  int
		Identity string
		Count    int          `json:"case_count"`
		Max      string       `json:"real_max_per_page"`
		Before   string       `json:"source_before_witness_sha256"`
		After    string       `json:"source_after_witness_sha256"`
		Same     bool         `json:"same_session_verified"`
		Removed  bool         `json:"temporary_fixture_removed"`
		Absent   bool         `json:"independent_physical_fixture_absent"`
		Cases    []nativeCase `json:"cases"`
	}
	if err := json.Unmarshal(nativeRaw, &native); err != nil {
		t.Fatal(err)
	}
	if native.Version != 1 || native.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || native.Count != 12 || len(native.Cases) != 12 || native.Max != "10" || native.Before != "5FE29B711D871778E77B5CA4D74933918B30FA88F417437260421F65625A15C1" || native.After != native.Before || !native.Same || !native.Removed || !native.Absent {
		t.Fatal("native complete source/owned fixture ledger differs")
	}
	type renderCase struct {
		Name, Action, ClassID string
		Page                  int `json:"page_index"`
		Count                 int
		PageIDs               []string    `json:"page_ids"`
		Builder               legacy.Text `json:"post_builder_utf16"`
		PostHrefs             []string    `json:"post_hrefs"`
		ReplyHrefs            []string    `json:"reply_hrefs"`
		PagingHrefs           []string    `json:"paging_hrefs"`
	}
	var render struct {
		Version int
		Count   int          `json:"case_count"`
		Native  string       `json:"native_receipt_sha256"`
		Cases   []renderCase `json:"cases"`
	}
	if err := json.Unmarshal(renderRaw, &render); err != nil {
		t.Fatal(err)
	}
	if render.Version != 1 || render.Count != 12 || len(render.Cases) != 12 || render.Native != fmt.Sprintf("%X", sha256.Sum256(nativeRaw)) {
		t.Fatal("original render-to-native receipt provenance differs")
	}
	expected := map[string]struct {
		count int
		ids   string
	}{
		"new-root-page1":     {20, "120,119,118,117,116,115,114,113,112,111"},
		"new-root-page2":     {20, "110,109,108,107,106,105,104,103,102,101"},
		"new-class42-page1":  {16, "121,120,119,113,112,111,110,109,108,107"},
		"new-class42-page2":  {16, "106,105,104,103,102,101"},
		"hot-root-page1":     {20, "101,102,103,104,105,106,107,108,109,110"},
		"hot-root-page2":     {20, "111,112,113,114,115,116,117,118,119,120"},
		"hot-class42-page1":  {15, "101,102,103,104,105,106,107,108,109,110"},
		"hot-class42-page2":  {15, "111,112,113,119,120"},
		"good-root-page1":    {18, "118,117,116,115,114,113,112,111,110,109"},
		"good-root-page2":    {18, "108,107,106,105,104,103,102,101"},
		"good-class42-page1": {13, "113,112,111,110,109,108,107,106,105,104"},
		"good-class42-page2": {13, "103,102,101"},
	}
	seen := make(map[string]bool)
	for i, c := range native.Cases {
		r := render.Cases[i]
		e, ok := expected[c.Name]
		if !ok || seen[c.Name] || c.Count != e.count || strings.Join(c.PageIDs, ",") != e.ids || c.PageSize != 10 || len(c.CountIDs) != c.Count || len(c.Models) != len(c.PageIDs) {
			t.Fatal("complete independently measured native Count/Page ledger differs", c.Name)
		}
		seen[c.Name] = true
		if c.Name != r.Name || c.Action != r.Action || c.ClassID != r.ClassID || c.Page != r.Page || c.Count != r.Count || !slices.Equal(c.PageIDs, r.PageIDs) || len(r.PostHrefs) != len(c.PageIDs) || len(r.ReplyHrefs) != len(c.PageIDs) {
			t.Fatal("original native/DAL/template row correspondence differs", c.Name)
		}
		for j, id := range c.PageIDs {
			model := c.Models[j]
			if len(model) != 33 || model["id"].Number != id || model["userid"].Number != "0" || model["sysid"].Number != "0" || model["reDate"].Number != "0" || model["book_date"].Number != "639290448000000000" {
				t.Fatal("original 19-field/33-property mapper defaults changed", c.Name, id)
			}
			post := "http://127.0.0.1:8080/bbs/book_view.aspx?siteid=1000&amp;classid=" + model["book_classid"].Number + "&amp;id=" + id + "&amp;lpage=" + strconv.Itoa(c.Page) + "&amp;sid=-4-0-0-0-320"
			reply := strings.Replace(post, "book_view.aspx?", "book_re.aspx?actoin=class&amp;", 1)
			reply = strings.Replace(reply, "&amp;lpage=", "&amp;getTotal=0&amp;lpage=", 1)
			if r.PostHrefs[j] != post || r.ReplyHrefs[j] != reply || !bytes.Contains([]byte(r.Builder.String()), []byte(post)) || !bytes.Contains([]byte(r.Builder.String()), []byte("fixture-post-"+id)) {
				t.Fatal("original post/reply URL or complete post-builder output differs", c.Name, id)
			}
		}
		page := 2
		if c.Page == 2 {
			page = 1
		}
		url := "http://127.0.0.1:8080/bbs/book_list.aspx?action=" + c.Action + "&amp;siteid=1000&amp;classid=" + c.ClassID + "&amp;getTotal=" + strconv.Itoa(c.Count) + "&amp;sid=-4-0-0-0-320&amp;page=" + strconv.Itoa(page)
		if len(r.PagingHrefs) != 1 || r.PagingHrefs[0] != url {
			t.Fatal("complete original page1/page2 href differs", c.Name, r.PagingHrefs)
		}
		if c.ClassID == "42" && (slices.Contains(c.CountIDs, "114") || slices.Contains(c.CountIDs, "115")) || slices.Contains(c.CountIDs, "122") {
			t.Fatal("direct-child class/site isolation changed", c.Name)
		}
		unchecked := c.Action == "new" && c.ClassID == "42"
		if slices.Contains(c.CountIDs, "121") != unchecked || strings.Contains(c.Predicate.String(), "ischeck=0") == unchecked {
			t.Fatal("original nonroot-new unchecked-row behavior changed", c.Name)
		}
	}
	if len(seen) != 12 {
		t.Fatal("original nonempty action/root/page matrix incomplete")
	}
}
