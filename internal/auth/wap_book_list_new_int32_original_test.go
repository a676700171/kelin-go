package auth

import (
	"encoding/json"
	"os"
	"testing"
)

func TestWAPBookListNewInt32BoundariesOriginal(t *testing.T) {
	data, err := os.ReadFile("testdata/csharp_wap_bbs_new_page_int32_boundary.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		SourceHash string `json:"source_sha256"`
		ClassHash  string `json:"class_sha256"`
		Cases      []bookNewOriginalCase
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if oracle.SourceHash != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" ||
		oracle.ClassHash != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || len(oracle.Cases) != 4 {
		t.Fatal("independent original Int32 boundary evidence changed")
	}
	for _, c := range oracle.Cases {
		t.Run(c.Name, func(t *testing.T) { testBookNewOriginalCase(t, c) })
	}
}
