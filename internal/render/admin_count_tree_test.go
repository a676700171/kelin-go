package render

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestAdminCountTreeMatchesVerifiedOriginalLiteralRender(t *testing.T) {
	sum := sha256.Sum256([]byte(AdminCountTree()))
	if got := strings.ToUpper(hex.EncodeToString(sum[:])); got != "5089F477709E58B10C9BB2475E4E2EBBF1060FF0B602BE2C1340DD5A77E8FEFF" {
		t.Fatalf("admin count tree hash=%s", got)
	}
}
