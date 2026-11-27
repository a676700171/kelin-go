package render

import "kelin-go/internal/legacy"

// Runtime wrappers choose the actual Head/Form child-rendering point and
// writer. No Response buffering, Control tree or Page state is fabricated here.
type LinkDesktopAddUserWriterSteps struct {
	Writer                                   any
	WriteText                                func(writer any, value legacy.Text) error
	Head                                     func(writer any, children func(any) error) error
	HtmlForm                                 func(writer any, children func(any) error) error
	Title, URL, Category, Editor, Save, Back func(writer any) error
	LoadPageTime                             func() (legacy.Text, error)
}

func (p LinkDesktopAddUserWriterSteps) write(writer any, value legacy.Text) error {
	if p.WriteText == nil {
		return linkDesktopStandardControlPending("addUser TextWriter.Write(string)")
	}
	// CLR strings are immutable; isolate the saved template and getter slices
	// from Go providers while preserving null versus a nonnull empty string.
	if value != nil {
		value = append(legacy.Text{}, value...)
	}
	return p.WriteText(writer, value)
}

// Stream the same pinned template program as the buffered SOURCE API. Host
// callbacks retain all output/registration/state effects if a later call fails.
// This does not claim compiled ASPX child-tree or Response flush equivalence.
func RenderLinkDesktopAddUserToWriter(page LinkDesktopAddUserPage, p LinkDesktopAddUserWriterSteps) error {
	if linkDesktopAddUserPartsError != nil {
		return linkDesktopAddUserPartsError
	}
	parts := linkDesktopAddUserParts
	if err := p.write(p.Writer, parts.beforeHead); err != nil {
		return err
	}
	if p.Head == nil {
		return linkDesktopStandardControlPending("addUser HtmlHead renderer")
	}
	if err := p.Head(p.Writer, func(writer any) error {
		return p.write(writer, parts.headBody)
	}); err != nil {
		return err
	}
	if err := p.write(p.Writer, parts.betweenHeadForm); err != nil {
		return err
	}
	if p.HtmlForm == nil {
		return linkDesktopStandardControlPending("addUser HtmlForm renderer")
	}
	if err := p.HtmlForm(p.Writer, func(writer any) error {
		callbacks := []func(any) error{p.Title, p.URL, p.Category, p.Editor, p.Save, p.Back}
		names := []string{"tb_title", "tb_pub", "ddl_type", "FreeTextBox1", "bt_ok", "Button1"}
		for index, render := range callbacks {
			if err := p.write(writer, parts.body.literals[index]); err != nil {
				return err
			}
			if render == nil {
				return linkDesktopStandardControlPending("addUser " + names[index] + " renderer")
			}
			if err := render(writer); err != nil {
				return err
			}
		}
		if err := p.write(writer, parts.body.literals[6]); err != nil {
			return err
		}
		value := page.LoadPageTime
		if p.LoadPageTime != nil {
			var err error
			value, err = p.LoadPageTime()
			if err != nil {
				return err
			}
		}
		if err := p.write(writer, value); err != nil {
			return err
		}
		return p.write(writer, parts.body.literals[7])
	}); err != nil {
		return err
	}
	return p.write(p.Writer, parts.afterForm)
}

// Explicit concrete writer binding only; no Head/Form/Control virtual provider
// is replaced. WriteText preserves raw UTF16 and uses the production overload.
func LinkDesktopAddUserHtmlWriterSteps(p LinkDesktopAddUserWriterSteps) LinkDesktopAddUserWriterSteps {
	p.WriteText = func(writer any, value legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.WriteText(value)
	}
	return p
}
