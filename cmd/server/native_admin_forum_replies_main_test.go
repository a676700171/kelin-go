package main

import (
	"context"
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// These inert handles test constructor/registrar composition only. No driver,
// connection, SQL, authenticated page admission, or runtime witness is implied.
func nativeAdminForumRepliesMainFixture(t *testing.T) (*httpapp.NativeAdminReads, repository.NativeAdminDirectPool, repository.NativeAdminUserBulkLockSchema) {
	t.Helper()
	pool := repository.NativeAdminDirectPool{ReadDB: new(sql.DB), CommandDB: new(sql.DB)}
	settings, err := legacy.NewAppSettings(map[string]*string{})
	if err != nil {
		t.Fatal(err)
	}
	reads, err := httpapp.NewNativeAdminReads(httpapp.NativeAdminReadsDependencies{
		Sessions: new(httpapp.ASPNETSessionStore), Settings: settings,
		Accounts: repository.NativeAdminDirectAccountsRepository{Pool: pool},
		Users:    repository.NativeAdminDirectUsersRepository{Pool: pool},
		Forum:    repository.NativeAdminDirectForumRepository{Pool: pool},
		Matching: auth.WAPCultureSteps{IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil }},
		Now:      func() time.Time { return time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return reads, pool, repository.NativeAdminUserBulkLockSchema{UserDDL: "constructor-presence-only-fixture"}
}

// RouteInfo contains a non-nil function, which DeepEqual always rejects.
// Compare the exposed metadata/code identity and separately exercise the owner.
func nativeAdminForumRepliesMainSameRoutes(a, b gin.RoutesInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i, route := range a {
		other := b[i]
		if route.Method != other.Method || route.Path != other.Path || route.Handler != other.Handler ||
			reflect.ValueOf(route.HandlerFunc).Pointer() != reflect.ValueOf(other.HandlerFunc).Pointer() {
			return false
		}
	}
	return true
}

func TestNativeAdminForumRepliesMainRouteComparisonDoesNotDeepEqualFunctions(t *testing.T) {
	first := func(*gin.Context) {}
	second := func(c *gin.Context) { c.Status(http.StatusAccepted) }
	routes := gin.RoutesInfo{{Method: http.MethodGet, Path: "/fixture", Handler: "first", HandlerFunc: first}}
	if !nativeAdminForumRepliesMainSameRoutes(routes, append(gin.RoutesInfo{}, routes...)) {
		t.Fatal("unchanged function rejected")
	}
	for _, field := range []string{"method", "path", "handler", "function"} {
		changed := append(gin.RoutesInfo{}, routes...)
		switch field {
		case "method":
			changed[0].Method = http.MethodPost
		case "path":
			changed[0].Path = "/changed"
		case "handler":
			changed[0].Handler = "second"
		case "function":
			changed[0].HandlerFunc = second
		}
		if nativeAdminForumRepliesMainSameRoutes(routes, changed) {
			t.Fatal("changed route admitted", field)
		}
	}
}

func TestNativeAdminForumRepliesMainActualPresenterConstructorAndOriginalOwners(t *testing.T) {
	reads, pool, schema := nativeAdminForumRepliesMainFixture(t)
	present := httpapp.NewNativeAdminForumRepliesDisplayPresenter(httpapp.NativeAdminForumRepliesDisplayRoutes{})
	service, err := nativeAccountAdminForumRepliesRoutes(reads, pool, schema, present)
	if err != nil || service == nil {
		t.Fatal("main must construct the actual dedicated replies service", err)
	}
	// No exported presenter accessor exists. Read only the function pointer to
	// prove the constructor did not substitute a public/generic renderer.
	bound := reflect.ValueOf(service).Elem().FieldByName("present")
	if !bound.IsValid() || bound.Kind() != reflect.Func || bound.Pointer() != reflect.ValueOf(present).Pointer() {
		t.Fatal("main constructor replaced the dedicated WEB presenter")
	}
	for _, global := range []bool{true, false} {
		filter := repository.NativeAdminForumRepliesFilter{Global: global, SiteID: 12, OrderField: "id", OrderType: 1, Page: 1, PageSize: 25}
		row := repository.NativeAdminForumReplyRow{}
		for i, value := range []string{"902", "site", "431", "nickname", "56", "700", "literal reply", "2026-11-20", "0", "0", "1", "876", "0", "0"} {
			row.Cells[i] = sql.NullString{String: value, Valid: true}
		}
		input := httpapp.NativeAdminForumRepliesPresentation{Global: global, SiteID: 12, ActorID: 34,
			Controls:   httpapp.NativeAdminForumRepliesControls{OrderField: "id", OrderType: 1, Page: 1, PageSize: 25},
			Page:       repository.NativeAdminForumRepliesPage{Filter: filter, Total: 1, Page: 1, PageSize: 25, Pages: 1, Rows: []repository.NativeAdminForumReplyRow{row}},
			QueryToken: "main-query-fixture", ReviewToken: "main-review-fixture", LoadTime: "0",
		}
		body, err := present(input)
		if err != nil {
			t.Fatal("actual dedicated display presenter", err)
		}
		path := httpapp.NativeAdminScopedForumRepliesPath
		if global {
			path = httpapp.NativeAdminGlobalForumRepliesPath
		}
		for _, want := range []string{`action="` + path + `"`, `id="DataGrid1"`, `id="tblManageRanks"`, `id="TextBox2"`, `data-pending="content-management"`, `data-pending="preview"`} {
			if !strings.Contains(body, want) {
				t.Fatal("main presenter lost original WEB shape or pending boundary", global, want)
			}
		}
		for _, wrong := range []string{`.aspx`, `/bbs/BookView.html`, `/bbs/book_view.html`, `/bbs/admin_userlist.html`, `/bbs/userlist.html`, `/bbs/viewUser.html`, `/bbs/admin_modifyUser.html`, `name="needpassword"`} {
			if strings.Contains(body, wrong) {
				t.Fatal("main enabled unowned consumer/public fallback/WAP gate", global, wrong)
			}
		}
	}
	engine := gin.New()
	registrars := []httpapp.NativeRouteRegistrar{service}
	for _, registrar := range registrars {
		if err := registrar.RegisterNativeRoutes(engine); err != nil {
			t.Fatal("actual final registrar interface", err)
		}
	}
	counts := map[string]int{}
	for _, route := range engine.Routes() {
		if route.Path != httpapp.NativeAdminGlobalForumRepliesPath && route.Path != httpapp.NativeAdminScopedForumRepliesPath {
			t.Fatal("dedicated replies registrar claimed another producer", route.Path)
		}
		counts[route.Method+" "+route.Path]++
	}
	for _, path := range []string{httpapp.NativeAdminGlobalForumRepliesPath, httpapp.NativeAdminScopedForumRepliesPath} {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodHead, http.MethodOptions, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodConnect, http.MethodTrace} {
			if counts[method+" "+path] != 1 {
				t.Fatal("original HTML route did not have exactly one real Any owner", method, path)
			}
		}
		request := httptest.NewRequest(http.MethodPatch, path, nil)
		response, err := service.Handle(context.Background(), request)
		if err != nil || response.Status != http.StatusMethodNotAllowed {
			t.Fatal("original path did not reach dedicated method admission", path, err)
		}
	}
	before := append(gin.RoutesInfo{}, engine.Routes()...)
	if err := service.RegisterNativeRoutes(engine); err == nil || !nativeAdminForumRepliesMainSameRoutes(before, engine.Routes()) {
		t.Fatal("repeated registrar consumed or duplicated an owner")
	}
	for _, wrong := range []string{"/bbs/admin_guestlist.aspx", "/bbs/guestlist.aspx", "/bbs/admin_userlist.html", "/bbs/userlist.html", "/bbs/BookView.html"} {
		response, err := service.Handle(context.Background(), httptest.NewRequest(http.MethodGet, wrong, nil))
		if err != nil || response.Status != http.StatusNotFound {
			t.Fatal("foreign/ASPX/content/public path fell back to replies service", wrong, err)
		}
	}
}

func TestNativeAdminForumRepliesMainConstructorRejectsIncompleteDependencies(t *testing.T) {
	for _, name := range []string{"nil-reads", "unqualified-reads", "nil-read-pool", "nil-command-pool", "aliased-pools", "empty-user-ddl", "nil-presenter"} {
		t.Run(name, func(t *testing.T) {
			reads, pool, schema := nativeAdminForumRepliesMainFixture(t)
			present := httpapp.NewNativeAdminForumRepliesDisplayPresenter(httpapp.NativeAdminForumRepliesDisplayRoutes{})
			if _, err := nativeAccountAdminForumRepliesRoutes(reads, pool, schema, present); err != nil {
				t.Fatal("capable constructor baseline", err)
			}
			switch name {
			case "nil-reads":
				reads = nil
			case "unqualified-reads":
				reads = new(httpapp.NativeAdminReads)
			case "nil-read-pool":
				pool.ReadDB = nil
			case "nil-command-pool":
				pool.CommandDB = nil
			case "aliased-pools":
				pool.CommandDB = pool.ReadDB
			case "empty-user-ddl":
				schema.UserDDL = ""
			case "nil-presenter":
				present = nil
			}
			if service, err := nativeAccountAdminForumRepliesRoutes(reads, pool, schema, present); err == nil || service != nil {
				t.Fatal("incomplete constructor fabricated a replies capability")
			}
		})
	}
}

func TestNativeAdminForumRepliesMainDuplicatePreflightIsAtomic(t *testing.T) {
	for _, path := range []string{httpapp.NativeAdminGlobalForumRepliesPath, httpapp.NativeAdminScopedForumRepliesPath} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			reads, pool, schema := nativeAdminForumRepliesMainFixture(t)
			service, err := nativeAccountAdminForumRepliesRoutes(reads, pool, schema, httpapp.NewNativeAdminForumRepliesDisplayPresenter(httpapp.NativeAdminForumRepliesDisplayRoutes{}))
			if err != nil {
				t.Fatal(err)
			}
			engine := gin.New()
			engine.Handle(method, path, func(c *gin.Context) { c.String(http.StatusAccepted, "original-owner") })
			before := append(gin.RoutesInfo{}, engine.Routes()...)
			if err := service.RegisterNativeRoutes(engine); err == nil || !nativeAdminForumRepliesMainSameRoutes(before, engine.Routes()) {
				t.Fatal("duplicate original owner left a partial registrar", method, path)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, httptest.NewRequest(method, path, nil))
			if response.Code != http.StatusAccepted || response.Body.String() != "original-owner" {
				t.Fatal("preexisting handler behavior changed", method, path)
			}
		}
	}
}

