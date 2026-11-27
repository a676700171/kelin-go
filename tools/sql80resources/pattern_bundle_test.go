package sql80resources

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/tools/sql80gocore"
)

const patternTestROM = uint64(0x700000000)

// These programs test the wrapper boundary, never original LIKE semantics.
func patternTestStub(t *testing.T, lines ...string) *PatternBundle {
	t.Helper()
	code := make(map[uint64]sql80gocore.Instruction, len(lines))
	for i, line := range lines {
		address := patternEntry + uint64(4*i)
		fields := strings.Fields(line)
		if len(fields) == 0 {
			t.Fatal("empty synthetic instruction")
		}
		row := sql80gocore.Instruction{RVA: address, Length: 4, Op: strings.ToUpper(fields[0]), Intel: line}
		if strings.HasPrefix(row.Op, "J") {
			target, err := strconv.ParseUint(fields[len(fields)-1], 0, 64)
			if err != nil {
				t.Fatal(err)
			}
			row.RelativeTarget = &sql80gocore.RelativeTarget{RVA: target}
		}
		code[address] = row
	}
	return &PatternBundle{
		code: code,
		rom: []sql80gocore.MemorySegment{{
			Address: patternTestROM, Data: []byte{0x34, 0x12, 0, 0, 0, 0, 0, 0},
			Known: []bool{true, true, true, true, true, true, true, true},
		}},
	}
}

func patternTestClone(b *PatternBundle) *PatternBundle {
	if b == nil {
		return nil
	}
	copy := &PatternBundle{rom: slices.Clone(b.rom)}
	if b.code != nil {
		copy.code = make(map[uint64]sql80gocore.Instruction, len(b.code))
	}
	for address, row := range b.code {
		if row.RelativeTarget != nil {
			target := *row.RelativeTarget
			row.RelativeTarget = &target
		}
		copy.code[address] = row
	}
	for i := range copy.rom {
		copy.rom[i].Data = slices.Clone(copy.rom[i].Data)
		copy.rom[i].Known = slices.Clone(copy.rom[i].Known)
	}
	return copy
}

func patternTestCall(t *testing.T, b *PatternBundle, subject, pattern SQLText) (SQLTruth, sql80gocore.ConfluenceStats, error) {
	t.Helper()
	before := patternTestClone(b)
	subjectBefore := SQLText{Null: subject.Null, Units: slices.Clone(subject.Units)}
	patternBefore := SQLText{Null: pattern.Null, Units: slices.Clone(pattern.Units)}
	value, stats, err := b.invokePattern(subject, pattern)
	if !reflect.DeepEqual(before, b) || !reflect.DeepEqual(subjectBefore, subject) || !reflect.DeepEqual(patternBefore, pattern) {
		t.Fatal("wrapper changed caller inputs or shared ROM/code")
	}
	return value, stats, err
}

func patternTestInvocationError(t *testing.T, value SQLTruth, err error, stage string) {
	t.Helper()
	var invocation *InvocationError
	if err == nil || !errors.As(err, &invocation) || invocation.Stage != stage || value != SQLFalse {
		t.Fatalf("expected explicit %s error, not a successful false: value=%v error=%v", stage, value, err)
	}
}

// Each failed comparison returns zero, making argument inversion observable.
func patternTestSpy(t *testing.T, subject, pattern []uint16) *PatternBundle {
	t.Helper()
	checks := []string{
		fmt.Sprintf("cmp rcx, %#x", patternObject),
		fmt.Sprintf("cmp rdx, %#x", patternAddress),
		fmt.Sprintf("cmp r9, %#x", patternSubject),
		fmt.Sprintf("cmp r8d, %d", len(pattern)),
		fmt.Sprintf("cmp dword ptr [rsp+0x28], %d", len(subject)),
	}
	for _, input := range []struct {
		address uint64
		units   []uint16
	}{{patternAddress, pattern}, {patternSubject, subject}} {
		for i, unit := range input.units {
			checks = append(checks, fmt.Sprintf("cmp word ptr [%#x], %d", input.address+uint64(2*i), unit))
		}
		if len(input.units) != 0 {
			checks = append(checks,
				fmt.Sprintf("cmp byte ptr [%#x], %d", input.address, byte(input.units[0])),
				fmt.Sprintf("cmp byte ptr [%#x], %d", input.address+1, byte(input.units[0]>>8)),
			)
		}
	}
	failure := patternEntry + uint64(4*(2*len(checks)+2))
	lines := make([]string, 0, 2*len(checks)+4)
	for _, check := range checks {
		lines = append(lines, check, fmt.Sprintf("jne %#x", failure))
	}
	lines = append(lines, "mov eax, 1", "ret", "mov eax, 0", "ret")
	return patternTestStub(t, lines...)
}

