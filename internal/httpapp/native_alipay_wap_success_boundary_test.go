package httpapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestNativeAlipayWAPReturnHandlerCannotPublishUnverifiedSuccess(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, query := range []string{"", "?INFO=OK", "?trade_status=TRADE_SUCCESS", "?out_trade_no=unknown&trade_status=TRADE_SUCCESS", "?out_trade_no=unknown&trade_status=WAIT_BUYER_PAY"} {
			store := &alipayWAPHTTPTestStore{}
			engine := gin.New()
			service := NativeAlipayWAPService{Store: store, Sessions: &ASPNETSessionStore{}, Now: time.Now, VerifiedSettlementEnabled: enabled}
			if err := RegisterNativeAlipayWAPBackendRoutes(engine, service); err != nil {
				t.Fatal(err)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, NativeAlipayWAPReturnResultPath+query, nil))
			body := response.Body.String()
			if response.Code != http.StatusOK || !strings.Contains(body, "&#25903;&#20184;&#22833;&#36133;") ||
				strings.Contains(body, "&#25903;&#20184;&#25104;&#21151;") || strings.Contains(body, "2;url=/myfile.html") || store.settlements != 0 {
				t.Fatal("unverified return handler published success, refresh or settlement", enabled, query)
			}
		}
	}
}
