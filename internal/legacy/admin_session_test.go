package legacy

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"
)

func adminSessionFixture(t *testing.T) struct {
	Encodings []struct {
		Bytes string `json:"bytes"`
		ID    string `json:"id"`
	} `json:"encodings"`
	Randoms []struct {
		Seed   int32    `json:"seed"`
		Digits []int    `json:"digits"`
		Codes  []string `json:"codes"`
	} `json:"randoms"`
	Validation []struct {
		ID    string `json:"id"`
		Valid bool   `json:"valid"`
	} `json:"validation"`
	Generated struct {
		Count           int `json:"count"`
		Valid           int `json:"valid"`
		CorrectLength   int `json:"correct_length"`
		CorrectAlphabet int `json:"correct_alphabet"`
	} `json:"generated"`
} {
	t.Helper()
	data, err := os.ReadFile("testdata/csharp_admin_session.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Encodings []struct {
			Bytes string `json:"bytes"`
			ID    string `json:"id"`
		} `json:"encodings"`
		Randoms []struct {
			Seed   int32    `json:"seed"`
			Digits []int    `json:"digits"`
			Codes  []string `json:"codes"`
		} `json:"randoms"`
		Validation []struct {
			ID    string `json:"id"`
			Valid bool   `json:"valid"`
		} `json:"validation"`
		Generated struct {
			Count           int `json:"count"`
			Valid           int `json:"valid"`
			CorrectLength   int `json:"correct_length"`
			CorrectAlphabet int `json:"correct_alphabet"`
		} `json:"generated"`
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture
}

func TestASPNETSessionIDAgainstOriginalFramework(t *testing.T) {
	fixture := adminSessionFixture(t)
	if len(fixture.Encodings) != 5 || len(fixture.Validation) != 9 {
		t.Fatal("incomplete ASP.NET SessionId vectors")
	}
	if fixture.Generated.Count != 64 || fixture.Generated.Valid != 64 || fixture.Generated.CorrectLength != 64 || fixture.Generated.CorrectAlphabet != 64 {
		t.Fatal("original generated SessionId profile changed")
	}
	for _, c := range fixture.Encodings {
		source, err := hex.DecodeString(c.Bytes)
		if err != nil {
			t.Fatal(err)
		}
		got, err := EncodeASPNETSessionID(source)
		if err != nil || got != c.ID {
			t.Fatalf("encode %s: %q %v", c.Bytes, got, err)
		}
		if !ValidASPNETSessionID(got) {
			t.Fatal("encoded original session ID was rejected")
		}
	}
	for _, c := range fixture.Validation {
		if got := ValidASPNETSessionID(c.ID); got != c.Valid {
			t.Fatalf("validate %q: %t != %t", c.ID, got, c.Valid)
		}
	}
	if _, err := EncodeASPNETSessionID(make([]byte, 14)); !errors.Is(err, ErrASPNETSessionIDBytes) {
		t.Fatal("invalid session entropy length accepted")
	}
	id, err := NewASPNETSessionIDFrom(bytes.NewReader(make([]byte, 15)))
	if err != nil || id != "aaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatal("injected session entropy changed")
	}
}

func TestNumericCaptchaAgainstOriginalFramework(t *testing.T) {
	fixture := adminSessionFixture(t)
	if len(fixture.Randoms) != 6 {
		t.Fatal("missing original CAPTCHA Random vectors")
	}
	for _, c := range fixture.Randoms {
		t.Run(strconv.FormatInt(int64(c.Seed), 10), func(t *testing.T) {
			random := NewFrameworkRandom(c.Seed)
			for i, want := range c.Codes {
				got, err := NumericCaptchaCode(random, 4)
				if err != nil || got != want {
					t.Fatalf("code %d: %q != %q (%v)", i, got, want, err)
				}
			}
		})
	}
	random := NewFrameworkRandom(1)
	if got, err := NumericCaptchaCode(random, -1); err != nil || got != "" {
		t.Fatal("negative original code length did not return empty")
	}
	if _, err := random.NextRange(2, 1); !errors.Is(err, ErrLegacyRandomRange) {
		t.Fatal("invalid Random range accepted")
	}
}
