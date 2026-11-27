package httpapp

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This fixture models callback observations only. Its allocation, parser,
// delegates and Unit callbacks are synthetic, not original CLR providers.
// These tests qualify runner order/guards, not Page/HTTP/render/save behavior.
type linkDesktopOrderedRunnerNewSynthetic struct {
	t         *testing.T
	h         *linkDesktopAddUserOrderedConstruction
	owner     *linkDesktopControlRuntimeOwner
	labels    map[*linkDesktopControlRuntime]string
	counts    map[string]int
	arguments map[string][]any
	events    []string
	delegates []*linkDesktopAddUserOrderedDelegate
	removed   map[*linkDesktopControlRuntime]*linkDesktopAddUserOrderedDelegate
	widths    map[string]float64
}

func linkDesktopOrderedRunnerNewSyntheticMake(t *testing.T) *linkDesktopOrderedRunnerNewSynthetic {
	t.Helper()
	tree := &linkDesktopControlTreeOwner{Nodes: make(map[*linkDesktopControlTree]*linkDesktopControlTreeLoading)}
	life := &linkDesktopControlLifecycleOwner{TreeOwner: tree, Nodes: make(map[*linkDesktopControlTreeLoading]*linkDesktopControlLifecycle)}
	f := &linkDesktopOrderedRunnerNewSynthetic{
		t: t, owner: &linkDesktopControlRuntimeOwner{Lifecycle: life, Nodes: make(map[*linkDesktopControlTreeLoading]*linkDesktopControlRuntime)},
		labels: make(map[*linkDesktopControlRuntime]string), counts: make(map[string]int), arguments: make(map[string][]any),
		removed: make(map[*linkDesktopControlRuntime]*linkDesktopAddUserOrderedDelegate), widths: make(map[string]float64),
	}
	page := f.allocate("Page")
	f.labels[page] = "Page"
	state := &auth.LinkDesktopAddUserPageState{BasePageState: &auth.BasePageState{}}
	steps := linkDesktopAddUserOrderedConstructionSteps{
		Construct: func(class string, arguments []any) (linkDesktopAddUserOrderedConstructed, error) {
			name := class[strings.LastIndex(class, ".")+1:]
			r := f.allocate(name)
			f.arguments[f.labels[r]] = arguments
			f.record("new:" + f.labels[r])
			return linkDesktopAddUserOrderedConstructed{Class: class, Runtime: r}, nil
		},
		AssignField: func(actual *auth.LinkDesktopAddUserPageState, name string, r *linkDesktopControlRuntime) error {
			if actual != state {
				t.Fatal("synthetic field callback received another Page")
			}
			f.record("field:" + name + ":" + f.labels[r])
			return nil
		},
		ApplyStyleSheetSkin: func(r, p *linkDesktopControlRuntime) error {
			if p != page || r.Life.Loading.Parent != nil || r.Life.Loading.RawID != nil {
				t.Fatal("skin callback did not precede ID and Add on the same Page")
			}
			f.record("skin:" + f.labels[r])
			return nil
		},
		SetID: func(r *linkDesktopControlRuntime, value legacy.Text) error {
			f.record("id:" + f.labels[r] + ":" + value.String())
			r.Life.Loading.RawID = value
			return nil
		},
		SetTextProperty: func(r *linkDesktopControlRuntime, method string, value legacy.Text) error {
			f.record("text:" + f.labels[r] + ":" + method + ":" + value.String())
			return nil
		},
		SetAttribute: func(r *linkDesktopControlRuntime, name, value legacy.Text) error {
			f.record("attr:" + f.labels[r] + ":" + name.String() + ":" + value.String())
			return nil
		},
		NewUnitDouble: func(value float64, typ int32) (auth.LinkDesktopFreeTextBoxToolbarUnit, error) {
			f.record(fmt.Sprintf("unit:%g:%d", value, typ))
			return auth.LinkDesktopFreeTextBoxToolbarUnit{Type: typ, Value: value}, nil
		},
		SetWidth: func(r *linkDesktopControlRuntime, unit auth.LinkDesktopFreeTextBoxToolbarUnit) error {
			if unit.Type != 1 {
				t.Fatal("non-pixel width")
			}
			f.record(fmt.Sprintf("width:%s:%g", f.labels[r], unit.Value))
			f.widths[f.labels[r]] = unit.Value
			return nil
		},
		AddParsedSubObject: func(parent, child *linkDesktopControlRuntime) error {
			f.record("add:" + f.labels[parent] + ":" + f.labels[child])
			p, c := parent.Life.Loading.Node, child.Life.Loading
			if c.Parent != nil {
				t.Fatal("synthetic parser observed repeat attachment")
			}
			if p.Children == nil {
				p.Children = &linkDesktopControlTreeCollection{}
			}
			p.Children.Items = append(p.Children.Items, c.Node)
			c.Parent = parent.Life.Loading
			return nil
		},
		ResourceLiteralClass: "System.Web.UI.ResourceBasedLiteralControl",
		ResourceLiteral: func(p *linkDesktopControlRuntime, offset, size int32, ascii bool) (linkDesktopAddUserOrderedConstructed, error) {
			if p != page || offset != 0 || size != 1116 || ascii {
				t.Fatal("wrong compiled resource call operands")
			}
			r := f.allocate("ResourceBasedLiteralControl")
			f.record("resource:ResourceBasedLiteralControl1:0:1116:false")
			return linkDesktopAddUserOrderedConstructed{Class: "System.Web.UI.ResourceBasedLiteralControl", Runtime: r}, nil
		},
		NewDelegate: func(class string, target *linkDesktopControlRuntime, method string) (*linkDesktopAddUserOrderedDelegate, error) {
			if target != page {
				t.Fatal("delegate received foreign target")
			}
			f.record("delegate:" + class + ":" + method)
			d := &linkDesktopAddUserOrderedDelegate{Class: class, Target: target, Method: method, Value: new(int)}
			f.delegates = append(f.delegates, d)
			return d, nil
		},
		RemoveClick: func(r *linkDesktopControlRuntime, d *linkDesktopAddUserOrderedDelegate) error {
			f.record("remove:" + f.labels[r])
			f.removed[r] = d
			return nil
		},
		AddClick: func(r *linkDesktopControlRuntime, d *linkDesktopAddUserOrderedDelegate) error {
			remove := f.removed[r]
			if remove == nil || remove == d || remove.Value == d.Value || remove.Class != d.Class || remove.Target != d.Target || remove.Method != d.Method {
				t.Fatal("remove/add must use distinct delegate objects with the same invocation identity")
			}
			f.record("click:" + f.labels[r])
			return nil
		},
		SetRenderMethodDelegate: func(r *linkDesktopControlRuntime, d *linkDesktopAddUserOrderedDelegate) error {
			if r != f.h.Fields["form1"] || r.Life.Loading.Parent != nil || r.Life.Loading.Node.Children == nil || len(r.Life.Loading.Node.Children.Items) != 6 || d.Method != "ASP.link_adduser_aspx::__Renderform1" {
				t.Fatal("render delegate must be set after the six children and before Form Add")
			}
			f.record("render:" + f.labels[r])
			return nil
		},
		InitializeCulture: func(p *linkDesktopControlRuntime) error {
			if p != page {
				t.Fatal("culture received another Page")
			}
			f.record("culture")
			return nil
		},
	}
	var err error
	f.h, err = newLinkDesktopAddUserOrderedConstruction(state, page, steps)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *linkDesktopOrderedRunnerNewSynthetic) record(event string) {
	f.events = append(f.events, event)
}

