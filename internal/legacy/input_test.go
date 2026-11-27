package legacy

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"unicode"
)

//go:embed testdata/csharp_input_vectors.json
var inputOracleJSON []byte

type inputOracle struct {
	Whitespace []uint16
	Transforms []struct {
		Profile       string
		KLIn          string `json:"kl_in"`
		KLFilterAll   string `json:"kl_filter_all"`
		Admin         bool
		HasSite       bool   `json:"has_site"`
		SiteList      int64  `json:"site_list"`
		SiteFilter    string `json:"site_filter"`
		Manager       bool
		Input         *string
		ExpectedUTF16 *string `json:"expected_utf16"`
		CleanedUTF16  *string `json:"cleaned_utf16"`
	}
	Requests []struct {
		Admin                      bool
		Query, Body, Name, Charset string
		ExpectedUTF16              string `json:"expected_utf16"`
	}
	Permissions []struct {
		UserID, Role, Allow, Path string
		ClassAdmin                string `json:"class_admin"`
		Permitted                 bool
	}
	Decodings []struct {
		Charset       string
		InputBase64   string `json:"input_base64"`
		ExpectedUTF16 string `json:"expected_utf16"`
	}
}

func loadInputOracle(t *testing.T) inputOracle {
	t.Helper()
	var v inputOracle
	if err := json.Unmarshal(inputOracleJSON, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Transforms) != 560 || len(v.Requests) != 60 || len(v.Permissions) != 432 || len(v.Decodings) != 11776 {
		t.Fatal("original input oracle fixture is incomplete")
	}
	return v
}

func encodedUTF16(s Text) *string {
	if s == nil {
		return nil
	}
	b := make([]byte, len(s)*2)
	for i, c := range s {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	value := base64.StdEncoding.EncodeToString(b)
	return &value
}

func assertOriginalText(t *testing.T, got Text, want *string) {
	t.Helper()
	encoded := encodedUTF16(got)
	if (encoded == nil) != (want == nil) {
		t.Fatalf("null/string distinction changed: %v != %v", encoded, want)
	}
	if want != nil && *encoded != *want {
		t.Fatalf("UTF16 differs from original DLL: got %s (%q), want %s", *encoded, got.String(), *want)
	}
}

func TestOriginalDLLInputTransformations(t *testing.T) {
	for i, v := range loadInputOracle(t).Transforms {
		t.Run(fmt.Sprintf("%s/%t/%d", v.Profile, v.Admin, i), func(t *testing.T) {
			var input Text
			if v.Input != nil {
				input = TextFromString(*v.Input)
			}
			filter := InputFilter{v.KLIn, v.KLFilterAll, v.HasSite, v.SiteList, v.SiteFilter, v.Manager}
			var got Text
			var err error
			if v.Admin {
				got, err = filter.Admin(input)
			} else {
				got, err = filter.WAP(input)
			}
			if err != nil {
				t.Fatal(err)
			}
			assertOriginalText(t, got, v.ExpectedUTF16)
			if got == nil {
				return
			}
			if v.Admin {
				got = CleanAdminCredential(got)
			} else {
				got = CleanWAPCredential(got)
			}
			assertOriginalText(t, got, v.CleanedUTF16)
		})
	}
}

func TestOriginalDLLRequestValues(t *testing.T) {
	for i, v := range loadInputOracle(t).Requests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			request, err := ParseRequestValues(v.Query, []byte(v.Body), v.Charset)
			if err != nil {
				t.Fatal(err)
			}
			got, err := request.GetRequestValue(v.Name, InputFilter{}, v.Admin)
			if err != nil {
				t.Fatal(err)
			}
			assertOriginalText(t, got, &v.ExpectedUTF16)
		})
	}
}

