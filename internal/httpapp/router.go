package httpapp

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/staticassets"
)

type LoginKind string

const (
	WAPLogin   LoginKind = "wap"
	AdminLogin LoginKind = "admin"
)

// Response preserves raw bytes and repeated headers such as Set-Cookie.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

type LoginFlow interface {
	ServeLogin(context.Context, *http.Request, LoginKind) (Response, error)
}

type HomepagePreviewFlow interface {
	ServeHomepagePreview(context.Context, *http.Request) (Response, error)
}

type WAPHomepageFlow interface {
	ServeWAPHomepage(*gin.Context) error
}

type WAPLoginFlow interface{ ServeWAPLogin(*gin.Context) error }

type WAPBookListFlow interface {
	ServeWAPBookList(*gin.Context) error
}

type WAPBookViewFlow interface {
	ServeWAPBookView(*gin.Context) error
}

type WAPReferenceViewFlow interface {
	ServeWAPReferenceView(*gin.Context) error
}

type WAPReferenceUserInfoFlow interface {
	ReferenceUserInfoEnabled() bool
	ServeWAPReferenceUserInfo(*gin.Context) error
}

type WAPReferenceUserInfoMoreFlow interface {
	ReferenceUserInfoMoreEnabled() bool
	ServeWAPReferenceUserInfoMore(*gin.Context) error
}

type WAPReferenceActivityFlow interface {
	ReferenceActivityEnabled() bool
	ServeWAPReferenceActivity(*gin.Context) error
}

type WAPReferenceFriendListFlow interface {
	ReferenceFriendListEnabled() bool
	ServeWAPReferenceFriendList(*gin.Context) error
}

type WAPReferenceFriendWriteFlow interface {
	ReferenceFriendWriteEnabled() bool
	ServeWAPReferenceFriendDelete(*gin.Context) error
	ServeWAPReferenceFriendModify(*gin.Context) error
}

type WAPReferenceGuestbookFlow interface {
	ReferenceGuestbookEnabled() bool
	ServeWAPReferenceGuestbook(*gin.Context) error
}

type WAPReferenceGuestbookEditFlow interface {
	ReferenceGuestbookEnabled() bool
	ServeWAPReferenceGuestbookReply(*gin.Context) error
	ServeWAPReferenceGuestbookDelete(*gin.Context) error
	ServeWAPReferenceGuestbookFace(*gin.Context) error
}

type WAPReferenceListFlow interface {
	ServeWAPReferenceList(*gin.Context) error
}

type WAPBookReplyFlow interface {
	ServeWAPBookReply(*gin.Context) error
}

type WAPBookAddFlow interface {
	ServeWAPBookAdd(*gin.Context) error
}

type WAPBookAdminFlow interface {
	ServeWAPBookAdmin(*gin.Context) error
}

type WAPBookLockFlow interface {
	ServeWAPBookLock(*gin.Context) error
}

type WAPBookEndFlow interface{ ServeWAPBookEnd(*gin.Context) error }
type WAPBookDownFlow interface{ ServeWAPBookDown(*gin.Context) error }

type WAPBookTopFlow interface{ ServeWAPBookTop(*gin.Context) error }
type WAPBookTopAllFlow interface{ ServeWAPBookTopAll(*gin.Context) error }
type WAPBookGoodFlow interface{ ServeWAPBookGood(*gin.Context) error }
type WAPBookDelFlow interface{ ServeWAPBookDel(*gin.Context) error }
type WAPBookModFlow interface{ ServeWAPBookMod(*gin.Context) error }
type WAPBookCheckFlow interface{ ServeWAPBookCheck(*gin.Context) error }
type WAPBookModAddFlow interface{ ServeWAPBookModAdd(*gin.Context) error }
type WAPBookChangeFlow interface{ ServeWAPBookChange(*gin.Context) error }
type WAPBookReDelFlow interface{ ServeWAPBookReDel(*gin.Context) error }
type WAPBookReModFlow interface{ ServeWAPBookReMod(*gin.Context) error }
type WAPBookReTopFlow interface{ ServeWAPBookReTop(*gin.Context) error }
type WAPMyFileFlow interface{ ServeWAPMyFile(*gin.Context) error }
type WAPMyAlbumFlow interface{ ServeWAPMyAlbum(*gin.Context) error }
type WAPAlbumListFlow interface{ ServeWAPAlbumList(*gin.Context) error }
type WAPAlbumBookListFlow interface{ ServeWAPAlbumBookList(*gin.Context) error }
type WAPSigninFlow interface{ ServeWAPSignin(*gin.Context) error }
type WAPLinkAddFlow interface{ ServeWAPLinkAdd(*gin.Context) error }
type WAPLinkReturnFlow interface{ ServeWAPLinkReturn(*gin.Context) error }
type WAPLinkIndexFlow interface{ ServeWAPLinkIndex(*gin.Context) error }
type WAPLinkListFlow interface{ ServeWAPLinkList(*gin.Context) error }
type WAPLinkSearchFlow interface{ ServeWAPLinkSearch(*gin.Context) error }
type WAPLinkViewFlow interface{ ServeWAPLinkView(*gin.Context) error }
type WAPLinkVoteFlow interface{ ServeWAPLinkVote(*gin.Context) error }
type WAPLinkGFlow interface{ ServeWAPLinkG(*gin.Context) error }
type WAPLinkAdminDelFlow interface{ ServeWAPLinkAdminDel(*gin.Context) error }
type WAPLinkAdminDel00Flow interface{ ServeWAPLinkAdminDel00(*gin.Context) error }
type WAPLinkClassConfigAllFlow interface{ ServeWAPLinkClassConfigAll(*gin.Context) error }
type WAPLinkModifyFlow interface{ ServeWAPLinkModify(*gin.Context) error }
type WAPLinkAdminListFlow interface{ ServeWAPLinkAdminList(*gin.Context) error }
type WAPLinkChangeFlow interface{ ServeWAPLinkChange(*gin.Context) error }
type WAPLinkAdvertiseFlow interface{ ServeWAPLinkAdvertise(*gin.Context) error }
type WAPAlbumPublicListFlow interface{ ServeWAPAlbumPublicList(*gin.Context) error }
type WAPAlbumBookViewFlow interface{ ServeWAPAlbumBookView(*gin.Context) error }
type WAPAlbumBookReFlow interface{ ServeWAPAlbumBookRe(*gin.Context) error }
type WAPAlbumViewFlow interface{ ServeWAPAlbumView(*gin.Context) error }
type WAPAlbumUploadFlow interface{ ServeWAPAlbumUpload(*gin.Context) error }
type WAPLogoutFlow interface{ ServeWAPLogout(*gin.Context) error }
type WAPLoginWapFlow interface{ ServeWAPLoginWap(*gin.Context) error }
type WAPAdminWAPListFlow interface{ ServeWAPAdminWAPList(*gin.Context) error }
type WAPAdminWAPClassListFlow interface{ ServeWAPAdminWAPClassList(*gin.Context) error }

type BBSIndexFlow interface{ ServeBBSIndex(*gin.Context) error }
type WAPBBSAdminListFlow interface{ ServeWAPBBSAdminList(*gin.Context) error }

