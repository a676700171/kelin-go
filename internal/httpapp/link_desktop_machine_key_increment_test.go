package httpapp

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

type linkDesktopMacFixtureError struct {
	Types []string `json:"types"`
	MAC   bool     `json:"mac"`
}

type linkDesktopMacFixtureConfig struct {
	ID            int    `json:"id"`
	Validation    int32  `json:"validation"`
	Decryption    string `json:"decryption"`
	ValidationKey string `json:"validation_key"`
	DecryptionKey string `json:"decryption_key"`
}

type linkDesktopMacFixtureRow struct {
	Config        int    `json:"config"`
	Data          string `json:"data"`
	Modifier      string `json:"modifier"`
	Start         int    `json:"start"`
	Count         int    `json:"count"`
	Hash          string `json:"hash"`
	Output        string `json:"output"`
	Length        int    `json:"length"`
	SameArray     bool   `json:"same_array"`
	Mutated       string `json:"mutated_input"`
	Decoded       string `json:"decoded"`
	DecodedLength int    `json:"decoded_length"`
	Nonce         string `json:"nonce"`
	Mode          int    `json:"mode"`
}

type linkDesktopMacFixtureState struct {
	Config    int                         `json:"config"`
	Encrypted bool                        `json:"encrypted"`
	Text      string                      `json:"text"`
	Number    int32                       `json:"number"`
	Modifier  string                      `json:"modifier"`
	Wire      string                      `json:"wire"`
	Encoded   string                      `json:"encoded"`
	Nonce     string                      `json:"nonce"`
	Error     *linkDesktopMacFixtureError `json:"tamper_error"`
}

type linkDesktopMacFixtureText struct {
	UTF16 []uint16 `json:"utf16"`
}

type linkDesktopMacFixture struct {
	Complete   bool                          `json:"complete"`
	PublicKeys bool                          `json:"public_fixture_keys"`
	LiveKeys   bool                          `json:"live_keys_read"`
	Requests   int                           `json:"page_requests"`
	Configs    []linkDesktopMacFixtureConfig `json:"configs"`
	Hashes     []linkDesktopMacFixtureRow    `json:"hashes"`
	Encodings  []linkDesktopMacFixtureRow    `json:"encodings"`
	Crypto     []linkDesktopMacFixtureRow    `json:"crypto"`
	States     []linkDesktopMacFixtureState  `json:"states"`
	Base64     []struct {
		Text    linkDesktopMacFixtureText   `json:"text"`
		Decoded string                      `json:"decoded"`
		Error   *linkDesktopMacFixtureError `json:"error"`
	} `json:"base64"`
	Unicode []struct {
		Text  linkDesktopMacFixtureText `json:"text"`
		Bytes string                    `json:"bytes"`
	} `json:"unicode"`
}

