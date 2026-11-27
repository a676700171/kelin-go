// Package sql80resources loads explicit pinned SQL80 resources without host I/O.
// Pinned exporters, not this loader, establish the bytes' original PE provenance.
package sql80resources

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"kelin-go/tools/sql80gocore"
)

const (
	SchemaVersion   = 1
	OriginalSource  = "original-sql80-scalar"
	SyntheticSource = "synthetic-loader-guard"
	SQLServerModule = "SQLSERVR"
	CRTModule       = "MSVCR80"
	ScalarEntry     = uint64(0x00560250)
)

type Module struct {
	ID       string `json:"id"`
	SHA256   string `json:"sha256"`
	Source   string `json:"source"`
	CodeBias uint64 `json:"code_bias"`
}

type InstructionRow struct {
	RVA            uint64                      `json:"rva"`
	Module         string                      `json:"module"`
	ModuleRVA      uint64                      `json:"module_rva"`
	Source         string                      `json:"source"`
	Length         uint64                      `json:"length"`
	Bytes          string                      `json:"bytes"`
	Op             string                      `json:"op"`
	Intel          string                      `json:"intel"`
	RelativeTarget *sql80gocore.RelativeTarget `json:"relative_target"`
}

type ReadOnlyRegion struct {
	Address     uint64 `json:"address"`
	Source      string `json:"source"`
	RawHex      string `json:"raw_hex"`
	KnownHex    string `json:"known_hex"`
	Bytes       uint64 `json:"bytes"`
	SHA256      string `json:"sha256"`
	KnownSHA256 string `json:"known_sha256"`
	Writable    bool   `json:"writable"`
}

// Flags and Version describe the caller-verified downstream profile. They are
// not substituted for the scalar ABI's length arguments or derived from text.
type Profile struct {
	Source              string `json:"source"`
	CID                 uint32 `json:"cid"`
	LCID                uint32 `json:"lcid"`
	Flags               uint32 `json:"flags"`
	Version             uint32 `json:"version"`
	ContextAddress      uint64 `json:"context_address"`
	WeightAddress       uint64 `json:"weight_address"`
	CachePointerAddress uint64 `json:"cache_pointer_address"`
}

type ScalarABI struct {
	EntryRVA         uint64 `json:"entry_rva"`
	StackAddress     uint64 `json:"stack_address"`
	StackBytes       uint64 `json:"stack_bytes"`
	EntryRSP         uint64 `json:"entry_rsp"`
	Stop             uint64 `json:"stop"`
	CIDAddress       uint64 `json:"cid_address"`
	LeftAddress      uint64 `json:"left_address"`
	RightAddress     uint64 `json:"right_address"`
	RegisterFill     uint64 `json:"register_fill"`
	StepLimit        uint64 `json:"step_limit"`
	MaxLeftUnits     uint64 `json:"max_left_units"`
	MaxRightUnits    uint64 `json:"max_right_units"`
	ReturnConvention string `json:"return_convention"`
}

type Manifest struct {
	SchemaVersion uint32           `json:"schema_version"`
	Source        string           `json:"source"`
	ImageBase     uint64           `json:"imagebase"`
	Modules       []Module         `json:"modules"`
	Instructions  []InstructionRow `json:"instructions"`
	Regions       []ReadOnlyRegion `json:"regions"`
	Profile       Profile          `json:"profile"`
	ABI           ScalarABI        `json:"abi"`
}

type ResourceError struct {
	Stage string
	Cause error
}

func (e *ResourceError) Error() string       { return "SQL80 resource " + e.Stage + ": " + e.Cause.Error() }
func (e *ResourceError) Unwrap() error       { return e.Cause }
func resourceError(stage, text string) error { return &ResourceError{stage, fmt.Errorf("%s", text)} }

// Bundle owns detached immutable ROM/code. A caller cannot mutate loaded state
// through its original JSON byte slice or through a Machine invocation.
type Bundle struct {
	source    string
	digest    string
	imageBase uint64
	profile   Profile
	abi       ScalarABI
	code      map[uint64]sql80gocore.Instruction
	rom       []sql80gocore.MemorySegment
}

func (b *Bundle) Digest() string {
	if b == nil {
		return ""
	}
	return b.digest
}
func (b *Bundle) Profile() Profile {
	if b == nil {
		return Profile{}
	}
	return b.profile
}
func hash(raw []byte) string { value := sha256.Sum256(raw); return hex.EncodeToString(value[:]) }
func validDigest(value string) bool {
	raw, err := hex.DecodeString(value)
	return err == nil && len(raw) == 32
}

