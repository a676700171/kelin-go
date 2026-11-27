package render

import (
	"strings"
	"testing"

	"kelin-go/internal/repository"
)

func TestAdminForumEscapesAndPreservesFilters(t *testing.T) {
	p := AdminForumPage{SiteID: "1000", Token: `"><script>x</script>`, CanAudit: true, Filter: repository.AdminForumFilter{Keyword: `a&b"`, Status: "pending", ClassID: 7}, List: repository.AdminForumList{Total: 30, Page: 2, PageSize: 10, Pages: 3, Posts: []repository.AdminForumPost{{ID: 91, ClassID: 7, Title: "&lt;script&gt;bad&lt;/script&gt;", Author: "<img src=x>", AuthorID: "1003", Check: 1}}}}
	body := AdminForum(p)
	for _, unsafe := range []string{"<script>", "<img src=x>", `value=""><script>`} {
		if strings.Contains(body, unsafe) {
			t.Fatal("unsafe markup", unsafe)
		}
	}
	for _, wanted := range []string{`action="/admin/forum.html"`, `action="/admin/forum.html?`, `href="/admin/forum.html?`, `href="/bbs/adduser.html?bookid=91"`, `name="csrf"`, `value="approve"`, `q=a%26b%22`, `classid=7`, `status=pending`, `page=3`, `&lt;script&gt;bad&lt;/script&gt;`} {
		if !strings.Contains(body, wanted) {
			t.Fatal("missing", wanted)
		}
	}
	if strings.Contains(body, `value="softdelete"`) {
		t.Fatal("pending post must not offer delete")
	}
	if strings.Contains(body, "/Admin/Forum.aspx") || strings.Contains(body, "/bbs/addUser.aspx") {
		t.Fatal("forum management must render native HTML actions without response rewriting")
	}
}

func TestAdminForumNoAuditControlsForModerator(t *testing.T) {
	body := AdminForum(AdminForumPage{List: repository.AdminForumList{Page: 1, PageSize: 20, Pages: 1, Posts: []repository.AdminForumPost{{ID: 91, Check: 0}}}})
	if strings.Contains(body, `name="action" value="approve"`) || strings.Contains(body, `name="action" value="pending"`) {
		t.Fatal("moderator audit control")
	}
	if !strings.Contains(body, `value="softdelete"`) {
		t.Fatal("missing original moderation deletion")
	}
}

func TestAdminForumStoredEntitiesDecodeExactlyOnce(t *testing.T) {
	p := AdminForumPage{
		Classes: []repository.AdminForumClass{{ID: 7, Name: "A&amp;B&lt;forum&gt;"}},
		List: repository.AdminForumList{Page: 1, PageSize: 20, Pages: 1, Posts: []repository.AdminForumPost{{
			ID: 91, ClassID: 7, ClassName: "A&amp;B&lt;forum&gt;",
			Title:   "Title &amp; &#39; &lt;script&gt;",
			Author:  "Nick &amp; &lt;img src=x&gt;",
			WhyLock: "{reason:&lt;script&gt;x&lt;/script&gt; &amp;}<br/>{literal:&amp;lt;br/&amp;gt;}",
		}}},
	}
	body := AdminForum(p)
	for _, wanted := range []string{"A&amp;B&lt;forum&gt;", "Title &amp; &#39; &lt;script&gt;", "Nick &amp; &lt;img src=x&gt;", "{reason:&lt;script&gt;x&lt;/script&gt; &amp;}\n{literal:&amp;lt;br/&amp;gt;}"} {
		if !strings.Contains(body, wanted) {
			t.Fatal("stored text decoded incorrectly", wanted)
		}
	}
	for _, unsafe := range []string{"<script>", "<img src=x>", "A&amp;amp;B", "Title &amp;amp;", "Nick &amp;amp;"} {
		if strings.Contains(body, unsafe) {
			t.Fatal("raw markup or double-escaped stored text", unsafe)
		}
	}
}

func TestAdminForumManagementHomeUsesRegisteredIndex(t *testing.T) {
	body := AdminForum(AdminForumPage{})
	if !strings.Contains(body, `href="/admin/index.html">管理首页`) || strings.Contains(body, "/Admin/Default.aspx") {
		t.Fatal("management home must use the registered desktop route")
	}
}