func TestPatternBundleEmbeddedIdentityAndExternalIndependence(t *testing.T) {
	const expected = "A6A58B1587FFFCFB54A65335A497741CAE47F088629098D8A5B34BED6F539A78"
	sum := sha256.Sum256(patternBundleBytes)
	if PatternBundleSHA256 != expected || !strings.EqualFold(hex.EncodeToString(sum[:]), expected) {
		t.Fatal("embedded pattern digest changed")
	}
	t.Chdir(t.TempDir())
	for _, name := range []string{
		"KELIN_SQL80_PATTERN_INPUT_FIXTURE", "KELIN_SQL80_PATTERN_INPUT_TAIL",
		"KELIN_SQL80_PATTERN_INPUT_SAFEMOVE", "KELIN_SQL80_PATTERN_INPUT_EXPANSION",
		"KELIN_SQL80_PATTERN_INPUT_REPORT", "KELIN_SQL80_PATTERN_INPUT_CASES",
	} {
		t.Setenv(name, "must-not-be-used-by-the-embedded-loader")
	}
	// A fresh load, as well as OnceValues, prevents caching from hiding I/O.
	fresh, err := loadPatternBundle(patternBundleBytes)
	if err != nil || fresh == nil || len(fresh.code) != 4390 || len(fresh.rom) != 37 {
		t.Fatalf("self-contained resource unavailable: %v", err)
	}
	if _, ok := fresh.code[patternEntry]; !ok {
		t.Fatal("original entry missing")
	}
	if _, ok := fresh.code[patternStop]; ok {
		t.Fatal("stop unexpectedly executable")
	}
	for _, region := range fresh.rom {
		if region.Writable {
			t.Fatal("embedded ROM has write permission")
		}
	}
	first, err := OriginalPatternBundle()
	if err != nil || !reflect.DeepEqual(first, fresh) {
		t.Fatalf("embedded accessor differs from fresh loader: %v", err)
	}
	for range 4 {
		next, err := OriginalPatternBundle()
		if err != nil || next != first {
			t.Fatalf("validated shared resource identity changed: %v", err)
		}
	}
}

func TestPatternBundleDigestTamperingRejected(t *testing.T) {
	changed := slices.Clone(patternBundleBytes)
	changed[len(changed)/2] ^= 1
	for _, row := range []struct {
		name string
		raw  []byte
	}{
		{"missing", nil}, {"changed_byte", changed},
		{"truncated", patternBundleBytes[:len(patternBundleBytes)-1]},
		{"extra_whitespace", append(slices.Clone(patternBundleBytes), '\n')},
		{"oversized", bytes.Repeat([]byte{' '}, (8<<20)+1)},
	} {
		t.Run(row.name, func(t *testing.T) {
			bundle, err := loadPatternBundle(row.raw)
			var resource *ResourceError
			if bundle != nil || !errors.As(err, &resource) || resource.Stage != "pattern-digest" {
				t.Fatalf("damaged resource admitted: bundle=%v error=%v", bundle, err)
			}
		})
	}
}

func TestPatternBundleNullShortCircuit(t *testing.T) {
	for _, row := range []struct {
		name             string
		subject, pattern SQLText
	}{
		{"subject_null", SQLText{Null: true}, SQLText{Units: []uint16{'x'}}},
		{"pattern_null", SQLText{Units: []uint16{'x'}}, SQLText{Null: true}},
		{"both_null", SQLText{Null: true}, SQLText{Null: true}},
		{"null_empty_subject", SQLText{Units: []uint16{}}, SQLText{Null: true}},
		{"null_empty_pattern", SQLText{Null: true}, SQLText{Units: []uint16{}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			b := patternTestStub(t, "ud2")
			value, stats, err := patternTestCall(t, b, row.subject, row.pattern)
			if err != nil || value != SQLUnknown || stats != (sql80gocore.ConfluenceStats{}) {
				t.Fatalf("NULL wrapper entered execution or lost unknown: %v %+v %v", value, stats, err)
			}
		})
	}
}

func TestPatternBundleEmptyIsNotNull(t *testing.T) {
	for _, row := range []struct {
		name             string
		subject, pattern []uint16
	}{
		{"both_nil", nil, nil}, {"both_empty_slices", []uint16{}, []uint16{}},
		{"empty_subject", nil, []uint16{'x'}}, {"empty_pattern", []uint16{'x'}, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			b := patternTestSpy(t, row.subject, row.pattern)
			value, stats, err := patternTestCall(t, b, SQLText{Units: row.subject}, SQLText{Units: row.pattern})
			if err != nil || value != SQLTrue || stats.Leaves != 1 || stats.Steps == 0 {
				t.Fatalf("empty input was not forwarded to the synthetic program: %v %+v %v", value, stats, err)
			}
		})
	}
}

