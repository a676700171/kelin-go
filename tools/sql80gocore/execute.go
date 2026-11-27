package sql80gocore

import (
	"fmt"
	"math/bits"
	"strings"
)

func arity(args []operand, count int) error {
	if len(args) != count {
		return fmt.Errorf("unsupported operand count: got %d, want %d", len(args), count)
	}
	return nil
}

func binaryWidth(args []operand) (int, error) {
	if err := arity(args, 2); err != nil {
		return 0, err
	}
	width := args[0].width
	if width == 0 {
		width = args[1].width
	}
	if !validWidth(width) {
		return 0, fmt.Errorf("binary operand width was not established")
	}
	if args[0].kind == "imm" || (args[0].kind == "mem" && args[1].kind == "mem") {
		return 0, fmt.Errorf("unsupported binary destination/form")
	}
	if (args[0].width != 0 && args[0].width != width) || (args[1].width != 0 && args[1].width != width) {
		return 0, fmt.Errorf("binary operand width mismatch")
	}
	return width, nil
}

func (m *Machine) execute(row Instruction) error {
	op := row.Op
	text := strings.ToLower(strings.TrimSpace(row.Intel))
	fields := strings.Fields(text)
	if op == "NOP" {
		if len(fields) == 0 || (fields[0] != "nop" && !(fields[0] == "data16" && strings.Contains(text, "nop"))) {
			return fmt.Errorf("unreviewed NOP prefix")
		}
		return nil
	}
	if op == "SCASW" {
		if text != "repne scasw word ptr [rdi]" {
			return fmt.Errorf("unreviewed SCASW mode")
		}
		return m.scasw()
	}
	if len(fields) == 0 || !equivalentOpcode(op, strings.ToUpper(fields[0])) {
		return fmt.Errorf("instruction opcode/text mismatch")
	}
	args, err := parseOperands(text)
	if err != nil {
		return err
	}
	switch op {
	case "MOV":
		width, err := binaryWidth(args)
		if err != nil {
			return err
		}
		w, err := m.read(args[1], width)
		if err != nil {
			return err
		}
		return m.write(args[0], w, width)
	case "MOVZX", "MOVSXD":
		if err := arity(args, 2); err != nil {
			return err
		}
		dst, src := args[0], args[1]
		if dst.kind != "reg" || (src.kind != "reg" && src.kind != "mem") || !validWidth(src.width) {
			return fmt.Errorf("unsupported extending MOV form")
		}
		if op == "MOVZX" && !(src.width == 8 || src.width == 16) || dst.width <= src.width {
			return fmt.Errorf("unsupported extending MOV width")
		}
		if op == "MOVSXD" && (dst.width != 64 || src.width != 32) {
			return fmt.Errorf("unsupported MOVSXD width")
		}
		w, err := m.read(src, src.width)
		if err != nil {
			return err
		}
		if op == "MOVSXD" {
			high := bitMask(dst.width) &^ bitMask(src.width)
			if w.Value&(uint64(1)<<(src.width-1)) != 0 {
				w.Value |= high
			}
			if w.Unknown&(uint64(1)<<(src.width-1)) != 0 {
				w.Unknown |= high
			}
		}
		return m.write(dst, w, dst.width)
	case "CDQ", "CDQE":
		if err := arity(args, 0); err != nil {
			return err
		}
		eax := m.reg("eax")
		var value, unknown uint64
		if eax.Value&0x80000000 != 0 {
			value = 0xffffffff
		}
		if eax.Unknown&0x80000000 != 0 {
			unknown = 0xffffffff
		}
		if op == "CDQE" {
			// CDQE sign-extends the 32-bit EAX value to the full 64-bit RAX.
			// The low bits retain their original known mask; only a known or
			// unknown sign bit determines the high-half bits.
			value = eax.Value & 0xffffffff
			if eax.Value&0x80000000 != 0 {
				value |= 0xffffffff00000000
			}
			unknown = eax.Unknown & 0xffffffff
			if eax.Unknown&0x80000000 != 0 {
				unknown |= 0xffffffff00000000
			}
			m.setreg("rax", Word{value, unknown})
			return nil
		}
		m.setreg("edx", Word{value, unknown})
		return nil
	case "LEA":
		if err := arity(args, 2); err != nil {
			return err
		}
		if args[0].kind != "reg" || args[1].kind != "mem" || (args[0].width != 32 && args[0].width != 64) {
			return fmt.Errorf("unsupported LEA form")
		}
		address, err := m.EffectiveAddress(args[1].text)
		if err != nil {
			return err
		}
		return m.write(args[0], Word{Value: address}, args[0].width)
	case "ADD", "SUB", "SBB", "AND", "OR", "XOR", "CMP", "TEST":
		width, err := binaryWidth(args)
		if err != nil {
			return err
		}
		left, err := m.read(args[0], width)
		if err != nil {
			return err
		}
		right, err := m.read(args[1], width)
		if err != nil {
			return err
		}
		unknown := left.Unknown != 0 || right.Unknown != 0 || (op == "SBB" && m.Flags.CF.Unknown)
		if (op == "XOR" || op == "SUB" || op == "CMP") && args[0] == args[1] {
			unknown = false
		}
		// Both reads occur before annihilation: a discarded unknown memory load
		// is still recorded, and an unmapped operand is never silently skipped.
		if (op == "AND" || op == "TEST") && ((left.Unknown == 0 && left.Value == 0) || (right.Unknown == 0 && right.Value == 0)) {
			unknown = false
		}
		arithmeticOp := op
		if op == "CMP" {
			arithmeticOp = "SUB"
		}
		result := m.arithmetic(arithmeticOp, left.Value, right.Value, width, unknown)
		if op == "CMP" || op == "TEST" {
			return nil
		}
		mask := uint64(0)
		if unknown {
			mask = bitMask(width)
		}
		return m.write(args[0], Word{result, mask}, width)
	case "SHL", "SHR", "SAR":
		return m.shift(op, args)
	case "BT", "BTS", "BTR":
		return m.bitOperation(op, args)
	case "NOT", "INC", "DEC":
		if err := arity(args, 1); err != nil {
			return err
		}
		width, err := operandWidth(args[0], 0)
		if err != nil {
			return err
		}
		w, err := m.read(args[0], width)
		if err != nil {
			return err
		}
		if op == "NOT" {
			w.Value = ^w.Value
			return m.write(args[0], w, width)
		}
		carry := m.Flags.CF
		arithmeticOp := "ADD"
		if op == "DEC" {
			arithmeticOp = "SUB"
		}
		w.Value = m.arithmetic(arithmeticOp, w.Value, 1, width, w.Unknown != 0)
		if w.Unknown != 0 {
			w.Unknown = bitMask(width)
		}
		m.Flags.CF = carry
		return m.write(args[0], w, width)
	case "IMUL":
		return m.imul(args)
	case "DIV":
		return m.divide(args)
	case "ROL":
		return m.rotate(args)
	case "PUSH":
		if err := arity(args, 1); err != nil {
			return err
		}
		if args[0].width != 0 && args[0].width != 64 {
			return fmt.Errorf("unsupported PUSH width")
		}
		w, err := m.read(args[0], 64)
		if err != nil {
			return err
		}
		return m.push(w)
	case "POP":
		if err := arity(args, 1); err != nil {
			return err
		}
		if args[0].kind != "reg" || args[0].width != 64 {
			return fmt.Errorf("unsupported POP form")
		}
		w, err := m.stackTop()
		if err != nil {
			return err
		}
		// POP RSP writes the popped value after incrementing the old stack.
		m.setreg("rsp", Word{Value: m.reg("rsp").Value + 8})
		return m.write(args[0], w, 64)
	case "CALL":
		if err := arity(args, 1); err != nil {
			return err
		}
		var target uint64
		indirect := row.RelativeTarget == nil
		if indirect {
			if args[0].kind != "reg" && args[0].kind != "mem" {
				return fmt.Errorf("CALL lacks an explicit relative target")
			}
			if (args[0].kind == "reg" && args[0].width != 64) ||
				(args[0].kind == "mem" && args[0].width != 0 && args[0].width != 64) {
				return fmt.Errorf("unsupported indirect CALL width")
			}
			w, err := m.read(args[0], 64)
			if err != nil {
				return err
			}
			if w.Unknown != 0 {
				return fmt.Errorf("unknown input affects an indirect call target")
			}
			target = w.Value - m.ImageBase
		} else {
			target = row.RelativeTarget.RVA
		}
		// Validate before push, so an unsupported callee cannot forge a frame.
		if err := m.mappedTarget(target); err != nil {
			return err
		}
		if err := m.push(Word{Value: m.ImageBase + m.NextPC}); err != nil {
			return err
		}
		if indirect {
			m.IndirectCalls = append(m.IndirectCalls, IndirectCall{m.PC, target})
		}
		m.NextPC = target
		return nil
	case "RET":
		if err := arity(args, 0); err != nil {
			return err
		}
		w, err := m.stackTop()
		if err != nil {
			return err
		}
		target := w.Value - m.ImageBase
		if w.Value == m.stop {
			target = m.stop
		} else if err := m.mappedTarget(target); err != nil {
			return err
		}
		m.setreg("rsp", Word{Value: m.reg("rsp").Value + 8})
		m.NextPC = target
		return nil
	case "JMP":
		if err := arity(args, 1); err != nil {
			return err
		}
		if row.RelativeTarget == nil {
			return fmt.Errorf("unsupported indirect JMP")
		}
		if err := m.mappedTarget(row.RelativeTarget.RVA); err != nil {
			return err
		}
		m.NextPC = row.RelativeTarget.RVA
		return nil
	}
	if strings.HasPrefix(op, "CMOV") {
		width, err := binaryWidth(args)
		if err != nil {
			return err
		}
		if args[0].kind != "reg" || width == 8 {
			return fmt.Errorf("unsupported CMOV form")
		}
		w, err := m.read(args[1], width)
		if err != nil {
			return err
		}
		take, err := m.Condition(op[4:])
		if err != nil {
			return err
		}
		if take {
			return m.write(args[0], w, width)
		}
		return nil
	}
	if strings.HasPrefix(op, "SET") {
		if err := arity(args, 1); err != nil {
			return err
		}
		if args[0].kind != "reg" || args[0].width != 8 {
			return fmt.Errorf("unsupported SET-condition form")
		}
		f, err := m.conditionValue(op[3:])
		if err != nil {
			return err
		}
		w := Word{}
		if f.Value {
			w.Value = 1
		}
		if f.Unknown {
			w.Unknown = 0xff
		}
		return m.write(args[0], w, 8)
	}
	if strings.HasPrefix(op, "J") {
		if err := arity(args, 1); err != nil {
			return err
		}
		take, err := m.Condition(op[1:])
		if err != nil {
			return err
		}
		if row.RelativeTarget == nil {
			return fmt.Errorf("conditional branch lacks an explicit relative target")
		}
		if take {
			if err := m.mappedTarget(row.RelativeTarget.RVA); err != nil {
				return err
			}
			m.NextPC = row.RelativeTarget.RVA
		}
		return nil
	}
	return fmt.Errorf("unsupported original instruction %s", op)
}

