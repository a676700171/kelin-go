package sql80gocore

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func TestReadonlyMixedKnownAddAndSnapshot(t *testing.T) {
	m := NewMemory()
	data, known := []byte{1, 0xa5, 3, 0xa5}, []bool{true, false, true, false}
	if err := m.AddKnown(0x2000, data, false, known); err != nil {
		t.Fatal(err)
	}
	data[0], known[0] = 9, false
	w, err := m.readWord(0x2000, 32)
	if err != nil || w != (Word{0xa503a501, 0xff00ff00}) {
		t.Fatalf("mixed readonly word: %+v/%v", w, err)
	}
	rejected(t, m.WriteKnown(0x2000, []byte{7}, []bool{true}), "read-only")
	snapshot := m.Snapshot()
	if len(snapshot) != 1 || snapshot[0].Writable {
		t.Fatal("snapshot protections")
	}
	snapshot[0].Data[0], snapshot[0].Known[0] = 9, false
	w, _ = m.readWord(0x2000, 32)
	if w != (Word{0xa503a501, 0xff00ff00}) {
		t.Fatal("snapshot leaked mutable bytes/mask")
	}
	rejected(t, m.AddKnown(0x3000, []byte{1, 2}, true, []bool{true}), "length mismatch")
	if len(m.Snapshot()) != 1 {
		t.Fatal("failed import committed a region")
	}
}

func TestCPUStateSnapshotRestoreAndFreshAccounting(t *testing.T) {
	source := newCPU(t)
	for i, root := range rootNames {
		set(t, source, root, math.MaxUint64-uint64(i), uint64(1)<<uint(i))
	}
	source.Flags = Flags{CF: Flag{true, true}, ZF: Flag{false, true}, SF: Flag{true, false}, OF: Flag{false, true}, DF: Flag{true, true}}
	source.PC, source.NextPC, source.SCASIterations, source.SCASLimit = 0x2000, 0x2004, 123, 1000
	source.Steps = 30
	source.History = []TraceEntry{{0x1000, "nop"}}
	source.Visited[0x1000] = 30
	source.UnknownLoads = []UnknownLoad{{0x1000, 0x3000, 8}}
	source.IndirectCalls = []IndirectCall{{0x1000, 0x4000}}
	state := source.Snapshot()
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	var decoded CPUState
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(state, decoded) {
		t.Fatal("state JSON precision/schema roundtrip")
	}
	restored := newCPU(t)
	if err = restored.Restore(decoded); err != nil {
		t.Fatal(err)
	}
	if restored.PC != source.PC || restored.NextPC != source.NextPC || restored.Flags != source.Flags ||
		restored.SCASIterations != 123 || restored.SCASLimit != 1000 || !reflect.DeepEqual(restored.RegisterSnapshot(), source.RegisterSnapshot()) {
		t.Fatal("architecture not restored")
	}
	if restored.Steps != 0 || len(restored.History) != 0 || len(restored.Visited) != 0 || len(restored.UnknownLoads) != 0 || len(restored.IndirectCalls) != 0 {
		t.Fatal("historical work replayed into fresh accounting")
	}
	state.Registers["rax"], state.UnknownRegisterBits["rax"], state.History[0].PC = 0, 0, 0
	wantReg(t, source, "rax", math.MaxUint64, 1)
	wantReg(t, restored, "rax", math.MaxUint64, 1)
	if source.History[0].PC != 0x1000 {
		t.Fatal("snapshot leaked history")
	}
}

func TestCPUStateRestoreValidationIsAtomic(t *testing.T) {
	m := newCPU(t)
	set(t, m, "rax", 99, 0xff)
	m.PC = 0x1234
	before := m.Snapshot()
	invalid := m.Snapshot()
	delete(invalid.Registers, "r15")
	rejected(t, m.Restore(invalid), "16 root registers")
	if !reflect.DeepEqual(before, m.Snapshot()) {
		t.Fatal("invalid state partially committed")
	}
	invalid = m.Snapshot()
	delete(invalid.UnknownRegisterBits, "r15")
	invalid.UnknownRegisterBits["eax"] = 0
	rejected(t, m.Restore(invalid), "missing root register")
	invalid = m.Snapshot()
	invalid.UnknownFlags = []string{"cf", "cf"}
	rejected(t, m.Restore(invalid), "duplicate")
	invalid.UnknownFlags = []string{"pf"}
	rejected(t, m.Restore(invalid), "unsupported CPU unknown flag")
	if !reflect.DeepEqual(before, m.Snapshot()) {
		t.Fatal("flag validation partially committed")
	}
}

