package legacy

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"testing"
)

func TestSQLGUIDAgainstActualSQL2008Ordering(t *testing.T) {
	for _, fixture := range []struct{ path, hash string }{
		{"testdata/sql_guid_vectors.json", "C09E2100A0C93961BF373E9A5628ADEAD8CCC9E7186DEFF775FF75BED9CD49BB"},
		{"testdata/sql_guid_priority_vectors.json", "E6E5FF61CF1AF92378243777A39E4DA89BE1308A539CEB76B3AB41ED3A3062EA"},
	} {
		data, err := os.ReadFile(fixture.path)
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(data)
		if !bytes.EqualFold([]byte(hex.EncodeToString(hash[:])), []byte(fixture.hash)) {
			t.Fatal("native SQL GUID evidence changed")
		}
		var f struct {
			Pool       []string
			Order      []int
			ReadOnly   bool   `json:"read_only"`
			SourceHash string `json:"source_sha256"`
		}
		if json.Unmarshal(data, &f) != nil || len(f.Pool) != 512 || len(f.Order) != 512 || !f.ReadOnly || f.SourceHash != "5B7B8AEEC349654772314F9B2EDF1F80543587E60FACCB354335FA42A143EF35" {
			t.Fatal("native SQL GUID evidence shape differs")
		}
		pool, indices := make([]SQLGUID, len(f.Pool)), make([]int, len(f.Pool))
		for i, value := range f.Pool {
			b, err := hex.DecodeString(value)
			if err != nil || len(b) != 16 {
				t.Fatal("invalid native GUID encoding")
			}
			copy(pool[i][:], b)
			indices[i] = i
		}
		slices.SortFunc(indices, func(i, j int) int { return CompareSQLGUID(pool[i], pool[j]) })
		if !slices.Equal(indices, f.Order) {
			t.Fatal("GUID sort differs from actual SQL uniqueidentifier ORDER BY")
		}
		for a, i := range f.Order {
			for b, j := range f.Order {
				want := 0
				if a < b {
					want = -1
				} else if a > b {
					want = 1
				}
				if CompareSQLGUID(pool[i], pool[j]) != want {
					t.Fatal("native total ordering differs", a, b)
				}
			}
		}
	}
}

func TestSQLGUIDEntropyLayoutAndFailure(t *testing.T) {
	input := bytes.Repeat([]byte{255}, 16)
	g, err := NewSQLGUID(bytes.NewReader(input))
	if err != nil || g[7] != 0x4f || g[8] != 0xbf {
		t.Fatal("mixed-endian v4/variant bits differ", err)
	}
	for i, b := range g {
		if i != 7 && i != 8 && b != input[i] {
			t.Fatal("non-layout entropy byte modified")
		}
	}
	for _, n := range []int{0, 1, 15} {
		g, err := NewSQLGUID(bytes.NewReader(input[:n]))
		if g != (SQLGUID{}) || !(errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) {
			t.Fatal("entropy failure produced partial GUID or fallback", n, err)
		}
	}
	g, err = NewSQLGUID(nil)
	if err != nil || g[7]>>4 != 4 || g[8]&0xc0 != 0x80 {
		t.Fatal("production random GUID layout differs", err)
	}
}
