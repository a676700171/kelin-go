package render

// CSS writes target the wrapped TextWriter itself. Reuse the existing typed
// dispatch so HtmlTextWriter's virtual Write slot, tabs and current inner survive.
// Non-write calls still require the actual host; never forward them to InnerWriter.
func LinkDesktopCssTextWriterOutputHost(p LinkDesktopCssTextWriterHost, h LinkDesktopHttpUtilityEncodingHost) LinkDesktopCssTextWriterHost {
	if h.TextWriterSink == nil {
		h.TextWriterSink = p.Output.Sink
	}
	p.Output.Sink = func(writer any, method, signature string, args ...any) error {
		if method == "Write" || method == "WriteLine" {
			return h.write(writer, method, signature, args...)
		}
		if h.TextWriterSink == nil {
			return linkDesktopCssTextWriterPending("host TextWriter." + method + " sig=" + signature)
		}
		return h.TextWriterSink(writer, method, signature, args...)
	}
	return p
}
