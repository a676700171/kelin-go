package sql80gocore

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const (
	confluentTestEntry   = uint64(0x100)
	confluentTestStop    = uint64(0xf00d)
	confluentTestStack   = uint64(0x8000)
	confluentTestScratch = uint64(0x9000)
	confluentTestROM     = uint64(0xa000)
)

func confluentTestInstruction(pc uint64, intel string, target uint64) Instruction {
	row := Instruction{RVA: pc, Length: 4, Op: strings.ToUpper(strings.Fields(intel)[0]), Intel: intel}
	if target != 0 {
		row.RelativeTarget = &RelativeTarget{RVA: target}
	}
	return row
}

func confluentTestScalar(value uint32) map[uint64]Instruction {
	return map[uint64]Instruction{
		0x100: confluentTestInstruction(0x100, fmt.Sprintf("mov eax, %#x", value), 0),
		0x104: confluentTestInstruction(0x104, "ret", 0),
	}
}

func confluentTestArms(op, mnemonic string, left, right uint32) map[uint64]Instruction {
	return map[uint64]Instruction{
		0x100: {RVA: 0x100, Length: 4, Op: op, Intel: mnemonic + " 0x110", RelativeTarget: &RelativeTarget{RVA: 0x110}},
		0x104: confluentTestInstruction(0x104, fmt.Sprintf("mov eax, %#x", left), 0),
		0x108: confluentTestInstruction(0x108, "ret", 0),
		0x110: confluentTestInstruction(0x110, fmt.Sprintf("mov eax, %#x", right), 0),
		0x114: confluentTestInstruction(0x114, "ret", 0),
	}
}

func confluentTestMachine(t *testing.T, code map[uint64]Instruction) (*Machine, []PrivateRegion) {
	t.Helper()
	memory := NewMemory()
	for _, s := range []struct {
		address uint64
		bytes   int
		write   bool
		known   bool
	}{{confluentTestStack, 256, true, false}, {confluentTestScratch, 16, true, false}, {confluentTestROM, 16, false, true}} {
		if err := memory.Add(s.address, bytes.Repeat([]byte{0xa5}, s.bytes), s.write, s.known); err != nil {
			t.Fatal(err)
		}
	}
	frame := make([]byte, 8)
	binary.LittleEndian.PutUint64(frame, confluentTestStop)
	if err := memory.Write(confluentTestStack+128, frame, true); err != nil {
		t.Fatal(err)
	}
	m, err := NewMachine(memory, code, 0, 0xa5a5a5a5a5a5a5a5)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetRegister("rsp", confluentTestStack+128, 0); err != nil {
		t.Fatal(err)
	}
	return m, []PrivateRegion{{Address: confluentTestStack, Bytes: 256}, {Address: confluentTestScratch, Bytes: 16}}
}

type confluentTestOriginal struct {
	State   CPUState
	Memory  []MemorySegment
	Steps   uint64
	Stop    uint64
	Visited map[uint64]uint64
	Loads   []UnknownLoad
	Calls   []IndirectCall
	Code    map[uint64]Instruction
}

func confluentTestSnapshot(m *Machine) confluentTestOriginal {
	s := confluentTestOriginal{
		State: m.Snapshot(), Memory: m.Memory.Snapshot(), Steps: m.Steps, Stop: m.stop,
		Visited: make(map[uint64]uint64), Code: make(map[uint64]Instruction),
		Loads: append([]UnknownLoad(nil), m.UnknownLoads...), Calls: append([]IndirectCall(nil), m.IndirectCalls...),
	}
	for pc, count := range m.Visited {
		s.Visited[pc] = count
	}
	for pc, row := range m.code {
		if row.RelativeTarget != nil {
			target := *row.RelativeTarget
			row.RelativeTarget = &target
		}
		s.Code[pc] = row
	}
	return s
}

