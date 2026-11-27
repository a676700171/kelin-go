package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// The statement order comes from original runtime assembly
// D062FB77, not the designer CodeDom or the old all-attach factory. Constructors,
// parser accessors, skins, static fields and delegates still need real providers.
type linkDesktopAddUserOrderedConstructed struct {
	Class   string
	Runtime *linkDesktopControlRuntime
}

type linkDesktopAddUserOrderedDelegate struct {
	Class  string
	Target *linkDesktopControlRuntime
	Method string
	Value  any
}

type linkDesktopAddUserOrderedConstructionSteps struct {
	// Construct performs the actual CLR constructor defaults and registers ONE
	// fresh runtime in this Page's existing owner registry. It must not attach it,
	// preassign a markup ID, copy a test bootstrap, or prepopulate PageField.
	Construct           func(class string, arguments []any) (linkDesktopAddUserOrderedConstructed, error)
	AssignField         func(page *auth.LinkDesktopAddUserPageState, field string, value *linkDesktopControlRuntime) error
	ApplyStyleSheetSkin func(control, page *linkDesktopControlRuntime) error
	SetID               func(control *linkDesktopControlRuntime, value legacy.Text) error
	SetTextProperty     func(control *linkDesktopControlRuntime, method string, value legacy.Text) error
	SetAttribute        func(control *linkDesktopControlRuntime, name, value legacy.Text) error
	NewUnitDouble       func(value float64, unitType int32) (auth.LinkDesktopFreeTextBoxToolbarUnit, error)
	SetWidth            func(control *linkDesktopControlRuntime, unit auth.LinkDesktopFreeTextBoxToolbarUnit) error
	// Dispatch through the actual IParserAccessor implementation. In particular
	// do not replace this with Parent assignment or an unconditional list append.
	AddParsedSubObject func(parent, value *linkDesktopControlRuntime) error
	// Actual factory result class must be resolved from TemplateControl's
	// implementation, not assumed from its LiteralControl return signature.
	ResourceLiteralClass    string
	ResourceLiteral         func(page *linkDesktopControlRuntime, offset, size int32, asciiOnly bool) (linkDesktopAddUserOrderedConstructed, error)
	NewDelegate             func(class string, target *linkDesktopControlRuntime, method string) (*linkDesktopAddUserOrderedDelegate, error)
	RemoveClick             func(button *linkDesktopControlRuntime, handler *linkDesktopAddUserOrderedDelegate) error
	AddClick                func(button *linkDesktopControlRuntime, handler *linkDesktopAddUserOrderedDelegate) error
	SetRenderMethodDelegate func(control *linkDesktopControlRuntime, method *linkDesktopAddUserOrderedDelegate) error

	// These are the actual generated-type static fields, not request/session
	// defaults. Keep the original non-atomic if branch; no sync.Once fallback.
	Initialized                func() (bool, error)
	SetInitialized             func(bool) error
	ReadStringResource         func(page *linkDesktopControlRuntime) (any, error)
	StringResource             func() (any, error)
	SetStringResource          func(any) error
	GetWrappedFileDependencies func(page *linkDesktopControlRuntime, paths []legacy.Text) (any, error)
	FileDependencies           func() (any, error)
	SetFileDependencies        func(any) error
	BaseFrameworkInitialize    func(page *linkDesktopControlRuntime) error
	SetStringResourcePointer   func(page *linkDesktopControlRuntime, pointer any, maxResourceOffset int32) error
	InitializeCulture          func(page *linkDesktopControlRuntime) error
	AddWrappedFileDependencies func(page *linkDesktopControlRuntime, dependencies any) error
}

type linkDesktopAddUserOrderedConstruction struct {
	State          *auth.LinkDesktopAddUserPageState
	Page           *linkDesktopControlRuntime
	Steps          linkDesktopAddUserOrderedConstructionSteps
	Fields         map[string]*linkDesktopControlRuntime
	KnownRuntime   map[*linkDesktopControlRuntime]bool
	KnownLoading   map[*linkDesktopControlTreeLoading]bool
	KnownControl   map[*linkDesktopControlState]bool
	KnownDelegates map[*linkDesktopAddUserOrderedDelegate]bool
}

