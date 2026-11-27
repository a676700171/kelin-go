package httpapp

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeBookViewAddOptionalOriginalFeeNoticeRemainsRenderable(t *testing.T) {
	for _, fee := range []string{"", "0,0", "-1,2"} {
		t.Run("slot34="+fee, func(t *testing.T) {
			service, source, store := nativeBookViewAddHTTPFixture(t, "02")
			parts := strings.Split(source.page.Policy.Class.SmallImg, "|")
			parts[34] = fee
			source.page.Policy.Class.SmallImg = strings.Join(parts, "|")
			r := httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?siteid=1000&classid=12&page=3", nil)
			result, err := service.LoadBookViewAddPage(context.Background(), r)
			if err != nil || result.Status != 200 || result.View.Outcome != frontend.BookViewAddForm || result.View.Form == nil {
				t.Fatal("optional original override made the native form unavailable", err)
			}
			if store.extras != 0 || store.classes != 0 || store.writes != 0 {
				t.Fatal("form presentation reached a business storage operation")
			}
			var rendered bytes.Buffer
			if err := frontend.RenderBookViewAdd(&rendered, result.View); err != nil {
				t.Fatal("actual native frontend rejected the optional override", err)
			}
			notices := result.View.Form.Notices
			if fee == "" {
				if len(notices) != 1 || notices[0].Key != "review" || rendered.Len() == 0 || strings.Contains(rendered.String(), "普通发帖费用/奖励") {
					t.Fatal("absent original override became an invented fee display", notices)
				}
			} else if len(notices) != 2 || notices[0].Key != "fee" || notices[0].Text != fee || notices[1].Key != "review" || !strings.Contains(rendered.String(), fee) {
				t.Fatal("explicit original override was dropped, reordered or defaulted", notices)
			}
			if review := notices[len(notices)-1]; review.Text != "0" || review.Label != "审核" {
				t.Fatal("unrelated review display changed", review)
			}
			if len(result.View.Tools) != 6 || len(result.View.ReturnLinks) != 2 || result.View.Form.Challenge != nil || result.View.Form.Upload != nil || result.View.Form.UploadPendingReason == "" {
				t.Fatal("presentation fix changed tools, navigation or pending capabilities")
			}
			if _, ok := source.session.GetString("content"); ok {
				t.Fatal("presentation changed original duplicate-title state")
			}
		})
	}
}

func TestNativeBookViewAddFrontendStillRejectsEmptyNoticeAtomically(t *testing.T) {
	service, _, _ := nativeBookViewAddHTTPFixture(t, "02")
	result, err := service.LoadBookViewAddPage(context.Background(), httptest.NewRequest("GET", "http://example.invalid/bbs/book_view_add.html?siteid=1000&classid=12", nil))
	if err != nil {
		t.Fatal("valid optional notice fixture", err)
	}
	result.View.Form.Notices = append(result.View.Form.Notices, frontend.BookViewField{Key: "fee", Label: "fee", Text: ""})
	var rendered bytes.Buffer
	if err := frontend.RenderBookViewAdd(&rendered, result.View); err == nil || rendered.Len() != 0 {
		t.Fatal("empty notice validator was weakened or wrote a partial page", err)
	}
}
