package auth

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type wapContentPaginationOriginalPage struct {
	Version  legacy.Text                `json:"ver"`
	Language legacy.Text                `json:"lang"`
	Total    string                     `json:"total"`
	Size     string                     `json:"size"`
	Page     string                     `json:"page"`
	URL      legacy.Text                `json:"url"`
	Result   legacy.Text                `json:"result"`
	Error    wapPaginationOriginalError `json:"error"`
}

type wapContentPaginationOriginalConfig struct {
	System legacy.Text                `json:"system"`
	Local  legacy.Text                `json:"local"`
	Result legacy.Text                `json:"result"`
	Error  wapPaginationOriginalError `json:"error"`
}

func TestWAPBBSViewContentLeavesOriginalRetainedIL(t *testing.T) {
	compressed, err := os.ReadFile("testdata/csharp_wap_content_pagination_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(compressed)) != "5AE9B7864515D8EECD60840585D939365ED1E2E5FE53C738B2284E33A0537066" {
		t.Fatal("independent complete content pagination gzip freeze changed")
	}
	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	closeErr := reader.Close()
	if err != nil || closeErr != nil {
		t.Fatal("complete original content leaf freeze could not be decoded", err, closeErr)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "7A216E32E63491DB68515C660D93B882F6C42BDBF40AB99D80BF346C2DF02FFC" {
		t.Fatal("decompressed raw original content leaf receipt changed")
	}
	var fixture struct {
		Version      int    `json:"version"`
		SourceSHA256 string `json:"source_sha256"`
		Shapes       []struct {
			Method       string   `json:"method"`
			Instructions int      `json:"instructions"`
			Handlers     int      `json:"handlers"`
			ILSHA256     string   `json:"il_sha256_utf8"`
			IL           []string `json:"il"`
		} `json:"shapes"`
		Pages   []wapContentPaginationOriginalPage   `json:"pages"`
		Configs []wapContentPaginationOriginalConfig `json:"configs"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Version != 1 || fixture.SourceSHA256 != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(fixture.Pages) != 326 || len(fixture.Configs) != 144 || len(fixture.Shapes) != 2 {
		t.Fatal("complete original content leaf identity or coverage differs")
	}
	for i, shape := range fixture.Shapes {
		method, count, hash := "System.String KeLin.ClassManager.Tool.WapTool::GetPageContentLink(System.String,System.String,System.Int64,System.Int64,System.Int64,System.String)", 620, "801D18EC6E03219EA46B65D9F6E0521EB8ACF470B3B16BC2E87DBF86AA75D440"
		if i == 1 {
			method, count, hash = "System.String KeLin.ClassManager.Tool.WapTool::GetSystemAndMyConfig(System.String,System.String)", 102, "EF9541E012A99384207FF8D5BF789D74B2B5AE117716B3735EE52F65B304D56F"
		}
		if shape.Method != method || shape.Instructions != count || len(shape.IL) != count || shape.Handlers != 0 || shape.ILSHA256 != hash || fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))) != hash {
			t.Fatal("unmodified original content leaf full IL/shape differs", i)
		}
	}
	parse := func(value string) int64 {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			t.Fatal("original raw Int64 parameter is malformed", err)
		}
		return n
	}
	for i, want := range fixture.Pages {
		t.Run("page-"+strconv.Itoa(i), func(t *testing.T) {
			result, err := WAPGetPageContentLink(want.Version, want.Language, parse(want.Total), parse(want.Size), parse(want.Page), want.URL)
			got := want
			got.Result, got.Error = result, wapPaginationErrorSnapshot(err)
			if !reflect.DeepEqual(got, want) {
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(want)
				t.Errorf("independent original content paging full UTF16/exception chain mismatch\ngot: %s\nwant: %s", g, w)
			}
		})
	}
	for i, want := range fixture.Configs {
		t.Run("config-"+strconv.Itoa(i), func(t *testing.T) {
			got := want
			got.Result = WAPGetSystemAndMyConfig(want.System, want.Local)
			got.Error = wapPaginationErrorSnapshot(nil)
			if !reflect.DeepEqual(got, want) {
				g, _ := json.Marshal(got)
				w, _ := json.Marshal(want)
				t.Errorf("independent original system/local config full UTF16/errors mismatch\ngot: %s\nwant: %s", g, w)
			}
		})
	}
}