func confluentTestRun(t *testing.T, m *Machine, private []PrivateRegion, limits ConfluenceLimits) (uint32, ConfluenceStats, error) {
	t.Helper()
	before := confluentTestSnapshot(m)
	value, stats, err := m.RunPrivateScalar(confluentTestEntry, confluentTestStop, private, limits)
	if !reflect.DeepEqual(before, confluentTestSnapshot(m)) {
		t.Fatal("scalar execution changed the original machine, memory, code or accounting")
	}
	return value, stats, err
}

func confluentTestError(t *testing.T, err error, stage, contains string) {
	t.Helper()
	var failure *ConfluenceError
	if err == nil || !errors.As(err, &failure) || failure.Stage != stage {
		t.Fatalf("got %v, want confluence stage %s", err, stage)
	}
	if contains != "" && !strings.Contains(err.Error(), contains) {
		t.Fatalf("got %v, want cause containing %q", err, contains)
	}
}

func TestRunPrivateScalarKnownReturn(t *testing.T) {
	m, private := confluentTestMachine(t, confluentTestScalar(7))
	value, stats, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 2, States: 1})
	if err != nil || value != 7 || stats != (ConfluenceStats{Steps: 2, States: 1, Leaves: 1}) {
		t.Fatalf("known scalar: %d %+v %v", value, stats, err)
	}
}

func TestRunPrivateScalarConditionalAliases(t *testing.T) {
	for _, row := range []struct {
		op, mnemonic string
		flags        []string
	}{
		{"JE", "jz", []string{"zf"}}, {"JNZ", "jne", []string{"zf"}},
		{"JC", "jb", []string{"cf"}}, {"JNAE", "jb", []string{"cf"}},
		{"JAE", "jnb", []string{"cf"}}, {"JNC", "jae", []string{"cf"}},
		{"JBE", "jna", []string{"cf", "zf"}}, {"JNBE", "ja", []string{"cf", "zf"}},
		{"JS", "js", []string{"sf"}}, {"JNS", "jns", []string{"sf"}},
		{"JO", "jo", []string{"of"}}, {"JNO", "jno", []string{"of"}},
		{"JNGE", "jl", []string{"sf", "of"}}, {"JGE", "jnl", []string{"sf", "of"}},
		{"JNG", "jle", []string{"zf", "sf", "of"}}, {"JNLE", "jg", []string{"zf", "sf", "of"}},
	} {
		t.Run(row.op, func(t *testing.T) {
			m, private := confluentTestMachine(t, confluentTestArms(row.op, row.mnemonic, 1, 1))
			for _, flag := range row.flags {
				switch flag {
				case "cf":
					m.Flags.CF.Unknown = true
				case "zf":
					m.Flags.ZF.Unknown = true
				case "sf":
					m.Flags.SF.Unknown = true
				case "of":
					m.Flags.OF.Unknown = true
				}
			}
			arms := uint64(1) << len(row.flags)
			value, stats, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 100, States: 32})
			if err != nil || value != 1 || stats.Forks != 1 || stats.Leaves != arms || stats.States != 1+arms || stats.Steps != 3*arms {
				t.Fatalf("alias %s: %d %+v %v", row.op, value, stats, err)
			}
		})
	}
}

func TestRunPrivateScalarKeepsUnrelatedUnknownFlags(t *testing.T) {
	code := map[uint64]Instruction{
		0x100: confluentTestInstruction(0x100, "jb 0x108", 0x108),
		0x104: confluentTestInstruction(0x104, "jmp 0x108", 0x108),
		0x108: confluentTestInstruction(0x108, "jle 0x120", 0x120),
		0x10c: confluentTestInstruction(0x10c, "mov eax, 1", 0),
		0x110: confluentTestInstruction(0x110, "ret", 0),
		0x120: confluentTestInstruction(0x120, "mov eax, 1", 0),
		0x124: confluentTestInstruction(0x124, "ret", 0),
	}
	m, private := confluentTestMachine(t, code)
	m.Flags = Flags{CF: Flag{Unknown: true}, ZF: Flag{Unknown: true}, SF: Flag{Unknown: true}, OF: Flag{Unknown: true}}
	value, stats, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 100, States: 32})
	if err != nil || value != 1 || stats.Forks != 3 || stats.States != 19 || stats.Leaves != 16 {
		t.Fatalf("unrelated flags were lost: %d %+v %v", value, stats, err)
	}
	_, stats, err = confluentTestRun(t, m, private, ConfluenceLimits{Steps: 100, States: 18})
	confluentTestError(t, err, "budget", "state budget")
	if stats.States > 18 {
		t.Fatalf("global state budget exceeded: %+v", stats)
	}
}