type WAPModifyUserInfoFlow interface{ ServeWAPModifyUserInfo(*gin.Context) error }
type WAPModifyPWFlow interface{ ServeWAPModifyPW(*gin.Context) error }
type WAPModifyInfoFlow interface{ ServeWAPModifyInfo(*gin.Context) error }
type WAPModifyNickFlow interface{ ServeWAPModifyNick(*gin.Context) error }
type WAPModifyRemarkFlow interface{ ServeWAPModifyRemark(*gin.Context) error }
type WAPModifyHeadFlow interface{ ServeWAPModifyHead(*gin.Context) error }
type WAPMessageListFlow interface{ ServeWAPMessageList(*gin.Context) error }
type WAPMessageListViewFlow interface{ ServeWAPMessageListView(*gin.Context) error }
type WAPMessageListAddFlow interface{ ServeWAPMessageListAdd(*gin.Context) error }
type WAPMessageListDelFlow interface{ ServeWAPMessageListDel(*gin.Context) error }
type WAPMyFavoritesFlow interface{ ServeWAPMyFavorites(*gin.Context) error }
type WAPFavoritesListFlow interface{ ServeWAPFavoritesList(*gin.Context) error }
type WAPFavoritesAddFlow interface{ ServeWAPFavoritesAdd(*gin.Context) error }
type WAPFavoritesChangeFlow interface{ ServeWAPFavoritesChange(*gin.Context) error }
type WAPFavoritesDeleteFlow interface{ ServeWAPFavoritesDelete(*gin.Context) error }
type WAPFavoritesAdminFlow interface{ ServeWAPFavoritesAdmin(*gin.Context) error }
type WAPFavoritesAdminModFlow interface{ ServeWAPFavoritesAdminMod(*gin.Context) error }
type WAPFavoritesSubjectDeleteFlow interface{ ServeWAPFavoritesSubjectDelete(*gin.Context) error }
type WAPBaseSiteModifyWMLFlow interface{ ServeWAPBaseSiteModifyWML(*gin.Context) error }
type WAPBaseSiteModifyWML00Flow interface{ ServeWAPBaseSiteModifyWML00(*gin.Context) error }
type WAPBaseSiteModifyWMLInfoFlow interface{ ServeWAPBaseSiteModifyWMLInfo(*gin.Context) error }
type WAPModifySMSCloseFlow interface{ ServeWAPModifySMSClose(*gin.Context) error }
type WAPModifySMSFlow interface{ ServeWAPModifySMS(*gin.Context) error }
type WAPModifyDomainFlow interface{ ServeWAPModifyDomain(*gin.Context) error }
type WAPModifyRightFlow interface{ ServeWAPModifyRight(*gin.Context) error }
type WAPSmallTypeListFlow interface{ ServeWAPSmallTypeList(*gin.Context) error }
type WAPSmallTypeModFlow interface{ ServeWAPSmallTypeMod(*gin.Context) error }
type WAPSmallTypeDelFlow interface{ ServeWAPSmallTypeDel(*gin.Context) error }
type WAPToGroupViewFlow interface{ ServeWAPToGroupView(*gin.Context) error }
type WAPToGroupInfoFlow interface{ ServeWAPToGroupInfo(*gin.Context) error }
type WAPToGroupBuyFlow interface{ ServeWAPToGroupBuy(*gin.Context) error }
type WAPToMoneyInfoFlow interface{ ServeWAPToMoneyInfo(*gin.Context) error }
type WAPBookSearchFlow interface{ ServeWAPBookSearch(*gin.Context) error }
type WAPBookListRankFlow interface{ ServeWAPBookListRank(*gin.Context) error }
type WAPGamesIndexFlow interface{ ServeWAPGamesIndex(*gin.Context) error }
type WAPToTimeInfoFlow interface{ ServeWAPToTimeInfo(*gin.Context) error }
type WAPToLvlInfoFlow interface{ ServeWAPToLvlInfo(*gin.Context) error }

type SiteIndexFlow interface {
	ServeSiteIndex(*gin.Context) error
}

type AdminLayoutTipFlow interface {
	ServeAdminLayoutTip(*gin.Context, bool) error
}

type AdminUBBFlow interface {
	ServeAdminUBB(*gin.Context) error
}

type SitePreviewFlow interface {
	ServeSitePreview(*gin.Context) error
}

type WapIndexEditFlow interface {
	ServeWapIndexEdit(*gin.Context) error
}

type RegistrationFlow interface {
	ServeRegistration(context.Context, *http.Request) (Response, error)
}

type AdminCaptchaFlow interface {
	ServeAdminCaptcha(context.Context, *http.Request) (Response, error)
}

type LicenseManagementFlow interface {
	ServeLicenseManagement(context.Context, *http.Request) (Response, error)
}

type AdminIndexFlow interface {
	ServeAdminIndex(context.Context, *http.Request) (Response, error)
}

type AdminTopFlow interface {
	ServeAdminTop(context.Context, *http.Request) (Response, error)
}

type AdminLeftFlow interface {
	ServeAdminLeft(context.Context, *http.Request) (Response, error)
}

type AdminMidFlow interface {
	ServeAdminMid(context.Context, *http.Request) (Response, error)
}

type AdminCountTreeFlow interface {
	ServeAdminCountTree(context.Context, *http.Request) (Response, error)
}

type AdminClassTreeFlow interface {
	ServeAdminClassTree(context.Context, *http.Request) (Response, error)
}

type AdminAddClassFlow interface {
	ServeAdminAddClass(context.Context, *http.Request) (Response, error)
}

type AdminVisiteIndexFlow interface {
	ServeAdminVisiteIndex(context.Context, *http.Request) (Response, error)
}

type AdminVisiteDetailFlow interface {
	ServeAdminVisiteDetail(context.Context, *http.Request) (Response, error)
}

type AdminVisiteMonthFlow interface {
	ServeAdminVisiteMonth(context.Context, *http.Request) (Response, error)
}

type AdminVisiteDayFlow interface {
	ServeAdminVisiteDay(context.Context, *http.Request) (Response, error)
}

type AdminVisiteWeekFlow interface {
	ServeAdminVisiteWeek(context.Context, *http.Request) (Response, error)
}

type AdminVisiteHourFlow interface {
	ServeAdminVisiteHour(context.Context, *http.Request) (Response, error)
}

type AdminVisiteSystemFlow interface {
	ServeAdminVisiteSystem(context.Context, *http.Request) (Response, error)
}

type AdminVisiteSystemIndexFlow interface {
	ServeAdminVisiteSystemIndex(context.Context, *http.Request) (Response, error)
}

type PendingLoginFlow struct{}

func (PendingLoginFlow) ServeLogin(context.Context, *http.Request, LoginKind) (Response, error) {
	return Response{}, ErrCompatibilityPending
}

type WAPReferenceAjaxFlow interface {
	ReferenceAjaxEnabled() bool
	ServeWAPReferenceAjax(*gin.Context) error
}

