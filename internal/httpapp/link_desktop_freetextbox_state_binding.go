package httpapp

import (
	"errors"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Text, postdata and configuration all use the same actual base StateBag.
// A's local Text/flag model is not used as a second mutable state store here.
type linkDesktopFreeTextBoxStateBinding struct {
	Control       *linkDesktopControlState
	Configuration auth.LinkDesktopFreeTextBoxConfigurationSteps
	ID            func() (legacy.Text, error)
}

func newLinkDesktopFreeTextBoxStateBinding(control *linkDesktopControlState) *linkDesktopFreeTextBoxStateBinding {
	return &linkDesktopFreeTextBoxStateBinding{
		Control:       control,
		Configuration: bindLinkDesktopFreeTextBoxConfiguration(auth.LinkDesktopFreeTextBoxConfigurationSteps{}, control),
	}
}

func (b *linkDesktopFreeTextBoxStateBinding) rawText() (legacy.Text, error) {
	if b == nil || b.Control == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "FreeTextBox.get_ViewStateText")
	}
	bag, err := b.Control.viewState()
	if err != nil {
		return nil, err
	}
	value, err := bag.get(legacy.TextFromString("Text"))
	if err != nil {
		return nil, err
	}
	if value == nil {
		return legacy.Text{}, nil
	}
	text, ok := value.(legacy.Text)
	if !ok {
		return nil, linkDesktopStateFailure("InvalidCastException", "FreeTextBox.get_ViewStateText String")
	}
	return slices.Clone(text), nil
}

func (b *linkDesktopFreeTextBoxStateBinding) setText(text legacy.Text) error {
	if b == nil || b.Control == nil {
		return linkDesktopStateFailure("NullReferenceException", "FreeTextBox.set_Text")
	}
	bag, err := b.Control.viewState()
	if err != nil {
		return err
	}
	var value any
	if text != nil {
		value = slices.Clone(text)
	}
	_, err = bag.add(legacy.TextFromString("Text"), value)
	return err
}

func (b *linkDesktopFreeTextBoxStateBinding) loadPostData(_ legacy.Text, collection *linkDesktopPageValueCollection) (bool, error) {
	previous, err := b.rawText()
	if err != nil {
		return false, err
	}
	if b.ID == nil {
		return false, linkDesktopStateObjectPending("FreeTextBox nonvirtual Control.ID")
	}
	// The collection receiver is evaluated before ID, but its null exception
	// occurs at get_Item AFTER ID. Do not preflight a missing collection first.
	id, err := b.ID()
	if err != nil {
		return false, err
	}
	if collection == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "NameValueCollection.get_Item")
	}
	if collection.Get == nil {
		return false, linkDesktopStateObjectPending("postdata NameValueCollection.get_Item")
	}
	posted, err := collection.Get(id)
	if err != nil {
		return false, err
	}
	if posted != nil && slices.Equal(previous, posted) {
		return false, nil
	}
	if err := b.setText(posted); err != nil {
		return false, err
	}
	return true, nil
}

func (b *linkDesktopFreeTextBoxStateBinding) flag(name string) (bool, error) {
	value, err := auth.ReadLinkDesktopFreeTextBoxConfiguration(b.Configuration, name)
	return value.Boolean, err
}

type linkDesktopFreeTextBoxTextRequest struct {
	Page               func() (any, error)
	Request            func(page any) (any, error)
	ServerVariables    func(request any) (*linkDesktopPageValueCollection, error)
	QueryString        func(request any) (*linkDesktopPageValueCollection, error)
	CollectionToString func(*linkDesktopPageValueCollection) (legacy.Text, error)
	NewPostProcessor   func() (*auth.LinkDesktopFreeTextBoxPostProcessor, error)
	DefaultProcessor   auth.LinkDesktopFreeTextBoxPostProcessorSteps
}

func (p linkDesktopFreeTextBoxTextRequest) request() (any, error) {
	if p.Page == nil {
		return nil, linkDesktopStateObjectPending("FreeTextBox.Page")
	}
	page, err := p.Page()
	if err != nil {
		return nil, err
	}
	if page == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Page.Request")
	}
	if p.Request == nil {
		return nil, linkDesktopStateObjectPending("Page.Request")
	}
	return p.Request(page)
}

func (p linkDesktopFreeTextBoxTextRequest) server(key string) (legacy.Text, error) {
	request, err := p.request()
	if err != nil {
		return nil, err
	}
	if request == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Request.ServerVariables")
	}
	if p.ServerVariables == nil {
		return nil, linkDesktopStateObjectPending("Request.ServerVariables")
	}
	collection, err := p.ServerVariables(request)
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ServerVariables.get_Item")
	}
	if collection.Get == nil {
		return nil, linkDesktopStateObjectPending("ServerVariables.get_Item")
	}
	value, err := collection.Get(legacy.TextFromString(key))
	return slices.Clone(value), err
}

