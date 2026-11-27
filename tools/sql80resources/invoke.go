package sql80resources

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"kelin-go/tools/sql80gocore"
)

type SQLTruth uint8

const (
	SQLFalse SQLTruth = iota
	SQLTrue
	SQLUnknown
)

// SQLText retains NULL separately from an empty sequence and embedded NUL.
// Units are already SQL values; VarChar CP936 conversion belongs to the caller.
type SQLText struct {
	Null  bool
	Units []uint16
}

// This is an execution resource budget, not an inferred SQL length constraint.
const maxInvocationInputBytes = 1 << 20

type InvocationError struct {
	Stage string
	Cause error
}

func (e *InvocationError) Error() string { return "SQL80 scalar " + e.Stage + ": " + e.Cause.Error() }
func (e *InvocationError) Unwrap() error { return e.Cause }
func invocationError(stage, text string) error {
	return &InvocationError{stage, fmt.Errorf("%s", text)}
}

func encodeUnits(units []uint16) []byte {
	result := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(result[i*2:], unit)
	}
	return result
}

// Equal executes the original scalar entry with fresh state on every call.
// Unsupported instructions, unreadable zero-length data, and unknown effects
// return errors, never SQL FALSE or SQL Unknown.
func (b *Bundle) Equal(left, right SQLText) (SQLTruth, error) {
	if b == nil {
		return SQLFalse, invocationError("resource", "nil bundle")
	}
	if b.source != OriginalSource {
		return SQLFalse, invocationError("resource", "synthetic loader guards are not a scalar comparison resource")
	}
	if (left.Null && len(left.Units) != 0) || (right.Null && len(right.Units) != 0) {
		return SQLFalse, invocationError("input", "NULL text carries value units")
	}
	if uint64(len(left.Units)) > 0x7FFFFFFF || uint64(len(right.Units)) > 0x7FFFFFFF {
		return SQLFalse, invocationError("input", "UTF16 byte count overflows DWORD")
	}
	if uint64(len(left.Units))*2 > uint64(^uint(0)>>1) || uint64(len(right.Units))*2 > uint64(^uint(0)>>1) {
		return SQLFalse, invocationError("input", "UTF16 byte count exceeds host slice extent")
	}
	if uint64(len(left.Units)) > b.abi.MaxLeftUnits || uint64(len(right.Units)) > b.abi.MaxRightUnits {
		return SQLFalse, invocationError("input", "text exceeds caller-verified scalar domain")
	}
	if uint64(len(left.Units))+uint64(len(right.Units)) > maxInvocationInputBytes/2 {
		return SQLFalse, invocationError("budget", "combined UTF16 input exceeds execution allocation budget")
	}
	if left.Null || right.Null {
		return SQLUnknown, nil
	}
	memory := sql80gocore.NewMemory()
	for _, region := range b.rom {
		if err := memory.AddKnown(region.Address, region.Data, false, region.Known); err != nil {
			return SQLFalse, &InvocationError{"ROM", err}
		}
	}
	stack := bytes.Repeat([]byte{0xA5}, int(b.abi.StackBytes))
	if err := memory.Add(b.abi.StackAddress, stack, true, false); err != nil {
		return SQLFalse, &InvocationError{"stack", err}
	}
	cid := make([]byte, 4)
	binary.LittleEndian.PutUint32(cid, b.profile.CID)
	if err := memory.Add(b.abi.CIDAddress, cid, false, true); err != nil {
		return SQLFalse, &InvocationError{"CID", err}
	}
	for _, input := range []struct {
		address uint64
		units   []uint16
	}{{b.abi.LeftAddress, left.Units}, {b.abi.RightAddress, right.Units}} {
		if len(input.units) == 0 {
			continue
		}
		if err := memory.Add(input.address, encodeUnits(input.units), false, true); err != nil {
			return SQLFalse, &InvocationError{"input", err}
		}
	}
	stop := make([]byte, 8)
	binary.LittleEndian.PutUint64(stop, b.abi.Stop)
	if err := memory.Write(b.abi.EntryRSP, stop, true); err != nil {
		return SQLFalse, &InvocationError{"frame", err}
	}
	rightBytes := make([]byte, 4)
	binary.LittleEndian.PutUint32(rightBytes, uint32(len(right.Units)*2))
	if err := memory.Write(b.abi.EntryRSP+0x28, rightBytes, true); err != nil {
		return SQLFalse, &InvocationError{"frame", err}
	}
	machine, err := sql80gocore.NewMachine(memory, b.code, b.imageBase, b.abi.RegisterFill)
	if err != nil {
		return SQLFalse, &InvocationError{"CPU", err}
	}
	for _, register := range []struct {
		name  string
		value uint64
	}{{"rsp", b.abi.EntryRSP}, {"rcx", b.abi.CIDAddress}, {"rdx", b.abi.LeftAddress}, {"r8d", uint64(len(left.Units) * 2)}, {"r9", b.abi.RightAddress}} {
		if err := machine.SetRegister(register.name, register.value, 0); err != nil {
			return SQLFalse, &InvocationError{"ABI", err}
		}
	}
	raw, err := machine.Run(ScalarEntry, b.abi.Stop, b.abi.StepLimit)
	if err != nil {
		return SQLFalse, &InvocationError{"execution", err}
	}
	registers := machine.RegisterSnapshot()
	if registers["rsp"].Unknown != 0 || registers["rsp"].Value != b.abi.EntryRSP+8 || machine.PC != b.abi.Stop {
		return SQLFalse, invocationError("ABI", "original scalar return frame differs")
	}
	for _, name := range []string{"rbx", "rbp", "rsi", "rdi", "r12", "r13", "r14", "r15"} {
		if registers[name].Unknown != 0 || registers[name].Value != b.abi.RegisterFill {
			return SQLFalse, invocationError("ABI", "original scalar nonvolatile restoration differs")
		}
	}
	for _, region := range b.rom {
		raw, err := memory.Read(region.Address, len(region.Data), true)
		if err != nil || !bytes.Equal(raw, region.Data) {
			return SQLFalse, invocationError("ROM", "immutable resource bytes changed")
		}
		known, err := memory.Known(region.Address, len(region.Known))
		if err != nil || len(known) != len(region.Known) {
			return SQLFalse, invocationError("ROM", "immutable known extent changed")
		}
		for i := range known {
			if known[i] != region.Known[i] {
				return SQLFalse, invocationError("ROM", "immutable known mask changed")
			}
		}
	}
	switch int32(raw) {
	case 0:
		return SQLTrue, nil
	case -1, 1:
		return SQLFalse, nil
	default:
		return SQLFalse, invocationError("result", "original scalar result is outside -1/0/1")
	}
}
