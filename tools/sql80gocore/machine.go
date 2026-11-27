package sql80gocore

import (
	"fmt"
	"strings"
)

type RelativeTarget struct {
	RVA uint64 `json:"rva"`
}
type Instruction struct {
	RVA            uint64          `json:"rva"`
	Length         uint64          `json:"length"`
	Op             string          `json:"op"`
	Intel          string          `json:"intel"`
	RelativeTarget *RelativeTarget `json:"relative_target,omitempty"`
}
type TraceEntry struct {
	PC    uint64
	Intel string
}
type UnknownLoad struct {
	PC, Address uint64
	Bytes       int
}
type IndirectCall struct{ Source, Target uint64 }

type ExecutionError struct {
	PC, Steps uint64
	History   []TraceEntry
	Cause     error
}

func (e *ExecutionError) Error() string {
	return fmt.Sprintf("execution failed at %#x after %d steps: %v", e.PC, e.Steps, e.Cause)
}
func (e *ExecutionError) Unwrap() error { return e.Cause }

type Machine struct {
	Memory            *Memory
	ImageBase         uint64
	Flags             Flags
	PC, NextPC, Steps uint64
	History           []TraceEntry
	Visited           map[uint64]uint64
	UnknownLoads      []UnknownLoad
	IndirectCalls     []IndirectCall
	SCASIterations    uint64
	SCASLimit         uint64
	registers         [16]Word
	code              map[uint64]Instruction
	stop              uint64
}

func NewMachine(memory *Memory, instructions map[uint64]Instruction, imageBase, registerFill uint64) (*Machine, error) {
	if memory == nil {
		return nil, fmt.Errorf("explicit memory is required")
	}
	m := &Machine{Memory: memory, ImageBase: imageBase, Visited: make(map[uint64]uint64), code: make(map[uint64]Instruction, len(instructions)), SCASLimit: 65536}
	for i := range m.registers {
		m.registers[i].Value = registerFill
	}
	for pc, row := range instructions {
		if row.Length == 0 || row.Length > 15 || pc > ^uint64(0)-row.Length {
			return nil, fmt.Errorf("invalid instruction length at %#x", pc)
		}
		if row.Op == "" || row.Intel == "" {
			return nil, fmt.Errorf("missing instruction opcode/text at %#x", pc)
		}
		row.Op = strings.ToUpper(row.Op)
		if row.RelativeTarget != nil {
			target := *row.RelativeTarget
			row.RelativeTarget = &target
		}
		m.code[pc] = row
	}
	return m, nil
}

func (m *Machine) fail(err error) error {
	return &ExecutionError{m.PC, m.Steps, append([]TraceEntry(nil), m.History...), err}
}

func (m *Machine) Step() error {
	row, ok := m.code[m.PC]
	if !ok {
		return m.fail(fmt.Errorf("mapped-code boundary exceeded"))
	}
	m.NextPC = m.PC + row.Length
	m.History = append(m.History, TraceEntry{m.PC, row.Intel})
	if len(m.History) > 24 {
		m.History = m.History[len(m.History)-24:]
	}
	m.Visited[m.PC]++
	m.Steps++
	if err := m.execute(row); err != nil {
		return m.fail(err)
	}
	m.PC = m.NextPC
	return nil
}

// RunUntil has no assumed return register, and can be used for explicit void
// entrypoints. Stopping does not manufacture a frame restoration or result.
func (m *Machine) RunUntil(entry, stop, limit uint64) error {
	if limit == 0 {
		return fmt.Errorf("a positive instruction budget is required")
	}
	m.PC, m.stop = entry, stop
	for m.PC != stop {
		if m.Steps >= limit {
			return m.fail(fmt.Errorf("instruction budget exceeded"))
		}
		if err := m.Step(); err != nil {
			return err
		}
	}
	return nil
}

// Run retains the reviewed Machine's explicit, fail-closed EAX return guard.
func (m *Machine) Run(entry, stop, limit uint64) (uint32, error) {
	if err := m.RunUntil(entry, stop, limit); err != nil {
		return 0, err
	}
	w := m.reg("eax")
	if w.Unknown != 0 {
		return 0, m.fail(fmt.Errorf("unknown input affects the return value"))
	}
	return uint32(w.Value), nil
}

func (m *Machine) push(w Word) error {
	rsp := m.reg("rsp")
	if rsp.Unknown != 0 {
		return fmt.Errorf("unknown input affects a stack address")
	}
	address := rsp.Value - 8
	if err := m.Memory.writeWord(address, 64, w); err != nil {
		return err
	}
	m.setreg("rsp", Word{Value: address})
	return nil
}

func (m *Machine) stackTop() (Word, error) {
	rsp := m.reg("rsp")
	if rsp.Unknown != 0 {
		return Word{}, fmt.Errorf("unknown input affects a stack address")
	}
	w, err := m.Memory.readWord(rsp.Value, 64)
	if err != nil {
		return Word{}, err
	}
	if w.Unknown != 0 {
		return Word{}, fmt.Errorf("unknown input affects a stack pop/return address")
	}
	return w, nil
}

func (m *Machine) mappedTarget(target uint64) error {
	if _, ok := m.code[target]; !ok {
		return fmt.Errorf("control-flow target is not a mapped instruction boundary: %#x", target)
	}
	return nil
}
