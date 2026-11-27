package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrLinkDesktopFreeTextBoxPending = errors.New("original desktop FreeTextBox dependency is pending")

func linkDesktopFreeTextBoxPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrLinkDesktopFreeTextBoxPending, stage)
}

// This is the Text/flag portion of the control, not serialized Page ViewState,
// toolbar/style state, or a replacement for the HtmlForm state persister.
type LinkDesktopFreeTextBoxControl struct {
	ID                            legacy.Text
	RemoveScriptNameFromBookmarks bool
	RemoveServerNameFromUrls      bool
	ConvertHtmlSymbolsToHtmlCodes bool
	text                          legacy.Text
	textAssigned                  bool
}

type LinkDesktopFreeTextBoxTextState struct {
	Assigned bool
	Value    legacy.Text
}

func NewLinkDesktopFreeTextBoxControl(id legacy.Text) *LinkDesktopFreeTextBoxControl {
	return &LinkDesktopFreeTextBoxControl{
		ID:                            cloneLinkDesktopAddUserSaveText(id),
		RemoveScriptNameFromBookmarks: true,
		RemoveServerNameFromUrls:      true,
		ConvertHtmlSymbolsToHtmlCodes: true,
	}
}

func (c *LinkDesktopFreeTextBoxControl) SetText(value legacy.Text) error {
	if c == nil {
		return linkDesktopAddUserSaveNull("FreeTextBox.set_Text")
	}
	c.text = cloneLinkDesktopAddUserSaveText(value)
	c.textAssigned = true
	return nil
}

func (c *LinkDesktopFreeTextBoxControl) ViewStateText() (legacy.Text, error) {
	if c == nil {
		return nil, linkDesktopAddUserSaveNull("FreeTextBox.get_ViewStateText")
	}
	if c.text == nil {
		return legacy.Text{}, nil
	}
	return cloneLinkDesktopAddUserSaveText(c.text), nil
}

func (c *LinkDesktopFreeTextBoxControl) TextState() (LinkDesktopFreeTextBoxTextState, error) {
	if c == nil {
		return LinkDesktopFreeTextBoxTextState{}, linkDesktopAddUserSaveNull("FreeTextBox Text state")
	}
	return LinkDesktopFreeTextBoxTextState{Assigned: c.textAssigned, Value: cloneLinkDesktopAddUserSaveText(c.text)}, nil
}

func (c *LinkDesktopFreeTextBoxControl) RestoreTextState(state LinkDesktopFreeTextBoxTextState) error {
	if c == nil {
		return linkDesktopAddUserSaveNull("FreeTextBox restore Text state")
	}
	c.textAssigned = state.Assigned
	c.text = nil
	if state.Assigned {
		c.text = cloneLinkDesktopAddUserSaveText(state.Value)
	}
	return nil
}

// The Page decides when to call this, including its persisted requires-postback
// list. NameValueCollection's indexer must retain null vs empty and repeated keys.
func (c *LinkDesktopFreeTextBoxControl) LoadPostData(_ legacy.Text, item func(legacy.Text) (legacy.Text, error)) (bool, error) {
	previous, err := c.ViewStateText()
	if err != nil {
		return false, err
	}
	if item == nil {
		return false, linkDesktopFreeTextBoxPending("NameValueCollection.get_Item")
	}
	posted, err := item(cloneLinkDesktopAddUserSaveText(c.ID))
	if err != nil {
		return false, err
	}
	if posted != nil && slices.Equal(previous, posted) {
		return false, nil
	}
	return true, c.SetText(posted)
}

// Original IL is ret; there is no TextChanged event or page Save dispatch here.
func (c *LinkDesktopFreeTextBoxControl) RaisePostDataChangedEvent() error {
	if c == nil {
		return linkDesktopAddUserSaveNull("FreeTextBox.RaisePostDataChangedEvent")
	}
	return nil
}

type LinkDesktopFreeTextBoxPostProcessor struct {
	RemoveBookmarks func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	RemoveServer    func(legacy.Text, legacy.Text) (legacy.Text, error)
	ConvertSymbols  func(legacy.Text) (legacy.Text, error)
}

type LinkDesktopFreeTextBoxGetTextSteps struct {
	ServerVariable      func(legacy.Text) (legacy.Text, error)
	QueryStringToString func() (legacy.Text, error)
	NewPostProcessor    func() (*LinkDesktopFreeTextBoxPostProcessor, error)
	DefaultProcessor    LinkDesktopFreeTextBoxPostProcessorSteps
}

