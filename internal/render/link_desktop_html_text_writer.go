package render

import "kelin-go/internal/legacy"

// This is the local HtmlTextWriter state machine, not a Page or a CLR host.
// The host supplies exact TextWriter overloads and Framework encoding helpers.
type LinkDesktopHtmlTextWriterHost struct {
	Sink                  func(inner any, method, signature string, arguments ...any) error
	AsHttpWriter          func(inner any) (any, error)
	LowerInvariant        func(legacy.Text) (legacy.Text, error)
	HtmlAttributeEncode   func(legacy.Text) (legacy.Text, error)
	HtmlAttributeEncodeTo func(value legacy.Text, inner any, internal bool) error
	HtmlEncodeTo          func(value legacy.Text, writer *LinkDesktopHtmlTextWriter) error
	IsUncSharePath        func(legacy.Text) (bool, error)
	UrlPathEncode         func(legacy.Text) (legacy.Text, error)
	CssStartsWith         func(value, prefix legacy.Text) (bool, error)
	CssEndsWith           func(value legacy.Text, suffix uint16) (bool, error)
	Trim                  func(legacy.Text) (legacy.Text, error)
	InvariantCharToString func(uint16) (legacy.Text, error)
	Resource              func(key string) (legacy.Text, error)
}

// Nil overrides execute the observed base implementation, not a guessed host.
// Overrides may call Base methods; reentrant field reads remain fresh.
type LinkDesktopHtmlTextWriterOverrides struct {
	Write                  func(w *LinkDesktopHtmlTextWriter, method, signature string, arguments ...any) error
	OutputTabs             func(*LinkDesktopHtmlTextWriter) error
	GetTagKey              func(*LinkDesktopHtmlTextWriter, legacy.Text) (int32, error)
	EncodeAttributeValue   func(*LinkDesktopHtmlTextWriter, int32, legacy.Text) (legacy.Text, error)
	AddAttribute           func(*LinkDesktopHtmlTextWriter, legacy.Text, legacy.Text, int32) error
	AddStyleAttribute      func(*LinkDesktopHtmlTextWriter, legacy.Text, legacy.Text, int32) error
	WriteAttribute         func(*LinkDesktopHtmlTextWriter, legacy.Text, legacy.Text, bool) error
	RenderBeginTag         func(*LinkDesktopHtmlTextWriter, int32) error
	FilterAttributes       func(*LinkDesktopHtmlTextWriter) error
	OnAttributeRender      func(*LinkDesktopHtmlTextWriter, legacy.Text, legacy.Text, int32) (bool, error)
	OnStyleAttributeRender func(*LinkDesktopHtmlTextWriter, legacy.Text, legacy.Text, int32) (bool, error)
	OnTagRender            func(*LinkDesktopHtmlTextWriter, legacy.Text, int32) (bool, error)
	RenderBeforeTag        func(*LinkDesktopHtmlTextWriter) (legacy.Text, error)
	RenderBeforeContent    func(*LinkDesktopHtmlTextWriter) (legacy.Text, error)
	RenderAfterTag         func(*LinkDesktopHtmlTextWriter) (legacy.Text, error)
	RenderAfterContent     func(*LinkDesktopHtmlTextWriter) (legacy.Text, error)
}

type LinkDesktopHtmlTextWriter struct {
	Host                                            LinkDesktopHtmlTextWriterHost
	Overrides                                       LinkDesktopHtmlTextWriterOverrides
	inner, httpWriter                               any
	tabString                                       legacy.Text
	indentLevel                                     int32
	tabsPending, isDescendant                       bool
	tagKey, tagIndex                                int32
	tagName                                         legacy.Text
	attrList                                        []linkDesktopHtmlWriterAttribute
	styleList                                       []linkDesktopHtmlWriterStyle
	endTags                                         []linkDesktopHtmlWriterEndTag
	attrCount, styleCount, endTagCount, inlineCount int32
}

type linkDesktopHtmlWriterAttribute struct {
	name, value   legacy.Text
	key           int32
	encode, isURL bool
}
type linkDesktopHtmlWriterStyle struct {
	name, value legacy.Text
	key         int32
}
type linkDesktopHtmlWriterEndTag struct {
	key  int32
	text legacy.Text
}
type linkDesktopHtmlWriterTagInfo struct {
	name string
	kind int32
}
type linkDesktopHtmlWriterAttributeInfo struct {
	name          string
	encode, isURL bool
}

// Parameter/resource fields are retained; no localized CLR message is invented.
type LinkDesktopHtmlTextWriterException struct {
	Kind, Parameter, Resource string
	Message                   legacy.Text
}

func (e *LinkDesktopHtmlTextWriterException) Error() string {
	return e.Kind + ": " + e.Parameter + e.Resource
}
func (e *LinkDesktopHtmlTextWriterException) CLRType() string { return "System." + e.Kind }

func linkDesktopHtmlWriterPending(stage string) error {
	return linkDesktopStandardControlPending("HtmlTextWriter " + stage)
}
func linkDesktopHtmlWriterIndexError() error {
	return &LinkDesktopHtmlTextWriterException{Kind: "IndexOutOfRangeException"}
}

