package legacy

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

//go:embed testdata/csharp_license.json
var licenseOracleJSON []byte

func TestLicenseAgainstOriginalDLL(t *testing.T) {
	var f struct {
		Original  string `json:"original_code"`
		Machines  []struct{ Domain, Machine, Registered string }
		Functions []struct{ Plain, Encoded, Decoded string }
	}
	if err := json.Unmarshal(licenseOracleJSON, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Machines) != 9 || len(f.Functions) != 4 || len(clrZhCNUpper) != 1031*8 {
		t.Fatal("incomplete original license evidence")
	}
	for _, v := range f.Machines {
		got := CheckLicense(v.Domain, f.Original)
		if got.MachineCode != v.Machine || got.Registered != (v.Registered == "1") {
			t.Fatalf("original machine/signature mismatch for %q", v.Domain)
		}
		if !got.PayloadValid {
			t.Fatal("original license DES payload rejected")
		}
	}
	for _, v := range f.Functions {
		decoded, err := DecodeLicenseFunctions(v.Encoded)
		if err != nil || decoded != v.Decoded || decoded != v.Plain {
			t.Fatal("DES differs from original DLL", err)
		}
	}
	for _, v := range loadOracle(t).Codec {
		if EncodeKLText(TextFromString(v.Input)).String() != v.Encoded {
			t.Fatal("license codec differs from original DLL")
		}
	}
}

func TestLicenseSignatureRejectsWrongMachineAndForgery(t *testing.T) {
	// Independent test key exercises PKCS#1 verification; it is never used by
	// CheckLicense or shipped as an issuer for the original vendor format.
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	machine := LicenseMachineCode("example.test")
	digest := sha1.Sum([]byte(machine))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA1, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	code := base64.StdEncoding.EncodeToString(sig) + "rUHNVnJJaX0rkrDKJPgTbK4Q1CMWYPZg0JvAy2DB63I="
	if !verifyLicenseSignature(machine, code, &key.PublicKey) {
		t.Fatal("valid test signature rejected")
	}
	if verifyLicenseSignature(LicenseMachineCode("other.test"), code, &key.PublicKey) {
		t.Fatal("signature accepted for wrong machine")
	}
	if CheckLicense("example.test", code).Registered {
		t.Fatal("test issuer accepted as original issuer")
	}
	for _, invalid := range []string{"", "=", "x=bad", strings.Repeat("A", 172) + "=bad", code[1:]} {
		if verifyLicenseSignature(machine, invalid, &key.PublicKey) {
			t.Fatal("forgery accepted")
		}
	}
}

func TestLicensePayloadErrorsDoNotAuthorize(t *testing.T) {
	for _, code := range []string{"", "broken", "AAAA", "AAAA====", "YWJjZA==", strings.Repeat("A", 32)} {
		if _, err := DecodeLicenseFunctions(code); err == nil {
			t.Fatalf("invalid DES accepted: %q", code)
		}
		if CheckLicense("example.test", code).Registered {
			t.Fatal("invalid license registered")
		}
	}
	if LicenseFunction("noequal") != "noequal" || LicenseFunction("sig=tail=") != "tail=" {
		t.Fatal("GetFunction boundary changed")
	}
	if (LicenseStatus{Functions: "|shop|"}).HasFunction("shop") || !(LicenseStatus{Functions: "id|shop|"}).HasFunction("shop") || (LicenseStatus{Functions: "id|SHOP|"}).HasFunction("shop") {
		t.Fatal("legacy feature IndexOf boundary changed")
	}
}
