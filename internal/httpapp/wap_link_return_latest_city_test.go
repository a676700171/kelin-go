package httpapp

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeLinkCitySettings(t *testing.T, value string) *legacy.AppSettings {
	t.Helper()
	s, err := legacy.NewAppSettings(map[string]*string{"KL_Close_IPtoCity": &value})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Synthetic QQWry bytes exercise the parser, not the provenance or accuracy
// of any production city database. Four index rows preserve the latest binary
// search's last/first difference>1 requirement and source terminal boundary.
func nativeLinkCityData(flag byte) []byte {
	data := make([]byte, 180)
	binary.LittleEndian.PutUint32(data[0:], 8)
	binary.LittleEndian.PutUint32(data[4:], 29)
	for i := 0; i < 4; i++ {
		binary.LittleEndian.PutUint32(data[8+i*7:], uint32(i)<<30)
		offset := 48 + i*20
		data[12+i*7], data[13+i*7], data[14+i*7] = byte(offset), byte(offset>>8), byte(offset>>16)
		binary.LittleEndian.PutUint32(data[offset:], uint32(i)<<30|0x3fffffff)
		copy(data[offset+4:], []byte("CN\x00AREA\x00"))
	}
	if flag == 2 {
		data[92] = 2
		data[93], data[94], data[95] = 150, 0, 0
		copy(data[150:], []byte("CN.COM\x00"))
		copy(data[96:], []byte("CZ88.NET\x00"))
	}
	return data
}

func TestNativeLinkCityRealCloseSettingNeedsNoDataFile(t *testing.T) {
	for _, value := range []string{"", "1"} {
		owner, err := NewNativeLinkQQWryCity(nativeLinkCitySettings(t, value), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		city, err := owner.LocateNativeLinkCity(context.Background(), "not-a-file", nil)
		if err != nil || city == nil || len(city) != 0 {
			t.Fatal("actual disabled IP lookup accessed file or invented city")
		}
	}
	if _, err := NewNativeLinkQQWryCity(nil, t.TempDir()); err == nil {
		t.Fatal("missing appsetting provider became disabled city")
	}
}

func TestNativeLinkCityEnabledReadsOnlyConfiguredQQWryAndTransforms(t *testing.T) {
	for _, flag := range []byte{0, 2} {
		root := t.TempDir()
		dir := filepath.Join(root, "visiteCount")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "QQWry.Dat")
		data := nativeLinkCityData(flag)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		owner, err := NewNativeLinkQQWryCity(nativeLinkCitySettings(t, "0"), root)
		if err != nil {
			t.Fatal(err)
		}
		city, err := owner.LocateNativeLinkCity(context.Background(), path, legacy.TextFromString("192.0.2.60"))
		want := "cnarea"
		if flag == 2 {
			want = "cn"
		}
		if err != nil || city.String() != want {
			t.Fatal("real QQWry binary/string/redirect/lower transformations differ", city.String(), err)
		}
		after, err := os.ReadFile(path)
		if err != nil || sha256.Sum256(after) != sha256.Sum256(data) {
			t.Fatal("read-only city owner changed data file")
		}
		if _, err := owner.LocateNativeLinkCity(context.Background(), filepath.Join(root, "other.dat"), legacy.TextFromString("192.0.2.60")); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("request-controlled city path admitted")
		}
	}
}

func TestNativeLinkCityEnabledMissingCorruptAndUnqualifiedIPStayExplicit(t *testing.T) {
	root := t.TempDir()
	owner, err := NewNativeLinkQQWryCity(nativeLinkCitySettings(t, "0"), root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "visiteCount", "QQWry.Dat")
	if _, err := owner.LocateNativeLinkCity(context.Background(), path, legacy.TextFromString("192.0.2.60")); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("enabled missing city file returned fake empty success")
	}
	for _, ip := range []string{"not-an-ip", "2001:db8::1", "prefix128.1.2.3", "128.1.2"} {
		if _, err := owner.LocateNativeLinkCity(context.Background(), path, legacy.TextFromString(ip)); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("unqualified source regex/stale-state path became city success")
		}
	}
	for _, data := range [][]byte{{}, make([]byte, 8), {8, 0, 0, 0, 29, 0, 0, 0}} {
		if _, err := nativeLinkQQWryLookup(data, 0x80010203); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("corrupt QQWry state silently accepted")
		}
	}
}
