package sql80resources

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kelin-go/tools/sql80gocore"
)

const originalBundleSHA = "AB7E51629523F5234B40EF0D606B5A07F831A3285FA9FA6060F0E221B107858E"
const acceptedScalarFixtureSHA = "649FDBF5106867D79BA77C34FA6494BA95C50C78B5A36F4D0C452BD65474A8BC"

// The resource carries no inputs, expected outcomes, or saved CPU state. This
// separate accepted observation fixture supplies expectations only to tests.
func TestNewOriginalBundleEqualityInterface(t *testing.T) {
	bundlePath := os.Getenv("KELIN_SQL80_RESOURCE_BUNDLE")
	fixturePath := os.Getenv("KELIN_SQL80_RESOURCE_OBSERVATIONS")
	if bundlePath == "" && fixturePath == "" {
		t.Skip("explicit resource bundle and accepted observations not supplied")
	}
	if !filepath.IsAbs(bundlePath) || !filepath.IsAbs(fixturePath) {
		t.Fatal("both explicit artifact paths must be absolute")
	}
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := LoadBundle(raw, originalBundleSHA)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Digest() != hash(raw) || len(bundle.code) != 1663 || len(bundle.rom) != 24 ||
		bundle.Profile().CID != 0xD024 || bundle.Profile().LCID != 0x804 ||
		bundle.Profile().Flags != 0x08030001 || bundle.Profile().Version != 0 {
		t.Fatal("accepted resource identity/profile/membership differs")
	}
	observations, err := os.ReadFile(fixturePath)
	if err != nil || !strings.EqualFold(hash(observations), acceptedScalarFixtureSHA) {
		t.Fatalf("accepted observations changed: %v", err)
	}
	var fixture struct {
		Cases []struct {
			ID     uint64   `json:"id"`
			Left   []uint16 `json:"stored_utf16"`
			Right  []uint16 `json:"literal_utf16"`
			SQL    uint64   `json:"expected_sql_observation"`
			Scalar int32    `json:"expected_result"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(observations, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 5 {
		t.Fatal("accepted observation count differs")
	}
	rom := make([]sql80gocore.MemorySegment, len(bundle.rom))
	for i, region := range bundle.rom {
		rom[i] = region
		rom[i].Data = append([]byte(nil), region.Data...)
		rom[i].Known = append([]bool(nil), region.Known...)
	}
	ids := []uint64{14, 15, 16, 138, 139}
	for i, observation := range fixture.Cases {
		if observation.ID != ids[i] || observation.SQL > 1 || (observation.Scalar == 0) != (observation.SQL == 1) {
			t.Fatal("accepted scalar/native SQL bridge differs")
		}
		t.Run(fmt.Sprintf("saved-%d", observation.ID), func(t *testing.T) {
			truth, err := bundle.Equal(SQLText{Units: observation.Left}, SQLText{Units: observation.Right})
			if err != nil || truth != SQLTruth(observation.SQL) {
				t.Fatalf("new bundle call id=%d truth=%d expected=%d: %v", observation.ID, truth, observation.SQL, err)
			}
			t.Logf("fresh independent bundle call id=%d SQL truth=%d", observation.ID, truth)
		})
	}
	if !reflect.DeepEqual(rom, bundle.rom) {
		t.Fatal("shared resource changed across invocations")
	}
	for _, operands := range [][2]SQLText{
		{{Null: true}, {Units: []uint16{'1'}}},
		{{Units: []uint16{'1'}}, {Null: true}},
		{{Null: true}, {Null: true}},
	} {
		truth, err := bundle.Equal(operands[0], operands[1])
		if err != nil || truth != SQLUnknown {
			t.Fatalf("NULL bridge differs: %d/%v", truth, err)
		}
	}
	for _, operands := range [][2]SQLText{
		{{Null: true, Units: []uint16{0}}, {}},
		{{Units: make([]uint16, 51)}, {Null: true}},
	} {
		_, err := bundle.Equal(operands[0], operands[1])
		var failure *InvocationError
		if !errors.As(err, &failure) || failure.Stage != "input" {
			t.Fatalf("invalid input hidden by NULL bridge: %v", err)
		}
	}
	t.Log("new standalone resource calls only; no old Go/Python parity test, native SQL, repository, or HTTP execution")
}

func TestNewOriginalBundleEmptyAndNULObservations(t *testing.T) {
	path := os.Getenv("KELIN_SQL80_RESOURCE_BUNDLE")
	nativePath := os.Getenv("KELIN_SQL80_RESOURCE_NATIVE_OBSERVATIONS")
	if path == "" && nativePath == "" {
		t.Skip("explicit original resource/native saved observations not supplied")
	}
	if !filepath.IsAbs(path) || !filepath.IsAbs(nativePath) {
		t.Fatal("explicit absolute resource/observation paths required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := LoadBundle(raw, originalBundleSHA)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(nativePath)
	if err != nil || !strings.EqualFold(hash(raw), "048E478D18903D560F9A508EC14A006809BFD72BBBA5E8F25BFB3C3157AB6664") {
		t.Fatalf("native saved observations changed: %v", err)
	}
	var fixture struct {
		Cases []struct {
			Input struct {
				ID uint64 `json:"id"`
			} `json:"input"`
			Left  []uint16 `json:"stored_utf16"`
			Right []uint16 `json:"literal_utf16"`
			SQL   *uint64  `json:"sql_equal"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	selected := map[uint64]bool{1: true, 2: true, 3: true, 55: true, 56: true}
	for _, observation := range fixture.Cases {
		if !selected[observation.Input.ID] {
			continue
		}
		delete(selected, observation.Input.ID)
		if observation.SQL == nil || *observation.SQL > 1 {
			t.Fatal("non-NULL observation required")
		}
		if !t.Run(fmt.Sprintf("saved-%d", observation.Input.ID), func(t *testing.T) {
			truth, err := bundle.Equal(SQLText{Units: observation.Left}, SQLText{Units: observation.Right})
			if err != nil || truth != SQLTruth(*observation.SQL) {
				t.Fatalf("new empty/NUL bundle call id=%d truth=%d expected=%d: %v", observation.Input.ID, truth, *observation.SQL, err)
			}
		}) {
			t.FailNow()
		}
	}
	if len(selected) != 0 {
		t.Fatal("selected saved empty/NUL observation absent")
	}
}