func uniqueJSONValue(decoder *json.Decoder, depth int) error {
	if depth > 32 {
		return fmt.Errorf("JSON nesting exceeds resource schema")
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]bool)
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return err
			}
			name, ok := key.(string)
			if !ok || !canonicalJSONKey(name) || seen[name] {
				return fmt.Errorf("duplicate/noncanonical JSON field")
			}
			seen[name] = true
			if err := uniqueJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := uniqueJSONValue(decoder, depth+1); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("unexpected JSON delimiter")
	}
	_, err = decoder.Token()
	return err
}

func canonicalJSONKey(name string) bool {
	if name == "" {
		return false
	}
	for i := range name {
		b := name[i]
		if (b < 'a' || b > 'z') && (b < '0' || b > '9') && b != '_' {
			return false
		}
	}
	return true
}

func requiredFields(raw json.RawMessage, names ...string) error {
	var values map[string]json.RawMessage
	if err := json.Unmarshal(raw, &values); err != nil {
		return err
	}
	for _, name := range names {
		value, ok := values[name]
		if !ok || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return fmt.Errorf("missing non-null field %s", name)
		}
	}
	return nil
}

func decodeManifest(raw []byte) (Manifest, error) {
	var result Manifest
	unique := json.NewDecoder(bytes.NewReader(raw))
	unique.UseNumber()
	if err := uniqueJSONValue(unique, 0); err != nil {
		return result, err
	}
	if err := requiredFields(raw, "schema_version", "source", "imagebase", "modules", "instructions", "regions", "profile", "abi"); err != nil {
		return result, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return result, err
	}
	if err := requiredFields(fields["profile"], "source", "cid", "lcid", "flags", "version", "context_address", "weight_address", "cache_pointer_address"); err != nil {
		return result, err
	}
	if err := requiredFields(fields["abi"], "entry_rva", "stack_address", "stack_bytes", "entry_rsp", "stop", "cid_address", "left_address", "right_address", "register_fill", "step_limit", "max_left_units", "max_right_units", "return_convention"); err != nil {
		return result, err
	}
	for _, section := range []string{"modules", "instructions", "regions"} {
		var rows []json.RawMessage
		if err := json.Unmarshal(fields[section], &rows); err != nil {
			return result, err
		}
		for _, row := range rows {
			var names []string
			switch section {
			case "modules":
				names = []string{"id", "sha256", "source", "code_bias"}
			case "instructions":
				names = []string{"rva", "module", "module_rva", "source", "length", "bytes", "op", "intel"}
			case "regions":
				names = []string{"address", "source", "raw_hex", "known_hex", "bytes", "sha256", "known_sha256", "writable"}
			}
			if err := requiredFields(row, names...); err != nil {
				return result, err
			}
			if section == "instructions" {
				var fields map[string]json.RawMessage
				if err := json.Unmarshal(row, &fields); err != nil {
					return result, err
				}
				target, exists := fields["relative_target"]
				if !exists {
					return result, fmt.Errorf("missing nullable field relative_target")
				}
				if !bytes.Equal(bytes.TrimSpace(target), []byte("null")) {
					if err := requiredFields(target, "rva"); err != nil {
						return result, err
					}
				}
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		return result, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return result, fmt.Errorf("trailing JSON")
	}
	return result, nil
}

func matchingOpcode(op, intel string) bool {
	op = strings.ToUpper(op)
	text := strings.ToLower(strings.TrimSpace(intel))
	if op == "SCASW" {
		return text == "repne scasw word ptr [rdi]"
	}
	words := strings.Fields(text)
	if op == "NOP" && len(words) > 1 && words[0] == "data16" {
		return strings.Contains(text, "nop")
	}
	return len(words) != 0 && canonicalMnemonic(op) == canonicalMnemonic(words[0])
}

func canonicalMnemonic(value string) string {
	value = strings.ToUpper(value)
	for _, prefix := range []string{"CMOV", "SET", "J"} {
		if strings.HasPrefix(value, prefix) && value != "JMP" {
			condition := strings.TrimPrefix(value, prefix)
			switch condition {
			case "Z":
				condition = "E"
			case "NZ":
				condition = "NE"
			case "C", "NAE":
				condition = "B"
			case "NB", "NC":
				condition = "AE"
			case "NA":
				condition = "BE"
			case "NBE":
				condition = "A"
			case "NGE":
				condition = "L"
			case "NL":
				condition = "GE"
			case "NG":
				condition = "LE"
			case "NLE":
				condition = "G"
			}
			return prefix + condition
		}
	}
	return value
}

// LoadBundle verifies the supplied artifact digest and structure, not an
// executable on disk. Original bytes/opcode correspondence is an exporter pin.
func LoadBundle(raw []byte, expectedSHA256 string) (*Bundle, error) {
	if len(raw) == 0 || len(raw) > 64<<20 || !validDigest(expectedSHA256) || !strings.EqualFold(hash(raw), expectedSHA256) {
		return nil, resourceError("digest", "explicit bundle digest/extent differs")
	}
	manifest, err := decodeManifest(raw)
	if err != nil {
		return nil, &ResourceError{"schema", err}
	}
	if manifest.SchemaVersion != SchemaVersion || (manifest.Source != OriginalSource && manifest.Source != SyntheticSource) || manifest.ImageBase == 0 {
		return nil, resourceError("schema", "unsupported version/source/imagebase")
	}
	if len(manifest.Modules) > 2 || len(manifest.Instructions) > 32768 || len(manifest.Regions) > 256 {
		return nil, resourceError("budget", "module/instruction/ROM count exceeds loader budget")
	}
	modules := make(map[string]Module)
	for _, module := range manifest.Modules {
		if (module.ID != SQLServerModule && module.ID != CRTModule) || !validDigest(module.SHA256) {
			return nil, resourceError("module", "unrecognized module identity or digest")
		}
		expectedSource := "original-module"
		if manifest.Source == SyntheticSource {
			expectedSource = "synthetic-guard-module"
		}
		if module.Source != expectedSource || (module.ID == SQLServerModule && module.CodeBias != 0) {
			return nil, resourceError("module", "source enum or SQLServer RVA bias differs")
		}
		if _, exists := modules[module.ID]; exists {
			return nil, resourceError("module", "duplicate module")
		}
		modules[module.ID] = module
	}
	if _, ok := modules[SQLServerModule]; !ok {
		return nil, resourceError("module", "SQLServer module identity absent")
	}
	code := make(map[uint64]sql80gocore.Instruction)
	type interval struct{ start, end uint64 }
	var boundaries []interval
	for _, row := range manifest.Instructions {
		module, ok := modules[row.Module]
		opcode, err := hex.DecodeString(row.Bytes)
		expectedSource := "original-decoded-row"
		if manifest.Source == SyntheticSource {
			expectedSource = "synthetic-guard-row"
		}
		if !ok || row.Source != expectedSource || row.Length == 0 || row.Length > 15 || err != nil || uint64(len(opcode)) != row.Length || row.RVA > ^uint64(0)-row.Length || row.RVA > ^uint64(0)-manifest.ImageBase || row.ModuleRVA > ^uint64(0)-module.CodeBias || row.RVA != row.ModuleRVA+module.CodeBias || row.Op == "" || !matchingOpcode(row.Op, row.Intel) {
			return nil, resourceError("instruction", "row length/boundary/module/opcode metadata differs")
		}
		boundaries = append(boundaries, interval{row.RVA, row.RVA + row.Length})
		code[row.RVA] = sql80gocore.Instruction{RVA: row.RVA, Length: row.Length, Op: row.Op, Intel: row.Intel, RelativeTarget: row.RelativeTarget}
	}
	sort.Slice(boundaries, func(i, j int) bool { return boundaries[i].start < boundaries[j].start })
	for i := 1; i < len(boundaries); i++ {
		if boundaries[i].start < boundaries[i-1].end {
			return nil, resourceError("instruction", "overlapping instruction boundaries")
		}
	}
	if manifest.ABI.EntryRVA != ScalarEntry {
		return nil, resourceError("entry", "only original scalar entry 00560250 is admitted")
	}
	if row, ok := code[ScalarEntry]; !ok || row.RVA != ScalarEntry {
		return nil, resourceError("entry", "entry is not a mapped instruction boundary")
	}
	memory := sql80gocore.NewMemory()
	for _, row := range manifest.Regions {
		data, dataErr := hex.DecodeString(row.RawHex)
		mask, maskErr := hex.DecodeString(row.KnownHex)
		sourceOK := row.Source == "saved-initialized-region" || row.Source == "pe-file-fixture"
		if manifest.Source == SyntheticSource {
			sourceOK = row.Source == "synthetic-guard-region"
		}
		if !sourceOK || row.Writable || dataErr != nil || maskErr != nil || row.Bytes == 0 || uint64(len(data)) != row.Bytes || len(mask) != len(data) || !validDigest(row.SHA256) || !validDigest(row.KnownSHA256) || !strings.EqualFold(hash(data), row.SHA256) || !strings.EqualFold(hash(mask), row.KnownSHA256) {
			return nil, resourceError("ROM", "readonly extent/source/raw/known digest differs")
		}
		known := make([]bool, len(mask))
		for i, value := range mask {
			if value > 1 {
				return nil, resourceError("ROM", "known byte is not 0/1")
			}
			known[i] = value == 1
		}
		if err := memory.AddKnown(row.Address, data, false, known); err != nil {
			return nil, &ResourceError{"ROM", err}
		}
	}
	profile := manifest.Profile
	if profile.Source != "saved-source-fixture" || profile.Version > 255 || profile.ContextAddress == 0 || profile.WeightAddress == 0 || profile.CachePointerAddress == 0 {
		return nil, resourceError("profile", "explicit saved profile/binding is absent")
	}
	rom := memory.Snapshot()
	var context, weights bool
	for _, segment := range rom {
		if segment.Address == profile.ContextAddress && len(segment.Data) == 328 {
			context = true
		}
		if segment.Address == profile.WeightAddress && len(segment.Data) == 262144 {
			weights = true
		}
	}
	if !context || !weights {
		return nil, resourceError("profile", "original context328/weights262144 owned extents absent")
	}
	header, err := memory.Read(profile.ContextAddress, 4, false)
	if err != nil || binary.LittleEndian.Uint32(header) != profile.LCID {
		return nil, resourceError("profile", "known context LCID differs")
	}
	pointer, err := memory.Read(profile.ContextAddress+8, 8, false)
	if err != nil || binary.LittleEndian.Uint64(pointer) != profile.WeightAddress {
		return nil, resourceError("profile", "known context weight pointer differs")
	}
	pointer, err = memory.Read(profile.CachePointerAddress, 8, false)
	if err != nil || binary.LittleEndian.Uint64(pointer) != profile.ContextAddress {
		return nil, resourceError("profile", "known cache context pointer differs")
	}
	abi := manifest.ABI
	if abi.StackBytes < 0x100 || abi.StackBytes > 8<<20 || abi.StackAddress > ^uint64(0)-abi.StackBytes || abi.EntryRSP < abi.StackAddress || abi.EntryRSP > abi.StackAddress+abi.StackBytes-0x30 || abi.EntryRSP&15 != 8 || abi.Stop == 0 || abi.StepLimit == 0 || abi.StepLimit > 20000000 || abi.MaxLeftUnits == 0 || abi.MaxRightUnits == 0 || abi.MaxLeftUnits > 0x7FFFFFFF || abi.MaxRightUnits > 0x7FFFFFFF || abi.ReturnConvention != "signed-eax-minus-one-zero-one" || abi.CIDAddress == 0 || abi.LeftAddress == 0 || abi.RightAddress == 0 {
		return nil, resourceError("ABI", "explicit scalar stack/input/return/budget domain differs")
	}
	if _, exists := code[abi.Stop]; exists {
		return nil, resourceError("ABI", "stop sentinel is executable code")
	}
	// Validate maximum invocation address ownership without allocating inputs.
	dynamic := []interval{{abi.StackAddress, abi.StackAddress + abi.StackBytes}}
	for _, item := range []struct{ address, size uint64 }{{abi.CIDAddress, 4}, {abi.LeftAddress, abi.MaxLeftUnits * 2}, {abi.RightAddress, abi.MaxRightUnits * 2}} {
		if item.address > ^uint64(0)-item.size {
			return nil, resourceError("ABI", "input address overflow")
		}
		dynamic = append(dynamic, interval{item.address, item.address + item.size})
	}
	for i, item := range dynamic {
		for _, previous := range dynamic[:i] {
			if item.start < previous.end && previous.start < item.end {
				return nil, resourceError("ABI", "dynamic input/stack addresses overlap")
			}
		}
		for _, segment := range rom {
			if item.start < segment.Address+uint64(len(segment.Data)) && segment.Address < item.end {
				return nil, resourceError("ABI", "dynamic input/stack overlaps ROM")
			}
		}
	}
	return &Bundle{source: manifest.Source, digest: hash(raw), imageBase: manifest.ImageBase, profile: profile, abi: abi, code: code, rom: rom}, nil
}
