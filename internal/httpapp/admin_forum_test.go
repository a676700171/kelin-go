package httpapp

import (
	"context"
	"errors"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type adminForumFixture struct {
	post                         repository.AdminForumPost
	classes                      []repository.AdminForumClass
	forced                       bool
	reads, lists, writes, audits int
	site                         int64
	expectedClass                int64
	filter                       repository.AdminForumFilter
	action, reason               string
	value                        int
	actor                        repository.AdminForumActor
	events                       []string
	mutationErr                  error
}

func (b *adminForumFixture) Classes(_ context.Context, site int64) ([]repository.AdminForumClass, error) {
	b.site = site
	return b.classes, nil
}
func (b *adminForumFixture) List(_ context.Context, site int64, filter repository.AdminForumFilter) (repository.AdminForumList, error) {
	b.lists++
	b.site = site
	b.filter = filter
	return repository.AdminForumList{Page: filter.Page, PageSize: filter.PageSize, Pages: 3, Total: 30, Posts: []repository.AdminForumPost{b.post}}, nil
}
func (b *adminForumFixture) Post(_ context.Context, site, id int64) (*repository.AdminForumPost, error) {
	b.reads++
	b.site = site
	return &b.post, nil
}
func (b *adminForumFixture) SiteAudit(_ context.Context, site int64) (bool, error) {
	b.audits++
	b.site = site
	return b.forced, nil
}
func (b *adminForumFixture) SetFlag(_ context.Context, site, id, expectedClass int64, action string, value int) (bool, error) {
	b.writes++
	b.expectedClass = expectedClass
	b.site, b.action, b.value = site, action, value
	b.events = append(b.events, "write")
	if errors.Is(b.mutationErr, repository.ErrAdminForumState) {
		return false, b.mutationErr
	}
	switch action {
	case "top":
		b.post.Top = value
	case "good":
		b.post.Good = value
	case "check":
		b.post.Check = value
	}
	return true, b.mutationErr
}
func (b *adminForumFixture) SetLock(_ context.Context, actor repository.AdminForumActor, post repository.AdminForumPost, value int, reason string) (bool, error) {
	b.writes++
	b.actor, b.value, b.reason = actor, value, reason
	b.action = "lock"
	b.events = append(b.events, "write")
	b.post.Lock = value
	return true, b.mutationErr
}
func (b *adminForumFixture) SoftDelete(_ context.Context, actor repository.AdminForumActor, post repository.AdminForumPost, value int, reason string) (bool, error) {
	b.writes++
	b.actor, b.value, b.reason = actor, value, reason
	b.action = "softdelete"
	b.events = append(b.events, "write")
	b.post.Check = 2
	return true, b.mutationErr
}

func newAdminForumFixture(t *testing.T, level string) (LegacyFlow, *ASPNETSession, *adminForumFixture) {
	t.Helper()
	sessions, err := NewASPNETSessionStore(time.Hour, time.Now, func() (string, error) { return "bbbbbbbbbbbbbbbbbbbbbbbb", nil })
	if err != nil {
		t.Fatal(err)
	}
	s, _, err := sessions.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"Cache:ManagerLvl": level, "Cache:SiteId": "1000", "Cache:UserID": "1001", "Cache:NickName": "admin", "AdminForum:CSRF": "test-token"} {
		if !s.SetString(key, value) {
			t.Fatal("session write")
		}
	}
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	f := LegacyFlow{Sessions: sessions, WAPSettings: settings, Now: func() time.Time { return time.Date(2026, 11, 15, 12, 34, 0, 0, time.Local) }}
	b := &adminForumFixture{post: repository.AdminForumPost{ID: 91, SiteID: 1000, ClassID: 7, AuthorID: "1003", Title: "title", ClassAdmin: "1001"}, classes: []repository.AdminForumClass{{ID: 7, Name: "forum", Admin: "1001"}, {ID: 8, Name: "other", Admin: "1002"}}}
	return f, s, b
}

func adminForumRequest(s *ASPNETSession, method, target string, form url.Values) *http.Request {
	r := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: s.ID()})
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return r
}

func callAdminForum(f LegacyFlow, b *adminForumFixture, r *http.Request) (Response, error) {
	return f.serveAdminForumWithBackend(context.Background(), r, b, func(kind auth.SIDCacheKind, key string) error {
		b.events = append(b.events, string(kind)+":"+key)
		return nil
	})
}

func adminForumForm(action string) url.Values {
	return url.Values{"csrf": {"test-token"}, "id": {"91"}, "action": {action}, "reason": {"reason"}, "sub": {"0"}}
}