func TestRunPrivateScalarPreservesKnownRequiredFlag(t *testing.T) {
	m, private := confluentTestMachine(t, confluentTestArms("JBE", "jbe", 0, 1))
	m.Flags.CF = Flag{Value: true}
	m.Flags.ZF = Flag{Unknown: true}
	value, stats, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 3})
	if err != nil || value != 1 || stats.States != 3 || stats.Leaves != 2 {
		t.Fatalf("a known required flag was overwritten: %d %+v %v", value, stats, err)
	}
}

func TestRunPrivateScalarUnknownComparisonDoesNotInitializeData(t *testing.T) {
	code := map[uint64]Instruction{
		0x100: confluentTestInstruction(0x100, "cmp dword ptr [0x9000], 0", 0),
		0x104: confluentTestInstruction(0x104, "jbe 0x114", 0x114),
		0x108: confluentTestInstruction(0x108, "mov eax, 1", 0),
		0x10c: confluentTestInstruction(0x10c, "ret", 0),
		0x114: confluentTestInstruction(0x114, "mov eax, 1", 0),
		0x118: confluentTestInstruction(0x118, "ret", 0),
	}
	m, private := confluentTestMachine(t, code)
	value, stats, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 5})
	if err != nil || value != 1 || stats != (ConfluenceStats{Steps: 13, States: 5, Forks: 1, Leaves: 4}) {
		t.Fatalf("unknown comparison: %d %+v %v", value, stats, err)
	}
	unknown := confluentTestArms("JB", "jb", 1, 1)
	unknown[0x104] = confluentTestInstruction(0x104, "mov eax, dword ptr [0x9000]", 0)
	m, private = confluentTestMachine(t, unknown)
	m.Flags.CF.Unknown = true
	_, _, err = confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 3})
	confluentTestError(t, err, "result", "scalar is unknown")
}

func TestRunPrivateScalarDisagreeingLeaves(t *testing.T) {
	m, private := confluentTestMachine(t, confluentTestArms("JB", "jb", 1, 2))
	m.Flags.CF.Unknown = true
	_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 3})
	confluentTestError(t, err, "result", "disagree")
}

func TestRunPrivateScalarOneFailedLeafIsNotSuccess(t *testing.T) {
	for _, failPC := range []uint64{0x104, 0x110} {
		t.Run(fmt.Sprintf("arm_%x", failPC), func(t *testing.T) {
			code := confluentTestArms("JB", "jb", 1, 1)
			code[failPC] = confluentTestInstruction(failPC, "mov eax, dword ptr [0xb000]", 0)
			m, private := confluentTestMachine(t, code)
			m.Flags.CF.Unknown = true
			_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 3})
			confluentTestError(t, err, "execution", "unmapped")
		})
	}
	code := confluentTestArms("JB", "jb", 1, 1)
	code[0x100] = confluentTestInstruction(0x100, "jb 0xb000", 0xb000)
	m, private := confluentTestMachine(t, code)
	m.Flags.CF.Unknown = true
	_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 3})
	confluentTestError(t, err, "execution", "mapped")
}

