package auth

import "kelin-go/internal/legacy"

// Original sys_ad_show_Model has no field initializers in its constructor.
type WAPAdShowModel struct {
	ID             int64       `json:"id"`
	SiteID         int64       `json:"siteid"`
	SysType        legacy.Text `json:"systype"`
	SecondShowTop  legacy.Text `json:"secondShowTop"`
	SecondShowDown legacy.Text `json:"secondShowDown"`
	ThreeShowTop   legacy.Text `json:"threeShowTop"`
	ThreeShowDown  legacy.Text `json:"threeShowDown"`
	HangBiaoShi    int64       `json:"HangBiaoShi"`
	MakerID        int64       `json:"makerid"`
}

func NewWAPAdShowModel() *WAPAdShowModel { return &WAPAdShowModel{} }
