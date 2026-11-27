package sql80resources

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewOriginalBundleDistinctSearchMatrixObservations(t *testing.T) {
	bundlePath := os.Getenv("KELIN_SQL80_MATRIX_BUNDLE")
	matrixPath := os.Getenv("KELIN_SQL80_MATRIX_NATIVE")
	sequencePath := os.Getenv("KELIN_SQL80_MATRIX_CLOSED_SEQUENCE")
	if bundlePath == "" && matrixPath == "" && sequencePath == "" {
		t.Skip("explicit bundle, saved search matrix and closed sequence not supplied")
	}
	for _, path := range []string{bundlePath, matrixPath, sequencePath} {
		if !filepath.IsAbs(path) {
			t.Fatal("explicit absolute resource and native observation paths required")
		}
	}
	raw, err := os.ReadFile(bundlePath)
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := LoadBundle(raw, originalBundleSHA)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(matrixPath)
	if err != nil || !strings.EqualFold(hash(raw), "0F3525BD0EE944DDBFB40528E90EF7862A67117C22B2FD13412AF9F3CDA1F9C2") {
		t.Fatalf("independent search matrix changed: %v", err)
	}
	var matrix struct {
		Version    int    `json:"version"`
		Identity   string `json:"identity"`
		Culture    string `json:"culture"`
		Removed    bool   `json:"temporary_fixture_removed"`
		PairCount  int    `json:"equality_pair_count"`
		ProbeCount int    `json:"comparison_probe_case_count"`
		Equality   []struct {
			Name  string `json:"name"`
			Pairs []struct {
				Name    string   `json:"stored_name"`
				Stored  []uint16 `json:"stored_utf16"`
				Literal []uint16 `json:"literal_received_utf16"`
				SQL     *uint64  `json:"sql_equal"`
			} `json:"pairs"`
		} `json:"equality_cases"`
		Probes []struct {
			Stored  []uint16 `json:"stored_utf16"`
			Literal []uint16 `json:"literal_utf16"`
			SQL     uint64   `json:"sql_equal"`
		} `json:"comparison_probe_pairs"`
	}
	if err := json.Unmarshal(raw, &matrix); err != nil || matrix.Version != 1 ||
		matrix.Identity != "kelin_legacy_source|KELINLEGACY|Chinese_PRC_CI_AS|1|80" ||
		matrix.Culture != "zh-CN" || !matrix.Removed || matrix.PairCount != 3186 ||
		matrix.ProbeCount != 2608 || len(matrix.Equality) != 54 || len(matrix.Probes) != 2608 {
		t.Fatal("complete native search matrix identity/accounting differs", err)
	}
	raw, err = os.ReadFile(sequencePath)
	if err != nil || !strings.EqualFold(hash(raw), "048E478D18903D560F9A508EC14A006809BFD72BBBA5E8F25BFB3C3157AB6664") {
		t.Fatalf("closed native sequence changed: %v", err)
	}
	var sequence struct {
		Cases []struct {
			Stored  []uint16 `json:"stored_utf16"`
			Literal []uint16 `json:"literal_utf16"`
			SQL     *uint64  `json:"sql_equal"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &sequence); err != nil || len(sequence.Cases) != 144 {
		t.Fatal("closed observation membership differs", err)
	}
	key := func(left, right []uint16) string {
		return fmt.Sprintf("%t:%X|%t:%X", left == nil, encodeUnits(left), right == nil, encodeUnits(right))
	}
	truth := func(sql *uint64) SQLTruth {
		if sql == nil {
			return SQLUnknown
		}
		if *sql > 1 {
			t.Fatal("saved native truth outside NULL/0/1")
		}
		return SQLTruth(*sql)
	}
	// Track exact operands and NULL identity, never a normalized comparison key.
	// Deduplication affects test execution only, not the runtime comparator.
	seen := make(map[string]SQLTruth)
	for _, row := range sequence.Cases {
		k, expected := key(row.Stored, row.Literal), truth(row.SQL)
		if previous, ok := seen[k]; ok && previous != expected {
			t.Fatal("closed native observations conflict")
		}
		seen[k] = expected
	}
	closedDistinct := len(seen)
	total, repeated, executed := 0, 0, 0
	check := func(name string, left, right []uint16, expected SQLTruth) {
		total++
		k := key(left, right)
		if previous, ok := seen[k]; ok {
			if previous != expected {
				t.Fatal("independent saved observations conflict", name)
			}
			repeated++
			return
		}
		executed++
		if !t.Run(name, func(t *testing.T) {
			got, err := bundle.Equal(SQLText{Null: left == nil, Units: left}, SQLText{Null: right == nil, Units: right})
			if err != nil || got != expected {
				t.Fatalf("new distinct native operands truth=%d expected=%d: %v", got, expected, err)
			}
		}) {
			t.Fatalf("first uncertain invocation retained; total=%d repeated=%d attempted=%d", total, repeated, executed)
		}
		seen[k] = expected
	}
	for i, group := range matrix.Equality {
		for j, row := range group.Pairs {
			check(fmt.Sprintf("equality-%d-%d-%s-%s", i, j, group.Name, row.Name), row.Stored, row.Literal, truth(row.SQL))
		}
	}
	for i, row := range matrix.Probes {
		if row.SQL > 1 {
			t.Fatal("invalid saved diagnostic SQL truth", i)
		}
		check(fmt.Sprintf("probe-%d", i), row.Stored, row.Literal, SQLTruth(row.SQL))
	}
	if total != 5794 || executed == 0 || total != repeated+executed {
		t.Fatal("new distinct matrix accounting differs", total, repeated, executed)
	}
	t.Logf("native matrix rows=%d fresh distinct calls=%d duplicate/closed operands excluded=%d closed distinct=%d; no native SQL/Python/old CPU replay", total, executed, repeated, closedDistinct)
}
