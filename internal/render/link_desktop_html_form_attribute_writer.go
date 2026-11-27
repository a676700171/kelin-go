package render

import "kelin-go/internal/legacy"

// Saved HtmlTextWriter.IsValidFormAttribute RVA830039/2 IL bytes. This is an
// explicit base body, not virtual dispatch or a guessed default for descendants.
func (w *LinkDesktopHtmlTextWriter) BaseIsValidFormAttribute(name legacy.Text) (bool, error) {
	return true, nil
}

type LinkDesktopHtmlFormAttributeWriterDispatch func(writer *LinkDesktopHtmlTextWriter, name legacy.Text) (bool, error)

// Only fill a missing virtual slot. The host may explicitly select an inherited
// base body for a descendant; unresolved descendants must not silently allow all.
func LinkDesktopHtmlFormAttributeWriterSteps(p LinkDesktopHtmlFormAttributesSteps, dispatch LinkDesktopHtmlFormAttributeWriterDispatch) LinkDesktopHtmlFormAttributesSteps {
	if p.IsValidFormAttribute == nil {
		p.IsValidFormAttribute = func(writer any, name legacy.Text) (bool, error) {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return false, err
			}
			if dispatch != nil {
				return dispatch(w, name)
			}
			if w.isDescendant {
				return false, linkDesktopHtmlFormAttributesPending("resolved descendant HtmlTextWriter.IsValidFormAttribute")
			}
			return w.BaseIsValidFormAttribute(name)
		}
	}
	return p
}

// Xhtml writer fields, Hashtable lookup/comparer and CLR casts remain actual
// host objects. No hardcoded attribute allowlist or bool unboxing is used.
type LinkDesktopXhtmlFormAttributeWriterSteps struct {
	Writer                         any
	ElementSpecificAttributesField func(writer any) (any, error)
	HashtableItem                  func(table any, key legacy.Text) (any, error)
	CastHashtable                  func(value any) (any, error)
}

// XhtmlTextWriter.IsValidFormAttribute RVA967192/41 bytes, no finally:
// raw field -> table["form"] -> cast -> null gate -> form[name] != null.
func ReadLinkDesktopXhtmlFormAttribute(p LinkDesktopXhtmlFormAttributeWriterSteps, name legacy.Text) (bool, error) {
	if p.ElementSpecificAttributesField == nil {
		return false, linkDesktopHtmlFormAttributesPending("ldfld XhtmlTextWriter._elementSpecificAttributes")
	}
	table, err := p.ElementSpecificAttributesField(p.Writer)
	if err != nil {
		return false, err
	}
	if p.HashtableItem == nil {
		return false, linkDesktopHtmlFormAttributesPending("Hashtable.get_Item(form)")
	}
	value, err := p.HashtableItem(table, legacy.TextFromString("form"))
	if err != nil {
		return false, err
	}
	if p.CastHashtable == nil {
		return false, linkDesktopHtmlFormAttributesPending("castclass Hashtable")
	}
	form, err := p.CastHashtable(value)
	if err != nil {
		return false, err
	}
	if form == nil {
		return false, nil
	}
	value, err = p.HashtableItem(form, name)
	if err != nil {
		return false, err
	}
	return value != nil, nil
}

// Use only after actual runtime slot resolution selects the Xhtml override.
// Every call rereads the field, table, cast and attribute with the actual writer.
func LinkDesktopXhtmlFormAttributeWriterDispatcher(template LinkDesktopXhtmlFormAttributeWriterSteps) LinkDesktopHtmlFormAttributeWriterDispatch {
	return func(writer *LinkDesktopHtmlTextWriter, name legacy.Text) (bool, error) {
		steps := template
		steps.Writer = writer
		return ReadLinkDesktopXhtmlFormAttribute(steps, name)
	}
}
