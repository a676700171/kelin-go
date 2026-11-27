package httpapp

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/des"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"io"
)

// Explicit resolved keys only. AutoGenerate/IsolateApps must be resolved from
// the actual deployment, never replaced with fixture keys or a new secret.
type linkDesktopMachineKey struct {
	Validation       int32 // CLR2 MD5=0, SHA1=1, TripleDES=2, AES=3.
	ValidationKey    []byte
	DecryptionKey    []byte
	Decryption       string
	Compatibility    int32
	LegacyEncryption bool
	Random           io.Reader
	decryptionBlock  cipher.Block
	validationBlock  cipher.Block
	decryptionSize   int
	validationSize   int
}

func newLinkDesktopMachineKey(validation int32, validationKey, decryptionKey []byte, decryption string, compatibility int32, legacyEncryption bool) (*linkDesktopMachineKey, error) {
	if validationKey == nil || decryptionKey == nil {
		return nil, linkDesktopStateObjectPending("resolved original machine keys missing")
	}
	if validation < 0 || validation > 3 || len(validationKey) < 20 || len(validationKey) > 64 {
		return nil, linkDesktopStateFailure("ConfigurationErrorsException", "CLR2 machineKey validation")
	}
	m := &linkDesktopMachineKey{Validation: validation, ValidationKey: bytes.Clone(validationKey), DecryptionKey: bytes.Clone(decryptionKey), Decryption: decryption, Compatibility: compatibility, LegacyEncryption: legacyEncryption, Random: rand.Reader}
	var err error
	m.decryptionBlock, m.decryptionSize, err = linkDesktopMachineKeyBlock(decryptionKey, decryption)
	if err != nil {
		return nil, err
	}
	if validation == 2 || validation == 3 {
		algorithm := "AES"
		if validation == 2 {
			algorithm = "3DES"
			if len(decryptionKey) == 8 {
				algorithm = "DES"
			}
		}
		m.validationBlock, m.validationSize, err = linkDesktopMachineKeyBlock(decryptionKey, algorithm)
		if err != nil {
			return nil, err
		}
	}
	return m, nil
}

func linkDesktopDESKeyEqual(a, b []byte) bool {
	for i := 0; i < 8; i++ {
		if a[i]&254 != b[i]&254 {
			return false
		}
	}
	return true
}

func linkDesktopDESWeakKey(key []byte) bool {
	// .NET DES rejects the four weak and twelve semi-weak parity classes.
	weak := [16][8]byte{
		{1, 1, 1, 1, 1, 1, 1, 1}, {254, 254, 254, 254, 254, 254, 254, 254},
		{224, 224, 224, 224, 241, 241, 241, 241}, {31, 31, 31, 31, 14, 14, 14, 14},
		{1, 254, 1, 254, 1, 254, 1, 254}, {254, 1, 254, 1, 254, 1, 254, 1},
		{31, 224, 31, 224, 14, 241, 14, 241}, {224, 31, 224, 31, 241, 14, 241, 14},
		{1, 224, 1, 224, 1, 241, 1, 241}, {224, 1, 224, 1, 241, 1, 241, 1},
		{31, 254, 31, 254, 14, 254, 14, 254}, {254, 31, 254, 31, 254, 14, 254, 14},
		{1, 31, 1, 31, 1, 14, 1, 14}, {31, 1, 31, 1, 14, 1, 14, 1},
		{224, 254, 224, 254, 241, 254, 241, 254}, {254, 224, 254, 224, 254, 241, 254, 241},
	}
	for _, candidate := range weak {
		if linkDesktopDESKeyEqual(key, candidate[:]) {
			return true
		}
	}
	return false
}