func TestRunPrivateScalarPrivateDeclarations(t *testing.T) {
	for _, row := range []struct {
		name    string
		private []PrivateRegion
	}{
		{"missing_all", nil},
		{"missing_scratch", []PrivateRegion{{confluentTestStack, 256}}},
		{"duplicate", []PrivateRegion{{confluentTestStack, 256}, {confluentTestScratch, 16}, {confluentTestScratch, 16}}},
		{"short", []PrivateRegion{{confluentTestStack, 255}, {confluentTestScratch, 16}}},
		{"long", []PrivateRegion{{confluentTestStack, 257}, {confluentTestScratch, 16}}},
		{"subrange", []PrivateRegion{{confluentTestStack + 128, 128}, {confluentTestScratch, 16}}},
		{"readonly", []PrivateRegion{{confluentTestStack, 256}, {confluentTestScratch, 16}, {confluentTestROM, 16}}},
		{"absent", []PrivateRegion{{confluentTestStack, 256}, {confluentTestScratch, 16}, {0xb000, 16}}},
		{"zero_extent", []PrivateRegion{{confluentTestStack, 256}, {confluentTestScratch, 0}}},
		{"overflow", []PrivateRegion{{confluentTestStack, 256}, {confluentTestScratch, 16}, {^uint64(0), 1}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			m, _ := confluentTestMachine(t, confluentTestScalar(1))
			_, _, err := confluentTestRun(t, m, row.private, ConfluenceLimits{Steps: 20, States: 3})
			confluentTestError(t, err, "private", "")
		})
	}
}

func TestRunPrivateScalarReadonlyWritesRejected(t *testing.T) {
	code := map[uint64]Instruction{
		0x100: confluentTestInstruction(0x100, "mov byte ptr [0xa000], 1", 0),
		0x104: confluentTestInstruction(0x104, "mov eax, 1", 0),
		0x108: confluentTestInstruction(0x108, "ret", 0),
	}
	m, private := confluentTestMachine(t, code)
	_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 1})
	confluentTestError(t, err, "execution", "read-only")
}

func TestRunPrivateScalarUnknownAddressesAndReturns(t *testing.T) {
	t.Run("address", func(t *testing.T) {
		code := confluentTestScalar(1)
		code[0x100] = confluentTestInstruction(0x100, "mov eax, dword ptr [r10]", 0)
		m, private := confluentTestMachine(t, code)
		if err := m.SetRegister("r10", confluentTestScratch, 1); err != nil {
			t.Fatal(err)
		}
		_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 1})
		confluentTestError(t, err, "execution", "unknown")
	})
	t.Run("return_address", func(t *testing.T) {
		code := map[uint64]Instruction{
			0x100: confluentTestInstruction(0x100, "mov qword ptr [rsp], rcx", 0),
			0x104: confluentTestInstruction(0x104, "mov eax, 1", 0),
			0x108: confluentTestInstruction(0x108, "ret", 0),
		}
		m, private := confluentTestMachine(t, code)
		if err := m.SetRegister("rcx", confluentTestStop, ^uint64(0)); err != nil {
			t.Fatal(err)
		}
		_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 1})
		confluentTestError(t, err, "execution", "unknown")
	})
	t.Run("scalar", func(t *testing.T) {
		code := confluentTestScalar(1)
		code[0x100] = confluentTestInstruction(0x100, "mov eax, dword ptr [0x9000]", 0)
		m, private := confluentTestMachine(t, code)
		_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{Steps: 20, States: 1})
		confluentTestError(t, err, "result", "scalar is unknown")
	})
}

