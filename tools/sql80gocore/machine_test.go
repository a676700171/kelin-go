package sql80gocore

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func newCPU(t *testing.T) *Machine {
	t.Helper()
	m, err := NewMachine(NewMemory(), nil, 0x1000000, 0)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func set(t *testing.T, m *Machine, name string, value, unknown uint64) {
	t.Helper()
	if err := m.SetRegister(name, value, unknown); err != nil {
		t.Fatal(err)
	}
}

func wantReg(t *testing.T, m *Machine, name string, value, unknown uint64) {
	t.Helper()
	w, err := m.Register(name)
	if err != nil || w != (Word{value, unknown}) {
		t.Fatalf("%s: got %+v/%v, want %#x/%#x", name, w, err, value, unknown)
	}
}

func synthetic(intel string) Instruction {
	op := strings.ToUpper(strings.Fields(intel)[0])
	if strings.HasPrefix(intel, "repne scasw") {
		op = "SCASW"
	}
	return Instruction{Length: 4, Op: op, Intel: intel}
}

func one(m *Machine, intel string) error {
	m.PC = 0x1000
	m.code[m.PC] = synthetic(intel)
	return m.Step()
}

func step(t *testing.T, m *Machine, intel string) {
	t.Helper()
	if err := one(m, intel); err != nil {
		t.Fatalf("%s: %v", intel, err)
	}
}

func rejected(t *testing.T, err error, contains string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), contains) {
		t.Fatalf("got %v; want error containing %q", err, contains)
	}
}

