package sql80gocore

import (
	"encoding/json"
	"fmt"
)

// CPUState contains architectural state plus detached history for provenance.
// The flat flag and register keys match the Python saved CPU_state schema.
// Code, memory, image base, and a run's stop address remain explicit inputs.
type CPUState struct {
	PC                  uint64            `json:"pc"`
	NextPC              uint64            `json:"nextpc"`
	Registers           map[string]uint64 `json:"registers"`
	UnknownRegisterBits map[string]uint64 `json:"unknown_register_bits"`
	CF                  bool              `json:"cf"`
	ZF                  bool              `json:"zf"`
	SF                  bool              `json:"sf"`
	OF                  bool              `json:"of"`
	UnknownFlags        []string          `json:"unknown_flags"`
	DirectionFlag       bool              `json:"direction_flag"`
	DirectionUnknown    bool              `json:"direction_unknown,omitempty"`
	SCASIterations      uint64            `json:"scas_iterations"`
	SCASLimit           uint64            `json:"scas_limit,omitempty"`
	History             []TraceEntry      `json:"history,omitempty"`
}

// UnmarshalJSON accepts the saved flat schema, without silently treating an
// absent/null flag as a known false flag. uint64 decoding preserves full masks.
func (state *CPUState) UnmarshalJSON(raw []byte) error {
	type wireState CPUState
	var candidate wireState
	if err := json.Unmarshal(raw, &candidate); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, name := range []string{"registers", "unknown_register_bits", "cf", "zf", "sf", "of",
		"unknown_flags", "direction_flag", "nextpc", "scas_iterations"} {
		value, exists := fields[name]
		if !exists || string(value) == "null" {
			return fmt.Errorf("CPU state missing non-null field %s", name)
		}
	}
	for _, name := range []string{"pc", "direction_unknown", "scas_limit"} {
		if value, exists := fields[name]; exists && string(value) == "null" {
			return fmt.Errorf("CPU state null field %s", name)
		}
	}
	*state = CPUState(candidate)
	return nil
}

// TraceEntry uses the saved Python [rva, intel] tuple representation.
func (entry TraceEntry) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]any{entry.PC, entry.Intel})
}

func (entry *TraceEntry) UnmarshalJSON(raw []byte) error {
	var fields []json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	if len(fields) != 2 {
		return fmt.Errorf("invalid history tuple length")
	}
	var candidate TraceEntry
	if err := json.Unmarshal(fields[0], &candidate.PC); err != nil {
		return err
	}
	if err := json.Unmarshal(fields[1], &candidate.Intel); err != nil {
		return err
	}
	*entry = candidate
	return nil
}

func (m *Machine) Snapshot() CPUState {
	state := CPUState{
		PC: m.PC, NextPC: m.NextPC, Registers: make(map[string]uint64, 16),
		UnknownRegisterBits: make(map[string]uint64, 16),
		CF:                  m.Flags.CF.Value, ZF: m.Flags.ZF.Value, SF: m.Flags.SF.Value, OF: m.Flags.OF.Value,
		UnknownFlags: make([]string, 0, 4), DirectionFlag: m.Flags.DF.Value,
		DirectionUnknown: m.Flags.DF.Unknown, SCASIterations: m.SCASIterations, SCASLimit: m.SCASLimit,
		History: append([]TraceEntry(nil), m.History...),
	}
	for i, root := range rootNames {
		state.Registers[root] = m.registers[i].Value
		state.UnknownRegisterBits[root] = m.registers[i].Unknown
	}
	for _, flag := range []struct {
		name string
		flag Flag
	}{
		{"cf", m.Flags.CF}, {"zf", m.Flags.ZF}, {"sf", m.Flags.SF}, {"of", m.Flags.OF},
	} {
		if flag.flag.Unknown {
			state.UnknownFlags = append(state.UnknownFlags, flag.name)
		}
	}
	return state
}

// Restore is atomic and starts fresh invocation accounting. Imported History
// is provenance only, never counted or appended as newly executed work.
func (m *Machine) Restore(state CPUState) error {
	if len(state.Registers) != len(rootNames) || len(state.UnknownRegisterBits) != len(rootNames) {
		return fmt.Errorf("CPU state requires all 16 root registers and masks")
	}
	var registers [16]Word
	for i, root := range rootNames {
		value, valueOK := state.Registers[root]
		mask, maskOK := state.UnknownRegisterBits[root]
		if !valueOK || !maskOK {
			return fmt.Errorf("CPU state missing root register/mask %s", root)
		}
		registers[i] = Word{value, mask}
	}
	flags := Flags{
		CF: Flag{Value: state.CF}, ZF: Flag{Value: state.ZF}, SF: Flag{Value: state.SF}, OF: Flag{Value: state.OF},
		DF: Flag{state.DirectionFlag, state.DirectionUnknown},
	}
	seen := make(map[string]bool, 4)
	for _, name := range state.UnknownFlags {
		if seen[name] {
			return fmt.Errorf("duplicate CPU unknown flag %s", name)
		}
		seen[name] = true
		switch name {
		case "cf":
			flags.CF.Unknown = true
		case "zf":
			flags.ZF.Unknown = true
		case "sf":
			flags.SF.Unknown = true
		case "of":
			flags.OF.Unknown = true
		default:
			return fmt.Errorf("unsupported CPU unknown flag %q", name)
		}
	}
	m.registers, m.Flags = registers, flags
	m.PC, m.NextPC = state.PC, state.NextPC
	m.SCASIterations = state.SCASIterations
	if state.SCASLimit != 0 {
		m.SCASLimit = state.SCASLimit
	}
	m.Steps = 0
	m.History = nil
	m.Visited = make(map[uint64]uint64)
	m.UnknownLoads = nil
	m.IndirectCalls = nil
	m.stop = 0
	return nil
}
