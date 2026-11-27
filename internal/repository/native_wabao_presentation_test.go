package repository

import (
	"strings"
	"testing"
)

func TestNativeWaBaoNicknameBatchUsesOriginalJoinedTop50AndZero(t *testing.T) {
	query, args, err := nativeWaBaoNicknameQuery(1000, []int64{7, 2, 7})
	if err != nil || len(args) != 4 || args[0] != int64(1000) || args[1] != int64(7) || args[2] != int64(2) || args[3] != int64(7) {
		t.Fatal(query, args, err)
	}
	for _, original := range []string{"LEFT OUTER JOIN fcount f ON u.userid=f.userid", "userid IN(?,?,?,0)", "ORDER BY userid DESC,HangBiaoShi ASC LIMIT 50", "ORDER BY userid ASC,HangBiaoShi DESC LIMIT 50"} {
		if !strings.Contains(query, original) {
			t.Fatal("original batch changed", original, query)
		}
	}
	if strings.Contains(query, "DISTINCT") {
		t.Fatal("original view rows were deduplicated")
	}
}

func TestNativeWaBaoChatKeepsOriginalShowPageOneTotal100Window(t *testing.T) {
	for _, tc := range []struct{ show, last int64 }{{5, 5}, {100, 100}, {150, 100}} {
		query, args, err := nativeWaBaoChatQuery(1000, tc.show)
		if err != nil || len(args) != 3 || args[0] != int64(1000) || args[1] != int32(tc.show) || args[2] != int32(tc.last) {
			t.Fatal(query, args, err)
		}
		if !strings.HasPrefix(query, "SELECT id,siteid,gameEn,gameCn,userid,nickName,content,addtime,ischeck,HangBiaoShi FROM ") {
			t.Fatal("original ten-column chat projection changed", query)
		}
		if !strings.Contains(query, "`wap2_games_chat`") || !strings.Contains(query, "ORDER BY id DESC,HangBiaoShi ASC") || !strings.Contains(query, "ORDER BY id ASC,HangBiaoShi DESC") {
			t.Fatal(query)
		}
	}
}

func TestNativeWaBaoPresentationSQLRejectsInvalidScopeBeforePool(t *testing.T) {
	if _, _, err := nativeWaBaoNicknameQuery(0, nil); err == nil {
		t.Fatal("empty site")
	}
	if _, _, err := nativeWaBaoChatQuery(1000, 0); err == nil {
		t.Fatal("invalid chat window")
	}
	if _, _, err := nativeWaBaoChatQuery(1000, 2147483648); err == nil {
		t.Fatal("original SqlDbType.Int overflow accepted")
	}
}
