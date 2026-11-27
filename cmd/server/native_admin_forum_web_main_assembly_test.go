package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"testing"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Unit callbacks below are not qualification of an original timeout display.
// Production main must supply the separately owned Type -1/-2 producer.
func nativeWebAssemblyTestPresenters() nativeAccountAdminForumWebPresenters {
	return nativeAccountAdminForumWebPresenters{
		Content: func(httpapp.NativeAdminForumWebContentPresentation) (string, error) { return "unit content", nil },
		Timeout: func(httpapp.NativeAdminForumWebFeatureTimeoutPresentation) (string, error) {
			return "unit timeout", nil
		},
	}
}

func TestNativeAdminForumWebMainAssemblyRequiresBothTypedDisplays(t *testing.T) {
	p := nativeWebAssemblyTestPresenters()
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	missing := p
	missing.Timeout = nil
	if err := missing.validate(); !errors.Is(err, httpapp.ErrNativeAdminForumWebFeatureTimeout) {
		t.Fatal("missing typed timeout admitted", err)
	}
	missing = p
	missing.Content = nil
	if err := missing.validate(); !errors.Is(err, httpapp.ErrNativeAdminForumWebContent) {
		t.Fatal("missing content admitted", err)
	}
}

func TestNativeAdminForumWebMainAssemblyMissingTypedTimeoutFailsBeforeAnyDependency(t *testing.T) {
	p := nativeWebAssemblyTestPresenters()
	p.Timeout = nil
	routes, err := nativeAccountAdminForumWebRoutes(nil, repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{}, nil, p)
	if routes != nil || !errors.Is(err, httpapp.ErrNativeAdminForumWebFeatureTimeout) {
		t.Fatal(routes, err)
	}
}

func TestNativeAdminForumWebMainAssemblyRejectsMissingReadsAndSettings(t *testing.T) {
	p := nativeWebAssemblyTestPresenters()
	for _, reads := range []*httpapp.NativeAdminReads{nil, &httpapp.NativeAdminReads{}} {
		routes, err := nativeAccountAdminForumWebRoutes(reads, repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{}, nil, p)
		if routes != nil || !errors.Is(err, httpapp.ErrNativeAdminForumWebContent) {
			t.Fatal(routes, err)
		}
	}
}

func TestNativeAdminForumWebMainAssemblyRejectsUnqualifiedCommandPoolWithoutRendering(t *testing.T) {
	calls := 0
	p := nativeAccountAdminForumWebPresenters{Content: func(httpapp.NativeAdminForumWebContentPresentation) (string, error) { calls++; return "", nil }, Timeout: func(httpapp.NativeAdminForumWebFeatureTimeoutPresentation) (string, error) { calls++; return "", nil }}
	routes, err := nativeAccountAdminForumWebRoutes(&httpapp.NativeAdminReads{}, repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{}, &legacy.AppSettings{}, p)
	if routes != nil || !errors.Is(err, repository.ErrNativeAdminForumWebScopedCommand) || calls != 0 {
		t.Fatal(routes, calls, err)
	}
}

func TestNativeAdminForumWebMainSuccessorIncompletePairFailsBeforePoolIO(t *testing.T) {
	p := nativeWebAssemblyTestPresenters()
	p.Timeout = nil
	handler, err := configuredNativeAccountHandlerWithStorageGroupBuyWaBaoAndForumWeb(repository.Users{}, nil, nil, nil, nil, nil, nil, "", "", nil, nil, nil, nil, nil, &p)
	if handler != nil || !errors.Is(err, httpapp.ErrNativeAdminForumWebFeatureTimeout) {
		t.Fatal(handler, err)
	}
}

func nativeWebAssemblyTestFunction(t *testing.T, path, name string) *ast.FuncDecl {
	t.Helper()
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == name {
			return fn
		}
	}
	t.Fatal("missing real composition function", name)
	return nil
}

func nativeWebAssemblyCallName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

