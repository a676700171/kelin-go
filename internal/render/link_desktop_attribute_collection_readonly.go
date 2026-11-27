package render

import "kelin-go/internal/legacy"

// Raw fields and exact isinst/enumerator operations refer to the B-owned
// AttributeCollection/StateBag/StateItem objects. No state setters/codecs here.
type LinkDesktopAttributeCollectionReadonlySteps struct {
	Collection, Writer    any
	Bag                   func(collection any) (any, error)
	StyleCollection       func(collection any) (any, error)
	StoreStyleCollection  func(collection, style any) error
	NewCssStyleCollection func(bag any) (any, error)
	CssStyleValue         func(style any) (legacy.Text, error)
	EqualsIgnoreCase      func(left, right legacy.Text) (bool, error)
	BagItem               func(bag any, key legacy.Text) (any, error)
	BagKeys               func(bag any) (any, error)
	BagCount              func(bag any) (int32, error)
	BagEnumerator         func(bag any) (any, error)
	MoveNext              func(enumerator any) (bool, error)
	EnumeratorValue       func(enumerator any) (any, error)
	AsStateItem           func(value any) (any, error)
	StateItemValue        func(item any) (any, error)
	EnumeratorKey         func(enumerator any) (any, error)
	AsString              func(value any) (legacy.Text, error)
	WriteAttribute        func(writer any, name, value legacy.Text, encode bool) error
	AddAttribute          func(writer any, name, value legacy.Text, encode bool) error
}

func linkDesktopAttributeCollectionReadonlyPending(stage string) error {
	return linkDesktopStandardControlPending("AttributeCollection readonly " + stage)
}
func (p LinkDesktopAttributeCollectionReadonlySteps) bag() (any, error) {
	if p.Bag == nil {
		return nil, linkDesktopAttributeCollectionReadonlyPending("ldfld _bag")
	}
	return p.Bag(p.Collection)
}
func (p LinkDesktopAttributeCollectionReadonlySteps) style() (any, error) {
	if p.StyleCollection == nil {
		return nil, linkDesktopAttributeCollectionReadonlyPending("ldfld _styleColl")
	}
	return p.StyleCollection(p.Collection)
}
func (p LinkDesktopAttributeCollectionReadonlySteps) asString(value any) (legacy.Text, error) {
	if p.AsString == nil {
		return nil, linkDesktopAttributeCollectionReadonlyPending("isinst System.String")
	}
	return p.AsString(value)
}

// get_Item51 does not initialize CSS. A present CSS field enables the case
// comparison, then a fresh field supplies Value; otherwise use StateBag + isinst.
func ReadLinkDesktopAttributeCollectionItem(p LinkDesktopAttributeCollectionReadonlySteps, key legacy.Text) (legacy.Text, error) {
	style, err := p.style()
	if err != nil {
		return nil, err
	}
	if style != nil {
		if p.EqualsIgnoreCase == nil {
			return nil, linkDesktopAttributeCollectionReadonlyPending("StringUtil.EqualsIgnoreCase")
		}
		equal, err := p.EqualsIgnoreCase(key, legacy.TextFromString("style"))
		if err != nil {
			return nil, err
		}
		if equal {
			style, err = p.style()
			if err != nil {
				return nil, err
			}
			if p.CssStyleValue == nil {
				return nil, linkDesktopAttributeCollectionReadonlyPending("CssStyleCollection.get_Value")
			}
			return p.CssStyleValue(style)
		}
	}
	bag, err := p.bag()
	if err != nil {
		return nil, err
	}
	if p.BagItem == nil {
		return nil, linkDesktopAttributeCollectionReadonlyPending("StateBag.get_Item")
	}
	value, err := p.BagItem(bag, key)
	if err != nil {
		return nil, err
	}
	return p.asString(value)
}
func ReadLinkDesktopAttributeCollectionKeys(p LinkDesktopAttributeCollectionReadonlySteps) (any, error) {
	bag, err := p.bag()
	if err != nil {
		return nil, err
	}
	if p.BagKeys == nil {
		return nil, linkDesktopAttributeCollectionReadonlyPending("StateBag.get_Keys")
	}
	return p.BagKeys(bag)
}
func ReadLinkDesktopAttributeCollectionCount(p LinkDesktopAttributeCollectionReadonlySteps) (int32, error) {
	bag, err := p.bag()
	if err != nil {
		return 0, err
	}
	if p.BagCount == nil {
		return 0, linkDesktopAttributeCollectionReadonlyPending("StateBag.get_Count")
	}
	return p.BagCount(bag)
}

// get_CssStyle32 keeps its lazy field on the actual owner. Constructor/store
// callbacks own allocation and cache effects, and the result is a fresh read.
func ReadLinkDesktopAttributeCollectionCssStyle(p LinkDesktopAttributeCollectionReadonlySteps) (any, error) {
	style, err := p.style()
	if err != nil {
		return nil, err
	}
	if style == nil {
		bag, err := p.bag()
		if err != nil {
			return nil, err
		}
		if p.NewCssStyleCollection == nil {
			return nil, linkDesktopAttributeCollectionReadonlyPending("new CssStyleCollection(StateBag)")
		}
		style, err = p.NewCssStyleCollection(bag)
		if err != nil {
			return nil, err
		}
		if p.StoreStyleCollection == nil {
			return nil, linkDesktopAttributeCollectionReadonlyPending("stfld _styleColl")
		}
		if err := p.StoreStyleCollection(p.Collection, style); err != nil {
			return nil, err
		}
	}
	return p.style()
}