// Creates the observed local field tail of ctor. CLR Layout/TextWriter base
// construction, invariant FormatProvider and runtime type identity are host work.
func NewLinkDesktopHtmlTextWriter(host LinkDesktopHtmlTextWriterHost, inner any, tabString legacy.Text, descendant bool) (*LinkDesktopHtmlTextWriter, error) {
	w := &LinkDesktopHtmlTextWriter{Host: host, inner: inner, tabString: tabString, isDescendant: descendant}
	if host.AsHttpWriter == nil {
		return w, linkDesktopHtmlWriterPending("isinst HttpWriter")
	}
	var err error
	w.httpWriter, err = host.AsHttpWriter(inner)
	return w, err
}
func (w *LinkDesktopHtmlTextWriter) InnerWriter() any { return w.inner }
func (w *LinkDesktopHtmlTextWriter) SetInnerWriter(inner any) error {
	w.inner = inner
	if w.Host.AsHttpWriter == nil {
		return linkDesktopHtmlWriterPending("isinst HttpWriter")
	}
	http, err := w.Host.AsHttpWriter(inner)
	if err != nil {
		return err
	}
	w.httpWriter = http
	return nil
}
func (w *LinkDesktopHtmlTextWriter) Indent() int32 { return w.indentLevel }
func (w *LinkDesktopHtmlTextWriter) SetIndent(value int32) {
	if value < 0 {
		value = 0
	}
	w.indentLevel = value
}
func (w *LinkDesktopHtmlTextWriter) TagKey() int32        { return w.tagKey }
func (w *LinkDesktopHtmlTextWriter) TagName() legacy.Text { return w.tagName }
func (w *LinkDesktopHtmlTextWriter) SetTagKey(value int32) error {
	w.tagIndex = value
	if value < 0 || value >= int32(len(linkDesktopHtmlWriterTags)) {
		return &LinkDesktopHtmlTextWriterException{Kind: "ArgumentOutOfRangeException", Parameter: "value"}
	}
	w.tagKey = value
	if value != 0 {
		w.tagName = legacy.TextFromString(linkDesktopHtmlWriterTags[w.tagIndex].name)
	}
	return nil
}
func (w *LinkDesktopHtmlTextWriter) SetTagName(value legacy.Text) error {
	w.tagName = value
	var key int32
	var err error
	if w.Overrides.GetTagKey != nil {
		key, err = w.Overrides.GetTagKey(w, w.tagName)
	} else {
		key, err = w.GetTagKey(w.tagName)
	}
	if err != nil {
		return err
	}
	w.tagKey = key
	w.tagIndex = w.tagKey
	return nil
}
func (w *LinkDesktopHtmlTextWriter) lower(value legacy.Text) (legacy.Text, error) {
	if w.Host.LowerInvariant == nil {
		return nil, linkDesktopHtmlWriterPending("InvariantCulture/String.ToLower")
	}
	return w.Host.LowerInvariant(value)
}
func linkDesktopHtmlWriterEqual(a, b legacy.Text) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func (w *LinkDesktopHtmlTextWriter) GetTagKey(name legacy.Text) (int32, error) {
	if len(name) == 0 {
		return 0, nil
	}
	key, err := w.lower(name)
	if err != nil {
		return 0, err
	}
	for i, info := range linkDesktopHtmlWriterTags {
		if linkDesktopHtmlWriterEqual(key, legacy.TextFromString(info.name)) {
			return int32(i), nil
		}
	}
	return 0, nil
}
func (w *LinkDesktopHtmlTextWriter) GetAttributeKey(name legacy.Text) (int32, error) {
	if len(name) == 0 {
		return -1, nil
	}
	key, err := w.lower(name)
	if err != nil {
		return -1, err
	}
	for i, info := range linkDesktopHtmlWriterAttributes {
		lookup := info.name
		if i == 45 {
			lookup = "_designerregion"
		}
		if linkDesktopHtmlWriterEqual(key, legacy.TextFromString(lookup)) {
			return int32(i), nil
		}
	}
	return -1, nil
}
func (w *LinkDesktopHtmlTextWriter) GetStyleKey(name legacy.Text) (int32, error) {
	if len(name) == 0 {
		return -1, nil
	}
	key, err := w.lower(name)
	if err != nil {
		return -1, err
	}
	for i, info := range linkDesktopHtmlWriterStyles {
		if linkDesktopHtmlWriterEqual(key, legacy.TextFromString(info.name)) {
			return int32(i), nil
		}
	}
	return -1, nil
}
func (w *LinkDesktopHtmlTextWriter) GetTagName(key int32) legacy.Text {
	if key < 0 || key >= int32(len(linkDesktopHtmlWriterTags)) {
		return legacy.Text{}
	}
	return legacy.TextFromString(linkDesktopHtmlWriterTags[key].name)
}
func (w *LinkDesktopHtmlTextWriter) GetAttributeName(key int32) legacy.Text {
	if key < 0 || key >= int32(len(linkDesktopHtmlWriterAttributes)) {
		return legacy.Text{}
	}
	return legacy.TextFromString(linkDesktopHtmlWriterAttributes[key].name)
}
func (w *LinkDesktopHtmlTextWriter) GetStyleName(key int32) legacy.Text {
	if key < 0 || key >= int32(len(linkDesktopHtmlWriterStyles)) {
		return legacy.Text{}
	}
	return legacy.TextFromString(linkDesktopHtmlWriterStyles[key].name)
}
func (w *LinkDesktopHtmlTextWriter) EncodeAttributeValue(value legacy.Text, encode bool) (legacy.Text, error) {
	if value == nil {
		return nil, nil
	}
	if !encode {
		return value, nil
	}
	if w.Host.HtmlAttributeEncode == nil {
		return nil, linkDesktopHtmlWriterPending("HttpUtility.HtmlAttributeEncode(string)")
	}
	return w.Host.HtmlAttributeEncode(value)
}
func (w *LinkDesktopHtmlTextWriter) BaseEncodeAttributeValue(key int32, value legacy.Text) (legacy.Text, error) {
	encode := true
	if key >= 0 && key < int32(len(linkDesktopHtmlWriterAttributes)) {
		encode = linkDesktopHtmlWriterAttributes[key].encode
	}
	return w.EncodeAttributeValue(value, encode)
}
func (w *LinkDesktopHtmlTextWriter) AddNamedAttribute(name, value legacy.Text) error {
	key, err := w.GetAttributeKey(name)
	if err != nil {
		return err
	}
	if w.Overrides.EncodeAttributeValue != nil {
		value, err = w.Overrides.EncodeAttributeValue(w, key, value)
	} else {
		value, err = w.BaseEncodeAttributeValue(key, value)
	}
	if err != nil {
		return err
	}
	return w.addNamedQueued(name, value, key)
}
func (w *LinkDesktopHtmlTextWriter) AddNamedEncodedAttribute(name, value legacy.Text, encode bool) error {
	value, err := w.EncodeAttributeValue(value, encode)
	if err != nil {
		return err
	}
	key, err := w.GetAttributeKey(name)
	if err != nil {
		return err
	}
	return w.addNamedQueued(name, value, key)
}
func (w *LinkDesktopHtmlTextWriter) addNamedQueued(name, value legacy.Text, key int32) error {
	if w.Overrides.AddAttribute != nil {
		return w.Overrides.AddAttribute(w, name, value, key)
	}
	return w.BaseAddNamedAttribute(name, value, key)
}
func (w *LinkDesktopHtmlTextWriter) BaseAddNamedAttribute(name, value legacy.Text, key int32) error {
	return w.queueAttribute(name, value, key, false, false)
}
func (w *LinkDesktopHtmlTextWriter) AddAttribute(key int32, value legacy.Text) error {
	if key < 0 || key >= int32(len(linkDesktopHtmlWriterAttributes)) {
		return nil
	}
	info := linkDesktopHtmlWriterAttributes[key]
	return w.queueAttribute(legacy.TextFromString(info.name), value, key, info.encode, info.isURL)
}
func (w *LinkDesktopHtmlTextWriter) AddEncodedAttribute(key int32, value legacy.Text, encode bool) error {
	if key < 0 || key >= int32(len(linkDesktopHtmlWriterAttributes)) {
		return nil
	}
	info := linkDesktopHtmlWriterAttributes[key]
	return w.queueAttribute(legacy.TextFromString(info.name), value, key, encode, info.isURL)
}
func (w *LinkDesktopHtmlTextWriter) queueAttribute(name, value legacy.Text, key int32, encode, isURL bool) error {
	if w.attrList == nil {
		w.attrList = make([]linkDesktopHtmlWriterAttribute, 20)
	} else if w.attrCount >= int32(len(w.attrList)) {
		next := make([]linkDesktopHtmlWriterAttribute, len(w.attrList)*2)
		copy(next, w.attrList)
		w.attrList = next
	}
	slot := linkDesktopHtmlWriterAttribute{name: name, value: value, key: key, encode: encode, isURL: isURL}
	if w.attrCount < 0 || w.attrCount >= int32(len(w.attrList)) {
		return linkDesktopHtmlWriterIndexError()
	}
	w.attrList[w.attrCount] = slot
	w.attrCount++
	return nil
}
func (w *LinkDesktopHtmlTextWriter) AddNamedStyleAttribute(name, value legacy.Text) error {
	key, err := w.GetStyleKey(name)
	if err != nil {
		return err
	}
	return w.addStyleQueued(name, value, key)
}
func (w *LinkDesktopHtmlTextWriter) AddStyleAttribute(key int32, value legacy.Text) error {
	return w.addStyleQueued(w.GetStyleName(key), value, key)
}
func (w *LinkDesktopHtmlTextWriter) addStyleQueued(name, value legacy.Text, key int32) error {
	if w.Overrides.AddStyleAttribute != nil {
		return w.Overrides.AddStyleAttribute(w, name, value, key)
	}
	return w.BaseAddStyleAttribute(name, value, key)
}
func (w *LinkDesktopHtmlTextWriter) BaseAddStyleAttribute(name, value legacy.Text, key int32) error {
	if w.styleList == nil {
		w.styleList = make([]linkDesktopHtmlWriterStyle, 20)
	} else if w.styleCount > int32(len(w.styleList)) {
		// Original IL uses ble, not blt: count == length does NOT grow.
		next := make([]linkDesktopHtmlWriterStyle, len(w.styleList)*2)
		copy(next, w.styleList)
		w.styleList = next
	}
	slot := linkDesktopHtmlWriterStyle{name: name, key: key}
	encoded := true
	if key >= 0 && key < int32(len(linkDesktopHtmlWriterStyles)) {
		encoded = linkDesktopHtmlWriterStyles[key].encode
	}
	if encoded {
		if w.Host.HtmlAttributeEncode == nil {
			return linkDesktopHtmlWriterPending("style HttpUtility.HtmlAttributeEncode(string)")
		}
		var err error
		value, err = w.Host.HtmlAttributeEncode(value)
		if err != nil {
			return err
		}
	}
	slot.value = value
	if w.styleCount < 0 || w.styleCount >= int32(len(w.styleList)) {
		return linkDesktopHtmlWriterIndexError()
	}
	w.styleList[w.styleCount] = slot
	w.styleCount++
	return nil
}
func (w *LinkDesktopHtmlTextWriter) sink(inner any, method, signature string, arguments ...any) error {
	if w.Host.Sink == nil {
		return linkDesktopHtmlWriterPending("inner TextWriter." + method + " sig=" + signature)
	}
	return w.Host.Sink(inner, method, signature, arguments...)
}
func (w *LinkDesktopHtmlTextWriter) innerText(value legacy.Text) error {
	return w.sink(w.inner, "Write", "2001010E", value)
}
func (w *LinkDesktopHtmlTextWriter) innerChar(value uint16) error {
	return w.sink(w.inner, "Write", "20010103", value)
}
func (w *LinkDesktopHtmlTextWriter) outputTabs() error {
	if w.Overrides.OutputTabs != nil {
		return w.Overrides.OutputTabs(w)
	}
	return w.BaseOutputTabs()
}
func (w *LinkDesktopHtmlTextWriter) BaseOutputTabs() error {
	if w.tabsPending {
		for i := int32(0); i < w.indentLevel; i++ {
			if err := w.innerText(w.tabString); err != nil {
				return err
			}
		}
		w.tabsPending = false
	}
	return nil
}
func (w *LinkDesktopHtmlTextWriter) virtualWrite(method, signature string, arguments ...any) error {
	if w.Overrides.Write != nil {
		return w.Overrides.Write(w, method, signature, arguments...)
	}
	return w.BaseWriteOverload(method, signature, arguments...)
}
func (w *LinkDesktopHtmlTextWriter) WriteOverload(method, signature string, arguments ...any) error {
	return w.virtualWrite(method, signature, arguments...)
}

