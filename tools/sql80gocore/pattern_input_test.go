package sql80gocore

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const patternInputSQLSHA = "C0FAE4DEEF97C42B312B6EBA9D10EBA263A3AAA8250F28DC4C0053590C08D548"
const patternInputTailSHA = "5EDD782DC053863E49D5BA26D2C0ABCE14FD6074DF916B6D75B2DA4CA33A0823"
const patternInputSafeMoveSHA = "75935F17DF323770C694D1921435CEBAAC3DEA8DB4731EC642896035DA327835"
const patternInputExpansionSHA = "FFC5E25E3062AE9019086641E4166CD46D04B5BA3A85CA38BEACC3FAC111BB46"

// This is a tool-only fresh-input boundary, not a production LIKE adapter.
// Borrow immutable initialized resources, never the saved result or scratch.
func newPatternInput(f patternFirstFixture, pattern, subject []uint16) (*Machine, *Memory, error) {
	if len(pattern) > 1024 || len(subject) > 1024 {
		return nil, nil, fmt.Errorf("tool input allocation budget exceeded")
	}
	memory := NewMemory()
	for _, row := range append(append([]patternFirstRegion(nil), f.Regions...), patternInputPhysical(f)...) {
		switch row.Address {
		case 0x600000000, 0x600001000, 0x600002000, 0x100000000:
			continue
		}
		s, err := patternFirstMemory(row)
		if err != nil {
			return nil, nil, err
		}
		if s.Writable {
			return nil, nil, fmt.Errorf("unexpected writable borrowed region %#x", s.Address)
		}
		if err := memory.AddKnown(s.Address, s.Data, false, s.Known); err != nil {
			return nil, nil, err
		}
	}
	for _, input := range []struct {
		address uint64
		units   []uint16
	}{{0x600000000, pattern}, {0x600001000, subject}} {
		if len(input.units) == 0 {
			continue // Non-NULL empty has a pointer but no readable terminator.
		}
		raw := make([]byte, 2*len(input.units))
		for i, unit := range input.units {
			binary.LittleEndian.PutUint16(raw[2*i:], unit)
		}
		if err := memory.Add(input.address, raw, false, true); err != nil {
			return nil, nil, err
		}
	}
	for _, region := range []struct {
		address uint64
		size    int
	}{{0x100000000, 131072}, {0x600002000, 200*len(pattern) + 50}} {
		if err := memory.Add(region.address, bytes.Repeat([]byte{0xA5}, region.size), true, false); err != nil {
			return nil, nil, err
		}
	}
	const rsp = uint64(0x100010008)
	for _, cell := range []struct {
		offset uint64
		value  uint64
		width  int
	}{{0, f.Stop, 8}, {0x28, uint64(len(subject)), 4}, {0x30, 0, 8}, {0x38, 0, 8}, {0x40, 0, 1}, {0x48, 0x600002000, 8}, {0x50, 0, 8}} {
		raw := make([]byte, 8)
		binary.LittleEndian.PutUint64(raw, cell.value)
		if err := memory.Write(rsp+cell.offset, raw[:cell.width], true); err != nil {
			return nil, nil, err
		}
	}
	code := make(map[uint64]Instruction, len(f.Instructions))
	for _, row := range f.Instructions {
		if _, exists := code[row.RVA]; exists {
			return nil, nil, fmt.Errorf("duplicate original instruction")
		}
		code[row.RVA] = row
	}
	cpu, err := NewMachine(memory, code, f.ImageBase, 0xA5A5A5A5A5A5A5A5)
	if err != nil {
		return nil, nil, err
	}
	for _, register := range []struct {
		name  string
		value uint64
	}{{"rsp", rsp}, {"rcx", 0x400000000}, {"rdx", 0x600000000}, {"r8d", uint64(len(pattern))}, {"r9", 0x600001000}} {
		if err := cpu.SetRegister(register.name, register.value, 0); err != nil {
			return nil, nil, err
		}
	}
	return cpu, memory, nil
}

func patternInputPhysical(f patternFirstFixture) []patternFirstRegion {
	rows := make([]patternFirstRegion, len(f.Physical))
	for i := range rows {
		rows[i] = f.Physical[i].Region
	}
	return rows
}

