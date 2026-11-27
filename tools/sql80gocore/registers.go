package sql80gocore

import "fmt"

// Unknown is a bit mask, not a replacement value. Unknown bytes retain their
// supplied bits for diagnostics; no control-flow decision may depend on them.
type Word struct{ Value, Unknown uint64 }

type registerSpec struct{ root, width, shift int }

var rootNames = [...]string{"rax", "rbx", "rcx", "rdx", "rsp", "rbp", "rsi", "rdi", "r8", "r9", "r10", "r11", "r12", "r13", "r14", "r15"}

var registerNames = func() map[string]registerSpec {
	r := make(map[string]registerSpec)
	aliases := [][]string{
		{"eax", "ax", "al", "ah"}, {"ebx", "bx", "bl", "bh"},
		{"ecx", "cx", "cl", "ch"}, {"edx", "dx", "dl", "dh"},
		{"esp", "sp", "spl"}, {"ebp", "bp", "bpl"},
		{"esi", "si", "sil"}, {"edi", "di", "dil"},
	}
	widths, shifts := []int{32, 16, 8, 8}, []int{0, 0, 0, 8}
	for i, root := range rootNames {
		r[root] = registerSpec{i, 64, 0}
		if i < 8 {
			for j, name := range aliases[i] {
				r[name] = registerSpec{i, widths[j], shifts[j]}
			}
		} else {
			for j, suffix := range []string{"d", "w", "b"} {
				r[root+suffix] = registerSpec{i, widths[j], 0}
			}
		}
	}
	return r
}()

func validWidth(width int) bool { return width == 8 || width == 16 || width == 32 || width == 64 }
func bitMask(width int) uint64 {
	if width == 64 {
		return ^uint64(0)
	}
	return (uint64(1) << width) - 1
}

func (m *Machine) Register(name string) (Word, error) {
	r, ok := registerNames[name]
	if !ok {
		return Word{}, fmt.Errorf("unsupported register %q", name)
	}
	w := m.registers[r.root]
	return Word{(w.Value >> r.shift) & bitMask(r.width), (w.Unknown >> r.shift) & bitMask(r.width)}, nil
}

func (m *Machine) SetRegister(name string, value, unknownMask uint64) error {
	r, ok := registerNames[name]
	if !ok {
		return fmt.Errorf("unsupported register %q", name)
	}
	value, unknownMask = value&bitMask(r.width), unknownMask&bitMask(r.width)
	if r.width >= 32 {
		// A 32-bit destination clears both the high value and unknown bits.
		m.registers[r.root] = Word{value, unknownMask}
	} else {
		field := bitMask(r.width) << r.shift
		old := m.registers[r.root]
		m.registers[r.root] = Word{old.Value&^field | value<<r.shift, old.Unknown&^field | unknownMask<<r.shift}
	}
	return nil
}

func (m *Machine) RegisterSnapshot() map[string]Word {
	r := make(map[string]Word, len(rootNames))
	for i, name := range rootNames {
		r[name] = m.registers[i]
	}
	return r
}

func (m *Machine) reg(name string) Word       { w, _ := m.Register(name); return w }
func (m *Machine) setreg(name string, w Word) { _ = m.SetRegister(name, w.Value, w.Unknown) }