// Render91/AddAttributes91 enumerate raw StateItem objects, NOT get_Item or
// CssStyleCollection.Value. Neither method has a finally or Dispose call.
func (p LinkDesktopAttributeCollectionReadonlySteps) render(add bool) error {
	count, err := ReadLinkDesktopAttributeCollectionCount(p)
	if err != nil || count <= 0 {
		return err
	}
	bag, err := p.bag()
	if err != nil {
		return err
	}
	if p.BagEnumerator == nil {
		return linkDesktopAttributeCollectionReadonlyPending("StateBag.GetEnumerator")
	}
	enumerator, err := p.BagEnumerator(bag)
	if err != nil {
		return err
	}
	for {
		if p.MoveNext == nil {
			return linkDesktopAttributeCollectionReadonlyPending("IEnumerator.MoveNext")
		}
		more, err := p.MoveNext(enumerator)
		if err != nil || !more {
			return err
		}
		if p.EnumeratorValue == nil {
			return linkDesktopAttributeCollectionReadonlyPending("IDictionaryEnumerator.get_Value")
		}
		value, err := p.EnumeratorValue(enumerator)
		if err != nil {
			return err
		}
		if p.AsStateItem == nil {
			return linkDesktopAttributeCollectionReadonlyPending("isinst StateItem")
		}
		item, err := p.AsStateItem(value)
		if err != nil {
			return err
		}
		if item == nil {
			continue
		}
		if p.StateItemValue == nil {
			return linkDesktopAttributeCollectionReadonlyPending("StateItem.get_Value")
		}
		value, err = p.StateItemValue(item)
		if err != nil {
			return err
		}
		text, err := p.asString(value)
		if err != nil {
			return err
		}
		// Key is still fetched and tested when the StateItem value is not a string.
		if p.EnumeratorKey == nil {
			return linkDesktopAttributeCollectionReadonlyPending("IDictionaryEnumerator.get_Key")
		}
		key, err := p.EnumeratorKey(enumerator)
		if err != nil {
			return err
		}
		name, err := p.asString(key)
		if err != nil {
			return err
		}
		if name == nil || text == nil {
			continue
		}
		if add {
			if p.AddAttribute == nil {
				return linkDesktopAttributeCollectionReadonlyPending("HtmlTextWriter.AddAttribute(string,string,true)")
			}
			if err := p.AddAttribute(p.Writer, name, text, true); err != nil {
				return err
			}
		} else {
			if p.WriteAttribute == nil {
				return linkDesktopAttributeCollectionReadonlyPending("HtmlTextWriter.WriteAttribute(string,string,true)")
			}
			if err := p.WriteAttribute(p.Writer, name, text, true); err != nil {
				return err
			}
		}
	}
}
func RenderLinkDesktopAttributeCollection(p LinkDesktopAttributeCollectionReadonlySteps) error {
	return p.render(false)
}
func AddLinkDesktopAttributeCollectionAttributes(p LinkDesktopAttributeCollectionReadonlySteps) error {
	return p.render(true)
}

// Bind only the two writer calls to the already-active writer's exact overloads.
func LinkDesktopAttributeCollectionHtmlWriterSteps(p LinkDesktopAttributeCollectionReadonlySteps) LinkDesktopAttributeCollectionReadonlySteps {
	output := LinkDesktopHtmlTextWriterStandardOutput()
	p.WriteAttribute = output.WriteEncodedAttribute
	p.AddAttribute = output.AddNamedAttribute
	return p
}

// These callbacks fit existing WebControl/HtmlForm/TextBox/ListItem hosts. Raw
// collection/writer objects are supplied per call; setters/removal stay with B.
func LinkDesktopAttributeCollectionItemReader(p LinkDesktopAttributeCollectionReadonlySteps) func(any, legacy.Text) (legacy.Text, error) {
	return func(collection any, key legacy.Text) (legacy.Text, error) {
		steps := p
		steps.Collection = collection
		return ReadLinkDesktopAttributeCollectionItem(steps, key)
	}
}
func LinkDesktopAttributeCollectionKeysReader(p LinkDesktopAttributeCollectionReadonlySteps) func(any) (any, error) {
	return func(collection any) (any, error) {
		steps := p
		steps.Collection = collection
		return ReadLinkDesktopAttributeCollectionKeys(steps)
	}
}
func LinkDesktopAttributeCollectionRenderer(p LinkDesktopAttributeCollectionReadonlySteps) func(any, any) error {
	return func(collection, writer any) error {
		steps := p
		steps.Collection, steps.Writer = collection, writer
		return RenderLinkDesktopAttributeCollection(steps)
	}
}
