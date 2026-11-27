package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Page fields name actual registered Controls. Property adapters capture the
// receiver, but read its StateBag only when the original property is evaluated.
type linkDesktopAddUserControlBridge struct {
	Page                         *linkDesktopPageDispatch
	TextBoxes                    *linkDesktopTextBoxStateOwner
	Dropdowns                    *linkDesktopDropDownStateOwner
	Title, URL, Category, Editor *linkDesktopControlRuntime
	Editors                      map[*linkDesktopControlRuntime]*linkDesktopFreeTextBoxStateBinding
	EditorText                   linkDesktopFreeTextBoxTextRequest
}

func newLinkDesktopAddUserControlBridge(page *linkDesktopPageDispatch, title, url *linkDesktopTextBoxStateBinding, category *linkDesktopDropDownStateBinding, editorRuntime *linkDesktopControlRuntime, editor *linkDesktopFreeTextBoxStateBinding, text linkDesktopFreeTextBoxTextRequest) (*linkDesktopAddUserControlBridge, error) {
	if page == nil || page.Owner == nil || page.Event == nil || page.Owner.Pages[page.Event] != page || title == nil || url == nil || category == nil || title.Owner == nil || url.Owner != title.Owner || title.Owner.Dispatch != page.Owner || category.Owner == nil || category.Owner.Dispatch != page.Owner || editorRuntime == nil || editor == nil {
		return nil, linkDesktopStateObjectPending("addUser actual control bridge owners")
	}
	b := &linkDesktopAddUserControlBridge{
		Page: page, TextBoxes: title.Owner, Dropdowns: category.Owner,
		Title: title.Runtime, URL: url.Runtime, Category: category.Runtime, Editor: editorRuntime,
		Editors: map[*linkDesktopControlRuntime]*linkDesktopFreeTextBoxStateBinding{editorRuntime: editor}, EditorText: text,
	}
	for _, control := range []*linkDesktopControlRuntime{b.Title, b.URL, b.Category, b.Editor} {
		if err := b.registered(control); err != nil {
			return nil, err
		}
		value, err := control.Life.page()
		if err != nil {
			return nil, err
		}
		current, err := linkDesktopInputDispatchPage(page.Owner, value)
		if err != nil {
			return nil, err
		}
		if current != page {
			return nil, linkDesktopStateObjectPending("addUser controls must belong to the same Page")
		}
	}
	if title.Owner.Controls[title.Runtime] != title || url.Owner.Controls[url.Runtime] != url || category.Owner.Controls[category.Runtime] != category || editor.Control != editorRuntime.Life.Loading.Node.Control || editor.ID == nil {
		return nil, linkDesktopStateObjectPending("addUser exact control binding identities")
	}
	return b, nil
}

func (b *linkDesktopAddUserControlBridge) registered(control *linkDesktopControlRuntime) error {
	if b == nil || b.Page == nil || b.Page.Owner == nil || b.Page.Owner.Runtime == nil || control == nil || control.Owner != b.Page.Owner.Runtime || control.Life == nil || control.Life.Loading == nil || control.Life.Loading.Node == nil || control.Life.Loading.Node.Control == nil || b.Page.Owner.Runtime.Nodes[control.Life.Loading] != control || b.Page.Owner.Controls[control] == nil {
		return linkDesktopStateObjectPending("addUser actual registered Control")
	}
	return nil
}

func (b *linkDesktopAddUserControlBridge) textBox(control *linkDesktopControlRuntime) (*linkDesktopTextBoxStateBinding, error) {
	if err := b.registered(control); err != nil {
		return nil, err
	}
	if b.TextBoxes == nil || b.TextBoxes.Dispatch != b.Page.Owner {
		return nil, linkDesktopStateObjectPending("addUser TextBox owner")
	}
	return b.TextBoxes.control(control)
}

