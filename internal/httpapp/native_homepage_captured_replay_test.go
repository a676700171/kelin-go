package httpapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	stdhtml "html"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// An offline replay of already captured public display inputs. It neither
// opens a DB nor reaches Visit; absent external captures are reported as skip.
func TestNativeHomepageCapturedPublicDisplayReplay(t *testing.T) {
	root := os.Getenv("KELIN_NATIVE_HOME_PUBLIC_INPUT")
	if root == "" {
		root = "D:\\kelin-go-runtime\\native-account-homepage-input-20261115"
	}
	wml, err := os.ReadFile(filepath.Join(root, "wml-public-blocks.tsv"))
	if os.IsNotExist(err) {
		t.Skip("captured public homepage inputs are not available")
	}
	if err != nil {
		t.Fatal(err)
	}
	style, err := os.ReadFile(filepath.Join(root, "wap2_style-public-css.txt"))
	if err != nil {
		t.Fatal(err)
	}
	input := string(wml)
	ids := []int64{305, 301, 299}
	reader := &nativeHomepageWMLTestReader{blocks: map[int64]string{}}
	for i, id := range ids {
		start := strings.Index(input, strconv.FormatInt(id, 10)+"\t1000\t0\t880\t")
		if start < 0 {
			t.Fatalf("actual public block %d is missing", id)
		}
		end := len(input)
		if i+1 < len(ids) {
			relative := strings.Index(input[start:], strconv.FormatInt(ids[i+1], 10)+"\t1000\t0\t880\t")
			if relative < 0 {
				t.Fatal("capture record order changed")
			}
			end = start + relative
		}
		fields := strings.SplitN(input[start:end], "\t", 6)
		if len(fields) != 6 {
			t.Fatalf("capture block %d has incomplete projection", id)
		}
		reader.blocks[id] = fields[5]
	}
	children := nativeHomepageCapturedRootRows(t, reader)
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	page.envelope.RequestTime = time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai())
	service := NativeHomepageService{HTTPStart: "/", ForumEnabled: true, WML: reader}
	expanded, err := service.expandWML(context.Background(), page, "[getwml=305][getwml=301][getwml=299]", map[int64]bool{}, 0)
	if err != nil {
		t.Fatalf("actual getwml expansion: %v", err)
	}
	plan, err := nativeHomepageStyleDefinition(string(style))
	if err != nil {
		t.Fatalf("actual style definition: %v", err)
	}
	page.context.Stylesheets = plan.Stylesheets
	for _, row := range children {
		text, err := service.expandWML(context.Background(), page, row.RowRemark.String(), map[int64]bool{}, 0)
		if err != nil {
			t.Fatalf("captured child expansion: %v", err)
		}
		row.RowRemark = legacy.TextFromString(text)
	}
	content, err := service.content(page, auth.ClassInfo{UserID: 1000, Name: "Actual site", Introduce: expanded}, children)
	if err != nil {
		t.Fatalf("actual captured content migration: %v", err)
	}
	var css strings.Builder
	for _, text := range plan.InlineCSS {
		css.WriteString("<style>" + text + "</style>")
	}
	content.Template = css.String() + content.Template
	view := frontend.HomepageView{PageContext: page.context, Title: "Actual site", Outcome: frontend.HomepageReady, Content: content}
	var out strings.Builder
	if err := frontend.RenderHomepage(&out, view); err != nil {
		t.Fatalf("actual captured display preflight: %v", err)
	}
	if strings.Contains(nativeHomepageWithoutTrustedTabsScript(t, out.String()), "<script") || strings.Contains(out.String(), ".aspx") {
		t.Fatal("captured display kept legacy script/route execution")
	}
	if !strings.Contains(out.String(), "/bbs/book_list.html") || !strings.Contains(out.String(), "image-set") || !strings.Contains(out.String(), "/css/orange.css") {
		t.Fatal("actual search/banner/icon styles were lost")
	}
	if strings.Contains(out.String(), "\u5df2\u5f15\u7528\u5185\u5bb9\u5757 239") {
		t.Fatal("ordinary missing getwml invented a display message")
	}
	for _, text := range []string{"\u5c1a\u672a\u63a5\u5165\u539f\u751f\u6570\u636e\u6765\u6e90", "11\u670815\u65e5 \u5468\u65e5", "\u6807\u7b7e\u5207\u6362\u63a7\u4ef6"} {
		if !strings.Contains(out.String(), text) {
			t.Fatalf("captured pending/date display lost: %q", text)
		}
	}
}

