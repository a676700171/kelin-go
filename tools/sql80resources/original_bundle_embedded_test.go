package sql80resources

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
)

func TestEmbeddedOriginalBundleIdentity(t *testing.T) {
	sum := sha256.Sum256(originalBundleBytes)
	if !strings.EqualFold(hex.EncodeToString(sum[:]), OriginalBundleSHA256) {
		t.Fatal("embedded original resource bytes changed")
	}
	bundle, err := OriginalBundle()
	if err != nil || bundle == nil || !strings.EqualFold(bundle.Digest(), OriginalBundleSHA256) {
		t.Fatal("embedded original resource failed validation", err)
	}
	profile := bundle.Profile()
	if profile.CID != 0xD024 || profile.LCID != 0x804 || profile.Flags != 0x08030001 || profile.Version != 0 {
		t.Fatal("embedded saved profile changed", profile)
	}
}

func TestEmbeddedOriginalBundleSharedImmutableResource(t *testing.T) {
	first, err := OriginalBundle()
	if err != nil || first == nil {
		t.Fatal("embedded resource unavailable", err)
	}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			bundle, err := OriginalBundle()
			if err != nil || bundle != first {
				t.Error("embedded loader did not retain the same validated immutable resource", err)
			}
		})
	}
	wait.Wait()
}

func TestEmbeddedOriginalBundleTamperRejectedBeforeInvocation(t *testing.T) {
	changed := append([]byte(nil), originalBundleBytes...)
	changed = append(changed, '\n')
	if _, err := LoadBundle(changed, OriginalBundleSHA256); err == nil {
		t.Fatal("different resource bytes admitted under the original digest")
	}
}