func Router(login LoginFlow, auth Authenticator, registrations ...RegistrationFlow) *gin.Engine {
	unifiedStyle := false
	if flow, ok := login.(interface{ UnifiedPageStyleEnabled() bool }); ok {
		unifiedStyle = flow.UnifiedPageStyleEnabled()
	}
	writeResult := func(c *gin.Context, result Response) {
		styled := unifiedPageResponse(c.Request, result, unifiedStyle)
		if len(styled.Body) != len(result.Body) {
			c.Writer.Header().Del("Content-Length")
		}
		c.Status(styled.Status)
		_, _ = c.Writer.Write(styled.Body)
	}
	r := gin.New()
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false
	_ = r.SetTrustedProxies(nil)
	r.Use(func(c *gin.Context) {
		defer func() {
			if failure := recover(); failure != nil {
				// Do not dump the request, form, password, cookies or SID to logs.
				recordLegacyRequestPanic(c, failure)
				c.AbortWithStatus(http.StatusInternalServerError)
			}
		}()
		c.Next()
	})
	r.Use(bindOriginalIISClientIP())
	handler := func(kind LoginKind) gin.HandlerFunc {
		return func(c *gin.Context) {
			if kind == WAPLogin {
				if flow, ok := login.(WAPLoginFlow); ok {
					if err := flow.ServeWAPLogin(c); err != nil {
						recordLegacyRequestError(c, "/waplogin.aspx", "serve", err)
						if !c.Writer.Written() {
							unavailable(c)
						} else {
							// Preserve original headers/bytes already sent by Flush/End.
							c.Abort()
						}
					}
					return
				}
			}
			// Login activation was authorized. The configured flow now owns the
			// full request lifecycle; LoginPreviewFlow still rejects submissions
			// until a real original-compatible flow replaces it in main.
			if login == nil {
				unavailable(c)
				return
			}
			result, err := login.ServeLogin(c.Request.Context(), c.Request, kind)
			if err != nil {
				route := "/waplogin.aspx"
				if kind == AdminLogin {
					route = "/admin/login.aspx"
				}
				recordLegacyRequestError(c, route, "serve", err)
			}
			if err != nil || result.Status < 200 || result.Status > 599 {
				unavailable(c)
				return
			}
			for name, values := range result.Header {
				c.Writer.Header()[name] = append([]string(nil), values...)
			}
			writeResult(c, result)
			c.Abort()
		}
	}
	wap, admin := handler(WAPLogin), handler(AdminLogin)
	captcha := func(c *gin.Context) {
		flow, ok := login.(AdminCaptchaFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminCaptcha(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminIndex := func(c *gin.Context) {
		flow, ok := login.(AdminIndexFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminIndex(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminTop := func(c *gin.Context) {
		flow, ok := login.(AdminTopFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminTop(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminLeft := func(c *gin.Context) {
		flow, ok := login.(AdminLeftFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminLeft(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminMid := func(c *gin.Context) {
		flow, ok := login.(AdminMidFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminMid(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminCountTree := func(c *gin.Context) {
		flow, ok := login.(AdminCountTreeFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminCountTree(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminClassTree := func(c *gin.Context) {
		flow, ok := login.(AdminClassTreeFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminClassTree(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminAddClass := func(c *gin.Context) {
		flow, ok := login.(AdminAddClassFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminAddClass(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteIndex := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteIndexFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteIndex(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteDetail := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteDetailFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteDetail(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteMonth := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteMonthFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteMonth(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteDay := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteDayFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteDay(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteWeek := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteWeekFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteWeek(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteHour := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteHourFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteHour(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteSystem := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteSystemFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteSystem(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	adminVisiteSystemIndex := func(c *gin.Context) {
		flow, ok := login.(AdminVisiteSystemIndexFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeAdminVisiteSystemIndex(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	registration := func(c *gin.Context) {
		if len(registrations) == 0 || registrations[0] == nil {
			unavailable(c)
			return
		}
		result, err := registrations[0].ServeRegistration(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	licenseManagement := func(c *gin.Context) {
		flow, ok := login.(LicenseManagementFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeLicenseManagement(c.Request.Context(), c.Request)
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			c.Writer.Header()[name] = append([]string(nil), values...)
		}
		writeResult(c, result)
		c.Abort()
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Handle(method, "/admin/licensemanage.aspx", licenseManagement)
		r.Handle(method, "/admin/modifydomainreg.aspx", licenseManagement)
		r.Handle(method, "/admin/classtree.aspx", adminClassTree)
		r.Handle(method, "/admin/addclass.aspx", adminAddClass)
		r.Handle(method, "/waplogin.aspx", wap)
		r.Handle(method, "/admin/login.aspx", admin)
		r.Handle(method, "/wapreg.aspx", registration)
	}
	r.GET("/admin/creatimage.aspx", captcha)
	r.GET("/admin/index.aspx", adminIndex)
	r.GET("/admin/top.aspx", adminTop)
	r.GET("/admin/left.aspx", adminLeft)
	r.GET("/admin/mid.aspx", adminMid)
	r.GET("/visitecount/counttree.aspx", adminCountTree)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Handle(method, "/visitecount/index.aspx", adminVisiteIndex)
		r.Handle(method, "/visitecount/fydetal.aspx", adminVisiteDetail)
		r.Handle(method, "/visitecount/fymonth.aspx", adminVisiteMonth)
		r.Handle(method, "/visitecount/fyday.aspx", adminVisiteDay)
		r.Handle(method, "/visitecount/fyweek.aspx", adminVisiteWeek)
		r.Handle(method, "/visitecount/fyhour.aspx", adminVisiteHour)
		r.Handle(method, "/visitecount/fysystem.aspx", adminVisiteSystem)
		r.Handle(method, "/visitecount/systemindex.aspx", adminVisiteSystemIndex)
	}
	guard := RequireLogin(auth)
	homepage := func(c *gin.Context) {
		if c.Request.Method != http.MethodGet {
			unavailable(c)
			return
		}
		flow, ok := login.(HomepagePreviewFlow)
		if !ok {
			unavailable(c)
			return
		}
		result, err := flow.ServeHomepagePreview(c.Request.Context(), c.Request)
		if err != nil {
			recordLegacyRequestError(c, "/web/index.aspx", "preview", err)
		}
		if err != nil || result.Status < 200 || result.Status > 599 {
			unavailable(c)
			return
		}
		for name, values := range result.Header {
			for _, value := range values {
				c.Writer.Header().Add(name, value)
			}
		}
		styled := unifiedPageResponse(c.Request, result, unifiedStyle)
		if len(styled.Body) != len(result.Body) {
			c.Writer.Header().Del("Content-Length")
		}
		c.Data(styled.Status, styled.Header.Get("Content-Type"), styled.Body)
	}
	fullWAPHomepage := func(c *gin.Context) {
		flow, ok := login.(WAPHomepageFlow)
		if !ok {
			homepage(c)
			return
		}
		err := flow.ServeWAPHomepage(c)
		if err != nil {
			recordLegacyRequestError(c, "/wapindex.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			// Do not invent output when the flow stopped before committing.
			unavailable(c)
			return
		}
		if err != nil {
			// Response.End/Flush can already have sent original headers/bytes.
			// Replacing them with a migration error page would corrupt the reply.
			c.Abort()
			return
		}
		c.Abort()
	}
	bbsIndex := func(c *gin.Context) {
		flow, ok := login.(BBSIndexFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeBBSIndex(c)
		if !c.Writer.Written() {
			if err != nil {
				unavailable(c)
			} else {
				c.Status(http.StatusOK)
			}
		}
		c.Abort()
	}
	bookList := func(c *gin.Context) {
		flow, ok := login.(WAPBookListFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookList(c)
		if err != nil {
			recordLegacyRequestError(c, "/bbs/book_list.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		// Keep bytes already sent by the original End/Flush boundary.
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookView := func(c *gin.Context) {
		flow, ok := login.(WAPBookViewFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookView(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		// Preserve any original End/Flush prefix even if a later edge is pending.
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	referenceListFlow, hasReferenceList := login.(WAPReferenceListFlow)
	referenceList := func(c *gin.Context) {
		if !hasReferenceList {
			unavailable(c)
			return
		}
		err := referenceListFlow.ServeWAPReferenceList(c)
		if err != nil {
			recordLegacyRequestError(c, "/bbs/list.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceView := func(c *gin.Context) {
		flow, ok := login.(WAPReferenceViewFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPReferenceView(c)
		if err != nil {
			recordLegacyRequestError(c, "/bbs/view.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceUserInfoFlow, hasReferenceUserInfo := login.(WAPReferenceUserInfoFlow)
	referenceUserInfoMoreFlow, hasReferenceUserInfoMore := login.(WAPReferenceUserInfoMoreFlow)
	referenceUserInfoMoreEnabled := hasReferenceUserInfoMore && referenceUserInfoMoreFlow.ReferenceUserInfoMoreEnabled()
	referenceUserInfoMore := func(c *gin.Context) {
		if err := referenceUserInfoMoreFlow.ServeWAPReferenceUserInfoMore(c); err != nil {
			recordLegacyRequestError(c, "/bbs/userinfomore.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceActivityFlow, hasReferenceActivity := login.(WAPReferenceActivityFlow)
	myAlbumFlow, hasMyAlbum := login.(WAPMyAlbumFlow)
	albumListFlow, hasAlbumList := login.(WAPAlbumListFlow)
	albumBookListFlow, hasAlbumBookList := login.(WAPAlbumBookListFlow)
	signinFlow, hasSignin := login.(WAPSigninFlow)
	linkAddFlow, hasLinkAdd := login.(WAPLinkAddFlow)
	linkReturnFlow, hasLinkReturn := login.(WAPLinkReturnFlow)
	linkIndexFlow, hasLinkIndex := login.(WAPLinkIndexFlow)
	linkListFlow, hasLinkList := login.(WAPLinkListFlow)
	linkSearchFlow, hasLinkSearch := login.(WAPLinkSearchFlow)
	linkViewFlow, hasLinkView := login.(WAPLinkViewFlow)
	linkVoteFlow, hasLinkVote := login.(WAPLinkVoteFlow)
	linkGFlow, hasLinkG := login.(WAPLinkGFlow)
	linkAdminDelFlow, hasLinkAdminDel := login.(WAPLinkAdminDelFlow)
	linkAdminDel00Flow, hasLinkAdminDel00 := login.(WAPLinkAdminDel00Flow)
	linkClassConfigAllFlow, hasLinkClassConfigAll := login.(WAPLinkClassConfigAllFlow)
	linkAdminDel00 := func(c *gin.Context) {
		if !hasLinkAdminDel00 {
			unavailable(c)
			return
		}
		if err := linkAdminDel00Flow.ServeWAPLinkAdminDel00(c); err != nil {
			recordLegacyRequestError(c, "/link/admin_WAPdel00.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkClassConfigAll := func(c *gin.Context) {
		if !hasLinkClassConfigAll {
			unavailable(c)
			return
		}
		if err := linkClassConfigAllFlow.ServeWAPLinkClassConfigAll(c); err != nil {
			recordLegacyRequestError(c, "/link/classconfigall.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkChangeFlow, hasLinkChange := login.(WAPLinkChangeFlow)
	linkAdvertiseFlow, hasLinkAdvertise := login.(WAPLinkAdvertiseFlow)
	linkAdvertise := func(c *gin.Context) {
		if !hasLinkAdvertise {
			unavailable(c)
			return
		}
		if err := linkAdvertiseFlow.ServeWAPLinkAdvertise(c); err != nil {
			recordLegacyRequestError(c, "/link/admin_WAPadvertise.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkChange := func(c *gin.Context) {
		if !hasLinkChange {
			unavailable(c)
			return
		}
		if err := linkChangeFlow.ServeWAPLinkChange(c); err != nil {
			recordLegacyRequestError(c, "/link/admin_WAPchange.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkAdminListFlow, hasLinkAdminList := login.(WAPLinkAdminListFlow)
	linkAdminList := func(c *gin.Context) {
		if !hasLinkAdminList {
			unavailable(c)
			return
		}
		if err := linkAdminListFlow.ServeWAPLinkAdminList(c); err != nil {
			recordLegacyRequestError(c, "/link/admin_userlistWAP.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkModifyFlow, hasLinkModify := login.(WAPLinkModifyFlow)
	linkModify := func(c *gin.Context) {
		if !hasLinkModify {
			unavailable(c)
			return
		}
		if err := linkModifyFlow.ServeWAPLinkModify(c); err != nil {
			recordLegacyRequestError(c, "/link/admin_WAPmodify.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkAdminDel := func(c *gin.Context) {
		if !hasLinkAdminDel {
			unavailable(c)
			return
		}
		if err := linkAdminDelFlow.ServeWAPLinkAdminDel(c); err != nil {
			recordLegacyRequestError(c, "/link/admin_WAPdel.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkView := func(c *gin.Context) {
		if !hasLinkView {
			unavailable(c)
			return
		}
		if err := linkViewFlow.ServeWAPLinkView(c); err != nil {
			recordLegacyRequestError(c, "/link/book_view.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkVote := func(c *gin.Context) {
		if !hasLinkVote {
			unavailable(c)
			return
		}
		if err := linkVoteFlow.ServeWAPLinkVote(c); err != nil {
			recordLegacyRequestError(c, "/link/vote.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkG := func(c *gin.Context) {
		if !hasLinkG {
			unavailable(c)
			return
		}
		if err := linkGFlow.ServeWAPLinkG(c); err != nil {
			recordLegacyRequestError(c, "/link/g.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkSearch := func(c *gin.Context) {
		if !hasLinkSearch {
			unavailable(c)
			return
		}
		if err := linkSearchFlow.ServeWAPLinkSearch(c); err != nil {
			recordLegacyRequestError(c, "/link/book_search.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkList := func(c *gin.Context) {
		if !hasLinkList {
			unavailable(c)
			return
		}
		if err := linkListFlow.ServeWAPLinkList(c); err != nil {
			recordLegacyRequestError(c, "/link/book_list.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkIndex := func(c *gin.Context) {
		if !hasLinkIndex {
			unavailable(c)
			return
		}
		if err := linkIndexFlow.ServeWAPLinkIndex(c); err != nil {
			recordLegacyRequestError(c, "/link/index.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkReturn := func(c *gin.Context) {
		if !hasLinkReturn {
			unavailable(c)
			return
		}
		if err := linkReturnFlow.ServeWAPLinkReturn(c); err != nil {
			recordLegacyRequestError(c, "/link/gourl.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	linkAdd := func(c *gin.Context) {
		if !hasLinkAdd {
			unavailable(c)
			return
		}
		if err := linkAddFlow.ServeWAPLinkAdd(c); err != nil {
			recordLegacyRequestError(c, "/link/admin_WAPadd.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	signin := func(c *gin.Context) {
		if err := signinFlow.ServeWAPSignin(c); err != nil {
			recordLegacyRequestError(c, "/Signin/Signin.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	albumPublicListFlow, hasAlbumPublicList := login.(WAPAlbumPublicListFlow)
	albumBookList := func(c *gin.Context) {
		if err := albumBookListFlow.ServeWAPAlbumBookList(c); err != nil {
			recordLegacyRequestError(c, "/album/book_list.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	albumPublicList := func(c *gin.Context) {
		if err := albumPublicListFlow.ServeWAPAlbumPublicList(c); err != nil {
			recordLegacyRequestError(c, "/album/list.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	albumBookViewFlow, hasAlbumBookView := login.(WAPAlbumBookViewFlow)
	albumBookReFlow, hasAlbumBookRe := login.(WAPAlbumBookReFlow)
	albumBookRe := func(c *gin.Context) {
		if err := albumBookReFlow.ServeWAPAlbumBookRe(c); err != nil {
			recordLegacyRequestError(c, "/album/book_re.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	albumViewFlow, hasAlbumView := login.(WAPAlbumViewFlow)
	albumUploadFlow, hasAlbumUpload := login.(WAPAlbumUploadFlow)
	albumUpload := func(c *gin.Context) {
		if err := albumUploadFlow.ServeWAPAlbumUpload(c); err != nil {
			recordLegacyRequestError(c, "/album/admin_WAPadd.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	albumView := func(c *gin.Context) {
		if err := albumViewFlow.ServeWAPAlbumView(c); err != nil {
			recordLegacyRequestError(c, "/album/view.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	albumBookView := func(c *gin.Context) {
		if err := albumBookViewFlow.ServeWAPAlbumBookView(c); err != nil {
			recordLegacyRequestError(c, "/album/book_view.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	albumList := func(c *gin.Context) {
		if err := albumListFlow.ServeWAPAlbumList(c); err != nil {
			recordLegacyRequestError(c, "/album/albumlist.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	myAlbum := func(c *gin.Context) {
		if err := myAlbumFlow.ServeWAPMyAlbum(c); err != nil {
			recordLegacyRequestError(c, "/album/myalbum.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceFriendListFlow, hasReferenceFriendList := login.(WAPReferenceFriendListFlow)
	referenceGuestbookFlow, hasReferenceGuestbook := login.(WAPReferenceGuestbookFlow)
	referenceGuestbookEnabled := hasReferenceGuestbook && referenceGuestbookFlow.ReferenceGuestbookEnabled()
	referenceGuestbook := func(c *gin.Context) {
		if err := referenceGuestbookFlow.ServeWAPReferenceGuestbook(c); err != nil {
			recordLegacyRequestError(c, "/bbs/userguessbook.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceGuestbookEditFlow, hasReferenceGuestbookEdit := login.(WAPReferenceGuestbookEditFlow)
	referenceGuestbookEditEnabled := hasReferenceGuestbookEdit && referenceGuestbookEditFlow.ReferenceGuestbookEnabled()
	referenceGuestbookEdit := func(kind string) gin.HandlerFunc {
		return func(c *gin.Context) {
			path, serve := "/bbs/userguessbook_re.aspx", referenceGuestbookEditFlow.ServeWAPReferenceGuestbookReply
			switch kind {
			case "delete":
				path, serve = "/bbs/userguessbook_del.aspx", referenceGuestbookEditFlow.ServeWAPReferenceGuestbookDelete
			case "face":
				path, serve = "/bbs/userguessbook_pic.aspx", referenceGuestbookEditFlow.ServeWAPReferenceGuestbookFace
			}
			if err := serve(c); err != nil {
				recordLegacyRequestError(c, path, "serve", err)
			}
			if !c.Writer.Written() {
				unavailable(c)
				return
			}
			c.Abort()
		}
	}
	referenceFriendWriteFlow, hasReferenceFriendWrite := login.(WAPReferenceFriendWriteFlow)
	referenceFriendWriteEnabled := hasReferenceFriendWrite && referenceFriendWriteFlow.ReferenceFriendWriteEnabled()
	referenceFriendWrite := func(modify bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			path, serve := "/bbs/friendlist_del.aspx", referenceFriendWriteFlow.ServeWAPReferenceFriendDelete
			if modify {
				path, serve = "/bbs/friendlist_mod.aspx", referenceFriendWriteFlow.ServeWAPReferenceFriendModify
			}
			if err := serve(c); err != nil {
				recordLegacyRequestError(c, path, "serve", err)
			}
			if !c.Writer.Written() {
				unavailable(c)
				return
			}
			c.Abort()
		}
	}
	referenceFriendListEnabled := hasReferenceFriendList && referenceFriendListFlow.ReferenceFriendListEnabled()
	referenceFriendList := func(c *gin.Context) {
		if err := referenceFriendListFlow.ServeWAPReferenceFriendList(c); err != nil {
			recordLegacyRequestError(c, "/bbs/friendlist.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceActivityEnabled := hasReferenceActivity && referenceActivityFlow.ReferenceActivityEnabled()
	referenceActivity := func(c *gin.Context) {
		if err := referenceActivityFlow.ServeWAPReferenceActivity(c); err != nil {
			recordLegacyRequestError(c, "/bbs/book_list_log.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceUserInfoEnabled := hasReferenceUserInfo && referenceUserInfoFlow.ReferenceUserInfoEnabled()
	referenceUserInfo := func(c *gin.Context) {
		if err := referenceUserInfoFlow.ServeWAPReferenceUserInfo(c); err != nil {
			recordLegacyRequestError(c, "/bbs/userinfo.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	referenceAjaxFlow, hasReferenceAjax := login.(WAPReferenceAjaxFlow)
	referenceAjaxEnabled := hasReferenceAjax && referenceAjaxFlow.ReferenceAjaxEnabled()
	referenceAjax := func(c *gin.Context) {
		err := referenceAjaxFlow.ServeWAPReferenceAjax(c)
		if err != nil {
			recordLegacyRequestError(c, "/bbs/ajax.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		c.Abort()
	}
	bookAdd := func(c *gin.Context) {
		flow, ok := login.(WAPBookAddFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookAdd(c)
		if err != nil {
			recordLegacyRequestError(c, "/bbs/book_view_add.aspx", "serve", err)
		}
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookAdmin := func(c *gin.Context) {
		flow, ok := login.(WAPBookAdminFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookAdmin(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookLock := func(c *gin.Context) {
		flow, ok := login.(WAPBookLockFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookLock(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookEnd := func(c *gin.Context) {
		flow, ok := login.(WAPBookEndFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookEnd(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookDown := func(c *gin.Context) {
		flow, ok := login.(WAPBookDownFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookDown(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookTop := func(c *gin.Context) {
		flow, ok := login.(WAPBookTopFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookTop(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookTopAll := func(c *gin.Context) {
		flow, ok := login.(WAPBookTopAllFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookTopAll(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookMod := func(c *gin.Context) {
		flow, ok := login.(WAPBookModFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookMod(c)
		if !c.Writer.Written() {
			if err != nil {
				unavailable(c)
			} else {
				c.Status(http.StatusOK)
			}
		}
		c.Abort()
	}
	bookCheck := func(c *gin.Context) {
		flow, ok := login.(WAPBookCheckFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookCheck(c)
		if !c.Writer.Written() {
			if err != nil {
				unavailable(c)
			} else {
				c.Status(http.StatusOK)
			}
		}
		c.Abort()
	}
	bookModAdd := func(c *gin.Context) {
		flow, ok := login.(WAPBookModAddFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookModAdd(c)
		if !c.Writer.Written() {
			if err != nil {
				unavailable(c)
			} else {
				c.Status(http.StatusOK)
			}
		}
		c.Abort()
	}
	bookChange := func(c *gin.Context) {
		flow, ok := login.(WAPBookChangeFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookChange(c)
		if !c.Writer.Written() {
			if err != nil {
				unavailable(c)
			} else {
				c.Status(http.StatusOK)
			}
		}
		c.Abort()
	}
	bookReAction := func(kind string) gin.HandlerFunc {
		return func(c *gin.Context) {
			var serve func(*gin.Context) error
			switch kind {
			case "del":
				if flow, ok := login.(WAPBookReDelFlow); ok {
					serve = flow.ServeWAPBookReDel
				}
			case "mod":
				if flow, ok := login.(WAPBookReModFlow); ok {
					serve = flow.ServeWAPBookReMod
				}
			case "top":
				if flow, ok := login.(WAPBookReTopFlow); ok {
					serve = flow.ServeWAPBookReTop
				}
			}
			if serve == nil {
				unavailable(c)
				return
			}
			err := serve(c)
			if !c.Writer.Written() {
				if err != nil {
					unavailable(c)
				} else {
					c.Status(http.StatusOK)
				}
			}
			c.Abort()
		}
	}
	bookReDel, bookReMod, bookReTop := bookReAction("del"), bookReAction("mod"), bookReAction("top")
	personalPage := func(logout bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			var serve func(*gin.Context) error
			if logout {
				if flow, ok := login.(WAPLogoutFlow); ok {
					serve = flow.ServeWAPLogout
				}
			} else {
				if flow, ok := login.(WAPMyFileFlow); ok {
					serve = flow.ServeWAPMyFile
				}
			}
			if serve == nil {
				unavailable(c)
				return
			}
			err := serve(c)
			if err != nil && !logout {
				recordLegacyRequestError(c, "/myfile.aspx", "serve", err)
			}
			if !c.Writer.Written() {
				if err != nil {
					unavailable(c)
				} else {
					c.Status(http.StatusOK)
				}
			}
			c.Abort()
		}
	}
	myFile, wapLogout := personalPage(false), personalPage(true)
	mobilePage := func(kind string) gin.HandlerFunc {
		return func(c *gin.Context) {
			var serve func(*gin.Context) error
			switch kind {
			case "login":
				if flow, ok := login.(WAPLoginWapFlow); ok {
					serve = flow.ServeWAPLoginWap
				}
			case "list":
				if flow, ok := login.(WAPAdminWAPListFlow); ok {
					serve = flow.ServeWAPAdminWAPList
				}
			case "class":
				if flow, ok := login.(WAPAdminWAPClassListFlow); ok {
					serve = flow.ServeWAPAdminWAPClassList
				}
			}
			if serve == nil {
				unavailable(c)
				return
			}
			err := serve(c)
			if !c.Writer.Written() {
				if err != nil {
					unavailable(c)
				} else {
					c.Status(http.StatusOK)
				}
			}
			c.Abort()
		}
	}
	loginWap, adminWAPList, adminWAPClassList := mobilePage("login"), mobilePage("list"), mobilePage("class")
	profilePage := func(kind string) gin.HandlerFunc {
		return func(c *gin.Context) {
			var serve func(*gin.Context) error
			switch kind {
			case "menu":
				if flow, ok := login.(WAPModifyUserInfoFlow); ok {
					serve = flow.ServeWAPModifyUserInfo
				}
			case "password":
				if flow, ok := login.(WAPModifyPWFlow); ok {
					serve = flow.ServeWAPModifyPW
				}
			case "info":
				if flow, ok := login.(WAPModifyInfoFlow); ok {
					serve = flow.ServeWAPModifyInfo
				}
			case "nick":
				if flow, ok := login.(WAPModifyNickFlow); ok {
					serve = flow.ServeWAPModifyNick
				}
			case "remark":
				if flow, ok := login.(WAPModifyRemarkFlow); ok {
					serve = flow.ServeWAPModifyRemark
				}
			case "head":
				if flow, ok := login.(WAPModifyHeadFlow); ok {
					serve = flow.ServeWAPModifyHead
				}
			case "messages":
				if flow, ok := login.(WAPMessageListFlow); ok {
					serve = flow.ServeWAPMessageList
				}
			case "message-view":
				if flow, ok := login.(WAPMessageListViewFlow); ok {
					serve = flow.ServeWAPMessageListView
				}
			case "message-add":
				if flow, ok := login.(WAPMessageListAddFlow); ok {
					serve = flow.ServeWAPMessageListAdd
				}
			case "message-del":
				if flow, ok := login.(WAPMessageListDelFlow); ok {
					serve = flow.ServeWAPMessageListDel
				}
			case "favorites":
				if flow, ok := login.(WAPMyFavoritesFlow); ok {
					serve = flow.ServeWAPMyFavorites
				}
			case "favorites-list":
				if flow, ok := login.(WAPFavoritesListFlow); ok {
					serve = flow.ServeWAPFavoritesList
				}
			case "favorites-add":
				if flow, ok := login.(WAPFavoritesAddFlow); ok {
					serve = flow.ServeWAPFavoritesAdd
				}
			case "favorites-change":
				if flow, ok := login.(WAPFavoritesChangeFlow); ok {
					serve = flow.ServeWAPFavoritesChange
				}
			case "favorites-delete":
				if flow, ok := login.(WAPFavoritesDeleteFlow); ok {
					serve = flow.ServeWAPFavoritesDelete
				}
			case "favorites-admin":
				if flow, ok := login.(WAPFavoritesAdminFlow); ok {
					serve = flow.ServeWAPFavoritesAdmin
				}
			case "favorites-admin-mod":
				if flow, ok := login.(WAPFavoritesAdminModFlow); ok {
					serve = flow.ServeWAPFavoritesAdminMod
				}
			case "favorites-subject-delete":
				if flow, ok := login.(WAPFavoritesSubjectDeleteFlow); ok {
					serve = flow.ServeWAPFavoritesSubjectDelete
				}
			case "owner":
				if flow, ok := login.(WAPBaseSiteModifyWMLFlow); ok {
					serve = flow.ServeWAPBaseSiteModifyWML
				}
			case "super":
				if flow, ok := login.(WAPBaseSiteModifyWML00Flow); ok {
					serve = flow.ServeWAPBaseSiteModifyWML00
				}
			case "site-info":
				if flow, ok := login.(WAPBaseSiteModifyWMLInfoFlow); ok {
					serve = flow.ServeWAPBaseSiteModifyWMLInfo
				}
			case "sms-reg":
				if flow, ok := login.(WAPModifySMSCloseFlow); ok {
					serve = flow.ServeWAPModifySMSClose
				}
			case "sms-settings":
				if flow, ok := login.(WAPModifySMSFlow); ok {
					serve = flow.ServeWAPModifySMS
				}
			case "domain":
				if flow, ok := login.(WAPModifyDomainFlow); ok {
					serve = flow.ServeWAPModifyDomain
				}
			case "role-right":
				if flow, ok := login.(WAPModifyRightFlow); ok {
					serve = flow.ServeWAPModifyRight
				}
			case "small-type-list":
				if flow, ok := login.(WAPSmallTypeListFlow); ok {
					serve = flow.ServeWAPSmallTypeList
				}
			case "small-type-mod":
				if flow, ok := login.(WAPSmallTypeModFlow); ok {
					serve = flow.ServeWAPSmallTypeMod
				}
			case "small-type-del":
				if flow, ok := login.(WAPSmallTypeDelFlow); ok {
					serve = flow.ServeWAPSmallTypeDel
				}
			case "to-group-view":
				if flow, ok := login.(WAPToGroupViewFlow); ok {
					serve = flow.ServeWAPToGroupView
				}
			case "to-group-info":
				if flow, ok := login.(WAPToGroupInfoFlow); ok {
					serve = flow.ServeWAPToGroupInfo
				}
			case "to-group-buy":
				if flow, ok := login.(WAPToGroupBuyFlow); ok {
					serve = flow.ServeWAPToGroupBuy
				}
			case "to-money-info":
				if flow, ok := login.(WAPToMoneyInfoFlow); ok {
					serve = flow.ServeWAPToMoneyInfo
				}
			case "book-search":
				if flow, ok := login.(WAPBookSearchFlow); ok {
					serve = flow.ServeWAPBookSearch
				}
			case "book-list-rank":
				if flow, ok := login.(WAPBookListRankFlow); ok {
					serve = flow.ServeWAPBookListRank
				}
			case "games-index":
				if flow, ok := login.(WAPGamesIndexFlow); ok {
					serve = flow.ServeWAPGamesIndex
				}
			case "to-time-info":
				if flow, ok := login.(WAPToTimeInfoFlow); ok {
					serve = flow.ServeWAPToTimeInfo
				}
			case "to-lvl-info":
				if flow, ok := login.(WAPToLvlInfoFlow); ok {
					serve = flow.ServeWAPToLvlInfo
				}
			case "share-site":
				if flow, ok := login.(WAPShareSiteFlow); ok {
					serve = flow.ServeWAPShareSite
				}
			case "bbs-admin-list":
				if flow, ok := login.(WAPBBSAdminListFlow); ok {
					serve = flow.ServeWAPBBSAdminList
				}
			}
			if serve == nil {
				unavailable(c)
				return
			}
			err := serve(c)
			if !c.Writer.Written() {
				if err != nil {
					unavailable(c)
				} else {
					c.Status(http.StatusOK)
				}
			}
			c.Abort()
		}
	}
	modifyUserInfo, modifyPW, modifyInfo := profilePage("menu"), profilePage("password"), profilePage("info")
	modifyNick, modifyRemark, modifyHead := profilePage("nick"), profilePage("remark"), profilePage("head")
	messageList, messageView := profilePage("messages"), profilePage("message-view")
	messageAdd, messageDel := profilePage("message-add"), profilePage("message-del")
	myFavorites, favoritesList := profilePage("favorites"), profilePage("favorites-list")
	favoritesAdd, favoritesChange := profilePage("favorites-add"), profilePage("favorites-change")
	favoritesDelete, favoritesAdmin := profilePage("favorites-delete"), profilePage("favorites-admin")
	favoritesAdminMod, favoritesSubjectDelete := profilePage("favorites-admin-mod"), profilePage("favorites-subject-delete")
	baseSiteWML, baseSiteWML00 := profilePage("owner"), profilePage("super")
	baseSiteInfo := profilePage("site-info")
	modifySMSClose := profilePage("sms-reg")
	modifySMS := profilePage("sms-settings")
	modifyDomain := profilePage("domain")
	modifyRight := profilePage("role-right")
	smallTypeList := profilePage("small-type-list")
	smallTypeMod := profilePage("small-type-mod")
	smallTypeDel := profilePage("small-type-del")
	toGroupView := profilePage("to-group-view")
	toGroupInfo := profilePage("to-group-info")
	toGroupBuy := profilePage("to-group-buy")
	toMoneyInfo := profilePage("to-money-info")
	bookSearch := profilePage("book-search")
	bookListRank := profilePage("book-list-rank")
	gamesIndex := profilePage("games-index")
	toTimeInfo := profilePage("to-time-info")
	toLvlInfo := profilePage("to-lvl-info")
	shareSite := profilePage("share-site")
	bbsAdminList := profilePage("bbs-admin-list")
	bookDel := func(c *gin.Context) {
		flow, ok := login.(WAPBookDelFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookDel(c)
		if !c.Writer.Written() {
			if err != nil {
				unavailable(c)
			} else {
				c.Status(http.StatusOK)
			}
		}
		c.Abort()
	}
	bookGood := func(c *gin.Context) {
		flow, ok := login.(WAPBookGoodFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookGood(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	bookReply := func(c *gin.Context) {
		flow, ok := login.(WAPBookReplyFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWAPBookReply(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	siteIndex := func(c *gin.Context) {
		if c.Request.Method == http.MethodGet {
			if _, ok := login.(WAPHomepageFlow); ok {
				fullWAPHomepage(c)
				return
			}
		}
		flow, ok := login.(SiteIndexFlow)
		if !ok {
			homepage(c)
			return
		}
		err := flow.ServeSiteIndex(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	adminLayoutTip := func(down bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			flow, ok := login.(AdminLayoutTipFlow)
			if !ok {
				unavailable(c)
				return
			}
			err := flow.ServeAdminLayoutTip(c, down)
			if !c.Writer.Written() {
				unavailable(c)
				return
			}
			if err != nil {
				c.Abort()
				return
			}
			c.Abort()
		}
	}
	adminUBB := func(c *gin.Context) {
		flow, ok := login.(AdminUBBFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeAdminUBB(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	sitePreview := func(c *gin.Context) {
		flow, ok := login.(SitePreviewFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeSitePreview(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	wapIndexEdit := func(c *gin.Context) {
		flow, ok := login.(WapIndexEditFlow)
		if !ok {
			unavailable(c)
			return
		}
		err := flow.ServeWapIndexEdit(c)
		if !c.Writer.Written() {
			unavailable(c)
			return
		}
		if err != nil {
			c.Abort()
			return
		}
		c.Abort()
	}
	for _, path := range []string{"/", "/web/index.aspx"} {
		r.GET(path, fullWAPHomepage)
	}
	myReplies := wapMyRepliesHandler(login, unavailable)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		r.Handle(method, "/wapindex.aspx", fullWAPHomepage)
		r.Handle(method, "/bbs/book_list.aspx", bookList)
		r.Handle(method, "/bbs/index.aspx", bbsIndex)
		r.Handle(method, "/bbs/admin_userlistWAP.aspx", bbsAdminList)
		r.Handle(method, "/bbs/book_view.aspx", bookView)
		if referenceAjaxEnabled {
			r.Handle(method, "/bbs/ajax.aspx", referenceAjax)
		}
		r.Handle(method, "/bbs/book_re.aspx", bookReply)
		r.Handle(method, "/bbs/book_re_my.aspx", myReplies)
		r.Handle(method, "/bbs/book_view_add.aspx", bookAdd)
		r.Handle(method, "/bbs/book_view_admin.aspx", bookAdmin)
		r.Handle(method, "/bbs/book_view_lock.aspx", bookLock)
		r.Handle(method, "/bbs/book_view_end.aspx", bookEnd)
		r.Handle(method, "/bbs/book_view_down.aspx", bookDown)
		r.Handle(method, "/bbs/book_view_top.aspx", bookTop)
		r.Handle(method, "/bbs/view.aspx", referenceView)
		if referenceUserInfoEnabled {
			r.Handle(method, "/bbs/userinfo.aspx", referenceUserInfo)
		}
		if referenceUserInfoMoreEnabled {
			r.Handle(method, "/bbs/userinfomore.aspx", referenceUserInfoMore)
		}
		if referenceActivityEnabled {
			r.Handle(method, "/bbs/book_list_log.aspx", referenceActivity)
		}
		if hasMyAlbum {
			r.Handle(method, "/album/myalbum.aspx", myAlbum)
		}
		if hasAlbumList {
			r.Handle(method, "/album/albumlist.aspx", albumList)
		}
		if hasAlbumBookList {
			r.Handle(method, "/album/book_list.aspx", albumBookList)
		}
		if hasSignin {
			r.Handle(method, "/Signin/Signin.aspx", signin)
		}
		r.Handle(method, "/link/admin_WAPadd.aspx", linkAdd)
		r.Handle(method, "/link/admin_WAPdel.aspx", linkAdminDel)
		r.Handle(method, "/link/admin_WAPdel00.aspx", linkAdminDel00)
		r.Handle(method, "/link/classconfigall.aspx", linkClassConfigAll)
		r.Handle(method, "/link/admin_WAPmodify.aspx", linkModify)
		r.Handle(method, "/link/admin_userlistWAP.aspx", linkAdminList)
		r.Handle(method, "/link/admin_WAPchange.aspx", linkChange)
		r.Handle(method, "/link/admin_WAPadvertise.aspx", linkAdvertise)
		r.Handle(method, "/link/gourl.aspx", linkReturn)
		r.Handle(method, "/link/index.aspx", linkIndex)
		r.Handle(method, "/link/book_list.aspx", linkList)
		r.Handle(method, "/link/book_search.aspx", linkSearch)
		r.Handle(method, "/link/book_view.aspx", linkView)
		r.Handle(method, "/link/vote.aspx", linkVote)
		r.Handle(method, "/link/g.aspx", linkG)
		if hasAlbumPublicList {
			r.Handle(method, "/album/list.aspx", albumPublicList)
		}
		if hasAlbumBookView {
			r.Handle(method, "/album/book_view.aspx", albumBookView)
		}
		if hasAlbumBookRe {
			r.Handle(method, "/album/book_re.aspx", albumBookRe)
		}
		if hasAlbumView {
			r.Handle(method, "/album/view.aspx", albumView)
		}
		if hasAlbumUpload {
			r.Handle(method, "/album/admin_WAPadd.aspx", albumUpload)
		}
		if referenceFriendListEnabled {
			r.Handle(method, "/bbs/friendlist.aspx", referenceFriendList)
		}
		if referenceGuestbookEnabled {
			r.Handle(method, "/bbs/userguessbook.aspx", referenceGuestbook)
		}
		if referenceGuestbookEditEnabled {
			r.Handle(method, "/bbs/userguessbook_re.aspx", referenceGuestbookEdit("reply"))
			r.Handle(method, "/bbs/userguessbook_del.aspx", referenceGuestbookEdit("delete"))
			r.Handle(method, "/bbs/userguessbook_pic.aspx", referenceGuestbookEdit("face"))
		}
		if referenceFriendWriteEnabled {
			r.Handle(method, "/bbs/friendlist_del.aspx", referenceFriendWrite(false))
			r.Handle(method, "/bbs/friendlist_mod.aspx", referenceFriendWrite(true))
		}
		if hasReferenceList {
			r.Handle(method, "/bbs/list.aspx", referenceList)
		}
		r.Handle(method, "/bbs/book_view_topall.aspx", bookTopAll)
		r.Handle(method, "/bbs/book_view_good.aspx", bookGood)
		r.Handle(method, "/bbs/book_view_del.aspx", bookDel)
		r.Handle(method, "/bbs/book_view_mod.aspx", bookMod)
		r.Handle(method, "/bbs/book_view_check.aspx", bookCheck)
		r.Handle(method, "/bbs/book_view_modadd.aspx", bookModAdd)
		r.Handle(method, "/bbs/book_view_change.aspx", bookChange)
		r.Handle(method, "/bbs/book_re_del.aspx", bookReDel)
		r.Handle(method, "/bbs/book_re_mod.aspx", bookReMod)
		r.Handle(method, "/bbs/book_re_top.aspx", bookReTop)
		r.Handle(method, "/myfile.aspx", myFile)
		r.Handle(method, "/waplogout.aspx", wapLogout)
		r.Handle(method, "/admin/loginwap.aspx", loginWap)
		r.Handle(method, "/admin/admin_waplist.aspx", adminWAPList)
		r.Handle(method, "/admin/admin_wapclasslist.aspx", adminWAPClassList)
		r.Handle(method, "/bbs/modifyuserinfo.aspx", modifyUserInfo)
		r.Handle(method, "/bbs/modifypw.aspx", modifyPW)
		r.Handle(method, "/bbs/modifyinfo.aspx", modifyInfo)
		r.Handle(method, "/bbs/modifynick.aspx", modifyNick)
		r.Handle(method, "/bbs/modifyremark.aspx", modifyRemark)
		r.Handle(method, "/bbs/modifyhead.aspx", modifyHead)
		r.Handle(method, "/bbs/messagelist.aspx", messageList)
		r.Handle(method, "/bbs/messagelist_view.aspx", messageView)
		r.Handle(method, "/bbs/messagelist_add.aspx", messageAdd)
		r.Handle(method, "/bbs/messagelist_del.aspx", messageDel)
		r.Handle(method, "/bbs/myFav.aspx", myFavorites)
		r.Handle(method, "/bbs/FavList.aspx", favoritesList)
		r.Handle(method, "/bbs/FavList_add.aspx", favoritesAdd)
		r.Handle(method, "/bbs/FavList_change.aspx", favoritesChange)
		r.Handle(method, "/bbs/favList_del.aspx", favoritesDelete)
		r.Handle(method, "/bbs/myFav_admin.aspx", favoritesAdmin)
		r.Handle(method, "/bbs/myFav_admin_mod.aspx", favoritesAdminMod)
		r.Handle(method, "/bbs/myFav_admin_del.aspx", favoritesSubjectDelete)
		r.Handle(method, "/admin/basesitemodifywml.aspx", baseSiteWML)
		r.Handle(method, "/admin/basesitemodifywml00.aspx", baseSiteWML00)
		r.Handle(method, "/admin/basesitemodifywmlinfo.aspx", baseSiteInfo)
		r.Handle(method, "/bbs/modifysms_close.aspx", modifySMSClose)
		r.Handle(method, "/bbs/modifysms.aspx", modifySMS)
		r.Handle(method, "/bbs/modifydomain.aspx", modifyDomain)
		r.Handle(method, "/bbs/modifyright.aspx", modifyRight)
		r.Handle(method, "/bbs/smalltypelist.aspx", smallTypeList)
		r.Handle(method, "/bbs/smalltypelist_mod.aspx", smallTypeMod)
		r.Handle(method, "/bbs/smalltypelist_del.aspx", smallTypeDel)
		r.Handle(method, "/bbs/toGroupView.aspx", toGroupView)
		r.Handle(method, "/bbs/toGroupInfo.aspx", toGroupInfo)
		r.Handle(method, "/bbs/toGroupBuy.aspx", toGroupBuy)
		r.Handle(method, "/bbs/toMoneyInfo.aspx", toMoneyInfo)
		r.Handle(method, "/bbs/book_search.aspx", bookSearch)
		r.Handle(method, "/bbs/book_list_rank.aspx", bookListRank)
		r.Handle(method, "/Games/gamesindex.aspx", gamesIndex)
		r.Handle(method, "/bbs/toTimeInfo.aspx", toTimeInfo)
		r.Handle(method, "/bbs/toLvlInfo.aspx", toLvlInfo)
		r.Handle(method, "/bbs/shareSite.aspx", shareSite)
		r.Handle(method, "/index.aspx", siteIndex)
		r.Handle(method, "/admin/addtop.aspx", adminLayoutTip(false))
		r.Handle(method, "/admin/adddown.aspx", adminLayoutTip(true))
		r.Handle(method, "/admin/ubb.aspx", adminUBB)
		r.Handle(method, "/admin/sitepreview.aspx", sitePreview)
		r.Handle(method, "/admin/wapindexedit.aspx", wapIndexEdit)
	}
	registerWAPStyleList01(r, login)
	registerWAPSiteSetDefault(r, login)
	registerDesktopAdmin(r, login)
	// IIS casing aliases preserve the request; layout aliases retain RequestURI
	// while rewriting only the effective path/query for the original page flow.
	_, hasBookReply := login.(WAPBookReplyFlow)
	r.NoRoute(func(c *gin.Context) {
		if serveDesktopAdminCaseVariant(login, c) {
			return
		}
		if serveWAPStyleList01Alias(login, c) {
			return
		}
		if serveWAPSiteSetDefaultAlias(login, c) {
			return
		}
		if (hasAlbumPublicList && rewriteAlbumPublicListPseudoStatic(c.Request)) || (hasAlbumBookList && rewriteAlbumBookListPseudoStatic(c.Request)) || (hasAlbumView && rewriteAlbumViewPseudoStatic(c.Request)) || (hasReferenceList && rewriteReferenceListPseudoStatic(c.Request)) || (hasBookReply && rewriteReferenceReplyPseudoStatic(c.Request)) || rewriteLayoutPseudoStatic(c.Request) {
			c.Status(http.StatusOK)
			switch c.Request.URL.Path {
			case "/album/list.aspx":
				albumPublicList(c)
			case "/album/book_list.aspx":
				albumBookList(c)
			case "/album/view.aspx":
				albumView(c)
			case "/wapindex.aspx":
				if _, ok := login.(WAPHomepageFlow); !ok {
					unavailable(c)
					return
				}
				fullWAPHomepage(c)
			case "/bbs/book_list.aspx":
				bookList(c)
			case "/bbs/list.aspx":
				referenceList(c)
			case "/bbs/book_re.aspx":
				bookReply(c)
			case "/bbs/view.aspx":
				referenceView(c)
			}
			return
		}
		if c.Request.Method == http.MethodGet {
			if data, contentType, ok := staticassets.Read(c.Request.URL.Path); ok {
				c.Header("Cache-Control", "no-cache")
				c.Data(http.StatusOK, contentType, data)
				return
			}
		}
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodPost {
			c.Status(http.StatusNotFound)
			return
		}
		switch {
		case strings.EqualFold(c.Request.URL.Path, "/wapindex.aspx"):
			fullWAPHomepage(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_list.aspx"):
			bookList(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/index.aspx"):
			bbsIndex(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/admin_userlistWAP.aspx"):
			bbsAdminList(c)
		case referenceAjaxEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/ajax.aspx"):
			referenceAjax(c)
		case referenceUserInfoEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/userinfo.aspx"):
			referenceUserInfo(c)
		case referenceUserInfoMoreEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/userinfomore.aspx"):
			referenceUserInfoMore(c)
		case referenceFriendListEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/friendlist.aspx"):
			referenceFriendList(c)
		case referenceGuestbookEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/userguessbook.aspx"):
			referenceGuestbook(c)
		case referenceGuestbookEditEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/userguessbook_re.aspx"):
			referenceGuestbookEdit("reply")(c)
		case referenceGuestbookEditEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/userguessbook_del.aspx"):
			referenceGuestbookEdit("delete")(c)
		case referenceGuestbookEditEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/userguessbook_pic.aspx"):
			referenceGuestbookEdit("face")(c)
		case referenceFriendWriteEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/friendlist_del.aspx"):
			referenceFriendWrite(false)(c)
		case referenceFriendWriteEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/friendlist_mod.aspx"):
			referenceFriendWrite(true)(c)
		case referenceActivityEnabled && strings.EqualFold(c.Request.URL.Path, "/bbs/book_list_log.aspx"):
			referenceActivity(c)
		case hasMyAlbum && strings.EqualFold(c.Request.URL.Path, "/album/myalbum.aspx"):
			myAlbum(c)
		case hasAlbumList && strings.EqualFold(c.Request.URL.Path, "/album/albumlist.aspx"):
			albumList(c)
		case hasAlbumBookList && strings.EqualFold(c.Request.URL.Path, "/album/book_list.aspx"):
			albumBookList(c)
		case hasSignin && strings.EqualFold(c.Request.URL.Path, "/Signin/Signin.aspx"):
			signin(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/admin_WAPadd.aspx"):
			linkAdd(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/admin_WAPdel.aspx"):
			linkAdminDel(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/admin_WAPdel00.aspx"):
			linkAdminDel00(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/classconfigall.aspx"):
			linkClassConfigAll(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/admin_WAPmodify.aspx"):
			linkModify(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/admin_userlistWAP.aspx"):
			linkAdminList(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/admin_WAPchange.aspx"):
			linkChange(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/admin_WAPadvertise.aspx"):
			linkAdvertise(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/gourl.aspx"):
			linkReturn(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/index.aspx"):
			linkIndex(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/book_list.aspx"):
			linkList(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/book_search.aspx"):
			linkSearch(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/book_view.aspx"):
			linkView(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/vote.aspx"):
			linkVote(c)
		case strings.EqualFold(c.Request.URL.Path, "/link/g.aspx"):
			linkG(c)
		case hasAlbumPublicList && strings.EqualFold(c.Request.URL.Path, "/album/list.aspx"):
			albumPublicList(c)
		case hasAlbumBookView && strings.EqualFold(c.Request.URL.Path, "/album/book_view.aspx"):
			albumBookView(c)
		case hasAlbumBookRe && strings.EqualFold(c.Request.URL.Path, "/album/book_re.aspx"):
			albumBookRe(c)
		case hasAlbumView && strings.EqualFold(c.Request.URL.Path, "/album/view.aspx"):
			albumView(c)
		case hasAlbumUpload && strings.EqualFold(c.Request.URL.Path, "/album/admin_WAPadd.aspx"):
			albumUpload(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/view.aspx"):
			referenceView(c)
		case hasReferenceList && strings.EqualFold(c.Request.URL.Path, "/bbs/list.aspx"):
			referenceList(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view.aspx"):
			bookView(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_re.aspx"):
			bookReply(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_re_my.aspx"):
			myReplies(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_add.aspx"):
			bookAdd(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_admin.aspx"):
			bookAdmin(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_lock.aspx"):
			bookLock(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_end.aspx"):
			bookEnd(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_down.aspx"):
			bookDown(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_top.aspx"):
			bookTop(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_topall.aspx"):
			bookTopAll(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_good.aspx"):
			bookGood(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_del.aspx"):
			bookDel(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_mod.aspx"):
			bookMod(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_check.aspx"):
			bookCheck(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_modadd.aspx"):
			bookModAdd(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_view_change.aspx"):
			bookChange(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_re_del.aspx"):
			bookReDel(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_re_mod.aspx"):
			bookReMod(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_re_top.aspx"):
			bookReTop(c)
		case strings.EqualFold(c.Request.URL.Path, "/myfile.aspx"):
			myFile(c)
		case strings.EqualFold(c.Request.URL.Path, "/waplogout.aspx"):
			wapLogout(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/loginwap.aspx"):
			loginWap(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/admin_waplist.aspx"):
			adminWAPList(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/admin_wapclasslist.aspx"):
			adminWAPClassList(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifyuserinfo.aspx"):
			modifyUserInfo(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifypw.aspx"):
			modifyPW(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifyinfo.aspx"):
			modifyInfo(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifynick.aspx"):
			modifyNick(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifyremark.aspx"):
			modifyRemark(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifyhead.aspx"):
			modifyHead(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/messagelist.aspx"):
			messageList(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/messagelist_view.aspx"):
			messageView(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/messagelist_add.aspx"):
			messageAdd(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/messagelist_del.aspx"):
			messageDel(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/myFav.aspx"):
			myFavorites(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/FavList.aspx"):
			favoritesList(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/FavList_add.aspx"):
			favoritesAdd(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/FavList_change.aspx"):
			favoritesChange(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/favList_del.aspx"):
			favoritesDelete(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/myFav_admin.aspx"):
			favoritesAdmin(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/myFav_admin_mod.aspx"):
			favoritesAdminMod(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/myFav_admin_del.aspx"):
			favoritesSubjectDelete(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/basesitemodifywml.aspx"):
			baseSiteWML(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/basesitemodifywml00.aspx"):
			baseSiteWML00(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/basesitemodifywmlinfo.aspx"):
			baseSiteInfo(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifysms_close.aspx"):
			modifySMSClose(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifysms.aspx"):
			modifySMS(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifydomain.aspx"):
			modifyDomain(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/modifyright.aspx"):
			modifyRight(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/smalltypelist.aspx"):
			smallTypeList(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/smalltypelist_mod.aspx"):
			smallTypeMod(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/smalltypelist_del.aspx"):
			smallTypeDel(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/toGroupView.aspx"):
			toGroupView(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/toGroupInfo.aspx"):
			toGroupInfo(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/toGroupBuy.aspx"):
			toGroupBuy(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/toMoneyInfo.aspx"):
			toMoneyInfo(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_search.aspx"):
			bookSearch(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/book_list_rank.aspx"):
			bookListRank(c)
		case strings.EqualFold(c.Request.URL.Path, "/Games/gamesindex.aspx"):
			gamesIndex(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/toTimeInfo.aspx"):
			toTimeInfo(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/toLvlInfo.aspx"):
			toLvlInfo(c)
		case strings.EqualFold(c.Request.URL.Path, "/bbs/shareSite.aspx"):
			shareSite(c)
		case strings.EqualFold(c.Request.URL.Path, "/index.aspx"):
			siteIndex(c)
		case strings.EqualFold(c.Request.URL.Path, "/web/index.aspx"):
			if c.Request.Method == http.MethodGet {
				fullWAPHomepage(c)
			} else {
				homepage(c)
			}
		case strings.EqualFold(c.Request.URL.Path, "/admin/addtop.aspx"):
			adminLayoutTip(false)(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/adddown.aspx"):
			adminLayoutTip(true)(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/ubb.aspx"):
			adminUBB(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/sitepreview.aspx"):
			sitePreview(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/wapindexedit.aspx"):
			wapIndexEdit(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/classtree.aspx"):
			adminClassTree(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/addclass.aspx"):
			adminAddClass(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/licensemanage.aspx"), strings.EqualFold(c.Request.URL.Path, "/admin/modifydomainreg.aspx"):
			licenseManagement(c)
		case strings.EqualFold(c.Request.URL.Path, "/waplogin.aspx"):
			wap(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/login.aspx"):
			admin(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/creatimage.aspx"):
			captcha(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/index.aspx"):
			adminIndex(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/top.aspx"):
			adminTop(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/left.aspx"):
			adminLeft(c)
		case strings.EqualFold(c.Request.URL.Path, "/admin/mid.aspx"):
			adminMid(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/counttree.aspx"):
			adminCountTree(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/index.aspx"):
			adminVisiteIndex(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/fydetal.aspx"):
			adminVisiteDetail(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/fymonth.aspx"):
			adminVisiteMonth(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/fyday.aspx"):
			adminVisiteDay(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/fyweek.aspx"):
			adminVisiteWeek(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/fyhour.aspx"):
			adminVisiteHour(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/fysystem.aspx"):
			adminVisiteSystem(c)
		case strings.EqualFold(c.Request.URL.Path, "/visitecount/systemindex.aspx"):
			adminVisiteSystemIndex(c)
		case strings.EqualFold(c.Request.URL.Path, "/wapreg.aspx"):
			registration(c)
		case strings.HasPrefix(strings.ToLower(c.Request.URL.Path), "/admin/"):
			guard(c)
			if !c.IsAborted() {
				unavailable(c)
			}
		default:
			c.Status(http.StatusNotFound)
		}
	})
	return r
}

func unavailable(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("LEGACY_COMPATIBILITY_PENDING\n"))
	c.Abort()
}