func TestSQL80PatternInputSavedSQL(t *testing.T) {
	fixturePath, selection, reportDir := os.Getenv("KELIN_SQL80_PATTERN_INPUT_FIXTURE"), os.Getenv("KELIN_SQL80_PATTERN_INPUT_CASES"), os.Getenv("KELIN_SQL80_PATTERN_INPUT_REPORT")
	if fixturePath == "" && selection == "" && reportDir == "" {
		t.Skip("explicit fresh-input fixture, selected saved observations and report directory required")
	}
	if !filepath.IsAbs(fixturePath) || !filepath.IsAbs(reportDir) || selection == "" {
		t.Fatal("absolute fixture/report paths and explicit case selection required")
	}
	raw, err := os.ReadFile(fixturePath)
	if err != nil || patternFirstHash(raw) != patternFirstFixtureSHA {
		t.Fatalf("pinned original resource fixture: %v", err)
	}
	f, err := patternFirstDecode(raw)
	if err != nil {
		t.Fatal(err)
	}
	// The a% fast prefix takes DBCompareStringW's manager vtable+0x18.
	// Import only its witnessed FILE pointer; no implicit PE-memory fallback.
	peBytes, err := os.ReadFile(f.Physical[5].Path)
	if err != nil || patternFirstHash(peBytes) != "15EAAB9F0B0D778499F07F5C0DD48E814319EA731763128E8EB5D1AFE50C7111" {
		t.Fatalf("original pointer source PE: %v", err)
	}
	pointer := []byte{0x20, 0x4c, 0x69, 0x02, 0, 0, 0, 0}
	if !bytes.Equal(peBytes[23687864:23687872], pointer) {
		t.Fatal("original manager vtable+0x18 FILE pointer differs")
	}
	f.Regions = append(f.Regions, patternFirstRegion{Address: 0x2697eb8, Bytes: 8,
		RawHex: "204C690200000000", KnownHex: "0101010101010101",
		SHA256: patternFirstHash(pointer), KnownSHA256: patternFirstHash(bytes.Repeat([]byte{1}, 8))})
	// Its original callee in turn dispatches through manager vtable+0x10.
	pointer = []byte{0x08, 0x99, 0x42, 0x01, 0, 0, 0, 0}
	if !bytes.Equal(peBytes[23687856:23687864], pointer) {
		t.Fatal("original manager vtable+0x10 FILE pointer differs")
	}
	f.Regions = append(f.Regions, patternFirstRegion{Address: 0x2697eb0, Bytes: 8,
		RawHex: "0899420100000000", KnownHex: "0101010101010101",
		SHA256: patternFirstHash(pointer), KnownSHA256: patternFirstHash(bytes.Repeat([]byte{1}, 8))})
	if tailPath := os.Getenv("KELIN_SQL80_PATTERN_INPUT_TAIL"); tailPath != "" {
		if !filepath.IsAbs(tailPath) {
			t.Fatal("absolute explicit tail decode required")
		}
		raw, err := os.ReadFile(tailPath)
		if err != nil || patternFirstHash(raw) != patternInputTailSHA {
			t.Fatalf("tail decode pin: %v", err)
		}
		var decoded struct {
			Functions []struct {
				Instructions []struct {
					Instruction
					RawOffset uint64 `json:"raw_offset"`
					Bytes     string `json:"bytes"`
				} `json:"instructions"`
			} `json:"functions"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded.Functions) != 1 {
			t.Fatalf("tail decode shape: %v", err)
		}
		next := uint64(0x16930fc)
		for _, row := range decoded.Functions[0].Instructions {
			encoded, err := hex.DecodeString(row.Bytes)
			if err != nil || row.RVA != next || row.RawOffset != row.RVA-3072 || uint64(len(encoded)) != row.Length || !bytes.Equal(peBytes[row.RawOffset:row.RawOffset+row.Length], encoded) {
				t.Fatal("tail instruction differs from original physical bytes")
			}
			next += row.Length
			f.Instructions = append(f.Instructions, row.Instruction)
		}
		if next != 0x169320f {
			t.Fatal("tail original RuntimeFunction extent differs")
		}
	}
	if path := os.Getenv("KELIN_SQL80_PATTERN_INPUT_SAFEMOVE"); path != "" {
		if !filepath.IsAbs(path) {
			t.Fatal("absolute explicit memmove_s decode required")
		}
		raw, err := os.ReadFile(path)
		if err != nil || patternFirstHash(raw) != patternInputSafeMoveSHA {
			t.Fatalf("memmove_s decode pin: %v", err)
		}
		crt, err := os.ReadFile("E:/kelin-go/.tools/legacy-db/download/2008r2sp2/media/x64/msvcr80.dll")
		if err != nil || patternFirstHash(crt) != "9057122257152E2C5CBAD85172AFE9E305171671DFE93DBEEA0220A2176D4C0C" {
			t.Fatalf("packaged CRT pin: %v", err)
		}
		var decoded struct {
			Instructions []struct {
				Instruction
				RawOffset uint64 `json:"raw_offset"`
				Bytes     string `json:"bytes"`
			} `json:"instructions"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		next := uint64(0x869f0)
		for _, row := range decoded.Instructions {
			encoded, err := hex.DecodeString(row.Bytes)
			if err != nil || row.RVA != next || row.RawOffset != row.RVA-3072 || uint64(len(encoded)) != row.Length || !bytes.Equal(crt[row.RawOffset:row.RawOffset+row.Length], encoded) {
				t.Fatal("memmove_s instruction differs from original physical bytes")
			}
			next += row.Length
			row.Instruction.RVA += 0x10000000
			if row.RelativeTarget != nil {
				row.RelativeTarget = &RelativeTarget{RVA: row.RelativeTarget.RVA + 0x10000000}
			}
			f.Instructions = append(f.Instructions, row.Instruction)
		}
		if next != 0x86a77 {
			t.Fatal("memmove_s RuntimeFunction extent differs")
		}
		// Explicit SQL import MSVCR80!memmove_s -> pinned packaged export.
		// This is fixture relocation, not a claim about live SxS resolution.
		pointer := []byte{0xf0, 0x69, 0x08, 0x11, 0, 0, 0, 0}
		f.Regions = append(f.Regions, patternFirstRegion{Address: 0x1001e78, Bytes: 8, RawHex: "F069081100000000", KnownHex: "0101010101010101", SHA256: patternFirstHash(pointer), KnownSHA256: patternFirstHash(bytes.Repeat([]byte{1}, 8))})
	}
	if os.Getenv("KELIN_SQL80_PATTERN_INPUT_EXPANSION") == "1" {
		// Reuse the already pinned three-entry FILE projection. This is not
		// the full expansion table or proof of live writable .data contents.
		raw, err := os.ReadFile(filepath.Join("..", "sql80resources", "assets", "registration-name-scalar-bundle.json"))
		if err != nil || patternFirstHash(raw) != patternInputExpansionSHA {
			t.Fatalf("saved expansion resource: %v", err)
		}
		var registration struct {
			Regions []patternFirstRegion `json:"regions"`
		}
		if err := json.Unmarshal(raw, &registration); err != nil || len(registration.Regions) != 27 {
			t.Fatalf("saved expansion shape: %v", err)
		}
		for i, address := range []uint64{0x4256a3c, 0x4256a40, 0x4256a58} {
			row := registration.Regions[24+i]
			if row.Address != address || row.Bytes != 4 || row.Writable || row.KnownHex != "01010101" {
				t.Fatal("saved expansion entry differs")
			}
			f.Regions = append(f.Regions, row)
		}
	}
	raw, err = os.ReadFile(filepath.Join("..", "..", "internal", "legacy", "testdata", "sql_semantics_vectors.json"))
	if err != nil || patternFirstHash(raw) != patternInputSQLSHA {
		t.Fatalf("pinned native SQL observation fixture: %v", err)
	}
	var native struct {
		EngineVersion string `json:"engine_version"`
		Collation     string `json:"collation"`
		Compatibility int    `json:"compatibility_level"`
		Pairs         []struct {
			ID       string   `json:"id"`
			Subject  []uint16 `json:"left_utf16"`
			Pattern  []uint16 `json:"right_utf16"`
			Expected *int     `json:"expected_like"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(raw, &native); err != nil || native.EngineVersion != "10.50.4000.0" || native.Collation != "Chinese_PRC_CI_AS" || native.Compatibility != 80 {
		t.Fatalf("native SQL profile differs: %v", err)
	}
	wanted := make(map[string]bool)
	for _, id := range strings.Split(selection, ",") {
		if id == "" || wanted[id] {
			t.Fatal("empty or duplicate selected case")
		}
		wanted[id] = true
	}
	for _, row := range native.Pairs {
		if !wanted[row.ID] {
			continue
		}
		delete(wanted, row.ID)
		t.Run(row.ID, func(t *testing.T) {
			if row.Expected == nil || (*row.Expected != 0 && *row.Expected != 1) {
				t.Fatal("selected observation is not a captured non-NULL Boolean")
			}
			cpu, memory, err := newPatternInput(f, row.Pattern, row.Subject)
			if err != nil {
				t.Fatal(err)
			}
			before := memory.Snapshot()
			if os.Getenv("KELIN_SQL80_PATTERN_INPUT_CONFLUENT") == "1" {
				inputState := cpu.Snapshot()
				result, stats, runErr := cpu.RunPrivateScalar(f.EntryRVA, f.Stop, []PrivateRegion{{0x100000000, 131072}, {0x600002000, uint64(200*len(row.Pattern) + 50)}}, ConfluenceLimits{Steps: 1000000, States: 64})
				validation := ""
				if runErr != nil {
					validation = runErr.Error()
				} else if result != uint32(*row.Expected) {
					validation = fmt.Sprintf("original result %d, saved SQL %d", result, *row.Expected)
				}
				stateUnchanged := reflect.DeepEqual(inputState, cpu.Snapshot())
				memoryUnchanged := reflect.DeepEqual(before, memory.Snapshot())
				if !stateUnchanged || !memoryUnchanged {
					validation = "confluent call mutated its input machine or memory"
				}
				report := map[string]any{"id": row.ID, "pattern": row.Pattern, "subject": row.Subject, "expected": *row.Expected, "result": result, "confluence": stats, "validation_error": validation, "passed": validation == "", "input_state_unchanged": stateUnchanged, "input_memory_unchanged": memoryUnchanged, "resource_sha256": patternFirstFixtureSHA, "sql_sha256": patternInputSQLSHA, "tail_decode_path": os.Getenv("KELIN_SQL80_PATTERN_INPUT_TAIL"), "safe_move_decode_path": os.Getenv("KELIN_SQL80_PATTERN_INPUT_SAFEMOVE")}
				patternInputSaveReport(t, filepath.Join(reportDir, "case-"+row.ID+".json"), report)
				if validation != "" {
					t.Fatal(validation)
				}
				t.Logf("private scalar matched saved SQL: result=%d stats=%+v; every arm known/ABI restored, caller input unchanged", result, stats)
				return
			}
			result, runErr := cpu.Run(f.EntryRVA, f.Stop, 1000000)
			report := map[string]any{"id": row.ID, "pattern": row.Pattern, "subject": row.Subject, "expected": *row.Expected, "result": result, "steps": cpu.Steps, "distinct_instructions": len(cpu.Visited), "state": cpu.Snapshot(), "error": nil, "resource_sha256": patternFirstFixtureSHA, "sql_sha256": patternInputSQLSHA, "tail_decode_path": os.Getenv("KELIN_SQL80_PATTERN_INPUT_TAIL")}
			if runErr != nil {
				report["error"] = runErr.Error()
				report["failure_memory"] = memory.Snapshot()
			}
			data, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			file, err := os.OpenFile(filepath.Join(reportDir, "case-"+row.ID+".json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, writeErr := file.Write(data)
			closeErr := file.Close()
			if writeErr != nil || closeErr != nil {
				t.Fatalf("report write: %v / %v", writeErr, closeErr)
			}
			if runErr != nil {
				t.Fatalf("original execution failed, not SQL FALSE: %v", runErr)
			}
			if result != uint32(*row.Expected) {
				t.Fatalf("original result %d, saved SQL %d", result, *row.Expected)
			}
			state := cpu.Snapshot()
			if state.PC != f.Stop || state.Registers["rsp"] != 0x100010010 || state.UnknownRegisterBits["rsp"] != 0 {
				t.Fatal("return frame differs")
			}
			for _, name := range []string{"rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"} {
				if state.Registers[name] != 0xA5A5A5A5A5A5A5A5 || state.UnknownRegisterBits[name] != 0 {
					t.Fatalf("nonvolatile %s differs", name)
				}
			}
			after := memory.Snapshot()
			if len(before) != len(after) {
				t.Fatal("memory membership differs")
			}
			for i, region := range before {
				if !region.Writable && !reflect.DeepEqual(region, after[i]) {
					t.Fatal("immutable input or resource changed")
				}
			}
			t.Logf("saved SQL matched: result=%d steps=%d distinct=%d; fresh stack/inputs/scratch, no native SQL or production adapter", result, cpu.Steps, len(cpu.Visited))
		})
	}
	if len(wanted) != 0 {
		t.Fatalf("unknown saved case IDs: %v", wanted)
	}
}

func patternInputSaveReport(t *testing.T, path string, report any) {
	t.Helper()
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		t.Fatalf("report write: %v / %v", writeErr, closeErr)
	}
}
