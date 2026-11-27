package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Promotion target: internal/httpapp/admin_forum_edit_test.go.
type adminForumEditFixture struct {
	model                   *auth.WAPBBSModel
	reads, writes           int
	site                    int64
	expected                repository.AdminForumEditExpected
	saved                   *auth.WAPBBSModel
	saveErr, errorAfterSave error
}

func (b *adminForumEditFixture) Classes(context.Context, int64) ([]repository.AdminForumClass, error) {
	return []repository.AdminForumClass{{ID: 7, Name: "old", Admin: "1001"}, {ID: 8, Name: "new", Admin: "1001"}}, nil
}
func (b *adminForumEditFixture) Model(_ context.Context, site, id int64) (*auth.WAPBBSModel, error) {
	b.reads++
	b.site = site
	if b.reads > 1 && b.errorAfterSave != nil {
		return nil, b.errorAfterSave
	}
	return b.model, nil
}
func (b *adminForumEditFixture) Save(_ context.Context, expected repository.AdminForumEditExpected, model *auth.WAPBBSModel) (bool, error) {
	b.writes++
	b.expected, b.saved = expected, model
	if b.saveErr != nil {
		return false, b.saveErr
	}
	copy := *model
	copy.BookTitle = legacy.TextFromString("database &lt;result&gt;")
	b.model = &copy
	return true, nil
}

func adminForumEditTestFixture(t *testing.T) (LegacyFlow, *ASPNETSession, *adminForumEditFixture) {
	f, s, _ := newAdminForumFixture(t, "04")
	s.SetString("AdminForumEdit:CSRF", "edit-token")
	model := auth.NewWAPBBSModel()
	model.ID, model.UserID, model.BookClassID = 91, 1000, 7
	model.BookTitle, model.BookAuthor, model.BookPub, model.BookContent = legacy.TextFromString("old"), legacy.TextFromString("author"), legacy.TextFromString("1003"), legacy.TextFromString("content")
	model.BookRe, model.BookClick, model.BookTop, model.BookGood, model.IsLock, model.IsCheck, model.HasMoney, model.SmallType = 5, 20, 1, 1, 1, 1, 12, 4
	model.BookDate, _ = legacy.CLRBusinessDateTime(time.Date(2026, 11, 1, 1, 2, 0, 0, time.Local), 0)
	model.ReDate = model.BookDate
	return f, s, &adminForumEditFixture{model: model}
}

func adminForumEditTestForm() url.Values {
	return url.Values{"csrf": {"edit-token"}, "action": {"save"}, "tb_title": {" new <title>&x "}, "tb_author": {""}, "tb_source": {"3"}, "tb_sendmoney": {"10"}, "ddl_type": {"8"}, "ddl_subtype": {""}, "ddl_systype": {""}, "FreeTextBox1": {"first\r\n&tail"}}
}

func TestAdminForumEditNormalSaveAndDatabaseReadback(t *testing.T) {
	f, s, b := adminForumEditTestFixture(t)
	form := adminForumEditTestForm()
	form.Set("siteid", "9999")
	form.Set("bookid", "9999")
	response, err := f.serveAdminForumEditWithBackend(context.Background(), adminForumRequest(s, http.MethodPost, "/bbs/adduser.html?bookid=91&siteid=9999", form), b)
	if err != nil || response.Status != 200 || b.reads != 2 || b.writes != 1 || b.site != 1000 || b.expected.SiteID != 1000 || b.expected.ID != 91 || b.expected.ClassID != 7 || b.saved.BookClassID != 8 {
		t.Fatal(response.Status, b, err)
	}
	if b.saved.BookPub.String() != "1003" || b.saved.BookRe != 5 || b.saved.BookClick != 20 || b.saved.BookTop != 1 || b.saved.BookGood != 1 || b.saved.IsLock != 1 || b.saved.IsCheck != 1 || b.saved.HasMoney != 12 || b.saved.SmallType != 4 {
		t.Fatal("full-model editor discarded untouched original fields", b.saved)
	}
	if b.saved.BookTitle.String() != "new &lt;title&gt;&amp;x" || b.saved.BookAuthor.String() != "admin" || b.saved.BookContent.String() != "first[br]&amp;tail" || b.saved.ReShow != 3 || b.saved.SendMoney != 10 {
		t.Fatal("original desktop form transformations changed", b.saved)
	}
	body := string(response.Body)
	if !strings.Contains(body, "保存成功，已从数据库重新读取") || !strings.Contains(body, `name="tb_title" value="database &lt;result&gt;"`) || strings.Contains(body, `name="tb_title" value="new`) {
		t.Fatal("submitted memory values replaced actual database readback")
	}
}

func TestAdminForumEditGetCannotWrite(t *testing.T) {
	f, s, b := adminForumEditTestFixture(t)
	response, err := f.serveAdminForumEditWithBackend(context.Background(), adminForumRequest(s, http.MethodGet, "/bbs/adduser.html?bookid=91&action=save", nil), b)
	if err != nil || response.Status != 200 || b.reads != 1 || b.writes != 0 {
		t.Fatal(response.Status, b, err)
	}
}

func TestAdminForumEditRejectsCSRFUnknownDestinationAndResources(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   func(url.Values)
		status int
	}{{"csrf", func(v url.Values) { v.Set("csrf", "bad") }, 403}, {"class", func(v url.Values) { v.Set("ddl_type", "9999") }, 403}, {"resource", func(v url.Values) { v.Set("ddl_systype", "9") }, 400}, {"number", func(v url.Values) { v.Set("tb_sendmoney", "1.5") }, 400}, {"missing", func(v url.Values) { v.Del("FreeTextBox1") }, 400}} {
		t.Run(tc.name, func(t *testing.T) {
			f, s, b := adminForumEditTestFixture(t)
			form := adminForumEditTestForm()
			tc.edit(form)
			response, err := f.serveAdminForumEditWithBackend(context.Background(), adminForumRequest(s, http.MethodPost, "/bbs/adduser.html?bookid=91", form), b)
			if err != nil || response.Status != tc.status || b.writes != 0 {
				t.Fatal(response.Status, b.writes, err)
			}
		})
	}
}

func TestAdminForumEditReadbackFailureDoesNotClaimSuccess(t *testing.T) {
	f, s, b := adminForumEditTestFixture(t)
	b.errorAfterSave = errors.New("readback failed")
	response, err := f.serveAdminForumEditWithBackend(context.Background(), adminForumRequest(s, http.MethodPost, "/bbs/adduser.html?bookid=91", adminForumEditTestForm()), b)
	if err != nil || response.Status != 500 || b.writes != 1 || b.reads != 2 || !strings.Contains(string(response.Body), "重新读取失败") || strings.Contains(string(response.Body), "保存成功") {
		t.Fatal(response.Status, b, err)
	}
}

func TestAdminForumEditOriginalTitleTruncationAndTwoClockReads(t *testing.T) {
	f, _, b := adminForumEditTestFixture(t)
	form := map[string]string{"tb_title": strings.Repeat("x", 201), "tb_author": "author", "FreeTextBox1": "content", "ddl_type": "", "ddl_subtype": ""}
	calls := 0
	model, err := adminForumEditModel(b.model, 1000, "admin", form, f.WAPSettings.GetAppString, func() time.Time { calls++; return time.Date(2026, 11, 15, 12, 34, calls, 0, time.Local) })
	if err != nil || len(model.BookTitle) != 200 || calls != 2 || model.BookClassID != 7 || model.SmallType != 4 || model.ReShow != 0 || model.SendMoney != 0 {
		t.Fatal(model, calls, err)
	}
}