func nativeAdminForumRepliesMainAST(t *testing.T, path string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.AllErrors)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func nativeAdminForumRepliesMainCallName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

// These source-level checks complement the real constructor/registrar test:
// main's final batch must use THIS service and not a lookalike test registrar.
func nativeAdminForumRepliesMainOwnedDisplayRoutes(routes *ast.CompositeLit) bool {
	if routes == nil || len(routes.Elts) != 2 {
		return false
	}
	wanted := map[string]string{"Preview": `"/bbs/viewUser.html"`, "Modify": `"/bbs/admin_modifyUser.html"`}
	for _, element := range routes.Elts {
		field, ok := element.(*ast.KeyValueExpr)
		if !ok {
			return false
		}
		key, ok := field.Key.(*ast.Ident)
		if !ok {
			return false
		}
		value, ok := field.Value.(*ast.BasicLit)
		if !ok || value.Kind != token.STRING || wanted[key.Name] == "" || wanted[key.Name] != value.Value {
			return false
		}
		delete(wanted, key.Name)
	}
	return len(wanted) == 0
}

func TestNativeAdminForumRepliesMainOwnedDisplayRoutesRejectUnownedCapabilities(t *testing.T) {
	for _, test := range []struct {
		name, fields string
		allowed      bool
	}{
		{"original", `Preview: "/bbs/viewUser.html", Modify: "/bbs/admin_modifyUser.html"`, true},
		{"reordered", `Modify: "/bbs/admin_modifyUser.html", Preview: "/bbs/viewUser.html"`, true},
		{"preview-only", `Preview: "/bbs/viewUser.html"`, false},
		{"duplicate", `Preview: "/bbs/viewUser.html", Preview: "/bbs/viewUser.html"`, false},
		{"content", `Preview: "/bbs/viewUser.html", Content: "/bbs/admin_userlist.html"`, false},
		{"extra", `Preview: "/bbs/viewUser.html", Modify: "/bbs/admin_modifyUser.html", Content: "/bbs/admin_userlist.html"`, false},
		{"aspx", `Preview: "/bbs/viewUser.html", Modify: "/bbs/admin_modifyUser.aspx"`, false},
		{"blank", `Preview: "/bbs/viewUser.html", Modify: ""`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			expression, err := parser.ParseExpr("Routes{" + test.fields + "}")
			if err != nil {
				t.Fatal(err)
			}
			if nativeAdminForumRepliesMainOwnedDisplayRoutes(expression.(*ast.CompositeLit)) != test.allowed {
				t.Fatal("original separately owned routes were not enforced")
			}
		})
	}
}

