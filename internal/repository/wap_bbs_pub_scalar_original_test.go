package repository

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const bbsPubScalarOriginalRawSHA256 = "078229C37B45932E774401B26D11FE0266D24B8782BCE3348601C5437CF63E05"
const bbsPubScalarOriginalBinarySHA256 = "BB4B3BC326D2E5B1A1F9FFE423BC34137002822827C91164BA1ADDF52639EAF9"
const bbsPubScalarOriginalStorageSHA256 = "16EA62FFE83A2FD76C43B1B317C4A25069944D7A55756FE460B8078C90EE608C"

type bbsPubScalarOriginalProfile struct {
	Name       string `json:"name"`
	SQLType    string `json:"sql_type"`
	Bytes      int    `json:"max_length_bytes"`
	Units      int    `json:"max_utf16_units"`
	Collation  string `json:"collation"`
	Nullable   bool   `json:"nullable"`
	ANSIPadded bool   `json:"ansi_padded"`
}

type bbsPubScalarOriginalReceipt struct {
	Version       int                           `json:"version"`
	Identity      string                        `json:"identity"`
	ProcedureSHA  string                        `json:"procedure_definition_sha256_utf8"`
	BeforeCount   string                        `json:"source_before_count"`
	AfterCount    string                        `json:"source_after_count"`
	BeforeWitness string                        `json:"source_before_witness_sha256"`
	AfterWitness  string                        `json:"source_after_witness_sha256"`
	SameSession   bool                          `json:"same_session_verified"`
	Removed       bool                          `json:"temporary_fixture_removed"`
	Absent        bool                          `json:"independent_physical_fixture_absent"`
	SourceProfile bbsPubScalarOriginalProfile   `json:"source_book_pub_profile"`
	BeforeProfile []bbsPubScalarOriginalProfile `json:"fixture_profiles_before"`
	AfterProfile  []bbsPubScalarOriginalProfile `json:"fixture_profiles_after"`
	FreezeCount   int                           `json:"protected_freeze_count"`
	Freezes       []struct {
		Path string `json:"path"`
		SHA  string `json:"sha256"`
	} `json:"protected_freezes"`
	First         int    `json:"unit_first"`
	Last          int    `json:"unit_last"`
	Units         int    `json:"unit_count"`
	Contexts      int    `json:"stored_context_count"`
	StoredCount   int    `json:"stored_context_observation_count"`
	RawVerified   bool   `json:"stored_raw_utf16_verified"`
	StorageSHA    string `json:"storage_sha256_le"`
	Rows          int    `json:"observation_row_count"`
	FlagCount     int    `json:"flag_count"`
	Comparisons   int    `json:"comparison_count"`
	TrueCounts    []int  `json:"true_counts"`
	Disagreements int    `json:"context_disagreement_unit_count"`
	BinaryFile    string `json:"binary_file"`
	ByteOrder     string `json:"binary_byte_order"`
	BytesPerUnit  int    `json:"binary_bytes_per_unit"`
	BinaryBytes   int    `json:"binary_byte_count"`
	BinarySHA     string `json:"binary_sha256"`
	ReservedZero  bool   `json:"reserved_bits_verified_zero"`
	Flags         []struct {
		Bit      int      `json:"bit"`
		Mask     string   `json:"mask"`
		Context  string   `json:"context"`
		Template string   `json:"stored_utf16_template"`
		SQLType  string   `json:"literal_sql_type"`
		Literal  []uint16 `json:"literal_utf16"`
	} `json:"flags"`
	Literals []struct {
		Ordinal int      `json:"ordinal"`
		Name    string   `json:"name"`
		SQLType string   `json:"sql_type"`
		UTF16   []uint16 `json:"utf16"`
		Bytes   int      `json:"byte_count"`
		Hex     string   `json:"bytes_hex"`
	} `json:"literal_evidence"`
}

