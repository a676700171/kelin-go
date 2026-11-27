package staticassets

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestReferenceReplyAvatar64MatchesExtractedOriginal(t *testing.T) {
	for _, path := range []string{"/bbs/head/64.gif", "/BBS/HEAD/64.GIF"} {
		body, contentType, ok := Read(path)
		if !ok || len(body) != 474 || contentType != "image/gif" || fmt.Sprintf("%X", sha256.Sum256(body)) != "6CE036F2A892AA639C8F47D76B677986578FBD1F607636130494809B1579ADF6" {
			t.Fatal(path, ok, len(body), contentType)
		}
	}
}
