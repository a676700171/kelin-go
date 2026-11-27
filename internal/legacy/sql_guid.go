package legacy

import (
	"crypto/rand"
	"io"
)

// SQLGUID uses System.Guid.ToByteArray's mixed-endian layout, not UUID text order.
type SQLGUID [16]byte

// NewSQLGUID reproduces the observed SQL2008 NEWID v4 layout/distribution.
// SQL NEWID is OS-random; it is unrelated to the seeded FrameworkRandom API.
func NewSQLGUID(source io.Reader) (SQLGUID, error) {
	if source == nil {
		source = rand.Reader
	}
	var value SQLGUID
	if _, err := io.ReadFull(source, value[:]); err != nil {
		return SQLGUID{}, err
	}
	value[7] = value[7]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	return value, nil
}

// CompareSQLGUID preserves SQL uniqueidentifier ordering, whose leading
// comparison bytes are the final six bytes rather than the first GUID field.
func CompareSQLGUID(left, right SQLGUID) int {
	for _, index := range [...]int{10, 11, 12, 13, 14, 15, 8, 9, 6, 7, 4, 5, 0, 1, 2, 3} {
		if left[index] < right[index] {
			return -1
		}
		if left[index] > right[index] {
			return 1
		}
	}
	return 0
}
