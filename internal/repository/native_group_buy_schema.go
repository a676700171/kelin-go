package repository

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
)

// Complete actual 17-column SHOW CREATE, preserved as unnormalized evidence.
//
//go:embed testdata/native-group-buy-order-show-create.utf8.sql
var nativeGroupBuyOrderDDL string

// Complete formal capture; all eight varchar fields explicitly name the same
// utf8mb4 character set already inherited by the original complete witness.
//
//go:embed testdata/native-group-buy-order-formal-charset-show-create.utf8.sql
var nativeGroupBuyFormalOrderDDL string

const nativeGroupBuyOrderCaptureSHA = "3DEB452F2D77EA9ADDE8A9C56A81EAB72FCD7D30B0A676AF22CDB5A4726D89CD"
const nativeGroupBuyFormalOrderCaptureSHA = "1B77238C4C4463F845031730C57FE3339B0AC2595EF861E8A18C094DF762133A"

func nativeGroupBuyOrderDDLMatches(observed string) bool {
	if fmt.Sprintf("%X", sha256.Sum256([]byte(nativeGroupBuyOrderDDL))) != nativeGroupBuyOrderCaptureSHA {
		return false
	}
	if fmt.Sprintf("%X", sha256.Sum256([]byte(nativeGroupBuyFormalOrderDDL))) != nativeGroupBuyFormalOrderCaptureSHA {
		return false
	}
	// Reuse only the existing exact complete comparison and allocator rule.
	// No charset stripping, column-presence matcher or caller-chosen witness.
	return nativeRelationsExactDDLMatches(nativeGroupBuyOrderDDL, observed) ||
		nativeRelationsExactDDLMatches(nativeGroupBuyFormalOrderDDL, observed)
}
