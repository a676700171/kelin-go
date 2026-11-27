package sql80resources

import (
	"testing"
	"unicode/utf16"

	"kelin-go/tools/sql80gocore"
)

func TestPatternBundleASCIIContainsResults(t *testing.T) {
	bundle, err := OriginalPatternBundle()
	if err != nil {
		t.Fatal(err)
	}
	pattern := SQLText{Units: utf16.Encode([]rune("%kelin%"))}
	for _, tc := range []struct {
		name  string
		title string
		want  SQLTruth
	}{
		{"match-after-partial-prefixes", "sample kex kelix ke kelxx then kelin again", SQLTrue},
		{"absent-after-partial-prefixes", "sample kex kelix ke kelxx then kelim again", SQLFalse},
		{"match-after-nonmatching-prefix", "abcdefghijklmnopqrstuvwxyz abcdefghijklmnopqrstuvwxyz kelin", SQLTrue},
		{"absent-after-nonmatching-prefix", "abcdefghijklmnopqrstuvwxyz abcdefghijklmnopqrstuvwxyz", SQLFalse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			subject := SQLText{Units: utf16.Encode([]rune(tc.title))}
			got, err := bundle.Like(subject, pattern)
			if err != nil || got != tc.want {
				t.Fatalf("pinned title LIKE = %v, %v; want %v and no error", got, err, tc.want)
			}
		})
	}
}

func TestPatternBundlePinnedCDQESignExtension(t *testing.T) {
	const cdqePC uint64 = 0x1696b49
	bundle, err := OriginalPatternBundle()
	if err != nil {
		t.Fatal(err)
	}
	row, found := bundle.code[cdqePC]
	if !found || row.RVA != cdqePC || row.Op != "CDQE" || row.Intel != "cdqe" || row.Length != 2 {
		t.Fatal("pinned title LIKE CDQE row differs")
	}

	// Execute the decoded resource row itself. The independent LIKE checks
	// above exercise end-to-end matching but do not prove this row is reached.
	code := map[uint64]sql80gocore.Instruction{cdqePC: row}
	stop := cdqePC + row.Length

	for _, tc := range []struct {
		name string
		in   sql80gocore.Word
		want sql80gocore.Word
	}{
		{"negative", sql80gocore.Word{Value: 0xa5a5a5a580000001}, sql80gocore.Word{Value: 0xffffffff80000001}},
		{"unknown-sign-and-low", sql80gocore.Word{Value: 0xa5a5a5a580000001, Unknown: 0x80000001},
			sql80gocore.Word{Value: 0xffffffff80000001, Unknown: 0xffffffff80000001}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cpu, err := sql80gocore.NewMachine(sql80gocore.NewMemory(), code, patternImageBase, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := cpu.SetRegister("rax", tc.in.Value, tc.in.Unknown); err != nil {
				t.Fatal(err)
			}
			if err := cpu.RunUntil(cdqePC, stop, 1); err != nil {
				t.Fatal(err)
			}
			got, err := cpu.Register("rax")
			if err != nil || got != tc.want || cpu.PC != stop || cpu.Steps != 1 || cpu.Visited[cdqePC] != 1 {
				t.Fatalf("pinned CDQE returned %#v, %v; want %#v after exactly one step", got, err, tc.want)
			}
		})
	}
}
