package httpapp

import (
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

// StringUtil.GetStringHashCode reads UTF-16 pairs, including the terminal zero
// for an odd length. Its signed shift and Int32 overflow are intentional.
func linkDesktopEventStringHash(text legacy.Text) (int32, error) {
	if text == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "StringUtil.GetStringHashCode Length")
	}
	h1, h2 := int32(352654597), int32(352654597)
	word := func(i int) int32 {
		value := uint32(text[i])
		if i+1 < len(text) {
			value |= uint32(text[i+1]) << 16
		}
		return int32(value)
	}
	for i := 0; i < len(text); i += 4 {
		h1 = ((h1 << 5) + h1 + (h1 >> 27)) ^ word(i)
		if len(text)-i <= 2 {
			break
		}
		h2 = ((h2 << 5) + h2 + (h2 >> 27)) ^ word(i+2)
	}
	return h1 + h2*1566083941, nil
}

func linkDesktopEventHashKey(id, argument legacy.Text) (int32, error) {
	hash, err := linkDesktopEventStringHash(id)
	if err != nil || len(argument) == 0 {
		return hash, err
	}
	other, err := linkDesktopEventStringHash(argument)
	return hash ^ other, err
}

type linkDesktopEventCachingControl struct {
	RegisterEvent  func(legacy.Text, legacy.Text) error
	RegisterHidden func(legacy.Text, legacy.Text) error
}

type linkDesktopEventCachingStack struct {
	Items   []*linkDesktopEventCachingControl
	Version int32
}

func (s *linkDesktopEventCachingStack) walk(call func(*linkDesktopEventCachingControl) error) error {
	if s == nil {
		return nil
	}
	version, i := s.Version, len(s.Items)-1
	for {
		if version != s.Version {
			return linkDesktopStateFailure("InvalidOperationException", "Stack enumerator version")
		}
		if i < 0 {
			return nil
		}
		control := s.Items[i]
		if control == nil {
			return linkDesktopStateFailure("NullReferenceException", "BasePartialCachingControl")
		}
		if err := call(control); err != nil {
			return err
		}
		i--
	}
}

type linkDesktopEventValidationOwner struct {
	Persisters *linkDesktopPagePersisterOwner
	Pages      map[*linkDesktopPagePersisterPage]*linkDesktopEventValidationPage
}

type linkDesktopEventValidationPage struct {
	Owner                   *linkDesktopEventValidationOwner
	Persister               *linkDesktopPagePersisterPage
	Enabled                 bool
	Callback                bool
	ClientScript            *linkDesktopEventValidation
	PartialCaching          *linkDesktopEventCachingStack
	ShouldSuppressMAC       func(error) (bool, error)
	MaxPageStateFieldLength int32
	CachedRequestViewState  bool
	RequestViewState        legacy.Text
}

func newLinkDesktopEventValidationOwner(persisters *linkDesktopPagePersisterOwner) (*linkDesktopEventValidationOwner, error) {
	if persisters == nil {
		return nil, linkDesktopStateObjectPending("ClientScriptManager Page persister owner missing")
	}
	return &linkDesktopEventValidationOwner{Persisters: persisters, Pages: make(map[*linkDesktopPagePersisterPage]*linkDesktopEventValidationPage)}, nil
}

func (o *linkDesktopEventValidationOwner) bindPage(p *linkDesktopPagePersisterPage) (*linkDesktopEventValidationPage, error) {
	if o == nil || p == nil || p.Owner != o.Persisters || p.ControlState == nil || p.ControlState.Page == nil || p.ControlState.Page.Control == nil || p.Owner.Pages[p.ControlState] != p || p.ControlState.Page.Control.Runtime == nil || p.ControlState.Page.Control.Runtime.Life == nil || o.Pages[p] != nil || p.RequestViewState != nil {
		return nil, linkDesktopStateObjectPending("ClientScriptManager same-Page owner/getter mismatch")
	}
	e := &linkDesktopEventValidationPage{Owner: o, Persister: p, Enabled: true, MaxPageStateFieldLength: -1}
	o.Pages[p] = e
	p.RequestViewState = e.requestViewStateString
	if p.ThrowViewStateError == nil {
		p.ThrowViewStateError = linkDesktopEventThrowViewStateError
	}
	return e, nil
}

