package legacy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/clrculture"
)

type clrVisitAgentResult struct {
	Result    Text
	Exception *string
}

type clrVisitAgentCase struct {
	ID               string
	Input            Text
	Index            *int
	OrdinalIndex     *int `json:"ordinal_index"`
	Browser, Osystem clrVisitAgentResult
}

func readCLRVisitAgentCases(t *testing.T) []clrVisitAgentCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/clr_visit_agent.json")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != "805BC3897D1BFB21C3919A0594021015AD38453CC7B704C3A25759D9739AEF5B" {
		t.Fatal("frozen original raw Visit agent corpus changed")
	}
	var fixture struct {
		Assembly           string `json:"assembly_sha256"`
		Framework, Culture string
		LCID               int
		SortVersion        int    `json:"sort_version"`
		SortID             string `json:"sort_id"`
		BrowserToken       string `json:"browser_token"`
		BrowserIL          string `json:"browser_il_sha256"`
		OsystemToken       string `json:"osystem_token"`
		OsystemIL          string `json:"osystem_il_sha256"`
		Cases              []clrVisitAgentCase
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Assembly != "6313191B978F59EDAF756A85FB5077B3573915D062D93DF0ABCE1179811FE07A" || fixture.Framework != "4.0.30319.42000" || fixture.Culture != "zh-CN" || fixture.LCID != 2052 || fixture.SortVersion != 393989 || fixture.SortID != "0000003a-57ee-1e5c-00b4-d0000bb1e11e" || fixture.BrowserToken != "06000BEA" || fixture.OsystemToken != "06000BEB" || fixture.BrowserIL != "9F6E7B8DBC1C994BD18C7A830FF71C2ED74C0AFC184722587B16F9604B1C9362" || fixture.OsystemIL != "B6961024148CC6939E8DC2B3B67E01918F90A36D45F2271F8296117C15EEA588" || len(fixture.Cases) != 349 {
		t.Fatal("original framework/culture/assembly/method IL metadata changed")
	}
	return fixture.Cases
}

func TestCLRVisitAgentRawResultsAgainstOriginalDLL(t *testing.T) {
	cultureDifferences, splitSurrogate := 0, 0
	for _, c := range readCLRVisitAgentCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			before := slices.Clone(c.Input)
			browser, err := BrowserCLRVisit(c.Input)
			if err != nil || c.Browser.Exception != nil || !reflect.DeepEqual(browser, c.Browser.Result) {
				t.Fatal("raw Browser result/NULL/surrogate differs from original", browser, err, c.Browser)
			}
			calls := 0
			osystem, err := OsystemCLRVisit(c.Input, func(source, needle Text) (int, error) {
				calls++
				if !reflect.DeepEqual(source, c.Input) || !slices.Equal(needle, TextFromString("NT")) || c.Index == nil {
					t.Fatal("culture call lost full original raw UTF16 source or fixed needle")
				}
				return *c.Index, nil
			})
			if err != nil || c.Osystem.Exception != nil || !reflect.DeepEqual(osystem, c.Osystem.Result) {
				t.Fatal("raw Osystem result/NULL/surrogate differs from original", osystem, err, c.Osystem)
			}
			if c.Input == nil && calls != 0 || c.Input != nil && calls != 1 {
				t.Fatal("original null-guard/search order differs", calls)
			}
			if !reflect.DeepEqual(before, c.Input) {
				t.Fatal("Visit agent mutated original UTF16 source")
			}
			if c.Index != nil && c.OrdinalIndex != nil && *c.Index != *c.OrdinalIndex {
				cultureDifferences++
			}
			if len(browser) > 0 && browser[len(browser)-1] >= 0xd800 && browser[len(browser)-1] <= 0xdbff {
				splitSurrogate++
			}
		})
	}
	if cultureDifferences == 0 || splitSurrogate == 0 {
		t.Fatal("original corpus missed CurrentCulture-vs-ordinal or raw split-surrogate boundary")
	}
	t.Logf("349 original unmodified DLL results compared as raw UTF16; %d culture/ordinal index differences, %d retained trailing high-surrogate outputs; injected original index witness validates branch/order only, not runtime culture implementation", cultureDifferences, splitSurrogate)
}

func TestCLRVisitAgentCultureDependencyAndErrors(t *testing.T) {
	if result, err := OsystemCLRVisit(nil, nil); err != nil || result == nil || len(result) != 0 {
		t.Fatal("original null OS did not return nonnull empty before culture call")
	}
	if result, err := BrowserCLRVisit(nil); err != nil || result == nil || len(result) != 0 {
		t.Fatal("original null browser did not return nonnull empty")
	}
	for _, source := range []Text{{}, TextFromString("NT"), TextFromString("xNT"), {0xd800}} {
		if result, err := OsystemCLRVisit(source, nil); result != nil || !errors.Is(err, ErrCLRVisitAgentCulturePending) {
			t.Fatal("missing culture search acquired an ordinal fallback", result, err)
		}
	}
	cause := errors.New("controlled unproved CurrentCulture search")
	if result, err := OsystemCLRVisit(TextFromString("xNT"), func(Text, Text) (int, error) { return 1, cause }); result != nil || err != cause {
		t.Fatal("culture dependency error was fabricated or swallowed", result, err)
	}
	// The original first occurrence at zero prevents replacement even if a
	// later NT occurs. Search also sees data after Browser's 50-unit cut.
	for _, source := range []Text{TextFromString("NTxNT"), TextFromString("NT" + string(make([]byte, 55)) + "NT")} {
		result, err := OsystemCLRVisit(source, func(Text, Text) (int, error) { return 0, nil })
		if err != nil || !slices.Equal(result, source[:min(50, len(source))]) {
			t.Fatal("OS searched later occurrences or changed first-index-zero branch", result, err)
		}
	}
	source := append(make(Text, 51), TextFromString("NT")...)
	result, err := OsystemCLRVisit(source, func(actual, needle Text) (int, error) {
		if len(actual) != 53 {
			t.Fatal("OS truncated before NT search")
		}
		return 51, nil
	})
	if err != nil || !slices.Equal(result, TextFromString("Windows XP/2000/NT...")) {
		t.Fatal("OS full-source search did not precede truncation", result, err)
	}
}

func TestCLRVisitAgentOriginalResultsWithExplicitRuntimeCulture(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicitly supplied original private CLR NLS culture resource; no OS/ordinal fallback")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range readCLRVisitAgentCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			osystem, err := OsystemCLRVisit(c.Input, func(source, needle Text) (int, error) {
				index, err := engine.IndexOf(source, needle)
				if err != nil || c.Index == nil || index != *c.Index {
					t.Fatal("configured pure-Go NLS NT search differs from original CLR", index, err, c.Index)
				}
				return index, err
			})
			if err != nil || !reflect.DeepEqual(osystem, c.Osystem.Result) {
				t.Fatal("bound runtime raw Osystem differs from original DLL", osystem, err, c.Osystem)
			}
		})
	}
	t.Log("349 original raw Osystem cases execute with the actual explicitly supplied immutable NLS engine, not fixture index replay")
}