func nativeHomepageCapturedRootRows(t *testing.T, reader *nativeHomepageWMLTestReader) []*auth.WAPClassModel {
	t.Helper()
	release := os.Getenv("KELIN_NATIVE_HOME_ROOT_PUBLIC_INPUT")
	if release == "" {
		release = "D:\\kelin-go-runtime\\native-account-release-20261115-p0-01"
	}
	linked, err := os.ReadFile(filepath.Join(release, "root-linked-wml.jsonl"))
	if os.IsNotExist(err) {
		t.Skip("captured linked root content is not available")
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(linked), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var block struct {
			ID, UserID, IsCheck int64
			Content2            string "json:\"book_content2\""
		}
		if err := json.Unmarshal([]byte(line), &block); err != nil {
			t.Fatal(err)
		}
		if block.UserID != 1000 || block.IsCheck != 0 {
			t.Fatal("unapproved captured content scope")
		}
		reader.blocks[block.ID] = block.Content2
	}
	reader.missing = map[int64]bool{239: true}
	capturedRows, err := os.ReadFile(filepath.Join(release, "root-childrows.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var children []*auth.WAPClassModel
	for _, line := range strings.Split(string(capturedRows), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var row struct {
			ClassID  int64
			Hidden   int64  "json:\"ishidden\""
			Name     string "json:\"classname\""
			TypePath string
			Remark   string "json:\"siterowremark\""
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		model := auth.NewWAPClassModel()
		model.ClassID, model.IsHidden, model.Name, model.TypePath, model.RowRemark = row.ClassID, row.Hidden, legacy.TextFromString(row.Name), legacy.TextFromString(row.TypePath), legacy.TextFromString(row.Remark)
		children = append(children, model)
	}
	if len(children) != 35 {
		t.Fatal("full captured root tree is not present")
	}
	return children
}

type nativeHomepageCapturedSummaryReader struct {
	latest nativeHomepageForumReaderFunc
	titles func(context.Context, repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error)
}

func (r nativeHomepageCapturedSummaryReader) Query(ctx context.Context, q repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
	return r.latest(ctx, q)
}

func (r nativeHomepageCapturedSummaryReader) Titles(ctx context.Context, q repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error) {
	return r.titles(ctx, q)
}

// Preserve the unbound capture replay above. This replay binds both original
// title selectors and the latest-eight view to explicit fake readers.
func TestNativeHomepageCapturedPublicDisplayWithForumSummary(t *testing.T) {
	for _, failRead := range []bool{false, true} {
		name := "success"
		if failRead {
			name = "reader-error"
		}
		t.Run(name, func(t *testing.T) {
			service, page, class, children, style := nativeHomepageCapturedForumInput(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			readErr := errors.New("captured replay owned forum read failed")
			reads, visitEffects := 0, 0
			service.ForumSummary = &NativeHomepageForumProvider{Matching: nativeHomepageForumMatching(), Storage: nativeHomepageCapturedSummaryReader{latest: nativeHomepageForumReaderFunc(func(gotCtx context.Context, q repository.NativeForumPublicQuery) (repository.NativeForumPublicList, error) {
				reads++
				if gotCtx != ctx || q.SiteID != 1000 || q.ClassID != 0 || !q.Search || q.Page != 1 || q.Size != 8 || q.Key != "" || q.Type != "" || q.NumericKey != nil || q.NoMatch {
					t.Fatalf("captured selector did not use the exact owned latest-eight read: %+v", q)
				}
				if failRead {
					return repository.NativeForumPublicList{}, readErr
				}
				posts := make([]repository.NativeForumPublicPost, 8)
				for n := range posts {
					posts[n] = repository.NativeForumPublicPost{ID: int64(9008 - n), SiteID: 1000, ClassID: 874,
						Title: "Latest forum post " + strconv.Itoa(8-n), Date: "2026-11-16 01:02:03"}
				}
				posts[1].Title = "Actual <unsafe"
				posts[7].Title = "[Actual title]"
				return repository.NativeForumPublicList{Total: 8, Page: 1, Pages: 1, Size: 8, Posts: posts}, nil
			}), titles: func(gotCtx context.Context, q repository.NativeForumTitleQuery) ([]repository.NativeForumPublicPost, error) {
				reads++
				if gotCtx != ctx || q.SiteID != 1000 || q.Count != 10 ||
					!(q.ClassID == 874 && q.Sort == "20" || q.ClassID == 873 && q.Sort == "5") {
					t.Fatalf("captured tab did not use its exact original title selector: %+v", q)
				}
				if failRead {
					t.Fatal("failed latest-eight read did not stop before tab reads")
				}
				return []repository.NativeForumPublicPost{
					{ID: q.ClassID*10 + 1, SiteID: 1000, ClassID: q.ClassID, Title: "Tab first title"},
					{ID: q.ClassID*10 + 2, SiteID: 1000, ClassID: q.ClassID, Title: "Tab second title"},
				}, nil
			}}}
			visits, err := NewNativeMemberVisitExecutor(NativeMemberVisitBinding{ServerUUID: "fixture-server", Schema: "fixture-schema", Actor: "fixture-actor"},
				nativeVisitCountFunc(func(NativeMemberVisitBinding, NativeMemberCountFrame) (NativeMemberVisitResult, error) {
					visitEffects++
					t.Fatal("display composition attempted Count")
					return NativeMemberVisitResult{}, ErrNativeMemberVisitUnconfirmed
				}), nativeVisitOnlineFunc(func(NativeMemberVisitBinding, repository.NativeMemberOnlineVisitInput) (NativeMemberVisitResult, error) {
					visitEffects++
					t.Fatal("display composition attempted online Visit")
					return NativeMemberVisitResult{}, ErrNativeMemberVisitUnconfirmed
				}), func() time.Time {
					visitEffects++
					t.Fatal("display composition attempted the Visit clock")
					return time.Time{}
				})
			if err != nil {
				t.Fatal(err)
			}
			service.Visits = visits
			content, err := service.contentContext(ctx, page, class, children)
			var out bytes.Buffer
			if failRead {
				if !errors.Is(err, readErr) || content != nil || reads != 1 || visitEffects != 0 {
					t.Fatalf("failed read did not close the entire definition: content=%v err=%v reads=%d visit=%d", content, err, reads, visitEffects)
				}
				// Even an attempted render of the failed READY view must remain
				// atomic. This seam test does not simulate common admission/HTTP.
				if renderErr := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Title: class.Name, Outcome: frontend.HomepageReady, Content: content}); renderErr == nil || out.Len() != 0 {
					t.Fatal("failed forum read permitted partial homepage output")
				}
				return
			}
			if err != nil || content == nil || reads != 3 || visitEffects != 0 {
				t.Fatalf("bound captured composition failed: err=%v reads=%d visit=%d", err, reads, visitEffects)
			}
			items := content.Lists["forum0"]
			if len(items) != 8 {
				t.Fatalf("captured latest-eight summary was not merged: %+v", content.Lists)
			}
			for n, item := range items {
				id := strconv.Itoa(9008 - n)
				u, parseErr := url.Parse(item.URL)
				if parseErr != nil || u.Path != frontend.BookViewPath || u.Query().Get("siteid") != "1000" || u.Query().Get("classid") != "874" || u.Query().Get("id") != id || u.Query().Get("sid") != page.context.SID || item.Key != id || item.Detail != "11-16" || item.PendingReason != "" {
					t.Fatalf("captured real-summary row/link/order was changed: n=%d item=%+v err=%v", n, item, parseErr)
				}
			}
			if items[1].Label != "Actual <unsafe" || items[7].Label != "\uff3bActual title\uff3d" {
				t.Fatal("captured summary discarded or silently changed title projection")
			}
			for n, selectedClass := range []string{"874", "873"} {
				tab := content.Lists["forum"+strconv.Itoa(n+1)]
				if len(tab) != 2 {
					t.Fatalf("captured tab %s was not merged: %+v", selectedClass, tab)
				}
				for _, item := range tab {
					u, parseErr := url.Parse(item.URL)
					if parseErr != nil || u.Path != frontend.BookViewPath || u.Query().Get("classid") != selectedClass ||
						u.Query().Get("siteid") != "1000" || u.Query().Get("sid") != page.context.SID || item.PendingReason != "" {
						t.Fatalf("captured tab lost its original class/SID: %+v", item)
					}
				}
			}
			var css strings.Builder
			for _, text := range style.InlineCSS {
				css.WriteString("<style>" + text + "</style>")
			}
			content.Template = css.String() + content.Template
			if err := frontend.RenderHomepage(&out, frontend.HomepageView{PageContext: page.context, Title: class.Name, Outcome: frontend.HomepageReady, Content: content}); err != nil {
				t.Fatalf("bound captured full display preflight: %v", err)
			}
			body, previous := out.String(), -1
			for _, item := range items {
				position := strings.Index(body, stdhtml.EscapeString(item.Label))
				if position <= previous {
					t.Fatalf("full homepage lost latest title order: key=%s position=%d previous=%d", item.Key, position, previous)
				}
				previous = position
			}
			if strings.Count(body, frontend.BookViewPath+"?") != 12 || strings.Contains(body, "<unsafe") || strings.Contains(nativeHomepageWithoutTrustedTabsScript(t, body), "<script") || strings.Contains(body, ".aspx") || strings.Contains(body, "\u8bba\u575b\u5185\u5bb9\u5217\u8868\uff08\u680f\u76ee 0\uff09\u5c1a\u672a\u63a5\u5165\u539f\u751f\u6570\u636e\u6765\u6e90") {
				t.Fatal("supported summary stayed pending or leaked raw/legacy markup")
			}
			for _, marker := range []string{"/bbs/book_list.html", "image-set", "/css/orange.css", "tabBox1", "</main>", "</body>", "</html>"} {
				if !strings.Contains(body, marker) {
					t.Fatalf("full captured homepage lost a shell/display component: %q", marker)
				}
			}
			if visitEffects != 0 {
				t.Fatal("full display rendering invoked Visit")
			}
		})
	}
}

func nativeHomepageCapturedForumInput(t *testing.T) (NativeHomepageService, nativeMemberResolvedPage, auth.ClassInfo, []*auth.WAPClassModel, NativeHomepageStylePlan) {
	t.Helper()
	root := os.Getenv("KELIN_NATIVE_HOME_PUBLIC_INPUT")
	if root == "" {
		root = "D:\\kelin-go-runtime\\native-account-homepage-input-20261115"
	}
	raw, err := os.ReadFile(filepath.Join(root, "wml-public-blocks.tsv"))
	if os.IsNotExist(err) {
		t.Skip("captured public homepage inputs are not available")
	}
	if err != nil {
		t.Fatal(err)
	}
	styleSource, err := os.ReadFile(filepath.Join(root, "wap2_style-public-css.txt"))
	if err != nil {
		t.Fatal(err)
	}
	input, ids := string(raw), []int64{305, 301, 299}
	reader := &nativeHomepageWMLTestReader{blocks: map[int64]string{}}
	for n, id := range ids {
		start := strings.Index(input, strconv.FormatInt(id, 10)+"\t1000\t0\t880\t")
		if start < 0 {
			t.Fatalf("actual public block %d is missing", id)
		}
		end := len(input)
		if n+1 < len(ids) {
			next := strings.Index(input[start:], strconv.FormatInt(ids[n+1], 10)+"\t1000\t0\t880\t")
			if next < 0 {
				t.Fatal("capture record order changed")
			}
			end = start + next
		}
		fields := strings.SplitN(input[start:end], "\t", 6)
		if len(fields) != 6 {
			t.Fatalf("captured block %d has incomplete projection", id)
		}
		reader.blocks[id] = fields[5]
	}
	children := nativeHomepageCapturedRootRows(t, reader)
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	page.envelope.RequestTime = time.Date(2026, 11, 15, 12, 0, 0, 0, legacy.Shanghai())
	service := NativeHomepageService{HTTPStart: "/", ForumEnabled: true, WML: reader}
	expanded, err := service.expandWML(context.Background(), page, "[getwml=305][getwml=301][getwml=299]", map[int64]bool{}, 0)
	if err != nil {
		t.Fatalf("captured getwml expansion: %v", err)
	}
	style, err := nativeHomepageStyleDefinition(string(styleSource))
	if err != nil {
		t.Fatalf("captured style definition: %v", err)
	}
	page.context.Stylesheets = style.Stylesheets
	for _, row := range children {
		remark, expandErr := service.expandWML(context.Background(), page, row.RowRemark.String(), map[int64]bool{}, 0)
		if expandErr != nil {
			t.Fatalf("captured child expansion: %v", expandErr)
		}
		row.RowRemark = legacy.TextFromString(remark)
	}
	return service, page, auth.ClassInfo{UserID: 1000, Name: "Actual site", Introduce: expanded}, children, style
}
