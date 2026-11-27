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

func scalarSaveExecutionFailure(t *testing.T, cpu *Machine, caseID uint64, trace []scalarContextTrace, cause error) {
	t.Helper()
	path := os.Getenv("KELIN_SQL80_GO_SCALAR_FAILURE_OUTPUT")
	if path == "" {
		return
	}
	if !filepath.IsAbs(path) {
		t.Fatalf("failure output must be absolute; original failure: %v", cause)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatalf("cannot preserve execution failure: %v; original failure: %v", err, cause)
	}
	report := struct {
		CaseID        uint64
		Cause         string
		FixtureSHA256 string
		State         CPUState
		Regions       []MemorySegment
		Steps         uint64
		Visited       map[uint64]uint64
		UnknownLoads  []UnknownLoad
		IndirectCalls []IndirectCall
		Trace         []scalarContextTrace
	}{caseID, cause.Error(), scalarContextFixtureSHA, cpu.Snapshot(), cpu.Memory.Snapshot(),
		cpu.Steps, cpu.Visited, cpu.UnknownLoads, cpu.IndirectCalls, trace}
	encodeErr := json.NewEncoder(file).Encode(report)
	closeErr := file.Close()
	if encodeErr != nil || closeErr != nil {
		t.Fatalf("failure snapshot incomplete: %v/%v; original failure: %v", encodeErr, closeErr, cause)
	}
	t.Logf("saved full failed execution state without replacing the failure: %s", path)
}

const scalarContextFixtureSHA = "649FDBF5106867D79BA77C34FA6494BA95C50C78B5A36F4D0C452BD65474A8BC"

type scalarContextTrace struct {
	Stage      string `json:"stage"`
	RawHex     string `json:"raw_hex,omitempty"`
	LCID       uint64 `json:"lcid,omitempty"`
	Flags      uint64 `json:"flags,omitempty"`
	Version    uint64 `json:"version,omitempty"`
	Left       uint64 `json:"left,omitempty"`
	LeftUnits  uint64 `json:"left_units,omitempty"`
	Right      uint64 `json:"right,omitempty"`
	RightUnits uint64 `json:"right_units,omitempty"`
	Manager    uint64 `json:"manager,omitempty"`
	Locale     uint64 `json:"locale,omitempty"`
}

type scalarContextCase struct {
	ID             uint64              `json:"id"`
	Name           string              `json:"name"`
	Left           []uint16            `json:"stored_utf16"`
	Right          []uint16            `json:"literal_utf16"`
	SQLEqual       bool                `json:"expected_sql_equal"`
	SQLObservation uint64              `json:"expected_sql_observation"`
	Result         int64               `json:"expected_result"`
	Steps          uint64              `json:"expected_steps"`
	EntryRSP       uint64              `json:"entry_rsp"`
	Initial        CPUState            `json:"initial_state"`
	Regions        []savedReturnRegion `json:"initial_regions"`
	Visited        map[uint64]uint64   `json:"expected_visited"`
	IndirectCalls  []struct {
		Source uint64 `json:"source"`
		Target uint64 `json:"target"`
	} `json:"expected_indirect_calls"`
	Trace                   []scalarContextTrace `json:"expected_trace"`
	FinalRegisters          map[string]uint64    `json:"expected_final_registers"`
	FinalMasks              map[string]uint64    `json:"expected_final_masks"`
	SyntheticInitial        bool                 `json:"reconstructed_clean_initial_state_is_synthetic"`
	FullFinalStateAvailable bool                 `json:"full_expected_final_flags_history_stack_available"`
	FifthBytes              uint64               `json:"fifth_argument_written_bytes"`
	TerminatorsAppended     bool                 `json:"input_terminators_appended"`
}

type scalarContextRIP struct {
	Address        uint64 `json:"address"`
	Bytes          uint64 `json:"bytes"`
	InstructionRVA uint64 `json:"instruction_rva"`
	Offset         uint64 `json:"raw_offset"`
	Source         string `json:"source"`
	TargetRVA      uint64 `json:"target_rva"`
}