func (f *linkDesktopOrderedRunnerNewSynthetic) allocate(name string) *linkDesktopControlRuntime {
	f.counts[name]++
	node := &linkDesktopControlTree{Control: &linkDesktopControlState{}}
	loading := &linkDesktopControlTreeLoading{Owner: f.owner.Lifecycle.TreeOwner, Node: node}
	life := &linkDesktopControlLifecycle{Owner: f.owner.Lifecycle, Loading: loading}
	runtime := &linkDesktopControlRuntime{Owner: f.owner, Life: life}
	f.owner.Lifecycle.TreeOwner.Nodes[node] = loading
	f.owner.Lifecycle.Nodes[loading] = life
	f.owner.Nodes[loading] = runtime
	f.labels[runtime] = fmt.Sprintf("%s%d", name, f.counts[name])
	return runtime
}

func TestLinkDesktopOrderedRunnerNewCompiledStatementOrder(t *testing.T) {
	f := linkDesktopOrderedRunnerNewSyntheticMake(t)
	if err := f.h.buildTree(f.h.Page); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"culture", "new:LiteralControl1", "add:Page:LiteralControl1",
		"new:HtmlHead1", "new:HtmlTitle1", "new:LiteralControl2", "add:HtmlTitle1:LiteralControl2", "add:HtmlHead1:HtmlTitle1",
		"new:HtmlLink1", "text:HtmlLink1:HtmlLink.set_Href:../css/bbs_default.css", "attr:HtmlLink1:type:text/css", "attr:HtmlLink1:rel:stylesheet", "add:HtmlHead1:HtmlLink1",
		"resource:ResourceBasedLiteralControl1:0:1116:false", "add:HtmlHead1:ResourceBasedLiteralControl1", "add:Page:HtmlHead1",
		"new:LiteralControl3", "add:Page:LiteralControl3", "new:HtmlForm1", "field:form1:HtmlForm1", "id:HtmlForm1:form1",
		"new:TextBox1", "field:tb_title:TextBox1", "skin:TextBox1", "id:TextBox1:tb_title", "unit:185:1", "width:TextBox1:185", "add:HtmlForm1:TextBox1",
		"new:TextBox2", "field:tb_pub:TextBox2", "skin:TextBox2", "id:TextBox2:tb_pub", "unit:294:1", "width:TextBox2:294", "add:HtmlForm1:TextBox2",
		"new:DropDownList1", "field:ddl_type:DropDownList1", "skin:DropDownList1", "id:DropDownList1:ddl_type", "add:HtmlForm1:DropDownList1",
		"new:FreeTextBox1", "field:FreeTextBox1:FreeTextBox1", "id:FreeTextBox1:FreeTextBox1",
		"text:FreeTextBox1:FreeTextBox.set_ButtonPath:../images/ftb/office2003/", "text:FreeTextBox1:FreeTextBox.set_ImageGalleryPath:link/upload",
		"new:LiteralControl4", "add:FreeTextBox1:LiteralControl4", "add:HtmlForm1:FreeTextBox1",
		"new:Button1", "field:bt_ok:Button1", "skin:Button1", "id:Button1:bt_ok", "text:Button1:Button.set_Text:\u4fdd \u5b58", "unit:70:1", "width:Button1:70",
		"text:Button1:Button.set_OnClientClick:CheckSave()", "delegate:System.EventHandler:KeLin.WebSite.link.addUser::bt_ok_Click", "remove:Button1",
		"delegate:System.EventHandler:KeLin.WebSite.link.addUser::bt_ok_Click", "click:Button1", "add:HtmlForm1:Button1",
		"new:Button2", "field:Button1:Button2", "skin:Button2", "id:Button2:Button1", "text:Button2:Button.set_Text: \u8fd4 \u56de ",
		"delegate:System.EventHandler:KeLin.WebSite.link.addUser::Button1_Click", "remove:Button2", "delegate:System.EventHandler:KeLin.WebSite.link.addUser::Button1_Click", "click:Button2", "add:HtmlForm1:Button2",
		"delegate:System.Web.UI.RenderMethod:ASP.link_adduser_aspx::__Renderform1", "render:HtmlForm1", "add:Page:HtmlForm1", "new:LiteralControl5", "add:Page:LiteralControl5",
	}
	if !reflect.DeepEqual(f.events, want) {
		t.Fatalf("runner statement sequence mismatch\ngot  %#v\nwant %#v", f.events, want)
	}
	if len(f.h.KnownRuntime) != 17 || len(f.owner.Nodes) != 17 || len(f.h.Fields) != 7 || len(f.delegates) != 5 {
		t.Fatalf("expected Page plus 16 fresh nodes, seven fields and five delegates: %d/%d/%d/%d", len(f.h.KnownRuntime), len(f.owner.Nodes), len(f.h.Fields), len(f.delegates))
	}
	if !reflect.DeepEqual(f.widths, map[string]float64{"TextBox1": 185, "TextBox2": 294, "Button1": 70}) {
		t.Fatalf("unexpected widths: %#v", f.widths)
	}
	for label, children := range map[string]int{"Page": 5, "HtmlHead1": 3, "HtmlTitle1": 1, "HtmlForm1": 6, "FreeTextBox1": 1} {
		found := false
		for r, actual := range f.labels {
			if actual == label {
				found = true
				if r.Life.Loading.Node.Children == nil || len(r.Life.Loading.Node.Children.Items) != children {
					t.Fatalf("%s children mismatch", label)
				}
			}
		}
		if !found {
			t.Fatalf("missing %s", label)
		}
	}
	for label, value := range map[string]string{
		"LiteralControl1": "\r\n<!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.0 Transitional//EN\" \"http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd\">\r\n<html xmlns=\"http://www.w3.org/1999/xhtml\">\r\n",
		"HtmlHead1":       "head", "LiteralControl2": "\u53cb\u60c5\u94fe\u63a5",
		"LiteralControl3": "\r\n<body>\r\n    ", "LiteralControl4": "\r\n                                        ", "LiteralControl5": "\r\n</body>\r\n</html>\r\n",
	} {
		args := f.arguments[label]
		if len(args) != 1 {
			t.Fatalf("%s constructor arguments: %#v", label, args)
		}
		text, ok := args[0].(legacy.Text)
		if !ok || text.String() != value {
			t.Fatalf("%s constructor text: %#v", label, args[0])
		}
	}
}