// Signature and boxed argument identities come from the original call site.
// This also handles bool/char[]/slice/numeric/object/composite-format overloads.
func (w *LinkDesktopHtmlTextWriter) BaseWriteOverload(method, signature string, arguments ...any) error {
	if !linkDesktopHtmlWriterSupportedOverload(method, signature) {
		return linkDesktopHtmlWriterPending("unobserved TextWriter." + method + " sig=" + signature)
	}
	if !(method == "WriteLine" && signature == "200001") && w.tabsPending {
		if err := w.outputTabs(); err != nil {
			return err
		}
	}
	if err := w.sink(w.inner, method, signature, arguments...); err != nil {
		return err
	}
	if method == "WriteLine" {
		w.tabsPending = true
	}
	return nil
}
func linkDesktopHtmlWriterSupportedOverload(method, signature string) bool {
	if method != "Write" && method != "WriteLine" {
		return false
	}
	switch signature {
	case "2001010E", "20010102", "20010103", "2001011D03", "2003011D030808",
		"2001010D", "2001010C", "20010108", "2001010A", "2001011C",
		"2002010E1C", "2003010E1C1C", "2002010E1D1C":
		return true
	case "200001", "20010109":
		return method == "WriteLine"
	default:
		return false
	}
}
func (w *LinkDesktopHtmlTextWriter) WriteText(value legacy.Text) error {
	return w.virtualWrite("Write", "2001010E", value)
}
func (w *LinkDesktopHtmlTextWriter) WriteChar(value uint16) error {
	return w.virtualWrite("Write", "20010103", value)
}
func (w *LinkDesktopHtmlTextWriter) WriteLineText(value legacy.Text) error {
	return w.virtualWrite("WriteLine", "2001010E", value)
}
func (w *LinkDesktopHtmlTextWriter) WriteLine() error { return w.virtualWrite("WriteLine", "200001") }