// The real addUser/BasePage constructor must already have executed exactly
// once. Call constructorTail inside that construction path, before whichever
// session/lifecycle stage the original HTTP host executes next. This initializer
// neither invokes nor substitutes the original base constructor.
func newLinkDesktopAddUserOrderedConstruction(state *auth.LinkDesktopAddUserPageState, page *linkDesktopControlRuntime, p linkDesktopAddUserOrderedConstructionSteps) (*linkDesktopAddUserOrderedConstruction, error) {
	if state == nil || state.BasePageState == nil || page == nil || page.Owner == nil || page.Life == nil || page.Life.Loading == nil || page.Life.Loading.Node == nil || page.Life.Loading.Node.Control == nil || page.Owner.Nodes[page.Life.Loading] != page {
		return nil, linkDesktopStateObjectPending("actual constructed addUser/BasePage/runtime owner")
	}
	if page.Owner.Lifecycle == nil || page.Life.Owner != page.Owner.Lifecycle || page.Owner.Lifecycle.TreeOwner != page.Life.Loading.Owner {
		return nil, linkDesktopStateObjectPending("ordered construction actual lifecycle/tree owner")
	}
	h := &linkDesktopAddUserOrderedConstruction{
		State: state, Page: page, Steps: p, Fields: make(map[string]*linkDesktopControlRuntime),
		KnownRuntime: make(map[*linkDesktopControlRuntime]bool), KnownLoading: make(map[*linkDesktopControlTreeLoading]bool),
		KnownControl: make(map[*linkDesktopControlState]bool), KnownDelegates: make(map[*linkDesktopAddUserOrderedDelegate]bool),
	}
	for loading, runtime := range page.Owner.Nodes {
		h.KnownRuntime[runtime] = true
		h.KnownLoading[loading] = true
		if loading != nil && loading.Node != nil && loading.Node.Control != nil {
			h.KnownControl[loading.Node.Control] = true
		}
	}
	return h, nil
}

func (h *linkDesktopAddUserOrderedConstruction) fresh(value linkDesktopAddUserOrderedConstructed, class string) (*linkDesktopControlRuntime, error) {
	r := value.Runtime
	if value.Class != class || r == nil || r == h.Page || r.Owner != h.Page.Owner || r.Life == nil || r.Life.Loading == nil || r.Life.Loading.Node == nil || r.Life.Loading.Node.Control == nil {
		return nil, linkDesktopStateObjectPending("ordered original constructor/type/runtime " + class)
	}
	b := r.Life.Loading
	if r.Owner.Nodes[b] != r || r.Life.Owner != h.Page.Owner.Lifecycle || b.Owner != h.Page.Life.Loading.Owner || h.KnownRuntime[r] || h.KnownLoading[b] || h.KnownControl[b.Node.Control] {
		return nil, linkDesktopStateObjectPending("ordered constructor reused a control or another Page owner")
	}
	if b.Parent != nil || !linkDesktopControlStateNull(r.Life.PageField) || b.RawID != nil {
		return nil, linkDesktopStateObjectPending("constructor provider bypassed original Add/markup ID order")
	}
	h.KnownRuntime[r], h.KnownLoading[b], h.KnownControl[b.Node.Control] = true, true, true
	return r, nil
}

func (h *linkDesktopAddUserOrderedConstruction) construct(class string, arguments ...any) (*linkDesktopControlRuntime, error) {
	if h.Steps.Construct == nil {
		return nil, linkDesktopStateObjectPending(class + ".ctor")
	}
	value, err := h.Steps.Construct(class, arguments)
	if err != nil {
		return nil, err
	}
	return h.fresh(value, class)
}