func (p *linkDesktopEventValidationPage) clientScript() (*linkDesktopEventValidation, error) {
	if p == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "Page.ClientScript")
	}
	if p.ClientScript == nil {
		p.ClientScript = &linkDesktopEventValidation{Page: p}
	}
	return p.ClientScript, nil
}

type linkDesktopEventHiddenField struct{ Name, Value legacy.Text }

type linkDesktopEventValidation struct {
	Page                *linkDesktopEventValidationPage
	FieldLoaded         bool
	ValidReferences     *linkDesktopStateList
	ValidatedEventTable map[int32]struct{}
	HiddenFields        []linkDesktopEventHiddenField
}

type linkDesktopEventOptions struct {
	Control  func() (*linkDesktopControlRuntime, error)
	Argument func() (legacy.Text, error)
}

func (e *linkDesktopEventValidation) registerOptions(options *linkDesktopEventOptions) error {
	if options == nil {
		return linkDesktopStateFailure("NullReferenceException", "PostBackOptions.TargetControl")
	}
	if options.Control == nil || options.Argument == nil {
		return linkDesktopStateObjectPending("PostBackOptions target/argument getters")
	}
	control, err := options.Control()
	if err != nil {
		return err
	}
	if control == nil {
		return linkDesktopStateFailure("NullReferenceException", "PostBackOptions TargetControl.UniqueID")
	}
	id, err := control.uniqueIDValue()
	if err != nil {
		return err
	}
	argument, err := options.Argument()
	if err != nil {
		return err
	}
	return e.register(id, argument)
}

func (e *linkDesktopEventValidation) register(id, argument legacy.Text) error {
	p := e.Page
	if p == nil || p.Persister == nil {
		return linkDesktopStateObjectPending("ClientScriptManager owner Page")
	}
	if !p.Enabled {
		return nil
	}
	services := p.Persister.ControlState.Page
	design, err := services.Control.Runtime.designMode()
	if err != nil || design {
		return err
	}
	if len(id) == 0 {
		return nil
	}
	state := services.Control.Runtime.Life.Loading.Node.Control
	if state == nil {
		return linkDesktopStateObjectPending("ClientScriptManager actual ControlState")
	}
	if state.State < 6 && !p.Callback {
		return linkDesktopStateFailure("InvalidOperationException", "RegisterForEventValidation too early")
	}
	hash, err := linkDesktopEventHashKey(id, argument)
	if err != nil {
		return err
	}
	clientState := p.Persister.ClientState
	if clientState == nil {
		clientState = legacy.Text{}
	}
	if e.ValidReferences == nil {
		if p.Callback {
			if err := e.ensureLoaded(); err != nil {
				return err
			}
			if e.ValidReferences == nil {
				e.ValidReferences = &linkDesktopStateList{}
			}
		} else {
			e.ValidReferences = &linkDesktopStateList{}
			stateHash, err := linkDesktopEventStringHash(clientState)
			if err != nil {
				return err
			}
			e.ValidReferences.Items = append(e.ValidReferences.Items, stateHash)
		}
	}
	// Duplicate registrations remain duplicate serialized ArrayList entries.
	e.ValidReferences.Items = append(e.ValidReferences.Items, hash)
	return p.PartialCaching.walk(func(control *linkDesktopEventCachingControl) error {
		if control.RegisterEvent == nil {
			return linkDesktopStateObjectPending("BasePartialCachingControl.RegisterForEventValidation")
		}
		return control.RegisterEvent(id, argument)
	})
}

func (e *linkDesktopEventValidation) fieldValue() (legacy.Text, error) {
	if e.ValidReferences == nil || len(e.ValidReferences.Items) == 0 {
		return legacy.Text{}, nil
	}
	if e.Page.Persister.CreateFormatter == nil {
		return nil, linkDesktopStateObjectPending("Page.CreateStateFormatter")
	}
	formatter, err := e.Page.Persister.CreateFormatter()
	if err != nil {
		return nil, err
	}
	if formatter == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "IStateFormatter.Serialize")
	}
	if formatter.Serialize == nil {
		return nil, linkDesktopStateObjectPending("IStateFormatter.Serialize")
	}
	return formatter.Serialize(e.ValidReferences)
}

