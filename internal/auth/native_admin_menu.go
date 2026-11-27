package auth

import "time"

// A stored menu assignment is data, not trusted HTML or an authorization grant.
type NativeAdminMenu struct {
	ID, SiteID, Rank, Marker      int64
	Name, Content, UserIDs, Style string
	AddedAt                       time.Time
}