func (h *linkDesktopAddUserOrderedConstruction) field(name string, value *linkDesktopControlRuntime) error {
	if h.Steps.AssignField == nil {
		return linkDesktopStateObjectPending("original addUser inherited field " + name)
	}
	if err := h.Steps.AssignField(h.State, name, value); err != nil {
		return err
	}
	h.Fields[name] = value
	return nil
}

func (h *linkDesktopAddUserOrderedConstruction) id(control *linkDesktopControlRuntime, value string) error {
	if h.Steps.SetID == nil {
		return linkDesktopStateObjectPending("Control.set_ID")
	}
	return h.Steps.SetID(control, legacy.TextFromString(value))
}

func (h *linkDesktopAddUserOrderedConstruction) textProperty(control *linkDesktopControlRuntime, method, value string) error {
	if h.Steps.SetTextProperty == nil {
		return linkDesktopStateObjectPending(method)
	}
	return h.Steps.SetTextProperty(control, method, legacy.TextFromString(value))
}

func (h *linkDesktopAddUserOrderedConstruction) attribute(control *linkDesktopControlRuntime, name, value string) error {
	if h.Steps.SetAttribute == nil {
		return linkDesktopStateObjectPending("HtmlLink IAttributeAccessor.SetAttribute")
	}
	return h.Steps.SetAttribute(control, legacy.TextFromString(name), legacy.TextFromString(value))
}

func (h *linkDesktopAddUserOrderedConstruction) parsed(parent, child *linkDesktopControlRuntime) error {
	if parent == nil || child == nil || parent.Owner != h.Page.Owner || child.Owner != h.Page.Owner || !h.KnownRuntime[parent] || !h.KnownRuntime[child] {
		return linkDesktopStateObjectPending("same-owner original IParserAccessor operands")
	}
	if h.Steps.AddParsedSubObject == nil {
		return linkDesktopStateObjectPending("IParserAccessor.AddParsedSubObject")
	}
	return h.Steps.AddParsedSubObject(parent, child)
}

func (h *linkDesktopAddUserOrderedConstruction) literal(parent *linkDesktopControlRuntime, value string) error {
	child, err := h.construct("System.Web.UI.LiteralControl", legacy.TextFromString(value))
	if err != nil {
		return err
	}
	return h.parsed(parent, child)
}

func (h *linkDesktopAddUserOrderedConstruction) width(control *linkDesktopControlRuntime, value float64) error {
	if h.Steps.NewUnitDouble == nil {
		return linkDesktopStateObjectPending("Unit(Double,UnitType).ctor")
	}
	unit, err := h.Steps.NewUnitDouble(value, 1)
	if err != nil {
		return err
	}
	if h.Steps.SetWidth == nil {
		return linkDesktopStateObjectPending("WebControl.set_Width")
	}
	return h.Steps.SetWidth(control, unit)
}

func (h *linkDesktopAddUserOrderedConstruction) standard(class, field string) (*linkDesktopControlRuntime, error) {
	control, err := h.construct(class)
	if err != nil {
		return nil, err
	}
	if err := h.field(field, control); err != nil {
		return nil, err
	}
	if h.Steps.ApplyStyleSheetSkin == nil {
		return nil, linkDesktopStateObjectPending("Control.ApplyStyleSheetSkin(Page)")
	}
	if err := h.Steps.ApplyStyleSheetSkin(control, h.Page); err != nil {
		return nil, err
	}
	if err := h.id(control, field); err != nil {
		return nil, err
	}
	return control, nil
}

func (h *linkDesktopAddUserOrderedConstruction) delegateValue(class, method string) (*linkDesktopAddUserOrderedDelegate, error) {
	if h.Steps.NewDelegate == nil {
		return nil, linkDesktopStateObjectPending(class + ".ctor")
	}
	d, err := h.Steps.NewDelegate(class, h.Page, method)
	if err != nil {
		return nil, err
	}
	if d == nil || d.Class != class || d.Target != h.Page || d.Method != method || linkDesktopControlStateNull(d.Value) || h.KnownDelegates[d] {
		return nil, linkDesktopStateObjectPending("original fresh delegate target/method/class binding")
	}
	h.KnownDelegates[d] = true
	return d, nil
}

