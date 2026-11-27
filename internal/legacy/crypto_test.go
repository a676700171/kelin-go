package legacy

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
)

//go:embed testdata/csharp_vectors.json
var oracleJSON []byte

type oracle struct {
	MD5 []struct {
		Input, Expected string
	}
	Codec []struct {
		Input, Encoded, Decoded string
	}
	Numeric []struct {
		Input    string
		Expected bool
	}
}

func loadOracle(t *testing.T) oracle {
	t.Helper()
	var v oracle
	if err := json.Unmarshal(oracleJSON, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.MD5) != 8 || len(v.Codec) != 203 || len(v.Numeric) != 13 {
		t.Fatal("incomplete original-DLL fixture")
	}
	return v
}

func TestOriginalDLLMD5(t *testing.T) {
	for i, v := range loadOracle(t).MD5 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if got := MD5(v.Input); got != v.Expected {
				t.Fatalf("MD5 differs from original DLL: %q != %q", got, v.Expected)
			}
		})
	}
}

func TestOriginalDLLSIDCodec(t *testing.T) {
	for i, v := range loadOracle(t).Codec {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			got, err := EncodeSIDPayload(v.Input)
			if err != nil || got != v.Encoded {
				t.Fatalf("encode differs from DLL: %q != %q (%v)", got, v.Encoded, err)
			}
			decoded, err := DecodeSIDPayload(v.Encoded)
			if err != nil || decoded != v.Decoded {
				t.Fatalf("decode differs from DLL: %q != %q (%v)", decoded, v.Decoded, err)
			}
		})
	}
}

func TestOriginalDLLNumeric(t *testing.T) {
	for i, v := range loadOracle(t).Numeric {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if _, got := ParseNumeric(v.Input); got != v.Expected {
				t.Fatalf("numeric differs from DLL for %q", v.Input)
			}
		})
	}
}

func TestMemberAndAdminAreDifferent(t *testing.T) {
	if !WAPPasswordMatches("Pass", "pASS") || AdminPasswordMatches("Pass", "pASS") {
		t.Fatal("plaintext member and digest-only admin rules were conflated")
	}
	if !WAPPasswordMatches(MD5("secret"), "secret") || !AdminPasswordMatches(MD5("secret"), "secret") {
		t.Fatal("legacy digest password rejected")
	}
}

func TestLegacySubstringBoundaryIsNotSilentlyFixed(t *testing.T) {
	for _, stored := range []string{"", "abc", "abcde"} {
		if _, err := WAPSessionDigest(1001, stored); !errors.Is(err, ErrLegacySubstring) {
			t.Fatalf("expected original bounds failure for %q", stored)
		}
	}
	for _, stored := range []string{"abcd", "abcdef", "abcdef0123456789"} {
		got, err := WAPSessionDigest(1001, stored)
		n := 4
		if len(stored) >= 5 {
			n = 6
		}
		if err != nil || got != MD5("1001"+stored[:n]) {
			t.Fatalf("wrong SID digest for %q", stored)
		}
	}
}

func TestInvalidSIDDoesNotPanic(t *testing.T) {
	for _, s := range []string{"", "x", "9", "\u4e2d\u6587"} {
		if _, err := DecodeSIDPayload(s); err == nil {
			t.Errorf("accepted out-of-domain SID: %q", s)
		}
	}
}
