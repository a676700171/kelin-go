package main

import (
	"go/ast"
	"go/token"
	"strconv"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

func TestNativeAdminForumWebProductionMainUsesSameSettingsAndTypedDisplay(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "main.go", "runWithModesStoragePreflight")
	selectorCalls, timeoutCalls, contentCalls, handlerCalls := 0, 0, 0, 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch nativeWebAssemblyCallName(call) {
		case "nativeAccountAdminForumWebAdminPath":
			selectorCalls++
			if len(call.Args) != 1 {
				t.Fatal("wrong original settings mapping")
			}
			owner, ok := call.Args[0].(*ast.Ident)
			if !ok || owner.Name != "settings" {
				t.Fatal("different settings owner")
			}
		case "NewNativeAdminForumWebFeatureTimeoutDisplayPresenter":
			timeoutCalls++
			if len(call.Args) != 1 {
				t.Fatal("missing original admin path")
			}
			arg, ok := call.Args[0].(*ast.Ident)
			if !ok || arg.Name != "adminPath" {
				t.Fatal("guessed timeout directory")
			}
		case "NewNativeAdminForumWebContentDisplayPresenter":
			contentCalls++
		case "configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks":
			handlerCalls++
			if len(call.Args) != 16 {
				t.Fatal("lost real renderer/display/link options")
			}
			arg, ok := call.Args[14].(*ast.Ident)
			if !ok || arg.Name != "forumWeb" {
				t.Fatal("real display pair omitted")
			}
			linkOptions, ok := call.Args[15].(*ast.Ident)
			if !ok || linkOptions.Name != "linkOptions" {
				t.Fatal("native link route options omitted")
			}
		case "configuredNativeAccountHandlerWithStorageAndGroupBuyAndWaBao":
			t.Fatal("production still selected the no-WEB wrapper")
		}
		return true
	})
	if selectorCalls != 1 || timeoutCalls != 1 || contentCalls != 1 || handlerCalls != 1 {
		t.Fatal("missing or duplicate actual production owners", selectorCalls, timeoutCalls, contentCalls, handlerCalls)
	}
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		selector, ok := literal.Type.(*ast.Ident)
		if !ok || selector.Name != "nativeAccountAdminForumWebPresenters" {
			return true
		}
		if len(literal.Elts) != 2 {
			t.Fatal("incomplete/extra display pair")
		}
		for _, elem := range literal.Elts {
			field, ok := elem.(*ast.KeyValueExpr)
			if !ok {
				t.Fatal("unnamed display owner")
			}
			key := field.Key.(*ast.Ident).Name
			if key == "Timeout" {
				arg, ok := field.Value.(*ast.Ident)
				if !ok || arg.Name != "timeoutDisplay" {
					t.Fatal("Type-ignoring timeout substituted")
				}
			} else if key != "Content" {
				t.Fatal("foreign display owner", key)
			}
		}
		return true
	})
}

func TestNativeAdminForumWebProductionMainUsesRegisteredWAPDestination(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "main.go", "runWithModesStoragePreflight")
	seen := 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		typ, ok := literal.Type.(*ast.SelectorExpr)
		if !ok || typ.Sel.Name != "NativeAdminForumWebContentDisplayRoutes" {
			return true
		}
		seen++
		if len(literal.Elts) != 4 {
			t.Fatal("original destinations missing")
		}
		values := map[string]string{}
		for _, elem := range literal.Elts {
			field := elem.(*ast.KeyValueExpr)
			key := field.Key.(*ast.Ident).Name
			switch arg := field.Value.(type) {
			case *ast.BasicLit:
				value, err := strconv.Unquote(arg.Value)
				if err != nil {
					t.Fatal(err)
				}
				values[key] = value
			case *ast.SelectorExpr:
				values[key] = arg.X.(*ast.Ident).Name + "." + arg.Sel.Name
			default:
				t.Fatal("unverified destination mapping")
			}
		}
		if values["GlobalReplies"] != "httpapp.NativeAdminGlobalForumRepliesPath" ||
			values["ScopedReplies"] != "httpapp.NativeAdminScopedForumRepliesPath" ||
			values["Preview"] != "/bbs/viewUser.html" || values["WAP"] != frontend.BookViewPath {
			t.Fatal("original control points at a missing/disabled route", values)
		}
		if httpapp.NativeAdminGlobalForumRepliesPath != "/bbs/admin_guestlist.html" ||
			httpapp.NativeAdminScopedForumRepliesPath != "/bbs/guestlist.html" {
			t.Fatal("original replies route identity changed")
		}
		return true
	})
	if seen != 1 {
		t.Fatal("missing/duplicate route mapping", seen)
	}
}

func TestNativeAdminForumWebProductionMainDoesNotShadowHandlerError(t *testing.T) {
	fn := nativeWebAssemblyTestFunction(t, "main.go", "runWithModesStoragePreflight")
	assignments := 0
	ast.Inspect(fn.Body, func(node ast.Node) bool {
		assignment, ok := node.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for _, rhs := range assignment.Rhs {
			call, ok := rhs.(*ast.CallExpr)
			if !ok {
				continue
			}
			name := nativeWebAssemblyCallName(call)
			if name == "nativeAccountAdminForumWebAdminPath" || name == "NewNativeAdminForumWebFeatureTimeoutDisplayPresenter" {
				for _, lhs := range assignment.Lhs {
					if id, ok := lhs.(*ast.Ident); ok && id.Name == "err" {
						t.Fatal("shadowed outer handler error")
					}
				}
			}
			if name == "configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks" {
				assignments++
				if assignment.Tok != token.ASSIGN || len(assignment.Lhs) != 2 ||
					assignment.Lhs[0].(*ast.Ident).Name != "handler" || assignment.Lhs[1].(*ast.Ident).Name != "err" {
					t.Fatal("startup failure cannot reach outer error check")
				}
			}
		}
		return true
	})
	if assignments != 1 {
		t.Fatal("missing real handler assignment", assignments)
	}
}