func linkDesktopMacTestFixture(t *testing.T) *linkDesktopMacFixture {
	t.Helper()
	dir := os.Getenv("KELIN_TEST_LINK_MAC_NATIVE_DIR")
	if dir == "" {
		t.Fatal("Requires the NEW actual CLR2 public-key oracle; never skip or use old state fixtures")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "native.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f linkDesktopMacFixture
	if err := json.Unmarshal(raw, &f); err != nil || !f.Complete || !f.PublicKeys || f.LiveKeys || f.Requests != 0 || len(f.Configs) != 12 || len(f.Hashes) != 12 || len(f.Encodings) != 24 || len(f.Crypto) != 48 || len(f.States) != 24 || len(f.Base64) != 14 || len(f.Unicode) != 4 {
		t.Fatal("New CLR2 fixture incomplete/membership differs", err)
	}
	return &f
}

func linkDesktopMacTestBytes(t *testing.T, text string) []byte {
	t.Helper()
	data, err := hex.DecodeString(text)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func linkDesktopMacTestKey(t *testing.T, f *linkDesktopMacFixture, id int) *linkDesktopMachineKey {
	t.Helper()
	c := f.Configs[id]
	if c.ID != id {
		t.Fatal("fixture config identity")
	}
	m, err := newLinkDesktopMachineKey(c.Validation, linkDesktopMacTestBytes(t, c.ValidationKey), linkDesktopMacTestBytes(t, c.DecryptionKey), c.Decryption, 1, false)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestLinkDesktopMachineKeyIncrementHashCLR(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	for _, r := range f.Hashes {
		m := linkDesktopMacTestKey(t, f, r.Config)
		got, err := m.hash(linkDesktopMacTestBytes(t, r.Data), linkDesktopMacTestBytes(t, r.Modifier), r.Start, r.Count)
		if err != nil || !bytes.Equal(got, linkDesktopMacTestBytes(t, r.Hash)) {
			t.Fatal("actual CLR2 HashData bytes", r.Config, err)
		}
	}
}

func TestLinkDesktopMachineKeyIncrementEncodedCLR(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	for _, r := range f.Encodings {
		m := linkDesktopMacTestKey(t, f, r.Config)
		m.Random = bytes.NewReader(linkDesktopMacTestBytes(t, r.Nonce))
		data := linkDesktopMacTestBytes(t, r.Data)
		length := r.Count
		got, err := m.encoded(data, linkDesktopMacTestBytes(t, r.Modifier), r.Start, &length)
		same := len(got) > 0 && &got[0] == &data[0]
		if err != nil || !bytes.Equal(got, linkDesktopMacTestBytes(t, r.Output)) || length != r.Length || same != r.SameArray || !bytes.Equal(data, linkDesktopMacTestBytes(t, r.Mutated)) {
			t.Fatal("CLR2 GetEncodedData bytes/identity/length/partial mutation", r.Config, r.SameArray, err)
		}
		start := 0
		if same {
			start = r.Start
		}
		readLength := -991
		decoded, err := m.decoded(got, linkDesktopMacTestBytes(t, r.Modifier), start, length, &readLength)
		if err != nil || !bytes.Equal(decoded, linkDesktopMacTestBytes(t, r.Decoded)) || readLength != r.DecodedLength {
			t.Fatal("CLR2 GetDecodedData bytes/byref", r.Config, err)
		}
	}
}

func TestLinkDesktopMachineKeyIncrementCryptCLR(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	for _, r := range f.Crypto {
		m := linkDesktopMacTestKey(t, f, r.Config)
		iv, sign := 2, r.Mode < 2
		if r.Mode == 0 {
			iv = 1
		} else if r.Mode == 3 {
			iv, m.Compatibility = 0, 0
		}
		m.Random = bytes.NewReader(linkDesktopMacTestBytes(t, r.Nonce))
		modifier := linkDesktopMacTestBytes(t, r.Modifier)
		got, err := m.crypt(true, linkDesktopMacTestBytes(t, r.Data), modifier, r.Start, r.Count, iv, false, sign)
		if err != nil || !bytes.Equal(got, linkDesktopMacTestBytes(t, r.Output)) {
			t.Fatal("CLR2 CBC/prefix/sign bytes", r.Config, r.Mode, err)
		}
		plain, err := m.crypt(false, got, modifier, 0, len(got), iv, false, sign)
		if err != nil || !bytes.Equal(plain, linkDesktopMacTestBytes(t, r.Decoded)) {
			t.Fatal("CLR2 CBC/decrypt/modifier", r.Config, r.Mode, err)
		}
	}
}

func linkDesktopMacTestFormatter(t *testing.T, f *linkDesktopMacFixture, r linkDesktopMacFixtureState) *linkDesktopObjectStringFormatter {
	t.Helper()
	m := linkDesktopMacTestKey(t, f, r.Config)
	m.Random = bytes.NewReader(linkDesktopMacTestBytes(t, r.Nonce))
	formatter := &linkDesktopObjectStringFormatter{Keys: m, MacKey: linkDesktopMacTestBytes(t, r.Modifier)}
	if r.Encrypted {
		formatter.Page = &linkDesktopObjectFormatterPage{ContainsEncrypted: func() (bool, error) { return true, nil }, RequiresEncryption: func() (bool, error) { return true, nil }}
	}
	return formatter
}

func TestLinkDesktopMachineKeyIncrementStringCLR(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	for _, r := range f.States {
		formatter := linkDesktopMacTestFormatter(t, f, r)
		value := &linkDesktopStatePair{First: legacy.TextFromString(r.Text), Second: r.Number}
		wire, err := encodeLinkDesktopStateObject(value)
		if err != nil || !bytes.Equal(wire, linkDesktopMacTestBytes(t, r.Wire)) {
			t.Fatal("new actual CLR2 stream payload", r.Config, err)
		}
		encoded, err := formatter.serialize(value)
		if err != nil || encoded.String() != r.Encoded {
			t.Fatal("actual ObjectStateFormatter string", r.Config, r.Encrypted, err)
		}
		restored, err := formatter.deserialize(encoded)
		if err != nil || !reflect.DeepEqual(restored, value) {
			t.Fatal("authenticated object restore", r.Config, err)
		}
	}
}

func TestLinkDesktopMachineKeyIncrementTamperCLR(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	for _, r := range f.States {
		formatter := linkDesktopMacTestFormatter(t, f, r)
		data, err := base64.StdEncoding.DecodeString(r.Encoded)
		if err != nil {
			t.Fatal(err)
		}
		data[0] ^= 1
		_, err = formatter.deserialize(legacy.TextFromString(base64.StdEncoding.EncodeToString(data)))
		mac, ok := err.(*linkDesktopObjectFormatterMACError)
		if !ok || !mac.Inner.MACValidation || r.Error == nil || !r.Error.MAC || !reflect.DeepEqual(r.Error.Types, []string{"System.Web.HttpException", "System.Web.UI.ViewStateException"}) {
			t.Fatal("actual CLR2 MAC exception/inner graph", r.Config, r.Encrypted, err, r.Error)
		}
	}
}

func TestLinkDesktopMachineKeyIncrementBase64CLR(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	for _, r := range f.Base64 {
		text := make(legacy.Text, len(r.Text.UTF16))
		copy(text, r.Text.UTF16)
		got, err := linkDesktopCLRBase64(text)
		if r.Error == nil {
			if err != nil || !bytes.Equal(got, linkDesktopMacTestBytes(t, r.Decoded)) {
				t.Fatal("actual CLR2 base64 permissive padding/whitespace", r.Text, err)
			}
		} else {
			if !reflect.DeepEqual(r.Error.Types, []string{"System.FormatException"}) {
				t.Fatal("unexpected CLR2 base64 exception", r.Error)
			}
			linkDesktopCollectionTestFailure(t, err, "FormatException")
		}
	}
}

func TestLinkDesktopMachineKeyIncrementUnicodeCLR(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	for _, r := range f.Unicode {
		formatter := &linkDesktopObjectStringFormatter{Page: &linkDesktopObjectFormatterPage{ClientIdentifier: func() (uint32, error) { return 0x81324567, nil }, ViewStateUserKey: func() (legacy.Text, error) { return legacy.Text(r.Text.UTF16), nil }}}
		key, err := formatter.macKeyModifier()
		want := append([]byte{0x67, 0x45, 0x32, 0x81}, linkDesktopMacTestBytes(t, r.Bytes)...)
		if err != nil || !bytes.Equal(key, want) {
			t.Fatal("actual Unicode fallback + source PageID little endian", r.Text, err)
		}
	}
}

func TestLinkDesktopMachineKeyIncrementKeyBoundaries(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	config := f.Configs[0]
	vk, dk := linkDesktopMacTestBytes(t, config.ValidationKey), linkDesktopMacTestBytes(t, config.DecryptionKey)
	if _, err := newLinkDesktopMachineKey(1, nil, dk, "AES", 1, false); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("unresolved AutoGenerate replaced with fixture/default", err)
	}
	for _, key := range [][]byte{vk[:19], append(bytes.Clone(vk), 1)} {
		_, err := newLinkDesktopMachineKey(1, key, dk, "AES", 1, false)
		linkDesktopCollectionTestFailure(t, err, "ConfigurationErrorsException")
	}
	for _, algorithm := range []string{"DES", "3DES", "AES"} {
		_, err := newLinkDesktopMachineKey(1, vk, make([]byte, 10), algorithm, 1, false)
		linkDesktopCollectionTestFailure(t, err, "ConfigurationErrorsException")
	}
}

func TestLinkDesktopMachineKeyIncrementHashGuards(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	m := linkDesktopMacTestKey(t, f, 1)
	for _, args := range [][2]int{{0, 0}, {3, 3}, {-1, 4}, {0, 49}} {
		_, err := m.hash(make([]byte, 48), nil, args[0], args[1])
		linkDesktopCollectionTestFailure(t, err, "ArgumentException")
	}
	if _, err := m.hash(make([]byte, 8), nil, 3, 7); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("unproved native memory range became managed success", err)
	}
}

func TestLinkDesktopMachineKeyIncrementDecodeCommit(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	r := f.Encodings[2]
	m := linkDesktopMacTestKey(t, f, r.Config)
	data := linkDesktopMacTestBytes(t, r.Output)
	data[len(data)-1] ^= 1
	length := -991
	if _, err := m.decoded(data, linkDesktopMacTestBytes(t, r.Modifier), 0, len(data), &length); err == nil || length != -991 {
		t.Fatal("failed MAC must not commit byref length", err, length)
	}
}

func TestLinkDesktopMachineKeyIncrementEncodeFailureCommit(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	m := linkDesktopMacTestKey(t, f, 2)
	m.Random = bytes.NewReader(nil)
	data, length := make([]byte, 48), 7
	before := bytes.Clone(data)
	if _, err := m.encoded(data, []byte{2}, 0, &length); err == nil || length != 27 || bytes.Equal(data, before) {
		t.Fatal("HashData write/length commit must precede encryption RNG failure", err, length)
	}
}

func TestLinkDesktopMachineKeyIncrementPageCacheOrder(t *testing.T) {
	var calls []string
	formatter := &linkDesktopObjectStringFormatter{Page: &linkDesktopObjectFormatterPage{ClientIdentifier: func() (uint32, error) { calls = append(calls, "id"); return 17, nil }, ViewStateUserKey: func() (legacy.Text, error) { calls = append(calls, "userkey"); return legacy.TextFromString("u"), nil }}}
	first, err := formatter.macKeyModifier()
	if err != nil || !reflect.DeepEqual(calls, []string{"id", "userkey"}) {
		t.Fatal("Page ID before UserKey", err, calls)
	}
	formatter.Page.ClientIdentifier = nil
	if next, err := formatter.macKeyModifier(); err != nil || &next[0] != &first[0] {
		t.Fatal("non-null modifier cache must bypass changed getters", err)
	}
}

func TestLinkDesktopMachineKeyIncrementPagePersisterRealMAC(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	policy := &linkDesktopObjectFormatterPage{Page: p, Keys: linkDesktopMacTestKey(t, f, 1), RequiresEncryption: func() (bool, error) { return false, nil }, ContainsEncrypted: func() (bool, error) { return false, nil }, EnableMAC: func() (bool, error) { return true, nil }, ClientIdentifier: func() (uint32, error) { return 0x12345, nil }, ViewStateUserKey: func() (legacy.Text, error) { return nil, nil }}
	if err := bindLinkDesktopPageObjectFormatter(p, policy); err != nil {
		t.Fatal(err)
	}
	h := linkDesktopPersisterTestHidden(t, p)
	h.ViewState = &linkDesktopStatePair{First: legacy.TextFromString("new-real-mac"), Second: int32(61)}
	h.ControlState = &linkDesktopStateDictionary{}
	wantView := h.ViewState
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}
	p.RequestValues = func() (any, error) { return &struct{}{}, nil }
	p.RequestViewState = func() (legacy.Text, error) { return p.ClientState, nil }
	h.ViewState, h.ControlState = nil, nil
	if err := h.Load(); err != nil || !reflect.DeepEqual(h.ViewState, wantView) {
		t.Fatal("same Page hidden save -> authenticated string -> hidden load", err)
	}
	data, err := base64.StdEncoding.DecodeString(p.ClientState.String())
	if err != nil {
		t.Fatal(err)
	}
	data[0] ^= 1
	p.ClientState = legacy.TextFromString(base64.StdEncoding.EncodeToString(data))
	p.ThrowViewStateError = func(error, legacy.Text) error { t.Fatal("native immediate-inner rethrow was bypassed"); return nil }
	if err := h.Load(); err == nil {
		t.Fatal("hidden persister accepted forged authenticated state")
	} else if _, ok := err.(*linkDesktopObjectFormatterMACError); !ok {
		t.Fatal("wrong shared-persister error graph", err)
	}
}

