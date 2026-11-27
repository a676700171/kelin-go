package sql80gocore

import "fmt"

type Flag struct{ Value, Unknown bool }
type Flags struct{ CF, ZF, SF, OF, DF Flag }

// Decoder opcode names and Intel text can use different condition synonyms.
// Equivalence is permitted only inside one instruction family and this table.
func canonicalCondition(name string) (string, bool) {
	switch name {
	case "E", "Z":
		return "E", true
	case "NE", "NZ":
		return "NE", true
	case "B", "C", "NAE":
		return "B", true
	case "AE", "NB", "NC":
		return "AE", true
	case "BE", "NA":
		return "BE", true
	case "A", "NBE":
		return "A", true
	case "S", "NS", "O", "NO":
		return name, true
	case "L", "NGE":
		return "L", true
	case "GE", "NL":
		return "GE", true
	case "LE", "NG":
		return "LE", true
	case "G", "NLE":
		return "G", true
	default:
		return "", false
	}
}

func equivalentOpcode(op, mnemonic string) bool {
	if op == mnemonic {
		return true
	}
	for _, family := range []string{"CMOV", "SET", "J"} {
		if len(op) <= len(family) || len(mnemonic) <= len(family) ||
			op[:len(family)] != family || mnemonic[:len(family)] != family {
			continue
		}
		left, leftOK := canonicalCondition(op[len(family):])
		right, rightOK := canonicalCondition(mnemonic[len(family):])
		return leftOK && rightOK && left == right
	}
	return false
}

func (m *Machine) conditionValue(name string) (Flag, error) {
	f := m.Flags
	var result bool
	var needed []Flag
	switch name {
	case "E", "Z":
		result, needed = f.ZF.Value, []Flag{f.ZF}
	case "NE", "NZ":
		result, needed = !f.ZF.Value, []Flag{f.ZF}
	case "B", "C", "NAE":
		result, needed = f.CF.Value, []Flag{f.CF}
	case "AE", "NB", "NC":
		result, needed = !f.CF.Value, []Flag{f.CF}
	case "BE", "NA":
		result, needed = f.CF.Value || f.ZF.Value, []Flag{f.CF, f.ZF}
	case "A", "NBE":
		result, needed = !f.CF.Value && !f.ZF.Value, []Flag{f.CF, f.ZF}
	case "S":
		result, needed = f.SF.Value, []Flag{f.SF}
	case "NS":
		result, needed = !f.SF.Value, []Flag{f.SF}
	case "L", "NGE":
		result, needed = f.SF.Value != f.OF.Value, []Flag{f.SF, f.OF}
	case "GE", "NL":
		result, needed = f.SF.Value == f.OF.Value, []Flag{f.SF, f.OF}
	case "LE", "NG":
		result, needed = f.ZF.Value || f.SF.Value != f.OF.Value, []Flag{f.ZF, f.SF, f.OF}
	case "G", "NLE":
		result, needed = !f.ZF.Value && f.SF.Value == f.OF.Value, []Flag{f.ZF, f.SF, f.OF}
	case "O":
		result, needed = f.OF.Value, []Flag{f.OF}
	case "NO":
		result, needed = !f.OF.Value, []Flag{f.OF}
	default:
		return Flag{}, fmt.Errorf("unsupported condition %q", name)
	}
	unknown := false
	for _, flag := range needed {
		unknown = unknown || flag.Unknown
	}
	return Flag{result, unknown}, nil
}

func (m *Machine) Condition(name string) (bool, error) {
	f, err := m.conditionValue(name)
	if err != nil {
		return false, err
	}
	if f.Unknown {
		return false, fmt.Errorf("unknown input affects a control-flow condition %s", name)
	}
	return f.Value, nil
}

func (m *Machine) arithmetic(op string, left, right uint64, width int, unknown bool) uint64 {
	mask, sign := bitMask(width), uint64(1)<<(width-1)
	left, right = left&mask, right&mask
	var result uint64
	var cf, of bool
	switch op {
	case "ADD":
		result = (left + right) & mask
		cf = right > mask-left
		of = ^(left^right)&(left^result)&sign != 0
	case "SUB", "SBB":
		var carry uint64
		if op == "SBB" && m.Flags.CF.Value {
			carry = 1
		}
		result = (left - right - carry) & mask
		cf = left < right || (carry == 1 && left == right)
		of = (left^right)&(left^result)&sign != 0
	case "AND", "TEST":
		result = left & right
	case "OR":
		result = left | right
	case "XOR":
		result = left ^ right
	}
	m.Flags.CF, m.Flags.OF = Flag{cf, unknown}, Flag{of, unknown}
	m.Flags.ZF, m.Flags.SF = Flag{result == 0, unknown}, Flag{result&sign != 0, unknown}
	if op == "AND" || op == "OR" || op == "XOR" || op == "TEST" {
		m.Flags.CF, m.Flags.OF = Flag{}, Flag{}
	}
	return result
}
