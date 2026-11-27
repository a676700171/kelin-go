package httpapp

import (
	"bytes"
	"context"
	"errors"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestAdminLoginGETAndCaptchaShareASPNETSession(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 34, 56, 0, time.UTC)
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) {
		return "aaaaaaaaaaaaaaaaaaaaaaaa", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ticks := 0
	flow := LegacyFlow{Sessions: store, Now: func() time.Time { t.Fatal("captcha used wall time for a default Random seed"); return now }, TickCount: func() (int32, error) { ticks++; return 123456789, nil }}
	router := Router(flow, PendingAuthenticator{})

	login := httptest.NewRecorder()
	router.ServeHTTP(login, httptest.NewRequest(http.MethodGet, "/Admin/Login.aspx", nil))
	if login.Code != http.StatusOK || login.Body.String() != render.AdminLoginBranded("") {
		t.Fatalf("admin GET status=%d body_len=%d", login.Code, login.Body.Len())
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != ASPNETSessionCookieName {
		t.Fatalf("admin GET cookies=%v", cookies)
	}

	request := httptest.NewRequest(http.MethodGet, "/Admin/CreatImage.aspx", nil)
	request.AddCookie(cookies[0])
	imageResponse := httptest.NewRecorder()
	router.ServeHTTP(imageResponse, request)
	if imageResponse.Code != http.StatusOK || imageResponse.Header().Get("Content-Type") != "image/Gif" {
		t.Fatalf("captcha status=%d content-type=%q", imageResponse.Code, imageResponse.Header().Get("Content-Type"))
	}
	decoded, err := gif.Decode(bytes.NewReader(imageResponse.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 70 || decoded.Bounds().Dy() != 20 {
		t.Fatalf("captcha bounds=%v", decoded.Bounds())
	}
	session, emit, err := store.Open(&cookies[0].Value)
	if err != nil || emit {
		t.Fatalf("reopen session emit=%t err=%v", emit, err)
	}
	code, ok := session.GetString("CheckCode")
	want, err := legacy.NumericCaptchaCode(legacy.NewFrameworkRandom(123456789), 4)
	if err != nil || !ok || code != want {
		t.Fatalf("captcha session present=%t code=%q want=%q err=%v", ok, code, want, err)
	}
	if ticks != 2 {
		t.Fatal("captcha's two original constructors did not each read TickCount", ticks)
	}
}

func TestAdminCaptchaDefaultRandomFailurePreservesOriginalSessionOrder(t *testing.T) {
	for _, at := range []int{1, 2} {
		t.Run(strconv.Itoa(at), func(t *testing.T) {
			store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
			if err != nil {
				t.Fatal(err)
			}
			session, _, err := store.Open(nil)
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			failure := errors.New("bounded native TickCount failure")
			flow := LegacyFlow{Sessions: store, TickCount: func() (int32, error) {
				calls++
				if calls == at {
					return 0, failure
				}
				return 12345, nil
			}}
			request := httptest.NewRequest(http.MethodGet, "/Admin/CreatImage.aspx", nil)
			request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
			if _, err := flow.ServeAdminCaptcha(context.Background(), request); !errors.Is(err, failure) || calls != at {
				t.Fatal("failed default constructor was swallowed or retried", err, calls)
			}
			got, found := session.GetString("CheckCode")
			want, _ := legacy.NumericCaptchaCode(legacy.NewFrameworkRandom(12345), 4)
			if at == 1 && found || at == 2 && (!found || got != want) {
				t.Fatal("CheckCode write did not precede image Random construction", found)
			}
		})
	}
}

func TestAdminIndexRequiresManagerSessionAndMatchesOriginalFrameset(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 34, 56, 0, time.UTC)
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) {
		return "aaaaaaaaaaaaaaaaaaaaaaaa", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	flow := LegacyFlow{Sessions: store}
	router := Router(flow, PendingAuthenticator{})

	anonymous := httptest.NewRecorder()
	router.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "/Admin/index.aspx", nil))
	if anonymous.Code != http.StatusFound || anonymous.Header().Get("Location") != "/Admin/login.aspx" {
		t.Fatalf("anonymous status=%d location=%q", anonymous.Code, anonymous.Header().Get("Location"))
	}

	for _, test := range []struct {
		id, level, title, mainFrame string
	}{
		{"bbbbbbbbbbbbbbbbbbbbbbbb", "00", "", `/visiteCount/CountTree.aspx`},
		{"cccccccccccccccccccccccc", "03", "站点后台", `ContentTreeSel.aspx`},
		{"dddddddddddddddddddddddd", "04", "论坛后台", `/bbs/index.aspx?action=webAdmin`},
	} {
		t.Run(test.level, func(t *testing.T) {
			session, emit, openErr := store.Open(&test.id)
			if openErr != nil || emit || !session.SetString("Cache:ManagerLvl", test.level) || !session.SetString("Cache:strTitle", test.title) {
				t.Fatalf("session setup emit=%t err=%v", emit, openErr)
			}
			request := httptest.NewRequest(http.MethodGet, "/ADMIN/INDEX.ASPX", nil)
			request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: test.id})
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Body.String() != render.AdminIndex(test.title, test.level) {
				t.Fatalf("index status=%d body_len=%d", response.Code, response.Body.Len())
			}
			if !strings.Contains(response.Body.String(), `src="`+test.mainFrame+`" name="main"`) {
				t.Fatalf("missing main frame %q", test.mainFrame)
			}
		})
	}
}

