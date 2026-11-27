package sql80resources

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestRegistrationNameEmbeddedResourceIdentity20261108(t *testing.T) {
	if !strings.EqualFold(hash(registrationNameBundleBytes), RegistrationNameBundleSHA256) || !strings.EqualFold(hash(originalBundleBytes), OriginalBundleSHA256) {
		t.Fatal("embedded original or registration resource bytes changed")
	}
	registration, err := RegistrationNameBundle()
	if err != nil || registration == nil || !strings.EqualFold(registration.Digest(), RegistrationNameBundleSHA256) {
		t.Fatal("registration resource failed validation", err)
	}
	original, err := OriginalBundle()
	if err != nil || original == nil || original == registration || !strings.EqualFold(original.Digest(), OriginalBundleSHA256) {
		t.Fatal("registration replaced the original cache/resource", err)
	}
	if registration.Profile() != original.Profile() || registration.Profile().CID != 0xD024 || registration.Profile().LCID != 0x804 || registration.Profile().Flags != 0x08030001 || registration.Profile().Version != 0 {
		t.Fatal("saved scalar profile changed")
	}
	if len(registration.code) != 1663 || len(original.code) != 1663 || len(registration.rom) != 27 || len(original.rom) != 24 {
		t.Fatal("resource code/ROM membership differs")
	}
}

func TestRegistrationNameEmbeddedCacheIsolation20261108(t *testing.T) {
	registration, err := RegistrationNameBundle()
	if err != nil {
		t.Fatal(err)
	}
	original, err := OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	var wait sync.WaitGroup
	for i := 0; i < 8; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			current, err := RegistrationNameBundle()
			if err != nil || current != registration {
				t.Error("registration cache not shared independently", err)
			}
			old, err := OriginalBundle()
			if err != nil || old != original || old == current {
				t.Error("registration cache replaced original", err)
			}
		}()
	}
	wait.Wait()
}

func TestRegistrationNameEmbeddedManifestDelta20261108(t *testing.T) {
	var original, registration Manifest
	if err := json.Unmarshal(originalBundleBytes, &original); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(registrationNameBundleBytes, &registration); err != nil {
		t.Fatal(err)
	}
	if len(original.Regions) != 24 || len(registration.Regions) != 27 || !reflect.DeepEqual(original.Regions, registration.Regions[:24]) {
		t.Fatal("original 24 ROM entries changed")
	}
	for i, expected := range []struct {
		address uint64
		hex     string
	}{{0x4256A3C, "73007300"}, {0x4256A40, "61006500"}, {0x4256A58, "6F006500"}} {
		region := registration.Regions[24+i]
		if region.Address != expected.address || region.Bytes != 4 || region.RawHex != expected.hex || region.KnownHex != "01010101" || region.Writable || region.Source != "pe-file-fixture" {
			t.Fatal("three-entry FILE projection changed", i)
		}
		data, err := hex.DecodeString(region.RawHex)
		if err != nil || !strings.EqualFold(region.SHA256, hash(data)) || !strings.EqualFold(region.KnownSHA256, hash([]byte{1, 1, 1, 1})) {
			t.Fatal("entry byte/mask digest changed", i, err)
		}
	}
	for i, left := range registration.Regions {
		for j, right := range registration.Regions {
			if i < j && left.Address < right.Address+right.Bytes && right.Address < left.Address+left.Bytes {
				t.Fatal("ROM overlap", i, j)
			}
		}
	}
	original.Regions, registration.Regions = nil, nil
	if !reflect.DeepEqual(original, registration) {
		t.Fatal("code, ABI, profile, module or other manifest field changed")
	}
	var oldFields, newFields map[string]json.RawMessage
	if err := json.Unmarshal(originalBundleBytes, &oldFields); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(registrationNameBundleBytes, &newFields); err != nil {
		t.Fatal(err)
	}
	if len(oldFields) != len(newFields) {
		t.Fatal("resource field membership changed")
	}
	for key, old := range oldFields {
		if key != "regions" && !bytes.Equal(old, newFields[key]) {
			t.Fatal("non-ROM raw JSON field changed", key)
		}
	}
}

func TestRegistrationNameEmbeddedTamperRejected20261108(t *testing.T) {
	changed := append(append([]byte(nil), registrationNameBundleBytes...), '\n')
	for _, tc := range []struct {
		name, pin string
		raw       []byte
	}{
		{"registration_tampered", RegistrationNameBundleSHA256, changed},
		{"original_under_registration_pin", RegistrationNameBundleSHA256, originalBundleBytes},
		{"registration_under_original_pin", OriginalBundleSHA256, registrationNameBundleBytes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bundle, err := LoadBundle(tc.raw, tc.pin)
			var failure *ResourceError
			if bundle != nil || !errors.As(err, &failure) || failure.Stage != "digest" {
				t.Fatal("mismatched resource admitted", err)
			}
		})
	}
}

func TestRegistrationNameOriginalResourceStillPending20261108(t *testing.T) {
	original, err := OriginalBundle()
	if err != nil {
		t.Fatal(err)
	}
	_, err = original.Equal(SQLText{Units: []uint16{'s', 's'}}, SQLText{Units: []uint16{0x00df}})
	var failure *InvocationError
	if !errors.As(err, &failure) || failure.Stage != "execution" || !strings.Contains(err.Error(), "unmapped memory access at 0x4256a3c/2") {
		t.Fatal("registration widened the original comparator resource", err)
	}
}
