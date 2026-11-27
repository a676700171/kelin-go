package sql80gocore

import (
	"bytes"
	"crypto/sha256"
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

const patternFirstFixtureSHA = "C7A06881AC31EA51EC3C8D107FB3C87B81DD78B7B6E4B508586F7E9FEE7174EF"
const patternFirstCandidateSHA = "3EE44171CA84D3510D25FD6F255000281C97B9BD55FA53666B92C0B2210859A1"

type patternFirstPin struct {
	Path   string `json:"path"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type patternFirstRegion struct {
	Address     uint64 `json:"address"`
	Bytes       uint64 `json:"bytes"`
	Writable    bool   `json:"writable"`
	RawHex      string `json:"raw_hex"`
	KnownHex    string `json:"known_hex"`
	SHA256      string `json:"sha256"`
	KnownSHA256 string `json:"known_sha256"`
}

type patternFirstPhysical struct {
	Path      string             `json:"path"`
	PESHA256  string             `json:"pe_sha256"`
	RVA       uint64             `json:"rva"`
	RawOffset int64              `json:"raw_offset"`
	Bytes     uint64             `json:"bytes"`
	Reason    string             `json:"reason"`
	Using     []uint64           `json:"using_instruction_rvas"`
	Region    patternFirstRegion `json:"region"`
}

type patternFirstUnknown struct {
	RVA     uint64 `json:"rva"`
	Address uint64 `json:"address"`
	Bytes   int    `json:"bytes"`
}

type patternFirstCall struct {
	Source uint64 `json:"source"`
	Target uint64 `json:"target"`
}

type patternFirstWrite struct {
	RVA   uint64 `json:"rva"`
	Bytes int    `json:"bytes"`
	Count uint64 `json:"count"`
}

type patternFirstFixture struct {
	SchemaVersion      uint64                 `json:"schema_version"`
	ImageBase          uint64                 `json:"imagebase"`
	EntryRVA           uint64                 `json:"entry_rva"`
	Stop               uint64                 `json:"stop"`
	ExpectedSteps      uint64                 `json:"expected_steps"`
	ExpectedResult     uint64                 `json:"expected_result"`
	PythonExecutions   uint64                 `json:"python_cpu_executions"`
	PrefixReplays      uint64                 `json:"saved_prefix_replays"`
	SavedRegionCount   uint64                 `json:"saved_region_count"`
	TotalRegionCount   uint64                 `json:"total_region_count"`
	FinalSHA           string                 `json:"final_candidate_sha256"`
	AuditSHA           string                 `json:"saved_audit_sha256"`
	ReceiptSHA         string                 `json:"receipt_sha256"`
	FirstRole          string                 `json:"first_role"`
	FirstUnits         []uint16               `json:"first_units"`
	SecondRole         string                 `json:"second_role"`
	SecondUnits        []uint16               `json:"second_units"`
	ScratchBytes       uint64                 `json:"scratch_bytes"`
	Pins               []patternFirstPin      `json:"source_pins"`
	Instructions       []Instruction          `json:"instructions"`
	Start              CPUState               `json:"start_state"`
	Expected           CPUState               `json:"expected_state"`
	Regions            []patternFirstRegion   `json:"regions"`
	ExpectedRegions    []patternFirstRegion   `json:"expected_regions"`
	Physical           []patternFirstPhysical `json:"physical_reads"`
	ExpectedVisited    map[uint64]uint64      `json:"expected_visited"`
	ExpectedUnknown    []patternFirstUnknown  `json:"expected_unknown_loads"`
	ExpectedCalls      []patternFirstCall     `json:"expected_indirect_calls"`
	ExpectedExtensions map[string]uint64      `json:"expected_extensions"`
	ExpectedWrites     []patternFirstWrite    `json:"expected_scratch_writes"`
	Scope              string                 `json:"scope"`
}

func patternFirstHash(raw []byte) string {
	hash := sha256.Sum256(raw)
	return strings.ToUpper(hex.EncodeToString(hash[:]))
}

func patternFirstMemory(row patternFirstRegion) (MemorySegment, error) {
	raw, err := hex.DecodeString(row.RawHex)
	if err != nil {
		return MemorySegment{}, err
	}
	mask, err := hex.DecodeString(row.KnownHex)
	if err != nil {
		return MemorySegment{}, err
	}
	if uint64(len(raw)) != row.Bytes || len(raw) != len(mask) || patternFirstHash(raw) != row.SHA256 || patternFirstHash(mask) != row.KnownSHA256 {
		return MemorySegment{}, fmt.Errorf("explicit bytes/mask/hash mismatch at %#x", row.Address)
	}
	known := make([]bool, len(mask))
	for i, value := range mask {
		if value > 1 {
			return MemorySegment{}, fmt.Errorf("invalid known byte")
		}
		known[i] = value == 1
	}
	return MemorySegment{row.Address, raw, row.Writable, known}, nil
}

func patternFirstDecode(raw []byte) (patternFirstFixture, error) {
	var fixture patternFirstFixture
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return fixture, err
	}
	for _, name := range []string{"schema_version", "imagebase", "entry_rva", "stop", "expected_steps", "expected_result", "python_cpu_executions", "saved_prefix_replays", "saved_region_count", "total_region_count", "final_candidate_sha256", "saved_audit_sha256", "receipt_sha256", "first_role", "first_units", "second_role", "second_units", "scratch_bytes", "source_pins", "instructions", "start_state", "expected_state", "regions", "expected_regions", "physical_reads", "expected_visited", "expected_unknown_loads", "expected_indirect_calls", "expected_extensions", "expected_scratch_writes", "scope"} {
		if value, ok := fields[name]; !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fixture, fmt.Errorf("missing non-null field %s", name)
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fixture); err != nil {
		return fixture, err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fixture, fmt.Errorf("trailing fixture JSON: %v", err)
	}
	return fixture, nil
}

// Opt-in NEW Go execution on clean explicit input state; never invoke Python,
// inherit old CPU accounting, load implicit PE data, or supply a match result.
func TestSQL80GoPatternFirst2459Steps(t *testing.T) {
	path, requestedHash := os.Getenv("KELIN_SQL80_GO_PATTERN_FIRST_FIXTURE"), os.Getenv("KELIN_SQL80_GO_PATTERN_FIRST_SHA256")
	if path == "" && requestedHash == "" {
		t.Skip("explicit pinned pattern-first fixture not supplied")
	}
	if !filepath.IsAbs(path) || requestedHash != patternFirstFixtureSHA {
		t.Fatal("absolute fixture path and exact pinned hash required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if patternFirstHash(raw) != patternFirstFixtureSHA {
		t.Fatal("pattern-first fixture changed")
	}
	f, err := patternFirstDecode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if f.SchemaVersion != 1 || f.ImageBase != 0x1000000 || f.EntryRVA != 0x10b3ffc || f.Stop != 0xf00dbeef || f.ExpectedSteps != 2459 || f.ExpectedResult != 1 || f.PythonExecutions != 0 || f.PrefixReplays != 0 || f.FinalSHA != patternFirstCandidateSHA || f.AuditSHA != "C9454254DF8C9BE93C3B9A9A48AF1798DB67DC905858E15F5833E8A8303DF385" || f.ReceiptSHA != "00B5C4B6556B1122650E4A6BD966F2BD69F70CA694D307D4E5FD53C73665B210" || f.Scope == "" {
		t.Fatal("positive fixture scope/boundary/pins differ")
	}
	if f.FirstRole != "pattern" || !reflect.DeepEqual(f.FirstUnits, []uint16{37, 49, 50, 37}) || f.SecondRole != "subject" || !reflect.DeepEqual(f.SecondUnits, []uint16{49, 50}) || f.ScratchBytes != 850 || f.SavedRegionCount != 24 || f.TotalRegionCount != 35 || len(f.Regions) != 24 || len(f.ExpectedRegions) != 24 || len(f.Physical) != 11 || len(f.Instructions) != 4285 || len(f.ExpectedVisited) != 1033 || len(f.ExpectedUnknown) != 42 || len(f.ExpectedCalls) != 19 {
		t.Fatal("complete pattern-first fixture membership differs")
	}
	pinPaths := make(map[string]patternFirstPin)
	for _, pin := range f.Pins {
		key := strings.ToLower(filepath.Clean(pin.Path))
		if _, exists := pinPaths[key]; exists || !filepath.IsAbs(pin.Path) || strings.HasSuffix(key, ".go") || strings.Contains(key, "sql80gocore") {
			t.Fatal("duplicate/nonabsolute/Go-under-test pin")
		}
		pinPaths[key] = pin
		file, err := os.Open(pin.Path)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.New()
		n, readErr := io.Copy(hash, file)
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || uint64(n) != pin.Bytes || strings.ToUpper(hex.EncodeToString(hash.Sum(nil))) != pin.SHA256 {
			t.Fatalf("source/data pin changed: %s", pin.Path)
		}
	}
	code := make(map[uint64]Instruction, len(f.Instructions))
	for _, row := range f.Instructions {
		if _, exists := code[row.RVA]; exists {
			t.Fatal("duplicate instruction RVA")
		}
		code[row.RVA] = row
	}
	physicalShape := []struct {
		rva   uint64
		raw   int64
		width uint64
		bytes string
	}{
		{0x521cf7, 5378295, 1, "11"}, {0x570bf1, 5701617, 1, "01"}, {0x7da0, 29088, 4, "04080000"},
		{0x31e7504, 52324612, 4, "FFFFFFC6"}, {0x3180bd0, 51904464, 8, "32A2DF2D992B0000"},
		{0x1697ea8, 23687848, 8, "689A690200000000"}, {0x1697ec8, 23687880, 8, "C459690200000000"},
		{0x1697ed0, 23687888, 8, "DC6D690200000000"}, {0x1697f10, 23687952, 8, "904C690200000000"},
		{0x1697f20, 23687968, 8, "A055690200000000"}, {0x1697f28, 23687976, 8, "D856690200000000"},
	}
	memory := NewMemory()
	expectedMemory := make([]MemorySegment, 0, 35)
	for _, row := range f.Regions {
		s, err := patternFirstMemory(row)
		if err != nil {
			t.Fatal(err)
		}
		if err = memory.AddKnown(s.Address, s.Data, s.Writable, s.Known); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range f.ExpectedRegions {
		s, err := patternFirstMemory(row)
		if err != nil {
			t.Fatal(err)
		}
		expectedMemory = append(expectedMemory, s)
	}
	for i, read := range f.Physical {
		shape := physicalShape[i]
		pin, exists := pinPaths[strings.ToLower(filepath.Clean(read.Path))]
		if !exists || pin.SHA256 != read.PESHA256 || read.PESHA256 != "15EAAB9F0B0D778499F07F5C0DD48E814319EA731763128E8EB5D1AFE50C7111" || read.RVA != shape.rva || read.RawOffset != shape.raw || read.Bytes != shape.width || read.Reason == "" || len(read.Using) == 0 || read.Region.Address != f.ImageBase+read.RVA || read.Region.Bytes != read.Bytes || read.Region.Writable || read.Region.RawHex != shape.bytes || read.Region.KnownHex != strings.Repeat("01", int(read.Bytes)) {
			t.Fatal("narrow FILE read provenance differs")
		}
		for _, using := range read.Using {
			if _, exists := code[using]; !exists {
				t.Fatal("FILE read use outside reviewed code")
			}
		}
		s, err := patternFirstMemory(read.Region)
		if err != nil {
			t.Fatal(err)
		}
		file, err := os.Open(read.Path)
		if err != nil {
			t.Fatal(err)
		}
		fileBytes := make([]byte, read.Bytes)
		_, readErr := file.ReadAt(fileBytes, read.RawOffset)
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || !bytes.Equal(fileBytes, s.Data) {
			t.Fatal("explicit physical bytes differ from pinned file")
		}
		if err = memory.AddKnown(s.Address, s.Data, false, s.Known); err != nil {
			t.Fatal(err)
		}
		expectedMemory = append(expectedMemory, s)
	}
	if f.Start.PC != f.EntryRVA || f.Start.NextPC != 0 || f.Start.Registers["rsp"] != 0x100010008 || f.Start.Registers["rdx"] != 0x600000000 || f.Start.Registers["r8"] != 4 || f.Start.Registers["r9"] != 0x600001000 || len(f.Start.History) != 0 || f.Expected.PC != f.Stop || f.Expected.NextPC != f.Stop || f.Expected.Registers["rsp"] != 0x100010010 {
		t.Fatal("clean pattern-first/final architectural state differs")
	}
	for _, check := range []struct {
		address uint64
		raw     string
	}{{0x600000000, "2500310032002500"}, {0x600001000, "31003200"}, {0x100010030, "02000000"}, {0x100010008, "EFBE0DF000000000"}, {0x1002098, "A0E1011100000000"}} {
		want, _ := hex.DecodeString(check.raw)
		got, err := memory.Read(check.address, len(want), false)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("exact input/frame/IAT differs at %#x", check.address)
		}
	}
	scratch, err := memory.Read(0x600002000, 850, true)
	if err != nil {
		t.Fatal(err)
	}
	mask, err := memory.Known(0x600002000, 850)
	if err != nil || !bytes.Equal(scratch, bytes.Repeat([]byte{0xa5}, 850)) {
		t.Fatal("initial scratch bytes differ")
	}
	for _, known := range mask {
		if known {
			t.Fatal("initial scratch was initialized")
		}
	}
	cpu, err := NewMachine(memory, code, f.ImageBase, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err = cpu.Restore(f.Start); err != nil {
		t.Fatal(err)
	}
	if cpu.Steps != 0 || len(cpu.History) != 0 || len(cpu.Visited) != 0 || len(cpu.UnknownLoads) != 0 || len(cpu.IndirectCalls) != 0 {
		t.Fatal("new Go CPU inherited old execution")
	}
	// Step the actual Go engine while counting original writes to watched scratch.
	// This only records addresses/opcodes; it does not inject data or outcomes.
	cpu.stop = f.Stop
	writes := make(map[[2]uint64]uint64)
	for cpu.PC != f.Stop {
		if cpu.Steps >= f.ExpectedSteps {
			t.Fatalf("budget exhausted PC=%#x steps=%d", cpu.PC, cpu.Steps)
		}
		row, exists := code[cpu.PC]
		if !exists {
			t.Fatalf("unmapped PC=%#x after %d steps", cpu.PC, cpu.Steps)
		}
		var watched *[2]uint64
		if row.Op == "MOV" || row.Op == "AND" {
			args, err := parseOperands(row.Intel)
			if err != nil {
				t.Fatal(err)
			}
			if len(args) > 0 && args[0].kind == "mem" {
				address, err := cpu.EffectiveAddress(args[0].text)
				if err != nil {
					t.Fatal(err)
				}
				width := args[0].width / 8
				if address >= 0x600002000 && address+uint64(width) <= 0x600002000+850 {
					key := [2]uint64{cpu.PC, uint64(width)}
					watched = &key
				}
			}
		}
		if err = cpu.Step(); err != nil {
			t.Fatalf("first NEW Go full-path failure: %v\nhistory=%v", err, cpu.History)
		}
		if watched != nil {
			writes[*watched]++
		}
	}
	result, err := cpu.Register("eax")
	if err != nil || result.Unknown != 0 || result.Value != 1 || cpu.Steps != 2459 {
		t.Fatalf("full-path return differs: EAX=%+v steps=%d error=%v", result, cpu.Steps, err)
	}
	if !reflect.DeepEqual(cpu.Visited, f.ExpectedVisited) {
		t.Fatal("complete visited instruction counts differ")
	}
	wantUnknown := make([]UnknownLoad, len(f.ExpectedUnknown))
	for i, load := range f.ExpectedUnknown {
		wantUnknown[i] = UnknownLoad{load.RVA, load.Address, load.Bytes}
	}
	if !reflect.DeepEqual(cpu.UnknownLoads, wantUnknown) {
		t.Fatalf("exact ordered42 unknown reads differ\nactual=%v\nexpected=%v", cpu.UnknownLoads, wantUnknown)
	}
	wantCalls := make([]IndirectCall, len(f.ExpectedCalls))
	for i, call := range f.ExpectedCalls {
		wantCalls[i] = IndirectCall{call.Source, call.Target}
	}
	if !reflect.DeepEqual(cpu.IndirectCalls, wantCalls) {
		t.Fatal("ordered19 original indirect calls differ")
	}
	wantWrites := make(map[[2]uint64]uint64)
	for _, write := range f.ExpectedWrites {
		wantWrites[[2]uint64{write.RVA, uint64(write.Bytes)}] = write.Count
	}
	if !reflect.DeepEqual(writes, wantWrites) {
		t.Fatalf("original scratch write attribution differs: actual=%v expected=%v", writes, wantWrites)
	}
	extensions := map[string]uint64{"SETNE": 0, "SETE": 0, "ROL": 0, "CRT_MOV_known_bytes": 0}
	var visitedSteps uint64
	for pc, count := range cpu.Visited {
		visitedSteps += count
		row := code[pc]
		if _, exists := extensions[row.Op]; exists {
			extensions[row.Op] += count
		}
		if pc >= 0x1001e1a0 && pc <= 0x1001e6ff && row.Op == "MOV" {
			extensions["CRT_MOV_known_bytes"] += count
		}
	}
	if visitedSteps != 2459 || !reflect.DeepEqual(extensions, f.ExpectedExtensions) || cpu.Visited[0x1694c90] != 6 || cpu.Visited[0x16956d8] != 2 || cpu.Visited[0x16955a0] != 2 || cpu.Visited[0x1001e230] != 6 {
		t.Fatal("original helper/CRT/extension totals differ")
	}
	if !reflect.DeepEqual(cpu.Snapshot(), f.Expected) {
		t.Fatalf("complete16 register/mask/flag/history final state differs\nactual=%+v\nexpected=%+v", cpu.Snapshot(), f.Expected)
	}
	actualMemory := memory.Snapshot()
	if !reflect.DeepEqual(actualMemory, expectedMemory) {
		for i := range actualMemory {
			if !reflect.DeepEqual(actualMemory[i], expectedMemory[i]) {
				t.Fatalf("full bytes/known/protection differ in region%d address=%#x", i, actualMemory[i].Address)
			}
		}
		t.Fatal("full35 memory membership differs")
	}
	t.Log("NEW Go parity:2459 steps/1033 distinct rows/42 ordered unknown reads/19 calls;6 CRT calls,318 CRT steps;EAX=1/full ABI+35 regions exact;fixture-only, not native SQL or MY POSTS acceptance")
}
