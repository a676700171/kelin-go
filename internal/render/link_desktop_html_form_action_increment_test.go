package render

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

type desktopHtmlFormActionIncrementPath struct {
	name string
	text legacy.Text
}
type desktopHtmlFormActionIncrementFixture struct {
	h                                                                                  *desktopHtmlHeadFormIncrementFixture
	p                                                                                  LinkDesktopHtmlFormActionSteps
	attributes                                                                         map[string]legacy.Text
	defaultButton, query                                                               legacy.Text
	client, execution, relative                                                        *desktopHtmlFormActionIncrementPath
	contextReads, requestReads, responseReads, workerReads, fieldReads                 int
	workerPresent, rewriteEnabled, cookieless, cookieRequestNull, responseNull, ignore bool
	depth, mode                                                                        int32
	modifierResponse                                                                   any
}

func desktopHtmlFormActionIncrementFixtureNew() *desktopHtmlFormActionIncrementFixture {
	h := desktopHtmlHeadFormIncrementFixtureNew()
	f := &desktopHtmlFormActionIncrementFixture{h: h, attributes: map[string]legacy.Text{}, query: legacy.TextFromString("siteid=1"), workerPresent: true, mode: 2}
	f.client = &desktopHtmlFormActionIncrementPath{name: "client", text: legacy.TextFromString("/dir/addUser.aspx")}
	f.execution = f.client
	f.relative = &desktopHtmlFormActionIncrementPath{name: "relative", text: legacy.TextFromString("../target.aspx")}
	f.p = LinkDesktopHtmlFormActionSteps{
		Host: h.p,
		AttributeItem: func(attributes any, key legacy.Text) (legacy.Text, error) {
			if attributes != "attributes" {
				panic("attributes identity")
			}
			return f.attributes[key.String()], h.step("item:" + key.String())
		},
		DefaultButtonField: func(control any) (legacy.Text, error) {
			h.control(control)
			f.fieldReads++
			return f.defaultButton, h.step("default-field")
		},
		StringIsNullOrEmpty:       func(value legacy.Text) (bool, error) { return len(value) == 0, h.step("null-or-empty") },
		IgnoreFormActionAttribute: func() (bool, error) { return f.ignore, h.step("ignore-action") },
		ContextRequest: func(context any) (any, error) {
			f.requestReads++
			err := h.step("request:" + context.(string))
			if f.cookieRequestNull && f.requestReads == 3 {
				return nil, err
			}
			return "request" + strconv.Itoa(f.requestReads), err
		},
		ContextResponse: func(context any) (any, error) {
			f.responseReads++
			err := h.step("response:" + context.(string))
			if f.responseNull {
				return nil, err
			}
			return "response" + strconv.Itoa(f.responseReads), err
		},
		ContextWorkerRequest: func(context any) (any, error) {
			f.workerReads++
			err := h.step("worker:" + context.(string))
			if !f.workerPresent {
				return nil, err
			}
			return "worker" + strconv.Itoa(f.workerReads), err
		},
		WorkerRewriteModuleEnabled: func(worker any) (bool, error) {
			if worker != "worker2" {
				panic("fresh worker identity")
			}
			return f.rewriteEnabled, h.step("rewrite-enabled")
		},
		ServerExecuteDepth: func(context any) (int32, error) { return f.depth, h.step("depth:" + context.(string)) },
		ClientFilePath: func(request any) (any, error) {
			if request != "request1" {
				panic("client request identity")
			}
			return f.client, h.step("client-path")
		},
		CurrentExecutionFilePathObject: func(request any) (any, error) {
			if request != "request2" {
				panic("execution request identity")
			}
			return f.execution, h.step("execution-path")
		},
		ReferenceEquals: func(left, right any) (bool, error) {
			if left != f.execution || right != f.client {
				panic("reference argument order")
			}
			return left == right, h.step("reference-equals")
		},
		VirtualPathString: func(path any) (legacy.Text, error) {
			p := path.(*desktopHtmlFormActionIncrementPath)
			return p.text, h.step("path-string:" + p.name)
		},
		MakeRelative: func(client, execution any) (any, error) {
			if client != f.client || execution != f.execution {
				panic("relative path owners")
			}
			return f.relative, h.step("make-relative")
		},
		StringLastIndexOfChar: func(value legacy.Text, ch uint16) (int32, error) {
			if ch != 47 {
				panic("slash char")
			}
			if err := h.step("last-slash"); err != nil {
				return 0, err
			}
			for i := len(value) - 1; i >= 0; i-- {
				if value[i] == ch {
					return int32(i), nil
				}
			}
			return -1, nil
		},
		StringSubstring: func(value legacy.Text, start int32) (legacy.Text, error) {
			if err := h.step("substring:" + strconv.Itoa(int(start))); err != nil {
				return nil, err
			}
			if start < 0 || int(start) > len(value) {
				return nil, h.failure
			}
			return desktopHtmlHeadFormIncrementClone(value[start:]), nil
		},
		CookieMode: func() (int32, error) { return f.mode, h.step("cookie-mode") },
		UseCookieless: func(context any, redirect bool, mode int32) (bool, error) {
			if redirect || mode != f.mode {
				panic("cookieless call arguments")
			}
			return f.cookieless, h.step("use-cookieless:" + context.(string))
		},
		ApplyAppPathModifier: func(response any, value legacy.Text) (legacy.Text, error) {
			f.modifierResponse = response
			return append(legacy.TextFromString("modified:"), value...), h.step("modifier:" + response.(string))
		},
		ClientQueryString: func(page any) (legacy.Text, error) {
			if err := h.step("client-query"); err != nil {
				return nil, err
			}
			if page == nil {
				return nil, h.failure
			}
			return f.query, nil
		},
		StringConcat3: func(a, b, c legacy.Text) (legacy.Text, error) {
			if b.String() != "?" {
				panic("query separator")
			}
			value := append(desktopHtmlHeadFormIncrementClone(a), b...)
			value = append(value, c...)
			return value, h.step("concat3")
		},
	}
	f.p.Host.Context = func(control any) (any, error) {
		h.control(control)
		f.contextReads++
		return "context" + strconv.Itoa(f.contextReads), h.step("context:" + strconv.Itoa(f.contextReads))
	}
	return f
}
func desktopHtmlFormActionIncrementRun(t *testing.T, f *desktopHtmlFormActionIncrementFixture) legacy.Text {
	t.Helper()
	text, err := GetLinkDesktopHtmlFormActionAttribute(f.p)
	desktopHtmlHeadFormIncrementMust(t, err)
	return text
}