func (e *linkDesktopEventValidation) registerHidden(name, value legacy.Text) error {
	if name == nil {
		return linkDesktopStateFailure("ArgumentNullException", "hiddenFieldName")
	}
	found := false
	for _, entry := range e.HiddenFields {
		if slices.Equal(entry.Name, name) {
			found = true
			break
		}
	}
	if !found {
		e.HiddenFields = append(e.HiddenFields, linkDesktopEventHiddenField{slices.Clone(name), slices.Clone(value)})
	}
	return e.Page.PartialCaching.walk(func(control *linkDesktopEventCachingControl) error {
		if control.RegisterHidden == nil {
			return linkDesktopStateObjectPending("BasePartialCachingControl.RegisterHiddenField")
		}
		return control.RegisterHidden(name, value)
	})
}

func (e *linkDesktopEventValidation) saveField() error {
	value, err := e.fieldValue()
	if err != nil || len(value) == 0 {
		return err
	}
	return e.registerHidden(legacy.TextFromString("__EVENTVALIDATION"), value)
}

func linkDesktopEventUnboxInt32(value any) (int32, error) {
	if value == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "event validation unbox Int32")
	}
	integer, ok := value.(int32)
	if !ok {
		return 0, linkDesktopStateFailure("InvalidCastException", "event validation unbox Int32")
	}
	return integer, nil
}

func (e *linkDesktopEventValidation) ensureLoaded() error {
	if e.FieldLoaded {
		return nil
	}
	// CLR commits this before getters, deserialization and all later failures.
	e.FieldLoaded = true
	p := e.Page
	values, err := p.requestValues()
	if err != nil {
		return err
	}
	var text legacy.Text
	if values != nil {
		values, err = p.requestValues()
		if err == nil {
			text, err = linkDesktopEventRequestGet(values, legacy.TextFromString("__EVENTVALIDATION"))
		}
		if err != nil {
			return err
		}
	}
	if len(text) == 0 {
		return nil
	}
	if p.Persister.CreateFormatter == nil {
		return linkDesktopStateObjectPending("Page.CreateStateFormatter")
	}
	formatter, err := p.Persister.CreateFormatter()
	if err != nil {
		return err
	}
	if formatter == nil {
		return linkDesktopStateFailure("NullReferenceException", "IStateFormatter.Deserialize")
	}
	if formatter.Deserialize == nil {
		return linkDesktopStateObjectPending("IStateFormatter.Deserialize")
	}
	value, failure := formatter.Deserialize(text)
	if failure != nil {
		if errors.Is(failure, errLinkDesktopStateObjectPending) {
			return failure
		}
		if p.ShouldSuppressMAC == nil {
			return linkDesktopStateObjectPending("Page.ShouldSuppressMacValidationException")
		}
		suppress, err := p.ShouldSuppressMAC(failure)
		if err != nil {
			return err
		}
		if !suppress {
			return p.Persister.ThrowViewStateError(failure, text)
		}
		value = nil
	}
	list, _ := value.(*linkDesktopStateList)
	if list == nil || len(list.Items) < 1 {
		return nil
	}
	expected, err := linkDesktopEventUnboxInt32(list.Items[0])
	if err != nil {
		return err
	}
	state, err := p.Persister.RequestViewState()
	if err != nil {
		return err
	}
	actual, err := linkDesktopEventStringHash(state)
	if err != nil {
		return err
	}
	if expected != actual {
		return p.Persister.ThrowViewStateError(nil, text)
	}
	e.ValidatedEventTable = make(map[int32]struct{}, len(list.Items)-1)
	for _, entry := range list.Items[1:] {
		key, err := linkDesktopEventUnboxInt32(entry)
		if err != nil {
			return err
		}
		e.ValidatedEventTable[key] = struct{}{}
	}
	if p.Callback {
		e.ValidReferences = list
	}
	return nil
}

func (e *linkDesktopEventValidation) validate(id, argument legacy.Text) error {
	if !e.Page.Enabled {
		return nil
	}
	if len(id) == 0 {
		return linkDesktopStateFailure("ArgumentException", "uniqueId null or empty")
	}
	if err := e.ensureLoaded(); err != nil {
		return err
	}
	if e.ValidatedEventTable == nil {
		return linkDesktopStateFailure("ArgumentException", "invalid postback argument")
	}
	key, err := linkDesktopEventHashKey(id, argument)
	if err != nil {
		return err
	}
	if _, found := e.ValidatedEventTable[key]; !found {
		return linkDesktopStateFailure("ArgumentException", "invalid postback argument")
	}
	return nil
}
