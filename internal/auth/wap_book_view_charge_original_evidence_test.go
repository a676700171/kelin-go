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

const viewChargeOriginalRawSHA = "7F1CD92EEFEB6333AA2978CA0929BD7892F5E31BC41FF5AE9110E5DC4645F155"

type viewChargeOriginalInput struct {
	Name, Content, UserID, Pub, Flag, Buy, UA, IP legacy.Text
	Cap, MoneyName, Admin, SmallImg, Failure      legacy.Text
	ShowPreNext                                   legacy.Text `json:"show_pre_next"`
	ExpectedTerminal                              legacy.Text `json:"expected_terminal"`
	ExpectedException                             legacy.Text `json:"expected_exception"`
	ExpectedLastEvent                             legacy.Text `json:"expected_last_event"`
	ToWML                                         legacy.Text `json:"to_wml_result"`
	ViewType, ViewMoney, IsDown, Money, Expr      string
	RMB                                           legacy.Text
	HasReply                                      bool `json:"has_reply"`
	Manager                                       bool
	AllowUA                                       bool `json:"allow_ua"`
	AllowIP                                       bool `json:"allow_ip"`
	BookNull                                      bool `json:"book_null"`
	UserNull                                      bool `json:"user_null"`
	ClassNull                                     bool `json:"class_null"`
	MainNull                                      bool `json:"main_null"`
	FailureOrdinal                                int  `json:"failure_ordinal"`
}

type viewChargeOriginalState struct {
	Fields []viewPreludeField
	Inputs []struct {
		Name  string
		Value json.RawMessage
	}
	User, Site, Column json.RawMessage
	MainSame           bool `json:"main_same"`
}

type viewChargeOriginalEvent struct {
	Stage   string
	Details json.RawMessage
	State   viewChargeOriginalState
}

type viewChargeOriginalCase struct {
	Name  string
	Input viewChargeOriginalInput
	Error struct {
		Exception string
		Cause     string `json:"cause_exception"`
		Terminal  string `json:"terminal_stage"`
		Message   legacy.Text
	}
	TerminalBoundaries int  `json:"terminal_boundaries"`
	CatchEntries       int  `json:"original_outer_catch_entries"`
	Forbidden          int  `json:"forbidden_suffix_entries"`
	Completed          bool `json:"full_page_completed"`
	Events             []viewChargeOriginalEvent
	State              viewChargeOriginalState
}

type viewChargeOriginalAudit struct {
	Shapes []struct {
		Method       string
		Instructions int
		SHA          string `json:"il_sha256_utf8"`
		IL           []string
	}
	Allowed []int `json:"allowed_original_offsets"`
	States  []int `json:"retained_dispatch_states"`
	Targets []struct {
		State  int
		Target int `json:"original_target"`
	} `json:"retained_dispatch_targets"`
	Stores []struct {
		Offset int `json:"original_offset"`
		Field  string
	} `json:"field_store_edges"`
	Boundaries []struct {
		Offset   int
		Original string
		Hook     string
	}
	Guards int `json:"guarded_suffix_instructions"`
	Writes int `json:"body_stores"`
	Entry  int `json:"prepared_entry_branch_target"`
	Try    int `json:"outer_try_start"`
	Catch  int `json:"outer_catch_start"`
}