func (b *linkDesktopAddUserControlBridge) dropdown(control *linkDesktopControlRuntime) (*linkDesktopDropDownStateBinding, error) {
	if err := b.registered(control); err != nil {
		return nil, err
	}
	if b.Dropdowns == nil || b.Dropdowns.Dispatch != b.Page.Owner {
		return nil, linkDesktopStateObjectPending("addUser DropDownList owner")
	}
	return b.Dropdowns.control(control)
}

func (b *linkDesktopAddUserControlBridge) editor(control *linkDesktopControlRuntime) (*linkDesktopFreeTextBoxStateBinding, error) {
	if err := b.registered(control); err != nil {
		return nil, err
	}
	current := b.Editors[control]
	if current == nil || current.Control != control.Life.Loading.Node.Control || current.ID == nil {
		return nil, linkDesktopStateObjectPending("addUser same Control FreeTextBox state binding")
	}
	return current, nil
}

func (b *linkDesktopAddUserControlBridge) textField(control *linkDesktopControlRuntime) (any, error) {
	if control == nil {
		return nil, nil
	}
	if _, err := b.textBox(control); err != nil {
		return nil, err
	}
	return control, nil
}

// Overlay only original title/pub/editor fields and their setters. Dropdown
// data-binding and item adapters are supplied by the same-Page host separately.
func (b *linkDesktopAddUserControlBridge) pageControls(p auth.LinkDesktopAddUserPageControls) auth.LinkDesktopAddUserPageControls {
	p.Title = func() (any, error) { return b.textField(b.Title) }
	p.URL = func() (any, error) { return b.textField(b.URL) }
	p.Editor = func() (any, error) {
		if b.Editor == nil {
			return nil, nil
		}
		if _, err := b.editor(b.Editor); err != nil {
			return nil, err
		}
		return b.Editor, nil
	}
	p.SetText = func(value any, text legacy.Text) error {
		if linkDesktopControlStateNull(value) {
			return &auth.LinkDesktopAddUserSaveException{TypeName: "System.NullReferenceException", Stage: "addUser control.set_Text"}
		}
		control, ok := value.(*linkDesktopControlRuntime)
		if !ok {
			return linkDesktopStateObjectPending("addUser original Text setter receiver type")
		}
		if b.Editors[control] != nil {
			current, err := b.editor(control)
			if err != nil {
				return err
			}
			return current.setText(text)
		}
		current, err := b.textBox(control)
		if err != nil {
			return err
		}
		return current.setText(text)
	}
	return p
}

func (b *linkDesktopAddUserControlBridge) saveTextControl(control *linkDesktopControlRuntime) (*auth.LinkDesktopAddUserTextControl, error) {
	if control == nil {
		return nil, nil
	}
	current, err := b.textBox(control)
	if err != nil {
		return nil, err
	}
	return &auth.LinkDesktopAddUserTextControl{Text: current.text}, nil
}

// Retain the original storage/model/session/response steps, replacing only
// their control leaves. The sealed storage adapter's EditorControl uses the
// earlier local FTB model, so it cannot serve this shared-StateBag editor.
func (b *linkDesktopAddUserControlBridge) saveSteps(p auth.LinkDesktopAddUserSaveSteps) auth.LinkDesktopAddUserSaveSteps {
	p.TitleControl = func() (*auth.LinkDesktopAddUserTextControl, error) { return b.saveTextControl(b.Title) }
	p.URLControl = func() (*auth.LinkDesktopAddUserTextControl, error) { return b.saveTextControl(b.URL) }
	p.CategoryControl = func() (*auth.LinkDesktopAddUserCategoryControl, error) {
		if b.Category == nil {
			return nil, nil
		}
		current, err := b.dropdown(b.Category)
		if err != nil {
			return nil, err
		}
		return &auth.LinkDesktopAddUserCategoryControl{SelectedValue: current.selectedValue}, nil
	}
	p.EditorControl = func() (*auth.LinkDesktopAddUserTextControl, error) {
		if b.Editor == nil {
			return nil, nil
		}
		current, err := b.editor(b.Editor)
		if err != nil {
			return nil, err
		}
		return &auth.LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) {
			return current.text(b.EditorText)
		}}, nil
	}
	return p
}
