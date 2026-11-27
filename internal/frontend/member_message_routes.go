package frontend

import (
	"errors"
	"io"
	"net/http"
	"reflect"

	"github.com/gin-gonic/gin"
)

type MemberMessageFrontend struct{ Service MemberMessagePageService }

func NewMemberMessageFrontend(service MemberMessagePageService) (*MemberMessageFrontend, error) {
	if nativeServiceMissing(service) {
		return nil, errors.New("native member message Load and Submit service is required")
	}
	return &MemberMessageFrontend{Service: service}, nil
}

func (f *MemberMessageFrontend) RegisterNativeRoutes(r *gin.Engine) error {
	if f == nil || nativeServiceMissing(f.Service) {
		return errors.New("native member message service is required")
	}
	return registerNativeRoutes(r, f.MemberMessageRoutes())
}

func (f *MemberMessageFrontend) MemberMessageRoutes() []nativeRoute {
	var routes []nativeRoute
	for _, page := range []struct {
		path string
		kind MemberMessageKind
	}{
		{MemberMessageListPath, MemberMessageListKind}, {MemberMessageComposePath, MemberMessageComposeKind},
		{MemberMessageDetailPath, MemberMessageDetailKind}, {MemberMessageDeletePath, MemberMessageDeleteKind},
	} {
		kind := page.kind
		handler := func(c *gin.Context) { f.MemberMessageHandle(c, kind) }
		routes = append(routes, nativeRoute{http.MethodGet, page.path, handler}, nativeRoute{http.MethodPost, page.path, handler})
	}
	routes = append(routes, nativeRoute{http.MethodGet, MemberMessageStylesheetPath, MemberMessageCSS})
	for _, file := range []string{"di.png", "iconfont-back.png", "iconfont-huifu.png", "iconfont-search.png", "iconfont-shuaxin.png", "xttz.png"} {
		name := file
		routes = append(routes, nativeRoute{http.MethodGet, MemberMessageAssetPath + name, func(c *gin.Context) {
			data, err := MemberMessageAssets.ReadFile("assets/member-messages/" + name)
			if err != nil {
				unavailable(c, err)
				return
			}
			c.Header("Cache-Control", "no-cache")
			c.Data(http.StatusOK, "image/png", data)
		}})
	}
	return routes
}

func MemberMessageCSS(c *gin.Context) {
	data, err := MemberMessageAssets.ReadFile("assets/member-messages.css")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/css; charset=utf-8", data)
}

func MemberMessageStatusMatches(outcome MemberMessageOutcome, status int) bool {
	switch outcome {
	case MemberMessageReady, MemberMessageFormReady, MemberMessageConfirm, MemberMessageOK, MemberMessagePasswordRequired, MemberMessagePasswordRejected, MemberMessageTaskCompleted, MemberMessageNoop, MemberMessageSourceError:
		return status == http.StatusOK
	case MemberMessageRepeat, MemberMessageRequired, MemberMessageWaiting, MemberMessagePasswordError, MemberMessageBatchLimit, MemberMessageDailyLimit:
		return status == http.StatusOK || status == http.StatusBadRequest
	case MemberMessageLocked, MemberMessageAllDenied:
		return status == http.StatusOK || status == http.StatusForbidden
	case MemberMessageDenied:
		return status == http.StatusUnauthorized || status == http.StatusForbidden
	case MemberMessagePending:
		return status == http.StatusServiceUnavailable
	case MemberMessageNotFound:
		return status == http.StatusNotFound
	case MemberMessageReviewRequired:
		return status == http.StatusConflict
	default:
		return false
	}
}

func (f *MemberMessageFrontend) MemberMessageHandle(c *gin.Context, kind MemberMessageKind) {
	var result MemberMessageResult
	var err error
	if c.Request.Method == http.MethodPost {
		result, err = f.Service.SubmitMemberMessagePage(c.Request.Context(), c.Request, kind)
	} else {
		result, err = f.Service.LoadMemberMessagePage(c.Request.Context(), c.Request, kind)
	}
	serviceError := err
	if err != nil {
		var marker interface{ MemberMessageDiagnosticRendered() bool }
		if result.View.Outcome != MemberMessageSourceError || !errors.As(err, &marker) || !marker.MemberMessageDiagnosticRendered() || result.Status != http.StatusOK || result.RedirectURL != "" {
			unavailable(c, err)
			return
		}
		if validation := MemberMessageValidateView(result.View); validation != nil {
			unavailable(c, validation)
			return
		}
	} else if result.View.Outcome == MemberMessageSourceError {
		unavailable(c, errors.New("member message source diagnostic has no actual non-nil cause"))
		return
	}
	if err := memberMessageValidateRefresh(result); err != nil {
		unavailable(c, err)
		return
	}
	if result.RedirectURL != "" || result.Status >= 300 && result.Status < 400 {
		if !reflect.DeepEqual(result.View, MemberMessageView{}) {
			unavailable(c, errors.New("member message redirect must carry zero page view"))
			return
		}
		respondNativeRedirect(c, result.Status, result.SetCookies, result.RedirectURL)
		return
	}
	if result.View.Kind != kind || !MemberMessageStatusMatches(result.View.Outcome, result.Status) {
		unavailable(c, errors.New("member message page kind/status differs from backend outcome"))
		return
	}
	respondNativePage(c, result.Status, result.SetCookies, func(w io.Writer) error {
		if err := MemberMessageRender(w, result.View); err != nil {
			return err
		}
		if serviceError != nil {
			_ = c.Error(serviceError)
		}
		// respondNativePage validates cookies and renders into its buffer first.
		if result.RefreshSeconds == 3 {
			c.Header("Refresh", "3; url="+result.RefreshURL)
		}
		return nil
	})
}
