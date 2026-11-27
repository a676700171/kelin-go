package sql80gocore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

const patternUnknownFailureSHA = "146FC47EF3D5AA1EB931929812ABA1A4BAD530E88E3F4845954D9285856B8850"

func patternBranchRead(t *testing.T, path, hash string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || patternFirstHash(raw) != hash {
		t.Fatalf("pinned branch input %s: %v", path, err)
	}
	return raw
}

// Both CF assumptions are explored. No unknown memory byte is initialized,
// no original prefix is replayed, and a failed/ambiguous arm cannot prove LIKE.
func TestSQL80PatternUnknownBranch(t *testing.T) {
	output := os.Getenv("KELIN_SQL80_PATTERN_BRANCH_OUT")
	if output == "" {
		t.Skip("explicit output directory for saved unknown-branch proof required")
	}
	if !filepath.IsAbs(output) {
		t.Fatal("absolute branch output directory required")
	}
	raw := patternBranchRead(t, "D:/kelin-go-runtime/pattern-input-391eb62533b2496199b8421e7bd83f9b/ascii_case.json", patternUnknownFailureSHA)
	var saved struct {
		ID      string          `json:"id"`
		Pattern []uint16        `json:"pattern"`
		Subject []uint16        `json:"subject"`
		Steps   uint64          `json:"steps"`
		State   CPUState        `json:"state"`
		Memory  []MemorySegment `json:"failure_memory"`
		Error   string          `json:"error"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ID != "ascii_case" || saved.Steps != 2737 || saved.State.PC != 0x16931eb || !slices.Contains(saved.State.UnknownFlags, "cf") || saved.Error != "execution failed at 0x16931eb after 2737 steps: unknown input affects a control-flow condition AE" {
		t.Fatal("saved first unknown control boundary differs")
	}
	parentPath, parentHash := os.Getenv("KELIN_SQL80_PATTERN_BRANCH_PARENT"), os.Getenv("KELIN_SQL80_PATTERN_BRANCH_PARENT_SHA")
	if parentPath != "" || parentHash != "" {
		if !filepath.IsAbs(parentPath) || len(parentHash) != 64 {
			t.Fatal("absolute saved parent and SHA required")
		}
		var parent struct {
			Root   string          `json:"saved_failure_sha256"`
			Case   string          `json:"case"`
			Passed bool            `json:"passed"`
			Error  string          `json:"validation_error"`
			Steps  uint64          `json:"new_steps"`
			State  CPUState        `json:"final_state"`
			Memory []MemorySegment `json:"final_memory"`
		}
		if err := json.Unmarshal(patternBranchRead(t, parentPath, parentHash), &parent); err != nil {
			t.Fatal(err)
		}
		if parent.Root != patternUnknownFailureSHA || parent.Case != saved.ID || parent.Passed || parent.Steps == 0 || parent.Error != fmt.Sprintf("execution failed at 0x16931eb after %d steps: unknown input affects a control-flow condition AE", parent.Steps) || parent.State.PC != 0x16931eb || !slices.Contains(parent.State.UnknownFlags, "cf") {
			t.Fatal("parent is not a saved unresolved same-condition continuation")
		}
		saved.State, saved.Memory = parent.State, parent.Memory
	}
	fixture, err := patternFirstDecode(patternBranchRead(t, "D:/Users/developer/.codex/tmp/kelin-sql80-go-pattern-first-2de591bfae1646209b319719f959feef/pattern-first-go-fixture.json", patternFirstFixtureSHA))
	if err != nil {
		t.Fatal(err)
	}
	code := make(map[uint64]Instruction)
	add := func(row Instruction) {
		if _, exists := code[row.RVA]; exists {
			t.Fatalf("duplicate original instruction %#x", row.RVA)
		}
		code[row.RVA] = row
	}
	for _, row := range fixture.Instructions {
		add(row)
	}
	var tail struct {
		Functions []struct {
			Instructions []Instruction `json:"instructions"`
		} `json:"functions"`
	}
	if err := json.Unmarshal(patternBranchRead(t, "D:/kelin-go-runtime/pattern-tail-decode-e38bbbe8d87e4463bbf05732f56bfa3d/decode.json", patternInputTailSHA), &tail); err != nil || len(tail.Functions) != 1 {
		t.Fatalf("tail resource: %v", err)
	}
	for _, row := range tail.Functions[0].Instructions {
		add(row)
	}
	var crt struct {
		Instructions []Instruction `json:"instructions"`
	}
	if err := json.Unmarshal(patternBranchRead(t, "D:/kelin-go-runtime/pattern-memmove-s-decode-7ff798575f414293a80259b1da9cca21/decode.json", patternInputSafeMoveSHA), &crt); err != nil {
		t.Fatal(err)
	}
	for _, row := range crt.Instructions {
		row.RVA += 0x10000000
		if row.RelativeTarget != nil {
			row.RelativeTarget = &RelativeTarget{RVA: row.RelativeTarget.RVA + 0x10000000}
		}
		add(row)
	}
	branch := code[saved.State.PC]
	if len(code) != 4390 || branch.Op != "JAE" || branch.Intel != "jnb 0x16931f4" || branch.RelativeTarget == nil || branch.RelativeTarget.RVA != 0x16931f4 {
		t.Fatalf("original branch/resource differs: %+v", branch)
	}
	var native struct {
		Pairs []struct {
			ID       string   `json:"id"`
			Subject  []uint16 `json:"left_utf16"`
			Pattern  []uint16 `json:"right_utf16"`
			Expected *int     `json:"expected_like"`
		} `json:"pairs"`
	}
	if err := json.Unmarshal(patternBranchRead(t, filepath.Join("..", "..", "internal", "legacy", "testdata", "sql_semantics_vectors.json"), patternInputSQLSHA), &native); err != nil {
		t.Fatal(err)
	}
	expected := -1
	for _, row := range native.Pairs {
		if row.ID == saved.ID {
			if row.Expected == nil || !reflect.DeepEqual(row.Pattern, saved.Pattern) || !reflect.DeepEqual(row.Subject, saved.Subject) {
				t.Fatal("saved/native operands differ")
			}
			expected = *row.Expected
		}
	}
	if expected != 1 {
		t.Fatal("original SQL observation identity differs")
	}
	for _, cf := range []bool{false, true} {
		t.Run(fmt.Sprintf("cf_%t", cf), func(t *testing.T) {
			memory := NewMemory()
			writable := 0
			for _, s := range saved.Memory {
				if s.Writable {
					writable++
					if s.Address != 0x100000000 && s.Address != 0x600002000 {
						t.Fatal("unexpected external writable region")
					}
				}
				if err := memory.AddKnown(s.Address, s.Data, s.Writable, s.Known); err != nil {
					t.Fatal(err)
				}
			}
			if writable != 2 {
				t.Fatal("original private stack/scratch extent differs")
			}
			// Prove the optional context is absent while the adjacent field stays unknown.
			zero, err := memory.Read(0x10000fd40, 8, false)
			if err != nil || !bytes.Equal(zero, make([]byte, 8)) {
				t.Fatal("optional context is not known NULL")
			}
			unknown, err := memory.Known(0x10000fd48, 8)
			if err != nil || slices.Contains(unknown, true) {
				t.Fatal("unknown field was initialized")
			}
			for _, offset := range []uint64{0x30, 0x38, 0x50} {
				x, err := memory.Read(0x100010008+offset, 8, false)
				if err != nil || !bytes.Equal(x, make([]byte, 8)) {
					t.Fatal("non-NULL original optional caller argument")
				}
			}
			before := memory.Snapshot()
			cpu, err := NewMachine(memory, code, fixture.ImageBase, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := cpu.Restore(saved.State); err != nil {
				t.Fatal(err)
			}
			if cpu.Steps != 0 || len(cpu.History) != 0 || len(cpu.Visited) != 0 {
				t.Fatal("old prefix accounting was inherited")
			}
			// Exhaust the one Boolean condition, keeping SF/ZF/OF and all data masks.
			cpu.Flags.CF = Flag{Value: cf}
			assumed := cpu.Snapshot()
			if !reflect.DeepEqual(before, memory.Snapshot()) {
				t.Fatal("branch assumption changed data")
			}
			result, runErr := cpu.Run(saved.State.PC, fixture.Stop, 1000000)
			validation := ""
			if runErr != nil {
				validation = runErr.Error()
			} else if result != uint32(expected) {
				validation = fmt.Sprintf("saved SQL mismatch: %d", result)
			}
			state := cpu.Snapshot()
			if validation == "" && (state.PC != fixture.Stop || state.Registers["rsp"] != 0x100010010 || state.UnknownRegisterBits["rsp"] != 0) {
				validation = "original return frame differs"
			}
			if validation == "" && (state.DirectionUnknown || state.DirectionFlag) {
				validation = "original ABI direction flag differs"
			}
			for _, name := range []string{"rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"} {
				if validation == "" && (state.Registers[name] != 0xA5A5A5A5A5A5A5A5 || state.UnknownRegisterBits[name] != 0) {
					validation = "original nonvolatile differs: " + name
				}
			}
			after := memory.Snapshot()
			if len(before) != len(after) {
				t.Fatal("memory membership differs")
			}
			for i, s := range before {
				if !s.Writable && !reflect.DeepEqual(s, after[i]) {
					validation = "immutable input/ROM changed"
				}
			}
			report := map[string]any{"saved_failure_sha256": patternUnknownFailureSHA, "parent_path": parentPath, "parent_sha256": parentHash, "case": saved.ID, "assumption_cf": cf, "assumption_state": assumed, "result": result, "expected_saved_sql": expected, "validation_error": validation, "passed": validation == "", "new_steps": cpu.Steps, "distinct_instructions": len(cpu.Visited), "unknown_loads": cpu.UnknownLoads, "calls": cpu.IndirectCalls, "final_state": state, "final_memory": after, "replayed_prefix_steps": 0}
			data, err := json.MarshalIndent(report, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			file, err := os.OpenFile(filepath.Join(output, fmt.Sprintf("cf_%t.json", cf)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err != nil {
				t.Fatal(err)
			}
			_, writeErr := file.Write(data)
			closeErr := file.Close()
			if writeErr != nil || closeErr != nil {
				t.Fatalf("branch report: %v / %v", writeErr, closeErr)
			}
			if validation != "" {
				t.Fatal(validation)
			}
			t.Logf("original CF=%t arm returned %d, %d NEW steps; prefix0, immutable/ABI exact", cf, result, cpu.Steps)
		})
	}
}