func (w *LinkDesktopHtmlTextWriter) WriteBeginTag(name legacy.Text) error {
	if w.tabsPending {
		if err := w.outputTabs(); err != nil {
			return err
		}
	}
	if err := w.innerChar('<'); err != nil {
		return err
	}
	return w.innerText(name)
}
func (w *LinkDesktopHtmlTextWriter) WriteEndTag(name legacy.Text) error {
	if w.tabsPending {
		if err := w.outputTabs(); err != nil {
			return err
		}
	}
	if err := w.innerChar('<'); err != nil {
		return err
	}
	if err := w.innerChar('/'); err != nil {
		return err
	}
	if err := w.innerText(name); err != nil {
		return err
	}
	return w.innerChar('>')
}
func (w *LinkDesktopHtmlTextWriter) WriteAttribute(name, value legacy.Text) error {
	return w.WriteEncodedAttribute(name, value, false)
}
func (w *LinkDesktopHtmlTextWriter) WriteEncodedAttribute(name, value legacy.Text, encode bool) error {
	if w.Overrides.WriteAttribute != nil {
		return w.Overrides.WriteAttribute(w, name, value, encode)
	}
	return w.BaseWriteAttribute(name, value, encode)
}
func (w *LinkDesktopHtmlTextWriter) BaseWriteAttribute(name, value legacy.Text, encode bool) error {
	if err := w.innerChar(' '); err != nil {
		return err
	}
	if err := w.innerText(name); err != nil {
		return err
	}
	if value == nil {
		return nil
	}
	if err := w.innerText(legacy.TextFromString("=\"")); err != nil {
		return err
	}
	if encode {
		if err := w.WriteHtmlAttributeEncode(value); err != nil {
			return err
		}
	} else if err := w.innerText(value); err != nil {
		return err
	}
	return w.innerChar('"')
}
func (w *LinkDesktopHtmlTextWriter) WriteHtmlAttributeEncode(value legacy.Text) error {
	if w.Host.HtmlAttributeEncodeTo == nil {
		return linkDesktopHtmlWriterPending("HttpUtility.HtmlAttributeEncode[Internal](string,writer)")
	}
	if w.httpWriter == nil {
		return w.Host.HtmlAttributeEncodeTo(value, w.inner, false)
	}
	return w.Host.HtmlAttributeEncodeTo(value, w.httpWriter, true)
}
func (w *LinkDesktopHtmlTextWriter) WriteEncodedText(text legacy.Text) error {
	if text == nil {
		return &LinkDesktopHtmlTextWriterException{Kind: "ArgumentNullException", Parameter: "text"}
	}
	length := len(text)
	start := 0
	for start < length {
		pos := -1
		for i := start; i < length; i++ {
			if text[i] == 160 {
				pos = i
				break
			}
		}
		if pos < 0 {
			value := text
			if start != 0 {
				value = text[start:length]
			}
			if w.Host.HtmlEncodeTo == nil {
				return linkDesktopHtmlWriterPending("HttpUtility.HtmlEncode(string,this)")
			}
			if err := w.Host.HtmlEncodeTo(value, w); err != nil {
				return err
			}
			start = length
		} else {
			if pos > start {
				if w.Host.HtmlEncodeTo == nil {
					return linkDesktopHtmlWriterPending("HttpUtility.HtmlEncode(string,this)")
				}
				if err := w.Host.HtmlEncodeTo(text[start:pos], w); err != nil {
					return err
				}
			}
			if err := w.WriteText(legacy.TextFromString("&nbsp;")); err != nil {
				return err
			}
			start = pos + 1
		}
	}
	return nil
}
func (w *LinkDesktopHtmlTextWriter) EncodeURL(value legacy.Text) (legacy.Text, error) {
	if w.Host.IsUncSharePath == nil {
		return nil, linkDesktopHtmlWriterPending("UrlPath.IsUncSharePath")
	}
	unc, err := w.Host.IsUncSharePath(value)
	if err != nil {
		return nil, err
	}
	if unc {
		return value, nil
	}
	if w.Host.UrlPathEncode == nil {
		return nil, linkDesktopHtmlWriterPending("HttpUtility.UrlPathEncode")
	}
	return w.Host.UrlPathEncode(value)
}
func (w *LinkDesktopHtmlTextWriter) BaseFilterAttributes() error {
	kept := int32(0)
	for i := int32(0); i < w.styleCount; i++ {
		if i < 0 || i >= int32(len(w.styleList)) {
			return linkDesktopHtmlWriterIndexError()
		}
		item := w.styleList[i]
		ok := true
		var err error
		if w.Overrides.OnStyleAttributeRender != nil {
			ok, err = w.Overrides.OnStyleAttributeRender(w, item.name, item.value, item.key)
		}
		if err != nil {
			return err
		}
		if ok {
			if kept < 0 || kept >= int32(len(w.styleList)) {
				return linkDesktopHtmlWriterIndexError()
			}
			w.styleList[kept] = item
			kept++
		}
	}
	w.styleCount = kept
	kept = 0
	for i := int32(0); i < w.attrCount; i++ {
		if i < 0 || i >= int32(len(w.attrList)) {
			return linkDesktopHtmlWriterIndexError()
		}
		item := w.attrList[i]
		ok := true
		var err error
		if w.Overrides.OnAttributeRender != nil {
			ok, err = w.Overrides.OnAttributeRender(w, item.name, item.value, item.key)
		}
		if err != nil {
			return err
		}
		if ok {
			if kept < 0 || kept >= int32(len(w.attrList)) {
				return linkDesktopHtmlWriterIndexError()
			}
			w.attrList[kept] = item
			kept++
		}
	}
	w.attrCount = kept
	return nil
}
func (w *LinkDesktopHtmlTextWriter) PushEndTag(text legacy.Text) error {
	if w.endTags == nil {
		w.endTags = make([]linkDesktopHtmlWriterEndTag, 16)
	} else if w.endTagCount >= int32(len(w.endTags)) {
		next := make([]linkDesktopHtmlWriterEndTag, len(w.endTags)*2)
		copy(next, w.endTags)
		w.endTags = next
	}
	if w.endTagCount < 0 || w.endTagCount >= int32(len(w.endTags)) {
		return linkDesktopHtmlWriterIndexError()
	}
	w.endTags[w.endTagCount].key = w.tagKey
	w.endTags[w.endTagCount].text = text
	w.endTagCount++
	return nil
}
func (w *LinkDesktopHtmlTextWriter) PopEndTag() (legacy.Text, error) {
	if w.endTagCount <= 0 {
		if w.Host.Resource == nil {
			return nil, linkDesktopHtmlWriterPending("SR.GetString(HTMLTextWriterUnbalancedPop)")
		}
		msg, err := w.Host.Resource("HTMLTextWriterUnbalancedPop")
		if err != nil {
			return nil, err
		}
		return nil, &LinkDesktopHtmlTextWriterException{Kind: "InvalidOperationException", Resource: "HTMLTextWriterUnbalancedPop", Message: msg}
	}
	w.endTagCount--
	if w.endTagCount < 0 || w.endTagCount >= int32(len(w.endTags)) {
		return nil, linkDesktopHtmlWriterIndexError()
	}
	if err := w.SetTagKey(w.endTags[w.endTagCount].key); err != nil {
		return nil, err
	}
	return w.endTags[w.endTagCount].text, nil
}
func linkDesktopHtmlWriterConcat(a, b legacy.Text) legacy.Text {
	v := make(legacy.Text, 0, len(a)+len(b))
	v = append(v, a...)
	return append(v, b...)
}
func (w *LinkDesktopHtmlTextWriter) renderText(hook func(*LinkDesktopHtmlTextWriter) (legacy.Text, error)) (legacy.Text, error) {
	if hook == nil {
		return nil, nil
	}
	return hook(w)
}
func (w *LinkDesktopHtmlTextWriter) writeRenderText(text legacy.Text) error {
	if text == nil {
		return nil
	}
	if w.tabsPending {
		if err := w.outputTabs(); err != nil {
			return err
		}
	}
	return w.innerText(text)
}
func (w *LinkDesktopHtmlTextWriter) RenderNamedBeginTag(name legacy.Text) error {
	if err := w.SetTagName(name); err != nil {
		return err
	}
	return w.RenderBeginTag(w.tagKey)
}
func (w *LinkDesktopHtmlTextWriter) RenderBeginTag(key int32) error {
	if w.Overrides.RenderBeginTag != nil {
		return w.Overrides.RenderBeginTag(w, key)
	}
	return w.BaseRenderBeginTag(key)
}

