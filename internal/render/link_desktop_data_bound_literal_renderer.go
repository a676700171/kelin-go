package render

import "kelin-go/internal/legacy"

// Fields expose the actual string[] objects, not cloned slices. Array access,
// StringBuilder and Control/state ownership remain real runtime adapters.
type LinkDesktopDataBoundLiteralRenderSteps struct {
	Control, Writer       any
	StaticLiteralsField   func(control any) (any, error)
	DataBoundLiteralField func(control any) (any, error)
	ArrayLength           func(array any) (int32, error)
	StringElement         func(array any, index int32) (legacy.Text, error)
	NewStringBuilder      func() (any, error)
	BuilderAppend         func(builder any, value legacy.Text) (any, error)
	BuilderToString       func(builder any) (legacy.Text, error)
	WriteText             func(writer any, value legacy.Text) error
}

func linkDesktopDataBoundLiteralPending(stage string) error {
	return linkDesktopStandardControlPending("DataBoundLiteralControl " + stage)
}
func (p LinkDesktopDataBoundLiteralRenderSteps) array(bound bool) (any, error) {
	if bound {
		if p.DataBoundLiteralField == nil {
			return nil, linkDesktopDataBoundLiteralPending("ldfld _dataBoundLiteral")
		}
		return p.DataBoundLiteralField(p.Control)
	}
	if p.StaticLiteralsField == nil {
		return nil, linkDesktopDataBoundLiteralPending("ldfld _staticLiterals")
	}
	return p.StaticLiteralsField(p.Control)
}
func (p LinkDesktopDataBoundLiteralRenderSteps) length(bound bool) (int32, error) {
	array, err := p.array(bound)
	if err != nil {
		return 0, err
	}
	if p.ArrayLength == nil {
		return 0, linkDesktopDataBoundLiteralPending("ldlen String[]")
	}
	return p.ArrayLength(array)
}
func (p LinkDesktopDataBoundLiteralRenderSteps) item(bound bool, index int32) (legacy.Text, error) {
	array, err := p.array(bound)
	if err != nil {
		return nil, err
	}
	if p.StringElement == nil {
		return nil, linkDesktopDataBoundLiteralPending("ldelem.ref String[]")
	}
	return p.StringElement(array, index)
}

// Both bodies capture the bound LENGTH once, but reread static field/length at
// every loop check. A nonnull item gate rereads BOTH the field and item to emit.
// Empty is nonnull; a second read that becomes null is still passed to emit.
func (p LinkDesktopDataBoundLiteralRenderSteps) visit(emit func(legacy.Text) error) error {
	boundLength, err := p.length(true)
	if err != nil {
		return err
	}
	for index := int32(0); ; index++ {
		staticLength, err := p.length(false)
		if err != nil {
			return err
		}
		if index >= staticLength {
			return nil
		}
		static, err := p.item(false, index)
		if err != nil {
			return err
		}
		if static != nil {
			static, err = p.item(false, index)
			if err != nil {
				return err
			}
			if err := emit(static); err != nil {
				return err
			}
		}
		if index < boundLength {
			bound, err := p.item(true, index)
			if err != nil {
				return err
			}
			if bound != nil {
				bound, err = p.item(true, index)
				if err != nil {
					return err
				}
				if err := emit(bound); err != nil {
					return err
				}
			}
		}
	}
}

// get_Text RVA869936/95 bytes allocates a parameterless builder BEFORE reading
// bound length. Append returns are discarded; ToString uses the original builder.
func ReadLinkDesktopDataBoundLiteralText(p LinkDesktopDataBoundLiteralRenderSteps) (legacy.Text, error) {
	if p.NewStringBuilder == nil {
		return nil, linkDesktopDataBoundLiteralPending("new StringBuilder()")
	}
	builder, err := p.NewStringBuilder()
	if err != nil {
		return nil, err
	}
	err = p.visit(func(value legacy.Text) error {
		if p.BuilderAppend == nil {
			return linkDesktopDataBoundLiteralPending("StringBuilder.Append(string)")
		}
		_, err := p.BuilderAppend(builder, value)
		return err
	})
	if err != nil {
		return nil, err
	}
	if p.BuilderToString == nil {
		return nil, linkDesktopDataBoundLiteralPending("virtual builder.ToString")
	}
	return p.BuilderToString(builder)
}

// Render RVA870096/81 bytes directly streams raw values to TextWriter.Write;
// it does not call Text, encode, build a buffer, Dispose or roll back output.
func RenderLinkDesktopDataBoundLiteral(p LinkDesktopDataBoundLiteralRenderSteps) error {
	return p.visit(func(value legacy.Text) error {
		if p.WriteText == nil {
			return linkDesktopDataBoundLiteralPending("TextWriter.Write(string)")
		}
		return p.WriteText(p.Writer, value)
	})
}

func LinkDesktopDataBoundLiteralTextReader(p LinkDesktopDataBoundLiteralRenderSteps) func(any) (legacy.Text, error) {
	return func(control any) (legacy.Text, error) {
		steps := p
		steps.Control = control
		return ReadLinkDesktopDataBoundLiteralText(steps)
	}
}
func LinkDesktopDataBoundLiteralRenderer(p LinkDesktopDataBoundLiteralRenderSteps) func(any, any) error {
	return func(control, writer any) error {
		steps := p
		steps.Control, steps.Writer = control, writer
		return RenderLinkDesktopDataBoundLiteral(steps)
	}
}

// Only replace the data-bound Text callback; casts, Controls reads, InnerHtml
// virtual dispatch, literal Text, decoder and resource/exception providers stay.
func LinkDesktopHtmlContentDataBoundLiteralSteps(p LinkDesktopHtmlContentRenderSteps, h LinkDesktopDataBoundLiteralRenderSteps) LinkDesktopHtmlContentRenderSteps {
	p.DataBoundLiteralText = LinkDesktopDataBoundLiteralTextReader(h)
	return p
}
func LinkDesktopDataBoundLiteralHtmlWriterSteps(p LinkDesktopDataBoundLiteralRenderSteps) LinkDesktopDataBoundLiteralRenderSteps {
	p.WriteText = func(writer any, value legacy.Text) error {
		w, err := linkDesktopHtmlWriterTarget(writer)
		if err != nil {
			return err
		}
		return w.WriteText(value)
	}
	return p
}
