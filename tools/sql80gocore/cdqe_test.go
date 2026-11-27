package sql80gocore

import (
	"reflect"
	"testing"
)

func TestCDQESignExtendsEAXAndPreservesArchitecturalState(t *testing.T) {
	for _, tc := range []struct {
		name          string
		eax, unknown  uint64
		want, wantUnk uint64
	}{
		{"positive", 0x7fffffff, 0, 0x000000007fffffff, 0},
		{"negative", 0x80000000, 0, 0xffffffff80000000, 0},
		{"zero", 0, 0, 0, 0},
		{"unknown-sign", 0x100, 0x80000000, 0x0000000000000100, 0xffffffff80000000},
		{"unknown-low", 0x80000000, 0x100, 0xffffffff80000000, 0x100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newCPU(t)
			set(t, m, "eax", tc.eax, tc.unknown)
			set(t, m, "rbx", 0x123456789abcdef0, 0x100)
			flags := Flags{CF: Flag{true, true}, ZF: Flag{false, true}, SF: Flag{true, false}, OF: Flag{false, true}, DF: Flag{true, true}}
			m.Flags = flags
			if err := m.execute(Instruction{Op: "CDQE", Intel: "cdqe"}); err != nil {
				t.Fatal(err)
			}
			wantReg(t, m, "rax", tc.want, tc.wantUnk)
			wantReg(t, m, "rbx", 0x123456789abcdef0, 0x100)
			if m.Flags != flags {
				t.Fatalf("flags changed: got %+v want %+v", m.Flags, flags)
			}
		})
	}
}

func TestCDQERejectsOperandForms(t *testing.T) {
	m := newCPU(t)
	set(t, m, "eax", 1, 0)
	before := m.RegisterSnapshot()
	if err := m.execute(Instruction{Op: "CDQE", Intel: "cdqe rax"}); err == nil {
		t.Fatal("CDQE with an explicit operand was accepted")
	}
	if !reflect.DeepEqual(before, m.RegisterSnapshot()) {
		t.Fatal("invalid operand form changed registers")
	}
}
