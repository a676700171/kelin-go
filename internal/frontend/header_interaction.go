package frontend

import (
	"embed"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

const (
	HeaderInteractionScriptPath    = "/Template/unified/kelin-header-interaction.js"
	HeaderInteractionScriptVersion = "20261116-header-v3-focus-frame"
)

//go:embed assets/header-interaction.js
var headerInteractionAssets embed.FS

// The backend selects the real source's native GET target; the frontend never
// upgrades Book_Search's empty Page_Load into Book_List search results.
type NativeHeaderSearch struct{ SubmitURL, ClassID string }

type NativeHeaderGuestAccountLabels struct{ Login, Registration string }

type NativeHeaderThirdParty struct {
	Provider, Label, URL, PendingReason string
}

func (item NativeHeaderThirdParty) IconURL() string {
	switch item.Provider {
	case "qq":
		return "/Template/default/img/qq.png"
	case "weixin":
		return "/Template/default/img/wx.png"
	default:
		return ""
	}
}

type nativeHeaderSearchForm struct{ SubmitURL, SiteID, ClassID string }

func headerCloseLabel(lang string) string {
	switch lang {
	case "1":
		return "\u95dc\u9589"
	case "2":
		return "Close"
	default:
		return "\u5173\u95ed"
	}
}

func newNativeHeaderSearchForm(page PageContext) *nativeHeaderSearchForm {
	// Denied documents deliberately clear ClassID; leave their safe link fallback.
	if page.Header == nil || page.Header.Search == nil || strings.TrimSpace(page.ClassID) == "" {
		return nil
	}
	classID := page.ClassID
	if page.Header.Search.ClassID != "" {
		// A configured global search scope is independent of page navigation.
		classID = page.Header.Search.ClassID
	}
	return &nativeHeaderSearchForm{SubmitURL: page.Header.Search.SubmitURL, SiteID: page.SiteID, ClassID: classID}
}

func validateNativeHeaderInteractions(header *NativeHeaderPresentation) error {
	if labels := header.GuestAccountLabels; labels != nil {
		for _, label := range []string{labels.Login, labels.Registration} {
			if strings.TrimSpace(label) == "" || len(label) > 1024 || !utf8.ValidString(label) {
				return errors.New("native header guest account label is invalid")
			}
		}
	}
	if header.Search != nil && header.Search.SubmitURL != SearchPath && header.Search.SubmitURL != BookListPath {
		return errors.New("native header search requires its verified native GET target without query")
	}
	if header.Search != nil && header.Search.ClassID != "" {
		classID, err := strconv.ParseInt(header.Search.ClassID, 10, 64)
		if err != nil || classID < 0 || strconv.FormatInt(classID, 10) != header.Search.ClassID {
			return errors.New("native header search scope must be a canonical nonnegative class ID")
		}
	}
	if len(header.ThirdParty) > 2 {
		return errors.New("native header third party group is too large")
	}
	seen := make(map[string]bool)
	for _, item := range header.ThirdParty {
		if item.IconURL() == "" || seen[item.Provider] || strings.TrimSpace(item.Label) == "" || len(item.Label) > 1024 || !utf8.ValidString(item.Label) || len(item.PendingReason) > 8192 || !utf8.ValidString(item.PendingReason) {
			return errors.New("native header third party presentation is invalid")
		}
		seen[item.Provider] = true
		if item.URL == "" {
			if strings.TrimSpace(item.PendingReason) == "" {
				return errors.New("native header third party entry requires a target or pending reason")
			}
		} else if item.PendingReason != "" || validatePublicHeaderURL(item.URL, "", 0) != nil {
			return errors.New("native header third party entry is private or nonnative")
		}
	}
	return nil
}

func frontendHeaderInteraction(c *gin.Context) {
	data, err := headerInteractionAssets.ReadFile("assets/header-interaction.js")
	if err != nil {
		unavailable(c, err)
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "text/javascript; charset=utf-8", data)
}
