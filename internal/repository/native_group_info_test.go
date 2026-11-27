package repository

import (
	"fmt"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeGroupInfoStoredCardsSiteOrderAndFirst100(t *testing.T) {
	rows := []*auth.WAPSmallTypeModel{{ID: 1, SiteID: 1001, SysType: legacy.TextFromString("card")}, {ID: 2, SiteID: 1000, SysType: legacy.TextFromString("news")}}
	for id := int64(3); id < 123; id++ {
		kind := "card"
		if id%2 == 0 {
			kind = "CARD "
		}
		rows = append(rows, &auth.WAPSmallTypeModel{ID: id, SiteID: 1000, Rank: id, SysType: legacy.TextFromString(kind)})
	}
	got, err := nativeGroupInfoFirst100(rows, 1000)
	if err != nil || len(got) != 100 || got[0].ID != 3 || got[99].ID != 102 {
		t.Fatal(len(got), err)
	}
	rows = append(rows, &auth.WAPSmallTypeModel{ID: 122, SiteID: 1000, SysType: legacy.TextFromString("card")})
	if _, err = nativeGroupInfoFirst100(rows, 1000); err == nil {
		t.Fatal("unordered/duplicate native IDs accepted")
	}
	got, err = nativeGroupInfoFirst100(nil, 1000)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatal("empty list incorrectly became null/error", got, err)
	}
}

func TestNativeGroupInfoContactQueryReusesLiteralPlanNotBinaryCardFilter(t *testing.T) {
	query, args, err := parseWAPCardIDSQL(legacy.TextFromString("select * from [wap2_smallType] where siteid = 1000 and systype='card' and id in (102,104,0)"))
	if err != nil || len(args) != 4 || fmt.Sprint(args[0]) != "1000" || fmt.Sprint(args[1]) != "102" || fmt.Sprint(args[2]) != "104" || query != "SELECT * FROM `wap2_smallType` WHERE siteid=? AND id IN (?,?,?)" {
		t.Fatal(query, args, err)
	}
	for _, kind := range []string{"card", "CARD ", "Card"} {
		if ok, err := smallTypeCardEqual(kind); err != nil || !ok {
			t.Fatal("existing original card equality not retained", kind, err)
		}
	}
}