func TestCPUStateJSONRejectsLossyNumbersAndMalformedHistory(t *testing.T) {
	for _, raw := range []string{
		`{"registers":{"rax":18446744073709551616}}`,
		`{"registers":{"rax":1.5}}`,
		`{"registers":{"rax":-1}}`,
		`{"history":[[1.5,"nop"]]}`,
		`{"history":[[1]]}`,
		`{"history":[[1,"nop",2]]}`,
	} {
		var state CPUState
		if err := json.Unmarshal([]byte(raw), &state); err == nil {
			t.Fatalf("invalid JSON accepted: %s", raw)
		}
	}
	var entry TraceEntry
	if err := json.Unmarshal([]byte(`[18446744073709551615,"nop"]`), &entry); err != nil || entry.PC != math.MaxUint64 {
		t.Fatalf("uint64 history precision: %+v/%v", entry, err)
	}
}

func TestCPUStateJSONRejectsMissingOrNullFlags(t *testing.T) {
	raw, err := json.Marshal(newCPU(t).Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "cf")
	missing, _ := json.Marshal(fields)
	var decoded CPUState
	rejected(t, json.Unmarshal(missing, &decoded), "non-null field cf")
	fields["cf"] = json.RawMessage(`null`)
	nullFlag, _ := json.Marshal(fields)
	rejected(t, json.Unmarshal(nullFlag, &decoded), "non-null field cf")
}

func TestDecodedConditionMnemonicAliases(t *testing.T) {
	for _, c := range []struct{ op, intel string }{
		{"SETNE", "setnz al"}, {"SETE", "setz al"}, {"SETBE", "setna al"},
		{"CMOVE", "cmovz eax, ebx"}, {"CMOVAE", "cmovnc eax, ebx"},
		{"JE", "jz 0x2000"}, {"JNE", "jnz 0x2000"}, {"JGE", "jnl 0x2000"},
	} {
		m := newCPU(t)
		m.code[0x2000] = synthetic("nop")
		row := synthetic(c.intel)
		row.Op = c.op
		if c.op[0] == 'J' {
			row.RelativeTarget = &RelativeTarget{0x2000}
		}
		m.PC = 0x1000
		m.code[m.PC] = row
		if err := m.Step(); err != nil {
			t.Fatalf("alias %s/%s rejected: %v", c.op, c.intel, err)
		}
	}
	for _, pair := range [][2]string{{"SETE", "SETNZ"}, {"JNE", "JZ"}, {"CMOVE", "CMOVNZ"}, {"JE", "SETZ"}, {"ADd", "SUB"}, {"JP", "JPE"}} {
		if equivalentOpcode(pair[0], pair[1]) {
			t.Fatalf("non-equivalent/unsupported alias accepted: %v", pair)
		}
	}
	for _, c := range []struct{ op, intel string }{
		{"SETNE", "setz al"}, {"JE", "jnz 0x2000"}, {"CMOVE", "cmovnz eax, ebx"},
	} {
		m := newCPU(t)
		m.PC = 0x1000
		m.code[m.PC] = Instruction{Length: 4, Op: c.op, Intel: c.intel}
		rejected(t, m.Step(), "opcode/text mismatch")
	}
	for _, family := range []string{"J", "CMOV", "SET"} {
		for _, aliases := range [][]string{{"E", "Z"}, {"NE", "NZ"}, {"B", "C", "NAE"}, {"AE", "NB", "NC"}, {"BE", "NA"}, {"A", "NBE"}, {"L", "NGE"}, {"GE", "NL"}, {"LE", "NG"}, {"G", "NLE"}} {
			for _, left := range aliases {
				for _, right := range aliases {
					if !equivalentOpcode(family+left, family+right) {
						t.Fatalf("closed alias rejected: %s/%s", family+left, family+right)
					}
				}
			}
		}
	}
	if equivalentOpcode("SETNE", strings.ToUpper("jNz")) {
		t.Fatal("cross-family alias accepted")
	}
	m := newCPU(t)
	m.PC = 0x1000
	m.Flags.ZF.Unknown = true
	m.code[m.PC] = Instruction{Length: 4, Op: "JNE", Intel: "jnz 0x2000", RelativeTarget: &RelativeTarget{0x2000}}
	rejected(t, m.Step(), "control-flow condition")
}

func TestIndirectCALLRejectsNon64BitOperandsBeforeFrame(t *testing.T) {
	m := newCPU(t)
	add(t, m.Memory, 0x3000, make([]byte, 0x100), true, true)
	set(t, m, "rsp", 0x3080, 0)
	set(t, m, "rax", m.ImageBase+0x2000, 0)
	m.code[0x2000] = synthetic("ret")
	for _, intel := range []string{"call eax", "call ax", "call al", "call dword ptr [0x3000]", "call word ptr [0x3000]"} {
		rejected(t, one(m, intel), "indirect CALL width")
		wantReg(t, m, "rsp", 0x3080, 0)
		if len(m.IndirectCalls) != 0 {
			t.Fatal("rejected narrow CALL recorded")
		}
	}
	if err := m.Memory.writeWord(0x3000, 64, Word{Value: m.ImageBase + 0x2000}); err != nil {
		t.Fatal(err)
	}
	step(t, m, "call [0x3000]")
	wantReg(t, m, "rsp", 0x3078, 0)
	if m.PC != 0x2000 {
		t.Fatal("inferred qword CALL target")
	}
}
