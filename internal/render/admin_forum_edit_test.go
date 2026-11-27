package render

import (
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Promotion target: internal/render/admin_forum_edit_test.go.
func TestAdminForumEditRenderOriginalURLAndStoredText(t *testing.T) {
	model := auth.NewWAPBBSModel()
	model.ID, model.UserID, model.BookClassID = 91, 1000, 7
	model.BookTitle = legacy.TextFromString("&lt;title&gt;&amp;x")
	model.BookAuthor = legacy.TextFromString("&lt;img src=x&gt;")
	model.BookContent = legacy.TextFromString("first[br]&lt;script&gt;x&lt;/script&gt;&amp;tail")
	body := AdminForumEdit(AdminForumEditPage{SiteID: "1000", BookID: "91", Token: `"><script>token</script>`, Model: model, Classes: []repository.AdminForumClass{{ID: 7, Name: "forum"}}})
	for _, wanted := range []string{`action="/bbs/adduser.html?bookid=91"`, `href="/admin/forum.html"`, `name="tb_title" value="&lt;title&gt;&amp;x"`, `name="tb_author" value="&lt;img src=x&gt;"`, "first\r\n&lt;script&gt;x&lt;/script&gt;&amp;tail", `value="7" selected`} {
		if !strings.Contains(body, wanted) {
			t.Fatal("missing", wanted)
		}
	}
	if strings.Contains(body, "<script>") || strings.Contains(body, "<img src=x>") || strings.Contains(body, "&amp;lt;title") {
		t.Fatal("raw markup or double entity encoding")
	}
}

func TestAdminForumEditFailurePreservesRawSubmittedForm(t *testing.T) {
	model := auth.NewWAPBBSModel()
	model.BookTitle = legacy.TextFromString("old")
	body := AdminForumEdit(AdminForumEditPage{Model: model, RawForm: map[string]string{"tb_title": "<raw>&x", "FreeTextBox1": "raw\ntext"}})
	if !strings.Contains(body, `name="tb_title" value="&lt;raw&gt;&amp;x"`) || !strings.Contains(body, "raw\ntext") {
		t.Fatal("failure form did not preserve raw browser values")
	}
}
