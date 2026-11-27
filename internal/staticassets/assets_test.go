package staticassets

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestReadPreservesLegacyAssetsAndPathCasing(t *testing.T) {
	for _, test := range []struct {
		path, contentType string
		length            int
	}{
		{"/NetCSS/style.css", "text/css", 11106},
		{"/netimages/TOP_01.JPG", "image/jpeg", 11583},
		{"/VISITECOUNT/image/B3.GIF", "image/gif", 151},
	} {
		data, contentType, ok := Read(test.path)
		if !ok || len(data) != test.length || len(contentType) < len(test.contentType) || contentType[:len(test.contentType)] != test.contentType {
			t.Fatalf("path=%s ok=%t len=%d contentType=%q", test.path, ok, len(data), contentType)
		}
	}
}

func TestReadPreservesOriginalHomepageCSSImages(t *testing.T) {
	for _, test := range []struct {
		paths  []string
		length int
		hash   string
	}{
		{
			paths:  []string{"/CSS/images/orange/title.gif", "/css/images/orange/title.gif", "/cSs/ImAgEs/OrAnGe/TiTlE.GiF"},
			length: 183,
			hash:   "1E0B5BD34DB1E52B21548AC461502DB7A90F3B2A9688CDE9EA5394B9FA87E973",
		},
		{
			paths:  []string{"/CSS/images/orange/tip3.gif", "/css/images/orange/tip3.gif", "/cSs/ImAgEs/OrAnGe/TiP3.GiF"},
			length: 43,
			hash:   "CF4724B2F736ED1A0AE6BC28F1EAD963D9CD2C1FD87B6EF32E7799FC1C5C8BDA",
		},
	} {
		for _, path := range test.paths {
			t.Run(path, func(t *testing.T) {
				data, contentType, ok := Read(path)
				if !ok || len(data) != test.length || contentType != "image/gif" {
					t.Fatalf("path=%s ok=%t len=%d contentType=%q", path, ok, len(data), contentType)
				}
				if hash := fmt.Sprintf("%X", sha256.Sum256(data)); hash != test.hash {
					t.Fatalf("original asset bytes changed: path=%s sha256=%s", path, hash)
				}
			})
		}
	}
	// The database CSS references this file, but the original asset is absent.
	for _, path := range []string{"/CSS/images/orange/tip2.jpg", "/css/images/orange/tip2.jpg", "/cSs/ImAgEs/OrAnGe/TiP2.JpG"} {
		if data, contentType, ok := Read(path); ok || data != nil || contentType != "" {
			t.Fatalf("missing original asset was fabricated: path=%s ok=%t len=%d contentType=%q", path, ok, len(data), contentType)
		}
	}
}