func TestLinkDesktopOrderedRunnerNewFreshIdentityGuards(t *testing.T) {
	for _, name := range []string{"typed-null", "repeat", "foreign-owner", "early-parent", "early-ID", "early-Page", "wrong-class", "reused-control", "missing-registry"} {
		t.Run(name, func(t *testing.T) {
			f := linkDesktopOrderedRunnerNewSyntheticMake(t)
			r := f.allocate("Probe")
			value := linkDesktopAddUserOrderedConstructed{Class: "Probe", Runtime: r}
			switch name {
			case "typed-null":
				var typedNull *linkDesktopPageDispatch
				r.Life.PageField = typedNull
			case "repeat":
				if _, err := f.h.fresh(value, "Probe"); err != nil {
					t.Fatal(err)
				}
			case "foreign-owner":
				r.Owner = &linkDesktopControlRuntimeOwner{}
			case "early-parent":
				r.Life.Loading.Parent = f.h.Page.Life.Loading
			case "early-ID":
				r.Life.Loading.RawID = legacy.Text{}
			case "early-Page":
				r.Life.PageField = f.h.Page
			case "wrong-class":
				value.Class = "Other"
			case "reused-control":
				r.Life.Loading.Node.Control = f.h.Page.Life.Loading.Node.Control
			case "missing-registry":
				delete(f.owner.Nodes, r.Life.Loading)
			}
			got, err := f.h.fresh(value, "Probe")
			if name == "typed-null" {
				if err != nil || got != r {
					t.Fatalf("CLR typed-null should remain fresh: %v", err)
				}
			} else if err == nil || got != nil {
				t.Fatalf("fresh guard accepted %s", name)
			}
		})
	}
}