func linkDesktopFreeTextBoxCaught(err error) bool {
	if errors.Is(err, ErrLinkDesktopFreeTextBoxPending) {
		return false
	}
	// CLR get_Text catches System.Object. Only an explicitly modeled native
	// failure belongs to that catch; adapter/tool failures must remain visible.
	var original *LinkDesktopAddUserSaveException
	return errors.As(err, &original) && original != nil
}

func (c *LinkDesktopFreeTextBoxControl) GetText(p LinkDesktopFreeTextBoxGetTextSteps) (legacy.Text, error) {
	text, err := c.ViewStateText()
	if err != nil {
		return nil, err
	}
	if !c.RemoveServerNameFromUrls && !c.ConvertHtmlSymbolsToHtmlCodes && !c.RemoveScriptNameFromBookmarks {
		return text, nil
	}
	// Commit a getter local only after a whole original PostProcessor method
	// returns. Failure inside its second replacement retains the earlier local.
	err = func() error {
		var processor *LinkDesktopFreeTextBoxPostProcessor
		if p.NewPostProcessor != nil {
			var err error
			processor, err = p.NewPostProcessor()
			if err != nil {
				return err
			}
		} else {
			processor = NewLinkDesktopFreeTextBoxPostProcessor(p.DefaultProcessor)
		}
		if processor == nil {
			return linkDesktopFreeTextBoxPending("PostProcessor constructor returned no object")
		}
		readServer := func(key string) (legacy.Text, error) {
			if p.ServerVariable == nil {
				return nil, linkDesktopFreeTextBoxPending("Page.Request.ServerVariables")
			}
			value, err := p.ServerVariable(legacy.TextFromString(key))
			return cloneLinkDesktopAddUserSaveText(value), err
		}
		if c.RemoveScriptNameFromBookmarks {
			host, err := readServer("HTTP_HOST")
			if err != nil {
				return err
			}
			script, err := readServer("SCRIPT_NAME")
			if err != nil {
				return err
			}
			if p.QueryStringToString == nil {
				return linkDesktopFreeTextBoxPending("Page.Request.QueryString.ToString")
			}
			query, err := p.QueryStringToString()
			if err != nil {
				return err
			}
			if processor.RemoveBookmarks == nil {
				return linkDesktopFreeTextBoxPending("PostProcessor.RemoveScriptNameFromBookmarks")
			}
			next, err := processor.RemoveBookmarks(cloneLinkDesktopAddUserSaveText(text), cloneLinkDesktopAddUserSaveText(host), cloneLinkDesktopAddUserSaveText(script), cloneLinkDesktopAddUserSaveText(query))
			if err != nil {
				return err
			}
			text = cloneLinkDesktopAddUserSaveText(next)
			if query == nil {
				return linkDesktopAddUserSaveNull("QueryString.ToString result String.Replace")
			}
			next, err = processor.RemoveBookmarks(cloneLinkDesktopAddUserSaveText(text), cloneLinkDesktopAddUserSaveText(host), cloneLinkDesktopAddUserSaveText(script), query.Replace("&", "&amp;"))
			if err != nil {
				return err
			}
			text = cloneLinkDesktopAddUserSaveText(next)
		}
		if c.RemoveServerNameFromUrls {
			if processor.RemoveServer == nil {
				return linkDesktopFreeTextBoxPending("PostProcessor.RemoveServerNameFromUrls")
			}
			host, err := readServer("HTTP_HOST")
			if err != nil {
				return err
			}
			next, err := processor.RemoveServer(cloneLinkDesktopAddUserSaveText(text), host)
			if err != nil {
				return err
			}
			text = cloneLinkDesktopAddUserSaveText(next)
		}
		if c.ConvertHtmlSymbolsToHtmlCodes {
			if processor.ConvertSymbols == nil {
				return linkDesktopFreeTextBoxPending("PostProcessor.HtmlSymbolsToHtmlCodes")
			}
			next, err := processor.ConvertSymbols(cloneLinkDesktopAddUserSaveText(text))
			if err != nil {
				return err
			}
			text = cloneLinkDesktopAddUserSaveText(next)
		}
		return nil
	}()
	if err != nil && !linkDesktopFreeTextBoxCaught(err) {
		return nil, err
	}
	return text, nil
}

