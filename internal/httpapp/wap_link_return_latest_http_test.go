package httpapp

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeLinkReturnLatestGetUrlSourceSchemePortQuery(t *testing.T) {
	for _, tc := range []struct {
		host, query, want string
		secure            bool
	}{{"site.test:8080", "a=one%20two&a=x%27y", "http://site.test:8080/link/gourl.html?a=one+two&a=x%27y", false}, {"site.test", "", "https://site.test:443/link/gourl.html?", true}, {"site.test:80", "id=1000_73", "https://site.test/link/gourl.html?id=1000_73", true}} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest("GET", "/link/gourl.html?"+tc.query, nil)
		c.Request.Host = tc.host
		if tc.secure {
			c.Request.TLS = &tls.ConnectionState{}
		}
		got, err := nativeLinkReturnLatestURL(NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}))
		if err != nil || got.String() != tc.want {
			t.Fatal("source GetUrl scheme/port/query differs", got.String(), err)
		}
	}
}

func TestNativeLinkReturnLatestTransportSessionCountCapturedClassTerminal(t *testing.T) {
	// SQLmock exercises the real GetLatestModel projection/mapper. The
	// counter callback is a deliberate boundary probe in this test, not SQL
	// durability. Count uses the actual typed service plus its operation fixture;
	// separate repository tests cover its SQL and the real counter.
	chain := newNativeLinkModifyChain(t)
	root := t.TempDir()
	closed := "1"
	instance := "kelinkWAP_Check"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance, "KL_Close_IPtoCity": &closed})
	if err != nil {
		t.Fatal(err)
	}
	flow := chain.flow
	flow.WAPSettings = settings
	service := NativeWAPLinkReturnLatest{Flow: flow, ApplicationRoot: root, Path: "/link/gourl.html", ListPath: "/link/book_list.html", HomePath: "/", Binding: NativeMemberVisitBinding{"server", "owned", "actor"}}
	city, err := NewNativeLinkQQWryCity(settings, root)
	if err != nil {
		t.Fatal(err)
	}
	service.City = city
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("GET", "http://site.test:8080/link/gourl.html?id=1000_73", nil)
	c.Request.RemoteAddr = "192.0.2.9:1234"
	c.Request.Header.Set("User-Agent", "UA")
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	h.referenceSession = chain.session
	targets, err := auth.NewWAPLinkReturnLatestTargets(service.ListPath, service.HomePath)
	if err != nil {
		t.Fatal(err)
	}
	state := auth.NewWAPLinkReturnLatestState(legacy.TextFromString(instance))
	events := []string{}
	countService, countEffects, _ := nativeLinkCountServiceTest(t, "0", "1")
	service.Count = nativeLinkCountProbe(func(_ context.Context, b NativeMemberVisitBinding, frame NativeLinkCountFrame) (NativeMemberVisitResult, error) {
		events = append(events, "count")
		if frame.LinkID != 73 || frame.ClassID != 8 || frame.SiteID != 1000 || frame.IP.String() != "192.0.2.9" || len(frame.GUID) != 16 {
			t.Fatal("captured Count frame lost model/transport")
		}
		return countService.ExecuteNativeLinkCount(context.Background(), b, frame)
	})
	p := service.bind(context.Background(), h, state, targets)
	p.Increment = func(_ any, id int64) (int64, error) {
		events = append(events, "counter")
		if id != 73 {
			t.Fatal("wrong ID")
		}
		return 1, nil
	}
	nativeLinkModifyChainExpectRead(chain.mock, 1000, "old title", "old author", "old pub", "old body", "https://out.test/a?x=1&amp;y=2", 7)
	p.ReadClass = func(owner any, id int64) (*auth.WAPLinkReturnLatestClass, error) {
		events = append(events, "class")
		if id != 8 {
			t.Fatal("class was not captured model class")
		}
		return &auth.WAPLinkReturnLatestClass{ID: 8, SmallImage: legacy.Text{}}, nil
	}
	unlock := chain.session.LockRequest()
	err = auth.LoadWAPLinkReturnLatest(state, p)
	unlock()
	if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended || rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://out.test/a?x=1&y=2" || strings.Join(events, ",") != "counter,count,class" {
		t.Fatal("terminal redirect order differs", err)
	}
	if value, _ := chain.session.GetString("KL_FROM_LINKID"); value != "73" {
		t.Fatal("session link ID not set")
	}
	if value, _ := chain.session.GetString("userStartTime_link"); value == "" {
		t.Fatal("real session clock missing")
	}
	if len(countEffects.detail) != 1 || countEffects.detail[0].Types != 73 || countEffects.detail[0].UserID != 0 || countEffects.detail[0].ClassName.String() != "8" {
		t.Fatal("real typed Count service lost captured model type/class")
	}
	setCookies := strings.Join(rec.Header().Values("Set-Cookie"), "|")
	if !strings.Contains(setCookies, "GUID=") || !strings.Contains(setCookies, "sidsite=") {
		t.Fatal("GUID/SID effects not flushed with terminal redirect")
	}
}

