package httpapp

import (
	"net/http"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const nativeAdminGlobalForumPageSizeKey = "Cache:PageSize"

// This display preference never supplies identity or management admission.
func nativeAdminGlobalForumPageSizeGet(settings *legacy.AppSettings, request *http.Request, session *ASPNETSession) (int, error) {
	if settings == nil || request == nil || session == nil || session.store == nil {
		return 0, auth.ErrNativeAdminForumReviewPending
	}
	mode, err := settings.GetAppString(legacy.TextFromString("KL_Cookies_Login"))
	if err != nil {
		return 0, err
	}
	var value string
	if mode.String() == "1" {
		// net/http's Cookie parser rejects the original colon-bearing name.
		header := legacy.TextFromString(strings.Join(request.Header.Values("Cookie"), "; "))
		cookie, exists := auth.WAPRequestCookieValue(header, legacy.TextFromString(nativeAdminGlobalForumPageSizeKey))
		if !exists {
			return 15, nil
		}
		value = cookie.String()
	} else {
		value, _ = session.GetString(nativeAdminGlobalForumPageSizeKey)
		// Retain the native mode0 getter's missing/empty Session default.
		if value == "" {
			return 15, nil
		}
	}
	n, err := legacy.ParseInt64(value)
	if err != nil || n < 1 || n > 2147483647 {
		return 0, ErrNativeAdminGlobalForumInput
	}
	return int(n), nil
}

// The caller holds the actual request Session lock and owns a buffered Response.
// Only a validated integer enters the fixed-name raw Set-Cookie header.
func nativeAdminGlobalForumPageSizeSet(settings *legacy.AppSettings, session *ASPNETSession, response *Response, size int) error {
	if settings == nil || session == nil || session.store == nil || response == nil || response.Header == nil {
		return auth.ErrNativeAdminForumReviewPending
	}
	if size < 1 || int64(size) > 2147483647 {
		return ErrNativeAdminGlobalForumInput
	}
	mode, err := settings.GetAppString(legacy.TextFromString("KL_Cookies_Login"))
	if err != nil {
		return err
	}
	value := strconv.Itoa(size)
	if mode.String() == "1" {
		response.Header.Add("Set-Cookie", nativeAdminGlobalForumPageSizeKey+"="+value+"; path=/")
	}
	if !session.SetString(nativeAdminGlobalForumPageSizeKey, value) {
		return auth.ErrNativeAdminForumReviewPending
	}
	return nil
}
