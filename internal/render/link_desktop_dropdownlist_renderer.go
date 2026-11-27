package render

import "kelin-go/internal/legacy"

// Items/fields, selection mutation, object[] allocation and localized exception
// construction belong to the actual runtime owner, not this output adapter.
type LinkDesktopDropDownListSelectionSteps struct {
	Control           any
	BaseSelectedIndex func(control any) (int32, error)
	Items             func(control any) (any, error)
	Count             func(items any) (int32, error)
	Item              func(items any, index int32) (any, error)
	ItemSelected      func(item any) (bool, error)
	SetItemSelected   func(item any, selected bool) error
	NewObjectArray    func(length int32) (any, error)
	ObjectArraySet    func(array any, index int32, value any) error
	ResourceString    func(key legacy.Text, arguments any) (legacy.Text, error)
	NewHttpException  func(message legacy.Text) (exception error, failure error)
}

func linkDesktopDropDownListPending(stage string) error {
	return linkDesktopStandardControlPending("DropDownList " + stage)
}
func (p LinkDesktopDropDownListSelectionSteps) items() (any, error) {
	if p.Items == nil {
		return nil, linkDesktopDropDownListPending("virtual ListControl.get_Items")
	}
	return p.Items(p.Control)
}
func (p LinkDesktopDropDownListSelectionSteps) count() (int32, error) {
	items, err := p.items()
	if err != nil {
		return 0, err
	}
	if p.Count == nil {
		return 0, linkDesktopDropDownListPending("ListItemCollection.get_Count")
	}
	return p.Count(items)
}
func (p LinkDesktopDropDownListSelectionSteps) item(index int32) (any, error) {
	items, err := p.items()
	if err != nil {
		return nil, err
	}
	if p.Item == nil {
		return nil, linkDesktopDropDownListPending("ListItemCollection.get_Item")
	}
	return p.Item(items, index)
}

// ListControl.get_SelectedIndex RVA1020032/45 bytes is a live scan, not the
// cachedSelectedIndex field. It neither skips disabled items nor fixes extras.
func ReadLinkDesktopListControlSelectedIndex(p LinkDesktopDropDownListSelectionSteps) (int32, error) {
	for index := int32(0); ; index++ {
		count, err := p.count()
		if err != nil {
			return 0, err
		}
		if index >= count {
			return -1, nil
		}
		item, err := p.item(index)
		if err != nil {
			return 0, err
		}
		if p.ItemSelected == nil {
			return 0, linkDesktopDropDownListPending("ListItem.get_Selected")
		}
		selected, err := p.ItemSelected(item)
		if err != nil {
			return 0, err
		}
		if selected {
			return index, nil
		}
	}
}

// DropDownList.get_SelectedIndex RVA1153920/47 bytes calls the NONVIRTUAL base
// getter, then fresh Items/Count and fresh Items/Item(0) before setting Selected.
func ReadLinkDesktopDropDownListSelectedIndex(p LinkDesktopDropDownListSelectionSteps) (int32, error) {
	var index int32
	var err error
	if p.BaseSelectedIndex != nil {
		index, err = p.BaseSelectedIndex(p.Control)
	} else {
		index, err = ReadLinkDesktopListControlSelectedIndex(p)
	}
	if err != nil || index >= 0 {
		return index, err
	}
	count, err := p.count()
	if err != nil {
		return 0, err
	}
	if count <= 0 {
		return index, nil
	}
	item, err := p.item(0)
	if err != nil {
		return 0, err
	}
	if p.SetItemSelected == nil {
		return 0, linkDesktopDropDownListPending("ListItem.set_Selected(true)")
	}
	if err := p.SetItemSelected(item, true); err != nil {
		return 0, err
	}
	return 0, nil
}

// Inherited ListControl getters: TagKey RVA1020667/3, IsMultiSelectInternal
// RVA1019739/2. Explicit virtual providers can still override these defaults.
func ReadLinkDesktopListControlTagKey() int32               { return 74 }
func ReadLinkDesktopListControlIsMultiSelectInternal() bool { return false }

