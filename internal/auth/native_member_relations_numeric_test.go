package auth

import (
	"context"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeRelationsLatestNumericRejectsNegativeAndParseFailures(t *testing.T) {
	for _, item := range []struct {
		value string
		want  bool
	}{
		{"", false}, {" ", false}, {"-1", false}, {"-0", false}, {"  -1  ", false},
		{"\u00a0-1\u00a0", false}, {"0", true}, {"+0", true}, {"+10", true}, {" 10 ", true},
		{"1.0", false}, {"1e2", false}, {"9223372036854775807", true},
		{"9223372036854775808", false}, {"-9223372036854775808", false},
	} {
		t.Run(item.value, func(t *testing.T) {
			got, err := NativeMemberRelationsIsNumeric(legacy.TextFromString(item.value))
			if err != nil || got != item.want {
				t.Fatalf("latest IsNumeric(%q)=%v, %v; want %v", item.value, got, err, item.want)
			}
		})
	}
	old, err := legacy.CLRIsNumericZhCN(legacy.TextFromString("-1"))
	if err != nil || !old {
		t.Fatal("unrelated older global numeric contract changed")
	}
}

func TestNativeRelationsLatestNegativeFriendLimitFallsBackBeforeCount(t *testing.T) {
	for _, limit := range []string{"-1", "-0", "  -10  "} {
		t.Run(limit, func(t *testing.T) {
			var trace []string
			steps := nativeRelationsTestSteps(&trace)
			out, err := RunNativeMemberFriendAdd(context.Background(), nativeRelationsTestOwner(t),
				legacy.TextFromString("1002"), legacy.TextFromString("0"),
				legacy.TextFromString(limit), legacy.TextFromString("owner"), steps)
			if err != nil || out.Info != "OK" || !out.Inserted || !out.Notified || !out.ActionReturned {
				t.Fatalf("latest negative limit should fall back to 10: %+v %v %v", out, err, trace)
			}
		})
	}
}
