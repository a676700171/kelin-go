package auth

import "kelin-go/internal/legacy"

// All sixteen source wap_PageModel_Model properties, including fields not
// used by the view wrapper. Zero values retain CLR model construction defaults.
type WAPReferencePageModel struct {
	ID, SiteID, TypeID, Rank, IsHidden, MakeID, IsSystem, HangBiaoShi int64
	PageName, HTMLCode, Part, Ver, KeyClassID, KeyFunction, Images    legacy.Text
	AddTime                                                           legacy.CLRDateTimeValue
}
