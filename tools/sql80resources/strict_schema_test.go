package sql80resources

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestNewLoaderRejectsCaseAliasesAndIncompleteTargets(t *testing.T) {
	raw, _ := json.Marshal(syntheticManifest())
	for _, changed := range [][]byte{
		[]byte(strings.Replace(string(raw), `"profile":`, `"Profile":`, 1)),
		[]byte(strings.Replace(string(raw), `"cid":`, `"CID":`, 1)),
		[]byte(strings.Replace(string(raw), `"source":`, `"\u017fource":`, 1)),
		[]byte(strings.Replace(string(raw), `"step_limit":`, `"\u017ftep_limit":`, 1)),
		[]byte(strings.Replace(string(raw), `"relative_target":null`, `"relative_target":{}`, 1)),
		[]byte(strings.Replace(string(raw), `"relative_target":null`, `"relative_target":{"rva":null}`, 1)),
		[]byte(strings.Replace(string(raw), `,"relative_target":null`, ``, 1)),
	} {
		if string(changed) == string(raw) {
			t.Fatal("mutation did not change test resource")
		}
		if _, err := LoadBundle(changed, hash(changed)); err == nil {
			t.Fatal("noncanonical/incomplete resource accepted")
		}
	}
}

func TestNewScalarAllocationBudgetPrecedesNULL(t *testing.T) {
	// Only input admission is exercised; no synthetic CPU comparison can run.
	bundle := &Bundle{source: OriginalSource, abi: ScalarABI{MaxLeftUnits: 50, MaxRightUnits: 0x3fffffff}}
	_, err := bundle.Equal(SQLText{Null: true}, SQLText{Units: make([]uint16, maxInvocationInputBytes/2+1)})
	var failure *InvocationError
	if !errors.As(err, &failure) || failure.Stage != "budget" {
		t.Fatalf("allocation budget was hidden by NULL: %v", err)
	}
}
