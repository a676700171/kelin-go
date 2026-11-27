package httpapp

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
)

func TestNativeAlipayWAPDeliveryRenderFailurePublishesNoPartialOrCookie(t *testing.T) {
	for _, page := range []string{"processing", "return"} {
		t.Run(page, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			message := "native alipay WEB " + page + " unavailable"
			nativeAlipayWAPRenderPage(c, []string{"session=fixture"}, func(w io.Writer) error {
				if c.Writer.Written() {
					t.Fatal("response committed before rendering")
				}
				if c.Writer.Header().Get("Set-Cookie") != "" {
					t.Fatal("cookie published before rendering")
				}
				_, _ = io.WriteString(w, "partial-original-document")
				return errors.New("template fixture failed")
			}, message)
			if recorder.Code != http.StatusServiceUnavailable || recorder.Body.String() != message {
				t.Fatalf("partial/success response survived error: %d %q", recorder.Code, recorder.Body.String())
			}
			if len(recorder.Header().Values("Set-Cookie")) != 0 || strings.Contains(recorder.Header().Get("Content-Type"), "text/html") {
				t.Fatal("render failure emitted page headers/cookies")
			}
		})
	}
}

func TestNativeAlipayWAPDeliveryInvalidSubmissionDoesNotPublishCookie(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	nativeAlipayWAPRenderPage(c, []string{"session=fixture"}, func(w io.Writer) error {
		return RenderNativeAlipayWAPProcessing(w, &auth.NativeAlipayWAPSubmission{Method: "post"})
	}, "native alipay WEB processing unavailable")
	if recorder.Code != http.StatusServiceUnavailable || len(recorder.Header().Values("Set-Cookie")) != 0 || strings.Contains(recorder.Body.String(), "alipaysubmit") {
		t.Fatal("invalid submission emitted original/success page")
	}
}

func TestNativeAlipayWAPDeliveryOriginalDocumentsCommitAfterSuccess(t *testing.T) {
	order := auth.NativeAlipayWAPOrder{ID: 1, OrderID: "order-fixture"}
	submission := &auth.NativeAlipayWAPSubmission{Endpoint: "https://provider.example/gateway.do?_input_charset=utf-8", Method: "get", Order: order, Fields: map[string]string{"out_trade_no": order.OrderID, "sign_type": "MD5", "sign": "fixture-sign"}}
	for _, page := range []string{"processing", "return"} {
		t.Run(page, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			render := func(w io.Writer) error {
				if c.Writer.Written() || c.Writer.Header().Get("Set-Cookie") != "" {
					t.Fatal("headers committed before complete document")
				}
				if page == "processing" {
					return RenderNativeAlipayWAPProcessing(w, submission)
				}
				return RenderNativeAlipayWAPReturn(w, "OK")
			}
			nativeAlipayWAPRenderPage(c, []string{"session=fixture"}, render, "unavailable")
			body := recorder.Body.String()
			if recorder.Code != http.StatusOK || recorder.Header().Get("Set-Cookie") != "session=fixture" || recorder.Header().Get("Cache-Control") != "no-cache" || recorder.Header().Get("Content-Type") != "text/html; charset=utf-8" || !strings.HasSuffix(body, "</html>") {
				t.Fatalf("completed original document not delivered: %d %v", recorder.Code, recorder.Header())
			}
			if page == "processing" && (!strings.Contains(body, "XHTML 1.0 Transitional") || !strings.Contains(body, "document.forms['alipaysubmit'].submit();")) {
				t.Fatal("original processing structure changed")
			}
			if page == "return" && (!strings.Contains(body, "2;url=/myfile.html") || !strings.Contains(body, "/Template/default/default.css?v=20140618")) {
				t.Fatal("original return structure changed")
			}
		})
	}
}

func TestNativeAlipayWAPDeliveryMissingRendererFailsBeforeCookie(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	nativeAlipayWAPRenderPage(c, []string{"session=fixture"}, nil, "unavailable")
	if recorder.Code != http.StatusServiceUnavailable || recorder.Body.String() != "unavailable" || recorder.Header().Get("Set-Cookie") != "" {
		t.Fatal("missing renderer committed successful response")
	}
}