func TestLinkDesktopMachineKeyIncrementPageEncryptedRoundtrip(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	m := linkDesktopMacTestKey(t, f, 3)
	m.Random = bytes.NewReader(make([]byte, 24))
	p := linkDesktopPersisterTestPage(t, linkDesktopPersisterTestOwner(t))
	policy := &linkDesktopObjectFormatterPage{Page: p, Keys: m, RequiresEncryption: func() (bool, error) { return true, nil }, ContainsEncrypted: func() (bool, error) { return true, nil }, ClientIdentifier: func() (uint32, error) { return 42, nil }, ViewStateUserKey: func() (legacy.Text, error) { return legacy.TextFromString("key"), nil }}
	if err := bindLinkDesktopPageObjectFormatter(p, policy); err != nil {
		t.Fatal(err)
	}
	h := linkDesktopPersisterTestHidden(t, p)
	h.ViewState = &linkDesktopStatePair{First: true, Second: int32(19)}
	want := h.ViewState
	if err := h.Save(); err != nil {
		t.Fatal(err)
	}
	h.ViewState = nil
	p.RequestValues = func() (any, error) { return &struct{}{}, nil }
	p.RequestViewState = func() (legacy.Text, error) { return p.ClientState, nil }
	if err := h.Load(); err != nil || !reflect.DeepEqual(h.ViewState, want) {
		t.Fatal("encrypted same-persister save/decrypt/load", err)
	}
}