// Original evidence only: this does not implement SQL80/MySQL comparison,
// infer supplementary composition, or enable a production pub predicate.
func TestWAPBBSPubScalarOriginalCompleteEvidence(t *testing.T) {
	raw, err := os.ReadFile("testdata/sql_wap_bbs_pub_scalar_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("testdata/sql_wap_bbs_pub_scalar_v1.bin")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != bbsPubScalarOriginalRawSHA256 || fmt.Sprintf("%X", sha256.Sum256(data)) != bbsPubScalarOriginalBinarySHA256 {
		t.Fatal("original scalar raw/binary differs from both fresh native pins")
	}
	var f bbsPubScalarOriginalReceipt
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Version != 1 || f.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" || f.ProcedureSHA != bbsSearchFalseProcedureSHA256 || f.BeforeCount != "0" || f.AfterCount != "0" || f.BeforeWitness != "5FE29B711D871778E77B5CA4D74933918B30FA88F417437260421F65625A15C1" || f.AfterWitness != f.BeforeWitness || !f.SameSession || !f.Removed || !f.Absent {
		t.Fatal("original SQL80 complete source/owned same-session cleanup witness changed")
	}
	profile := bbsPubScalarOriginalProfile{Name: "book_pub", SQLType: "nvarchar", Bytes: 100, Units: 50, Collation: "Chinese_PRC_CI_AS", Nullable: true, ANSIPadded: true}
	if f.SourceProfile != profile || len(f.BeforeProfile) != 4 || !reflect.DeepEqual(f.BeforeProfile, f.AfterProfile) {
		t.Fatal("original nullable raw NVARCHAR50 storage profile changed")
	}
	for i, name := range []string{"book_pub", "pub_prefix", "pub_infix", "pub_suffix"} {
		profile.Name = name
		if f.BeforeProfile[i] != profile {
			t.Fatal("original scalar stored context profile differs", name)
		}
	}
	if f.First != 0 || f.Last != 65535 || f.Units != 65536 || f.Rows != 65536 || f.Contexts != 4 || f.StoredCount != 262144 || !f.RawVerified || f.StorageSHA != bbsPubScalarOriginalStorageSHA256 || f.FlagCount != 22 || len(f.Flags) != 22 || f.Comparisons != 1441792 || len(f.TrueCounts) != 22 || f.Disagreements != 3 || f.BinaryFile != "receipt.flags.bin" || f.ByteOrder != "little-endian" || f.BytesPerUnit != 4 || f.BinaryBytes != 262144 || len(data) != 262144 || f.BinarySHA != bbsPubScalarOriginalBinarySHA256 || !f.ReservedZero {
		t.Fatal("original complete 65536-unit/4-context/22-bit metadata differs")
	}
	// New evidence files may be added, but none of the 226 protected files
	// witnessed during the original capture may be replaced or removed.
	if f.FreezeCount != 226 || len(f.Freezes) != 226 {
		t.Fatal("original complete protected freeze ledger missing")
	}
	seen := make(map[string]bool)
	for _, old := range f.Freezes {
		name := filepath.FromSlash(old.Path)
		if old.Path == "" || seen[old.Path] || filepath.IsAbs(name) || filepath.Clean(name) != name || strings.HasPrefix(old.Path, "../") || (!strings.HasPrefix(old.Path, "internal/") && !strings.HasPrefix(old.Path, "tools/")) {
			t.Fatal("original protected freeze path ledger differs", old.Path)
		}
		seen[old.Path] = true
		original, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil || fmt.Sprintf("%X", sha256.Sum256(original)) != old.SHA {
			t.Fatal("existing original frozen evidence changed", old.Path, err)
		}
	}
	literalNames := []string{"plus", "minus", "zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "space", "HT", "LF", "VT", "FF", "CR", "empty"}
	literals := [][]uint16{{43}, {45}, {48}, {49}, {50}, {51}, {52}, {53}, {54}, {55}, {56}, {57}, {32}, {9}, {10}, {11}, {12}, {13}, {}}
	if len(f.Literals) != 19 {
		t.Fatal("original single-unit non-N literal evidence missing")
	}
	for i, literal := range f.Literals {
		encoded := make([]byte, len(literals[i]))
		for j, unit := range literals[i] {
			encoded[j] = byte(unit)
		}
		if literal.Ordinal != i || literal.Name != literalNames[i] || literal.SQLType != "varchar" || !slices.Equal(literal.UTF16, literals[i]) || literal.Bytes != len(encoded) || literal.Hex != strings.ToUpper(hex.EncodeToString(encoded)) {
			t.Fatal("original non-N literal type/bytes/UTF16 differs", i)
		}
	}
	for i, flag := range f.Flags {
		context, template, literal := "", "[unit]", []uint16{49, 50}
		if i < 3 {
			context = []string{"prefix", "infix", "suffix"}[i]
			template = []string{"[unit,49,50]", "[49,unit,50]", "[49,50,unit]"}[i]
		} else {
			context, literal = "single-"+literalNames[i-3], literals[i-3]
		}
		if flag.Bit != i || flag.Mask != strconv.FormatUint(uint64(1)<<i, 10) || flag.Context != context || flag.Template != template || flag.SQLType != "varchar" || !slices.Equal(flag.Literal, literal) {
			t.Fatal("original independent equality bit manifest changed", i)
		}
	}
	counts := make([]int, 22)
	matchingUnits := make([][]uint16, 22)
	var disagreements []uint16
	storage := sha256.New()
	var stored [20]byte
	for unit := 0; unit < 65536; unit++ {
		flags := binary.LittleEndian.Uint32(data[unit*4 : unit*4+4])
		if flags&^uint32((1<<22)-1) != 0 {
			t.Fatal("reserved original scalar bits are nonzero", unit)
		}
		for bit := range counts {
			if flags&(uint32(1)<<bit) != 0 {
				counts[bit]++
				matchingUnits[bit] = append(matchingUnits[bit], uint16(unit))
			}
		}
		context := flags & 7
		if context != 0 && context != 7 {
			disagreements = append(disagreements, uint16(unit))
		}
		// Rebuild all 20 raw little-endian bytes independently, without rune
		// decoding that could replace an unpaired surrogate code unit.
		for i, value := range []uint16{uint16(unit), uint16(unit), 49, 50, 49, uint16(unit), 50, 49, 50, uint16(unit)} {
			binary.LittleEndian.PutUint16(stored[i*2:], value)
		}
		_, _ = storage.Write(stored[:])
	}
	wantCounts := []int{21228, 21229, 21231, 4, 2, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 21230, 1, 1, 1, 1, 1, 21230}
	if !slices.Equal(counts, wantCounts) || !slices.Equal(counts, f.TrueCounts) || !slices.Equal(disagreements, []uint16{0x0020, 0x0E4C, 0x3000}) || fmt.Sprintf("%X", storage.Sum(nil)) != bbsPubScalarOriginalStorageSHA256 {
		t.Fatal("complete native scalar bits/raw-storage/context ledger differs", counts, disagreements)
	}
	// Thai THANTHAKHAT is context-dependent: deleting every allegedly
	// ignorable unit cannot reproduce this prefix-false/infix/suffix-true row.
	if binary.LittleEndian.Uint32(data[0x0E4C*4:]) != 6 {
		t.Fatal("original Thai U+0E4C context-sensitive evidence lost")
	}
	for _, unit := range []int{0x0020, 0x3000} {
		if binary.LittleEndian.Uint32(data[unit*4:]) != 0x00208004 {
			t.Fatal("original pad-space versus contextual ignoring evidence lost", unit)
		}
	}
	for unit := 0xD800; unit <= 0xDFFF; unit++ {
		if binary.LittleEndian.Uint32(data[unit*4:]) != 0x00208007 {
			t.Fatal("original isolated surrogate-unit context/empty/space evidence lost", unit)
		}
	}
	// Isolated surrogate bits do not prove the behavior of surrogate pairs.
	// These are exact native single-unit equivalence sets, not a normalizer.
	sets := [][]uint16{
		{0x002B, 0x207A, 0x208A, 0xFF0B}, {0x002D, 0xFF0D},
		{0x0030, 0x2070, 0x2080, 0xFF10}, {0x0031, 0x00B9, 0x2081, 0xFF11},
		{0x0032, 0x00B2, 0x2082, 0xFF12}, {0x0033, 0x00B3, 0x2083, 0xFF13},
		{0x0034, 0x2074, 0x2084, 0xFF14}, {0x0035, 0x2075, 0x2085, 0xFF15},
		{0x0036, 0x2076, 0x2086, 0xFF16}, {0x0037, 0x2077, 0x2087, 0xFF17},
		{0x0038, 0x2078, 0x2088, 0xFF18}, {0x0039, 0x2079, 0x2089, 0xFF19},
	}
	for i, set := range sets {
		if !slices.Equal(matchingUnits[i+3], set) {
			t.Fatal("complete original plus/minus/digit single-unit equivalence changed", i, matchingUnits[i+3])
		}
	}
}