func (m *Machine) shift(op string, args []operand) error {
	if err := arity(args, 2); err != nil {
		return err
	}
	width, err := operandWidth(args[0], 0)
	if err != nil {
		return err
	}
	if args[0].kind == "imm" || (args[1].kind != "imm" && !(args[1].kind == "reg" && args[1].text == "cl")) {
		return fmt.Errorf("unsupported shift form")
	}
	countWord, err := m.read(args[1], 0)
	if err != nil {
		return err
	}
	if countWord.Unknown != 0 {
		return fmt.Errorf("unknown input affects a shift count")
	}
	w, err := m.read(args[0], width)
	if err != nil {
		return err
	}
	count := countWord.Value & 31
	if width == 64 {
		count = countWord.Value & 63
	}
	if count == 0 {
		return nil
	}
	sign := uint64(1) << (width - 1)
	var cf, result uint64
	if op == "SAR" && count >= uint64(width) {
		cf = w.Value >> (width - 1) & 1
	} else if count <= uint64(width) {
		shift := count - 1
		if op == "SHL" {
			shift = uint64(width) - count
		}
		cf = w.Value >> shift & 1
	}
	switch op {
	case "SHL":
		result = w.Value << count
	case "SHR":
		result = w.Value >> count
	case "SAR":
		signed := int64(w.Value)
		if width < 64 {
			signed = int64(w.Value<<(64-width)) >> (64 - width)
		}
		result = uint64(signed >> count)
	}
	result &= bitMask(width)
	unknown := w.Unknown != 0
	m.Flags.CF = Flag{cf != 0, unknown || (op != "SAR" && count >= uint64(width))}
	m.Flags.ZF, m.Flags.SF = Flag{result == 0, unknown}, Flag{result&sign != 0, unknown}
	if count == 1 {
		of := false
		if op == "SHL" {
			of = (result&sign != 0) != (cf != 0)
		} else if op == "SHR" {
			of = w.Value&sign != 0
		}
		m.Flags.OF = Flag{of, unknown}
	} else {
		m.Flags.OF.Unknown = true
	}
	mask := uint64(0)
	if unknown {
		mask = bitMask(width)
	}
	return m.write(args[0], Word{result, mask}, width)
}

