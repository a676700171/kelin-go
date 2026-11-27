package repository

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// Exploration only: this file is excluded from production builds. A covered
// candidate domain is not a claim that arbitrary SQL80 sequences are solved.
// ASCII composition remains a candidate awaiting production-domain proof;
// the untouched native ledgers below only measure its observed agreement.
type bbsPubSequenceCandidateResult struct {
	known, null, equal bool
	reason             string
}

func bbsPubCandidateASCIIKey(value legacy.Text) (legacy.Text, bool) {
	key := make(legacy.Text, 0, len(value))
	for _, unit := range value {
		switch {
		case unit == 0:
			continue
		case unit >= 'A' && unit <= 'Z':
			key = append(key, unit+('a'-'A'))
		case unit >= ' ' && unit <= '~', unit >= '\t' && unit <= '\r':
			key = append(key, unit)
		default:
			return nil, false
		}
	}
	for len(key) > 0 && key[len(key)-1] == ' ' {
		key = key[:len(key)-1]
	}
	return key, true
}

func bbsPubSequenceCandidate(facts *bbsPubScalarFacts, stored, receivedLiteral legacy.Text) bbsPubSequenceCandidateResult {
	if stored == nil || receivedLiteral == nil {
		return bbsPubSequenceCandidateResult{known: true, null: true, reason: "SQL NULL"}
	}
	if facts == nil || len(stored) > 50 {
		return bbsPubSequenceCandidateResult{reason: "evidence or NVARCHAR50 domain unavailable"}
	}
	left, leftASCII := bbsPubCandidateASCIIKey(stored)
	right, rightASCII := bbsPubCandidateASCIIKey(receivedLiteral)
	if leftASCII && rightASCII {
		return bbsPubSequenceCandidateResult{known: true, equal: slices.Equal(left, right), reason: "printable ASCII, NUL, HT..CR candidate"}
	}
	if len(stored) == 1 {
		fact := facts.at(stored[0])
		if equal, known := fact.singleEqual(receivedLiteral); known {
			return bbsPubSequenceCandidateResult{known: true, equal: equal, reason: "exact original single-unit observation"}
		}
		if rightASCII {
			// Equality transitivity is used only for an isolated stored unit.
			// This does not substitute a unit inside a larger stored sequence.
			representatives := []legacy.Text{{}, {'+'}, {'-'}, {'0'}, {'1'}, {'2'}, {'3'}, {'4'}, {'5'}, {'6'}, {'7'}, {'8'}, {'9'}, {' '}, {'\t'}, {'\n'}, {'\v'}, {'\f'}, {'\r'}}
			for _, representative := range representatives {
				if equal, known := fact.singleEqual(representative); known && equal {
					key, _ := bbsPubCandidateASCIIKey(representative)
					return bbsPubSequenceCandidateResult{known: true, equal: slices.Equal(key, right), reason: "isolated original-equivalent ASCII representative"}
				}
			}
		}
	}
	return bbsPubSequenceCandidateResult{reason: "unproved Unicode sequence or literal domain"}
}