type nativeLinkCountProbe func(context.Context, NativeMemberVisitBinding, NativeLinkCountFrame) (NativeMemberVisitResult, error)

func (f nativeLinkCountProbe) ExecuteNativeLinkCount(c context.Context, b NativeMemberVisitBinding, v NativeLinkCountFrame) (NativeMemberVisitResult, error) {
	return f(c, b, v)
}

func TestNativeLinkReturnLatestActualCounterBindingRefusesUnprovenConnector(t *testing.T) {
	chain := newNativeLinkModifyChain(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/link/gourl.html?id=1000_73", nil)
	h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
	f := NativeWAPLinkReturnLatest{Flow: chain.flow}
	p := f.bind(context.Background(), h, auth.NewWAPLinkReturnLatestState(legacy.Text{}), nil)
	owner, err := p.CounterConnection(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Increment(owner, 73); err == nil {
		t.Fatal("sqlmock unproven matched-row connector accepted as real counter")
	}
	// No SQL expectations exist. The real repository rejects the connector
	// profile before guard/update; this is not a counter execution PASS.
}

func TestNativeLinkReturnLatestRejectsWrongMethodBeforeStorage(t *testing.T) {
	f := NativeWAPLinkReturnLatest{Path: "/link/gourl.html"}
	for _, method := range []string{"POST", "PUT", "DELETE"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(method, "/link/gourl.html?id=1000_73", nil)
		if err := f.Serve(c); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal("unsupported transport reached session/storage")
		}
	}
}

func TestNativeLinkReturnLatestRealModelMapperRejectsForeignRecordDTO(t *testing.T) {
	chain := newNativeLinkModifyChain(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/link/gourl.html?id=1000_73", nil)
	f := NativeWAPLinkReturnLatest{Flow: chain.flow}
	p := f.bind(context.Background(), NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPLinkReturnLatestState(legacy.Text{}), nil)
	owner, err := p.NewLink(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	nativeLinkModifyChainReadGuard(chain.mock)
	chain.mock.ExpectQuery(regexp.QuoteMeta(nativeLinkModifyChainReadSQL)).WithArgs(int64(73)).WillReturnRows(sqlmock.NewRows(nativeLinkModifyChainColumns).AddRow(int64(74), int64(1000), int64(8), "foreign", "author", "pub", "body", int64(0), int64(0), "2026-11-13 12:34:00", int64(0), int64(0), int64(0), "2026-10-31 01:23:45.123", int64(0), int64(0), int64(0), "logo.png", "", ""))
	if _, err := p.GetModel(owner, 73); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("real SQL model ID differed without rejecting")
	}
	if _, err := p.ReadClass(nil, 8); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("failed model manufactured captured class owner")
	}
}

func TestNativeLinkReturnLatestCapturedClassAndCountSealCannotBeSwapped(t *testing.T) {
	chain := newNativeLinkModifyChain(t)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/link/gourl.html?id=1000_73", nil)
	f := NativeWAPLinkReturnLatest{Flow: chain.flow}
	p := f.bind(context.Background(), NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{}), auth.NewWAPLinkReturnLatestState(legacy.Text{}), nil)
	owner, err := p.NewLink(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	nativeLinkModifyChainExpectRead(chain.mock, 1000, "title", "author", "pub", "body", "", 7)
	model, err := p.GetModel(owner, 73)
	if err != nil || model == nil {
		t.Fatal(err)
	}
	connection, err := p.ClassConnection(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.ReadClass(connection, 9); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("class reread drifted from captured model")
	}
	if err := p.SaveCount(auth.WAPLinkReturnLatestCount{LinkID: 74, ClassID: legacy.TextFromString("8")}); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal("foreign CountDTO reached Count executor")
	}
}
