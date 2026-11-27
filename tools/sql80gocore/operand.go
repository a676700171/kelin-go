package sql80gocore

import (
	"fmt"
	"strconv"
	"strings"
)

type operand struct {
	kind, text string
	width      int
	immediate  uint64
}

func number(text string) (uint64, error) {
	if strings.HasPrefix(text, "-") {
		n, err := strconv.ParseUint(text[1:], 0, 64)
		return -n, err
	}
	return strconv.ParseUint(strings.TrimPrefix(text, "+"), 0, 64)
}

func parseOperand(text string) (operand, error) {
	text = strings.TrimSpace(text)
	if spec, ok := registerNames[text]; ok {
		return operand{kind: "reg", text: text, width: spec.width}, nil
	}
	width := 0
	for _, prefix := range []struct {
		name  string
		width int
	}{
		{"byte ptr ", 8}, {"word ptr ", 16}, {"dword ptr ", 32}, {"qword ptr ", 64}, {"ptr ", 0},
	} {
		if strings.HasPrefix(text, prefix.name) {
			width = prefix.width
			text = strings.TrimPrefix(text, prefix.name)
			break
		}
	}
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		expression := text[1 : len(text)-1]
		if expression == "" || strings.ContainsAny(expression, "[]") {
			return operand{}, fmt.Errorf("invalid memory operand %q", text)
		}
		return operand{kind: "mem", text: expression, width: width}, nil
	}
	if width != 0 {
		return operand{}, fmt.Errorf("invalid memory operand %q", text)
	}
	n, err := number(text)
	if err != nil {
		return operand{}, fmt.Errorf("unsupported operand %q: %w", text, err)
	}
	return operand{kind: "imm", immediate: n}, nil
}

func parseOperands(text string) ([]operand, error) {
	fields := strings.Fields(text)
	if len(fields) <= 1 {
		return nil, nil
	}
	first := strings.IndexFunc(text, func(r rune) bool { return r == ' ' || r == '\t' })
	var result []operand
	for _, part := range strings.Split(text[first+1:], ",") {
		op, err := parseOperand(part)
		if err != nil {
			return nil, err
		}
		result = append(result, op)
	}
	return result, nil
}

// EffectiveAddress uses only known operands and wraps at the x64 address size.
func (m *Machine) EffectiveAddress(expression string) (uint64, error) {
	expression = strings.ReplaceAll(expression, " ", "")
	if expression == "" {
		return 0, fmt.Errorf("empty effective address")
	}
	var value uint64
	for i := 0; i < len(expression); {
		negative := false
		if expression[i] == '+' || expression[i] == '-' {
			negative = expression[i] == '-'
			i++
		}
		start := i
		for i < len(expression) && expression[i] != '+' && expression[i] != '-' {
			i++
		}
		if start == i {
			return 0, fmt.Errorf("invalid effective address %q", expression)
		}
		product := uint64(1)
		for _, factor := range strings.Split(expression[start:i], "*") {
			var n uint64
			if factor == "rip" {
				n = m.ImageBase + m.NextPC
			} else if _, ok := registerNames[factor]; ok {
				w := m.reg(factor)
				if w.Unknown != 0 {
					return 0, fmt.Errorf("unknown input affects an effective address (%s)", factor)
				}
				n = w.Value
			} else {
				var err error
				n, err = number(factor)
				if err != nil {
					return 0, fmt.Errorf("invalid effective-address factor %q", factor)
				}
			}
			product *= n
		}
		if negative {
			value -= product
		} else {
			value += product
		}
	}
	return value, nil
}

func operandWidth(op operand, fallback int) (int, error) {
	width := op.width
	if width == 0 {
		width = fallback
	}
	if !validWidth(width) {
		return 0, fmt.Errorf("operand width was not established")
	}
	return width, nil
}

func (m *Machine) read(op operand, fallback int) (Word, error) {
	if op.kind == "reg" {
		return m.Register(op.text)
	}
	if op.kind == "imm" {
		value := op.immediate
		if fallback != 0 {
			value &= bitMask(fallback)
		}
		return Word{Value: value}, nil
	}
	width, err := operandWidth(op, fallback)
	if err != nil {
		return Word{}, err
	}
	address, err := m.EffectiveAddress(op.text)
	if err != nil {
		return Word{}, err
	}
	w, err := m.Memory.readWord(address, width)
	if err == nil && w.Unknown != 0 {
		m.UnknownLoads = append(m.UnknownLoads, UnknownLoad{m.PC, address, width / 8})
	}
	return w, err
}

func (m *Machine) write(op operand, w Word, fallback int) error {
	if op.kind == "reg" {
		return m.SetRegister(op.text, w.Value, w.Unknown)
	}
	if op.kind != "mem" {
		return fmt.Errorf("immediate destination")
	}
	width, err := operandWidth(op, fallback)
	if err != nil {
		return err
	}
	address, err := m.EffectiveAddress(op.text)
	if err != nil {
		return err
	}
	return m.Memory.writeWord(address, width, w)
}
