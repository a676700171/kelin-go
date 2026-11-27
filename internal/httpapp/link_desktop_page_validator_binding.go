package httpapp

import (
	"slices"

	"kelin-go/internal/legacy"
)

type linkDesktopPageValidatorKind uint8

const (
	linkDesktopValidatorTypeUnknown linkDesktopPageValidatorKind = iota
	linkDesktopValidatorNonBase
	linkDesktopValidatorBase
)

// The IValidator interface slots and BaseValidator type/group slot are resolved
// explicitly. Unknown types or missing implementations never default to valid.
type linkDesktopPageValidator struct {
	Kind            linkDesktopPageValidatorKind
	Runtime         *linkDesktopControlRuntime
	ValidationGroup func() (legacy.Text, error)
	Validate        func() error
	IsValid         func() (bool, error)
}

func (v *linkDesktopPageValidator) group() (legacy.Text, error) {
	if v.ValidationGroup != nil {
		return v.ValidationGroup()
	}
	if v.Runtime == nil || v.Runtime.Life == nil || v.Runtime.Life.Loading == nil || v.Runtime.Life.Loading.Node == nil || v.Runtime.Life.Loading.Node.Control == nil {
		return nil, linkDesktopStateObjectPending("BaseValidator actual Control/group virtual slot")
	}
	bag, err := v.Runtime.Life.Loading.Node.Control.viewState()
	if err != nil {
		return nil, err
	}
	value, err := bag.get(legacy.TextFromString("ValidationGroup"))
	if err != nil {
		return nil, err
	}
	// BaseValidator tests the object for null before its String cast.
	if linkDesktopControlStateNull(value) {
		return legacy.Text{}, nil
	}
	return linkDesktopInputStateString(value)
}

type linkDesktopValidatorCollection struct {
	Data         *linkDesktopStateList
	ObjectEquals func(any, any) (bool, error)
}

func newLinkDesktopValidatorCollection(equals func(any, any) (bool, error)) *linkDesktopValidatorCollection {
	return &linkDesktopValidatorCollection{Data: &linkDesktopStateList{Items: []any{}}, ObjectEquals: equals}
}

func (c *linkDesktopValidatorCollection) count() (int32, error) {
	if c == nil || c.Data == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "ValidatorCollection/ArrayList.Count")
	}
	return int32(len(c.Data.Items)), nil
}

func (c *linkDesktopValidatorCollection) item(index int32) (*linkDesktopPageValidator, error) {
	if c == nil || c.Data == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ValidatorCollection/ArrayList.Item")
	}
	if index < 0 || int(index) >= len(c.Data.Items) {
		return nil, linkDesktopStateFailure("ArgumentOutOfRangeException", "ArrayList validator index")
	}
	value := c.Data.Items[index]
	if value == nil {
		return nil, nil
	}
	validator, ok := value.(*linkDesktopPageValidator)
	if !ok {
		return nil, linkDesktopStateFailure("InvalidCastException", "ValidatorCollection castclass IValidator")
	}
	return validator, nil
}

func (c *linkDesktopValidatorCollection) add(validator *linkDesktopPageValidator) error {
	if c == nil || c.Data == nil {
		return linkDesktopStateFailure("NullReferenceException", "ValidatorCollection/ArrayList.Add")
	}
	var value any
	if validator != nil {
		value = validator
	}
	c.Data.Items = append(c.Data.Items, value)
	return nil
}

func (c *linkDesktopValidatorCollection) remove(validator *linkDesktopPageValidator) error {
	if c == nil || c.Data == nil {
		return linkDesktopStateFailure("NullReferenceException", "ValidatorCollection/ArrayList.Remove")
	}
	var value any
	if validator != nil {
		value = validator
	}
	for i, current := range c.Data.Items {
		if c.ObjectEquals == nil {
			return linkDesktopStateObjectPending("ArrayList.Remove original object equality")
		}
		equal, err := c.ObjectEquals(current, value)
		if err != nil {
			return err
		}
		if equal {
			c.Data.Items = slices.Delete(c.Data.Items, i, i+1)
			return nil
		}
	}
	return nil
}

type linkDesktopPageValidatorOwner struct {
	Dispatch     *linkDesktopPageDispatchOwner
	Pages        map[*linkDesktopPageDispatch]*linkDesktopPageValidatorState
	ObjectEquals func(any, any) (bool, error)
}

type linkDesktopPageValidatorState struct {
	Owner         *linkDesktopPageValidatorOwner
	Page          *linkDesktopPageDispatch
	Validated     bool
	Validators    *linkDesktopValidatorCollection
	GroupOverride func(legacy.Text) error
}

func newLinkDesktopPageValidatorOwner(dispatch *linkDesktopPageDispatchOwner) (*linkDesktopPageValidatorOwner, error) {
	if dispatch == nil || dispatch.Runtime == nil || dispatch.Pages == nil {
		return nil, linkDesktopStateObjectPending("Page validator actual dispatch owner")
	}
	return &linkDesktopPageValidatorOwner{Dispatch: dispatch, Pages: make(map[*linkDesktopPageDispatch]*linkDesktopPageValidatorState)}, nil
}

func (s *linkDesktopPageValidatorState) validators() *linkDesktopValidatorCollection {
	if s.Validators == nil {
		s.Validators = newLinkDesktopValidatorCollection(s.Owner.ObjectEquals)
	}
	return s.Validators
}