// DropDownList.VerifyMultiSelect RVA1154232/32 bytes always throws. Do not
// replace localized SR.GetString/object[]/HttpException with a guessed message.
func VerifyLinkDesktopDropDownListMultiSelect(p LinkDesktopDropDownListSelectionSteps) error {
	key := legacy.TextFromString("Cant_Multiselect")
	if p.NewObjectArray == nil {
		return linkDesktopDropDownListPending("newarr Object[1]")
	}
	arguments, err := p.NewObjectArray(1)
	if err != nil {
		return err
	}
	if p.ObjectArraySet == nil {
		return linkDesktopDropDownListPending("stelem.ref DropDownList")
	}
	if err := p.ObjectArraySet(arguments, 0, legacy.TextFromString("DropDownList")); err != nil {
		return err
	}
	if p.ResourceString == nil {
		return linkDesktopDropDownListPending("SR.GetString(Cant_Multiselect,Object[])")
	}
	message, err := p.ResourceString(key, arguments)
	if err != nil {
		return err
	}
	if p.NewHttpException == nil {
		return linkDesktopDropDownListPending("new HttpException(string)")
	}
	exception, err := p.NewHttpException(message)
	if err != nil {
		return err
	}
	if exception == nil {
		return linkDesktopDropDownListPending("HttpException constructor returned no exception")
	}
	return exception
}

func LinkDesktopDropDownListSelectionListSteps(p LinkDesktopDropDownListSelectionSteps, h LinkDesktopStandardListRenderSteps) LinkDesktopDropDownListSelectionSteps {
	p.Items, p.Count, p.Item = h.Items, h.Count, h.Item
	p.ItemSelected = func(item any) (bool, error) {
		if h.ItemBoolean == nil {
			return false, linkDesktopDropDownListPending("ListItem.get_Selected")
		}
		return h.ItemBoolean(item, "Selected")
	}
	return p
}

// Metadata proves DropDownList/ListControl/DataBoundControl/BaseDataBoundControl
// have no Render/Begin/End override. Compose the existing WebControl pipeline;
// RenderContents does NOT call SelectedIndex or silently auto-select an item.
// Fill only absent virtual slots, leaving explicitly supplied overrides intact.
func LinkDesktopDropDownListRenderer(list LinkDesktopStandardListRenderSteps, web LinkDesktopWebControlRenderSteps, selection LinkDesktopDropDownListSelectionSteps) func(any, any) error {
	return func(control, writer any) error {
		l, w, s := list, web, selection
		l.Control, l.Writer = control, writer
		w.Control, w.Writer = control, writer
		s.Control = control
		if l.BaseAddAttributesToRender == nil {
			l.BaseAddAttributesToRender = func(c, out any) error {
				steps := w
				steps.Control, steps.Writer = c, out
				return AddLinkDesktopWebControlAttributes(steps)
			}
		}
		if l.VerifyMultiSelect == nil {
			l.VerifyMultiSelect = func(c any) error {
				steps := s
				steps.Control = c
				return VerifyLinkDesktopDropDownListMultiSelect(steps)
			}
		}
		if w.TagKey == nil {
			w.TagKey = func(any) (int32, error) { return ReadLinkDesktopListControlTagKey(), nil }
		}
		if w.AddAttributesToRender == nil {
			w.AddAttributesToRender = func(c, out any) error {
				steps := l
				steps.Control, steps.Writer = c, out
				return AddLinkDesktopDropDownListAttributes(steps)
			}
		}
		if w.RenderBeginTag == nil {
			w.RenderBeginTag = func(c, out any) error {
				steps := w
				steps.Control, steps.Writer = c, out
				return RenderLinkDesktopWebControlBeginTag(steps)
			}
		}
		if w.RenderContents == nil {
			w.RenderContents = func(c, out any) error {
				steps := l
				steps.Control, steps.Writer = c, out
				return RenderLinkDesktopListControlContents(steps)
			}
		}
		if w.RenderEndTag == nil {
			w.RenderEndTag = func(c, out any) error {
				steps := w
				steps.Control, steps.Writer = c, out
				return RenderLinkDesktopWebControlEndTag(steps)
			}
		}
		return RenderLinkDesktopWebControl(w)
	}
}

// Bind only concrete writer operations, not virtual Control/Style/Page slots.
func LinkDesktopDropDownListHtmlWriterSteps(p LinkDesktopWebControlRenderSteps) LinkDesktopWebControlRenderSteps {
	p.AddAttribute = LinkDesktopHtmlTextWriterStandardOutput().AddAttribute
	p.AddNamedAttribute = func(writer any, name, value legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.AddNamedAttribute(name, value)
	}
	p.AddStyleAttribute = func(writer any, key int32, value legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.AddStyleAttribute(key, value)
	}
	p.BeginEnumTag = func(writer any, key int32) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.RenderBeginTag(key)
	}
	p.BeginNamedTag = func(writer any, name legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.RenderNamedBeginTag(name)
	}
	p.EndTag = func(writer any) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.RenderEndTag()
	}
	return p
}