type scalarContextFixture struct {
	Schema           uint64              `json:"schema_version"`
	Entry            uint64              `json:"entry_rva"`
	Stop             uint64              `json:"stop"`
	ImageBase        uint64              `json:"imagebase"`
	TotalSteps       uint64              `json:"total_expected_steps"`
	PythonExecutions uint64              `json:"python_cpu_executions"`
	PrefixReplays    uint64              `json:"old_prefix_replays"`
	CandidateSHA     string              `json:"scalar_candidate_sha256"`
	ReceiptSHA       string              `json:"scalar_receipt_sha256"`
	SQLSHA           string              `json:"native_sql_fixture_sha256"`
	Pins             []savedReturnPin    `json:"source_pins"`
	Instructions     []Instruction       `json:"instructions"`
	CompareCount     uint64              `json:"compare_instruction_count"`
	BaselineCount    uint64              `json:"baseline_region_count"`
	PhysicalRegions  []savedReturnRegion `json:"physical_regions"`
	RIPReads         []scalarContextRIP  `json:"rip_data_reads"`
	PhysicalSource   struct {
		Path           string `json:"path"`
		SHA            string `json:"pe_sha256"`
		FileNotRuntime bool   `json:"is_FILE_not_live_runtime"`
	} `json:"physical_source"`
	Metadata     json.RawMessage     `json:"metadata"`
	Cases        []scalarContextCase `json:"cases"`
	Scope        string              `json:"scope"`
	MissingFinal string              `json:"missing_saved_final_state"`
}

func decodeScalarContext(raw []byte) (scalarContextFixture, error) {
	var fixture scalarContextFixture
	required := []string{"schema_version", "entry_rva", "stop", "imagebase", "total_expected_steps", "python_cpu_executions", "old_prefix_replays",
		"scalar_candidate_sha256", "scalar_receipt_sha256", "native_sql_fixture_sha256", "source_pins", "instructions", "compare_instruction_count",
		"baseline_region_count", "physical_regions", "rip_data_reads", "physical_source", "metadata", "cases", "scope", "missing_saved_final_state"}
	if err := savedReturnFields(raw, required, nil); err != nil {
		return fixture, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return fixture, err
	}
	var cases []json.RawMessage
	if err := json.Unmarshal(top["cases"], &cases); err != nil {
		return fixture, err
	}
	for _, row := range cases {
		keys := []string{"id", "name", "stored_utf16", "literal_utf16", "expected_sql_equal", "expected_sql_observation", "expected_result", "expected_steps", "entry_rsp",
			"initial_state", "initial_regions", "expected_visited", "expected_indirect_calls", "expected_trace", "expected_final_registers", "expected_final_masks",
			"reconstructed_clean_initial_state_is_synthetic", "full_expected_final_flags_history_stack_available", "fifth_argument_written_bytes", "input_terminators_appended"}
		if err := savedReturnFields(row, keys, nil); err != nil {
			return fixture, err
		}
		var caseFields map[string]json.RawMessage
		if err := json.Unmarshal(row, &caseFields); err != nil {
			return fixture, err
		}
		if err := savedReturnFields(caseFields["initial_state"], []string{"pc", "nextpc", "registers", "unknown_register_bits", "cf", "zf", "sf", "of",
			"unknown_flags", "direction_flag", "direction_unknown", "scas_iterations", "scas_limit", "history"}, nil); err != nil {
			return fixture, err
		}
		if err := scalarRequiredRows(caseFields["initial_regions"], []string{"address", "bytes", "writable", "raw_hex", "known_hex", "sha256", "known_sha256"}, nil); err != nil {
			return fixture, err
		}
		if err := scalarRequiredRows(caseFields["expected_indirect_calls"], []string{"source", "target"}, nil); err != nil {
			return fixture, err
		}
		var traces []json.RawMessage
		if err := json.Unmarshal(caseFields["expected_trace"], &traces); err != nil {
			return fixture, err
		}
		for _, trace := range traces {
			var stage struct {
				Stage string `json:"stage"`
			}
			if err := json.Unmarshal(trace, &stage); err != nil {
				return fixture, err
			}
			required := []string{"stage"}
			switch stage.Stage {
			case "CTypeInfo":
				required = append(required, "raw_hex")
			case "DBCompareStringW":
				required = append(required, "lcid", "flags", "version", "left", "left_units", "right", "right_units")
			case "Compare80":
				required = append(required, "manager", "locale", "flags", "left", "left_units", "right", "right_units")
			default:
				return fixture, fmt.Errorf("unknown scalar trace stage %q", stage.Stage)
			}
			if err := savedReturnFields(trace, required, nil); err != nil {
				return fixture, err
			}
		}
	}
	for _, binding := range []struct {
		key      string
		required []string
		nullable map[string]bool
	}{
		{"source_pins", []string{"path", "bytes", "sha256"}, nil},
		{"instructions", []string{"rva", "length", "op", "intel", "relative_target"}, map[string]bool{"relative_target": true}},
		{"physical_regions", []string{"address", "bytes", "writable", "raw_hex", "known_hex", "sha256", "known_sha256"}, nil},
		{"rip_data_reads", []string{"address", "bytes", "instruction_rva", "raw_offset", "source", "target_rva"}, nil},
	} {
		if err := scalarRequiredRows(top[binding.key], binding.required, binding.nullable); err != nil {
			return fixture, err
		}
	}
	if err := savedReturnFields(top["physical_source"], []string{"path", "pe_sha256", "is_FILE_not_live_runtime"}, nil); err != nil {
		return fixture, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&fixture); err != nil {
		return fixture, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fixture, fmt.Errorf("trailing scalar fixture JSON: %v", err)
	}
	return fixture, nil
}