// Original RVA835380/778 bytes. No finally: failures keep output, queue slots,
// stack consumption, tag fields and already changed indentation.
func (w *LinkDesktopHtmlTextWriter) BaseRenderBeginTag(key int32) error {
	if err := w.SetTagKey(key); err != nil {
		return err
	}
	render := true
	var err error
	if w.isDescendant {
		if w.Overrides.OnTagRender != nil {
			render, err = w.Overrides.OnTagRender(w, w.tagName, w.tagKey)
		}
		if err != nil {
			return err
		}
		if w.Overrides.FilterAttributes != nil {
			err = w.Overrides.FilterAttributes(w)
		} else {
			err = w.BaseFilterAttributes()
		}
		if err != nil {
			return err
		}
		before, err := w.renderText(w.Overrides.RenderBeforeTag)
		if err != nil {
			return err
		}
		if err := w.writeRenderText(before); err != nil {
			return err
		}
	}
	if w.tagIndex < 0 || w.tagIndex >= int32(len(linkDesktopHtmlWriterTags)) {
		return linkDesktopHtmlWriterIndexError()
	}
	info := linkDesktopHtmlWriterTags[w.tagIndex]
	kind := info.kind
	wantEnd := render && kind != 1
	var closing legacy.Text
	if wantEnd && w.tagIndex != 0 {
		closing = legacy.TextFromString("</" + info.name + ">")
	}
	if render {
		if w.tabsPending {
			if err := w.outputTabs(); err != nil {
				return err
			}
		}
		if err := w.innerChar('<'); err != nil {
			return err
		}
		if err := w.innerText(w.tagName); err != nil {
			return err
		}
		var styleText legacy.Text
		for i := int32(0); i < w.attrCount; i++ {
			if i < 0 || i >= int32(len(w.attrList)) {
				return linkDesktopHtmlWriterIndexError()
			}
			item := w.attrList[i]
			if item.key == 31 {
				styleText = item.value
				continue
			}
			if err := w.innerChar(' '); err != nil {
				return err
			}
			if err := w.innerText(item.name); err != nil {
				return err
			}
			if item.value == nil {
				continue
			}
			if err := w.innerText(legacy.TextFromString("=\"")); err != nil {
				return err
			}
			value := item.value
			if item.isURL && !(item.key == 16 && linkDesktopHtmlWriterStartsOrdinal(value, legacy.TextFromString("javascript:"))) {
				value, err = w.EncodeURL(value)
				if err != nil {
					return err
				}
			}
			if item.encode {
				if err := w.WriteHtmlAttributeEncode(value); err != nil {
					return err
				}
			} else if err := w.innerText(value); err != nil {
				return err
			}
			if err := w.innerChar('"'); err != nil {
				return err
			}
		}
		if w.styleCount > 0 || styleText != nil {
			if err := w.innerChar(' '); err != nil {
				return err
			}
			if err := w.innerText(legacy.TextFromString("style")); err != nil {
				return err
			}
			if err := w.innerText(legacy.TextFromString("=\"")); err != nil {
				return err
			}
			if err := w.WriteCSSAttributes(w.inner, w.styleList, w.styleCount); err != nil {
				return err
			}
			if styleText != nil {
				if err := w.innerText(styleText); err != nil {
					return err
				}
			}
			if err := w.innerChar('"'); err != nil {
				return err
			}
		}
		if kind == 1 {
			if err := w.innerText(legacy.TextFromString(" />")); err != nil {
				return err
			}
		} else if err := w.innerChar('>'); err != nil {
			return err
		}
	}
	before, err := w.renderText(w.Overrides.RenderBeforeContent)
	if err != nil {
		return err
	}
	if err := w.writeRenderText(before); err != nil {
		return err
	}
	if wantEnd {
		if kind == 0 {
			w.inlineCount++
		} else {
			if err := w.WriteLine(); err != nil {
				return err
			}
			w.SetIndent(w.Indent() + 1)
		}
		if closing == nil {
			name := w.tagName
			if w.Host.InvariantCharToString == nil {
				return linkDesktopHtmlWriterPending("InvariantCulture/Char.ToString")
			}
			end, err := w.Host.InvariantCharToString('>')
			if err != nil {
				return err
			}
			closing = linkDesktopHtmlWriterConcat(linkDesktopHtmlWriterConcat(legacy.TextFromString("</"), name), end)
		}
	}
	if w.isDescendant {
		after, err := w.renderText(w.Overrides.RenderAfterTag)
		if err != nil {
			return err
		}
		if after != nil {
			if closing == nil {
				closing = after
			} else {
				closing = linkDesktopHtmlWriterConcat(after, closing)
			}
		}
		after, err = w.renderText(w.Overrides.RenderAfterContent)
		if err != nil {
			return err
		}
		if after != nil {
			if closing == nil {
				closing = after
			} else {
				closing = linkDesktopHtmlWriterConcat(after, closing)
			}
		}
	}
	if err := w.PushEndTag(closing); err != nil {
		return err
	}
	w.attrCount = 0
	w.styleCount = 0
	return nil
}
func linkDesktopHtmlWriterStartsOrdinal(value, prefix legacy.Text) bool {
	if len(value) < len(prefix) {
		return false
	}
	return linkDesktopHtmlWriterEqual(value[:len(prefix)], prefix)
}
func (w *LinkDesktopHtmlTextWriter) RenderEndTag() error {
	end, err := w.PopEndTag()
	if err != nil || end == nil {
		return err
	}
	if w.tagIndex < 0 || w.tagIndex >= int32(len(linkDesktopHtmlWriterTags)) {
		return linkDesktopHtmlWriterIndexError()
	}
	if linkDesktopHtmlWriterTags[w.tagIndex].kind == 0 {
		w.inlineCount--
		return w.WriteText(end)
	}
	if err := w.WriteLine(); err != nil {
		return err
	}
	w.SetIndent(w.Indent() - 1)
	return w.WriteText(end)
}