func TestNativeAdminForumWebMainAssemblyConcreteConstructionOrder(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "native_admin_forum_web_main_assembly.go", "nativeAccountAdminForumWebRoutes")
	calls := []string{}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			calls = append(calls, nativeWebAssemblyCallName(call))
		}
		return true
	})
	want := []string{"validate", "NewNativeAdminForumWebScopedCommandRepository", "nativeAccountAdminForumWebDeleteAdapter", "nativeAccountAdminForumWebFeatureGate", "nativeAccountAdminForumWebContentRoutes", "InstallNativeScoped00Review", "NewNativeAdminForumWebScopedCommandAdapter", "InstallNativeScopedCommands", "InstallNativeDelete", "NewNativeAdminForumWebContentFeatureRoutes"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatal("real pool/feature/cache/review/command/decorator order drift", calls)
	}
}

func TestNativeAdminForumWebMainAssemblyPassesTimeoutDirectlyToFeatureRegistrar(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "native_admin_forum_web_main_assembly.go", "nativeAccountAdminForumWebRoutes")
	returns := 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := nativeWebAssemblyCallName(call)
		for _, forbidden := range []string{"AdminSessionTimeout", "ServeAdminSessionTimeout", "Redirect", "Get", "Post", "CheckLicense", "HasFunction", "RegisterNativeRoutes"} {
			if name == forbidden {
				t.Fatal("fallback/side effect substituted", name)
			}
		}
		if name == "NewNativeAdminForumWebContentFeatureRoutes" {
			returns++
			if len(call.Args) != 2 {
				t.Fatal("missing typed timeout")
			}
			input, ok := call.Args[1].(*ast.SelectorExpr)
			if !ok || input.Sel.Name != "Timeout" {
				t.Fatal("timeout was adapted/ignored", call.Args[1])
			}
			base, ok := input.X.(*ast.Ident)
			if !ok || base.Name != "presenters" {
				t.Fatal("not actual input timeout")
			}
		}
		return true
	})
	if returns != 1 {
		t.Fatal("feature registrar missing or duplicated", returns)
	}
}

func TestNativeAdminForumWebMainCompositionRegistersOnlyOneFeatureAwareOwner(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "native_account.go", "configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks")
	builds, registrations := 0, 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := nativeWebAssemblyCallName(call)
		if name == "nativeAccountAdminForumWebRoutes" {
			builds++
			if len(call.Args) != 5 {
				t.Fatal("wrong real dependency mapping")
			}
			pool, ok := call.Args[1].(*ast.SelectorExpr)
			if !ok || pool.Sel.Name != "Pool" {
				t.Fatal("not actual admin pool")
			}
			settings, ok := call.Args[3].(*ast.Ident)
			if !ok || settings.Name != "settings" {
				t.Fatal("different configuration owner")
			}
		}
		if name == "append" {
			for _, arg := range call.Args[1:] {
				if id, ok := arg.(*ast.Ident); ok && id.Name == "forumWebRoutes" {
					registrations++
				}
			}
		}
		return true
	})
	if builds != 1 || registrations != 1 {
		t.Fatal("missing or duplicate real WEB registrar", builds, registrations)
	}
}

func TestNativeAdminForumWebMainPreservesOldCallersWithoutInventingWEBDisplay(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "native_account.go", "configuredNativeAccountHandlerWithStorageAndGroupBuyAndWaBao")
	if len(fn.Body.List) != 1 {
		t.Fatal("old wrapper gained side effects")
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		t.Fatal("old wrapper not direct delegation")
	}
	call, ok := ret.Results[0].(*ast.CallExpr)
	if !ok || nativeWebAssemblyCallName(call) != "configuredNativeAccountHandlerWithStorageGroupBuyWaBaoAndForumWeb" || len(call.Args) != 16 {
		t.Fatal("old signature or argument mapping drift")
	}
	noDisplay, ok := call.Args[14].(*ast.Ident)
	if !ok || noDisplay.Name != "nil" || !call.Ellipsis.IsValid() {
		t.Fatal("old wrapper guessed a presenter or dropped schema variadic")
	}
}