func TestLinkDesktopOrderedRunnerNewStaticAndFrameworkOrder(t *testing.T) {
	f := linkDesktopOrderedRunnerNewSyntheticMake(t)
	resource, dependencies := new(int), new(int)
	laterDependencies := new(int)
	initialized := false
	p := &f.h.Steps
	p.Initialized = func() (bool, error) { f.record("static:initialized:read"); return initialized, nil }
	p.SetInitialized = func(value bool) error { f.record("static:initialized:write"); initialized = value; return nil }
	p.ReadStringResource = func(page *linkDesktopControlRuntime) (any, error) {
		if page != f.h.Page {
			t.Fatal("resource factory foreign Page")
		}
		f.record("resource:read-original")
		return resource, nil
	}
	p.SetStringResource = func(value any) error {
		if value != resource {
			t.Fatal("resource store identity mismatch")
		}
		f.record("static:resource:write")
		return nil
	}
	p.GetWrappedFileDependencies = func(page *linkDesktopControlRuntime, paths []legacy.Text) (any, error) {
		if page != f.h.Page || len(paths) != 1 || paths[0].String() != "~/link/addUser.aspx" {
			t.Fatal("wrapped dependency arguments")
		}
		f.record("dependencies:get-original")
		return dependencies, nil
	}
	p.SetFileDependencies = func(value any) error {
		if value != dependencies {
			t.Fatal("dependency store identity mismatch")
		}
		f.record("static:dependencies:write")
		return nil
	}
	if err := f.h.constructorTail(); err != nil {
		t.Fatal(err)
	}
	want := []string{"text:Page:TemplateControl.set_AppRelativeVirtualPath:~/link/addUser.aspx", "static:initialized:read", "resource:read-original", "static:resource:write", "dependencies:get-original", "static:dependencies:write", "static:initialized:write"}
	if !reflect.DeepEqual(f.events, want) || !initialized {
		t.Fatalf("constructor static sequence: %#v", f.events)
	}
	f.events = nil
	if err := f.h.constructorTail(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.events, want[:2]) {
		t.Fatalf("initialized branch did not stop after original flag read: %#v", f.events)
	}
	f.events = nil
	p.BaseFrameworkInitialize = func(page *linkDesktopControlRuntime) error {
		if page != f.h.Page {
			t.Fatal("framework foreign Page")
		}
		f.record("framework:base")
		return nil
	}
	p.StringResource = func() (any, error) { f.record("static:resource:read"); return resource, nil }
	p.SetStringResourcePointer = func(page *linkDesktopControlRuntime, value any, maximum int32) error {
		if page != f.h.Page || value != resource || maximum != 0 {
			t.Fatal("original resource pointer arguments")
		}
		f.record("pointer")
		return nil
	}
	originalCulture := p.InitializeCulture
	p.InitializeCulture = func(page *linkDesktopControlRuntime) error {
		dependencies = laterDependencies
		return originalCulture(page)
	}
	p.FileDependencies = func() (any, error) { f.record("static:dependencies:read-late"); return dependencies, nil }
	p.AddWrappedFileDependencies = func(page *linkDesktopControlRuntime, value any) error {
		if page != f.h.Page || value != laterDependencies {
			t.Fatal("framework cached static dependencies before tree construction")
		}
		f.record("dependencies:add")
		return nil
	}
	if err := f.h.frameworkInitialize(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.events[:4], []string{"framework:base", "static:resource:read", "pointer", "culture"}) || !reflect.DeepEqual(f.events[len(f.events)-2:], []string{"static:dependencies:read-late", "dependencies:add"}) {
		t.Fatalf("framework original order: %#v", f.events)
	}
	if linkDesktopAddUserOrderedTypeHashCode() != -1710070064 {
		t.Fatal("compiled Page type hash changed")
	}
}

