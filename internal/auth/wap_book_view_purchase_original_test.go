package auth

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type viewPurchaseOriginalMetadata struct {
	UserModelID       string   `json:"user_model_id"`
	SQLResults        []string `json:"sql_results"`
	ClockTicks        string   `json:"clock_ticks"`
	ClockKind         int32    `json:"clock_kind"`
	ExpectedStarted   int      `json:"expected_started"`
	ExpectedCompleted int      `json:"expected_completed"`
}

type viewPurchaseOriginalCase struct {
	viewChargeOriginalCase
	Purchase     viewPurchaseOriginalMetadata
	SQLStarted   int `json:"sql_started"`
	SQLCompleted int `json:"sql_completed"`
}

func viewPurchaseOriginalOffsets(input viewChargeOriginalInput) []int {
	switch input.ViewType {
	case "6":
		return []int{0x2086, 0x20db, 0x212b, 0x21b0, 0x2269}
	case "7":
		return []int{0x5117, 0x516c, 0x51bc, 0x528c, 0x533c}
	default:
		if strings.Contains(input.Content.String(), "[/buyrmb]") {
			return []int{0x1dc1, 0x1e08, 0x1e30, 0x1ef2, 0x1f94}
		}
		return []int{0x39ac, 0x39f3, 0x3a1b, 0x3a92, 0x3b3d}
	}
}

func viewPurchaseFirstSQL(t *testing.T, events []viewChargeOriginalEvent) legacy.Text {
	t.Helper()
	var details struct{ SQL legacy.Text }
	if len(events) == 0 || events[len(events)-1].Stage != "write-sql" {
		t.Fatal("purchase was not entered at first SQL")
	}
	if err := json.Unmarshal(events[len(events)-1].Details, &details); err != nil {
		t.Fatal(err)
	}
	return details.SQL
}

func TestWAPBookViewPurchaseOriginalFullGate(t *testing.T) {
	f, err := os.Open("testdata/csharp_wap_bbs_view_purchase_v1.json.gz")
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
		Cases      []viewPurchaseOriginalCase
		Scope      string
		Boundary   string
	}
	if err := d.Decode(&receipt); err != nil {
		t.Fatal(err)
	}
	var trailing any
	if err := d.Decode(&trailing); err != io.EOF {
		t.Fatal("purchase trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", h.Sum(nil)) != "FD3FE5ADBA79E6857533E63881D91B13FB1DBF2814AB15F3939A5425010AF26B" || receipt.Version != 1 || receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("independent purchase raw/original DLL identity changed")
	}
	if len(receipt.Cases) != 46 || !strings.Contains(receipt.Boundary, "no SQL statement executes") || !strings.Contains(receipt.Scope, "all five UpdateSQL") {
		t.Fatal("original purchase case count/scope changed")
	}
	stores := map[int]string{}
	for _, edge := range receipt.Audit.Stores {
		_, name, ok := strings.Cut(edge.Field, "::")
		if !ok {
			t.Fatal("original purchase store identity")
		}
		stores[edge.Offset] = name
	}
	culture := WAPCultureSteps{}
	if os.Getenv("KELIN_TEST_NLS_TABLE") != "" {
		culture = testRuntimeWAPCulture(t)
	}
	started, completed, terminals, writeFailures, clockFailures := 0, 0, 0, 0, 0
	names := map[string]bool{}
	for _, c := range receipt.Cases {
		if names[c.Name] || len(c.Purchase.SQLResults) != 5 || c.SQLStarted != c.Purchase.ExpectedStarted || c.SQLCompleted != c.Purchase.ExpectedCompleted {
			t.Fatal("original purchase case/command metadata changed", c.Name)
		}
		names[c.Name] = true
		started += c.SQLStarted
		completed += c.SQLCompleted
		terminals += c.TerminalBoundaries
		if c.Input.Failure.String() == "write-sql" {
			writeFailures++
		}
		if c.Input.Failure.String() == "format-now" {
			clockFailures++
		}
		t.Run(c.Name, func(t *testing.T) {
			viewChargeGateReplayWithPurchase(t, c.viewChargeOriginalCase, stores, culture, &c.Purchase)
		})
	}
	if started != 176 || completed != 156 || terminals != 24 || writeFailures != 20 || clockFailures != 2 {
		t.Fatal("complete original purchase command/failure partition changed", started, completed, terminals, writeFailures, clockFailures)
	}
}
