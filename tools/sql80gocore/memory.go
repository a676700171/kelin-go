// Package sql80gocore executes an explicitly supplied, reviewed x64 instruction
// map. It does not load executables, implement a collation, or perform host I/O.
package sql80gocore

import "fmt"

type segment struct {
	address  uint64
	data     []byte
	writable bool
	known    []bool
}

// Memory has no implicit executable-image fallback. All bytes must be supplied.
type Memory struct{ segments []segment }

func NewMemory() *Memory { return &Memory{} }

func (m *Memory) Add(address uint64, data []byte, writable, initialized bool) error {
	known := make([]bool, len(data))
	for i := range known {
		known[i] = initialized
	}
	return m.AddKnown(address, data, writable, known)
}

// AddKnown imports initializedness without temporary write access to readonly
// segments. Validation finishes before any segment is committed.
func (m *Memory) AddKnown(address uint64, data []byte, writable bool, known []bool) error {
	if len(data) != len(known) {
		return fmt.Errorf("memory data/known length mismatch")
	}
	if len(data) == 0 || uint64(len(data)) > ^uint64(0)-address {
		return fmt.Errorf("invalid memory segment at %#x", address)
	}
	end := address + uint64(len(data))
	for _, s := range m.segments {
		if address < s.address+uint64(len(s.data)) && s.address < end {
			return fmt.Errorf("overlapping memory segments at %#x", address)
		}
	}
	m.segments = append(m.segments, segment{address, append([]byte(nil), data...), writable, append([]bool(nil), known...)})
	return nil
}

type MemorySegment struct {
	Address  uint64 `json:"address"`
	Data     []byte `json:"data"`
	Writable bool   `json:"writable"`
	Known    []bool `json:"known"`
}

// Snapshot is detached from the CPU's mutable storage, including both masks
// and protection flags. The original segment order is preserved.
func (m *Memory) Snapshot() []MemorySegment {
	result := make([]MemorySegment, len(m.segments))
	for i, s := range m.segments {
		result[i] = MemorySegment{s.address, append([]byte(nil), s.data...), s.writable, append([]bool(nil), s.known...)}
	}
	return result
}

func (m *Memory) locate(address uint64, count int) (*segment, int, error) {
	if count <= 0 {
		return nil, 0, fmt.Errorf("memory access requires a positive width")
	}
	for i := range m.segments {
		s := &m.segments[i]
		if address < s.address {
			continue
		}
		offset := address - s.address
		if offset <= uint64(len(s.data)) && uint64(count) <= uint64(len(s.data))-offset {
			return s, int(offset), nil
		}
	}
	return nil, 0, fmt.Errorf("unmapped memory access at %#x/%d", address, count)
}

// Read rejects uninitialized bytes unless the caller explicitly tracks them.
func (m *Memory) Read(address uint64, count int, allowUnknown bool) ([]byte, error) {
	s, offset, err := m.locate(address, count)
	if err != nil {
		return nil, err
	}
	if !allowUnknown {
		for _, k := range s.known[offset : offset+count] {
			if !k {
				return nil, fmt.Errorf("uninitialized memory read at %#x/%d", address, count)
			}
		}
	}
	return append([]byte(nil), s.data[offset:offset+count]...), nil
}

func (m *Memory) Known(address uint64, count int) ([]bool, error) {
	s, offset, err := m.locate(address, count)
	if err != nil {
		return nil, err
	}
	return append([]bool(nil), s.known[offset:offset+count]...), nil
}

// WriteKnown preserves each byte's initializedness; the inputs are copied.
func (m *Memory) WriteKnown(address uint64, data []byte, known []bool) error {
	if len(data) != len(known) {
		return fmt.Errorf("memory data/known length mismatch")
	}
	s, offset, err := m.locate(address, len(data))
	if err != nil {
		return err
	}
	if !s.writable {
		return fmt.Errorf("read-only memory write at %#x", address)
	}
	copy(s.data[offset:], data)
	copy(s.known[offset:], known)
	return nil
}

func (m *Memory) Write(address uint64, data []byte, known bool) error {
	mask := make([]bool, len(data))
	for i := range mask {
		mask[i] = known
	}
	return m.WriteKnown(address, data, mask)
}

func (m *Memory) readWord(address uint64, width int) (Word, error) {
	if !validWidth(width) {
		return Word{}, fmt.Errorf("invalid memory word width %d", width)
	}
	s, offset, err := m.locate(address, width/8)
	if err != nil {
		return Word{}, err
	}
	var w Word
	for i := 0; i < width/8; i++ {
		w.Value |= uint64(s.data[offset+i]) << (8 * i)
		if !s.known[offset+i] {
			w.Unknown |= uint64(0xff) << (8 * i)
		}
	}
	return w, nil
}

func (m *Memory) writeWord(address uint64, width int, w Word) error {
	if !validWidth(width) {
		return fmt.Errorf("invalid memory word width %d", width)
	}
	data, known := make([]byte, width/8), make([]bool, width/8)
	for i := range data {
		data[i] = byte(w.Value >> (8 * i))
		// Memory initializedness is byte-granular, as in the reviewed VM.
		known[i] = w.Unknown&(uint64(0xff)<<(8*i)) == 0
	}
	return m.WriteKnown(address, data, known)
}
