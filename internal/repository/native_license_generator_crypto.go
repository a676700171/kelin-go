package repository

import (
	"context"
	"crypto"
	"crypto/cipher"
	"crypto/des"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"math/big"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeLicenseCryptoMaterial = errors.New("original license cryptographic material unavailable or invalid")

// All material is injected by the admitted application reference, never by a
// request, source fixture, package default or the unrelated self-license store.
type NativeLicenseCryptographicMaterial struct {
	RSAKey                    *rsa.PrivateKey
	DESKey                    []byte
	HighPassword, DIVPassword legacy.Text
}

type NativeLicenseCryptographicProvider struct {
	key          *rsa.PrivateKey
	desKey       []byte
	highPassword legacy.Text
	divPassword  legacy.Text
}

var _ auth.NativeLicenseGenerationProvider = (*NativeLicenseCryptographicProvider)(nil)

func NewNativeLicenseCryptographicProvider(material NativeLicenseCryptographicMaterial) *NativeLicenseCryptographicProvider {
	return &NativeLicenseCryptographicProvider{key: material.RSAKey, desKey: slices.Clone(material.DESKey), highPassword: slices.Clone(material.HighPassword), divPassword: slices.Clone(material.DIVPassword)}
}

func (p *NativeLicenseCryptographicProvider) LicenseGenerationConfigured(ctx context.Context) error {
	if ctx == nil || p == nil || p.key == nil || len(p.desKey) == 0 || len(p.highPassword) == 0 || len(p.divPassword) == 0 {
		return auth.ErrNativeLicenseGenerationDependency
	}
	return ctx.Err()
}

func (p *NativeLicenseCryptographicProvider) CheckLicensePassword(ctx context.Context, div bool, supplied legacy.Text) (bool, error) {
	if ctx == nil || p == nil {
		return false, ErrNativeLicenseCryptoMaterial
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	expected := p.highPassword
	if div {
		expected = p.divPassword
	}
	if expected == nil {
		return false, ErrNativeLicenseCryptoMaterial
	}
	return slices.Equal(expected, supplied), nil
}

func (p *NativeLicenseCryptographicProvider) SignLicenseMachine(ctx context.Context, machine legacy.Text) ([]byte, error) {
	if ctx == nil || p == nil || p.key == nil || len(machine) == 0 {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := p.key.Validate(); err != nil {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	// Framework ASCIIEncoding replaces each non-ASCII UTF-16 char with '?'.
	input := make([]byte, len(machine))
	for i, unit := range machine {
		input[i] = '?'
		if unit <= 0x7f {
			input[i] = byte(unit)
		}
	}
	digest := sha1.Sum(input)
	signature, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA1, digest[:])
	if err != nil || rsa.VerifyPKCS1v15(&p.key.PublicKey, crypto.SHA1, digest[:], signature) != nil {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	return signature, nil
}

func nativeLicenseDESWeakKey(key []byte) bool {
	if len(key) != des.BlockSize {
		return true
	}
	// Public DES weak/semi-weak keys; parity bits do not affect the key.
	value := binary.BigEndian.Uint64(key) & 0xfefefefefefefefe
	for _, weak := range []uint64{
		0x0101010101010101, 0xfefefefefefefefe, 0xe0e0e0e0f1f1f1f1, 0x1f1f1f1f0e0e0e0e,
		0x01fe01fe01fe01fe, 0xfe01fe01fe01fe01, 0x1fe01fe00ef10ef1, 0xe01fe01ff10ef10e,
		0x01e001e001f101f1, 0xe001e001f101f101, 0x1ffe1ffe0efe0efe, 0xfe1ffe1ffe0efe0e,
		0x011f011f010e010e, 0x1f011f010e010e01, 0xe0fee0fef1fef1fe, 0xfee0fee0fef1fef1,
	} {
		if value == weak&0xfefefefefefefefe {
			return true
		}
	}
	return false
}

func (p *NativeLicenseCryptographicProvider) EncryptLicenseContent(ctx context.Context, content legacy.Text) ([]byte, error) {
	if ctx == nil || p == nil || nativeLicenseDESWeakKey(p.desKey) {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	block, err := des.NewCipher(p.desKey)
	if err != nil {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	input := []byte(content.String())
	padding := des.BlockSize - len(input)%des.BlockSize
	for range padding {
		input = append(input, byte(padding))
	}
	output := make([]byte, len(input))
	cipher.NewCBCEncrypter(block, p.desKey).CryptBlocks(output, input)
	return output, nil
}

// Parse only an explicitly supplied original FromXmlString reference. This
// function never reads the ZIP, a source tree, environment or credential store.
func ParseInjectedNativeLicenseRSAKey(source []byte) (*rsa.PrivateKey, error) {
	var fields struct {
		XMLName                   xml.Name `xml:"RSAKeyValue"`
		Modulus                   string
		Exponent                  string
		P, Q, DP, DQ, InverseQ, D string
	}
	if xml.Unmarshal(source, &fields) != nil {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	decode := func(text string) *big.Int {
		value, err := base64.StdEncoding.DecodeString(text)
		if err != nil || len(value) == 0 {
			return nil
		}
		return new(big.Int).SetBytes(value)
	}
	n, exponent, d, p, q := decode(fields.Modulus), decode(fields.Exponent), decode(fields.D), decode(fields.P), decode(fields.Q)
	if n == nil || exponent == nil || !exponent.IsInt64() || exponent.Int64() < 3 || exponent.Int64() > 1<<31-1 || d == nil || p == nil || q == nil {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	key := &rsa.PrivateKey{PublicKey: rsa.PublicKey{N: n, E: int(exponent.Int64())}, D: d, Primes: []*big.Int{p, q}}
	if key.Validate() != nil {
		return nil, ErrNativeLicenseCryptoMaterial
	}
	key.Precompute()
	for _, item := range []struct {
		encoded string
		value   *big.Int
	}{{fields.DP, key.Precomputed.Dp}, {fields.DQ, key.Precomputed.Dq}, {fields.InverseQ, key.Precomputed.Qinv}} {
		if item.encoded != "" {
			decoded := decode(item.encoded)
			if decoded == nil || decoded.Cmp(item.value) != 0 {
				return nil, ErrNativeLicenseCryptoMaterial
			}
		}
	}
	return key, nil
}
