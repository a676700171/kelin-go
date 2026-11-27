package repository

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func TestOriginalWAPCountASCIIComparison(t *testing.T) {
	path := os.Getenv("KELIN_TEST_COUNT_SOURCE")
	if path == "" {
		t.Skip("requires captured original SQL Server collation evidence")
	}
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "97FA5A96903148BFDC7810664508F9BDF455D2E4067ADE294B7ADBD2C1D0EE08" {
		t.Fatal("original SQL comparison evidence changed", err)
	}
	var fixture struct {
		Audit struct {
			Comparison struct {
				Collation string
				Keys      []string
				Pairs     []struct {
					Left, Right int
					Equal       bool
				}
			} `json:"ascii_comparison"`
		}
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	c := fixture.Audit.Comparison
	if c.Collation != "Chinese_PRC_CI_AS" || len(c.Keys) != 84 || len(c.Pairs) != 7056 {
		t.Fatal("original SQL comparison grid is incomplete", len(c.Keys), len(c.Pairs))
	}
	for _, pair := range c.Pairs {
		if pair.Left < 0 || pair.Right < 0 || pair.Left >= len(c.Keys) || pair.Right >= len(c.Keys) {
			t.Fatal("original comparison grid index changed")
		}
		left, err := wapCountComparisonKey(c.Keys[pair.Left])
		if err != nil {
			t.Fatal(err)
		}
		right, err := wapCountComparisonKey(c.Keys[pair.Right])
		if err != nil || (left == right) != pair.Equal {
			t.Fatal("original ASCII case/space/punctuation equality differs", pair.Left, pair.Right, err)
		}
	}
}
