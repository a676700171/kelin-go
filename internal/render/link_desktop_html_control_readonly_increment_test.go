package render

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic owner/constructor callbacks, not CLR StateBag or lifecycle oracles.
type desktopHtmlControlReadonlyIncrementControl struct {
	tag             legacy.Text
	id, clientID    legacy.Text
	bag, attributes any
}
type desktopHtmlControlReadonlyIncrementAttributes struct{ bag any }
type desktopHtmlControlReadonlyIncrementFixture struct {
	p       LinkDesktopHtmlControlReadonlySteps
	control *desktopHtmlControlReadonlyIncrementControl
	created any
	events  []string
	hook    func(string) error
}

func (f *desktopHtmlControlReadonlyIncrementFixture) step(name string) error {
	f.events = append(f.events, name)
	if f.hook != nil {
		return f.hook(name)
	}
	return nil
}
func desktopHtmlControlReadonlyIncrementNew(t *testing.T) *desktopHtmlControlReadonlyIncrementFixture {
	t.Helper()
	f := &desktopHtmlControlReadonlyIncrementFixture{
		control: &desktopHtmlControlReadonlyIncrementControl{bag: &struct{ marker int }{1}},
	}
	f.p = LinkDesktopHtmlControlReadonlySteps{
		Control: f.control,
		TagNameField: func(control any) (legacy.Text, error) {
			value := control.(*desktopHtmlControlReadonlyIncrementControl).tag
			return value, f.step("tag")
		},
		AttributesField: func(control any) (any, error) {
			value := control.(*desktopHtmlControlReadonlyIncrementControl).attributes
			return value, f.step("attributes")
		},
		ViewState: func(control any) (any, error) {
			value := control.(*desktopHtmlControlReadonlyIncrementControl).bag
			return value, f.step("viewstate")
		},
		NewAttributeCollection: func(bag any) (any, error) {
			if err := f.step("new"); err != nil {
				return nil, err
			}
			f.created = &desktopHtmlControlReadonlyIncrementAttributes{bag: bag}
			return f.created, nil
		},
		StoreAttributes: func(control, attributes any) error {
			control.(*desktopHtmlControlReadonlyIncrementControl).attributes = attributes
			return f.step("store")
		},
		CssStyle: func(attributes any) (any, error) {
			return attributes, f.step("css")
		},
	}
	return f
}
func desktopHtmlControlReadonlyIncrementTrace(t *testing.T, f *desktopHtmlControlReadonlyIncrementFixture, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(f.events, want) {
		t.Fatal(f.events, "want", want)
	}
}
func TestDesktopHtmlControlReadonlyIncrementTagPreservesNullEmptyRaw(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	for _, value := range []legacy.Text{nil, {}, {'D', 'i', 'V', 0xD800}} {
		f.control.tag = value
		got, err := ReadLinkDesktopHtmlControlTagName(f.p)
		if err != nil || !reflect.DeepEqual(got, value) {
			t.Fatal(got, err)
		}
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "tag", "tag", "tag")
}
func TestDesktopHtmlControlReadonlyIncrementTagCapturedOnce(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	f.control.tag = legacy.TextFromString("old")
	f.hook = func(name string) error { f.control.tag = legacy.TextFromString("new"); return nil }
	got, err := ReadLinkDesktopHtmlControlTagName(f.p)
	if err != nil || got.String() != "old" {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "tag")
}
func TestDesktopHtmlControlReadonlyIncrementExistingSkipsViewStateConstructor(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	existing := &struct{ marker int }{2}
	f.control.attributes = existing
	f.p.ViewState, f.p.NewAttributeCollection, f.p.StoreAttributes = nil, nil, nil
	got, err := ReadLinkDesktopHtmlControlAttributes(f.p)
	if err != nil || got != existing {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "attributes")
}
func TestDesktopHtmlControlReadonlyIncrementExistingReturnsFreshNull(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	f.control.attributes = &struct{ marker int }{3}
	f.hook = func(name string) error {
		if len(f.events) == 1 {
			f.control.attributes = nil
		}
		return nil
	}
	got, err := ReadLinkDesktopHtmlControlAttributes(f.p)
	if err != nil || got != nil || f.created != nil {
		t.Fatal(got, err, f.created)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "attributes")
}
func TestDesktopHtmlControlReadonlyIncrementLazyUsesSameViewState(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	got, err := ReadLinkDesktopHtmlControlAttributes(f.p)
	if err != nil || got != f.created || got != f.control.attributes ||
		got.(*desktopHtmlControlReadonlyIncrementAttributes).bag != f.control.bag {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "viewstate", "new", "store", "attributes")
}
func TestDesktopHtmlControlReadonlyIncrementLazyPassesNullBag(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	f.control.bag = nil
	got, err := ReadLinkDesktopHtmlControlAttributes(f.p)
	if err != nil || got.(*desktopHtmlControlReadonlyIncrementAttributes).bag != nil {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "viewstate", "new", "store", "attributes")
}
func TestDesktopHtmlControlReadonlyIncrementLazyViewStateResultCaptured(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	first := f.control.bag
	f.hook = func(name string) error {
		if name == "viewstate" {
			f.control.bag = &struct{ marker int }{4}
		}
		return nil
	}
	got, err := ReadLinkDesktopHtmlControlAttributes(f.p)
	if err != nil || got.(*desktopHtmlControlReadonlyIncrementAttributes).bag != first {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "viewstate", "new", "store", "attributes")
}
func TestDesktopHtmlControlReadonlyIncrementStoreReturnRereadsField(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	replacement := &struct{ marker int }{5}
	f.hook = func(name string) error {
		if name == "store" {
			f.control.attributes = replacement
		}
		return nil
	}
	got, err := ReadLinkDesktopHtmlControlAttributes(f.p)
	if err != nil || got != replacement || got == f.created {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "viewstate", "new", "store", "attributes")
}
func TestDesktopHtmlControlReadonlyIncrementStyleReceivesFreshReturnedCollection(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	first, replacement := &struct{ marker int }{6}, &struct{ marker int }{7}
	f.control.attributes = first
	f.hook = func(name string) error {
		if len(f.events) == 1 {
			f.control.attributes = replacement
		}
		return nil
	}
	got, err := ReadLinkDesktopHtmlControlStyle(f.p)
	if err != nil || got != replacement {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "attributes", "css")
}
func TestDesktopHtmlControlReadonlyIncrementStyleNullStillInvokesCallback(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	f.control.attributes = &struct{ marker int }{8}
	f.hook = func(name string) error {
		if len(f.events) == 1 {
			f.control.attributes = nil
		}
		return nil
	}
	want := errors.New("synthetic callvirt null receiver")
	f.p.CssStyle = func(attributes any) (any, error) {
		if attributes != nil {
			t.Fatal(attributes)
		}
		return nil, want
	}
	got, err := ReadLinkDesktopHtmlControlStyle(f.p)
	if got != nil || err != want {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "attributes")
}
func TestDesktopHtmlControlReadonlyIncrementLazyErrorsStopAtOriginalStage(t *testing.T) {
	stages := []string{"attributes", "viewstate", "new", "store", "attributes"}
	for index, stage := range stages {
		t.Run(stage+string(rune('0'+index)), func(t *testing.T) {
			f := desktopHtmlControlReadonlyIncrementNew(t)
			want := errors.New("synthetic stage failure")
			f.hook = func(name string) error {
				if len(f.events) == index+1 {
					return want
				}
				return nil
			}
			got, err := ReadLinkDesktopHtmlControlStyle(f.p)
			if got != nil || err != want {
				t.Fatal(got, err)
			}
			desktopHtmlControlReadonlyIncrementTrace(t, f, stages[:index+1]...)
			if index >= 3 && f.control.attributes != f.created {
				t.Fatal("committed store was lost")
			}
			if index < 3 && f.control.attributes != nil {
				t.Fatal("unexpected store")
			}
		})
	}
}
func TestDesktopHtmlControlReadonlyIncrementMissingCallbacksRemainPending(t *testing.T) {
	for _, stage := range []string{"field", "viewstate", "new", "store", "css", "tag"} {
		t.Run(stage, func(t *testing.T) {
			f := desktopHtmlControlReadonlyIncrementNew(t)
			switch stage {
			case "field":
				f.p.AttributesField = nil
			case "viewstate":
				f.p.ViewState = nil
			case "new":
				f.p.NewAttributeCollection = nil
			case "store":
				f.p.StoreAttributes = nil
			case "css":
				f.p.CssStyle = nil
			case "tag":
				f.p.TagNameField = nil
			}
			var err error
			if stage == "tag" {
				_, err = ReadLinkDesktopHtmlControlTagName(f.p)
			} else {
				_, err = ReadLinkDesktopHtmlControlStyle(f.p)
			}
			if err == nil {
				t.Fatal("missing callback accepted")
			}
		})
	}
}
func TestDesktopHtmlControlReadonlyIncrementReadersForwardLiveControl(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	other := &desktopHtmlControlReadonlyIncrementControl{tag: legacy.TextFromString("head"), attributes: &struct{ marker int }{9}}
	got, err := LinkDesktopHtmlControlAttributesReader(f.p)(other)
	if err != nil || got != other.attributes || f.control.attributes != nil {
		t.Fatal(got, err)
	}
	tag, err := LinkDesktopHtmlControlTagNameReader(f.p)(other)
	if err != nil || tag.String() != "head" {
		t.Fatal(tag, err)
	}
	style, err := LinkDesktopHtmlControlStyleReader(f.p)(other)
	if err != nil || style != other.attributes {
		t.Fatal(style, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "attributes", "tag", "attributes", "attributes", "css")
}
func TestDesktopHtmlControlReadonlyIncrementCssFactoryUsesActualCollection(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	a := desktopAttributeReadonlyIncrementNew(t)
	f.control.attributes = a.collection
	p := LinkDesktopHtmlControlAttributeCollectionSteps(f.p, a.p)
	got, err := ReadLinkDesktopHtmlControlStyle(p)
	if err != nil || got != a.created || a.collection.style != got {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "attributes")
	desktopAttributeReadonlyIncrementTrace(t, a, "style", "bag:a", "new-css:a", "store-style", "style")
}
func TestDesktopHtmlControlReadonlyIncrementHeadFormBindingPreservesOtherCallbacks(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	other := &desktopHtmlControlReadonlyIncrementControl{tag: legacy.TextFromString("form"), attributes: "collection"}
	calls := []string{}
	host := LinkDesktopHtmlHeadFormRenderSteps{
		Control: other, Writer: "writer",
		Page:      func(control any) (any, error) { calls = append(calls, "page"); return control, nil },
		ViewState: func(control any) (any, error) { calls = append(calls, "host-state"); return control, nil },
		UniqueID: func(control any) (legacy.Text, error) {
			calls = append(calls, "uid")
			return legacy.TextFromString("uid"), nil
		},
		RenderChildren: func(control, writer any) error { calls = append(calls, "children"); return nil },
	}
	host = LinkDesktopHtmlControlHeadFormRenderSteps(host, f.p)
	got, err := host.Attributes(other)
	if err != nil || got != other.attributes {
		t.Fatal(got, err)
	}
	tag, err := host.TagName(other)
	if err != nil || tag.String() != "form" {
		t.Fatal(tag, err)
	}
	if _, err := host.Page(other); err != nil {
		t.Fatal(err)
	}
	if _, err := host.ViewState(other); err != nil {
		t.Fatal(err)
	}
	if _, err := host.UniqueID(other); err != nil {
		t.Fatal(err)
	}
	if err := host.RenderChildren(other, host.Writer); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"page", "host-state", "uid", "children"}) {
		t.Fatal(calls)
	}
}
func TestDesktopHtmlControlReadonlyIncrementFormActionUsesBoundAttributes(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	a := desktopAttributeReadonlyIncrementNew(t)
	a.a.items["method"] = legacy.TextFromString("GET")
	f.control.attributes = a.collection
	p := LinkDesktopHtmlFormActionSteps{
		Host:          LinkDesktopHtmlControlHeadFormRenderSteps(LinkDesktopHtmlHeadFormRenderSteps{Control: f.control}, f.p),
		AttributeItem: LinkDesktopAttributeCollectionItemReader(a.p),
	}
	got, err := GetLinkDesktopHtmlFormMethod(p)
	if err != nil || got.String() != "GET" {
		t.Fatal(got, err)
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "attributes", "attributes")
}

