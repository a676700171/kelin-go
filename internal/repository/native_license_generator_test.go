package repository

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeLicenseGeneratedTestMaterial(t *testing.T) NativeLicenseCryptographicMaterial {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	return NativeLicenseCryptographicMaterial{RSAKey: key, DESKey: []byte("Qa2Ws3Ed"), HighPassword: legacy.TextFromString("TEST-HIGH-ONLY"), DIVPassword: legacy.TextFromString("TEST-DIV-ONLY")}
}

func TestNativeLicenseRSAASCIIHashAndSyntheticDESVector(t *testing.T) {
	material := nativeLicenseGeneratedTestMaterial(t)
	p := NewNativeLicenseCryptographicProvider(material)
	machine := legacy.Text{'A', 0x4e2d, 0xd83d, 0xde00, 'B'}
	signature, err := p.SignLicenseMachine(context.Background(), machine)
	digest := sha1.Sum([]byte("A???B"))
	if err != nil || rsa.VerifyPKCS1v15(&material.RSAKey.PublicKey, crypto.SHA1, digest[:], signature) != nil {
		t.Fatal("original per-UTF16-unit ASCII/SHA1/PKCS1v15 signing changed", err)
	}
	content := legacy.TextFromString("10487|3|1000|example.test|art|bbs|dow|wml|gue|lin")
	ciphertext, err := p.EncryptLicenseContent(context.Background(), content)
	// Synthetic local .NET DES vector, not an original private key or license.
	if err != nil || base64.StdEncoding.EncodeToString(ciphertext) != "17mW1yd2QiQuVOruswA02Zx6k47emjcVbkt94MknbYzufrqtduS+WqUDv0rTMBXz8GZLbsrs7Cg=" {
		t.Fatal("original UTF8/DES CBC/key-as-IV/PKCS7 changed", err)
	}
	for _, text := range []string{"", "12345678", "\u4e2d\u6587"} {
		ciphertext, err := p.EncryptLicenseContent(context.Background(), legacy.TextFromString(text))
		want := (len([]byte(text))/8 + 1) * 8
		if err != nil || len(ciphertext) != want {
			t.Fatal("PKCS7 full-block padding changed", text, err)
		}
	}
}

func TestNativeLicenseInjectedXMLAndMissingMaterialBoundaries(t *testing.T) {
	material := nativeLicenseGeneratedTestMaterial(t)
	key := material.RSAKey
	key.Precompute()
	b64 := func(n *big.Int) string { return base64.StdEncoding.EncodeToString(n.Bytes()) }
	xml := []byte(fmt.Sprintf("<RSAKeyValue><Modulus>%s</Modulus><Exponent>%s</Exponent><P>%s</P><Q>%s</Q><DP>%s</DP><DQ>%s</DQ><InverseQ>%s</InverseQ><D>%s</D></RSAKeyValue>", b64(key.N), b64(big.NewInt(int64(key.E))), b64(key.Primes[0]), b64(key.Primes[1]), b64(key.Precomputed.Dp), b64(key.Precomputed.Dq), b64(key.Precomputed.Qinv), b64(key.D)))
	parsed, err := ParseInjectedNativeLicenseRSAKey(xml)
	if err != nil || parsed.N.Cmp(key.N) != 0 || parsed.D.Cmp(key.D) != 0 {
		t.Fatal("explicit original RSA XML parsing failed", err)
	}
	for _, source := range [][]byte{nil, []byte("<RSAKeyValue/>"), bytes.Replace(xml, []byte("<DP>"+b64(key.Precomputed.Dp)+"</DP>"), []byte("<DP>AQ==</DP>"), 1)} {
		if _, err := ParseInjectedNativeLicenseRSAKey(source); !errors.Is(err, ErrNativeLicenseCryptoMaterial) {
			t.Fatal("unconfirmed private XML/CRT accepted", err)
		}
	}
	for _, missing := range []string{"rsa", "des", "high", "div"} {
		m := material
		switch missing {
		case "rsa":
			m.RSAKey = nil
		case "des":
			m.DESKey = nil
		case "high":
			m.HighPassword = nil
		case "div":
			m.DIVPassword = nil
		}
		if err := NewNativeLicenseCryptographicProvider(m).LicenseGenerationConfigured(context.Background()); !errors.Is(err, auth.ErrNativeLicenseGenerationDependency) {
			t.Fatal("missing configuration was treated as executed cryptography", missing, err)
		}
	}
}

func TestNativeLicenseDESWeakKeyAndInjectedSliceIsolation(t *testing.T) {
	material := nativeLicenseGeneratedTestMaterial(t)
	p := NewNativeLicenseCryptographicProvider(material)
	material.HighPassword[0] = 'X'
	material.DIVPassword[0] = 'X'
	material.DESKey[0] = 'X'
	approved, err := p.CheckLicensePassword(context.Background(), true, legacy.TextFromString("TEST-DIV-ONLY"))
	if err != nil || !approved {
		t.Fatal("injected password snapshot aliases caller state", err)
	}
	for _, key := range [][]byte{nil, []byte("short"), {1, 1, 1, 1, 1, 1, 1, 1}, {0, 0, 0, 0, 0, 0, 0, 0}, {1, 254, 1, 254, 1, 254, 1, 254}} {
		m := material
		m.DESKey = key
		if _, err := NewNativeLicenseCryptographicProvider(m).EncryptLicenseContent(context.Background(), legacy.TextFromString("content")); !errors.Is(err, ErrNativeLicenseCryptoMaterial) {
			t.Fatal("Framework-invalid DES key accepted", key, err)
		}
	}
}

func TestNativeLicenseJournalSignedInt32UTF8AndAppendSemantics(t *testing.T) {
	root := t.TempDir()
	j, err := NewNativeLicenseFileJournal(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "count.txt")
	if j.ReadLicenseGenerationCount(context.Background()) != 0 {
		t.Fatal("missing count did not read zero")
	}
	for _, item := range []struct {
		input string
		count int32
	}{{"\ufeff  +0023 \n", 23}, {"-3", -3}, {"2147483648", 0}, {"invalid", 0}, {"1\x00", 1}} {
		if err := os.WriteFile(path, []byte(item.input), 0600); err != nil {
			t.Fatal(err)
		}
		if got := j.ReadLicenseGenerationCount(context.Background()); got != item.count {
			t.Fatal("original Int32.TryParse fallback changed", item, got)
		}
	}
	if err := os.WriteFile(path, []byte("2147483647"), 0600); err != nil {
		t.Fatal(err)
	}
	count, err := j.IncrementLicenseGenerationCount(context.Background())
	if err != nil || count != math.MinInt32 {
		t.Fatal("original unchecked overflow changed", count, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) || string(data[3:]) != "-2147483648" {
		t.Fatal("original UTF8 count write changed", err)
	}
	for range 2 {
		if err := j.AppendLicenseGenerationLog(context.Background(), "entry\n"); err != nil {
			t.Fatal(err)
		}
	}
	data, err = os.ReadFile(filepath.Join(root, "log.txt"))
	if err != nil || string(data) != "\ufeffentry\nentry\n" {
		t.Fatal("append/BOM semantics changed", err)
	}
	if _, err := NewNativeLicenseFileJournal(filepath.Join(root, "absent")); err == nil {
		t.Fatal("missing application root was created implicitly")
	}
	if strings.Contains(string(data), "TEST-DIV-ONLY") {
		t.Fatal("injected secret entered the journal")
	}
}