// CSS captures the inner writer, list reference and count once at the static
// call. Each item is copied immediately before its write; Html fields are fresh
// only at the next HtmlTextWriter call site.
func (w *LinkDesktopHtmlTextWriter) WriteCSSAttributes(inner any, list []linkDesktopHtmlWriterStyle, count int32) error {
	for i := int32(0); i < count; i++ {
		if i < 0 || i >= int32(len(list)) {
			return linkDesktopHtmlWriterIndexError()
		}
		item := list[i]
		if err := w.WriteCSSAttribute(inner, item.key, item.name, item.value); err != nil {
			return err
		}
	}
	return nil
}
func (w *LinkDesktopHtmlTextWriter) WriteCSSAttribute(inner any, key int32, name, value legacy.Text) error {
	if err := w.sink(inner, "Write", "2001010E", name); err != nil {
		return err
	}
	if err := w.sink(inner, "Write", "20010103", uint16(':')); err != nil {
		return err
	}
	isURL := false
	if key != -1 {
		if key < 0 || key >= int32(len(linkDesktopHtmlWriterStyles)) {
			return linkDesktopHtmlWriterIndexError()
		}
		isURL = linkDesktopHtmlWriterStyles[key].isURL
	}
	if isURL {
		if err := w.WriteCSSURL(inner, value); err != nil {
			return err
		}
	} else if err := w.sink(inner, "Write", "2001010E", value); err != nil {
		return err
	}
	return w.sink(inner, "Write", "20010103", uint16(';'))
}
func (w *LinkDesktopHtmlTextWriter) WriteCSSURL(inner any, value legacy.Text) error {
	cached := value
	if w.Host.CssStartsWith == nil {
		return linkDesktopHtmlWriterPending("StringUtil.StringStartsWith")
	}
	starts, err := w.Host.CssStartsWith(value, legacy.TextFromString("url("))
	if err != nil {
		return err
	}
	if starts {
		if value == nil {
			return &LinkDesktopHtmlTextWriterException{Kind: "NullReferenceException"}
		}
		length := len(value) - 4
		if w.Host.CssEndsWith == nil {
			return linkDesktopHtmlWriterPending("StringUtil.StringEndsWith")
		}
		ends, err := w.Host.CssEndsWith(value, ')')
		if err != nil {
			return err
		}
		if ends {
			length--
		}
		if length < 0 || 4+length > len(value) {
			return &LinkDesktopHtmlTextWriterException{Kind: "ArgumentOutOfRangeException", Parameter: "length"}
		}
		if w.Host.Trim == nil {
			return linkDesktopHtmlWriterPending("CSS String.Trim")
		}
		cached, err = w.Host.Trim(value[4 : 4+length])
		if err != nil {
			return err
		}
	}
	if err := w.sink(inner, "Write", "2001010E", legacy.TextFromString("url(")); err != nil {
		return err
	}
	if w.Host.UrlPathEncode == nil {
		return linkDesktopHtmlWriterPending("CSS HttpUtility.UrlPathEncode")
	}
	cached, err = w.Host.UrlPathEncode(cached)
	if err != nil {
		return err
	}
	if err := w.sink(inner, "Write", "2001010E", cached); err != nil {
		return err
	}
	return w.sink(inner, "Write", "2001010E", legacy.TextFromString(")"))
}

