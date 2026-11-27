package frontend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

var waBaoContinuationABISentinel = errors.New("ABI mock only: no gate, route or business execution")

type waBaoContinuationABIRecorder struct {
	request *http.Request
	ctx     context.Context
	page    WaBaoPage
	calls   int
}

func (s *waBaoContinuationABIRecorder) SubmitWaBaoManagementPassword(ctx context.Context, request *http.Request, page WaBaoPage) (WaBaoResult, error) {
	s.request, s.ctx, s.page = request, ctx, page
	s.calls++
	return WaBaoResult{}, waBaoContinuationABISentinel
}

var _ WaBaoManagementPasswordPageService = (*waBaoContinuationABIRecorder)(nil)

// ABI/mock only: proves that this callback can receive the unchanged suspended
// command request. It proves neither real route dispatch nor a monetary success.
func TestWaBaoManagementContinuationABIOriginalPausedCommandRequest(t *testing.T) {
	body := "action=gomod&type=2&num=0&per=2&message=original%2B%5Bper%5D%5Bmoney%5D&needpassword=&go=%E7%A1%AE%E5%AE%9A&siteid=1000&classid=0&sid="
	request := httptest.NewRequest(http.MethodPost, "/games/waBao/rank_list_back.html?siteid=1000&classid=0", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()
	request = request.WithContext(ctx)
	beforeURL, beforeHeader, beforeBody := request.URL.String(), request.Header.Clone(), request.Body
	service := &waBaoContinuationABIRecorder{}
	var callback WaBaoManagementPasswordPageService = service
	result, err := callback.SubmitWaBaoManagementPassword(ctx, request, WaBaoRebate)
	if !errors.Is(err, waBaoContinuationABISentinel) || !reflect.DeepEqual(result, WaBaoResult{}) || service.calls != 1 || service.request != request || service.ctx != ctx || service.page != WaBaoRebate {
		t.Fatal("ABI mock rebuilt request, changed page/context, or claimed execution")
	}
	if request.URL.String() != beforeURL || !reflect.DeepEqual(request.Header, beforeHeader) || request.Body != beforeBody || request.Method != http.MethodPost {
		t.Fatal("original transport request was reconstructed")
	}
	bytes, readErr := io.ReadAll(request.Body)
	if readErr != nil || string(bytes) != body {
		t.Fatal("captured original POST bytes were normalized or consumed")
	}
	fields, parseErr := url.ParseQuery(string(bytes))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	for name, want := range map[string]string{"action": "gomod", "type": "2", "num": "0", "per": "2", "message": "original+[per][money]", "needpassword": ""} {
		if len(fields[name]) != 1 || fields.Get(name) != want {
			t.Fatalf("original paused field %s was lost", name)
		}
	}
	if len(fields["go"]) != 1 || fields.Get("go") == "" {
		t.Fatal("original password submit field was lost")
	}
}
