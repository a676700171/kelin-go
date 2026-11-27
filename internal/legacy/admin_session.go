package legacy

import (
	"crypto/rand"
	"errors"
	"io"
	"strings"
)

const aspnetSessionAlphabet = "abcdefghijklmnopqrstuvwxyz012345"

var ErrASPNETSessionIDBytes = errors.New("ASP.NET session ID requires exactly 15 bytes")
var ErrInvalidASPNETSessionID = errors.New("invalid ASP.NET session ID")

// EncodeASPNETSessionID reproduces System.Web.SessionState.SessionId.Encode.
func EncodeASPNETSessionID(source []byte) (string, error) {
	if len(source) != 15 {
		return "", ErrASPNETSessionIDBytes
	}
	encoded := make([]byte, 0, 24)
	for i := 0; i < len(source); i += 5 {
		a, b, c, d, e := source[i], source[i+1], source[i+2], source[i+3], source[i+4]
		encoded = append(encoded,
			aspnetSessionAlphabet[a&0x1f],
			aspnetSessionAlphabet[((a>>5)|(b<<3))&0x1f],
			aspnetSessionAlphabet[(b>>2)&0x1f],
			aspnetSessionAlphabet[((b>>7)|(c<<1))&0x1f],
			aspnetSessionAlphabet[((c>>4)|(d<<4))&0x1f],
			aspnetSessionAlphabet[(d>>1)&0x1f],
			aspnetSessionAlphabet[((d>>6)|(e<<2))&0x1f],
			aspnetSessionAlphabet[(e>>3)&0x1f],
		)
	}
	return string(encoded), nil
}

func ValidASPNETSessionID(id string) bool {
	if len(id) != 24 {
		return false
	}
	for i := range len(id) {
		if !strings.ContainsRune(aspnetSessionAlphabet, rune(id[i])) {
			return false
		}
	}
	return true
}

func NewASPNETSessionID() (string, error) {
	return NewASPNETSessionIDFrom(rand.Reader)
}

func NewASPNETSessionIDFrom(source io.Reader) (string, error) {
	random := make([]byte, 15)
	if _, err := io.ReadFull(source, random); err != nil {
		return "", err
	}
	return EncodeASPNETSessionID(random)
}

// NumericCaptchaCode reproduces CreatImage.CreateCode's unusual digit order.
func NumericCaptchaCode(random *FrameworkRandom, codeLength int) (string, error) {
	var result strings.Builder
	for i := 0; i < codeLength; i++ {
		index, err := random.NextRange(0, 10)
		if err != nil {
			return "", err
		}
		result.WriteByte("1234567890"[index])
	}
	return result.String(), nil
}
