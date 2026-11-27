package repository

import (
	"strings"
	"testing"
)

func TestNativeRelationsAllocatorNormalizationPreservesCompleteTableOptions(t *testing.T) {
	for _, witness := range []string{nativeRelationsActionDDL, nativeRelationsLockDDL} {
		changed := strings.Replace(nativeRelationsAllocator.ReplaceAllString(witness, ""), "ENGINE=InnoDB", "ENGINE=InnoDB AUTO_INCREMENT=999999", 1)
		if !nativeRelationsExactDDLMatches(witness, changed) {
			t.Fatal("allocator-only table option rejected")
		}
		for _, drift := range []string{
			strings.Replace(changed, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
			strings.Replace(changed, "bigint", "int", 1),
			strings.Replace(changed, "utf8mb4_bin", "utf8mb4_general_ci", 1),
			changed + " ROW_FORMAT=COMPRESSED",
			strings.Replace(changed, "ENGINE=InnoDB", "ENGINE=InnoDB AUTO_INCREMENT=2", 1),
		} {
			if nativeRelationsExactDDLMatches(witness, drift) {
				t.Fatal("non-allocator schema drift accepted")
			}
		}
	}
}