func (p linkDesktopFreeTextBoxTextRequest) query() (legacy.Text, error) {
	request, err := p.request()
	if err != nil {
		return nil, err
	}
	if request == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Request.QueryString")
	}
	if p.QueryString == nil {
		return nil, linkDesktopStateObjectPending("Request.QueryString")
	}
	collection, err := p.QueryString(request)
	if err != nil {
		return nil, err
	}
	if collection == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "QueryString.ToString")
	}
	if p.CollectionToString == nil {
		return nil, linkDesktopStateObjectPending("QueryString.ToString")
	}
	value, err := p.CollectionToString(collection)
	return slices.Clone(value), err
}

func linkDesktopFreeTextBoxBindingCaught(err error) bool {
	if errors.Is(err, errLinkDesktopStateObjectPending) || errors.Is(err, auth.ErrLinkDesktopFreeTextBoxPending) || errors.Is(err, auth.ErrLinkDesktopAddUserSavePending) {
		return false
	}
	var framework *linkDesktopPageFrameworkFailure
	var control *auth.LinkDesktopAddUserSaveException
	return errors.As(err, &framework) || errors.As(err, &control)
}

// get_Text's raw value/three short-circuit flag reads are OUTSIDE the bare
// catch. Every flag inside the catch is read afresh from the same StateBag;
// processing only changes the getter local, never persisted Text.
func (b *linkDesktopFreeTextBoxStateBinding) text(p linkDesktopFreeTextBoxTextRequest) (legacy.Text, error) {
	text, err := b.rawText()
	if err != nil {
		return nil, err
	}
	process := false
	for _, name := range []string{"RemoveServerNameFromUrls", "ConvertHtmlSymbolsToHtmlCodes", "RemoveScriptNameFromBookmarks"} {
		value, err := b.flag(name)
		if err != nil {
			return nil, err
		}
		if value {
			process = true
			break
		}
	}
	if !process {
		return text, nil
	}
	err = func() error {
		var processor *auth.LinkDesktopFreeTextBoxPostProcessor
		if p.NewPostProcessor != nil {
			processor, err = p.NewPostProcessor()
			if err != nil {
				return err
			}
		} else {
			processor = auth.NewLinkDesktopFreeTextBoxPostProcessor(p.DefaultProcessor)
		}
		if processor == nil {
			return linkDesktopStateObjectPending("PostProcessor constructor returned no object")
		}
		bookmarks, err := b.flag("RemoveScriptNameFromBookmarks")
		if err != nil {
			return err
		}
		if bookmarks {
			host, err := p.server("HTTP_HOST")
			if err != nil {
				return err
			}
			script, err := p.server("SCRIPT_NAME")
			if err != nil {
				return err
			}
			query, err := p.query()
			if err != nil {
				return err
			}
			if processor.RemoveBookmarks == nil {
				return linkDesktopStateObjectPending("PostProcessor.RemoveScriptNameFromBookmarks")
			}
			next, err := processor.RemoveBookmarks(slices.Clone(text), host, script, query)
			if err != nil {
				return err
			}
			text = slices.Clone(next)
			if query == nil {
				return linkDesktopStateFailure("NullReferenceException", "QueryString result String.Replace")
			}
			next, err = processor.RemoveBookmarks(slices.Clone(text), host, script, query.Replace("&", "&amp;"))
			if err != nil {
				return err
			}
			text = slices.Clone(next)
		}
		server, err := b.flag("RemoveServerNameFromUrls")
		if err != nil {
			return err
		}
		if server {
			host, err := p.server("HTTP_HOST")
			if err != nil {
				return err
			}
			if processor.RemoveServer == nil {
				return linkDesktopStateObjectPending("PostProcessor.RemoveServerNameFromUrls")
			}
			next, err := processor.RemoveServer(slices.Clone(text), host)
			if err != nil {
				return err
			}
			text = slices.Clone(next)
		}
		symbols, err := b.flag("ConvertHtmlSymbolsToHtmlCodes")
		if err != nil {
			return err
		}
		if symbols {
			if processor.ConvertSymbols == nil {
				return linkDesktopStateObjectPending("PostProcessor.HtmlSymbolsToHtmlCodes")
			}
			next, err := processor.ConvertSymbols(slices.Clone(text))
			if err != nil {
				return err
			}
			text = slices.Clone(next)
		}
		return nil
	}()
	if err != nil && !linkDesktopFreeTextBoxBindingCaught(err) {
		return nil, err
	}
	return text, nil
}