func TestPatternBundleRejectsNullCarryingUnits(t *testing.T) {
	for _, row := range []struct {
		name             string
		subject, pattern SQLText
	}{
		{"subject_value", SQLText{Null: true, Units: []uint16{'x'}}, SQLText{}},
		{"pattern_value", SQLText{}, SQLText{Null: true, Units: []uint16{'x'}}},
		{"subject_nul_unit", SQLText{Null: true, Units: []uint16{0}}, SQLText{}},
		{"pattern_nul_unit", SQLText{}, SQLText{Null: true, Units: []uint16{0}}},
		{"other_subject_null", SQLText{Null: true}, SQLText{Null: true, Units: []uint16{'x'}}},
		{"other_pattern_null", SQLText{Null: true, Units: []uint16{'x'}}, SQLText{Null: true}},
	} {
		t.Run(row.name, func(t *testing.T) {
			value, stats, err := patternTestCall(t, patternTestStub(t, "ud2"), row.subject, row.pattern)
			patternTestInvocationError(t, value, err, "pattern-input")
			if stats != (sql80gocore.ConfluenceStats{}) {
				t.Fatal("invalid NULL value entered execution")
			}
		})
	}
}

func TestPatternBundleAllocationBudgetCountsUnits(t *testing.T) {
	if PatternMaxUnits != 1024 {
		t.Fatal("allocation budget changed")
	}
	for _, row := range []struct {
		name                     string
		subjectSize, patternSize int
		otherNull                bool
		allowed                  bool
	}{
		{"subject_at_limit", 1024, 1, false, true},
		{"pattern_at_limit", 1, 1024, false, true},
		{"both_at_limit", 1024, 1024, false, true},
		{"subject_over_limit", 1025, 1, false, false},
		{"pattern_over_limit", 1, 1025, false, false},
		{"null_pattern_oversized_subject", 1025, 0, true, false},
		{"null_subject_oversized_pattern", 0, 1025, true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			subject := SQLText{Units: make([]uint16, row.subjectSize)}
			pattern := SQLText{Units: make([]uint16, row.patternSize)}
			if row.otherNull {
				subject.Null = row.subjectSize == 0
				pattern.Null = row.patternSize == 0
			}
			value, stats, err := patternTestCall(t, patternTestStub(t, "mov eax, 1", "ret"), subject, pattern)
			if row.allowed {
				if err != nil || value != SQLTrue || stats.Leaves != 1 {
					t.Fatalf("1024 units (2048 bytes) rejected: %v %+v %v", value, stats, err)
				}
			} else {
				patternTestInvocationError(t, value, err, "pattern-budget")
				if stats != (sql80gocore.ConfluenceStats{}) {
					t.Fatal("oversized input entered execution")
				}
			}
		})
	}
}

func TestPatternBundleUnitEncodingAndArgumentDirection(t *testing.T) {
	subject := []uint16{0x1234, ' ', 0, 'x', 0x00df}
	pattern := []uint16{0xabcd, '%', '_', '[', '\\', 0, 0xd800, 0xdc00}
	b := patternTestSpy(t, subject, pattern)
	value, _, err := patternTestCall(t, b, SQLText{Units: subject}, SQLText{Units: pattern})
	if err != nil || value != SQLTrue {
		t.Fatalf("subject/pattern pointers, unit counts or raw little-endian input changed: %v %v", value, err)
	}
	value, _, err = patternTestCall(t, b, SQLText{Units: pattern}, SQLText{Units: subject})
	if err != nil || value != SQLFalse {
		t.Fatalf("synthetic spy failed to distinguish reversed arguments: %v %v", value, err)
	}
}

func TestPatternBundleInputsHaveNoImplicitTerminator(t *testing.T) {
	for _, address := range []uint64{patternSubject, patternAddress} {
		t.Run(fmt.Sprintf("address_%x", address), func(t *testing.T) {
			b := patternTestStub(t, fmt.Sprintf("movzx eax, byte ptr [%#x]", address+2), "ret")
			value, _, err := patternTestCall(t, b, SQLText{Units: []uint16{'s'}}, SQLText{Units: []uint16{'p'}})
			patternTestInvocationError(t, value, err, "pattern-execution")
			if !strings.Contains(err.Error(), "unmapped memory access") {
				t.Fatalf("read beyond one unit unexpectedly mapped: %v", err)
			}
		})
	}
}

