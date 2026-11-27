package render

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestAdminMidMatchesVerifiedOriginalSource(t *testing.T) {
	sum := sha256.Sum256([]byte(AdminMid()))
	if got := strings.ToUpper(hex.EncodeToString(sum[:])); got != "45ED25FFA32E54E102D8ADAF5A67217201D057E7BF095C84BDEE438C0473459A" {
		t.Fatalf("admin mid hash=%s", got)
	}
}
