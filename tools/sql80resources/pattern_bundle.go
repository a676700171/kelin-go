package sql80resources

import (
	"bytes"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"io"
	"sort"
	"strings"
	"sync"

	"kelin-go/tools/sql80gocore"
)

const PatternBundleSHA256 = "A6A58B1587FFFCFB54A65335A497741CAE47F088629098D8A5B34BED6F539A78"

//go:embed assets/original-pattern-bundle.json
var patternBundleBytes []byte

const (
	patternEntry      = uint64(0x10b3ffc)
	patternStop       = uint64(0xf00dbeef)
	patternImageBase  = uint64(0x1000000)
	patternStack      = uint64(0x100000000)
	patternStackBytes = uint64(131072)
	patternRSP        = uint64(0x100010008)
	patternObject     = uint64(0x400000000)
	patternAddress    = uint64(0x600000000)
	patternSubject    = uint64(0x600001000)
	patternScratch    = uint64(0x600002000)
	// Allocation budget, not a SQL type width or a claim of complete coverage.
	PatternMaxUnits = 1024
)

type patternPins struct {
	Fixture   string `json:"fixture"`
	Tail      string `json:"tail"`
	SafeMove  string `json:"safe_move"`
	Expansion string `json:"expansion"`
}

type patternManifest struct {
	SchemaVersion uint32           `json:"schema_version"`
	Source        string           `json:"source"`
	ImageBase     uint64           `json:"imagebase"`
	Entry         uint64           `json:"entry_rva"`
	Stop          uint64           `json:"stop"`
	Pins          patternPins      `json:"source_sha256"`
	Modules       []Module         `json:"modules"`
	Instructions  []InstructionRow `json:"instructions"`
	Regions       []ReadOnlyRegion `json:"regions"`
}

// PatternBundle is the fixed saved NVarChar/NVarChar, compatibility80 resource.
// It owns immutable instructions/ROM, not prior inputs, stack, or match results.
// Only three FILE expansion entries are present, not a complete live table.
type PatternBundle struct {
	code map[uint64]sql80gocore.Instruction
	rom  []sql80gocore.MemorySegment
}

var loadOriginalPattern = sync.OnceValues(func() (*PatternBundle, error) {
	return loadPatternBundle(patternBundleBytes)
})

// OriginalPatternBundle needs no external paths, native SQL, or environment.
// Loading it does not enable any repository or HTTP predicate.
func OriginalPatternBundle() (*PatternBundle, error) { return loadOriginalPattern() }

