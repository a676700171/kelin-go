package sql80gocore

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// PrivateRegion is caller-owned disposable memory, never an external output.
// The scalar wrapper must allocate it itself and must not expose its contents.
type PrivateRegion struct{ Address, Bytes uint64 }

type ConfluenceLimits struct{ Steps, States uint64 }
type ConfluenceStats struct{ Steps, States, Forks, Leaves uint64 }

type ConfluenceError struct {
	Stage string
	Cause error
}

func (e *ConfluenceError) Error() string {
	return "scalar confluence " + e.Stage + ": " + e.Cause.Error()
}
func (e *ConfluenceError) Unwrap() error { return e.Cause }

func confluenceError(stage, message string) error {
	return &ConfluenceError{stage, fmt.Errorf("%s", message)}
}

// RunPrivateScalar explores unknown Jcc flags conservatively and accepts only
// a common known EAX after EVERY arm returns with the original x64 ABI. Unknown
// addresses/results and any execution error remain errors. It does not mutate
// m, initialize unknown data, or expose the disposable memory of any arm.
//
// This is not suitable for a routine with visible writes: every writable
// segment must be an exact, explicitly declared private allocation. Assumptions
// constrain flags only, widening their relationship to unknown data; infeasible
// arms may therefore cause a conservative error, never a fabricated success.
func (m *Machine) RunPrivateScalar(entry, stop uint64, private []PrivateRegion, limits ConfluenceLimits) (uint32, ConfluenceStats, error) {
	stats := ConfluenceStats{}
	if m == nil || m.Memory == nil {
		return 0, stats, confluenceError("input", "explicit machine and memory required")
	}
	if limits.Steps == 0 || limits.Steps > 10000000 || limits.States == 0 || limits.States > 1024 {
		return 0, stats, confluenceError("budget", "explicit bounded steps/states required")
	}
	allowed := make(map[uint64]uint64, len(private))
	for _, p := range private {
		if p.Bytes == 0 || p.Address > ^uint64(0)-p.Bytes || allowed[p.Address] != 0 {
			return 0, stats, confluenceError("private", "invalid or duplicate allocation")
		}
		allowed[p.Address] = p.Bytes
	}
	for _, s := range m.Memory.segments {
		if s.writable {
			if allowed[s.address] != uint64(len(s.data)) {
				return 0, stats, confluenceError("private", "writable region is not an exact private allocation")
			}
			delete(allowed, s.address)
		}
	}
	if len(allowed) != 0 {
		return 0, stats, confluenceError("private", "declared private allocation is absent or readonly")
	}
	rsp := m.reg("rsp")
	if rsp.Unknown != 0 || rsp.Value > ^uint64(0)-8 || m.Flags.DF.Unknown || m.Flags.DF.Value {
		return 0, stats, confluenceError("ABI", "known entry RSP and clear DF required")
	}
	// Equal diagnostic bits/masks do not identify the same unknown value.
	// Without symbolic identities, unknown NV inputs cannot prove preservation.
	for _, name := range []string{"rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"} {
		if m.reg(name).Unknown != 0 {
			return 0, stats, confluenceError("ABI", "known entry nonvolatile required: "+name)
		}
	}
	frame, err := m.Memory.Read(rsp.Value, 8, false)
	if err != nil || binary.LittleEndian.Uint64(frame) != stop {
		return 0, stats, confluenceError("ABI", "entry frame is not the explicit known stop")
	}
	if err := m.mappedTarget(entry); err != nil {
		return 0, stats, &ConfluenceError{"entry", err}
	}
	initial := m.confluenceClone()
	initial.PC, initial.NextPC, initial.stop = entry, 0, stop
	work := []*Machine{initial}
	stats.States = 1
	var result uint32
	for len(work) != 0 {
		current := work[len(work)-1]
		work = work[:len(work)-1]
		forked := false
		for current.PC != stop {
			row, exists := current.code[current.PC]
			if !exists {
				return 0, stats, &ConfluenceError{"execution", current.fail(fmt.Errorf("mapped-code boundary exceeded"))}
			}
			if strings.HasPrefix(row.Op, "J") && row.Op != "JMP" {
				condition, conditionErr := current.conditionValue(row.Op[1:])
				if conditionErr == nil && condition.Unknown {
					flags := current.confluenceUnknownFlags(row.Op[1:])
					if len(flags) == 0 {
						return 0, stats, confluenceError("condition", "unknown condition has no supported flag decomposition")
					}
					arms := uint64(1) << len(flags)
					if stats.States+arms > limits.States {
						return 0, stats, confluenceError("budget", "state budget exhausted")
					}
					stats.Forks++
					for mask := uint64(0); mask < arms; mask++ {
						child := current.confluenceClone()
						child.stop = stop
						for i, name := range flags {
							*child.confluenceFlag(name) = Flag{Value: mask&(1<<i) != 0}
						}
						work = append(work, child)
					}
					stats.States += arms
					forked = true
					break
				}
			}
			if stats.Steps >= limits.Steps {
				return 0, stats, confluenceError("budget", "total instruction budget exhausted")
			}
			stats.Steps++
			if err := current.Step(); err != nil {
				return 0, stats, &ConfluenceError{"execution", err}
			}
		}
		if forked {
			continue
		}
		value := current.reg("eax")
		if value.Unknown != 0 {
			return 0, stats, confluenceError("result", "a terminal scalar is unknown")
		}
		if current.reg("rsp") != (Word{Value: rsp.Value + 8}) || current.Flags.DF.Unknown || current.Flags.DF.Value {
			return 0, stats, confluenceError("ABI", "a terminal RSP/DF differs")
		}
		for _, name := range []string{"rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"} {
			if current.reg(name) != m.reg(name) {
				return 0, stats, confluenceError("ABI", "a terminal nonvolatile differs: "+name)
			}
		}
		if stats.Leaves != 0 && result != uint32(value.Value) {
			return 0, stats, confluenceError("result", "terminal scalar values disagree")
		}
		result = uint32(value.Value)
		stats.Leaves++
	}
	if stats.Leaves == 0 {
		return 0, stats, confluenceError("result", "no complete terminal state")
	}
	return result, stats, nil
}