func scalarRequiredRows(raw json.RawMessage, required []string, nullable map[string]bool) error {
	var rows []json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return err
	}
	for _, row := range rows {
		if err := savedReturnFields(row, required, nullable); err != nil {
			return err
		}
	}
	return nil
}

func scalarRegister(cpu *Machine, name string) (uint64, error) {
	w, err := cpu.Register(name)
	if err != nil {
		return 0, err
	}
	if w.Unknown != 0 {
		return 0, fmt.Errorf("unknown scalar observation register %s", name)
	}
	return w.Value, nil
}

func scalarRead(memory *Memory, address uint64, count int) (uint64, error) {
	raw, err := memory.Read(address, count, false)
	if err != nil {
		return 0, err
	}
	var value uint64
	for i, b := range raw {
		value |= uint64(b) << (8 * i)
	}
	return value, nil
}

func scalarObserve(cpu *Machine) (scalarContextTrace, bool, error) {
	trace := scalarContextTrace{}
	if cpu.PC == 0x0056029b {
		pointer, err := scalarRegister(cpu, "rcx")
		if err != nil {
			return trace, false, err
		}
		raw, err := cpu.Memory.Read(pointer, 24, false)
		if err != nil {
			return trace, false, err
		}
		return scalarContextTrace{Stage: "CTypeInfo", RawHex: strings.ToUpper(hex.EncodeToString(raw))}, true, nil
	}
	if cpu.PC != 0x01690f14 && cpu.PC != 0x00429908 {
		return trace, false, nil
	}
	frame, err := scalarRegister(cpu, "rsp")
	if err != nil {
		return trace, false, err
	}
	trace.Stage = "DBCompareStringW"
	bindings := []struct {
		register string
		target   *uint64
	}{{"ecx", &trace.LCID}, {"edx", &trace.Flags}, {"r8b", &trace.Version}, {"r9", &trace.Left}}
	if cpu.PC == 0x00429908 {
		trace.Stage = "Compare80"
		bindings = []struct {
			register string
			target   *uint64
		}{{"rcx", &trace.Manager}, {"rdx", &trace.Locale}, {"r8d", &trace.Flags}, {"r9", &trace.Left}}
	}
	for _, binding := range bindings {
		value, err := scalarRegister(cpu, binding.register)
		if err != nil {
			return trace, false, err
		}
		*binding.target = value
	}
	for _, binding := range []struct {
		offset uint64
		count  int
		target *uint64
	}{{0x28, 4, &trace.LeftUnits}, {0x30, 8, &trace.Right}, {0x38, 4, &trace.RightUnits}} {
		value, err := scalarRead(cpu.Memory, frame+binding.offset, binding.count)
		if err != nil {
			return trace, false, err
		}
		*binding.target = value
	}
	return trace, true, nil
}