func linkDesktopMachineKeyBlock(key []byte, algorithm string) (block cipher.Block, keySize int, err error) {
	if algorithm == "Auto" {
		algorithm = "AES"
		if len(key) == 8 {
			algorithm = "DES"
		}
	}
	keySize = len(key)
	switch algorithm {
	case "AES":
		block, err = aes.NewCipher(key)
	case "DES":
		if len(key) == 24 {
			key, keySize = key[:8], 8
		}
		if len(key) != 8 || linkDesktopDESWeakKey(key) {
			err = linkDesktopStateFailure("ConfigurationErrorsException", "DES key")
		} else {
			block, err = des.NewCipher(key)
		}
	case "3DES":
		if len(key) != 16 && len(key) != 24 {
			err = linkDesktopStateFailure("ConfigurationErrorsException", "TripleDES key length")
		} else if linkDesktopDESKeyEqual(key[:8], key[8:16]) || (len(key) == 24 && linkDesktopDESKeyEqual(key[8:16], key[16:24])) {
			err = linkDesktopStateFailure("ConfigurationErrorsException", "TripleDES weak key")
		} else {
			if len(key) == 16 {
				key = append(bytes.Clone(key), key[:8]...)
			}
			block, err = des.NewTripleDESCipher(key)
		}
	default:
		err = linkDesktopStateFailure("ConfigurationErrorsException", "machineKey decryption algorithm")
	}
	if err != nil {
		return nil, 0, linkDesktopStateFailure("ConfigurationErrorsException", "machineKey symmetric key")
	}
	return block, keySize, nil
}

func (m *linkDesktopMachineKey) hash(data, modifier []byte, start, count int) ([]byte, error) {
	if m == nil {
		return nil, linkDesktopStateObjectPending("MachineKeySection.EnsureConfig")
	}
	if m.Validation != 0 {
		// The CLR guard compares start with count, NOT start+count with length.
		if count < 0 || data == nil || count > len(data) || start < 0 || start >= count {
			return nil, linkDesktopStateFailure("ArgumentException", "GetHMACSHA1Hash length/start")
		}
	} else if data == nil {
		return nil, linkDesktopStateFailure("ArgumentNullException", "Buffer.BlockCopy source")
	}
	if start < 0 || count < 0 || start > len(data) || count > len(data)-start {
		if m.Validation == 0 {
			return nil, linkDesktopStateObjectPending("MD5HashForData allocation/BlockCopy invalid range")
		}
		return nil, linkDesktopStateObjectPending("native HMAC range beyond managed guard")
	}
	if m.Validation == 0 {
		h := md5.New()
		h.Write(data[start : start+count])
		h.Write(modifier)
		h.Write(m.ValidationKey)
		return append(h.Sum(nil), 0, 0, 0, 0), nil
	}
	h := hmac.New(sha1.New, m.ValidationKey)
	h.Write(data[start : start+count])
	h.Write(modifier)
	return h.Sum(nil), nil
}

func (m *linkDesktopMachineKey) encoded(data, modifier []byte, start int, length *int) ([]byte, error) {
	if length == nil {
		return nil, linkDesktopStateObjectPending("CLR byref length missing")
	}
	tag, err := m.hash(data, modifier, start, *length)
	if err != nil {
		return nil, err
	}
	var result []byte
	if len(data)-start-*length >= len(tag) {
		copy(data[start+*length:], tag)
		result = data
	} else {
		result = append(bytes.Clone(data[start:start+*length]), tag...)
		start = 0
	}
	*length += len(tag)
	if m.Validation == 2 || m.Validation == 3 {
		result, err = m.crypt(true, result, modifier, start, *length, 1, true, !m.LegacyEncryption)
		if err != nil {
			return nil, err
		}
		*length = len(result)
	}
	return result, nil
}

