package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// NOTRUN: callback source-flow fixtures only, not live SQL/HTTP evidence.
type nativeUADeviceFastFixture struct{ *nativeUAFlowStore }

func (f nativeUADeviceFastFixture) FastBrand(ctx context.Context, brand legacy.Text) ([]auth.NativeMemberUA, error) {
	rows, err := f.nativeUAFlowStore.FastBrand(ctx, brand)
	for i := range rows {
		rows[i].Mode = legacy.TextFromString("actual fixture mode")
	}
	return rows, err
}

type nativeUADeviceUpstreamFixture struct {
	calls int
	err   error
}

func (f *nativeUADeviceUpstreamFixture) LoadMemberProfileEditorPage(context.Context, *http.Request, frontend.MemberProfileEditorKind) (frontend.MemberProfileEditorResult, error) {
	f.calls++
	return frontend.MemberProfileEditorResult{}, f.err
}

func nativeUADeviceFixture(t *testing.T) (NativeMemberUADeviceAdapter, *nativeUAFlowStore) {
	t.Helper()
	service, store, _ := nativeUAFlowService(t)
	service.Routes[frontend.MemberProfileDirectoryPath] = true
	service.Store = nativeUADeviceFastFixture{store}
	return NativeMemberUADeviceAdapter{Service: service}, store
}

func TestNativeMemberUADeviceAdapterReachesRealDefaultFastSourceBeforeControls(t *testing.T) {
	adapter, store := nativeUADeviceFixture(t)
	out, err := adapter.LoadMemberProfileEditorPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, ""), frontend.MemberEditorDevice)
	want := []string{"list", "current", "fast-\u8bfa\u57fa\u4e9a", "fast-\u7d22\u7231", "fast-\u6469\u6258\u7f57\u62c9", "fast-\u591a\u666e\u8fbe", "fast-\u4e09\u661f"}
	if err != nil || out.Status != http.StatusOK || out.View.Device == nil || out.View.Outcome != frontend.MemberEditorForm || !slices.Equal(store.events, want) {
		t.Fatal("default device path is still a URL builder/pending old source", err, out, store.events)
	}
	data := out.View.Device
	if len(data.FastGroups) != 5 || len(data.OtherBrands) != 2 || data.CurrentContent == nil || data.CurrentContent.HTML == "" || data.Unset.URL == "" || data.Add.URL == "" {
		t.Fatal("source fast/current/controls missing", data)
	}
	unset, _ := url.Parse(data.Unset.URL)
	model, _ := url.Parse(data.FastGroups[0].Models[0].URL)
	if unset.Path != NativeMemberUAViewPath || unset.Query().Get("id") != "0" || unset.Query().Get("action") != "OK" || model.Path != NativeMemberUAViewPath || model.Query().Get("id") != "1" || model.Query().Get("action") != "" {
		t.Fatal("list controls pretend to execute select/unset themselves", data.Unset, model)
	}
	if slices.Contains(store.events, "select") || slices.Contains(store.events, "add") {
		t.Fatal("rendering a list performed a UA command", store.events)
	}
}

func TestNativeMemberUADeviceAdapterGroupedRowsKeepActualSelectors(t *testing.T) {
	for _, tc := range []struct{ typ, first, field, value string }{{"1", "grouped-1", "tonamecn", "240"}, {"2", "grouped-2", "towidthpx", "240"}, {"3", "grouped-3", "toosystem", "240"}} {
		adapter, store := nativeUADeviceFixture(t)
		out, err := adapter.LoadMemberProfileEditorPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, "&totype="+tc.typ), frontend.MemberEditorDevice)
		if err != nil || out.View.Device == nil || !slices.Equal(store.events, []string{tc.first, "current"}) || len(out.View.Device.Rows) != 2 {
			t.Fatal("grouping was fabricated before source read", tc, err, out)
		}
		link, _ := url.Parse(out.View.Device.Rows[0].Link.URL)
		if link.Path != NativeMemberUAListPath || link.Query().Get("totype") != "0" || link.Query().Get(tc.field) != tc.value || link.Query().Get("backurl") != out.View.Device.Search.BackURL {
			t.Fatal("group selector changed", tc, link)
		}
		if tc.typ == "2" && out.View.Device.Rows[0].Heading != "\u3010\u7ad6\u5c4f\u5206\u8fa8\u7387\u9009\u62e9\u3011" {
			t.Fatal("source heading marker was recalculated or discarded")
		}
	}
}

