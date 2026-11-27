package legacy

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type sqlEncodingVectors struct {
	Encoding struct {
		TableHash        string `json:"table_sha256"`
		AllBytesHash     string `json:"all_units_bytes_sha256"`
		AllUTF16Hash     string `json:"all_units_roundtrip_utf16_sha256"`
		WireMatches      bool   `json:"sql_wire_matches"`
		RoundtripMatches bool   `json:"sql_roundtrip_matches"`
	} `json:"encoding"`
	Pairs []struct {
		ID      string   `json:"id"`
		Input   []uint16 `json:"right_utf16"`
		Varchar []uint16 `json:"varchar_utf16"`
		Hex     string   `json:"varchar_hex"`
	} `json:"pairs"`
}

func readSQLVectors(t *testing.T) sqlEncodingVectors {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "sql_semantics_vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(data)) != "C0FAE4DEEF97C42B312B6EBA9D10EBA263A3AAA8250F28DC4C0053590C08D548" {
		t.Fatal("original SQL vectors changed; do not rewrite expected results to pass tests")
	}
	var result sqlEncodingVectors
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Pairs) != 54 || !result.Encoding.WireMatches || !result.Encoding.RoundtripMatches {
		t.Fatal("incomplete original SQL vectors")
	}
	return result
}

func TestSQLVarCharCP936AgainstActualSQLServer(t *testing.T) {
	vectors := readSQLVectors(t)
	for _, v := range vectors.Pairs {
		t.Run(v.ID, func(t *testing.T) {
			encoded, err := EncodeSQLVarCharCP936(Text(v.Input))
			if err != nil || strings.ToUpper(hex.EncodeToString(encoded)) != v.Hex {
				t.Fatal("VarChar wire bytes differ", err)
			}
			got, err := SQLVarCharCP936(Text(v.Input))
			if err != nil || !slices.Equal([]uint16(got), v.Varchar) {
				t.Fatal("VarChar SQL roundtrip differs", err)
			}
		})
	}
}

func TestSQLCP936WholeUTF16Range(t *testing.T) {
	v := readSQLVectors(t)
	if got := fmt.Sprintf("%X", sha256.Sum256(sqlCP936Encoder)); got != "A8ED72664D728D541BF7D71C8E11F7C678E8B98E2F238300F1B4243A507788C9" || got != v.Encoding.TableHash {
		t.Fatal("verified CLR encoder table changed")
	}
	all := make(Text, 65536)
	for i := range all {
		all[i] = uint16(i)
	}
	encoded, err := EncodeSQLVarCharCP936(all)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(encoded)) != v.Encoding.AllBytesHash {
		t.Fatal("whole-range encoding differs from CLR", err)
	}
	decoded, err := SQLVarCharCP936(all)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, len(decoded)*2)
	for i, unit := range decoded {
		binary.LittleEndian.PutUint16(raw[i*2:], unit)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != v.Encoding.AllUTF16Hash {
		t.Fatal("whole-range decoding differs from CLR/SQL")
	}
}

func TestSQLCP936SurrogatesAndCorruptEvidence(t *testing.T) {
	for _, input := range []Text{{0xd800}, {0xdc00}, {0xd83d, 0xde00}, {0xd800, 'a', 0xdc00}} {
		got, err := EncodeSQLVarCharCP936(input)
		if err != nil {
			t.Fatal(err)
		}
		for i, unit := range input {
			want := byte('?')
			if unit == 'a' {
				want = 'a'
			}
			if got[i] != want {
				t.Fatal("surrogate fallback changed")
			}
		}
	}
	original := sqlCP936Encoder
	t.Cleanup(func() { sqlCP936Encoder = original })
	sqlCP936Encoder = nil
	if _, err := EncodeSQLVarCharCP936(Text{'a'}); err == nil {
		t.Fatal("missing table accepted")
	}
	sqlCP936Encoder = make([]byte, 65536*3)
	if _, err := EncodeSQLVarCharCP936(Text{'a'}); err == nil {
		t.Fatal("invalid cell accepted")
	}
}
