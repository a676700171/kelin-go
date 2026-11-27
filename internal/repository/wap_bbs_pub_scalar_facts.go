package repository

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"fmt"
	"sync"

	"kelin-go/internal/legacy"
)

// Exact original observations, not a normalizer or a sequence comparator.
// Embedding avoids any production dependency on .NET or the original database.
//
//go:embed testdata/sql_wap_bbs_pub_scalar_v1.bin
var bbsPubScalarEvidence []byte

const bbsPubScalarFactsSHA256 = "BB4B3BC326D2E5B1A1F9FFE423BC34137002822827C91164BA1ADDF52639EAF9"

type bbsPubScalarFacts struct{ bits [65536]uint32 }
type bbsPubScalarFact struct{ bits uint32 }

func newBBSPubScalarFacts(raw []byte) (*bbsPubScalarFacts, error) {
	if len(raw) != 65536*4 || fmt.Sprintf("%X", sha256.Sum256(raw)) != bbsPubScalarFactsSHA256 {
		return nil, bbsListPending("original SQL80 pub scalar evidence identity")
	}
	facts := &bbsPubScalarFacts{}
	for unit := range facts.bits {
		bits := binary.LittleEndian.Uint32(raw[unit*4:])
		if bits&^uint32((1<<22)-1) != 0 {
			return nil, bbsListPending("original SQL80 pub scalar evidence bits")
		}
		facts.bits[unit] = bits
	}
	return facts, nil
}

var bbsPubFactsOnce sync.Once
var bbsPubFacts *bbsPubScalarFacts
var bbsPubFactsError error

func loadBBSPubScalarFacts() (*bbsPubScalarFacts, error) {
	bbsPubFactsOnce.Do(func() { bbsPubFacts, bbsPubFactsError = newBBSPubScalarFacts(bbsPubScalarEvidence) })
	return bbsPubFacts, bbsPubFactsError
}

func (f *bbsPubScalarFacts) at(unit uint16) bbsPubScalarFact {
	return bbsPubScalarFact{bits: f.bits[unit]}
}

// The three bits apply only to [unit,1,2], [1,unit,2], [1,2,unit] vs '12'.
func (f bbsPubScalarFact) contexts12() (prefix, infix, suffix bool) {
	return f.bits&1 != 0, f.bits&2 != 0, f.bits&4 != 0
}

// known=false is not SQL FALSE. In particular no NUL literal or arbitrary
// sequence comparison is inferred from an observation against empty text.
func (f bbsPubScalarFact) singleEqual(literal legacy.Text) (equal, known bool) {
	bit := -1
	if literal != nil && len(literal) == 0 {
		bit = 21
	} else if len(literal) == 1 {
		switch unit := literal[0]; {
		case unit == '+':
			bit = 3
		case unit == '-':
			bit = 4
		case unit >= '0' && unit <= '9':
			bit = 5 + int(unit-'0')
		case unit == ' ':
			bit = 15
		case unit >= '\t' && unit <= '\r':
			bit = 16 + int(unit-'\t')
		}
	}
	if bit < 0 {
		return false, false
	}
	return f.bits&(uint32(1)<<bit) != 0, true
}
