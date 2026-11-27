package main

import (
	"context"
	"errors"
	"go/ast"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/repository"
)

func TestNativeAdminForumWebDeleteMainRejectsMissingActualOwnerBeforeIO(t *testing.T) {
	if out, err := nativeAccountAdminForumWebDeleteDependenciesFromOwner(context.Background(), repository.NativeAdminDirectPool{}, "complete user DDL", nil, nil, auth.WAPCultureSteps{}); out != nil || !errors.Is(err, auth.ErrNativeAdminForumWebDelete) {
		t.Fatal(out, err)
	}
	if out, err := nativeAccountAdminForumWebDeleteAdapter(repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{}, nil); out != nil || !errors.Is(err, auth.ErrNativeAdminForumWebDelete) {
		t.Fatal(out, err)
	}
	dependencies := &nativeAccountAdminForumWebDeleteDependencies{ReviewUserDDL: "different complete user DDL"}
	if out, err := nativeAccountAdminForumWebDeleteAdapter(repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{UserDDL: "review complete DDL"}, dependencies); out != nil || !errors.Is(err, auth.ErrNativeAdminForumWebDelete) {
		t.Fatal(out, err)
	}
}

func TestNativeAdminForumWebDeleteMainUsesConcreteRootSchemaAndAdapter(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "native_admin_forum_web_delete.go", "nativeAccountAdminForumWebDeleteDependenciesFromOwner")
	calls := []string{}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := nativeWebAssemblyCallName(call)
		calls = append(calls, name)
		if name == "NewNativeAdminForumDeleteFileOwner" {
			want := []string{"siteRoot", "settings", "matching"}
			if len(call.Args) != len(want) {
				t.Fatal(call.Args)
			}
			for i, arg := range call.Args {
				id, ok := arg.(*ast.Ident)
				if !ok || id.Name != want[i] {
					t.Fatal("not real physical/config/culture owner", arg)
				}
			}
		}
		if name == "CaptureNativeAdminForumDeleteSchema" {
			if len(call.Args) != 3 {
				t.Fatal(call.Args)
			}
			id, ok := call.Args[1].(*ast.Ident)
			if !ok || id.Name != "pool" {
				t.Fatal("different schema pool")
			}
		}
		return true
	})
	if !reflect.DeepEqual(calls, []string{"NewNativeAdminForumDeleteFileOwner", "CaptureNativeAdminForumDeleteSchema"}) {
		t.Fatal("fake callback/root/default schema composition", calls)
	}
	fn = nativeWebAssemblyTestFunction(t, "native_admin_forum_web_delete.go", "nativeAccountAdminForumWebDeleteAdapter")
	calls = nil
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			calls = append(calls, nativeWebAssemblyCallName(call))
		}
		return true
	})
	if !reflect.DeepEqual(calls, []string{"NewNativeAdminForumWebDeleteFileOwner", "NewNativeAdminForumWebDeleteRepository", "NewNativeAdminForumWebDeleteAdapter"}) {
		t.Fatal("nonconcrete deletion writer", calls)
	}
}

func TestNativeAdminForumWebDeleteMainProductionSuppliesDependenciesWithoutChangingFiveArgumentABI(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "native_account.go", "configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks")
	captures, builds, assignments := 0, 0, 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpr); ok {
			switch nativeWebAssemblyCallName(call) {
			case "nativeAccountAdminForumWebDeleteDependenciesFromOwner":
				captures++
				if len(call.Args) != 6 {
					t.Fatal("missing real delete dependency", call.Args)
				}
				for index, name := range map[int]string{3: "siteRoot", 4: "settings", 5: "matching"} {
					id, ok := call.Args[index].(*ast.Ident)
					if !ok || id.Name != name {
						t.Fatal("wrong delete owner", index, name, call.Args[index])
					}
				}
			case "nativeAccountAdminForumWebRoutes":
				builds++
				if len(call.Args) != 5 {
					t.Fatal("WEB ABI changed")
				}
				id, ok := call.Args[4].(*ast.Ident)
				if !ok || id.Name != "webPresenters" {
					t.Fatal("real dependency not passed")
				}
			}
		}
		if assignment, ok := node.(*ast.AssignStmt); ok {
			for i, left := range assignment.Lhs {
				selection, ok := left.(*ast.SelectorExpr)
				if !ok || selection.Sel.Name != "Delete" {
					continue
				}
				base, ok := selection.X.(*ast.Ident)
				if !ok || base.Name != "webPresenters" {
					continue
				}
				if i >= len(assignment.Rhs) {
					t.Fatal("missing dependency rhs")
				}
				id, ok := assignment.Rhs[i].(*ast.Ident)
				if !ok || id.Name != "deleteDependencies" {
					t.Fatal("guessed deletion input")
				}
				assignments++
			}
		}
		return true
	})
	if captures != 1 || builds != 1 || assignments != 1 {
		t.Fatal("uncomposed/duplicate WEB deletion main", captures, builds, assignments)
	}
}
