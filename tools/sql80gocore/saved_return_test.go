package sql80gocore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const savedReturnFixtureSHA = "C3761AF00622247A0F597ACD3841BFD188D434D628DA7BF70769327B84125C88"
const savedReturnStartSHA = "846A1A2A4F989146DC19021C7D2C3F700945469F985FB1ECA854C9DB13A83E68"
const savedReturnFinalSHA = "2F01B069A7F3408C4EAAC10E11500C73F12F9D20307B189C45E6F5F3B0AE0CB1"

type savedReturnPin struct {
	Path   string `json:"path"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type savedReturnRegion struct {
	Address     uint64 `json:"address"`
	Bytes       uint64 `json:"bytes"`
	Writable    bool   `json:"writable"`
	RawHex      string `json:"raw_hex"`
	KnownHex    string `json:"known_hex"`
	SHA256      string `json:"sha256"`
	KnownSHA256 string `json:"known_sha256"`
}

type savedReturnPhysical struct {
	Path                     string `json:"path"`
	PESHA256                 string `json:"pe_sha256"`
	RVA                      uint64 `json:"rva"`
	RawOffset                uint64 `json:"raw_offset"`
	Bytes                    uint64 `json:"bytes"`
	FileValueNotNativeCookie bool   `json:"is_FILE_value_not_native_cookie"`
}

type savedReturnFixture struct {
	SchemaVersion    uint64              `json:"schema_version"`
	ImageBase        uint64              `json:"imagebase"`
	EntryRVA         uint64              `json:"entry_rva"`
	Stop             uint64              `json:"stop"`
	ExpectedSteps    uint64              `json:"expected_steps"`
	PythonExecutions uint64              `json:"python_cpu_executions"`
	PrefixReplays    uint64              `json:"saved_prefix_replays"`
	SavedRegionCount uint64              `json:"saved_region_count"`
	TotalRegionCount uint64              `json:"total_region_count"`
	StartSHA         string              `json:"start_candidate_sha256"`
	FinalSHA         string              `json:"final_candidate_sha256"`
	Pins             []savedReturnPin    `json:"source_pins"`
	Instructions     []Instruction       `json:"instructions"`
	Start            CPUState            `json:"start_state"`
	Expected         CPUState            `json:"expected_state"`
	Regions          []savedReturnRegion `json:"regions"`
	ExpectedRegions  []savedReturnRegion `json:"expected_regions"`
	PhysicalRegions  []savedReturnRegion `json:"physical_regions"`
	Physical         savedReturnPhysical `json:"physical_provenance"`
	ExpectedVisited  map[uint64]uint64   `json:"expected_visited"`
	ExpectedResult   uint64              `json:"expected_result"`
	Scope            string              `json:"scope"`
}

func savedReturnFields(raw json.RawMessage, names []string, nullable map[string]bool) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, name := range names {
		value, exists := fields[name]
		if !exists || (!nullable[name] && bytes.Equal(bytes.TrimSpace(value), []byte("null"))) {
			return fmt.Errorf("saved return fixture missing non-null field %s", name)
		}
	}
	return nil
}

func decodeSavedReturn(raw []byte) (savedReturnFixture, error) {
	var fixture savedReturnFixture
	top := []string{"schema_version", "imagebase", "entry_rva", "stop", "expected_steps", "python_cpu_executions",
		"saved_prefix_replays", "saved_region_count", "total_region_count", "start_candidate_sha256", "final_candidate_sha256",
		"source_pins", "instructions", "start_state", "expected_state", "regions", "expected_regions", "physical_regions",
		"physical_provenance", "expected_visited", "expected_result", "scope"}
	if err := savedReturnFields(raw, top, nil); err != nil {
		return fixture, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fixture, err
	}
	for _, key := range []string{"start_state", "expected_state"} {
		if err := savedReturnFields(fields[key], []string{"pc", "nextpc", "registers", "unknown_register_bits", "cf", "zf", "sf", "of",
			"unknown_flags", "direction_flag", "direction_unknown", "scas_iterations", "scas_limit", "history"}, nil); err != nil {
			return fixture, err
		}
	}
	for _, key := range []string{"regions", "expected_regions", "physical_regions", "instructions", "source_pins"} {
		var rows []json.RawMessage
		if err := json.Unmarshal(fields[key], &rows); err != nil {
			return fixture, err
		}
		for _, row := range rows {
			var required []string
			var nullable map[string]bool
			switch key {
			case "instructions":
				required = []string{"rva", "length", "op", "intel", "relative_target"}
				nullable = map[string]bool{"relative_target": true}
			case "source_pins":
				required = []string{"path", "bytes", "sha256"}
			default:
				required = []string{"address", "bytes", "writable", "raw_hex", "known_hex", "sha256", "known_sha256"}
			}
			if err := savedReturnFields(row, required, nullable); err != nil {
				return fixture, err
			}
			if key == "instructions" {
				var instruction map[string]json.RawMessage
				if err := json.Unmarshal(row, &instruction); err != nil {
					return fixture, err
				}
				if target := instruction["relative_target"]; !bytes.Equal(bytes.TrimSpace(target), []byte("null")) {
					if err := savedReturnFields(target, []string{"rva"}, nil); err != nil {
						return fixture, err
					}
				}
			}
		}
	}
	if err := savedReturnFields(fields["physical_provenance"], []string{"path", "pe_sha256", "rva", "raw_offset", "bytes", "is_FILE_value_not_native_cookie"}, nil); err != nil {
		return fixture, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fixture); err != nil {
		return fixture, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fixture, fmt.Errorf("fixture has trailing JSON: %v", err)
	}
	return fixture, nil
}

func savedReturnHash(raw []byte) string {
	hash := sha256.Sum256(raw)
	return strings.ToUpper(hex.EncodeToString(hash[:]))
}

func savedReturnMemory(row savedReturnRegion) (MemorySegment, error) {
	raw, err := hex.DecodeString(row.RawHex)
	if err != nil {
		return MemorySegment{}, err
	}
	knownBytes, err := hex.DecodeString(row.KnownHex)
	if err != nil {
		return MemorySegment{}, err
	}
	if uint64(len(raw)) != row.Bytes || len(knownBytes) != len(raw) || savedReturnHash(raw) != row.SHA256 || savedReturnHash(knownBytes) != row.KnownSHA256 {
		return MemorySegment{}, fmt.Errorf("saved memory lengths/hashes differ at %#x", row.Address)
	}
	known := make([]bool, len(raw))
	for i, value := range knownBytes {
		if value > 1 {
			return MemorySegment{}, fmt.Errorf("invalid saved known byte at %#x", row.Address+uint64(i))
		}
		known[i] = value == 1
	}
	return MemorySegment{Address: row.Address, Data: raw, Writable: row.Writable, Known: known}, nil
}

// Opt-in: this is one new Go-engine invocation on pinned saved state. It never
// invokes Python, loads an implicit PE mapping, or replays the old CALL/prefix.
func TestSQL80GoSavedCookieReturn40Steps(t *testing.T) {
	path := os.Getenv("KELIN_SQL80_GO_SAVED_RETURN_FIXTURE")
	envHash := os.Getenv("KELIN_SQL80_GO_SAVED_RETURN_SHA256")
	if path == "" && envHash == "" {
		t.Skip("explicit pinned saved-return fixture not supplied")
	}
	if path == "" || envHash != savedReturnFixtureSHA {
		t.Fatal("both explicit fixture path and exact pinned SHA256 are required")
	}
	if !filepath.IsAbs(path) {
		t.Fatal("fixture path must be absolute")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if savedReturnHash(raw) != savedReturnFixtureSHA {
		t.Fatal("saved return fixture hash differs")
	}
	fixture, err := decodeSavedReturn(raw)
	if err != nil {
		t.Fatal(err)
	}
	if fixture.SchemaVersion != 1 || fixture.ImageBase != 0x1000000 || fixture.EntryRVA != 0x25f0 || fixture.Stop != 0xf00dbeef ||
		fixture.ExpectedSteps != 40 || fixture.PythonExecutions != 0 || fixture.PrefixReplays != 0 ||
		fixture.StartSHA != savedReturnStartSHA || fixture.FinalSHA != savedReturnFinalSHA || fixture.ExpectedResult != 0 || fixture.Scope == "" {
		t.Fatal("saved invocation scope/boundary/negative expectation differs")
	}
	if fixture.SavedRegionCount != 24 || fixture.TotalRegionCount != 25 || len(fixture.Regions) != 24 || len(fixture.ExpectedRegions) != 24 ||
		len(fixture.PhysicalRegions) != 1 || len(fixture.Instructions) != 4285 || len(fixture.ExpectedVisited) != 40 || len(fixture.Pins) != 17 {
		t.Fatal("complete fixture membership differs")
	}
	pinPaths := make(map[string]bool, len(fixture.Pins))
	for _, pin := range fixture.Pins {
		key := strings.ToLower(filepath.Clean(pin.Path))
		if pinPaths[key] || !filepath.IsAbs(pin.Path) {
			t.Fatal("invalid/duplicate provenance path")
		}
		pinPaths[key] = true
		file, err := os.Open(pin.Path)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.New()
		count, copyErr := io.Copy(hash, file)
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil || uint64(count) != pin.Bytes || strings.ToUpper(hex.EncodeToString(hash.Sum(nil))) != pin.SHA256 {
			t.Fatalf("pinned source/artifact changed: %s", pin.Path)
		}
	}
	physical := fixture.Physical
	if physical.RVA != 0x3180bd0 || physical.Bytes != 8 || physical.RawOffset != 51904464 || !physical.FileValueNotNativeCookie ||
		physical.PESHA256 != "15EAAB9F0B0D778499F07F5C0DD48E814319EA731763128E8EB5D1AFE50C7111" ||
		!pinPaths[strings.ToLower(filepath.Clean(physical.Path))] || fixture.PhysicalRegions[0].Address != fixture.ImageBase+physical.RVA ||
		fixture.PhysicalRegions[0].Writable || fixture.PhysicalRegions[0].RawHex != "32A2DF2D992B0000" || fixture.PhysicalRegions[0].KnownHex != "0101010101010101" {
		t.Fatal("explicit PE FILE cookie provenance/binding differs")
	}
	code := make(map[uint64]Instruction, len(fixture.Instructions))
	for _, row := range fixture.Instructions {
		if _, exists := code[row.RVA]; exists {
			t.Fatal("duplicate instruction RVA")
		}
		code[row.RVA] = row
	}
	memory := NewMemory()
	expectedMemory := make([]MemorySegment, 0, 25)
	for _, row := range append(append([]savedReturnRegion(nil), fixture.Regions...), fixture.PhysicalRegions...) {
		segment, err := savedReturnMemory(row)
		if err != nil {
			t.Fatal(err)
		}
		if err = memory.AddKnown(segment.Address, segment.Data, segment.Writable, segment.Known); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range append(append([]savedReturnRegion(nil), fixture.ExpectedRegions...), fixture.PhysicalRegions...) {
		segment, err := savedReturnMemory(row)
		if err != nil {
			t.Fatal(err)
		}
		expectedMemory = append(expectedMemory, segment)
	}
	if fixture.Start.PC != 0x25f0 || fixture.Start.NextPC != 0x25f0 || fixture.Start.Registers["rsp"] != 0x10000fb18 ||
		fixture.Expected.PC != fixture.Stop || fixture.Expected.NextPC != fixture.Stop || fixture.Expected.Registers["rsp"] != 0x100010010 {
		t.Fatal("already-pushed/final architectural boundary differs")
	}
	cpu, err := NewMachine(memory, code, fixture.ImageBase, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = cpu.Restore(fixture.Start); err != nil {
		t.Fatal(err)
	}
	if cpu.Steps != 0 || len(cpu.History) != 0 || len(cpu.Visited) != 0 || len(cpu.UnknownLoads) != 0 || len(cpu.IndirectCalls) != 0 {
		t.Fatal("restore retained old invocation accounting")
	}
	returnAddress, err := memory.Read(0x10000fb18, 8, false)
	if err != nil || binary.LittleEndian.Uint64(returnAddress) != fixture.ImageBase+0x01696dc1 {
		t.Fatal("saved real cookie CALL frame is missing")
	}
	result, err := cpu.Run(fixture.EntryRVA, fixture.Stop, fixture.ExpectedSteps)
	if err != nil {
		t.Fatal(err)
	}
	if uint64(result) != fixture.ExpectedResult || cpu.Steps != 40 || cpu.PC != fixture.Stop || len(cpu.UnknownLoads) != 0 || len(cpu.IndirectCalls) != 0 {
		t.Fatalf("new Go return accounting/result differs: result=%d steps=%d PC=%#x unknown=%d calls=%d", result, cpu.Steps, cpu.PC, len(cpu.UnknownLoads), len(cpu.IndirectCalls))
	}
	if !reflect.DeepEqual(cpu.Visited, fixture.ExpectedVisited) {
		t.Fatal("40-step visited membership/counts differ")
	}
	var visits uint64
	for _, count := range cpu.Visited {
		visits += count
		if count != 1 {
			t.Fatal("unexpected repeated instruction")
		}
	}
	if visits != 40 {
		t.Fatal("visited count does not sum to 40")
	}
	actualState := cpu.Snapshot()
	if !reflect.DeepEqual(actualState, fixture.Expected) {
		t.Fatalf("complete final architectural state/history differs\nactual=%+v\nexpected=%+v", actualState, fixture.Expected)
	}
	if !reflect.DeepEqual(memory.Snapshot(), expectedMemory) {
		t.Fatal("24 saved regions + explicit FILE region bytes/known/protections differ")
	}
	t.Logf("NEW Go saved return: 40 steps, 40 distinct rows, EAX=0, 0 unknown loads/calls; 24 saved + 1 explicit PE FILE regions unchanged; no native LIKE/pub/production claim")
}