func TestAdminForumDesktopRolesAndClassAdmin(t *testing.T) {
	for _, level := range []string{"00", "01", "03", "04", "02"} {
		f, s, b := newAdminForumFixture(t, level)
		response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodGet, "/admin/forum.html?siteid=9999&action=top", nil))
		if err != nil || response.Status != 200 || b.site != 1000 || b.writes != 0 || !b.filter.Restricted {
			t.Fatalf("level %s status %d site %d writes %d err %v", level, response.Status, b.site, b.writes, err)
		}
		want := 2
		if level == "02" {
			want = 1
		}
		if len(b.filter.AllowedClasses) != want {
			t.Fatal(level, b.filter.AllowedClasses)
		}
	}
	f, s, b := newAdminForumFixture(t, "02")
	b.classes[0].Admin = "1002"
	response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodGet, "/admin/forum.html", nil))
	if err != nil || response.Status != 403 || b.lists != 0 {
		t.Fatal(response.Status, b.lists, err)
	}
}

func TestAdminForumRejectsCSRFAndSearchBeforeWrites(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		form         url.Values
		want         int
	}{{"csrf", "/admin/forum.html?csrf=test-token", url.Values{"csrf": {"bad"}, "id": {"91"}, "action": {"top"}}, 403}, {"query-action", "/admin/forum.html?action=top", url.Values{"csrf": {"test-token"}, "id": {"91"}}, 400}, {"bad-search", "/admin/forum.html?status=malicious", adminForumForm("top"), 400}, {"bad-class", "/admin/forum.html?classid=9999", adminForumForm("top"), 403}} {
		t.Run(tc.name, func(t *testing.T) {
			f, s, b := newAdminForumFixture(t, "01")
			response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, tc.target, tc.form))
			if err != nil || response.Status != tc.want || b.writes != 0 {
				t.Fatal(response.Status, b.writes, err)
			}
		})
	}
}

func TestAdminForumPostScopedReadback(t *testing.T) {
	f, s, b := newAdminForumFixture(t, "04")
	form := adminForumForm("top")
	form.Set("siteid", "9999")
	response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html?siteid=9999", form))
	if err != nil || response.Status != 200 || b.writes != 1 || b.site != 1000 || b.expectedClass != 7 || b.action != "top" || b.value != 1 || b.lists != 1 {
		t.Fatal(response.Status, b, err)
	}
	if !strings.Contains(string(response.Body), "操作成功，已重新读取") || !strings.Contains(string(response.Body), "取消置顶") {
		t.Fatal("fresh state absent")
	}
	f, s, b = newAdminForumFixture(t, "00")
	b.post.SiteID = 9999
	response, err = callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html", adminForumForm("top")))
	if err != nil || response.Status != 403 || b.writes != 0 {
		t.Fatal("foreign post accepted", response.Status, b.writes, err)
	}
}

func TestAdminForumAuditPermissionsAndForcedSite(t *testing.T) {
	for _, tc := range []struct {
		level          string
		forced         bool
		status, writes int
	}{{"04", false, 403, 0}, {"03", false, 403, 0}, {"01", true, 403, 0}, {"00", true, 200, 1}, {"01", false, 200, 1}} {
		f, s, b := newAdminForumFixture(t, tc.level)
		b.forced = tc.forced
		b.post.Check = 1
		response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html", adminForumForm("approve")))
		if err != nil || response.Status != tc.status || b.writes != tc.writes {
			t.Fatalf("%+v status %d writes %d err %v", tc, response.Status, b.writes, err)
		}
	}
}

func TestAdminForumLockCachesBeforeOriginalMutation(t *testing.T) {
	f, s, b := newAdminForumFixture(t, "04")
	form := adminForumForm("lock")
	form.Set("reason", "<b>'why|</b>")
	response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html", form))
	if err != nil || response.Status != 200 || b.writes != 1 || b.actor.SiteID != 1000 || b.actor.UserID != 1001 || b.actor.Nickname != "admin" {
		t.Fatal(response.Status, b, err)
	}
	if len(b.events) != 3 || b.events[0] != string(auth.SIDCacheBBS)+":bbs10007" || b.events[1] != string(auth.SIDCacheBBS)+":bbsTop10007" || b.events[2] != "write" {
		t.Fatal("cache order", b.events)
	}
	if strings.Contains(b.reason, "<b>") || !strings.Contains(b.reason, "&lt;b&gt;") {
		t.Fatal("original input filter absent", b.reason)
	}
}

func TestAdminForumDeleteAndPartialFailureAreExplicit(t *testing.T) {
	f, s, b := newAdminForumFixture(t, "01")
	b.mutationErr = &repository.AdminForumPartialError{Stage: "notification", Err: errors.New("failed")}
	response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html", adminForumForm("softdelete")))
	if err != nil || response.Status != 500 || b.action != "softdelete" || b.lists != 1 || len(b.events) != 4 || b.events[3] != string(auth.SIDCacheTemp)+":bbsTotal10007" {
		t.Fatal(response.Status, b, err)
	}
	body := string(response.Body)
	if !strings.Contains(body, "部分操作已写入") || strings.Contains(body, "操作成功") {
		t.Fatal("partial write falsely successful")
	}
}