func TestNativeAdminForumRepliesMainActualCompositionSourceBindings(t *testing.T) {
	file := nativeAdminForumRepliesMainAST(t, "native_account.go")
	factoryCount, finalBatchCount, configuredBatchCount := 0, 0, 0
	previewFactoryCount, previewBatchCount := 0, 0
	editorFactoryCount, editorBatchCount := 0, 0
	ast.Inspect(file, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok && nativeAdminForumRepliesMainCallName(call) == "configuredNativeSiteHandler" {
			if len(call.Args) > 0 {
				if id, ok := call.Args[0].(*ast.Ident); ok && id.Name == "registrars" {
					configuredBatchCount++
				}
			}
		}
		assignment, ok := node.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, rhs := range assignment.Rhs {
			if call, ok := rhs.(*ast.CallExpr); ok && nativeAdminForumRepliesMainCallName(call) == "nativeAccountAdminForumReplyEdit" {
				editorFactoryCount++
				if len(assignment.Lhs) == 0 || len(call.Args) != 4 {
					t.Fatal("editor factory owner or dependencies missing")
				}
				owner, ok := assignment.Lhs[0].(*ast.Ident)
				if !ok || owner.Name != "replyEdit" {
					t.Fatal("dedicated editor factory result discarded")
				}
				reads, ok := call.Args[0].(*ast.Ident)
				if !ok || reads.Name != "adminReads" {
					t.Fatal("editor does not consume actual admin reads")
				}
				pool, ok := call.Args[1].(*ast.SelectorExpr)
				if !ok || pool.Sel.Name != "Pool" {
					t.Fatal("editor pool missing")
				}
				accounts, ok := pool.X.(*ast.Ident)
				if !ok || accounts.Name != "adminAccounts" {
					t.Fatal("editor does not consume actual admin pool")
				}
				schema, ok := call.Args[2].(*ast.SelectorExpr)
				if !ok || schema.Sel.Name != "UserDDL" {
					t.Fatal("editor real schema missing")
				}
				index, ok := schema.X.(*ast.IndexExpr)
				if !ok {
					t.Fatal("editor schema is not the captured admin schema")
				}
				schemas, ok := index.X.(*ast.Ident)
				if !ok || schemas.Name != "bulkLockSchemas" {
					t.Fatal("editor schema owner changed")
				}
				zero, ok := index.Index.(*ast.BasicLit)
				if !ok || zero.Kind != token.INT || zero.Value != "0" {
					t.Fatal("editor captured schema index changed")
				}
				present, ok := call.Args[3].(*ast.CallExpr)
				if !ok || nativeAdminForumRepliesMainCallName(present) != "NewNativeAdminForumReplyEditDisplayPresenter" || len(present.Args) != 0 {
					t.Fatal("main replaced original dedicated WEB editor display")
				}
			}
			if call, ok := rhs.(*ast.CallExpr); ok && nativeAdminForumRepliesMainCallName(call) == "nativeAccountAdminForumWebPreview" {
				previewFactoryCount++
				if len(assignment.Lhs) == 0 || len(call.Args) != 3 {
					t.Fatal("preview factory owner or dependencies missing")
				}
				owner, ok := assignment.Lhs[0].(*ast.Ident)
				if !ok || owner.Name != "forumWebPreview" {
					t.Fatal("dedicated preview factory result discarded")
				}
				present, ok := call.Args[2].(*ast.CallExpr)
				if !ok || nativeAdminForumRepliesMainCallName(present) != "NewNativeAdminForumWebPreviewDisplayPresenter" || len(present.Args) != 0 {
					t.Fatal("main replaced original WEB preview display")
				}
			}
			if call, ok := rhs.(*ast.CallExpr); ok && nativeAdminForumRepliesMainCallName(call) == "nativeAccountAdminForumRepliesRoutes" {
				factoryCount++
				if len(assignment.Lhs) == 0 {
					t.Fatal("replies factory result discarded")
				}
				owner, ok := assignment.Lhs[0].(*ast.Ident)
				if !ok || owner.Name != "adminReplies" || len(call.Args) != 4 {
					t.Fatal("replies constructor owner/arguments changed")
				}
				present, ok := call.Args[3].(*ast.CallExpr)
				if !ok || nativeAdminForumRepliesMainCallName(present) != "NewNativeAdminForumRepliesDisplayPresenter" || len(present.Args) != 1 {
					t.Fatal("main does not use actual dedicated display presenter")
				}
				routes, ok := present.Args[0].(*ast.CompositeLit)
				if !ok || !nativeAdminForumRepliesMainOwnedDisplayRoutes(routes) {
					t.Fatal("main must enable exactly the separately constructed original WEB preview and editor routes")
				}
			}
			if list, ok := rhs.(*ast.CompositeLit); ok {
				for _, element := range list.Elts {
					if id, ok := element.(*ast.Ident); ok && id.Name == "adminReplies" {
						finalBatchCount++
					}
					if id, ok := element.(*ast.Ident); ok && id.Name == "forumWebPreview" {
						previewBatchCount++
					}
					if id, ok := element.(*ast.Ident); ok && id.Name == "replyEdit" {
						editorBatchCount++
					}
				}
			}
			if call, ok := rhs.(*ast.CallExpr); ok && nativeAdminForumRepliesMainCallName(call) == "append" {
				for _, argument := range call.Args {
					if id, ok := argument.(*ast.Ident); ok && id.Name == "adminReplies" {
						finalBatchCount++
					}
					if id, ok := argument.(*ast.Ident); ok && id.Name == "forumWebPreview" {
						previewBatchCount++
					}
					if id, ok := argument.(*ast.Ident); ok && id.Name == "replyEdit" {
						editorBatchCount++
					}
				}
			}
		}
		return true
	})
	if factoryCount != 1 || finalBatchCount != 1 || configuredBatchCount != 1 {
		t.Fatal("actual constructor/final registrar batch is missing or duplicated", factoryCount, finalBatchCount, configuredBatchCount)
	}
	if previewFactoryCount != 1 || previewBatchCount != 1 {
		t.Fatal("preview capability has no unique actual constructor/final owner", previewFactoryCount, previewBatchCount)
	}
	if editorFactoryCount != 1 || editorBatchCount != 1 {
		t.Fatal("editor capability has no unique actual constructor/final owner", editorFactoryCount, editorBatchCount)
	}
	wrapper := nativeAdminForumRepliesMainAST(t, "native_admin_forum_replies.go")
	returns := 0
	ast.Inspect(wrapper, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			if nativeAdminForumRepliesMainCallName(call) != "NewNativeAdminForumRepliesPageService" || len(call.Args) != 4 {
				t.Fatal("main wrapper introduced a different consumer/fallback")
			}
			returns++
			if id, ok := call.Args[3].(*ast.Ident); !ok || id.Name != "present" {
				t.Fatal("main wrapper replaced presenter authority")
			}
		}
		return true
	})
	if returns != 1 {
		t.Fatal("main wrapper does not directly construct one replies service")
	}
}

func TestNativeAdminForumRepliesMainDedicatedAdmissionHasNoWAPCookieGate(t *testing.T) {
	file := nativeAdminForumRepliesMainAST(t, filepath.Join("..", "..", "internal", "httpapp", "native_admin_forum_replies_page.go"))
	authorizeCount, readAllowedCount, freshCount := 0, 0, 0
	for _, declaration := range file.Decls {
		fn, ok := declaration.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "authorize" {
			continue
		}
		authorizeCount++
		ast.Inspect(fn.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			name := nativeAdminForumRepliesMainCallName(call)
			switch name {
			case "ReadAllowed":
				readAllowedCount++
			case "fresh":
				freshCount++
			case "forumCookie", "nativeAdminForumReadCookie", "nativeAdminCookieOperation", "NewNativeAdminDirectOperationFactory", "CheckWAPAdminNeedPassWord":
				t.Fatal("dedicated WEB replies acquired the separate WAP cookie gate", name)
			}
			return true
		})
	}
	if authorizeCount != 1 || readAllowedCount != 1 || freshCount != 1 {
		t.Fatal("latest WEB replies role admission was replaced", authorizeCount, readAllowedCount, freshCount)
	}
}