func loadPatternBundle(raw []byte) (*PatternBundle, error) {
	if len(raw) > 8<<20 || !strings.EqualFold(hash(raw), PatternBundleSHA256) {
		return nil, resourceError("pattern-digest", "pinned original pattern artifact differs")
	}
	unique := json.NewDecoder(bytes.NewReader(raw))
	unique.UseNumber()
	if err := uniqueJSONValue(unique, 0); err != nil {
		return nil, &ResourceError{"pattern-schema", err}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var f patternManifest
	if err := decoder.Decode(&f); err != nil {
		return nil, &ResourceError{"pattern-schema", err}
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, resourceError("pattern-schema", "trailing JSON")
	}
	if f.SchemaVersion != 1 || f.Source != "original-sql80-pattern-projection" || f.ImageBase != patternImageBase || f.Entry != patternEntry || f.Stop != patternStop || len(f.Instructions) != 4390 || len(f.Regions) != 37 {
		return nil, resourceError("pattern-profile", "saved resource profile or membership differs")
	}
	if f.Pins != (patternPins{
		"C7A06881AC31EA51EC3C8D107FB3C87B81DD78B7B6E4B508586F7E9FEE7174EF",
		"5EDD782DC053863E49D5BA26D2C0ABCE14FD6074DF916B6D75B2DA4CA33A0823",
		"75935F17DF323770C694D1921435CEBAAC3DEA8DB4731EC642896035DA327835",
		"FFC5E25E3062AE9019086641E4166CD46D04B5BA3A85CA38BEACC3FAC111BB46",
	}) || len(f.Modules) != 2 || f.Modules[0] != (Module{SQLServerModule, "15EAAB9F0B0D778499F07F5C0DD48E814319EA731763128E8EB5D1AFE50C7111", "original-module", 0}) || f.Modules[1] != (Module{CRTModule, "9057122257152E2C5CBAD85172AFE9E305171671DFE93DBEEA0220A2176D4C0C", "original-module", 0x10000000}) {
		return nil, resourceError("pattern-source", "original module/fixture pins differ")
	}
	code := make(map[uint64]sql80gocore.Instruction, len(f.Instructions))
	sort.Slice(f.Instructions, func(i, j int) bool { return f.Instructions[i].RVA < f.Instructions[j].RVA })
	var previousEnd uint64
	for _, row := range f.Instructions {
		bias := uint64(0)
		if row.Module == CRTModule {
			bias = 0x10000000
		}
		encoded, err := hex.DecodeString(row.Bytes)
		// The captured CRT memmove includes two original LOCK OR fences. The
		// existing scalar loader does not need this prefix; leave it unchanged.
		opcodeMatches := matchingOpcode(row.Op, row.Intel) || (row.Module == CRTModule && row.Op == "OR" && row.Intel == "lock or byte ptr [rsp], 0x0" && row.Bytes == "F0800C2400")
		if (row.Module != SQLServerModule && row.Module != CRTModule) || row.Source != "original-decoded-row" || row.ModuleRVA > ^uint64(0)-bias || row.RVA != row.ModuleRVA+bias || row.Length == 0 || row.Length > 15 || row.RVA > ^uint64(0)-row.Length || row.RVA < previousEnd || err != nil || uint64(len(encoded)) != row.Length || !opcodeMatches {
			return nil, resourceError("pattern-code", "original instruction metadata/boundaries differ")
		}
		previousEnd = row.RVA + row.Length
		code[row.RVA] = sql80gocore.Instruction{RVA: row.RVA, Length: row.Length, Op: row.Op, Intel: row.Intel, RelativeTarget: row.RelativeTarget}
	}
	if _, ok := code[patternEntry]; !ok {
		return nil, resourceError("pattern-entry", "entry not mapped")
	}
	if _, ok := code[patternStop]; ok {
		return nil, resourceError("pattern-entry", "stop must not be executable")
	}
	memory := sql80gocore.NewMemory()
	for _, row := range f.Regions {
		data, dataErr := hex.DecodeString(row.RawHex)
		mask, maskErr := hex.DecodeString(row.KnownHex)
		if row.Writable || (row.Source != "saved-initialized-region" && row.Source != "pe-file-fixture" && row.Source != "explicit-crt-import-relocation") || row.Bytes == 0 || dataErr != nil || maskErr != nil || uint64(len(data)) != row.Bytes || len(mask) != len(data) || !strings.EqualFold(hash(data), row.SHA256) || !strings.EqualFold(hash(mask), row.KnownSHA256) {
			return nil, resourceError("pattern-ROM", "readonly region extent/source/hash differs")
		}
		known := make([]bool, len(mask))
		for i, value := range mask {
			if value > 1 {
				return nil, resourceError("pattern-ROM", "invalid known mask")
			}
			known[i] = value == 1
		}
		if err := memory.AddKnown(row.Address, data, false, known); err != nil {
			return nil, &ResourceError{"pattern-ROM", err}
		}
	}
	rom := memory.Snapshot()
	// Prove the maximum private allocations cannot hide a borrowed ROM segment.
	for _, region := range []struct{ address, size uint64 }{
		{patternStack, patternStackBytes}, {patternAddress, 2 * PatternMaxUnits},
		{patternSubject, 2 * PatternMaxUnits}, {patternScratch, 200*PatternMaxUnits + 50},
	} {
		if err := memory.Add(region.address, make([]byte, int(region.size)), true, false); err != nil {
			return nil, &ResourceError{"pattern-allocation", err}
		}
	}
	return &PatternBundle{code: code, rom: rom}, nil
}