func TestPatternBundleRejectsMissingResources(t *testing.T) {
	for _, row := range []struct {
		name string
		b    *PatternBundle
	}{
		{"nil", nil}, {"empty", &PatternBundle{}},
		{"no_code", &PatternBundle{rom: patternTestStub(t, "ret").rom}},
		{"no_ROM", &PatternBundle{code: patternTestStub(t, "ret").code}},
	} {
		t.Run(row.name, func(t *testing.T) {
			value, stats, err := patternTestCall(t, row.b, SQLText{Null: true}, SQLText{})
			patternTestInvocationError(t, value, err, "pattern-resource")
			if stats != (sql80gocore.ConfluenceStats{}) {
				t.Fatal("invalid resource entered execution")
			}
		})
	}
}

func TestPatternBundleExecutionErrorsRemainErrors(t *testing.T) {
	original, err := OriginalPatternBundle()
	if err != nil {
		t.Fatal(err)
	}
	originalBefore := patternTestClone(original)
	missingEntry := patternTestClone(original)
	delete(missingEntry.code, patternEntry)
	badROM := patternTestStub(t, "mov eax, 1", "ret")
	badROM.rom[0].Known = nil
	for _, row := range []struct {
		name, stage, cause string
		b                  *PatternBundle
	}{
		{"deleted_original_entry", "pattern-execution", "mapped instruction boundary", missingEntry},
		{"unsupported_opcode", "pattern-execution", "unsupported original instruction", patternTestStub(t, "ud2")},
		{"unmapped_read", "pattern-execution", "unmapped memory access", patternTestStub(t, "mov eax, dword ptr [0x900000000]", "ret")},
		{"unknown_scalar", "pattern-execution", "terminal scalar is unknown", patternTestStub(t, fmt.Sprintf("mov eax, dword ptr [%#x]", patternScratch), "ret")},
		{"readonly_write", "pattern-execution", "read-only memory write", patternTestStub(t, fmt.Sprintf("mov byte ptr [%#x], 1", patternTestROM), "mov eax, 1", "ret")},
		{"ROM_mask_mismatch", "pattern-ROM", "memory data/known length mismatch", badROM},
	} {
		t.Run(row.name, func(t *testing.T) {
			value, _, err := patternTestCall(t, row.b, SQLText{Units: []uint16{'s'}}, SQLText{Units: []uint16{'p'}})
			patternTestInvocationError(t, value, err, row.stage)
			if !strings.Contains(err.Error(), row.cause) {
				t.Fatalf("different explicit failure: %v", err)
			}
			if row.stage == "pattern-execution" {
				var confluence *sql80gocore.ConfluenceError
				if !errors.As(err, &confluence) {
					t.Fatal("confluence cause was discarded")
				}
			}
		})
	}
	if !reflect.DeepEqual(originalBefore, original) {
		t.Fatal("error fixtures changed the original embedded bundle")
	}
}

func TestPatternBundlePublicLikeTruthAndErrors(t *testing.T) {
	for _, row := range []struct {
		name      string
		scalar    uint32
		expect    SQLTruth
		wantError bool
	}{
		{"false", 0, SQLFalse, false}, {"true", 1, SQLTrue, false},
		{"non_boolean_two", 2, SQLFalse, true}, {"non_boolean_max", 0xffffffff, SQLFalse, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			b := patternTestStub(t, fmt.Sprintf("mov eax, %d", row.scalar), "ret")
			value, err := b.Like(SQLText{}, SQLText{})
			if row.wantError {
				patternTestInvocationError(t, value, err, "pattern-result")
			} else if err != nil || value != row.expect {
				t.Fatalf("public truth mapping: %v %v", value, err)
			}
		})
	}
	b := patternTestStub(t, "ud2")
	value, err := b.Like(SQLText{Null: true}, SQLText{})
	if err != nil || value != SQLUnknown {
		t.Fatalf("public NULL wrapper mapping: %v %v", value, err)
	}
	value, err = b.Like(SQLText{}, SQLText{})
	patternTestInvocationError(t, value, err, "pattern-execution")
}

func TestPatternBundlePrivateWritesDoNotChangeInputsOrSharedResource(t *testing.T) {
	b := patternTestStub(t,
		fmt.Sprintf("mov dword ptr [%#x], 1", patternScratch),
		"mov dword ptr [rsp+0x60], 2",
		fmt.Sprintf("movzx eax, word ptr [%#x]", patternTestROM),
		"mov eax, 1", "ret",
	)
	subject := SQLText{Units: []uint16{'s', 0, 0xd800}}
	pattern := SQLText{Units: []uint16{'%', '\\'}}
	for range 3 {
		value, stats, err := patternTestCall(t, b, subject, pattern)
		if err != nil || value != SQLTrue || stats.Steps != 5 || stats.Leaves != 1 {
			t.Fatalf("synthetic private-write invocation: %v %+v %v", value, stats, err)
		}
	}
}
