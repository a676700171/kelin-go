package render

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPMobileAdminRenderSteps struct {
	WAPBookLockRenderSteps
	VS func(*auth.WAPWMLContext) (legacy.Text, error)
}
