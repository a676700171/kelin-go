package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPModifyNickRenderSteps = WAPMobileAdminRenderSteps

type WAPModifyRemarkRenderSteps struct {
	WAPMobileAdminRenderSteps
	UserText func(any, string) (legacy.Text, error)
}

type WAPModifyHeadRenderSteps struct {
	WAPMobileAdminRenderSteps
	IndexOf      auth.WAPCultureIndexOf
	ConvertInt64 func(legacy.Text) (int64, error)
	Int64Text    func(int64) (legacy.Text, error)
}