func TestNativeMemberUADeviceAdapterType0RendersOriginalPagerAndDetailRows(t *testing.T) {
	adapter, store := nativeUADeviceFixture(t)
	out, err := adapter.LoadMemberProfileEditorPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, "&totype=0&key=raw"), frontend.MemberEditorDevice)
	if err != nil || out.Status != http.StatusOK || out.View.Outcome != frontend.MemberEditorForm || out.View.Device == nil ||
		out.View.Device.TopPager == nil || out.View.Device.BottomPager == nil || len(out.View.Device.Rows) != 1 ||
		!slices.Equal(store.events, []string{"count", "list", "current"}) || store.filter.Key.String() != "raw" {
		t.Fatal("original type0 pager/detail list did not render from reached source reads", err, out, store.events)
	}
	link, parseErr := url.Parse(out.View.Device.Rows[0].Link.URL)
	if parseErr != nil || link.Path != NativeMemberUAViewPath || link.Query().Get("id") != "99" || link.Query().Get("key") != "raw" || !strings.Contains(out.View.Device.BottomPager.HTML, "共 12 条") {
		t.Fatal("type0 model row or pager discarded original context", parseErr, out.View.Device)
	}
}

func TestNativeMemberUADeviceGuestCanReadType0WithoutMemberWrite(t *testing.T) {
	adapter, store := nativeUADeviceFixture(t)
	request := nativeUAFlowRequest(t, NativeMemberUAListPath, false, "&totype=0&key=raw")
	out, err := adapter.LoadMemberProfileEditorPage(context.Background(), request, frontend.MemberEditorDevice)
	if err != nil || out.Status != http.StatusOK || out.View.Outcome != frontend.MemberEditorForm || out.View.Device == nil ||
		!slices.Equal(store.events, []string{"count", "list", "current"}) || slices.Contains(store.events, "select") || slices.Contains(store.events, "add") {
		t.Fatal("anonymous original list read was denied or acquired a member write", err, out, store.events)
	}
}

func TestNativeMemberUADeviceAdapterDoesNotConsumeOtherEditorRequests(t *testing.T) {
	adapter, store := nativeUADeviceFixture(t)
	cause := errors.New("upstream fixture error")
	upstream := &nativeUADeviceUpstreamFixture{err: cause}
	adapter.Upstream = upstream
	out, err := adapter.LoadMemberProfileEditorPage(context.Background(), nil, frontend.MemberEditorNickname)
	if err != cause || upstream.calls != 1 || len(store.events) != 0 || !reflect.DeepEqual(out, frontend.MemberProfileEditorResult{}) {
		t.Fatal("device seam took over another editor or rewrapped its error", err, upstream.calls, store.events)
	}
}

func TestNativeMemberUADeviceAdapterSourceNumericPendingStopsAtActualBoundary(t *testing.T) {
	adapter, store := nativeUADeviceFixture(t)
	store.numericPending = "count"
	out, err := adapter.LoadMemberProfileEditorPage(context.Background(), nativeUAFlowRequest(t, NativeMemberUAListPath, true, "&totype=0&towidthpx=240.0&toheightpx=320"), frontend.MemberEditorDevice)
	if err != nil || out.Status != http.StatusServiceUnavailable || out.View.Outcome != frontend.MemberEditorPending || out.View.Device != nil || !slices.Equal(store.events, []string{"count"}) {
		t.Fatal("adapter widened SQL numeric domain or claimed reached list", err, store.events)
	}
}

func TestNativeMemberUADeviceDirectoryAdapterBindsOnlyRealDeviceSlot(t *testing.T) {
	pages, _, sessions, _ := nativePageTestSource(t)
	source := NativeMemberProfileService{Pages: pages, Sessions: sessions, Store: &repository.NativeMemberProfileRepository{}, HTTPStart: "/", Now: pages.Requests.Now}
	adapter := NativeMemberUAProfileDirectoryAdapter{Source: source, DeviceRoutes: map[string]bool{NativeMemberUAListPath: true}}
	out, err := adapter.LoadMemberProfileDirectory(context.Background(), nativeUAFlowRequest(t, frontend.MemberProfileDirectoryPath, true, ""))
	if err != nil || out.View.Outcome != frontend.MemberProfileForm {
		t.Fatal("real directory source was bypassed or denied", err, out)
	}
	count := 0
	for _, item := range out.View.Items {
		if item.Key == "device" {
			count++
			link, _ := url.Parse(item.URL)
			if link.Path != NativeMemberUAListPath || item.PendingReason != "" || link.Query().Get("siteid") != out.View.SiteID || link.Query().Get("classid") != out.View.ClassID || link.Query().Get("sid") != "" {
				t.Fatal("device slot changed original admitted link ABI", item)
			}
		}
	}
	if count != 1 {
		t.Fatal("directory device slot missing/duplicated")
	}
}