func TestLinkDesktopHtmlFormActionIncrementDefaultFallbackOrder(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "addUser.aspx?siteid=1" {
		t.Fatal(value)
	}
	desktopHtmlHeadFormIncrementTrace(t, f.h, []string{"attributes", "item:action", "null-or-empty", "context:1", "request:context1", "client-path", "context:2", "request:context2", "execution-path", "context:3", "worker:context3", "context:4", "worker:context4", "rewrite-enabled", "reference-equals", "path-string:client", "last-slash", "substring:5", "context:5", "cookie-mode", "use-cookieless:context5", "page:1", "client-query", "null-or-empty", "concat3"})
}
func TestLinkDesktopHtmlFormActionIncrementExplicitActionShortCircuit(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.attributes["action"] = legacy.TextFromString("/explicit?x=2")
	f.p.Host.Context = nil
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "/explicit?x=2" {
		t.Fatal(value)
	}
	desktopHtmlHeadFormIncrementTrace(t, f.h, []string{"attributes", "item:action", "null-or-empty", "ignore-action"})
}
func TestLinkDesktopHtmlFormActionIncrementExplicitUTF16Preserved(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	raw := legacy.Text{0xd800, 0, 0xdc00}
	f.attributes["action"] = raw
	value := desktopHtmlFormActionIncrementRun(t, f)
	if !reflect.DeepEqual(value, raw) {
		t.Fatal(value)
	}
}
func TestLinkDesktopHtmlFormActionIncrementIgnoreGateUsesCachedAction(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.attributes["action"] = legacy.TextFromString("before")
	f.p.IgnoreFormActionAttribute = func() (bool, error) {
		f.attributes["action"] = legacy.TextFromString("after")
		return false, f.h.step("ignore-action")
	}
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "before" {
		t.Fatal(value)
	}
}
func TestLinkDesktopHtmlFormActionIncrementIgnoredActionUsesFallback(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.attributes["action"] = legacy.TextFromString("ignored")
	f.ignore = true
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "addUser.aspx?siteid=1" {
		t.Fatal(value)
	}
}
func TestLinkDesktopHtmlFormActionIncrementEmptyActionSkipsIgnoreSetting(t *testing.T) {
	for _, action := range []legacy.Text{nil, {}} {
		f := desktopHtmlFormActionIncrementFixtureNew()
		f.attributes["action"] = action
		f.p.IgnoreFormActionAttribute = nil
		_ = desktopHtmlFormActionIncrementRun(t, f)
		if desktopHtmlHeadFormIncrementHas(f.h, "ignore-action") {
			t.Fatal(f.h.trace)
		}
	}
}
func TestLinkDesktopHtmlFormActionIncrementWorkerNullSkipsSecondWorker(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.workerPresent = false
	f.p.WorkerRewriteModuleEnabled = nil
	f.p.ServerExecuteDepth = nil
	_ = desktopHtmlFormActionIncrementRun(t, f)
	if f.workerReads != 1 || f.contextReads != 4 {
		t.Fatal(f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementRewriteDepthZeroSkipsReference(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.rewriteEnabled = true
	f.execution = &desktopHtmlFormActionIncrementPath{name: "execution", text: legacy.TextFromString("/other/a.aspx")}
	f.p.ReferenceEquals = nil
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "addUser.aspx?siteid=1" || f.contextReads != 6 {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementRewriteDepthNonzeroUsesReference(t *testing.T) {
	for _, depth := range []int32{1, -1} {
		f := desktopHtmlFormActionIncrementFixtureNew()
		f.rewriteEnabled = true
		f.depth = depth
		f.execution = &desktopHtmlFormActionIncrementPath{name: "execution", text: legacy.TextFromString("/other/a.aspx")}
		value := desktopHtmlFormActionIncrementRun(t, f)
		if value.String() != "../target.aspx?siteid=1" || !desktopHtmlHeadFormIncrementHas(f.h, "reference-equals") {
			t.Fatal(value, f.h.trace)
		}
	}
}
func TestLinkDesktopHtmlFormActionIncrementEqualTextDoesNotMeanSamePathObject(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.execution = &desktopHtmlFormActionIncrementPath{name: "execution", text: desktopHtmlHeadFormIncrementClone(f.client.text)}
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "../target.aspx?siteid=1" || desktopHtmlHeadFormIncrementHas(f.h, "last-slash") {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementRelativeResultObjectIsUsed(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.execution = &desktopHtmlFormActionIncrementPath{name: "execution", text: legacy.TextFromString("not-result")}
	f.relative.text = legacy.TextFromString("relative-result")
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "relative-result?siteid=1" || !desktopHtmlHeadFormIncrementHas(f.h, "path-string:relative") {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementNoSlashSkipsSubstring(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.client.text = legacy.TextFromString("addUser.aspx")
	f.p.StringSubstring = nil
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "addUser.aspx?siteid=1" {
		t.Fatal(value)
	}
}
func TestLinkDesktopHtmlFormActionIncrementTrailingSlashKeepsEmptyBasename(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.client.text = legacy.TextFromString("/dir/")
	f.query = nil
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value == nil || len(value) != 0 {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementUTF16SubstringIndex(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.client.text = legacy.Text{0xd800, 47, 0xdc00, 0}
	f.query = nil
	value := desktopHtmlFormActionIncrementRun(t, f)
	if !reflect.DeepEqual(value, legacy.Text{0xdc00, 0}) || !desktopHtmlHeadFormIncrementHas(f.h, "substring:2") {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementCookielessFreshResponseChain(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.cookieless = true
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "modified:addUser.aspx?siteid=1" || f.contextReads != 8 || f.requestReads != 3 || f.responseReads != 2 || f.modifierResponse != "response2" {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementCookielessMissingRequestSkipsResponse(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.cookieless = true
	f.cookieRequestNull = true
	f.p.ContextResponse = nil
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "addUser.aspx?siteid=1" || f.requestReads != 3 || f.responseReads != 0 {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementCookielessMissingResponseSkipsModifier(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.cookieless = true
	f.responseNull = true
	f.p.ApplyAppPathModifier = nil
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "addUser.aspx?siteid=1" || f.responseReads != 1 {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementCookieModeAfterContext(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.p.CookieMode = func() (int32, error) {
		if f.contextReads != 5 {
			t.Fatal(f.h.trace)
		}
		return 99, f.h.step("cookie-mode")
	}
	f.p.UseCookieless = func(context any, redirect bool, mode int32) (bool, error) {
		if context != "context5" || redirect || mode != 99 {
			t.Fatal(context, redirect, mode)
		}
		return false, f.h.step("use-cookieless:context5")
	}
	_ = desktopHtmlFormActionIncrementRun(t, f)
}
func TestLinkDesktopHtmlFormActionIncrementQueryNullEmptyDoNotConcat(t *testing.T) {
	for _, q := range []legacy.Text{nil, {}} {
		f := desktopHtmlFormActionIncrementFixtureNew()
		f.query = q
		f.p.StringConcat3 = nil
		value := desktopHtmlFormActionIncrementRun(t, f)
		if value.String() != "addUser.aspx" {
			t.Fatal(value)
		}
	}
}
func TestLinkDesktopHtmlFormActionIncrementQueryIsRawAndConcatIsThreeArgument(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.query = legacy.TextFromString("?raw=a&b")
	value := desktopHtmlFormActionIncrementRun(t, f)
	if value.String() != "addUser.aspx??raw=a&b" {
		t.Fatal(value)
	}
}
func TestLinkDesktopHtmlFormActionIncrementNullPageDoesNotSkipQuery(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.h.pageNull = true
	_, err := GetLinkDesktopHtmlFormActionAttribute(f.p)
	if !errors.Is(err, f.h.failure) || f.h.trace[len(f.h.trace)-1] != "client-query" {
		t.Fatal(err, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementPropertyDefaults(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	action, err := GetLinkDesktopHtmlFormActionProperty(f.p)
	desktopHtmlHeadFormIncrementMust(t, err)
	method, err := GetLinkDesktopHtmlFormMethod(f.p)
	desktopHtmlHeadFormIncrementMust(t, err)
	if action == nil || len(action) != 0 || method.String() != "post" {
		t.Fatal(action, method)
	}
}
func TestLinkDesktopHtmlFormActionIncrementMethodEmptyNotPost(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.attributes["method"] = legacy.Text{}
	value, err := GetLinkDesktopHtmlFormMethod(f.p)
	desktopHtmlHeadFormIncrementMust(t, err)
	if value == nil || len(value) != 0 {
		t.Fatal(value)
	}
}
func TestLinkDesktopHtmlFormActionIncrementNameCallsVirtualUniqueID(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	value, err := GetLinkDesktopHtmlFormName(f.p)
	desktopHtmlHeadFormIncrementMust(t, err)
	if value.String() != "uid1" {
		t.Fatal(value)
	}
	desktopHtmlHeadFormIncrementTrace(t, f.h, []string{"unique:1"})
}
func TestLinkDesktopHtmlFormActionIncrementDefaultButtonNullReadsOnce(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	value, err := GetLinkDesktopHtmlFormDefaultButton(f.p)
	desktopHtmlHeadFormIncrementMust(t, err)
	if value == nil || len(value) != 0 || f.fieldReads != 1 {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementDefaultButtonFinalReadIsFresh(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.p.DefaultButtonField = func(control any) (legacy.Text, error) {
		f.fieldReads++
		if f.fieldReads == 1 {
			return legacy.Text{}, f.h.step("default-field")
		}
		return nil, f.h.step("default-field")
	}
	value, err := GetLinkDesktopHtmlFormDefaultButton(f.p)
	desktopHtmlHeadFormIncrementMust(t, err)
	if value != nil || f.fieldReads != 2 {
		t.Fatal(value, f.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementMissingPathStringDoesNotSkipRelativeStep(t *testing.T) {
	f := desktopHtmlFormActionIncrementFixtureNew()
	f.execution = &desktopHtmlFormActionIncrementPath{name: "execution"}
	f.p.VirtualPathString = nil
	_, err := GetLinkDesktopHtmlFormActionAttribute(f.p)
	if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !desktopHtmlHeadFormIncrementHas(f.h, "make-relative") {
		t.Fatal(err, f.h.trace)
	}
}

func desktopHtmlFormActionIncrementPrefixes(t *testing.T, makeFixture func() *desktopHtmlFormActionIncrementFixture) {
	t.Helper()
	base := makeFixture()
	_ = desktopHtmlFormActionIncrementRun(t, base)
	for i := range base.h.trace {
		t.Run(strconv.Itoa(i)+"-"+base.h.trace[i], func(t *testing.T) {
			f := makeFixture()
			f.h.failOrdinal = i
			_, err := GetLinkDesktopHtmlFormActionAttribute(f.p)
			if !errors.Is(err, f.h.failure) {
				t.Fatal(err)
			}
			desktopHtmlHeadFormIncrementTrace(t, f.h, base.h.trace[:i+1])
		})
	}
}
func TestLinkDesktopHtmlFormActionIncrementEveryFallbackFailurePrefix(t *testing.T) {
	desktopHtmlFormActionIncrementPrefixes(t, desktopHtmlFormActionIncrementFixtureNew)
}
func TestLinkDesktopHtmlFormActionIncrementEveryRewriteCookieFailurePrefix(t *testing.T) {
	desktopHtmlFormActionIncrementPrefixes(t, func() *desktopHtmlFormActionIncrementFixture {
		f := desktopHtmlFormActionIncrementFixtureNew()
		f.rewriteEnabled = true
		f.cookieless = true
		return f
	})
}
func TestLinkDesktopHtmlFormActionIncrementEveryRelativeFailurePrefix(t *testing.T) {
	desktopHtmlFormActionIncrementPrefixes(t, func() *desktopHtmlFormActionIncrementFixture {
		f := desktopHtmlFormActionIncrementFixtureNew()
		f.execution = &desktopHtmlFormActionIncrementPath{name: "execution"}
		f.workerPresent = false
		return f
	})
}
func TestLinkDesktopHtmlFormActionIncrementEveryExplicitFailurePrefix(t *testing.T) {
	desktopHtmlFormActionIncrementPrefixes(t, func() *desktopHtmlFormActionIncrementFixture {
		f := desktopHtmlFormActionIncrementFixtureNew()
		f.attributes["action"] = legacy.TextFromString("explicit")
		return f
	})
}
func TestLinkDesktopHtmlFormActionIncrementAttributesUseActualGettersAndActionChain(t *testing.T) {
	f := desktopHtmlFormAttrsIncrementFixtureNew()
	action := desktopHtmlFormActionIncrementFixtureNew()
	action.p.Host.Attributes = f.p.Host.Attributes
	action.p.AttributeItem = f.p.AttributeItem
	action.p.Host.UniqueID = f.p.Host.UniqueID
	action.p.Host.Page = f.p.Host.Page
	f.p.GetActionAttribute = func(control any) (legacy.Text, error) { return GetLinkDesktopHtmlFormActionAttribute(action.p) }
	f.p.Text = func(control any, property string) (legacy.Text, error) {
		switch property {
		case "Method":
			return GetLinkDesktopHtmlFormMethod(action.p)
		case "Name":
			return GetLinkDesktopHtmlFormName(action.p)
		case "DefaultButton":
			return GetLinkDesktopHtmlFormDefaultButton(action.p)
		default:
			return nil, errors.New("unmapped property")
		}
	}
	desktopHtmlFormAttrsIncrementRun(t, f)
	if desktopHtmlFormAttrsIncrementLookupWrite(f, "name").value.String() != "uid1" || desktopHtmlFormAttrsIncrementLookupWrite(f, "method").value.String() != "post" || desktopHtmlFormAttrsIncrementLookupWrite(f, "action").value.String() != "addUser.aspx?siteid=1" || f.h.pageReads != 2 {
		t.Fatal(f.writes, f.h.trace, action.h.trace)
	}
}
func TestLinkDesktopHtmlFormActionIncrementMissingCallbacksStayPending(t *testing.T) {
	cases := []struct {
		name      string
		configure func(*desktopHtmlFormActionIncrementFixture)
	}{
		{"attributes", func(f *desktopHtmlFormActionIncrementFixture) { f.p.Host.Attributes = nil }},
		{"ignore", func(f *desktopHtmlFormActionIncrementFixture) {
			f.attributes["action"] = legacy.TextFromString("explicit")
			f.p.IgnoreFormActionAttribute = nil
		}},
		{"context", func(f *desktopHtmlFormActionIncrementFixture) { f.p.Host.Context = nil }},
		{"relative", func(f *desktopHtmlFormActionIncrementFixture) {
			f.execution = &desktopHtmlFormActionIncrementPath{name: "execution"}
			f.p.MakeRelative = nil
		}},
		{"cookie", func(f *desktopHtmlFormActionIncrementFixture) { f.p.CookieMode = nil }},
		{"modifier", func(f *desktopHtmlFormActionIncrementFixture) { f.cookieless = true; f.p.ApplyAppPathModifier = nil }},
		{"query", func(f *desktopHtmlFormActionIncrementFixture) { f.p.ClientQueryString = nil }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := desktopHtmlFormActionIncrementFixtureNew()
			c.configure(f)
			_, err := GetLinkDesktopHtmlFormActionAttribute(f.p)
			if !errors.Is(err, ErrLinkDesktopAddUserRenderPending) {
				t.Fatal(err)
			}
		})
	}
}