func TestLinkDesktopMachineKeyIncrementMACBeforeParser(t *testing.T) {
	f := linkDesktopMacTestFixture(t)
	m := linkDesktopMacTestKey(t, f, 1)
	formatter := &linkDesktopObjectStringFormatter{Keys: m, MacKey: []byte{1}}
	data := append([]byte{255, 1, 255}, make([]byte, 20)...)
	if _, err := formatter.deserialize(legacy.TextFromString(base64.StdEncoding.EncodeToString(data))); err == nil {
		t.Fatal("unrecognized state accepted before MAC")
	} else if _, ok := err.(*linkDesktopObjectFormatterMACError); !ok {
		t.Fatal("object parser ran before MAC verification", err)
	}
}

func TestLinkDesktopMachineKeyIncrementPolicyPending(t *testing.T) {
	formatter := &linkDesktopObjectStringFormatter{Page: &linkDesktopObjectFormatterPage{}}
	if _, err := formatter.serialize(true); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("missing real Page policy became default flags", err)
	}
	linkDesktopCollectionTestFailure(t, func() error { _, err := formatter.deserialize(legacy.Text{}); return err }(), "ArgumentNullException")
	formatter.Page.ContainsEncrypted = func() (bool, error) { return true, nil }
	if _, err := formatter.deserialize(legacy.TextFromString("/wFn")); !errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatal("missing resolved encryption keys became forged MAC error", err)
	}
}