// These synthetic cases define the candidate, not independent native evidence.
func TestBBSPubSequenceCandidateDomainAndNull(t *testing.T) {
	facts, err := loadBBSPubScalarFacts()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name               string
		stored, literal    legacy.Text
		known, null, equal bool
	}{
		{"stored-null", nil, legacy.Text{'1'}, true, true, false},
		{"literal-null", legacy.Text{'1'}, nil, true, true, false},
		{"empty-not-null", legacy.Text{}, legacy.Text{}, true, false, true},
		{"ascii-case", legacy.Text{'A'}, legacy.Text{'a'}, true, false, true},
		{"raw-zero-preserved", legacy.Text{'0', '1'}, legacy.Text{'1'}, true, false, false},
		{"raw-sign-preserved", legacy.Text{'+', '1'}, legacy.Text{'1'}, true, false, false},
		{"space-padding-nul", legacy.Text{'1', ' ', 0}, legacy.Text{'1'}, true, false, true},
		{"embedded-nul", legacy.Text{'1', 0, '2'}, legacy.Text{'1', '2'}, true, false, true},
		{"literal-embedded-nul", legacy.Text{'1', '2'}, legacy.Text{'1', 0, '2'}, true, false, true},
		{"literal-numeric-shape-not-normalized", legacy.Text{'1', '2'}, legacy.Text{'+', '0', '0', '1', '2', 0}, true, false, false},
		{"leading-space", legacy.Text{' ', '1'}, legacy.Text{'1'}, true, false, false},
		{"HT-not-padding", legacy.Text{'1', '\t'}, legacy.Text{'1'}, true, false, false},
		{"single-width-one", legacy.Text{0xFF11}, legacy.Text{'1'}, true, false, true},
		{"single-width-one-vs-sign", legacy.Text{0xFF11}, legacy.Text{'+', '1'}, true, false, false},
		{"single-superscript-one", legacy.Text{0x00B9}, legacy.Text{'1'}, true, false, true},
		{"single-ignored-vs-number", legacy.Text{0x32B1}, legacy.Text{'3', '6'}, true, false, false},
		{"single-Thai-exact-false", legacy.Text{0x0E4C}, legacy.Text{'1'}, true, false, false},
		{"Thai-composition-unproved", legacy.Text{'1', 0x0E4C, '2'}, legacy.Text{'1', '2'}, false, false, false},
		{"ignored-Thai-anchor-unproved", legacy.Text{'1', 0, 0x0E4C, '2'}, legacy.Text{'1', '2'}, false, false, false},
		{"multi-width-unproved", legacy.Text{0xFF11, 0xFF12}, legacy.Text{'1', '2'}, false, false, false},
		{"accent-sequence-unproved", legacy.Text{'1', 0x0301}, legacy.Text{'1'}, false, false, false},
		{"supplementary-unproved", legacy.Text{'1', 0xD83D, 0xDE00}, legacy.Text{'1'}, false, false, false},
		{"other-single-vs-sequence-unproved", legacy.Text{0x2469}, legacy.Text{'1', '0'}, false, false, false},
		{"other-ASCII-control-unproved", legacy.Text{'1', 1}, legacy.Text{'1'}, false, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stored, literal := slices.Clone(c.stored), slices.Clone(c.literal)
			got := bbsPubSequenceCandidate(facts, stored, literal)
			if got.known != c.known || got.null != c.null || got.equal != c.equal || got.reason == "" {
				t.Fatal("candidate domain/SQL NULL result differs", got)
			}
			if !slices.Equal(stored, c.stored) || !slices.Equal(literal, c.literal) {
				t.Fatal("candidate mutated raw UTF16 input")
			}
		})
	}
	if got := bbsPubSequenceCandidate(nil, legacy.Text{'1'}, legacy.Text{'1'}); got.known || got.null || got.equal {
		t.Fatal("missing evidence enabled a candidate answer", got)
	}
}

type bbsPubCandidateLedger struct {
	total, known, unknown, mismatch, null            int
	knownTrue, knownFalse, unknownTrue, unknownFalse int
}

func (l *bbsPubCandidateLedger) check(t *testing.T, name string, got bbsPubSequenceCandidateResult, expected *int) {
	t.Helper()
	l.total++
	if !got.known {
		l.unknown++
		if got.null || got.equal {
			t.Errorf("%s: unknown candidate carries a SQL answer: %+v", name, got)
		}
		if expected == nil {
			t.Errorf("%s: known SQL NULL was marked unproved", name)
		} else if *expected == 1 {
			l.unknownTrue++
		} else {
			l.unknownFalse++
		}
		return
	}
	l.known++
	if got.null {
		l.null++
	} else if got.equal {
		l.knownTrue++
	} else {
		l.knownFalse++
	}
	if got.null != (expected == nil) || !got.null && got.equal != (*expected == 1) {
		l.mismatch++
		t.Errorf("%s: covered candidate differs from untouched original expectation: got=%+v expected=%v", name, got, expected)
	}
}