func TestAdminTopUsesSessionAndActiveSystemMessages(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT msg_title FROM sys_wap_message WHERE valid_date>=NOW\\(\\)").
		WillReturnRows(sqlmock.NewRows([]string{"msg_title"}).AddRow("公告一").AddRow("公告二"))
	now := time.Date(2026, 10, 29, 12, 34, 56, 0, time.UTC)
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) {
		return "aaaaaaaaaaaaaaaaaaaaaaaa", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, emit, err := store.Open(&id)
	if err != nil || emit {
		t.Fatalf("session setup emit=%t err=%v", emit, err)
	}
	values := map[string]string{
		"Cache:NickName": "超级管理员", "Cache:UserID": "1000", "Cache:SiteId": "1000",
		"Cache:ManagerLvl": "00", "Cache:IsCheck": "0", "Cache:siteVIP": "0",
		"Cache:SiteImage": "NetImages/no.gif", "Cache:SID": "token-2-0-0-0-500",
	}
	for key, value := range values {
		if !session.SetString(key, value) {
			t.Fatalf("failed to set %s", key)
		}
	}
	flow := LegacyFlow{Users: repository.Users{DB: db, Timeout: time.Second}, Sessions: store}
	request := httptest.NewRequest(http.MethodGet, "http://admin.example.test/ADMIN/TOP.ASPX", nil)
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
	response := httptest.NewRecorder()
	Router(flow, PendingAuthenticator{}).ServeHTTP(response, request)
	want := render.AdminTopEnhanced(render.AdminTopPage{Logo: "http://admin.example.test/NetImages/no.gif", LoginUserName: "超级管理员",
		IDName: "超级管理员", IsCheck: `内容不需要审核 · 自有授权未配置`,
		LoginUserID: "1000", MessageTitle: "公告一  公告二  ", SiteID: "1000", SID: "token-2-0-0-0-500"})
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Fatalf("top status=%d body_len=%d want_len=%d", response.Code, response.Body.Len(), len(want))
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminIDNameMatchesOriginalManagerLabels(t *testing.T) {
	for _, c := range []struct{ siteID, userID, level, want string }{
		{"1", "1", "00", "超级管理员"}, {"1", "2", "00", "副超级管理员"},
		{"1", "1", "01", "站长"}, {"1", "2", "01", "副站长"},
		{"1", "2", "03", "总编辑"}, {"1", "2", "04", "总版主"}, {"1", "2", "02", "普通"},
	} {
		if got := adminIDName(c.siteID, c.userID, c.level); got != c.want {
			t.Fatalf("level=%q got=%q want=%q", c.level, got, c.want)
		}
	}
}

func TestAdminLeftUsesOriginalSessionValues(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 34, 56, 0, time.UTC)
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) {
		return "aaaaaaaaaaaaaaaaaaaaaaaa", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	id := "bbbbbbbbbbbbbbbbbbbbbbbb"
	session, emit, err := store.Open(&id)
	if err != nil || emit || !session.SetString("Cache:UserID", "1000") ||
		!session.SetString("Cache:SiteId", "1000") || !session.SetString("Cache:SID", "token-2-0-0-0-500") {
		t.Fatalf("session setup emit=%t err=%v", emit, err)
	}
	request := httptest.NewRequest(http.MethodGet, "/ADMIN/LEFT.ASPX", nil)
	request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: id})
	response := httptest.NewRecorder()
	Router(LegacyFlow{Sessions: store}, PendingAuthenticator{}).ServeHTTP(response, request)
	// The byte-exact original renderer remains covered by its C# fixture test.
	want := render.AdminLeftEnhanced("1000", "1000", "token-2-0-0-0-500")
	if response.Code != http.StatusOK || response.Body.String() != want {
		t.Fatalf("left status=%d body_len=%d want_len=%d", response.Code, response.Body.Len(), len(want))
	}
}

