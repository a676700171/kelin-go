package auth

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeCharReplaceRawFormAndEmptyReplacement(t *testing.T){
	old:=legacy.TextFromString(" '<>&$0\r\n&amp; ")
	replacement:=legacy.TextFromString("")
	rule,err:=NativeCharReplaceAddModel(1000,2000,old,replacement)
	if err!=nil||!slices.Equal(rule.Old,old)||!slices.Equal(rule.New,replacement)||rule.MakerID!=2000||rule.SysType!="charReplace"||rule.HangBiaoShi!=0||rule.ThreeTop==nil||len(rule.ThreeTop)!=0||rule.ThreeDown==nil{t.Fatal(rule,err)}
	old[0]='x';if rule.Old[0]=='x'{t.Fatal("caller input aliased")}
}

func TestNativeCharReplaceRequiredAndInputDomains(t *testing.T){
	for _,old:=range []legacy.Text{legacy.TextFromString(""),legacy.TextFromString(" \r\n\t")} {
		if _,err:=NativeCharReplaceAddModel(1,2,old,legacy.TextFromString(""));!errors.Is(err,ErrNativeCharReplaceRequired){t.Fatal(err)}
	}
	for _,old:=range []legacy.Text{nil,{0xd800}} {
		if _,err:=NativeCharReplaceAddModel(1,2,old,legacy.TextFromString(""));!errors.Is(err,ErrNativeCharReplaceInput){t.Fatal(err)}
	}
	if _,err:=NativeCharReplaceAddModel(0,2,legacy.TextFromString("a"),legacy.TextFromString(""));!errors.Is(err,ErrNativeCharReplaceInput){t.Fatal(err)}
}

func TestNativeCharReplaceModifyWitnessedMakerZeroAndClone(t *testing.T){
	current:=NativeCharReplaceRule{ID:3,SiteID:1,MakerID:77,HangBiaoShi:4,SysType:"charReplace",Old:legacy.TextFromString("old"),New:legacy.TextFromString("new"),ThreeTop:legacy.TextFromString("third"),ThreeDown:legacy.TextFromString("")}
	updated,err:=NativeCharReplaceModifyModel(current,legacy.TextFromString(" ' < "),legacy.TextFromString(""))
	if err!=nil||updated.MakerID!=0||updated.HangBiaoShi!=4||updated.ID!=3||updated.SiteID!=1||updated.Old.String()!=" ' < "||updated.New.String()!=""||current.MakerID!=77{t.Fatal(updated,current,err)}
	updated.ThreeTop[0]='x';if current.ThreeTop.String()!="third"{t.Fatal("current model aliased")}
}

func TestNativeCharReplaceSharedCacheKey(t *testing.T){
	key,err:=NativeCharReplaceCacheKey(1000);if err!=nil||key.String()!="CharReplaceToChar1000"{t.Fatal(key,err)}
	if _,err:=NativeCharReplaceCacheKey(0);!errors.Is(err,ErrNativeCharReplaceInput){t.Fatal(err)}
}