// This is original-evidence validation, not production charge-gate coverage.
// Keep all 74 records and all UTF-16/model/field snapshots available for the
// next implementation's differential replay; never substitute a Go result.
func readViewChargeOriginal(t *testing.T) ([]viewChargeOriginalCase, viewChargeOriginalAudit) {
	t.Helper()
	f, err := os.Open("testdata/csharp_wap_bbs_view_charge_gate_v1.json.gz")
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
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		t.Fatal("charge receipt trailing JSON", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", h.Sum(nil)) != viewChargeOriginalRawSHA || receipt.Version != 1 || receipt.WebsiteSHA != "F3B0F674E20AE6974A6CA61E66ED15B2DD06BD02915BD6E4A67616849E717E35" || receipt.ClassSHA != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" {
		t.Fatal("charge original raw/DLL identity differs")
	}
	if !strings.Contains(receipt.Scope, "IL_2559") || !strings.Contains(receipt.Boundary, "UA, IP") || !strings.Contains(receipt.Boundary, "never executed") {
		t.Fatal("charge original-only scope annotation differs")
	}
	return receipt.Cases, receipt.Audit
}

func TestWAPBookViewChargeOriginalFrozenEvidence(t *testing.T) {
	cases, a := readViewChargeOriginal(t)
	if len(cases) != 74 || len(a.Shapes) != 5 || len(a.Allowed) != 3338 || len(a.States) != 257 || len(a.Targets) != 257 || len(a.Boundaries) != 124 || len(a.Stores) != 25 || a.Guards != 3099 || a.Writes != 25 || a.Entry != 0x2559 || a.Try != 0x0407 || a.Catch != 0x55bd {
		t.Fatal("charge retained IL/dispatch/store/guard accounting differs")
	}
	counts := []int{37, 64, 102, 6715, 93}
	hashes := []string{
		"CF54C8EEAC54C37462F617ABEF8E79C62B29EBA3B922D920A2082F0AA0EE25D4",
		"235346CB01E5D1891775C1A2B522DBD7E71B4836E9B1627F43DF7C955D3A09A7",
		"EF9541E012A99384207FF8D5BF789D74B2B5AE117716B3735EE52F65B304D56F",
		"B8ED8D579F21CEAC31FD5620BDFBC606C9811F51F4CA19D7BCBB046512E2FE8F",
		"FFA07CCC066CED7E2ADCBED121D11BC0579DE774FF5E821833E70038BAD1EA65",
	}
	for i, shape := range a.Shapes {
		h := sha256.Sum256([]byte(strings.Join(shape.IL, "\n")))
		if shape.Instructions != counts[i] || len(shape.IL) != counts[i] || shape.SHA != hashes[i] || fmt.Sprintf("%X", h) != hashes[i] {
			t.Fatal("charge original method body identity differs", shape.Method)
		}
	}
	allowed := make(map[int]bool, len(a.Allowed))
	for _, offset := range a.Allowed {
		allowed[offset] = true
	}
	for i, target := range a.Targets {
		if target.State != a.States[i] || !allowed[target.Target] {
			t.Fatal("charge retained dispatcher target left guarded frame")
		}
	}
	for i, edge := range a.Stores {
		if !allowed[edge.Offset] || (i > 0 && edge.Offset <= a.Stores[i-1].Offset) || (edge.Field != "System.String KeLin.WebSite.bbs.Book_View::content" && edge.Field != "System.String KeLin.WebSite.bbs.Book_View::KL_ShowPreNextTitle_bbs") {
			t.Fatal("charge original field-store edge differs")
		}
	}
	terminals := map[string]int{}
	nulls, injected := 0, 0
	for _, c := range cases {
		if c.Name != c.Input.Name.String() || c.Forbidden != 0 || c.Completed || c.CatchEntries != 1 || len(c.Events) < 2 || c.Error.Exception != "LegacyWapBBSViewChargeGateOracle+CatchBoundary" {
			t.Fatal("charge original case escaped or returned a page", c.Name)
		}
		last := c.Events[len(c.Events)-1]
		before := c.Events[len(c.Events)-2]
		var caught struct {
			Offset    int `json:"original_offset"`
			Exception string
			Message   legacy.Text
		}
		if err := json.Unmarshal(last.Details, &caught); err != nil {
			t.Fatal(err)
		}
		if last.Stage != "original-outer-catch-entry" || caught.Offset != 0x55c3 || caught.Exception != c.Error.Cause || !reflect.DeepEqual(caught.Message, c.Error.Message) || !reflect.DeepEqual(last.State, c.State) {
			t.Fatal("charge original outer catch cause/state differs", c.Name)
		}
		switch {
		case len(c.Input.Failure) > 0:
			injected++
			if c.Error.Cause != "System.InvalidOperationException" || c.TerminalBoundaries != 0 || before.Stage != c.Input.Failure.String() || c.Error.Message.String() != "controlled:"+c.Input.Failure.String() {
				t.Fatal("charge injected dependency fault differs", c.Name)
			}
		case len(c.Input.ExpectedException) > 0:
			nulls++
			if c.Error.Cause != "System.NullReferenceException" || c.Error.Cause != c.Input.ExpectedException.String() || c.TerminalBoundaries != 0 || before.Stage != c.Input.ExpectedLastEvent.String() {
				t.Fatal("charge explicit CLR input edge differs", c.Name)
			}
		default:
			terminals[c.Error.Terminal]++
			if c.Error.Cause != "LegacyWapBBSViewChargeGateOracle+Terminal" || c.Error.Terminal != c.Input.ExpectedTerminal.String() || c.TerminalBoundaries != 1 || before.Stage != c.Error.Terminal+"-terminal" {
				t.Fatal("charge ordinary case missed exact downstream terminal", c.Name)
			}
		}
		for _, event := range c.Events {
			if len(event.State.Fields) != 31 || len(event.State.Inputs) != 7 || !event.State.MainSame || len(event.State.User) == 0 || len(event.State.Site) == 0 || len(event.State.Column) == 0 {
				t.Fatal("charge full original frame/model snapshot missing", c.Name, event.Stage)
			}
		}
	}
	if nulls != 6 || injected != 4 || !reflect.DeepEqual(terminals, map[string]int{"pre-next": 54, "write-sql": 8, "attachment-constructor": 1, "cache-policy": 1}) {
		t.Fatal("charge original exact outcome partition differs", nulls, injected, terminals)
	}
	t.Log("74 original-only records validated; no Go charge-gate implementation executed")
}
