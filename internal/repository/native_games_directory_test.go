package repository

import (
	"strings"
	"testing"
)

func TestNativeGamesDirectoryUsesOneBoundedOriginalConfigList(t *testing.T) {
	query, args, err := nativeGamesDirectoryConfigQuery(1000)
	if err != nil || len(args) != 3 || args[0] != int64(1000) || args[1] != int32(100) || args[2] != int32(100) {
		t.Fatalf("original first hundred config-list bounds differ: %s %#v %v", query, args, err)
	}
	for _, required := range []string{"`wap2_games_config`", "siteid=?", "ORDER BY id DESC,HangBiaoShi ASC", "todayTimes,todayMoney", "LIMIT ?"} {
		if !strings.Contains(query, required) {
			t.Fatal("original list projection/order missing: " + required)
		}
	}
	for _, forbidden := range []string{"SUM(", "COUNT(", "gameen=", "INSERT ", "UPDATE "} {
		if strings.Contains(query, forbidden) {
			t.Fatal("directory list turned into another operation: " + forbidden)
		}
	}
	if _, _, err = nativeGamesDirectoryConfigQuery(0); err == nil {
		t.Fatal("unresolved site accepted")
	}
}