func linkDesktopHtmlWriterTarget(writer any) (*LinkDesktopHtmlTextWriter, error) {
	w, ok := writer.(*LinkDesktopHtmlTextWriter)
	if !ok || w == nil {
		return nil, linkDesktopHtmlWriterPending("unbound standard-control writer")
	}
	return w, nil
}

// Bind the existing standard-control renderer to this concrete writer without
// changing its Control/Page/state callbacks. HtmlEncode is deliberately NOT
// WriteEncodedText: the former has no HtmlTextWriter NBSP splitting stage.
func LinkDesktopHtmlTextWriterStandardOutput() LinkDesktopStandardControlWriterSteps {
	return LinkDesktopStandardControlWriterSteps{
		AddAttribute: func(writer any, key int32, value legacy.Text) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.AddAttribute(key, value)
		},
		AddNamedAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.AddNamedEncodedAttribute(name, value, encode)
		},
		WriteBeginTag: func(writer any, name legacy.Text) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.WriteBeginTag(name)
		},
		WriteAttribute: func(writer any, name, value legacy.Text) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.WriteAttribute(name, value)
		},
		WriteEncodedAttribute: func(writer any, name, value legacy.Text, encode bool) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.WriteEncodedAttribute(name, value, encode)
		},
		WriteChar: func(writer any, value uint16) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.WriteChar(value)
		},
		HtmlEncode: func(value legacy.Text, writer any) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			if w.Host.HtmlEncodeTo == nil {
				return linkDesktopHtmlWriterPending("HttpUtility.HtmlEncode(string,this)")
			}
			return w.Host.HtmlEncodeTo(value, w)
		},
		WriteEndTag: func(writer any, name legacy.Text) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.WriteEndTag(name)
		},
		WriteLine: func(writer any) error {
			w, err := linkDesktopHtmlWriterTarget(writer)
			if err != nil {
				return err
			}
			return w.WriteLine()
		},
	}
}

