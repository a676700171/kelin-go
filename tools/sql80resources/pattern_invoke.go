package sql80resources

import (
	"bytes"
	"encoding/binary"

	"kelin-go/tools/sql80gocore"
)

// Like consumes already-converted SQL NVarChar values, SUBJECT then PATTERN.
// It adds no %, trimming, escaping, CP936 conversion, or SQL lexing. NULL is
// distinct from empty. Any resource/budget/unknown execution error stays error.
func (b *PatternBundle) Like(subject, pattern SQLText) (SQLTruth, error) {
	value, _, err := b.invokePattern(subject, pattern)
	return value, err
}

func (b *PatternBundle) invokePattern(subject, pattern SQLText) (SQLTruth, sql80gocore.ConfluenceStats, error) {
	var stats sql80gocore.ConfluenceStats
	if b == nil || len(b.code) == 0 || len(b.rom) == 0 {
		return SQLFalse, stats, invocationError("pattern-resource", "explicit original pattern bundle required")
	}
	if (subject.Null && len(subject.Units) != 0) || (pattern.Null && len(pattern.Units) != 0) {
		return SQLFalse, stats, invocationError("pattern-input", "NULL text carries value units")
	}
	if len(subject.Units) > PatternMaxUnits || len(pattern.Units) > PatternMaxUnits {
		return SQLFalse, stats, invocationError("pattern-budget", "input exceeds bounded allocation")
	}
	if subject.Null || pattern.Null {
		return SQLUnknown, stats, nil
	}
	memory := sql80gocore.NewMemory()
	for _, region := range b.rom {
		if err := memory.AddKnown(region.Address, region.Data, false, region.Known); err != nil {
			return SQLFalse, stats, &InvocationError{"pattern-ROM", err}
		}
	}
	for _, input := range []struct {
		address uint64
		units   []uint16
	}{{patternAddress, pattern.Units}, {patternSubject, subject.Units}} {
		if len(input.units) == 0 {
			continue
		}
		if err := memory.Add(input.address, encodeUnits(input.units), false, true); err != nil {
			return SQLFalse, stats, &InvocationError{"pattern-input", err}
		}
	}
	scratchBytes := uint64(200*len(pattern.Units) + 50)
	private := []sql80gocore.PrivateRegion{{Address: patternStack, Bytes: patternStackBytes}, {Address: patternScratch, Bytes: scratchBytes}}
	for _, region := range private {
		if err := memory.Add(region.Address, bytes.Repeat([]byte{0xA5}, int(region.Bytes)), true, false); err != nil {
			return SQLFalse, stats, &InvocationError{"pattern-private", err}
		}
	}
	for _, cell := range []struct {
		offset, value uint64
		width         int
	}{
		{0, patternStop, 8}, {0x28, uint64(len(subject.Units)), 4}, {0x30, 0, 8}, {0x38, 0, 8},
		{0x40, 0, 1}, {0x48, patternScratch, 8}, {0x50, 0, 8},
	} {
		raw := make([]byte, 8)
		binary.LittleEndian.PutUint64(raw, cell.value)
		if err := memory.Write(patternRSP+cell.offset, raw[:cell.width], true); err != nil {
			return SQLFalse, stats, &InvocationError{"pattern-frame", err}
		}
	}
	cpu, err := sql80gocore.NewMachine(memory, b.code, patternImageBase, 0xA5A5A5A5A5A5A5A5)
	if err != nil {
		return SQLFalse, stats, &InvocationError{"pattern-CPU", err}
	}
	for _, register := range []struct {
		name  string
		value uint64
	}{
		{"rsp", patternRSP}, {"rcx", patternObject}, {"rdx", patternAddress},
		{"r8d", uint64(len(pattern.Units))}, {"r9", patternSubject},
	} {
		if err := cpu.SetRegister(register.name, register.value, 0); err != nil {
			return SQLFalse, stats, &InvocationError{"pattern-ABI", err}
		}
	}
	// Stack/scratch are allocated here, never exposed, and discarded on return.
	// The generic confluence method checks every path's scalar and original ABI.
	result, stats, err := cpu.RunPrivateScalar(patternEntry, patternStop, private, sql80gocore.ConfluenceLimits{Steps: 1000000, States: 64})
	if err != nil {
		return SQLFalse, stats, &InvocationError{"pattern-execution", err}
	}
	switch result {
	case 0:
		return SQLFalse, stats, nil
	case 1:
		return SQLTrue, stats, nil
	default:
		return SQLFalse, stats, invocationError("pattern-result", "original match result outside 0/1")
	}
}
