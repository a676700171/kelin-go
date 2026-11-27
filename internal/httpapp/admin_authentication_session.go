package httpapp

import (
	"strconv"

	"kelin-go/internal/auth"
)

func setAdminSession(session *ASPNETSession, m *auth.UserModel) bool {
	values := map[string]string{
		"Cache:UserName": m.Username, "Cache:NickName": m.Nickname, "Cache:ManagerLvl": m.ManagerLevel,
		"Cache:UserID": strconv.FormatInt(m.UserID, 10), "Cache:SiteId": strconv.FormatInt(m.SiteID, 10),
		"Cache:SiteSpace": strconv.FormatInt(m.SiteSpace, 10), "Cache:MySpace": strconv.FormatInt(m.MySpace, 10),
		"Cache:IsCheck": strconv.FormatInt(m.IsCheck, 10), "Cache:IsCheckSite": strconv.FormatInt(m.IsCheckSite, 10),
		"Cache:siteVIP": m.SiteVIP, "Cache:siteVersion": m.Version,
		"Cache:MaxFileSize": strconv.FormatInt(m.MaxFileSize, 10), "Cache:UpFileType": m.UpFileType,
	}
	for key, value := range values {
		if !session.SetString(key, value) {
			return false
		}
	}
	return true
}

func setAdminOwnerSession(session *ASPNETSession, owner *auth.UserModel, adminIsCheckSite int64) bool {
	values := map[string]string{
		"Cache:UserName": owner.Username, "Cache:SiteSpace": strconv.FormatInt(owner.SiteSpace, 10),
		"Cache:MySpace": strconv.FormatInt(owner.MySpace, 10), "Cache:IsCheck": strconv.FormatInt(owner.IsCheck, 10),
		"Cache:IsCheckSite": strconv.FormatInt(adminIsCheckSite, 10), "Cache:siteVIP": owner.SiteVIP,
		"Cache:siteVersion": owner.Version, "Cache:MaxFileSize": strconv.FormatInt(owner.MaxFileSize, 10),
		"Cache:UpFileType": owner.UpFileType,
	}
	for key, value := range values {
		if !session.SetString(key, value) {
			return false
		}
	}
	return true
}