// Literal registrations from System.Web cctors; neither cctor was executed.
var linkDesktopHtmlWriterTags = [...]linkDesktopHtmlWriterTagInfo{
	0:  {name: "", kind: 2},
	1:  {name: "a", kind: 0},
	2:  {name: "acronym", kind: 0},
	3:  {name: "address", kind: 2},
	4:  {name: "area", kind: 1},
	5:  {name: "b", kind: 0},
	6:  {name: "base", kind: 1},
	7:  {name: "basefont", kind: 1},
	8:  {name: "bdo", kind: 0},
	9:  {name: "bgsound", kind: 1},
	10: {name: "big", kind: 0},
	11: {name: "blockquote", kind: 2},
	12: {name: "body", kind: 2},
	13: {name: "br", kind: 2},
	14: {name: "button", kind: 0},
	15: {name: "caption", kind: 2},
	16: {name: "center", kind: 2},
	17: {name: "cite", kind: 0},
	18: {name: "code", kind: 0},
	19: {name: "col", kind: 1},
	20: {name: "colgroup", kind: 2},
	21: {name: "dd", kind: 0},
	22: {name: "del", kind: 0},
	23: {name: "dfn", kind: 0},
	24: {name: "dir", kind: 2},
	25: {name: "div", kind: 2},
	26: {name: "dl", kind: 2},
	27: {name: "dt", kind: 0},
	28: {name: "em", kind: 0},
	29: {name: "embed", kind: 1},
	30: {name: "fieldset", kind: 2},
	31: {name: "font", kind: 0},
	32: {name: "form", kind: 2},
	33: {name: "frame", kind: 1},
	34: {name: "frameset", kind: 2},
	35: {name: "h1", kind: 2},
	36: {name: "h2", kind: 2},
	37: {name: "h3", kind: 2},
	38: {name: "h4", kind: 2},
	39: {name: "h5", kind: 2},
	40: {name: "h6", kind: 2},
	41: {name: "head", kind: 2},
	42: {name: "hr", kind: 1},
	43: {name: "html", kind: 2},
	44: {name: "i", kind: 0},
	45: {name: "iframe", kind: 2},
	46: {name: "img", kind: 1},
	47: {name: "input", kind: 1},
	48: {name: "ins", kind: 0},
	49: {name: "isindex", kind: 1},
	50: {name: "kbd", kind: 0},
	51: {name: "label", kind: 0},
	52: {name: "legend", kind: 2},
	53: {name: "li", kind: 0},
	54: {name: "link", kind: 1},
	55: {name: "map", kind: 2},
	56: {name: "marquee", kind: 2},
	57: {name: "menu", kind: 2},
	58: {name: "meta", kind: 1},
	59: {name: "nobr", kind: 0},
	60: {name: "noframes", kind: 2},
	61: {name: "noscript", kind: 2},
	62: {name: "object", kind: 2},
	63: {name: "ol", kind: 2},
	64: {name: "option", kind: 2},
	65: {name: "p", kind: 0},
	66: {name: "param", kind: 2},
	67: {name: "pre", kind: 2},
	68: {name: "q", kind: 0},
	69: {name: "rt", kind: 2},
	70: {name: "ruby", kind: 2},
	71: {name: "s", kind: 0},
	72: {name: "samp", kind: 0},
	73: {name: "script", kind: 2},
	74: {name: "select", kind: 2},
	75: {name: "small", kind: 2},
	76: {name: "span", kind: 0},
	77: {name: "strike", kind: 0},
	78: {name: "strong", kind: 0},
	79: {name: "style", kind: 2},
	80: {name: "sub", kind: 0},
	81: {name: "sup", kind: 0},
	82: {name: "table", kind: 2},
	83: {name: "tbody", kind: 2},
	84: {name: "td", kind: 0},
	85: {name: "textarea", kind: 0},
	86: {name: "tfoot", kind: 2},
	87: {name: "th", kind: 0},
	88: {name: "thead", kind: 2},
	89: {name: "title", kind: 2},
	90: {name: "tr", kind: 2},
	91: {name: "tt", kind: 0},
	92: {name: "u", kind: 0},
	93: {name: "ul", kind: 2},
	94: {name: "var", kind: 0},
	95: {name: "wbr", kind: 1},
	96: {name: "xml", kind: 2},
}
var linkDesktopHtmlWriterAttributes = [...]linkDesktopHtmlWriterAttributeInfo{
	0:  {name: "accesskey", encode: true, isURL: false},
	1:  {name: "align", encode: false, isURL: false},
	2:  {name: "alt", encode: true, isURL: false},
	3:  {name: "background", encode: true, isURL: true},
	4:  {name: "bgcolor", encode: false, isURL: false},
	5:  {name: "border", encode: false, isURL: false},
	6:  {name: "bordercolor", encode: false, isURL: false},
	7:  {name: "cellpadding", encode: false, isURL: false},
	8:  {name: "cellspacing", encode: false, isURL: false},
	9:  {name: "checked", encode: false, isURL: false},
	10: {name: "class", encode: true, isURL: false},
	11: {name: "cols", encode: false, isURL: false},
	12: {name: "colspan", encode: false, isURL: false},
	13: {name: "disabled", encode: false, isURL: false},
	14: {name: "for", encode: false, isURL: false},
	15: {name: "height", encode: false, isURL: false},
	16: {name: "href", encode: true, isURL: true},
	17: {name: "id", encode: false, isURL: false},
	18: {name: "maxlength", encode: false, isURL: false},
	19: {name: "multiple", encode: false, isURL: false},
	20: {name: "name", encode: false, isURL: false},
	21: {name: "nowrap", encode: false, isURL: false},
	22: {name: "onchange", encode: true, isURL: false},
	23: {name: "onclick", encode: true, isURL: false},
	24: {name: "readonly", encode: false, isURL: false},
	25: {name: "rows", encode: false, isURL: false},
	26: {name: "rowspan", encode: false, isURL: false},
	27: {name: "rules", encode: false, isURL: false},
	28: {name: "selected", encode: false, isURL: false},
	29: {name: "size", encode: false, isURL: false},
	30: {name: "src", encode: true, isURL: true},
	31: {name: "style", encode: false, isURL: false},
	32: {name: "tabindex", encode: false, isURL: false},
	33: {name: "target", encode: false, isURL: false},
	34: {name: "title", encode: true, isURL: false},
	35: {name: "type", encode: false, isURL: false},
	36: {name: "valign", encode: false, isURL: false},
	37: {name: "value", encode: true, isURL: false},
	38: {name: "width", encode: false, isURL: false},
	39: {name: "wrap", encode: false, isURL: false},
	40: {name: "abbr", encode: true, isURL: false},
	41: {name: "autocomplete", encode: false, isURL: false},
	42: {name: "axis", encode: true, isURL: false},
	43: {name: "content", encode: true, isURL: false},
	44: {name: "coords", encode: false, isURL: false},
	45: {name: "_designerRegion", encode: false, isURL: false},
	46: {name: "dir", encode: false, isURL: false},
	47: {name: "headers", encode: true, isURL: false},
	48: {name: "longdesc", encode: true, isURL: true},
	49: {name: "rel", encode: false, isURL: false},
	50: {name: "scope", encode: false, isURL: false},
	51: {name: "shape", encode: false, isURL: false},
	52: {name: "usemap", encode: false, isURL: false},
	53: {name: "vcard_name", encode: false, isURL: false},
}
var linkDesktopHtmlWriterStyles = [...]linkDesktopHtmlWriterAttributeInfo{
	0:  {name: "background-color", encode: false, isURL: false},
	1:  {name: "background-image", encode: true, isURL: true},
	2:  {name: "border-collapse", encode: false, isURL: false},
	3:  {name: "border-color", encode: false, isURL: false},
	4:  {name: "border-style", encode: false, isURL: false},
	5:  {name: "border-width", encode: false, isURL: false},
	6:  {name: "color", encode: false, isURL: false},
	7:  {name: "font-family", encode: true, isURL: false},
	8:  {name: "font-size", encode: false, isURL: false},
	9:  {name: "font-style", encode: false, isURL: false},
	10: {name: "font-weight", encode: false, isURL: false},
	11: {name: "height", encode: false, isURL: false},
	12: {name: "text-decoration", encode: false, isURL: false},
	13: {name: "width", encode: false, isURL: false},
	14: {name: "list-style-image", encode: true, isURL: true},
	15: {name: "list-style-type", encode: false, isURL: false},
	16: {name: "cursor", encode: false, isURL: false},
	17: {name: "direction", encode: false, isURL: false},
	18: {name: "display", encode: false, isURL: false},
	19: {name: "filter", encode: false, isURL: false},
	20: {name: "font-variant", encode: false, isURL: false},
	21: {name: "left", encode: false, isURL: false},
	22: {name: "margin", encode: false, isURL: false},
	23: {name: "margin-bottom", encode: false, isURL: false},
	24: {name: "margin-left", encode: false, isURL: false},
	25: {name: "margin-right", encode: false, isURL: false},
	26: {name: "margin-top", encode: false, isURL: false},
	27: {name: "overflow", encode: false, isURL: false},
	28: {name: "overflow-x", encode: false, isURL: false},
	29: {name: "overflow-y", encode: false, isURL: false},
	30: {name: "padding", encode: false, isURL: false},
	31: {name: "padding-bottom", encode: false, isURL: false},
	32: {name: "padding-left", encode: false, isURL: false},
	33: {name: "padding-right", encode: false, isURL: false},
	34: {name: "padding-top", encode: false, isURL: false},
	35: {name: "position", encode: false, isURL: false},
	36: {name: "text-align", encode: false, isURL: false},
	37: {name: "vertical-align", encode: false, isURL: false},
	38: {name: "text-overflow", encode: false, isURL: false},
	39: {name: "top", encode: false, isURL: false},
	40: {name: "visibility", encode: false, isURL: false},
	41: {name: "white-space", encode: false, isURL: false},
	42: {name: "z-index", encode: false, isURL: false},
}
