package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
)

func nativeGamesDirectoryOriginalBodySlots(class auth.ClassInfo, ads *auth.WAPAdShowModel) frontend.NativeGamesDirectorySourceSlots {
	return frontend.NativeGamesDirectorySourceSlots{Introduce: class.Introduce, AdTop: ads.SecondShowTop.String(), AdDown: ads.SecondShowDown.String(), DownTip: class.DownTip}
}