func (h *linkDesktopAddUserOrderedConstruction) click(control *linkDesktopControlRuntime, method string) error {
	remove, err := h.delegateValue("System.EventHandler", method)
	if err != nil {
		return err
	}
	if h.Steps.RemoveClick == nil {
		return linkDesktopStateObjectPending("Button.remove_Click")
	}
	if err := h.Steps.RemoveClick(control, remove); err != nil {
		return err
	}
	add, err := h.delegateValue("System.EventHandler", method)
	if err != nil {
		return err
	}
	if h.Steps.AddClick == nil {
		return linkDesktopStateObjectPending("Button.add_Click")
	}
	return h.Steps.AddClick(control, add)
}

// Actual generated .ctor tail, 06000001, after the original base constructor.
func (h *linkDesktopAddUserOrderedConstruction) constructorTail() error {
	if err := h.textProperty(h.Page, "TemplateControl.set_AppRelativeVirtualPath", "~/link/addUser.aspx"); err != nil {
		return err
	}
	if h.Steps.Initialized == nil {
		return linkDesktopStateObjectPending("ASP.link_adduser_aspx.__initialized read")
	}
	initialized, err := h.Steps.Initialized()
	if err != nil || initialized {
		return err
	}
	if h.Steps.ReadStringResource == nil {
		return linkDesktopStateObjectPending("TemplateControl.ReadStringResource")
	}
	resource, err := h.Steps.ReadStringResource(h.Page)
	if err != nil {
		return err
	}
	if h.Steps.SetStringResource == nil {
		return linkDesktopStateObjectPending("ASP.link_adduser_aspx.__stringResource store")
	}
	if err := h.Steps.SetStringResource(resource); err != nil {
		return err
	}
	if h.Steps.GetWrappedFileDependencies == nil {
		return linkDesktopStateObjectPending("Page.GetWrappedFileDependencies")
	}
	dependencies, err := h.Steps.GetWrappedFileDependencies(h.Page, []legacy.Text{legacy.TextFromString("~/link/addUser.aspx")})
	if err != nil {
		return err
	}
	if h.Steps.SetFileDependencies == nil {
		return linkDesktopStateObjectPending("ASP.link_adduser_aspx.__fileDependencies store")
	}
	if err := h.Steps.SetFileDependencies(dependencies); err != nil {
		return err
	}
	if h.Steps.SetInitialized == nil {
		return linkDesktopStateObjectPending("ASP.link_adduser_aspx.__initialized store")
	}
	return h.Steps.SetInitialized(true)
}