type LinkDesktopFreeTextBoxPostProcessorSteps struct {
	// Trace is evaluated before replacements, even when native tracing is off.
	TraceWrite func(category, message legacy.Text) error
	// Implements the original CLR Regex.Replace(input,pattern,replacement,1),
	// with the unescaped host and its culture/UTF-16/exception semantics.
	RegexReplace func(input, pattern, replacement legacy.Text, options int32) (legacy.Text, error)
}

func linkDesktopFreeTextBoxConcat(parts ...legacy.Text) legacy.Text {
	out := legacy.Text{}
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

func linkDesktopFreeTextBoxReplace(input, old, replacement legacy.Text) (legacy.Text, error) {
	if input == nil {
		return nil, linkDesktopAddUserSaveNull("String.Replace")
	}
	if len(old) == 0 {
		return nil, &LinkDesktopAddUserSaveException{TypeName: "System.ArgumentException", Stage: "String.Replace oldValue"}
	}
	out := make(legacy.Text, 0, len(input))
	for i := 0; i < len(input); {
		if i+len(old) <= len(input) && slices.Equal(input[i:i+len(old)], old) {
			out = append(out, replacement...)
			i += len(old)
		} else {
			out = append(out, input[i])
			i++
		}
	}
	return out, nil
}

func NewLinkDesktopFreeTextBoxPostProcessor(p LinkDesktopFreeTextBoxPostProcessorSteps) *LinkDesktopFreeTextBoxPostProcessor {
	trace := func(category string, message legacy.Text) error {
		if p.TraceWrite == nil {
			return linkDesktopFreeTextBoxPending("HttpContext.Current.Trace.Write")
		}
		return p.TraceWrite(legacy.TextFromString(category), cloneLinkDesktopAddUserSaveText(message))
	}
	return &LinkDesktopFreeTextBoxPostProcessor{
		RemoveBookmarks: func(input, host, script, query legacy.Text) (legacy.Text, error) {
			if err := trace("Bookmark", linkDesktopFreeTextBoxConcat(host, script, legacy.TextFromString("?"), query)); err != nil {
				return nil, err
			}
			for _, quote := range []string{"\"", ""} {
				prefix := "href=" + quote
				pattern := linkDesktopFreeTextBoxConcat(legacy.TextFromString(prefix+"http://"), host, script, legacy.TextFromString("?"), query)
				var err error
				input, err = linkDesktopFreeTextBoxReplace(input, pattern, legacy.TextFromString(prefix))
				if err != nil {
					return nil, err
				}
			}
			return input, nil
		},
		RemoveServer: func(input, host legacy.Text) (legacy.Text, error) {
			if err := trace("ServerName", host); err != nil {
				return nil, err
			}
			if p.RegexReplace == nil {
				return nil, linkDesktopFreeTextBoxPending("CLR Regex.Replace options=1")
			}
			for _, prefix := range []string{"HREF=", "HREF=\"", "src=", "src=\""} {
				pattern := linkDesktopFreeTextBoxConcat(legacy.TextFromString(prefix+"http://"), host)
				var err error
				input, err = p.RegexReplace(cloneLinkDesktopAddUserSaveText(input), pattern, legacy.TextFromString(prefix), 1)
				if err != nil {
					return nil, err
				}
			}
			return input, nil
		},
		ConvertSymbols: LinkDesktopFreeTextBoxHtmlSymbolsToHtmlCodes,
	}
}

func linkDesktopFreeTextBoxSymbolUnits() []uint16 {
	units := make([]uint16, 0, 121)
	for c := uint16(161); c <= 255; c++ {
		if c != 173 {
			units = append(units, c)
		}
	}
	return append(units, 8226, 8230, 8482, 216, 732, 183, 338, 339, 352, 353, 376, 710, 732, 8211, 8212, 8216, 8217, 8218, 8220, 8221, 8222, 8224, 8225, 8240, 8249, 8250, 8364)
}

func LinkDesktopFreeTextBoxHtmlSymbolsToHtmlCodes(input legacy.Text) (legacy.Text, error) {
	if input == nil {
		return nil, linkDesktopAddUserSaveNull("PostProcessor.HtmlSymbolsToHtmlCodes String.Replace")
	}
	if len(input) == 0 {
		return legacy.Text{}, nil
	}
	for _, unit := range linkDesktopFreeTextBoxSymbolUnits() {
		var err error
		input, err = linkDesktopFreeTextBoxReplace(input, legacy.Text{unit}, legacy.TextFromString("&#"+strconv.Itoa(int(unit))+";"))
		if err != nil {
			return nil, err
		}
	}
	return input, nil
}