func TestAdminForumFlagsDoNotInventCacheInvalidation(t *testing.T) {
	for _, action := range []string{"top", "untop", "good", "ungood", "approve", "pending"} {
		f, s, b := newAdminForumFixture(t, "01")
		response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html", adminForumForm(action)))
		if err != nil || response.Status != 200 || len(b.events) != 1 || b.events[0] != "write" {
			t.Fatal("original flag actions do not clear lock/delete cache keys", action, response.Status, b.events, err)
		}
	}
}

func TestAdminForumSearchFiltersStorageAndKeepsRawPagination(t *testing.T) {
	f, s, b := newAdminForumFixture(t, "01")
	raw := "<n>&x'"
	q := url.Values{"q": {raw}, "page": {"1"}}
	response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodGet, "/admin/forum.html?"+q.Encode(), nil))
	if err != nil || response.Status != 200 || b.filter.Keyword != raw || b.filter.StorageKeyword == nil || *b.filter.StorageKeyword != "&lt;n&gt;&amp;x‘" {
		t.Fatal("raw/storage search boundary", response.Status, b.filter, err)
	}
	body := string(response.Body)
	if !strings.Contains(body, `name="q" value="&lt;n&gt;&amp;x&#39;"`) || strings.Contains(body, `name="q" value="&amp;lt;n`) {
		t.Fatal("search input must retain raw browser value")
	}
	next := regexp.MustCompile(`<a href="([^"]+)">下一页</a>`).FindStringSubmatch(body)
	if len(next) != 2 {
		t.Fatal("next-page link missing")
	}
	response, err = callAdminForum(f, b, adminForumRequest(s, http.MethodGet, html.UnescapeString(next[1]), nil))
	if err != nil || response.Status != 200 || b.filter.Page != 2 || b.filter.Keyword != raw || b.filter.StorageKeyword == nil || *b.filter.StorageKeyword != "&lt;n&gt;&amp;x‘" {
		t.Fatal("pagination re-filtered an already encoded storage keyword", response.Status, b.filter, err)
	}
}

func TestAdminForumUncertainRowCountHintsAndExistingCacheBuckets(t *testing.T) {
	for _, tc := range []struct {
		action string
		events int
	}{{"top", 1}, {"lock", 5}, {"softdelete", 4}} {
		f, s, b := newAdminForumFixture(t, "01")
		b.mutationErr = &repository.AdminForumPartialError{Stage: "post row count", Err: errors.New("unavailable")}
		response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html", adminForumForm(tc.action)))
		if err != nil || response.Status != 500 || len(b.events) != tc.events || !strings.Contains(string(response.Body), "可能已部分写入") || strings.Contains(string(response.Body), "操作成功") {
			t.Fatal(tc.action, response.Status, b.events, err)
		}
	}
}

func TestAdminForumPartialDeleteInvalidatesAllKnownKeysBestEffort(t *testing.T) {
	f, s, b := newAdminForumFixture(t, "01")
	b.mutationErr = &repository.AdminForumPartialError{Stage: "reward rules", Err: errors.New("unavailable")}
	var keys []string
	response, err := f.serveAdminForumWithBackend(context.Background(), adminForumRequest(s, http.MethodPost, "/admin/forum.html", adminForumForm("softdelete")), b, func(kind auth.SIDCacheKind, key string) error {
		keys = append(keys, string(kind)+":"+key)
		return errors.New("cache failure")
	})
	if err != nil || response.Status != 500 || len(keys) != 3 || keys[0] != string(auth.SIDCacheBBS)+":bbs10007" || keys[1] != string(auth.SIDCacheBBS)+":bbsTop10007" || keys[2] != string(auth.SIDCacheTemp)+":bbsTotal10007" {
		t.Fatal("one cache error must not skip remaining original buckets", response.Status, keys, err)
	}
}

func TestAdminForumClassConflictDoesNotClaimWriteOrClearFlagCaches(t *testing.T) {
	f, s, b := newAdminForumFixture(t, "02")
	b.mutationErr = repository.ErrAdminForumState
	response, err := callAdminForum(f, b, adminForumRequest(s, http.MethodPost, "/admin/forum.html", adminForumForm("top")))
	if err != nil || response.Status != 409 || b.expectedClass != 7 || b.post.Top != 0 || len(b.events) != 1 || strings.Contains(string(response.Body), "操作成功") {
		t.Fatal(response.Status, b, err)
	}
}