func desktopHtmlControlReadonlyIncrementActualRender(t *testing.T, f *desktopHtmlControlReadonlyIncrementFixture, a *desktopAttributeReadonlyIncrementFixture) (LinkDesktopHtmlHeadFormRenderSteps, *legacy.Text) {
	t.Helper()
	output := legacy.Text{}
	w, err := NewLinkDesktopHtmlTextWriter(LinkDesktopHtmlTextWriterHost{
		AsHttpWriter: func(any) (any, error) { return nil, nil },
		Sink: func(inner any, method, signature string, args ...any) error {
			if len(args) == 1 {
				switch value := args[0].(type) {
				case legacy.Text:
					output = append(output, value...)
				case uint16:
					output = append(output, value)
				}
			}
			return nil
		},
	}, "inner", legacy.Text{9}, false)
	if err != nil {
		t.Fatal(err)
	}
	w.Host = LinkDesktopHttpUtilityHtmlWriterHost(w.Host, LinkDesktopHttpUtilityEncodingHost{TextWriterSink: w.Host.Sink})
	host := LinkDesktopHtmlControlHeadFormRenderSteps(LinkDesktopHtmlHeadFormRenderSteps{
		Control: f.control, Writer: w,
		Text: func(control any, property string) (legacy.Text, error) {
			object := control.(*desktopHtmlControlReadonlyIncrementControl)
			switch property {
			case "ID":
				return object.id, nil
			case "ClientID":
				return object.clientID, nil
			default:
				t.Fatal(property)
				return nil, nil
			}
		},
		WriteBeginTag: func(writer any, value legacy.Text) error {
			return writer.(*LinkDesktopHtmlTextWriter).WriteBeginTag(value)
		},
		WriteEndTag: func(writer any, value legacy.Text) error {
			return writer.(*LinkDesktopHtmlTextWriter).WriteEndTag(value)
		},
		WriteAttribute: func(writer any, name, value legacy.Text) error {
			return writer.(*LinkDesktopHtmlTextWriter).WriteAttribute(name, value)
		},
		WriteChar:                 func(writer any, value uint16) error { return writer.(*LinkDesktopHtmlTextWriter).WriteChar(value) },
		RenderAttributeCollection: LinkDesktopAttributeCollectionRenderer(LinkDesktopAttributeCollectionHtmlWriterSteps(a.p)),
		RenderChildren: func(control, writer any) error {
			return writer.(*LinkDesktopHtmlTextWriter).WriteText(legacy.TextFromString("child"))
		},
	}, f.p)
	host.RenderAttributes = func(control, writer any) error {
		p := host
		p.Control, p.Writer = control, writer
		return RenderLinkDesktopHtmlControlAttributes(p)
	}
	host.RenderBeginTag = func(control, writer any) error {
		p := host
		p.Control, p.Writer = control, writer
		return RenderLinkDesktopHtmlBeginTag(p)
	}
	host.RenderEndTag = func(control, writer any) error {
		p := host
		p.Control, p.Writer = control, writer
		return RenderLinkDesktopHtmlEndTag(p)
	}
	return host, &output
}
func TestDesktopHtmlControlReadonlyIncrementActualContainerRawIDEncodedAttributes(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	a := desktopAttributeReadonlyIncrementNew(t)
	f.control.tag, f.control.attributes = legacy.TextFromString("form"), a.collection
	f.control.id, f.control.clientID = legacy.Text{}, legacy.TextFromString("id&")
	desktopAttributeReadonlyIncrementEntries(a, desktopAttributeReadonlyIncrementEntryOf("style", legacy.TextFromString("x&\"")))
	host, output := desktopHtmlControlReadonlyIncrementActualRender(t, f, a)
	if err := RenderLinkDesktopHtmlContainer(host); err != nil || output.String() != "<form id=\"id&\" style=\"x&amp;&quot;\">child</form>" {
		t.Fatal(err, output.String())
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "tag", "attributes", "attributes", "tag")
}
func TestDesktopHtmlControlReadonlyIncrementActualContainerLazyOwnerAttributes(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	a := desktopAttributeReadonlyIncrementNew(t)
	f.control.tag, f.control.bag = legacy.TextFromString("head"), a.a
	f.p.NewAttributeCollection = func(bag any) (any, error) {
		if bag != a.a {
			t.Fatal("not the actual ViewState", bag)
		}
		return a.collection, f.step("new")
	}
	host, output := desktopHtmlControlReadonlyIncrementActualRender(t, f, a)
	if err := RenderLinkDesktopHtmlContainer(host); err != nil || output.String() != "<head>child</head>" || f.control.attributes != a.collection {
		t.Fatal(err, output.String())
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "tag", "attributes", "viewstate", "new", "store", "attributes", "tag")
}
func TestDesktopHtmlControlReadonlyIncrementActualContainerFreshEndTag(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	a := desktopAttributeReadonlyIncrementNew(t)
	f.control.tag, f.control.attributes = legacy.TextFromString("before"), a.collection
	host, output := desktopHtmlControlReadonlyIncrementActualRender(t, f, a)
	host.RenderChildren = func(control, writer any) error {
		control.(*desktopHtmlControlReadonlyIncrementControl).tag = legacy.TextFromString("after")
		return nil
	}
	if err := RenderLinkDesktopHtmlContainer(host); err != nil || output.String() != "<before></after>" {
		t.Fatal(err, output.String())
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "tag", "attributes", "attributes", "tag")
}
func TestDesktopHtmlControlReadonlyIncrementActualContainerFailureKeepsBeginPrefix(t *testing.T) {
	f := desktopHtmlControlReadonlyIncrementNew(t)
	a := desktopAttributeReadonlyIncrementNew(t)
	f.control.tag = legacy.TextFromString("form")
	want := errors.New("synthetic ViewState failure")
	f.hook = func(name string) error {
		if name == "viewstate" {
			return want
		}
		return nil
	}
	host, output := desktopHtmlControlReadonlyIncrementActualRender(t, f, a)
	if err := RenderLinkDesktopHtmlContainer(host); err != want || output.String() != "<form" || f.control.attributes != nil {
		t.Fatal(err, output.String())
	}
	desktopHtmlControlReadonlyIncrementTrace(t, f, "tag", "attributes", "viewstate")
}