// Only this explicit fixture enables new Go scalar instruction invocations.
// The five original Python executions are expectations, never rerun here.
func TestSQL80GoFullScalarContextFiveSavedObservations(t *testing.T) {
	path := os.Getenv("KELIN_SQL80_GO_SCALAR_CONTEXT_FIXTURE")
	envHash := os.Getenv("KELIN_SQL80_GO_SCALAR_CONTEXT_SHA256")
	if path == "" && envHash == "" {
		t.Skip("explicit pinned scalar fixture not supplied")
	}
	if path == "" || !filepath.IsAbs(path) || envHash != scalarContextFixtureSHA {
		t.Fatal("absolute scalar fixture and exact SHA256 env are required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if savedReturnHash(raw) != scalarContextFixtureSHA {
		t.Fatal("scalar fixture hash mismatch")
	}
	fixture, err := decodeScalarContext(raw)
	if err != nil {
		t.Fatal(err)
	}
	if fixture.Schema != 1 || fixture.Entry != 0x00560250 || fixture.Stop != 0xf00dbeef || fixture.ImageBase != 0x1000000 || fixture.TotalSteps != 7994 ||
		fixture.PythonExecutions != 0 || fixture.PrefixReplays != 0 || fixture.CompareCount != 1229 || fixture.BaselineCount != 18 || len(fixture.Instructions) != 1663 ||
		len(fixture.Cases) != 5 || len(fixture.PhysicalRegions) != 6 || len(fixture.RIPReads) != 1 || fixture.Scope == "" || fixture.MissingFinal == "" ||
		fixture.CandidateSHA != "C7FC3726FE8AC3A9FA5528BBE29039FEEDDA14104F372DC2809DFA04DFFE7770" ||
		fixture.ReceiptSHA != "7718962259B10DE8BF3ABA97CBC43DA2C4603F31A423EE077135C0743AC73220" ||
		fixture.SQLSHA != "048E478D18903D560F9A508EC14A006809BFD72BBBA5E8F25BFB3C3157AB6664" {
		t.Fatal("scalar fixture scope/membership differs")
	}
	seen := make(map[string]bool)
	for _, pin := range fixture.Pins {
		key := strings.ToLower(filepath.Clean(pin.Path))
		if seen[key] || !filepath.IsAbs(pin.Path) {
			t.Fatal("duplicate/relative scalar source pin")
		}
		seen[key] = true
		file, err := os.Open(pin.Path)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.New()
		count, copyErr := io.Copy(hash, file)
		closeErr := file.Close()
		if copyErr != nil || closeErr != nil || uint64(count) != pin.Bytes || strings.ToUpper(hex.EncodeToString(hash.Sum(nil))) != pin.SHA256 {
			t.Fatalf("scalar source pin changed: %s", pin.Path)
		}
	}
	physical := fixture.PhysicalSource
	rip := fixture.RIPReads[0]
	if !physical.FileNotRuntime || physical.SHA != "15EAAB9F0B0D778499F07F5C0DD48E814319EA731763128E8EB5D1AFE50C7111" ||
		!seen[strings.ToLower(filepath.Clean(physical.Path))] || rip.Address != 72965464 || rip.TargetRVA != 56188248 || rip.Bytes != 8 ||
		rip.Offset != 56185176 || rip.Source != "explicit-PE-FILE-region" || fixture.PhysicalRegions[0].Address != rip.Address || fixture.PhysicalRegions[0].Writable {
		t.Fatal("explicit RIP FILE data binding differs")
	}
	code := make(map[uint64]Instruction, len(fixture.Instructions))
	for _, row := range fixture.Instructions {
		if _, exists := code[row.RVA]; exists {
			t.Fatal("duplicate scalar instruction RVA")
		}
		code[row.RVA] = row
	}
	ids, steps, results := []uint64{14, 15, 16, 138, 139}, []uint64{613, 586, 586, 3010, 3199}, []int64{1, 0, 0, 1, 1}
	var totalSteps uint64
	for index, caseData := range fixture.Cases {
		ok := t.Run(fmt.Sprintf("saved-%d", caseData.ID), func(t *testing.T) {
			if caseData.ID != ids[index] || caseData.Steps != steps[index] || caseData.Result != results[index] || !caseData.SyntheticInitial || caseData.FullFinalStateAvailable ||
				caseData.FifthBytes != 4 || caseData.TerminatorsAppended || caseData.SQLObservation > 1 || caseData.SQLEqual != (caseData.SQLObservation == 1) ||
				len(caseData.Regions) != 22 || len(caseData.Trace) != 3 || len(caseData.FinalRegisters) != 16 || len(caseData.FinalMasks) != 16 {
				t.Fatal("scalar case shape or original native observation differs")
			}
			memory := NewMemory()
			readonly := make(map[uint64]MemorySegment)
			for _, row := range append(append([]savedReturnRegion(nil), caseData.Regions...), fixture.PhysicalRegions...) {
				segment, err := savedReturnMemory(row)
				if err != nil {
					t.Fatal(err)
				}
				if err = memory.AddKnown(segment.Address, segment.Data, segment.Writable, segment.Known); err != nil {
					t.Fatal(err)
				}
				if !segment.Writable {
					readonly[segment.Address] = segment
				}
			}
			if len(readonly) != 27 || len(memory.Snapshot()) != 28 {
				t.Fatal("readonly saved/input/FILE memory count differs")
			}
			for _, binding := range []struct {
				address uint64
				units   []uint16
			}{{0x600000000, caseData.Left}, {0x600001000, caseData.Right}} {
				segment := readonly[binding.address]
				if len(segment.Data) != len(binding.units)*2 || len(binding.units) == 0 {
					t.Fatal("input terminators or lengths were changed")
				}
				for i, unit := range binding.units {
					if binary.LittleEndian.Uint16(segment.Data[2*i:]) != unit {
						t.Fatal("UTF16 input byte mismatch")
					}
				}
			}
			argument, err := memory.Read(caseData.EntryRSP+0x28, 8, true)
			if err != nil {
				t.Fatal(err)
			}
			known, err := memory.Known(caseData.EntryRSP+0x28, 8)
			if err != nil || binary.LittleEndian.Uint32(argument) != uint32(len(caseData.Right)*2) {
				t.Fatal("DWORD fifth argument mismatch")
			}
			for i, k := range known {
				if k != (i < 4) {
					t.Fatal("fifth argument padding silently initialized")
				}
			}
			cpu, err := NewMachine(memory, code, fixture.ImageBase, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err = cpu.Restore(caseData.Initial); err != nil {
				t.Fatal(err)
			}
			if cpu.PC != fixture.Entry || cpu.Steps != 0 || caseData.EntryRSP != 0x100010008 || cpu.reg("rsp") != (Word{Value: caseData.EntryRSP}) {
				t.Fatal("clean scalar entry state differs")
			}
			// Bind the same explicit stop sentinel as Run; Step allows a read-only
			// before-instruction observer without changing the core or return value.
			cpu.stop = fixture.Stop
			trace := make([]scalarContextTrace, 0, 3)
			for cpu.PC != fixture.Stop {
				if cpu.Steps >= caseData.Steps {
					t.Fatal("new Go scalar step budget exceeded")
				}
				observation, reached, err := scalarObserve(cpu)
				if err != nil {
					t.Fatal(err)
				}
				if reached {
					trace = append(trace, observation)
				}
				if err = cpu.Step(); err != nil {
					scalarSaveExecutionFailure(t, cpu, caseData.ID, trace, err)
					t.Fatal(err)
				}
			}
			eax := cpu.reg("eax")
			result := int64(int32(uint32(eax.Value)))
			if eax.Unknown != 0 || result != caseData.Result || (result == 0) != caseData.SQLEqual || cpu.Steps != caseData.Steps || cpu.NextPC != fixture.Stop ||
				cpu.reg("rsp") != (Word{Value: caseData.EntryRSP + 8}) || len(cpu.UnknownLoads) != 0 {
				t.Fatal("Go scalar result/SQL observation/ABI/accounting mismatch")
			}
			if !reflect.DeepEqual(cpu.Visited, caseData.Visited) || !reflect.DeepEqual(trace, caseData.Trace) {
				t.Fatal("full scalar visited/three-stage trace mismatch")
			}
			calls := make([]IndirectCall, len(caseData.IndirectCalls))
			for i, call := range caseData.IndirectCalls {
				calls[i] = IndirectCall{call.Source, call.Target}
			}
			if !reflect.DeepEqual(cpu.IndirectCalls, calls) {
				t.Fatal("original indirect call order differs")
			}
			for root, w := range cpu.RegisterSnapshot() {
				value, valueOK := caseData.FinalRegisters[root]
				mask, maskOK := caseData.FinalMasks[root]
				if !valueOK || !maskOK || w != (Word{value, mask}) {
					t.Fatalf("final scalar register/mask differs: %s %+v", root, w)
				}
			}
			for _, segment := range memory.Snapshot() {
				if expected, exists := readonly[segment.Address]; exists && !reflect.DeepEqual(segment, expected) {
					t.Fatalf("readonly state mutated at %#x", segment.Address)
				}
			}
			totalSteps += cpu.Steps
			t.Logf("NEW Go scalar id=%d result=%d originalSQL=%d steps=%d unknown=0; 3 stages/final16regs/ABI/readonly match; saved final flags/history/stack are absent and not claimed", caseData.ID, result, caseData.SQLObservation, cpu.Steps)
		})
		if !ok {
			t.FailNow()
		}
	}
	if totalSteps != 7994 {
		t.Fatal("new Go scalar total steps differ")
	}
}
