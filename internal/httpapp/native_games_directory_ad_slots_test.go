package httpapp

import (
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeGamesDirectoryUsesOriginalSecondNotWaBaoThreeAds(t *testing.T) {
	ads := &auth.WAPAdShowModel{SecondShowTop: legacy.TextFromString("directory-second-top"), SecondShowDown: legacy.TextFromString("directory-second-down"), ThreeShowTop: legacy.TextFromString("wabao-three-top"), ThreeShowDown: legacy.TextFromString("wabao-three-down")}
	got := nativeGamesDirectoryOriginalBodySlots(auth.ClassInfo{Introduce: "intro", DownTip: "tail"}, ads)
	if got.AdTop != "directory-second-top" || got.AdDown != "directory-second-down" || got.Introduce != "intro" || got.DownTip != "tail" {
		t.Fatal(got)
	}
	index := nativeWaBaoOriginalIndexSource(NativeWaBaoIndexRead{Ads: ads}, "same-error")
	if index.AdTop != "wabao-three-top" || index.AdDown != "wabao-three-down" || index.Error != "same-error" || index.FinalError != index.Error {
		t.Fatal("waBao index must keep its original distinct Three slots and double ERROR", index)
	}
}