func (s *linkDesktopPageValidatorState) getValidators(group legacy.Text) (*linkDesktopValidatorCollection, error) {
	if group == nil {
		group = legacy.Text{}
	}
	result := newLinkDesktopValidatorCollection(s.Owner.ObjectEquals)
	if s.Validators == nil {
		return result, nil
	}
	for index := int32(0); ; index++ {
		count, err := s.validators().count()
		if err != nil || index >= count {
			return result, err
		}
		validator, err := s.validators().item(index)
		if err != nil {
			return nil, err
		}
		kind := linkDesktopValidatorNonBase // isinst on null also returns null.
		if validator != nil {
			kind = validator.Kind
		}
		switch kind {
		case linkDesktopValidatorBase:
			value, err := validator.group()
			if err != nil {
				return nil, err
			}
			if (value == nil) == (group == nil) && slices.Equal(value, group) {
				if err := result.add(validator); err != nil {
					return nil, err
				}
			}
		case linkDesktopValidatorNonBase:
			if len(group) == 0 {
				// Original body reads the item again after the failed isinst.
				validator, err = s.validators().item(index)
				if err != nil {
					return nil, err
				}
				if err := result.add(validator); err != nil {
					return nil, err
				}
			}
		default:
			return nil, linkDesktopStateObjectPending("IValidator actual BaseValidator type resolution")
		}
	}
}

func linkDesktopRunValidator(validator *linkDesktopPageValidator) error {
	if validator == nil {
		return linkDesktopStateFailure("NullReferenceException", "IValidator.Validate receiver")
	}
	if validator.Validate == nil {
		return linkDesktopStateObjectPending("IValidator.Validate actual virtual slot")
	}
	return validator.Validate()
}

func (s *linkDesktopPageValidatorState) validateBase() error {
	s.Validated = true
	if s.Validators == nil {
		return nil
	}
	for index := int32(0); ; index++ {
		count, err := s.validators().count()
		if err != nil || index >= count {
			return err
		}
		validator, err := s.validators().item(index)
		if err != nil {
			return err
		}
		if err := linkDesktopRunValidator(validator); err != nil {
			return err
		}
	}
}

func (s *linkDesktopPageValidatorState) validateGroup(group legacy.Text) error {
	if s.GroupOverride != nil {
		return s.GroupOverride(group)
	}
	s.Validated = true
	if s.Validators == nil {
		return nil
	}
	validators, err := s.getValidators(group)
	if err != nil {
		return err
	}
	if len(group) == 0 {
		fullCount, err := s.Validators.count()
		if err != nil {
			return err
		}
		filteredCount, err := validators.count()
		if err != nil {
			return err
		}
		if fullCount == filteredCount {
			if s.Page.Validate == nil {
				return linkDesktopStateObjectPending("Page.Validate() actual virtual slot")
			}
			return s.Page.Validate()
		}
	}
	for index := int32(0); ; index++ {
		count, err := validators.count()
		if err != nil || index >= count {
			return err
		}
		validator, err := validators.item(index)
		if err != nil {
			return err
		}
		if err := linkDesktopRunValidator(validator); err != nil {
			return err
		}
	}
}

func (s *linkDesktopPageValidatorState) isValid() (bool, error) {
	if !s.Validated {
		return false, linkDesktopStateFailure("Web.HttpException", "IsValid_Cant_Be_Called")
	}
	if s.Validators == nil {
		return true, nil
	}
	validators := s.validators()
	count, err := validators.count()
	if err != nil {
		return false, err
	}
	for index := int32(0); index < count; index++ {
		validator, err := validators.item(index)
		if err != nil {
			return false, err
		}
		if validator == nil {
			return false, linkDesktopStateFailure("NullReferenceException", "IValidator.IsValid receiver")
		}
		if validator.IsValid == nil {
			return false, linkDesktopStateObjectPending("IValidator.IsValid actual virtual slot")
		}
		valid, err := validator.IsValid()
		if err != nil || !valid {
			return valid, err
		}
	}
	return true, nil
}

func (o *linkDesktopPageValidatorOwner) bindPage(page *linkDesktopPageDispatch) (*linkDesktopPageValidatorState, error) {
	if o == nil || o.Dispatch == nil || o.Pages == nil || page == nil || page.Owner != o.Dispatch || o.Dispatch.Pages[page.Event] != page || o.Pages[page] != nil || page.Validate != nil {
		return nil, linkDesktopStateObjectPending("Page validator original type/owner/virtual binding")
	}
	state := &linkDesktopPageValidatorState{Owner: o, Page: page}
	o.Pages[page] = state
	page.Validate = state.validateBase
	return state, nil
}

func (o *linkDesktopPageValidatorOwner) bindTextBoxes(inputs *linkDesktopTextBoxStateOwner) error {
	if o == nil || o.Dispatch == nil || inputs == nil || inputs.Dispatch != o.Dispatch || inputs.ValidatePage != nil {
		return linkDesktopStateObjectPending("TextBox/Page validator same-owner service binding")
	}
	inputs.ValidatePage = func(page *linkDesktopPageDispatch, group legacy.Text) error {
		state := o.Pages[page]
		if state == nil {
			return linkDesktopStateObjectPending("TextBox validator Page not registered in same owner")
		}
		return state.validateGroup(group)
	}
	return nil
}