func (l bbsPubCandidateLedger) report(t *testing.T, name string, total int) {
	t.Helper()
	if l.total != total || l.known+l.unknown != total || l.null+l.knownTrue+l.knownFalse != l.known || l.unknownTrue+l.unknownFalse != l.unknown || l.mismatch != 0 {
		t.Errorf("%s: complete candidate/native accounting differs: %+v", name, l)
	}
	t.Logf("%s total=%d known=%d unknown=%d mismatch=%d SQL_NULL=%d known_true=%d known_false=%d unknown_native_true=%d unknown_native_false=%d", name, l.total, l.known, l.unknown, l.mismatch, l.null, l.knownTrue, l.knownFalse, l.unknownTrue, l.unknownFalse)
}

func TestBBSPubSequenceCandidateEntireUntouchedOriginalLedgers(t *testing.T) {
	facts, err := loadBBSPubScalarFacts()
	if err != nil {
		t.Fatal(err)
	}
	f := bbsSearchPubOriginalFixture(t)
	var pub bbsPubCandidateLedger
	for _, equality := range f.Equality {
		for _, pair := range equality.Pairs {
			pub.check(t, equality.Name+"/"+pair.Name, bbsPubSequenceCandidate(facts, pair.Stored, pair.Literal), pair.Equal)
		}
	}
	pub.report(t, "original-pub-matrix", 3186)
	var probes bbsPubCandidateLedger
	for i := range f.Probes {
		pair := &f.Probes[i]
		name := fmt.Sprintf("diagnostic-U%04X-ordinal-%d", pair.Unit, pair.Ordinal)
		probes.check(t, name, bbsPubSequenceCandidate(facts, pair.Stored, pair.Literal), &pair.Equal)
	}
	probes.report(t, "original-diagnostic-probe-matrix", 2608)

	raw, err := os.ReadFile("testdata/sql_wap_bbs_pub_sequence_v1.json")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "048E478D18903D560F9A508EC14A006809BFD72BBBA5E8F25BFB3C3157AB6664" {
		t.Fatal("independently frozen original sequence receipt changed", err)
	}
	var sequence struct {
		Version     int    `json:"version"`
		Identity    string `json:"identity"`
		Count       int    `json:"case_count"`
		RawStored   bool   `json:"raw_stored_utf16_verified"`
		RawLiteral  bool   `json:"raw_non_n_ascii_literal_verified"`
		Removed     bool   `json:"temporary_fixture_removed"`
		Independent bool   `json:"independent_physical_fixture_absent"`
		Cases       []struct {
			Input struct {
				Name string `json:"name"`
			} `json:"input"`
			Stored  legacy.Text `json:"stored_utf16"`
			Literal legacy.Text `json:"literal_utf16"`
			Equal   *int        `json:"sql_equal"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &sequence); err != nil || sequence.Version != 1 || sequence.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || sequence.Count != 144 || len(sequence.Cases) != 144 || !sequence.RawStored || !sequence.RawLiteral || !sequence.Removed || !sequence.Independent {
		t.Fatal("complete original sequence identity/storage/owned cleanup ledger differs", err)
	}
	var seq bbsPubCandidateLedger
	for _, c := range sequence.Cases {
		seq.check(t, c.Input.Name, bbsPubSequenceCandidate(facts, c.Stored, c.Literal), c.Equal)
	}
	seq.report(t, "original-sequence-matrix", 144)
	if pub.known == 0 || pub.unknown == 0 || seq.known == 0 || seq.unknown == 0 || pub.unknownTrue == 0 || seq.unknownTrue == 0 {
		t.Fatal("candidate ledger must expose both actual progress and unresolved true comparisons")
	}
}