func (m *Machine) bitOperation(op string, args []operand) error {
	if err := arity(args, 2); err != nil {
		return err
	}
	width, err := operandWidth(args[0], 0)
	if err != nil {
		return err
	}
	if width == 8 || args[0].kind == "imm" || (args[1].kind != "imm" && args[1].kind != "reg") {
		return fmt.Errorf("unsupported bit-operation form")
	}
	index, err := m.read(args[1], 0)
	if err != nil {
		return err
	}
	if index.Unknown != 0 {
		return fmt.Errorf("unknown input affects a bit index")
	}
	if args[0].kind == "mem" && index.Value >= uint64(width) {
		return fmt.Errorf("unsupported cross-word memory bit index")
	}
	bit := uint64(1) << (index.Value % uint64(width))
	w, err := m.read(args[0], width)
	if err != nil {
		return err
	}
	m.Flags.CF = Flag{w.Value&bit != 0, w.Unknown != 0}
	m.Flags.SF.Unknown, m.Flags.OF.Unknown = true, true
	if op == "BT" {
		return nil
	}
	if op == "BTS" {
		w.Value |= bit
	} else {
		w.Value &^= bit
	}
	if w.Unknown != 0 {
		w.Unknown = bitMask(width)
	}
	return m.write(args[0], w, width)
}

