package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const viewChargeExtraOriginalRawSHA = "829469A4053E334D98FF6C7435957AB7C2C6CE96894CDB3EFCF8727DD900FF9A"

// The optional original replay has an independent identity; the first frozen
// 74 records, default oracle path and original store audit remain unchanged.
func readViewChargeExtraOriginal(t *testing.T) ([]viewChargeOriginalCase, viewChargeOriginalAudit) {
	t.Helper()
	f, err := os.Open("testdata/csharp_wap_bbs_view_charge_extra_v1.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	r, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	h := sha256.New()
	stream := io.TeeReader(r, h)
	d := json.NewDecoder(stream)
	var receipt struct {
		Version    int
		WebsiteSHA string `json:"website_sha256"`
		ClassSHA   string `json:"class_sha256"`
		Audit      viewChargeOriginalAudit
		Cases      []viewChargeOriginalCase
		Scope      string
		Boundary   string
	}
	if err := d.Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	var trailing any
	if err := d.Decode(&trailing); err != io.EOF {
		t.Fatal("extra charge trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", h.Sum(nil)) != viewChargeExtraOriginalRawSHA || receipt.Version != 1 || receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("extra charge original raw/DLL identity differs")
	}
	if !strings.Contains(receipt.Scope, "IL_2559") || !strings.Contains(receipt.Boundary, "UA, IP") || !strings.Contains(receipt.Boundary, "never executed") {
		t.Fatal("extra charge original-only scope differs")
	}
	_, baseline := readViewChargeOriginal(t)
	if !reflect.DeepEqual(receipt.Audit, baseline) || len(receipt.Cases) != 13 {
		t.Fatal("extra original retained IL/dispatch/store/terminal audit differs")
	}
	return receipt.Cases, receipt.Audit
}

func TestWAPBookViewChargeExtraOriginalFrozenEvidence(t *testing.T) {
	cases, _ := readViewChargeExtraOriginal(t)
	terminals := map[string]int{}
	names := map[string]bool{}
	for _, c := range cases {
		if names[c.Name] || !strings.HasPrefix(c.Name, "extra-") || c.Name != c.Input.Name.String() || c.Completed || c.Forbidden != 0 || c.CatchEntries != 1 || c.TerminalBoundaries != 1 || len(c.Events) < 2 || c.Error.Exception != "LegacyWapBBSViewChargeGateOracle+CatchBoundary" || c.Error.Cause != "LegacyWapBBSViewChargeGateOracle+Terminal" || c.Error.Terminal != c.Input.ExpectedTerminal.String() {
			t.Fatal("extra original case escaped controlled first terminal", c.Name)
		}
		names[c.Name] = true
		last := c.Events[len(c.Events)-1]
		var caught struct {
			Offset    int `json:"original_offset"`
			Exception string
			Message   legacy.Text
		}
		if err := json.Unmarshal(last.Details, &caught); err != nil {
			t.Fatal(err)
		}
		if last.Stage != "original-outer-catch-entry" || caught.Offset != 0x55c3 || caught.Exception != c.Error.Cause || !reflect.DeepEqual(caught.Message, c.Error.Message) || !reflect.DeepEqual(last.State, c.State) || c.Events[len(c.Events)-2].Stage != c.Error.Terminal+"-terminal" {
			t.Fatal("extra original catch cause/terminal/state differs", c.Name)
		}
		for _, e := range c.Events {
			if len(e.State.Fields) != 31 || len(e.State.Inputs) != 7 || !e.State.MainSame || len(e.State.User) == 0 || len(e.State.Site) == 0 || len(e.State.Column) == 0 {
				t.Fatal("extra original full frame/model snapshot missing", c.Name, e.Stage)
			}
		}
		terminals[c.Error.Terminal]++
	}
	if !reflect.DeepEqual(terminals, map[string]int{"pre-next": 11, "write-sql": 2}) {
		t.Fatal("extra original exact terminal partition differs", terminals)
	}
}

func TestWAPBookViewChargeExtraOriginalFullGate(t *testing.T) {
	cases, audit := readViewChargeExtraOriginal(t)
	stores := map[int]string{}
	for _, edge := range audit.Stores {
		_, name, ok := strings.Cut(edge.Field, "::")
		if !ok {
			t.Fatal("extra original charge store field identity")
		}
		stores[edge.Offset] = name
	}
	culture := WAPCultureSteps{}
	if os.Getenv("KELIN_TEST_NLS_TABLE") != "" {
		culture = testRuntimeWAPCulture(t)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) { viewChargeGateReplay(t, c, stores, culture) })
	}
}