func TestRunPrivateScalarGlobalBudgets(t *testing.T) {
	for _, row := range []struct {
		name  string
		limit ConfluenceLimits
	}{
		{"zero_steps", ConfluenceLimits{0, 1}}, {"zero_states", ConfluenceLimits{2, 0}},
		{"excess_steps", ConfluenceLimits{10000001, 1}}, {"excess_states", ConfluenceLimits{2, 1025}},
	} {
		t.Run(row.name, func(t *testing.T) {
			m, private := confluentTestMachine(t, confluentTestScalar(1))
			_, _, err := confluentTestRun(t, m, private, row.limit)
			confluentTestError(t, err, "budget", "")
		})
	}
	for _, row := range []struct {
		name   string
		limits ConfluenceLimits
		cause  string
	}{
		{"sum_not_per_arm", ConfluenceLimits{5, 3}, "instruction budget"},
		{"total_states", ConfluenceLimits{20, 2}, "state budget"},
	} {
		t.Run(row.name, func(t *testing.T) {
			m, private := confluentTestMachine(t, confluentTestArms("JB", "jb", 1, 1))
			m.Flags.CF.Unknown = true
			_, stats, err := confluentTestRun(t, m, private, row.limits)
			confluentTestError(t, err, "budget", row.cause)
			if stats.Steps > row.limits.Steps || stats.States > row.limits.States {
				t.Fatalf("budget exceeded: %+v", stats)
			}
		})
	}
	m, private := confluentTestMachine(t, confluentTestArms("JB", "jb", 1, 1))
	m.Flags.CF.Unknown = true
	value, stats, err := confluentTestRun(t, m, private, ConfluenceLimits{6, 3})
	if err != nil || value != 1 || stats != (ConfluenceStats{Steps: 6, States: 3, Forks: 1, Leaves: 2}) {
		t.Fatalf("exact global budget: %d %+v %v", value, stats, err)
	}
	loop := map[uint64]Instruction{0x100: confluentTestInstruction(0x100, "jmp 0x100", 0x100)}
	m, private = confluentTestMachine(t, loop)
	_, stats, err = confluentTestRun(t, m, private, ConfluenceLimits{4, 1})
	confluentTestError(t, err, "budget", "instruction budget")
	if stats.Steps != 4 || stats.Leaves != 0 {
		t.Fatalf("nonterminating path: %+v", stats)
	}
}

func TestRunPrivateScalarEntryAndTerminalABI(t *testing.T) {
	for _, name := range []string{"rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"} {
		t.Run(name, func(t *testing.T) {
			code := map[uint64]Instruction{
				0x100: confluentTestInstruction(0x100, "mov "+name+", 0", 0),
				0x104: confluentTestInstruction(0x104, "mov eax, 1", 0),
				0x108: confluentTestInstruction(0x108, "ret", 0),
			}
			m, private := confluentTestMachine(t, code)
			_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{20, 1})
			confluentTestError(t, err, "ABI", "nonvolatile")
		})
	}
	t.Run("nonvolatile_unknown_mask", func(t *testing.T) {
		code := map[uint64]Instruction{
			0x100: confluentTestInstruction(0x100, "mov rbx, qword ptr [0x9000]", 0),
			0x104: confluentTestInstruction(0x104, "mov eax, 1", 0),
			0x108: confluentTestInstruction(0x108, "ret", 0),
		}
		m, private := confluentTestMachine(t, code)
		_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{20, 1})
		confluentTestError(t, err, "ABI", "nonvolatile")
	})
	t.Run("terminal_rsp", func(t *testing.T) {
		code := map[uint64]Instruction{
			0x100: confluentTestInstruction(0x100, "add rsp, 8", 0),
			0x104: confluentTestInstruction(0x104, "mov eax, 1", 0),
			0x108: confluentTestInstruction(0x108, "ret", 0),
		}
		m, private := confluentTestMachine(t, code)
		frame := make([]byte, 8)
		binary.LittleEndian.PutUint64(frame, confluentTestStop)
		if err := m.Memory.Write(confluentTestStack+136, frame, true); err != nil {
			t.Fatal(err)
		}
		_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{20, 1})
		confluentTestError(t, err, "ABI", "RSP")
	})
	for _, row := range []struct {
		name   string
		mutate func(*Machine)
	}{
		{"entry_rsp_unknown", func(m *Machine) { m.setreg("rsp", Word{Value: confluentTestStack + 128, Unknown: 1}) }},
		{"entry_rsp_overflow", func(m *Machine) { m.setreg("rsp", Word{Value: ^uint64(0) - 3}) }},
		{"entry_df_set", func(m *Machine) { m.Flags.DF = Flag{Value: true} }},
		{"entry_df_unknown", func(m *Machine) { m.Flags.DF = Flag{Unknown: true} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			m, private := confluentTestMachine(t, confluentTestScalar(1))
			row.mutate(m)
			_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{20, 1})
			confluentTestError(t, err, "ABI", "")
		})
	}
	for _, known := range []bool{false, true} {
		t.Run(fmt.Sprintf("entry_frame_known_%t", known), func(t *testing.T) {
			m, private := confluentTestMachine(t, confluentTestScalar(1))
			frame := make([]byte, 8)
			binary.LittleEndian.PutUint64(frame, confluentTestStop+1)
			if err := m.Memory.Write(confluentTestStack+128, frame, known); err != nil {
				t.Fatal(err)
			}
			_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{20, 1})
			confluentTestError(t, err, "ABI", "entry frame")
		})
	}
}