func TestAdminMidIsStaticAndDoesNotCreateSession(t *testing.T) {
	response := httptest.NewRecorder()
	Router(LegacyFlow{}, PendingAuthenticator{}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/ADMIN/MID.ASPX", nil))
	if response.Code != http.StatusOK || response.Body.String() != render.AdminMid() || len(response.Header().Values("Set-Cookie")) != 0 {
		t.Fatalf("mid status=%d body_len=%d cookies=%v", response.Code, response.Body.Len(), response.Header().Values("Set-Cookie"))
	}
}

func TestAdminCountTreeMatchesOriginalManagerGate(t *testing.T) {
	now := time.Date(2026, 10, 29, 12, 34, 56, 0, time.UTC)
	store, err := NewASPNETSessionStore(20*time.Minute, func() time.Time { return now }, func() (string, error) {
		return "aaaaaaaaaaaaaaaaaaaaaaaa", nil
	})
	if err != nil {
		t.Fatal(err)
	}
	router := Router(LegacyFlow{Sessions: store}, PendingAuthenticator{})
	anonymous := httptest.NewRecorder()
	router.ServeHTTP(anonymous, httptest.NewRequest(http.MethodGet, "http://admin.example.test/visiteCount/CountTree.aspx", nil))
	if anonymous.Code != http.StatusFound || anonymous.Header().Get("Location") != "http://admin.example.test/admin/sessiontimeout.aspx" {
		t.Fatalf("anonymous status=%d location=%q", anonymous.Code, anonymous.Header().Get("Location"))
	}
	for _, c := range []struct {
		id, level string
		status    int
		location  string
	}{
		{"bbbbbbbbbbbbbbbbbbbbbbbb", "00", http.StatusOK, ""},
		{"cccccccccccccccccccccccc", "01", http.StatusOK, ""},
		{"dddddddddddddddddddddddd", "03", http.StatusFound, "http://admin.example.test/admin/sessiontimeout.aspx?type=01"},
	} {
		session, emit, openErr := store.Open(&c.id)
		if openErr != nil || emit || !session.SetString("Cache:ManagerLvl", c.level) {
			t.Fatalf("session setup emit=%t err=%v", emit, openErr)
		}
		request := httptest.NewRequest(http.MethodGet, "http://admin.example.test/VISITECOUNT/COUNTTREE.ASPX", nil)
		request.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: c.id})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != c.status || response.Header().Get("Location") != c.location {
			t.Fatalf("level=%s status=%d location=%q", c.level, response.Code, response.Header().Get("Location"))
		}
		if c.status == http.StatusOK && response.Body.String() != render.AdminCountTreeEnhanced() {
			t.Fatalf("level=%s body_len=%d", c.level, response.Body.Len())
		}
	}
}