func signedProduct(left, right uint64, width int) (uint64, bool) {
	if width == 32 {
		product := int64(int32(left)) * int64(int32(right))
		result := uint64(uint32(product))
		return result, product != int64(int32(result))
	}
	negativeLeft, negativeRight := int64(left) < 0, int64(right) < 0
	if negativeLeft {
		left = -left
	}
	if negativeRight {
		right = -right
	}
	high, low := bits.Mul64(left, right)
	negative := negativeLeft != negativeRight
	max := uint64(1) << 63
	if !negative {
		max--
	}
	overflow := high != 0 || low > max
	if negative {
		low = -low
	}
	return low, overflow
}

func (m *Machine) imul(args []operand) error {
	if len(args) != 2 && len(args) != 3 {
		return fmt.Errorf("unsupported IMUL operand count")
	}
	dst := args[0]
	width := dst.width
	if dst.kind != "reg" || (width != 32 && width != 64) {
		return fmt.Errorf("unsupported IMUL destination")
	}
	leftOp, rightOp := dst, args[1]
	if len(args) == 3 {
		leftOp, rightOp = args[1], args[2]
		if leftOp.kind != "reg" || leftOp.width != width || rightOp.kind != "imm" {
			return fmt.Errorf("unsupported IMUL3 form")
		}
	} else if (rightOp.kind != "reg" && rightOp.kind != "mem") || rightOp.width != width {
		return fmt.Errorf("unsupported IMUL2 form")
	}
	left, err := m.read(leftOp, width)
	if err != nil {
		return err
	}
	right, err := m.read(rightOp, width)
	if err != nil {
		return err
	}
	if left.Unknown != 0 || right.Unknown != 0 {
		return fmt.Errorf("unknown input reaches IMUL")
	}
	result, overflow := signedProduct(left.Value, right.Value, width)
	if err := m.write(dst, Word{Value: result}, width); err != nil {
		return err
	}
	m.Flags.CF, m.Flags.OF = Flag{Value: overflow}, Flag{Value: overflow}
	m.Flags.SF.Unknown, m.Flags.ZF.Unknown = true, true
	return nil
}

