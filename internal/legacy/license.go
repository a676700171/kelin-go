package legacy

import (
	"crypto"
	"crypto/cipher"
	"crypto/des"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/base64"
	"errors"
	"math/big"
	"strings"
)

// This is GetMobieleUAInfo's key, not the subtly different isCheckREG key.
const licenseModulus = "uh9F4L86QqaXoFEPfnrkA5E205HsebGF1yf27JtAbY9CURc7cgx4mZFHn0pljnVRV6g/pUpgqXhzdbIAXulh1bm+Q3L5tjUY6/MEHWrDWmWQzXr1LO1MaFdeS6cMi2h/GnXjnKLTJT2sj2g4LiKWjmJQST60PkXuZPqHErLSyT0="

var ErrLicensePayload = errors.New("invalid legacy license function payload")

type LicenseStatus struct {
	MachineCode, Version, SiteID, Domain, Functions string
	Registered, PayloadValid                        bool
}

// EncodeKLText is EnCode_KL over CLR UTF-16 units, including split surrogates.
func EncodeKLText(input Text) Text {
	width := 2
	if len(input)%2 != 0 {
		width = 3
	}
	blocks := make([]Text, 0, (len(input)+width-1)/width)
	padding := 0
	for i := 0; i < len(input); i += width {
		block := append(Text{}, input[i:min(i+width, len(input))]...)
		if width == 3 && len(block) < 3 {
			padding = 3 - len(block)
			block = append(TextFromString(strings.Repeat("0", padding)), block...)
		}
		blocks = append(blocks, block)
	}
	out := make(Text, 0, len(input)+3)
	for i := len(blocks) - 1; i >= 0; i-- {
		out = append(out, blocks[i]...)
	}
	return append(out, uint16('0'+padding))
}

// GetDomain falls back only for an empty value. Do not substitute the HTTP host.
func LicenseMachineCode(domain string) string {
	if domain == "" {
		domain = "kelink.com"
	}
	text := TextFromString(domain).Trim().Replace(".", "0")
	text = CLRUpperZhCN(text)
	for range 5 {
		text = EncodeKLText(text)
	}
	return text.String()
}

func LicenseFunction(code string) string { return code[strings.IndexByte(code, '=')+1:] }

func DecodeLicenseFunctions(encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(stripBase64Whitespace(encoded))
	if err != nil || len(data) == 0 || len(data)%des.BlockSize != 0 {
		return "", ErrLicensePayload
	}
	key := []byte("KL****KL")
	block, err := des.NewCipher(key)
	if err != nil {
		return "", err
	}
	cipher.NewCBCDecrypter(block, key).CryptBlocks(data, data)
	n := int(data[len(data)-1])
	if n < 1 || n > des.BlockSize || n > len(data) {
		return "", ErrLicensePayload
	}
	for _, b := range data[len(data)-n:] {
		if int(b) != n {
			return "", ErrLicensePayload
		}
	}
	text, err := DecodeBytes(data[:len(data)-n], "utf-8")
	return text.String(), err
}

func CheckLicense(domain, code string) LicenseStatus {
	status := LicenseStatus{MachineCode: LicenseMachineCode(domain)}
	modulus, _ := base64.StdEncoding.DecodeString(licenseModulus)
	status.Registered = verifyLicenseSignature(status.MachineCode, code, &rsa.PublicKey{N: new(big.Int).SetBytes(modulus), E: 65537})
	functions, err := DecodeLicenseFunctions(LicenseFunction(code))
	if err != nil {
		return status
	}
	lower, err := CLRLowerZhCN(TextFromString(functions))
	if err != nil {
		return status
	}
	status.Functions, status.PayloadValid = functions, true
	parts := strings.Split(lower.String(), "|")
	for i, field := range []*string{&status.SiteID, &status.Version, nil, &status.Domain} {
		if field != nil && i < len(parts) {
			*field = parts[i]
		}
	}
	return status
}

func verifyLicenseSignature(machine, code string, key *rsa.PublicKey) bool {
	signature, err := base64.StdEncoding.DecodeString(stripBase64Whitespace(code[:strings.IndexByte(code, '=')+1]))
	if err != nil {
		return false
	}
	// Encoding.ASCII substitutes each non-ASCII UTF-16 code unit with '?'.
	units := TextFromString(machine)
	input := make([]byte, len(units))
	for i, c := range units {
		input[i] = '?'
		if c <= 127 {
			input[i] = byte(c)
		}
	}
	digest := sha1.Sum(input)
	return rsa.VerifyPKCS1v15(key, crypto.SHA1, digest[:], signature) == nil
}

func stripBase64Whitespace(s string) string {
	return strings.NewReplacer(" ", "", "\t", "", "\r", "", "\n", "").Replace(s)
}

func (s LicenseStatus) HasFunction(feature string) bool {
	// The original checks the case-sensitive, unlowered decrypted string.
	return strings.Index(s.Functions, "|"+feature+"|") > 0
}

func (s LicenseStatus) VersionName() string {
	switch s.Version {
	case "0":
		return "企业版"
	case "1":
		return "标准版"
	case "2":
		return "个人版"
	case "3":
		return "DIY版"
	}
	return "未知版本"
}