func TestLinkDesktopOrderedRunnerNewCallbackFailureStops(t *testing.T) {
	boom := errors.New("synthetic ordered callback failure")
	for _, name := range []string{"unit", "remove", "resource-pointer", "resource-store"} {
		t.Run(name, func(t *testing.T) {
			f := linkDesktopOrderedRunnerNewSyntheticMake(t)
			var err error
			switch name {
			case "unit":
				f.h.Steps.NewUnitDouble = func(float64, int32) (auth.LinkDesktopFreeTextBoxToolbarUnit, error) {
					f.record("failed:unit")
					return auth.LinkDesktopFreeTextBoxToolbarUnit{}, boom
				}
				err = f.h.buildTree(f.h.Page)
			case "remove":
				f.h.Steps.RemoveClick = func(*linkDesktopControlRuntime, *linkDesktopAddUserOrderedDelegate) error {
					f.record("failed:remove")
					return boom
				}
				err = f.h.buildTree(f.h.Page)
				if len(f.delegates) != 1 {
					t.Fatal("failed remove created add delegate")
				}
			case "resource-pointer":
				f.h.Steps.BaseFrameworkInitialize = func(*linkDesktopControlRuntime) error { f.record("base"); return nil }
				f.h.Steps.StringResource = func() (any, error) { f.record("resource"); return new(int), nil }
				f.h.Steps.SetStringResourcePointer = func(*linkDesktopControlRuntime, any, int32) error { f.record("failed:resource-pointer"); return boom }
				err = f.h.frameworkInitialize()
				if !reflect.DeepEqual(f.events, []string{"base", "resource", "failed:resource-pointer"}) {
					t.Fatalf("pointer failure advanced tree: %#v", f.events)
				}
			case "resource-store":
				f.h.Steps.Initialized = func() (bool, error) { f.record("initialized"); return false, nil }
				f.h.Steps.ReadStringResource = func(*linkDesktopControlRuntime) (any, error) { f.record("resource"); return new(int), nil }
				f.h.Steps.SetStringResource = func(any) error { f.record("failed:resource-store"); return boom }
				err = f.h.constructorTail()
			}
			if err != boom || f.events[len(f.events)-1] != "failed:"+name {
				t.Fatalf("callback failure identity/order: %v/%#v", err, f.events)
			}
		})
	}
}