// __BuildControl__control3, 06000004.
func (h *linkDesktopAddUserOrderedConstruction) buildHtmlTitle() (*linkDesktopControlRuntime, error) {
	control, err := h.construct("System.Web.UI.HtmlControls.HtmlTitle")
	if err != nil {
		return nil, err
	}
	if err := h.literal(control, "\u53cb\u60c5\u94fe\u63a5"); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControl__control4, 06000005.
func (h *linkDesktopAddUserOrderedConstruction) buildHtmlLink() (*linkDesktopControlRuntime, error) {
	control, err := h.construct("System.Web.UI.HtmlControls.HtmlLink")
	if err != nil {
		return nil, err
	}
	if err := h.textProperty(control, "HtmlLink.set_Href", "../css/bbs_default.css"); err != nil {
		return nil, err
	}
	if err := h.attribute(control, "type", "text/css"); err != nil {
		return nil, err
	}
	if err := h.attribute(control, "rel", "stylesheet"); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControl__control2, 06000006: construct children before adding each one.
func (h *linkDesktopAddUserOrderedConstruction) buildHtmlHead() (*linkDesktopControlRuntime, error) {
	control, err := h.construct("System.Web.UI.HtmlControls.HtmlHead", legacy.TextFromString("head"))
	if err != nil {
		return nil, err
	}
	title, err := h.buildHtmlTitle()
	if err != nil {
		return nil, err
	}
	if err := h.parsed(control, title); err != nil {
		return nil, err
	}
	link, err := h.buildHtmlLink()
	if err != nil {
		return nil, err
	}
	if err := h.parsed(control, link); err != nil {
		return nil, err
	}
	if h.Steps.ResourceLiteral == nil || h.Steps.ResourceLiteralClass == "" {
		return nil, linkDesktopStateObjectPending("TemplateControl.CreateResourceBasedLiteralControl")
	}
	value, err := h.Steps.ResourceLiteral(h.Page, 0, 1116, false)
	if err != nil {
		return nil, err
	}
	resource, err := h.fresh(value, h.Steps.ResourceLiteralClass)
	if err != nil {
		return nil, err
	}
	if err := h.parsed(control, resource); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControltb_title and __BuildControltb_pub, 06000007/06000008.
func (h *linkDesktopAddUserOrderedConstruction) buildTextBox(field string, width float64) (*linkDesktopControlRuntime, error) {
	control, err := h.standard("System.Web.UI.WebControls.TextBox", field)
	if err != nil {
		return nil, err
	}
	if err := h.width(control, width); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControlddl_type, 06000009.
func (h *linkDesktopAddUserOrderedConstruction) buildDropDownList() (*linkDesktopControlRuntime, error) {
	return h.standard("System.Web.UI.WebControls.DropDownList", "ddl_type")
}

// __BuildControlFreeTextBox1, 0600000A. There is NO stylesheet-skin call here.
func (h *linkDesktopAddUserOrderedConstruction) buildFreeTextBox() (*linkDesktopControlRuntime, error) {
	control, err := h.construct("FreeTextBoxControls.FreeTextBox")
	if err != nil {
		return nil, err
	}
	if err := h.field("FreeTextBox1", control); err != nil {
		return nil, err
	}
	if err := h.id(control, "FreeTextBox1"); err != nil {
		return nil, err
	}
	if err := h.textProperty(control, "FreeTextBox.set_ButtonPath", "../images/ftb/office2003/"); err != nil {
		return nil, err
	}
	if err := h.textProperty(control, "FreeTextBox.set_ImageGalleryPath", "link/upload"); err != nil {
		return nil, err
	}
	if err := h.literal(control, "\r\n                                        "); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControlbt_ok, 0600000B.
func (h *linkDesktopAddUserOrderedConstruction) buildSave() (*linkDesktopControlRuntime, error) {
	control, err := h.standard("System.Web.UI.WebControls.Button", "bt_ok")
	if err != nil {
		return nil, err
	}
	if err := h.textProperty(control, "Button.set_Text", "\u4fdd \u5b58"); err != nil {
		return nil, err
	}
	if err := h.width(control, 70); err != nil {
		return nil, err
	}
	if err := h.textProperty(control, "Button.set_OnClientClick", "CheckSave()"); err != nil {
		return nil, err
	}
	if err := h.click(control, "KeLin.WebSite.link.addUser::bt_ok_Click"); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControlButton1, 0600000C.
func (h *linkDesktopAddUserOrderedConstruction) buildBack() (*linkDesktopControlRuntime, error) {
	control, err := h.standard("System.Web.UI.WebControls.Button", "Button1")
	if err != nil {
		return nil, err
	}
	if err := h.textProperty(control, "Button.set_Text", " \u8fd4 \u56de "); err != nil {
		return nil, err
	}
	if err := h.click(control, "KeLin.WebSite.link.addUser::Button1_Click"); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControlform1, 0600000D. No table/layout literals are Form children.
func (h *linkDesktopAddUserOrderedConstruction) buildForm() (*linkDesktopControlRuntime, error) {
	control, err := h.construct("System.Web.UI.HtmlControls.HtmlForm")
	if err != nil {
		return nil, err
	}
	if err := h.field("form1", control); err != nil {
		return nil, err
	}
	if err := h.id(control, "form1"); err != nil {
		return nil, err
	}
	builders := []func() (*linkDesktopControlRuntime, error){
		func() (*linkDesktopControlRuntime, error) { return h.buildTextBox("tb_title", 185) },
		func() (*linkDesktopControlRuntime, error) { return h.buildTextBox("tb_pub", 294) },
		h.buildDropDownList, h.buildFreeTextBox, h.buildSave, h.buildBack,
	}
	for _, build := range builders {
		child, err := build()
		if err != nil {
			return nil, err
		}
		if err := h.parsed(control, child); err != nil {
			return nil, err
		}
	}
	method, err := h.delegateValue("System.Web.UI.RenderMethod", "ASP.link_adduser_aspx::__Renderform1")
	if err != nil {
		return nil, err
	}
	if h.Steps.SetRenderMethodDelegate == nil {
		return nil, linkDesktopStateObjectPending("Control.SetRenderMethodDelegate")
	}
	if err := h.Steps.SetRenderMethodDelegate(control, method); err != nil {
		return nil, err
	}
	return control, nil
}

// __BuildControlTree, 0600000F. FrameworkInitialize passes the same Page.
func (h *linkDesktopAddUserOrderedConstruction) buildTree(container *linkDesktopControlRuntime) error {
	if h.Steps.InitializeCulture == nil {
		return linkDesktopStateObjectPending("Page.InitializeCulture")
	}
	if err := h.Steps.InitializeCulture(h.Page); err != nil {
		return err
	}
	if err := h.literal(container, "\r\n<!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.0 Transitional//EN\" \"http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd\">\r\n<html xmlns=\"http://www.w3.org/1999/xhtml\">\r\n"); err != nil {
		return err
	}
	head, err := h.buildHtmlHead()
	if err != nil {
		return err
	}
	if err := h.parsed(container, head); err != nil {
		return err
	}
	if err := h.literal(container, "\r\n<body>\r\n    "); err != nil {
		return err
	}
	form, err := h.buildForm()
	if err != nil {
		return err
	}
	if err := h.parsed(container, form); err != nil {
		return err
	}
	return h.literal(container, "\r\n</body>\r\n</html>\r\n")
}

// FrameworkInitialize, 06000010. Each static value is reread at its IL position.
func (h *linkDesktopAddUserOrderedConstruction) frameworkInitialize() error {
	if h.Steps.BaseFrameworkInitialize == nil {
		return linkDesktopStateObjectPending("Page.FrameworkInitialize base call")
	}
	if err := h.Steps.BaseFrameworkInitialize(h.Page); err != nil {
		return err
	}
	if h.Steps.StringResource == nil {
		return linkDesktopStateObjectPending("ASP.link_adduser_aspx.__stringResource read")
	}
	resource, err := h.Steps.StringResource()
	if err != nil {
		return err
	}
	if h.Steps.SetStringResourcePointer == nil {
		return linkDesktopStateObjectPending("TemplateControl.SetStringResourcePointer")
	}
	if err := h.Steps.SetStringResourcePointer(h.Page, resource, 0); err != nil {
		return err
	}
	if err := h.buildTree(h.Page); err != nil {
		return err
	}
	if h.Steps.FileDependencies == nil {
		return linkDesktopStateObjectPending("ASP.link_adduser_aspx.__fileDependencies read")
	}
	dependencies, err := h.Steps.FileDependencies()
	if err != nil {
		return err
	}
	if h.Steps.AddWrappedFileDependencies == nil {
		return linkDesktopStateObjectPending("Page.AddWrappedFileDependencies")
	}
	return h.Steps.AddWrappedFileDependencies(h.Page, dependencies)
}

// Actual compiled server value, GetTypeHashCode 06000011; never client supplied.
func linkDesktopAddUserOrderedTypeHashCode() int32 { return -1710070064 }