func TestRunPrivateScalarUnknownEntryNonvolatileCannotProvePreservation(t *testing.T) {
	code := map[uint64]Instruction{
		0x100: confluentTestInstruction(0x100, "mov rbx, qword ptr [0x9000]", 0),
		0x104: confluentTestInstruction(0x104, "mov eax, 1", 0),
		0x108: confluentTestInstruction(0x108, "ret", 0),
	}
	m, private := confluentTestMachine(t, code)
	if err := m.SetRegister("rbx", 0xa5a5a5a5a5a5a5a5, ^uint64(0)); err != nil {
		t.Fatal(err)
	}
	// Equal diagnostic bits/masks from independent unknowns are not ABI identity.
	_, _, err := confluentTestRun(t, m, private, ConfluenceLimits{20, 1})
	confluentTestError(t, err, "ABI", "nonvolatile")
}

func TestRunPrivateScalarCloneIsolation(t *testing.T) {
	code := map[uint64]Instruction{
		0x100: confluentTestInstruction(0x100, "jb 0x110", 0x110),
		0x104: confluentTestInstruction(0x104, "mov eax, dword ptr [0x9000]", 0),
		0x108: confluentTestInstruction(0x108, "ret", 0),
		0x110: confluentTestInstruction(0x110, "mov dword ptr [0x9000], 1", 0),
		0x114: confluentTestInstruction(0x114, "mov eax, 0", 0),
		0x118: confluentTestInstruction(0x118, "ret", 0),
	}
	m, private := confluentTestMachine(t, code)
	if err := m.Memory.Write(confluentTestScratch, make([]byte, 4), true); err != nil {
		t.Fatal(err)
	}
	m.Flags.CF.Unknown = true
	m.PC, m.NextPC, m.stop, m.Steps = 0xdead, 0xbeef, 0xcafe, 73
	m.History = []TraceEntry{{PC: 0xdead, Intel: "old provenance"}}
	m.Visited[0xdead] = 11
	m.UnknownLoads = []UnknownLoad{{PC: 0xdead, Address: 0xcafe, Bytes: 4}}
	m.IndirectCalls = []IndirectCall{{Source: 0xdead, Target: 0xbeef}}
	m.SCASIterations = 7
	value, stats, err := confluentTestRun(t, m, private, ConfluenceLimits{20, 3})
	if err != nil || value != 0 || stats.Leaves != 2 || stats.Steps != 7 {
		t.Fatalf("sibling/private state leaked or old accounting replayed: %d %+v %v", value, stats, err)
	}
}

func TestRunPrivateScalarInvalidMachineAndEntry(t *testing.T) {
	var nilMachine *Machine
	_, _, err := nilMachine.RunPrivateScalar(0x100, confluentTestStop, nil, ConfluenceLimits{2, 1})
	confluentTestError(t, err, "input", "")
	_, _, err = (&Machine{}).RunPrivateScalar(0x100, confluentTestStop, nil, ConfluenceLimits{2, 1})
	confluentTestError(t, err, "input", "")
	m, private := confluentTestMachine(t, confluentTestScalar(1))
	delete(m.code, 0x100)
	_, _, err = confluentTestRun(t, m, private, ConfluenceLimits{20, 1})
	confluentTestError(t, err, "entry", "mapped")
	code := confluentTestScalar(1)
	code[0x100] = confluentTestInstruction(0x100, "jp 0x110", 0x110)
	code[0x110] = confluentTestInstruction(0x110, "mov eax, 1", 0)
	code[0x114] = confluentTestInstruction(0x114, "ret", 0)
	m, private = confluentTestMachine(t, code)
	_, _, err = confluentTestRun(t, m, private, ConfluenceLimits{20, 3})
	confluentTestError(t, err, "execution", "unsupported condition")
}