// ROM and decoded instructions are immutable; only private segments are copied.
func (m *Machine) confluenceClone() *Machine {
	clone := *m
	clone.Memory = NewMemory()
	for _, s := range m.Memory.segments {
		if s.writable {
			s.data = append([]byte(nil), s.data...)
			s.known = append([]bool(nil), s.known...)
		}
		clone.Memory.segments = append(clone.Memory.segments, s)
	}
	clone.Steps, clone.History = 0, nil
	clone.Visited = make(map[uint64]uint64)
	clone.UnknownLoads, clone.IndirectCalls = nil, nil
	return &clone
}

func (m *Machine) confluenceFlag(name string) *Flag {
	switch name {
	case "cf":
		return &m.Flags.CF
	case "zf":
		return &m.Flags.ZF
	case "sf":
		return &m.Flags.SF
	case "of":
		return &m.Flags.OF
	}
	panic("internal confluence flag name")
}

func (m *Machine) confluenceUnknownFlags(condition string) []string {
	canonical, ok := canonicalCondition(condition)
	if !ok {
		return nil
	}
	var needed []string
	switch canonical {
	case "E", "NE":
		needed = []string{"zf"}
	case "B", "AE":
		needed = []string{"cf"}
	case "BE", "A":
		needed = []string{"cf", "zf"}
	case "S", "NS":
		needed = []string{"sf"}
	case "O", "NO":
		needed = []string{"of"}
	case "L", "GE":
		needed = []string{"sf", "of"}
	case "LE", "G":
		needed = []string{"zf", "sf", "of"}
	}
	var unknown []string
	for _, name := range needed {
		if m.confluenceFlag(name).Unknown {
			unknown = append(unknown, name)
		}
	}
	return unknown
}