func add(t *testing.T, m *Memory, address uint64, data []byte, writable, known bool) {
	t.Helper()
	if err := m.Add(address, data, writable, known); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryOwnershipAndProtection(t *testing.T) {
	m := NewMemory()
	input := []byte{1, 2, 3, 4}
	add(t, m, 0x100, input, false, true)
	input[0] = 9
	got, err := m.Read(0x100, 4, false)
	if err != nil || got[0] != 1 {
		t.Fatalf("memory did not own source: %v/%v", got, err)
	}
	got[0] = 9
	got, _ = m.Read(0x100, 4, false)
	if got[0] != 1 {
		t.Fatal("Read leaked mutable backing storage")
	}
	rejected(t, m.Add(0x102, []byte{0}, true, true), "overlapping")
	rejected(t, m.Write(0x100, []byte{0}, true), "read-only")
	_, err = m.Read(0x103, 2, true)
	rejected(t, err, "unmapped")
	_, err = m.Read(0x100, 0, true)
	rejected(t, err, "positive width")
	rejected(t, m.Add(math.MaxUint64, []byte{1}, true, true), "invalid memory segment")
	add(t, m, 0x200, []byte{0xa5, 0xb6, 0xc7}, true, false)
	_, err = m.Read(0x200, 3, false)
	rejected(t, err, "uninitialized")
	got, err = m.Read(0x200, 3, true)
	if err != nil || got[0] != 0xa5 {
		t.Fatal("unknown data was replaced")
	}
	rejected(t, m.WriteKnown(0x200, []byte{0}, nil), "length mismatch")
	if err = m.WriteKnown(0x200, []byte{7, 8, 9}, []bool{true, false, true}); err != nil {
		t.Fatal(err)
	}
	_, err = m.Read(0x201, 1, false)
	rejected(t, err, "uninitialized")
	if _, err = m.Read(0x202, 1, false); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterAliasesAndMasks(t *testing.T) {
	m := newCPU(t)
	for i, root := range rootNames {
		set(t, m, root, 0x1122334455667788, 0xffff00ffff00ffff)
		wantReg(t, m, root, 0x1122334455667788, 0xffff00ffff00ffff)
		if i >= 8 {
			set(t, m, root+"d", 0xdeadbeef, 0xff00ff00)
			wantReg(t, m, root, 0xdeadbeef, 0xff00ff00)
			set(t, m, root+"w", 0x1234, 0x00ff)
			wantReg(t, m, root, 0xdead1234, 0xff0000ff)
			set(t, m, root+"b", 0x56, 0)
			wantReg(t, m, root, 0xdead1256, 0xff000000)
		}
	}
	set(t, m, "rax", 0x1122334455667788, 0x123456789abcdef0)
	set(t, m, "ah", 0xfe, 0x81)
	wantReg(t, m, "rax", 0x112233445566fe88, 0x123456789abc81f0)
	set(t, m, "al", 0x31, 0)
	wantReg(t, m, "rax", 0x112233445566fe31, 0x123456789abc8100)
	set(t, m, "eax", 0x12345678, 0x00ff0000)
	wantReg(t, m, "rax", 0x12345678, 0x00ff0000)
	snapshot := m.RegisterSnapshot()
	snapshot["rax"] = Word{}
	wantReg(t, m, "rax", 0x12345678, 0x00ff0000)
	rejected(t, m.SetRegister("rip", 0, 0), "unsupported register")
	_, err := m.Register("xmm0")
	rejected(t, err, "unsupported register")
}

func TestByteKnownMOVRoundtrip(t *testing.T) {
	m := newCPU(t)
	add(t, m.Memory, 0x2000, []byte{0, 1, 2, 3, 4, 5, 6, 7}, true, false)
	known := []bool{true, true, false, true, false, false, true, false}
	if err := m.Memory.WriteKnown(0x2000, []byte{0, 1, 2, 3, 4, 5, 6, 7}, known); err != nil {
		t.Fatal(err)
	}
	add(t, m.Memory, 0x3000, make([]byte, 8), true, false)
	set(t, m, "rcx", 0x2000, 0)
	set(t, m, "rdx", 0x3000, 0)
	m.Flags = Flags{CF: Flag{true, false}, ZF: Flag{false, true}, OF: Flag{true, true}}
	flags := m.Flags
	step(t, m, "mov r11, qword ptr [rcx]")
	wantReg(t, m, "r11", 0x0706050403020100, 0xff00ffff00ff0000)
	step(t, m, "mov qword ptr [rdx], r11")
	got, _ := m.Memory.Known(0x3000, 8)
	for i := range known {
		if got[i] != known[i] {
			t.Fatalf("known byte %d changed", i)
		}
	}
	if m.Flags != flags {
		t.Fatal("MOV changed flags")
	}
	if len(m.UnknownLoads) != 1 || m.UnknownLoads[0].Address != 0x2000 || m.UnknownLoads[0].Bytes != 8 {
		t.Fatalf("missing unknown read: %+v", m.UnknownLoads)
	}
	set(t, m, "rax", math.MaxUint64, math.MaxUint64)
	step(t, m, "mov eax, dword ptr [rcx]")
	wantReg(t, m, "rax", 0x03020100, 0x00ff0000)
	step(t, m, "mov ah, 0x45")
	wantReg(t, m, "rax", 0x03024500, 0x00ff0000)
	step(t, m, "mov rax, -0x1")
	wantReg(t, m, "rax", math.MaxUint64, 0)
	rejected(t, one(m, "mov qword ptr [rdx], qword ptr [rcx]"), "form")
	rejected(t, one(m, "mov eax, rbx"), "width mismatch")
	rejected(t, one(m, "mov [rdx], 1"), "width was not established")
}

func TestExtensionsAndEffectiveAddress(t *testing.T) {
	m := newCPU(t)
	set(t, m, "rax", 0xfedcba98, 0x80000001)
	step(t, m, "movsxd rbx, eax")
	wantReg(t, m, "rbx", 0xfffffffffedcba98, 0xffffffff80000001)
	set(t, m, "rax", 0xff00, 0x80ff)
	step(t, m, "movzx ecx, ah")
	wantReg(t, m, "rcx", 0xff, 0x80)
	set(t, m, "eax", 0x80000000, 1)
	step(t, m, "cdq")
	wantReg(t, m, "rdx", 0xffffffff, 0)
	set(t, m, "eax", 0, 0x80000000)
	step(t, m, "cdq")
	wantReg(t, m, "rdx", 0, 0xffffffff)
	set(t, m, "rax", 0x2000, 0)
	set(t, m, "rcx", 7, 0)
	step(t, m, "lea rdx, [rax + rcx*4 - 0x10]")
	wantReg(t, m, "rdx", 0x200c, 0)
	step(t, m, "lea r8, [rip + 0x20]")
	wantReg(t, m, "r8", m.ImageBase+0x1004+0x20, 0)
	set(t, m, "rcx", 7, 1)
	rejected(t, one(m, "lea rdx, [rax + rcx*4]"), "effective address")
	_, err := m.EffectiveAddress("rax++4")
	rejected(t, err, "invalid effective address")
	_, err = m.EffectiveAddress("rax*nope")
	rejected(t, err, "factor")
	_, err = m.EffectiveAddress("rax-")
	rejected(t, err, "invalid effective address")
}

func TestArithmeticSignedOverflowAndCarry(t *testing.T) {
	cases := []struct {
		intel          string
		left, right    uint64
		carry          bool
		value          uint64
		cf, zf, sf, of bool
	}{
		{"add al, bl", 0x7f, 1, false, 0x80, false, false, true, true},
		{"add al, bl", 0xff, 1, false, 0, true, true, false, false},
		{"sub al, bl", 0x80, 1, false, 0x7f, false, false, false, true},
		{"sub al, bl", 0, 1, false, 0xff, true, false, true, false},
		{"sbb al, bl", 0, 0, true, 0xff, true, false, true, false},
		{"sbb al, bl", 0x80, 0x7f, true, 0, false, true, false, true},
		{"add rax, rbx", math.MaxUint64, 1, false, 0, true, true, false, false},
		{"add rax, rbx", math.MaxInt64, 1, false, 1 << 63, false, false, true, true},
		{"sub rax, rbx", 1 << 63, 1, false, math.MaxInt64, false, false, false, true},
		{"sbb rax, rbx", math.MaxUint64, math.MaxUint64, true, math.MaxUint64, true, false, true, false},
	}
	for _, c := range cases {
		t.Run(c.intel+"/"+string(rune(c.left&255)), func(t *testing.T) {
			m := newCPU(t)
			set(t, m, "rax", c.left, 0)
			set(t, m, "rbx", c.right, 0)
			m.Flags.CF.Value = c.carry
			step(t, m, c.intel)
			dst := strings.Split(strings.Split(c.intel, " ")[1], ",")[0]
			wantReg(t, m, dst, c.value, 0)
			if m.Flags.CF != (Flag{c.cf, false}) || m.Flags.ZF != (Flag{c.zf, false}) || m.Flags.SF != (Flag{c.sf, false}) || m.Flags.OF != (Flag{c.of, false}) {
				t.Fatalf("flags: %+v", m.Flags)
			}
		})
	}
}

func TestUnknownArithmeticAndActualReads(t *testing.T) {
	m := newCPU(t)
	set(t, m, "eax", 0xa5a5a5a5, 1)
	step(t, m, "xor eax, eax")
	wantReg(t, m, "rax", 0, 0)
	if m.Flags.CF.Unknown || m.Flags.OF.Unknown || m.Flags.ZF.Unknown {
		t.Fatal("same-register XOR stayed unknown")
	}
	set(t, m, "eax", 0xa5, 1)
	step(t, m, "sub eax, eax")
	wantReg(t, m, "rax", 0, 0)
	set(t, m, "eax", 0xa5, 1)
	step(t, m, "cmp eax, eax")
	if !m.Flags.ZF.Value || m.Flags.ZF.Unknown {
		t.Fatal("same-register CMP")
	}
	add(t, m.Memory, 0x4000, []byte{0xa5, 0xa5, 0xa5, 0xa5}, true, false)
	set(t, m, "rcx", 0x4000, 0)
	step(t, m, "and dword ptr [rcx], 0")
	if len(m.UnknownLoads) != 1 {
		t.Fatal("annihilator discarded actual unknown read")
	}
	bytes, err := m.Memory.Read(0x4000, 4, false)
	if err != nil || bytes[0] != 0 {
		t.Fatal("AND-zero did not establish memory")
	}
	set(t, m, "eax", 0, 0)
	set(t, m, "ebx", 0xa5, 1)
	step(t, m, "test eax, ebx")
	if m.Flags.ZF.Unknown || !m.Flags.ZF.Value {
		t.Fatal("known-zero left annihilator")
	}
	set(t, m, "eax", 0x5a, 1)
	step(t, m, "or eax, 1")
	wantReg(t, m, "eax", 0x5b, 0xffffffff)
	if m.Flags.CF.Unknown || m.Flags.OF.Unknown || !m.Flags.SF.Unknown || !m.Flags.ZF.Unknown {
		t.Fatal("logical flags propagation")
	}
	set(t, m, "eax", 4, 0)
	m.Flags.CF = Flag{true, true}
	step(t, m, "sbb eax, 1")
	wantReg(t, m, "eax", 2, 0xffffffff)
	if !m.Flags.CF.Unknown || !m.Flags.OF.Unknown {
		t.Fatal("SBB discarded unknown CF")
	}
	rejected(t, one(m, "test dword ptr [0x9999], 0"), "unmapped")
}

func TestConditionsExhaustive(t *testing.T) {
	for state := 0; state < 16; state++ {
		m := newCPU(t)
		cf, zf, sf, of := state&1 != 0, state&2 != 0, state&4 != 0, state&8 != 0
		m.Flags = Flags{CF: Flag{Value: cf}, ZF: Flag{Value: zf}, SF: Flag{Value: sf}, OF: Flag{Value: of}}
		wants := map[string]bool{"E": zf, "NE": !zf, "B": cf, "AE": !cf, "BE": cf || zf, "A": !cf && !zf, "S": sf, "NS": !sf, "L": sf != of, "GE": sf == of, "LE": zf || sf != of, "G": !zf && sf == of, "O": of, "NO": !of}
		for name, want := range wants {
			got, err := m.Condition(name)
			if err != nil || got != want {
				t.Fatalf("condition %s/state %d: %v/%v", name, state, got, err)
			}
		}
	}
	m := newCPU(t)
	m.Flags.CF.Unknown = true
	if _, err := m.Condition("E"); err != nil {
		t.Fatal("unrelated flag tainted equality")
	}
	_, err := m.Condition("BE")
	rejected(t, err, "unknown input")
	m.Flags.ZF = Flag{true, true}
	_, err = m.Condition("A")
	rejected(t, err, "unknown input")
	_, err = m.Condition("P")
	rejected(t, err, "unsupported condition")
}

func TestSETAndCMOV(t *testing.T) {
	m := newCPU(t)
	set(t, m, "rax", 0x1122334455667788, 0xff00)
	m.Flags.ZF = Flag{true, false}
	flags := m.Flags
	step(t, m, "setne al")
	wantReg(t, m, "rax", 0x1122334455667700, 0xff00)
	if m.Flags != flags {
		t.Fatal("SET changed flags")
	}
	m.Flags.ZF = Flag{false, true}
	step(t, m, "setne ah")
	wantReg(t, m, "rax", 0x1122334455660100, 0xff00)
	set(t, m, "rax", 99, 0)
	set(t, m, "rbx", 42, 0xff00)
	m.Flags.ZF = Flag{true, false}
	step(t, m, "cmove rax, rbx")
	wantReg(t, m, "rax", 42, 0xff00)
	m.Flags.ZF = Flag{false, false}
	step(t, m, "cmove rax, rbx")
	wantReg(t, m, "rax", 42, 0xff00)
	m.Flags.ZF.Unknown = true
	rejected(t, one(m, "cmove rax, rbx"), "unknown input")
	m.Flags.ZF = Flag{}
	rejected(t, one(m, "cmove rax, qword ptr [0x9999]"), "unmapped")
	rejected(t, one(m, "setne byte ptr [0x9999]"), "unsupported SET")
}

func TestShiftAndRotateFlags(t *testing.T) {
	m := newCPU(t)
	set(t, m, "eax", 0x80000000, 0)
	step(t, m, "shr eax, 1")
	wantReg(t, m, "rax", 0x40000000, 0)
	if !m.Flags.OF.Value || m.Flags.OF.Unknown || m.Flags.CF.Value {
		t.Fatal("SHR flags")
	}
	set(t, m, "eax", 0x80000000, 0)
	step(t, m, "sar eax, 1")
	wantReg(t, m, "eax", 0xc0000000, 0)
	if m.Flags.OF.Value || m.Flags.OF.Unknown {
		t.Fatal("SAR OF")
	}
	set(t, m, "al", 0x80, 0)
	step(t, m, "shl al, 1")
	wantReg(t, m, "al", 0, 0)
	if !m.Flags.CF.Value || !m.Flags.OF.Value {
		t.Fatal("SHL flags")
	}
	set(t, m, "eax", 1, 0)
	m.Flags = Flags{OF: Flag{true, true}, ZF: Flag{false, true}}
	flags := m.Flags
	step(t, m, "shl eax, 32")
	wantReg(t, m, "eax", 1, 0)
	if m.Flags != flags {
		t.Fatal("zero masked shift changed flags")
	}
	set(t, m, "al", 0x80, 0)
	step(t, m, "sar al, 15")
	wantReg(t, m, "al", 0xff, 0)
	if !m.Flags.CF.Value || m.Flags.CF.Unknown || !m.Flags.OF.Unknown {
		t.Fatal("wide SAR flags")
	}
	set(t, m, "al", 1, 0)
	step(t, m, "shl al, 8")
	if !m.Flags.CF.Unknown {
		t.Fatal("undefined SHL carry claimed known")
	}
	set(t, m, "eax", 2, 1)
	step(t, m, "shr eax, 1")
	wantReg(t, m, "eax", 1, 0xffffffff)
	rejected(t, one(m, "shl eax, dl"), "unsupported shift form")
	set(t, m, "cl", 1, 1)
	rejected(t, one(m, "shl eax, cl"), "shift count")
	set(t, m, "al", 0x81, 0)
	m.Flags = Flags{ZF: Flag{true, true}, SF: Flag{true, false}}
	step(t, m, "rol al, 1")
	wantReg(t, m, "al", 3, 0)
	if !m.Flags.CF.Value || !m.Flags.OF.Value || !m.Flags.ZF.Unknown || !m.Flags.SF.Value {
		t.Fatal("ROL flags")
	}
	set(t, m, "al", 0x81, 0)
	step(t, m, "rol al, 8")
	wantReg(t, m, "al", 0x81, 0)
	if !m.Flags.OF.Unknown || !m.Flags.CF.Value {
		t.Fatal("ROL full rotation")
	}
	set(t, m, "rax", 1, 1)
	rejected(t, one(m, "rol rax, 1"), "ROL value")
}

func TestNOTIncDecAndBitOperations(t *testing.T) {
	m := newCPU(t)
	set(t, m, "eax", 0, 0xff)
	m.Flags = Flags{CF: Flag{true, true}, ZF: Flag{false, true}}
	flags := m.Flags
	step(t, m, "not eax")
	wantReg(t, m, "eax", 0xffffffff, 0xff)
	if m.Flags != flags {
		t.Fatal("NOT flags")
	}
	set(t, m, "eax", math.MaxInt32, 0)
	step(t, m, "inc eax")
	wantReg(t, m, "eax", 0x80000000, 0)
	if m.Flags.CF != (Flag{true, true}) || !m.Flags.OF.Value {
		t.Fatal("INC failed to preserve CF")
	}
	step(t, m, "dec eax")
	wantReg(t, m, "eax", math.MaxInt32, 0)
	if m.Flags.CF != (Flag{true, true}) || !m.Flags.OF.Value {
		t.Fatal("DEC flags")
	}
	set(t, m, "eax", 0x10, 0)
	step(t, m, "bt eax, 4")
	if !m.Flags.CF.Value || m.Flags.CF.Unknown {
		t.Fatal("BT carry")
	}
	step(t, m, "btr eax, 4")
	wantReg(t, m, "eax", 0, 0)
	if !m.Flags.CF.Value {
		t.Fatal("BTR old bit")
	}
	step(t, m, "bts eax, 36")
	wantReg(t, m, "eax", 0x10, 0)
	if m.Flags.CF.Value {
		t.Fatal("BTS old bit")
	}
	set(t, m, "rcx", 0, 1)
	rejected(t, one(m, "bts eax, rcx"), "bit index")
	add(t, m.Memory, 0x2000, make([]byte, 4), true, true)
	rejected(t, one(m, "bts dword ptr [0x2000], 32"), "cross-word")
}

func TestIMULSignedWidthsAndUnknownFlags(t *testing.T) {
	cases := []struct {
		width               int
		left, right, result uint64
		overflow            bool
	}{
		{32, 0xffffffff, 2, 0xfffffffe, false},
		{32, math.MaxInt32, 2, 0xfffffffe, true},
		{32, 0x80000000, 0xffffffff, 0x80000000, true},
		{64, math.MaxUint64, 2, math.MaxUint64 - 1, false},
		{64, math.MaxInt64, 2, math.MaxUint64 - 1, true},
		{64, 1 << 63, math.MaxUint64, 1 << 63, true},
		{64, 1 << 63, 1, 1 << 63, false},
		{64, 1 << 63, 0, 0, false},
	}
	for _, c := range cases {
		m := newCPU(t)
		set(t, m, "rax", c.left, 0)
		set(t, m, "rbx", c.right, 0)
		intel, dst := "imul rax, rbx", "rax"
		if c.width == 32 {
			intel, dst = "imul eax, ebx", "eax"
		}
		step(t, m, intel)
		wantReg(t, m, dst, c.result, 0)
		if m.Flags.CF != (Flag{c.overflow, false}) || m.Flags.OF != (Flag{c.overflow, false}) || !m.Flags.ZF.Unknown || !m.Flags.SF.Unknown {
			t.Fatal("IMUL flags")
		}
	}
	m := newCPU(t)
	set(t, m, "rbx", 7, 0)
	step(t, m, "imul eax, ebx, -0x3")
	wantReg(t, m, "rax", 0xffffffeb, 0)
	set(t, m, "rbx", 7, 1)
	rejected(t, one(m, "imul eax, ebx, 3"), "unknown input")
	rejected(t, one(m, "imul ax, bx"), "destination")
}

func TestDIV64Boundaries(t *testing.T) {
	m := newCPU(t)
	set(t, m, "rax", 10, 0)
	set(t, m, "rdx", 1, 0)
	set(t, m, "rbx", 3, 0)
	step(t, m, "div rbx")
	wantReg(t, m, "rax", 6148914691236517208, 0)
	wantReg(t, m, "rdx", 2, 0)
	if !m.Flags.CF.Unknown || !m.Flags.OF.Unknown || !m.Flags.ZF.Unknown || !m.Flags.SF.Unknown {
		t.Fatal("DIV flags must be unknown")
	}
	set(t, m, "rbx", 0, 0)
	rejected(t, one(m, "div rbx"), "divide-by-zero")
	set(t, m, "rbx", 2, 0)
	set(t, m, "rdx", 2, 0)
	rejected(t, one(m, "div rbx"), "quotient overflow")
	set(t, m, "rdx", 0, 1)
	rejected(t, one(m, "div rbx"), "unknown input")
	rejected(t, one(m, "div ebx"), "unsupported DIV")
}

func TestSCASWReviewedModeDirectionAndUnknown(t *testing.T) {
	for _, backwards := range []bool{false, true} {
		m := newCPU(t)
		add(t, m.Memory, 0x2000, []byte{1, 0, 2, 0, 3, 0}, false, true)
		start := uint64(0x2000)
		if backwards {
			start = 0x2004
		}
		set(t, m, "rdi", start, 0)
		set(t, m, "rcx", 3, 0)
		set(t, m, "ax", 2, 0)
		m.Flags.DF.Value = backwards
		step(t, m, "repne scasw word ptr [rdi]")
		want := uint64(0x2004)
		if backwards {
			want = 0x2000
		}
		wantReg(t, m, "rdi", want, 0)
		wantReg(t, m, "rcx", 1, 0)
		if m.SCASIterations != 2 || !m.Flags.ZF.Value || m.Flags.ZF.Unknown {
			t.Fatal("SCASW match")
		}
	}
	m := newCPU(t)
	set(t, m, "rcx", 0, 0)
	set(t, m, "ax", 0xa5, 0xffff)
	flags := m.Flags
	step(t, m, "repne scasw word ptr [rdi]")
	if m.SCASIterations != 0 || m.Flags != flags {
		t.Fatal("SCASW zero count effects")
	}
	m.Flags.DF.Unknown = true
	rejected(t, one(m, "repne scasw word ptr [rdi]"), "direction flag")
	m.Flags.DF = Flag{}
	set(t, m, "rcx", 1, 0)
	set(t, m, "ax", 0, 0)
	set(t, m, "rdi", 0x2000, 0)
	add(t, m.Memory, 0x2000, []byte{0xa5, 0xa5}, false, false)
	rejected(t, one(m, "repne scasw word ptr [rdi]"), "unknown memory")
	if len(m.UnknownLoads) != 1 {
		t.Fatal("SCASW unknown read not recorded")
	}
	rejected(t, one(m, "scasw word ptr [rdi]"), "unreviewed SCASW")
}

func TestCallReturnFramesAndExecutionCounters(t *testing.T) {
	code := map[uint64]Instruction{
		0x100: {Length: 4, Op: "CALL", Intel: "call 0x200", RelativeTarget: &RelativeTarget{0x200}},
		0x104: synthetic("add eax, 7"),
		0x108: synthetic("ret"),
		0x200: synthetic("mov eax, 29"),
		0x204: synthetic("ret"),
	}
	m, err := NewMachine(NewMemory(), code, 0x1000000, 0)
	if err != nil {
		t.Fatal(err)
	}
	add(t, m.Memory, 0x3000, make([]byte, 0x100), true, false)
	set(t, m, "rsp", 0x3080, 0)
	if err = m.Memory.writeWord(0x3080, 64, Word{Value: 0xf00dbeef}); err != nil {
		t.Fatal(err)
	}
	result, err := m.Run(0x100, 0xf00dbeef, 100)
	if err != nil || result != 36 {
		t.Fatalf("run: %d/%v", result, err)
	}
	wantReg(t, m, "rsp", 0x3088, 0)
	if m.Steps != 5 || len(m.History) != 5 || len(m.UnknownLoads) != 0 || m.Visited[0x200] != 1 {
		t.Fatalf("execution bookkeeping: %+v", m.History)
	}
	returnWord, err := m.Memory.readWord(0x3078, 64)
	if err != nil || returnWord != (Word{Value: m.ImageBase + 0x104}) {
		t.Fatal("CALL did not push real return address")
	}
	// The instruction input map is owned by the caller, but the CPU holds a copy.
	code[0x100] = synthetic("ud2")
	if m.code[0x100].Op != "CALL" {
		t.Fatal("instruction map leaked")
	}
}

func TestIndirectCallGuardBeforePushAndUnknownReturn(t *testing.T) {
	m := newCPU(t)
	add(t, m.Memory, 0x3000, make([]byte, 0x100), true, false)
	set(t, m, "rsp", 0x3080, 0)
	set(t, m, "rax", m.ImageBase+0x200, 0)
	rejected(t, one(m, "call rax"), "mapped instruction boundary")
	wantReg(t, m, "rsp", 0x3080, 0)
	if len(m.IndirectCalls) != 0 {
		t.Fatal("invalid call recorded as successful")
	}
	set(t, m, "rax", m.ImageBase+0x200, 1)
	rejected(t, one(m, "call rax"), "unknown input")
	wantReg(t, m, "rsp", 0x3080, 0)
	m.code[0x200] = synthetic("ret")
	set(t, m, "rax", m.ImageBase+0x200, 0)
	step(t, m, "call rax")
	wantReg(t, m, "rsp", 0x3078, 0)
	if m.PC != 0x200 || len(m.IndirectCalls) != 1 {
		t.Fatal("indirect dispatch")
	}
	set(t, m, "rsp", 0x3080, 0)
	rejected(t, one(m, "ret"), "stack pop/return")
	wantReg(t, m, "rsp", 0x3080, 0)
	set(t, m, "rsp", 0x3080, 1)
	rejected(t, one(m, "push rax"), "stack address")
}

func TestPushPopAndReadOnlyStack(t *testing.T) {
	m := newCPU(t)
	add(t, m.Memory, 0x3000, make([]byte, 0x100), true, false)
	set(t, m, "rsp", 0x3080, 0)
	set(t, m, "rax", 123, 0)
	step(t, m, "push rax")
	step(t, m, "pop rbx")
	wantReg(t, m, "rbx", 123, 0)
	wantReg(t, m, "rsp", 0x3080, 0)
	set(t, m, "rax", 0xa5, 1)
	step(t, m, "push rax")
	rejected(t, one(m, "pop rbx"), "unknown input")
	wantReg(t, m, "rsp", 0x3078, 0)
	m = newCPU(t)
	add(t, m.Memory, 0x3000, make([]byte, 0x100), false, true)
	set(t, m, "rsp", 0x3080, 0)
	rejected(t, one(m, "push rax"), "read-only")
	wantReg(t, m, "rsp", 0x3080, 0)
}

func TestBudgetBoundariesUnknownReturnAndUnsupportedOpcode(t *testing.T) {
	m := newCPU(t)
	m.code[0x100] = Instruction{Length: 4, Op: "JMP", Intel: "jmp 0x100", RelativeTarget: &RelativeTarget{0x100}}
	err := m.RunUntil(0x100, 0xf00dbeef, 30)
	rejected(t, err, "budget exceeded")
	if m.Steps != 30 || m.Visited[0x100] != 30 || len(m.History) != 24 {
		t.Fatal("budget/history counters")
	}
	var detail *ExecutionError
	if !errors.As(err, &detail) || detail.PC != 0x100 || detail.Steps != 30 {
		t.Fatal("missing structured execution failure")
	}
	_, err = m.Run(0x100, 0x100, 31)
	if err != nil {
		t.Fatal(err)
	}
	set(t, m, "eax", 0xa5, 1)
	_, err = m.Run(0x100, 0x100, 31)
	rejected(t, err, "return value")
	if err = m.RunUntil(0x100, 0x100, 31); err != nil {
		t.Fatal("void run invented EAX requirement")
	}
	m = newCPU(t)
	_, err = m.Run(0x999, 0xf00dbeef, 1)
	rejected(t, err, "mapped-code boundary")
	rejected(t, one(m, "ud2"), "unsupported original instruction UD2")
	rejected(t, one(m, "add xmm0, xmm1"), "unsupported operand")
	rejected(t, m.RunUntil(0x100, 0x200, 0), "positive instruction budget")
}

func TestBranchUnknownAndTargets(t *testing.T) {
	m := newCPU(t)
	m.code[0x100] = Instruction{Length: 4, Op: "JE", Intel: "je 0x200", RelativeTarget: &RelativeTarget{0x200}}
	m.code[0x200] = synthetic("nop")
	m.PC = 0x100
	m.Flags.ZF = Flag{true, true}
	rejected(t, m.Step(), "control-flow condition")
	if m.PC != 0x100 {
		t.Fatal("unknown branch advanced PC")
	}
	m.PC = 0x100
	m.Flags.ZF = Flag{true, false}
	if err := m.Step(); err != nil {
		t.Fatal(err)
	}
	if m.PC != 0x200 {
		t.Fatal("taken branch")
	}
	m.PC = 0x100
	m.Flags.ZF = Flag{false, false}
	if err := m.Step(); err != nil {
		t.Fatal(err)
	}
	if m.PC != 0x104 {
		t.Fatal("fallthrough")
	}
	m.PC = 0x100
	m.code[0x100] = Instruction{Length: 4, Op: "CALL", Intel: "call 0x999", RelativeTarget: &RelativeTarget{0x999}}
	rejected(t, m.Step(), "mapped instruction boundary")
	wantReg(t, m, "rsp", 0, 0)
}

func TestConstructionAndPrefixedNOP(t *testing.T) {
	_, err := NewMachine(nil, nil, 0, 0)
	rejected(t, err, "explicit memory")
	_, err = NewMachine(NewMemory(), map[uint64]Instruction{0: {Length: 0, Op: "NOP", Intel: "nop"}}, 0, 0)
	rejected(t, err, "instruction length")
	m := newCPU(t)
	m.Flags = Flags{CF: Flag{true, true}}
	flags := m.Flags
	step(t, m, "nop dword ptr [rax + rax]")
	if m.Flags != flags || len(m.UnknownLoads) != 0 {
		t.Fatal("NOP touched operand or flags")
	}
	m.PC = 0x1000
	m.code[m.PC] = Instruction{Length: 4, Op: "NOP", Intel: "data16 nop word ptr [rax]"}
	if err = m.Step(); err != nil {
		t.Fatal(err)
	}
	m.PC = 0x1000
	m.code[m.PC] = Instruction{Length: 4, Op: "ADD", Intel: "sub eax, 1"}
	rejected(t, m.Step(), "opcode/text mismatch")
}