func (m *Machine) divide(args []operand) error {
	if err := arity(args, 1); err != nil {
		return err
	}
	if args[0].width != 64 || (args[0].kind != "reg" && args[0].kind != "mem") {
		return fmt.Errorf("unsupported DIV form")
	}
	w, err := m.read(args[0], 64)
	if err != nil {
		return err
	}
	low, high := m.reg("rax"), m.reg("rdx")
	if w.Unknown != 0 || low.Unknown != 0 || high.Unknown != 0 {
		return fmt.Errorf("unknown input reaches DIV")
	}
	if w.Value == 0 {
		return fmt.Errorf("DIV divide-by-zero")
	}
	if high.Value >= w.Value {
		return fmt.Errorf("DIV quotient overflow")
	}
	quotient, remainder := bits.Div64(high.Value, low.Value, w.Value)
	m.setreg("rax", Word{Value: quotient})
	m.setreg("rdx", Word{Value: remainder})
	m.Flags.CF.Unknown, m.Flags.ZF.Unknown, m.Flags.SF.Unknown, m.Flags.OF.Unknown = true, true, true, true
	return nil
}

func (m *Machine) rotate(args []operand) error {
	if err := arity(args, 2); err != nil {
		return err
	}
	width, err := operandWidth(args[0], 0)
	if err != nil {
		return err
	}
	if args[0].kind == "imm" || (args[1].kind != "imm" && !(args[1].kind == "reg" && args[1].text == "cl")) {
		return fmt.Errorf("unsupported ROL form")
	}
	countWord, err := m.read(args[1], 0)
	if err != nil {
		return err
	}
	if countWord.Unknown != 0 {
		return fmt.Errorf("unknown input reaches ROL count")
	}
	masked := countWord.Value & 31
	if width == 64 {
		masked = countWord.Value & 63
	}
	w, err := m.read(args[0], width)
	if err != nil {
		return err
	}
	if masked == 0 {
		return nil
	}
	if w.Unknown != 0 {
		return fmt.Errorf("unknown input reaches ROL value")
	}
	count := masked % uint64(width)
	result := (w.Value<<count | w.Value>>(uint64(width)-count)) & bitMask(width)
	if err := m.write(args[0], Word{Value: result}, width); err != nil {
		return err
	}
	m.Flags.CF = Flag{Value: result&1 != 0}
	if masked == 1 {
		m.Flags.OF = Flag{Value: (result&(uint64(1)<<(width-1)) != 0) != m.Flags.CF.Value}
	} else {
		m.Flags.OF.Unknown = true
	}
	return nil
}

func (m *Machine) scasw() error {
	if m.Flags.DF.Unknown {
		return fmt.Errorf("unknown SCASW direction flag")
	}
	count, ax := m.reg("rcx"), m.reg("ax")
	if count.Unknown != 0 || (count.Value != 0 && ax.Unknown != 0) {
		return fmt.Errorf("unknown input affects SCASW count/comparison")
	}
	if m.SCASLimit == 0 {
		return fmt.Errorf("a positive SCASW iteration budget is required")
	}
	var iterations uint64
	for m.reg("rcx").Value != 0 {
		if iterations >= m.SCASLimit {
			return fmt.Errorf("SCASW iteration budget exceeded")
		}
		w, err := m.read(operand{kind: "mem", text: "rdi", width: 16}, 16)
		if err != nil {
			return err
		}
		if w.Unknown != 0 {
			return fmt.Errorf("unknown memory reaches SCASW condition")
		}
		m.arithmetic("SUB", ax.Value, w.Value, 16, false)
		rdi := m.reg("rdi").Value
		if m.Flags.DF.Value {
			rdi -= 2
		} else {
			rdi += 2
		}
		m.setreg("rdi", Word{Value: rdi})
		m.setreg("rcx", Word{Value: m.reg("rcx").Value - 1})
		iterations++
		m.SCASIterations++
		if m.Flags.ZF.Value {
			break
		}
	}
	return nil
}
