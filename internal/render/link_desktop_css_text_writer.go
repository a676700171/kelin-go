package render

import "kelin-go/internal/legacy"

// One registry owner represents CssTextWriter's own static fields. It is not
// HtmlTextWriter's table, nor a Go map substitution for CLR Hashtable identity.
type LinkDesktopCssStyleRegistryHost struct {
	NewHashtable     func(int32) (any, error)
	InvariantCulture func() (any, error)
	LowerWithCulture func(legacy.Text, any) (legacy.Text, error)
	BoxStyle         func(int32) (any, error)
	HashtableAdd     func(table, key, value any) error
	HashtableItem    func(table, key any) (any, error)
	UnboxStyle       func(any) (int32, error)
}
type LinkDesktopCssAttributeInformation struct {
	Name          legacy.Text
	Encode, IsURL bool
}
type LinkDesktopCssStyleRegistry struct {
	Host  LinkDesktopCssStyleRegistryHost
	Table any
	Names []LinkDesktopCssAttributeInformation
}

func linkDesktopCssTextWriterPending(stage string) error {
	return linkDesktopStandardControlPending("CssTextWriter " + stage)
}

// Explicit local initialization reproduces the saved cctor's assignments. The
// CLR's once-only type-initialization lock/failure cache stays with the host.
func InitializeLinkDesktopCssStyleRegistry(r *LinkDesktopCssStyleRegistry) error {
	if r == nil {
		return linkDesktopCssTextWriterPending("registry owner")
	}
	if r.Host.NewHashtable == nil {
		return linkDesktopCssTextWriterPending("new Hashtable(43)")
	}
	table, err := r.Host.NewHashtable(43)
	if err != nil {
		return err
	}
	r.Table = table
	r.Names = make([]LinkDesktopCssAttributeInformation, 43)
	for _, entry := range linkDesktopCssStyleRegistrations {
		if err := r.Register(entry.nameText(), entry.key, entry.encode, entry.isURL); err != nil {
			return err
		}
	}
	return nil
}
func (r *LinkDesktopCssStyleRegistry) lower(name legacy.Text) (legacy.Text, error) {
	if r.Host.InvariantCulture == nil {
		return nil, linkDesktopCssTextWriterPending("InvariantCulture")
	}
	culture, err := r.Host.InvariantCulture()
	if err != nil {
		return nil, err
	}
	if r.Host.LowerWithCulture == nil {
		return nil, linkDesktopCssTextWriterPending("String.ToLower(culture)")
	}
	return r.Host.LowerWithCulture(name, culture)
}
func (r *LinkDesktopCssStyleRegistry) RegisterPlain(name legacy.Text, key int32) error {
	return r.Register(name, key, false, false)
}
func (r *LinkDesktopCssStyleRegistry) RegisterEncoded(name legacy.Text, key int32, encode bool) error {
	return r.Register(name, key, encode, false)
}
func (r *LinkDesktopCssStyleRegistry) Register(name legacy.Text, key int32, encode, isURL bool) error {
	lower, err := r.lower(name)
	if err != nil {
		return err
	}
	table := r.Table
	if r.Host.BoxStyle == nil {
		return linkDesktopCssTextWriterPending("box HtmlTextWriterStyle")
	}
	boxed, err := r.Host.BoxStyle(key)
	if err != nil {
		return err
	}
	if r.Host.HashtableAdd == nil {
		return linkDesktopCssTextWriterPending("Hashtable.Add")
	}
	if err := r.Host.HashtableAdd(table, lower, boxed); err != nil {
		return err
	}
	if r.Names == nil {
		return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	// The original check has no lower bound: a negative key fails AFTER Add.
	if key >= int32(len(r.Names)) {
		return nil
	}
	if key < 0 {
		return linkDesktopHtmlWriterIndexError()
	}
	r.Names[key] = LinkDesktopCssAttributeInformation{Name: name, Encode: encode, IsURL: isURL}
	return nil
}
func (r *LinkDesktopCssStyleRegistry) GetStyleKey(name legacy.Text) (int32, error) {
	if len(name) == 0 {
		return -1, nil
	}
	table := r.Table // captured before culture/lower callbacks
	lower, err := r.lower(name)
	if err != nil {
		return -1, err
	}
	if r.Host.HashtableItem == nil {
		return -1, linkDesktopCssTextWriterPending("Hashtable.get_Item")
	}
	value, err := r.Host.HashtableItem(table, lower)
	if err != nil {
		return -1, err
	}
	if value == nil {
		return -1, nil
	}
	if r.Host.UnboxStyle == nil {
		return -1, linkDesktopCssTextWriterPending("unbox.any HtmlTextWriterStyle")
	}
	return r.Host.UnboxStyle(value)
}
func (r *LinkDesktopCssStyleRegistry) GetStyleName(key int32) (legacy.Text, error) {
	if key < 0 {
		return legacy.Text{}, nil
	}
	if r.Names == nil {
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if key >= int32(len(r.Names)) {
		return legacy.Text{}, nil
	}
	return r.Names[key].Name, nil
}
func (r *LinkDesktopCssStyleRegistry) IsStyleEncoded(key int32) (bool, error) {
	if key < 0 {
		return true, nil
	}
	if r.Names == nil {
		return false, &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
	}
	if key >= int32(len(r.Names)) {
		return true, nil
	}
	return r.Names[key].Encode, nil
}

type LinkDesktopCssTextWriterHost struct {
	TextWriterConstruct func() error
	Encoding            func(inner any) (any, error)
	NewLine             func(inner any) (legacy.Text, error)
	// Output supplies exact TextWriter overloads/null behavior and CLR URL ops.
	Output LinkDesktopHtmlTextWriterHost
}
type LinkDesktopCssTextWriter struct {
	Host     LinkDesktopCssTextWriterHost
	Registry *LinkDesktopCssStyleRegistry
	writer   any
}

func NewLinkDesktopCssTextWriter(h LinkDesktopCssTextWriterHost, r *LinkDesktopCssStyleRegistry, inner any) (*LinkDesktopCssTextWriter, error) {
	if h.TextWriterConstruct == nil {
		return nil, linkDesktopCssTextWriterPending("TextWriter..ctor")
	}
	if err := h.TextWriterConstruct(); err != nil {
		return nil, err
	}
	return &LinkDesktopCssTextWriter{Host: h, Registry: r, writer: inner}, nil
}
func (w *LinkDesktopCssTextWriter) sink(inner any, method, sig string, args ...any) error {
	if w.Host.Output.Sink == nil {
		return linkDesktopCssTextWriterPending("TextWriter." + method + " sig=" + sig)
	}
	return w.Host.Output.Sink(inner, method, sig, args...)
}
func (w *LinkDesktopCssTextWriter) GetEncoding() (any, error) {
	if w.Host.Encoding == nil {
		return nil, linkDesktopCssTextWriterPending("TextWriter.get_Encoding")
	}
	return w.Host.Encoding(w.writer)
}
func (w *LinkDesktopCssTextWriter) GetNewLine() (legacy.Text, error) {
	if w.Host.NewLine == nil {
		return nil, linkDesktopCssTextWriterPending("TextWriter.get_NewLine")
	}
	return w.Host.NewLine(w.writer)
}
func (w *LinkDesktopCssTextWriter) SetNewLine(value legacy.Text) error {
	return w.sink(w.writer, "set_NewLine", "2001010E", value)
}
func (w *LinkDesktopCssTextWriter) Close() error { return w.sink(w.writer, "Close", "200001") }
func (w *LinkDesktopCssTextWriter) Flush() error { return w.sink(w.writer, "Flush", "200001") }

// One dispatcher preserves all 28 saved Write/WriteLine overload signatures.
// It does not format, flatten arrays, convert numbers, or synthesize newlines.
func (w *LinkDesktopCssTextWriter) Forward(method, sig string, args ...any) error {
	if !linkDesktopCssTextWriterForwards[method+":"+sig] {
		return linkDesktopCssTextWriterPending("unobserved forwarding " + method + " sig=" + sig)
	}
	return w.sink(w.writer, method, sig, args...)
}
func (w *LinkDesktopCssTextWriter) WriteNamedAttribute(name, value legacy.Text) error {
	inner := w.writer
	if w.Registry == nil {
		return linkDesktopCssTextWriterPending("style registry")
	}
	key, err := w.Registry.GetStyleKey(name)
	if err != nil {
		return err
	}
	return WriteLinkDesktopCssAttribute(w.Registry, w.Host.Output, inner, key, name, value)
}
func (w *LinkDesktopCssTextWriter) WriteAttribute(key int32, value legacy.Text) error {
	inner := w.writer
	if w.Registry == nil {
		return linkDesktopCssTextWriterPending("style registry")
	}
	name, err := w.Registry.GetStyleName(key)
	if err != nil {
		return err
	}
	return WriteLinkDesktopCssAttribute(w.Registry, w.Host.Output, inner, key, name, value)
}
func (w *LinkDesktopCssTextWriter) WriteBeginCssRule(selector legacy.Text) error {
	if err := w.sink(w.writer, "Write", "2001010E", selector); err != nil {
		return err
	}
	return w.sink(w.writer, "Write", "2001010E", legacy.TextFromString(" { "))
}
func (w *LinkDesktopCssTextWriter) WriteEndCssRule() error {
	return w.sink(w.writer, "WriteLine", "2001010E", legacy.TextFromString(" }"))
}

type LinkDesktopCssRenderStyle struct {
	Key         int32
	Name, Value legacy.Text
}

// Replace only the three writer callbacks; preserve the caller's StringWriter,
// dictionaries, Regex and state operations without introducing a new owner.
func LinkDesktopCssStyleCollectionWriterHost(p LinkDesktopCssStyleCollectionHost, h LinkDesktopCssTextWriterHost, r *LinkDesktopCssStyleRegistry) LinkDesktopCssStyleCollectionHost {
	p.NewCssTextWriter = func(inner any) (any, error) {
		return NewLinkDesktopCssTextWriter(h, r, inner)
	}
	p.CssWriteNamedAttribute = func(writer any, name, value legacy.Text) error {
		w, ok := writer.(*LinkDesktopCssTextWriter)
		if !ok || w == nil {
			return linkDesktopCssTextWriterPending("collection writer binding")
		}
		return w.WriteNamedAttribute(name, value)
	}
	p.CssWriteStyleAttribute = func(writer any, key int32, value legacy.Text) error {
		w, ok := writer.(*LinkDesktopCssTextWriter)
		if !ok || w == nil {
			return linkDesktopCssTextWriterPending("collection writer binding")
		}
		return w.WriteAttribute(key, value)
	}
	return p
}

// The private static writer never applies AttributeInformation.encode. It
// writes name and colon before the unchecked isUrl array access.
func WriteLinkDesktopCssAttribute(r *LinkDesktopCssStyleRegistry, h LinkDesktopHtmlTextWriterHost, inner any, key int32, name, value legacy.Text) error {
	proxy := &LinkDesktopHtmlTextWriter{Host: h}
	if err := proxy.sink(inner, "Write", "2001010E", name); err != nil {
		return err
	}
	if err := proxy.sink(inner, "Write", "20010103", uint16(':')); err != nil {
		return err
	}
	isURL := false
	if key != -1 {
		if r == nil {
			return linkDesktopCssTextWriterPending("style registry")
		}
		if r.Names == nil {
			return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		if key < 0 || key >= int32(len(r.Names)) {
			return linkDesktopHtmlWriterIndexError()
		}
		isURL = r.Names[key].IsURL
	}
	if isURL {
		// This exact existing helper is the saved CssTextWriter.WriteUrlAttribute
		// algorithm; the proxy creates no CLR object or constructor side effects.
		if err := proxy.WriteCSSURL(inner, value); err != nil {
			return err
		}
	} else if err := proxy.sink(inner, "Write", "2001010E", value); err != nil {
		return err
	}
	return proxy.sink(inner, "Write", "20010103", uint16(';'))
}
func WriteLinkDesktopCssAttributes(r *LinkDesktopCssStyleRegistry, h LinkDesktopHtmlTextWriterHost, inner any, styles []LinkDesktopCssRenderStyle, count int32) error {
	for i := int32(0); i < count; i++ {
		if styles == nil {
			return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		if i >= int32(len(styles)) {
			return linkDesktopHtmlWriterIndexError()
		}
		current := styles[i] // ldobj copies only this live array item
		if err := WriteLinkDesktopCssAttribute(r, h, inner, current.Key, current.Name, current.Value); err != nil {
			return err
		}
	}
	return nil
}

type linkDesktopCssStyleRegistration struct {
	name          string
	key           int32
	encode, isURL bool
}

func (r linkDesktopCssStyleRegistration) nameText() legacy.Text { return legacy.TextFromString(r.name) }

var linkDesktopCssStyleRegistrations = [...]linkDesktopCssStyleRegistration{
	{"background-color", 0, false, false},
	{"background-image", 1, true, true},
	{"border-collapse", 2, false, false},
	{"border-color", 3, false, false},
	{"border-style", 4, false, false},
	{"border-width", 5, false, false},
	{"color", 6, false, false},
	{"cursor", 16, false, false},
	{"direction", 17, false, false},
	{"display", 18, false, false},
	{"filter", 19, false, false},
	{"font-family", 7, true, false},
	{"font-size", 8, false, false},
	{"font-style", 9, false, false},
	{"font-variant", 20, false, false},
	{"font-weight", 10, false, false},
	{"height", 11, false, false},
	{"left", 21, false, false},
	{"list-style-image", 14, true, true},
	{"list-style-type", 15, false, false},
	{"margin", 22, false, false},
	{"margin-bottom", 23, false, false},
	{"margin-left", 24, false, false},
	{"margin-right", 25, false, false},
	{"margin-top", 26, false, false},
	{"overflow-x", 28, false, false},
	{"overflow-y", 29, false, false},
	{"overflow", 27, false, false},
	{"padding", 30, false, false},
	{"padding-bottom", 31, false, false},
	{"padding-left", 32, false, false},
	{"padding-right", 33, false, false},
	{"padding-top", 34, false, false},
	{"position", 35, false, false},
	{"text-align", 36, false, false},
	{"text-decoration", 12, false, false},
	{"text-overflow", 38, false, false},
	{"top", 39, false, false},
	{"vertical-align", 37, false, false},
	{"visibility", 40, false, false},
	{"width", 13, false, false},
	{"white-space", 41, false, false},
	{"z-index", 42, false, false},
}
var linkDesktopCssTextWriterForwards = map[string]bool{
	"Write:2001010E":           true,
	"Write:20010102":           true,
	"Write:20010103":           true,
	"Write:2001011D03":         true,
	"Write:2003011D030808":     true,
	"Write:2001010D":           true,
	"Write:2001010C":           true,
	"Write:20010108":           true,
	"Write:2001010A":           true,
	"Write:2001011C":           true,
	"Write:2002010E1C":         true,
	"Write:2003010E1C1C":       true,
	"Write:2002010E1D1C":       true,
	"WriteLine:2001010E":       true,
	"WriteLine:200001":         true,
	"WriteLine:20010102":       true,
	"WriteLine:20010103":       true,
	"WriteLine:2001011D03":     true,
	"WriteLine:2003011D030808": true,
	"WriteLine:2001010D":       true,
	"WriteLine:2001010C":       true,
	"WriteLine:20010108":       true,
	"WriteLine:2001010A":       true,
	"WriteLine:2001011C":       true,
	"WriteLine:2002010E1C":     true,
	"WriteLine:2003010E1C1C":   true,
	"WriteLine:2002010E1D1C":   true,
	"WriteLine:20010109":       true,
}
