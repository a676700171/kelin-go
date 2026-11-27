package sql80resources

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"testing"
)

// These constructed resources exercise loader contracts, not SQL80 parity.
func syntheticManifest() Manifest {
	context, weights, cache := make([]byte, 328), make([]byte, 262144), make([]byte, 8)
	binary.LittleEndian.PutUint32(context, 0x804)
	binary.LittleEndian.PutUint64(context[8:], 0x510001000)
	binary.LittleEndian.PutUint64(cache, 0x510000000)
	region := func(address uint64, raw []byte) ReadOnlyRegion {
		known := make([]byte, len(raw))
		for i := range known {
			known[i] = 1
		}
		return ReadOnlyRegion{Address: address, Source: "synthetic-guard-region", RawHex: hex.EncodeToString(raw), KnownHex: hex.EncodeToString(known), Bytes: uint64(len(raw)), SHA256: hash(raw), KnownSHA256: hash(known)}
	}
	return Manifest{SchemaVersion: SchemaVersion, Source: SyntheticSource, ImageBase: 0x1000000,
		Modules:      []Module{{ID: SQLServerModule, SHA256: hash([]byte("synthetic-module")), Source: "synthetic-guard-module"}},
		Instructions: []InstructionRow{{RVA: ScalarEntry, Module: SQLServerModule, ModuleRVA: ScalarEntry, Source: "synthetic-guard-row", Length: 1, Bytes: "c3", Op: "RET", Intel: "ret"}},
		Regions:      []ReadOnlyRegion{region(0x510000000, context), region(0x510001000, weights), region(0x4200000, cache)},
		Profile:      Profile{Source: "saved-source-fixture", CID: 0xD024, LCID: 0x804, Flags: 0x20030001, Version: 2, ContextAddress: 0x510000000, WeightAddress: 0x510001000, CachePointerAddress: 0x4200000},
		ABI:          ScalarABI{EntryRVA: ScalarEntry, StackAddress: 0x100000000, StackBytes: 0x20000, EntryRSP: 0x100010008, Stop: 0xF00DBEEF, CIDAddress: 0x400000000, LeftAddress: 0x600000000, RightAddress: 0x600001000, RegisterFill: 0xA5A5A5A5A5A5A5A5, StepLimit: 1000, MaxLeftUnits: 50, MaxRightUnits: 1000, ReturnConvention: "signed-eax-minus-one-zero-one"}}
}

func loadTestManifest(t *testing.T, value Manifest) (*Bundle, error) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return LoadBundle(raw, hash(raw))
}

func TestNewSyntheticLoaderAcceptsDetachedExactROM(t *testing.T) {
	value := syntheticManifest()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := LoadBundle(raw, hash(raw))
	if err != nil {
		t.Fatal(err)
	}
	for i := range raw {
		raw[i] = 0
	}
	if bundle.Profile().CID != 0xD024 || len(bundle.rom) != 3 || bundle.rom[0].Writable {
		t.Fatal("detached profile/ROM differs")
	}
	if _, err := bundle.Equal(SQLText{}, SQLText{}); err == nil {
		t.Fatal("synthetic resource claimed scalar comparison")
	}
}

func TestNewLoaderRejectsExplicitDigestAndSchemaDrift(t *testing.T) {
	value := syntheticManifest()
	raw, _ := json.Marshal(value)
	if _, err := LoadBundle(raw, hash([]byte("different"))); err == nil {
		t.Fatal("wrong pin accepted")
	}
	value.SchemaVersion++
	if _, err := loadTestManifest(t, value); err == nil {
		t.Fatal("new schema accepted")
	}
	value = syntheticManifest()
	raw, _ = json.Marshal(value)
	duplicate := append([]byte(`{"schema_version":1,`), raw[1:]...)
	if _, err := LoadBundle(duplicate, hash(duplicate)); err == nil {
		t.Fatal("duplicate schema field accepted")
	}
}

func TestNewLoaderRejectsModuleAndInstructionMetadataDrift(t *testing.T) {
	for _, mutate := range []func(*Manifest){
		func(m *Manifest) { m.Modules[0].ID = "OTHER" },
		func(m *Manifest) { m.Instructions[0].Op = "MOV" },
		func(m *Manifest) { m.Instructions[0].Length = 2 },
		func(m *Manifest) { m.Instructions = append(m.Instructions, m.Instructions[0]) },
		func(m *Manifest) { m.ABI.EntryRVA++ },
		func(m *Manifest) { m.Instructions[0].Source = "unexpected-source" },
	} {
		value := syntheticManifest()
		mutate(&value)
		if _, err := loadTestManifest(t, value); err == nil {
			t.Fatal("module/instruction drift accepted")
		}
	}
}

func TestNewLoaderPreservesUnknownPaddingAndRejectsInvalidKnownBytes(t *testing.T) {
	value := syntheticManifest()
	row := &value.Regions[0]
	known, _ := hex.DecodeString(row.KnownHex)
	known[327] = 0
	row.KnownHex, row.KnownSHA256 = hex.EncodeToString(known), hash(known)
	bundle, err := loadTestManifest(t, value)
	if err != nil || bundle.rom[0].Known[327] {
		t.Fatal("unknown original padding discarded", err)
	}
	known[327] = 2
	row.KnownHex, row.KnownSHA256 = hex.EncodeToString(known), hash(known)
	if _, err := loadTestManifest(t, value); err == nil {
		t.Fatal("invalid per-byte known mask accepted")
	}
}

func TestNewLoaderRejectsROMProtectionOverlapAndPointerDrift(t *testing.T) {
	for _, mutate := range []func(*Manifest){
		func(m *Manifest) { m.Regions[0].Writable = true },
		func(m *Manifest) { m.Regions[2].Address = m.Regions[0].Address + 16 },
		func(m *Manifest) { m.Profile.WeightAddress++ },
		func(m *Manifest) { m.Profile.CachePointerAddress++ },
		func(m *Manifest) { m.ABI.CIDAddress = m.Profile.ContextAddress },
		func(m *Manifest) { m.Regions[0].SHA256 = hash([]byte("different")) },
	} {
		value := syntheticManifest()
		mutate(&value)
		if _, err := loadTestManifest(t, value); err == nil {
			t.Fatal("ROM/binding drift accepted")
		}
	}
}

func TestNewLoaderRejectsImplicitNativeProfileAndMissingFields(t *testing.T) {
	value := syntheticManifest()
	value.Profile.Source = "native-live"
	if _, err := loadTestManifest(t, value); err == nil {
		t.Fatal("native profile invented")
	}
	value = syntheticManifest()
	raw, _ := json.Marshal(value)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	delete(fields, "abi")
	raw, _ = json.Marshal(fields)
	if _, err := LoadBundle(raw, hash(raw)); err == nil {
		t.Fatal("implicit missing ABI accepted")
	}
}