func TestOriginalDLLManagerPredicate(t *testing.T) {
	for i, v := range loadInputOracle(t).Permissions {
		c := ManagerContext{v.UserID, v.Role, v.ClassAdmin, v.Path}
		if got := c.ManagerAllowed(v.Allow); got != v.Permitted {
			t.Fatalf("permission case %d: %#v allow %q got %t != %t", i, c, v.Allow, got, v.Permitted)
		}
	}
}

func TestOriginalCLRByteDecoders(t *testing.T) {
	for i, v := range loadInputOracle(t).Decodings {
		input, err := base64.StdEncoding.DecodeString(v.InputBase64)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeBytes(input, v.Charset)
		if err != nil {
			t.Fatal(err)
		}
		if s := encodedUTF16(got); s == nil || *s != v.ExpectedUTF16 {
			t.Fatalf("decoder case %d (%s, %x): got %v want %s", i, v.Charset, input, s, v.ExpectedUTF16)
		}
	}
}

func TestOriginalCLRWhitespaceUsedByTrim(t *testing.T) {
	space := make(map[uint16]bool)
	for _, c := range loadInputOracle(t).Whitespace {
		space[c] = true
	}
	if len(space) == 0 {
		t.Fatal("original whitespace table missing")
	}
	for c := range 65536 {
		if unicode.IsSpace(rune(c)) != space[uint16(c)] {
			t.Fatalf("Go/.NET whitespace mismatch: U+%04X", c)
		}
	}
}

func TestOriginalCP936MappingFingerprint(t *testing.T) {
	if got := fmt.Sprintf("%X", sha256.Sum256(originalCP936)); got != "E759CADC3621CC0E5CBD29A673D4A9197C63ED5BA69E3B1BCB5B2E04DE169B3D" {
		t.Fatal("original Windows CP936 mapping changed; do not silently replace the baseline")
	}
}

func TestNumericParameterValidationPreservesTheOriginalValue(t *testing.T) {
	r, _ := ParseRequestValues("siteid=-1_2,3|4", nil, "utf-8")
	value, err := r.GetRequestValue("siteid", InputFilter{}, false)
	if err != nil || value.String() != "-1_2,3|4" {
		t.Fatal("numeric validation changed the original value")
	}
	r, _ = ParseRequestValues("siteid=abc", nil, "utf-8")
	_, err = r.GetRequestValue("siteid", InputFilter{}, false)
	var parameterErr *ParameterError
	if !errors.As(err, &parameterErr) || parameterErr.Name != "siteid" {
		t.Fatal("invalid numeric parameter was not rejected")
	}
}

func TestLoginInputKeepsFrontendAndBackendDifferences(t *testing.T) {
	r, _ := ParseRequestValues("", []byte("logname=a+b%3Dc&logpass=x%0Ay&UserName=a+b%3Dc&Password=x%0Ay"), "utf-8")
	wapName, wapPass, err := r.LoginCredentials(InputFilter{}, false)
	if err != nil || wapName.String() != "abc" || wapPass.String() != "xy" {
		t.Fatal("WAP normalization changed")
	}
	adminName, adminPass, err := r.LoginCredentials(InputFilter{}, true)
	if err != nil || adminName.String() != "abc" || adminPass.String() != "x\ny" {
		t.Fatal("admin normalization changed")
	}
}

func TestDotNetBalancingGroupsAndInvalidPatterns(t *testing.T) {
	got, err := (InputFilter{KLIn: "(?<open>a)(?<close-open>b)"}).Admin(TextFromString("ab"))
	if err != nil || got.String() != "*" {
		t.Fatal("valid original balancing group was not applied")
	}
	got, err = (InputFilter{KLIn: "(?<close-missing>x)"}).Admin(TextFromString("x"))
	if err != nil || got.String() != "x" {
		t.Fatal("undefined original capture reference must be skipped, not block the request")
	}
}

func TestUnverifiedCharsetIsExplicit(t *testing.T) {
	if _, err := ParseRequestValues("", nil, "unverified-charset"); !errors.Is(err, ErrEncoding) {
		t.Fatal("unsupported charset silently defaulted")
	}
}