func (m *linkDesktopMachineKey) decoded(data, modifier []byte, start, count int, length *int) ([]byte, error) {
	if m == nil || length == nil {
		return nil, linkDesktopStateObjectPending("MachineKey decode config/byref missing")
	}
	if m.Validation == 2 || m.Validation == 3 {
		decoded, err := m.crypt(false, data, modifier, start, count, 1, true, !m.LegacyEncryption)
		if err != nil {
			return nil, err
		}
		data, start, count = decoded, 0, len(decoded)
		if count < 20 {
			return nil, linkDesktopStateFailure("HttpException", "MachineKey invalid validation data")
		}
	}
	if count < 20 || start < 0 || start >= count {
		return nil, linkDesktopStateFailure("HttpException", "MachineKey invalid validation data")
	}
	tag, err := m.hash(data, modifier, start, count-20)
	if err != nil {
		return nil, err
	}
	end := start + count
	if end > len(data) || !hmac.Equal(tag, data[end-20:end]) {
		return nil, linkDesktopStateFailure("HttpException", "MachineKey invalid validation data")
	}
	*length = count - 20
	return data, nil
}

func (m *linkDesktopMachineKey) crypt(encrypt bool, data, modifier []byte, start, count, ivType int, validationAlgorithm, sign bool) ([]byte, error) {
	if m == nil {
		return nil, linkDesktopStateObjectPending("MachineKey crypt config missing")
	}
	failure := func() ([]byte, error) {
		return nil, linkDesktopStateFailure("HttpException", "MachineKey unable to validate data")
	}
	if data == nil || start < 0 || count < 0 || start > len(data) || count > len(data)-start {
		return failure()
	}
	block, prefixSize := m.decryptionBlock, m.decryptionSize
	if validationAlgorithm {
		block, prefixSize = m.validationBlock, m.validationSize
	}
	if block == nil {
		return failure()
	}
	if !encrypt && sign {
		segment := data[start : start+count]
		if len(segment) <= 20 {
			return failure()
		}
		tag, err := m.hash(segment, nil, 0, len(segment)-20)
		if err != nil || !hmac.Equal(tag, segment[len(segment)-20:]) {
			return failure()
		}
		data, start, count = segment[:len(segment)-20], 0, len(segment)-20
	}
	hasPrefix := sign || (ivType != 0 && m.Compatibility > 0)
	if encrypt {
		var plain []byte
		if hasPrefix {
			switch ivType {
			case 1:
				plain = make([]byte, prefixSize)
				if m.Random == nil {
					return failure()
				}
				if _, err := io.ReadFull(m.Random, plain); err != nil {
					return failure()
				}
			case 2:
				// The IV hash observes the whole backing buffer, not the slice.
				current := data
				for len(plain) < prefixSize {
					hash := sha1.Sum(current)
					current = hash[:]
					remaining := prefixSize - len(plain)
					plain = append(plain, current[:min(len(current), remaining)]...)
				}
			default:
				return failure()
			}
		}
		plain = append(plain, data[start:start+count]...)
		plain = append(plain, modifier...)
		padding := block.BlockSize() - len(plain)%block.BlockSize()
		plain = append(plain, bytes.Repeat([]byte{byte(padding)}, padding)...)
		result := make([]byte, len(plain))
		cipher.NewCBCEncrypter(block, make([]byte, block.BlockSize())).CryptBlocks(result, plain)
		if sign {
			tag, err := m.hash(result, nil, 0, len(result))
			if err != nil {
				return failure()
			}
			result = append(result, tag...)
		}
		return result, nil
	}
	if count == 0 || count%block.BlockSize() != 0 {
		return failure()
	}
	plain := make([]byte, count)
	cipher.NewCBCDecrypter(block, make([]byte, block.BlockSize())).CryptBlocks(plain, data[start:start+count])
	padding := int(plain[len(plain)-1])
	if padding == 0 || padding > block.BlockSize() || padding > len(plain) || !bytes.Equal(plain[len(plain)-padding:], bytes.Repeat([]byte{byte(padding)}, padding)) {
		return failure()
	}
	plain = plain[:len(plain)-padding]
	if hasPrefix {
		if len(plain) < prefixSize {
			return failure()
		}
		plain = plain[prefixSize:]
	}
	if len(modifier) > 0 {
		if len(plain) < len(modifier) || !hmac.Equal(plain[len(plain)-len(modifier):], modifier) {
			return failure()
		}
		plain = plain[:len(plain)-len(modifier)]
	}
	return plain, nil
}
