package httpapp

// This view must address the actual shared OccasionalFields object. A fake
// object inferred from Loading.Occasional/Node.Children is not a field provider.
type linkDesktopAddUserConcreteCollectionFields struct {
	Controls *linkDesktopControlCollectionState
}

type linkDesktopAddUserConcreteCollectionBodySteps struct {
	ReadOccasionalFields   func(*linkDesktopControlRuntime) (*linkDesktopAddUserConcreteCollectionFields, error)
	EnsureOccasionalFields func(*linkDesktopControlRuntime) error
	CreateCollection       func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error)
	StoreControls          func(*linkDesktopAddUserConcreteCollectionFields, *linkDesktopControlCollectionState) error
}

// Actual get_Controls 06002EC9. Every ldfld is read at its original position;
// CreateCollection may mutate the current OccasionalFields pointer, but stfld
// still targets the receiver captured BEFORE that callback. No children are
// created by this getter and no detached collection is attached early.
func linkDesktopAddUserConcreteGetControls(control *linkDesktopControlRuntime, steps linkDesktopAddUserConcreteCollectionBodySteps) (*linkDesktopControlCollectionState, error) {
	read := func() (*linkDesktopAddUserConcreteCollectionFields, error) {
		if control == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "Control.get_Controls receiver")
		}
		if steps.ReadOccasionalFields == nil {
			return nil, linkDesktopStateObjectPending("actual shared Control._occasionalFields getter")
		}
		return steps.ReadOccasionalFields(control)
	}
	fields, err := read()
	if err != nil {
		return nil, err
	}
	create := fields == nil
	if !create {
		fields, err = read()
		if err != nil {
			return nil, err
		}
		if fields == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.Controls load")
		}
		create = fields.Controls == nil
	}
	if create {
		if steps.EnsureOccasionalFields == nil {
			return nil, linkDesktopStateObjectPending("actual Control.EnsureOccasionalFields")
		}
		if err := steps.EnsureOccasionalFields(control); err != nil {
			return nil, err
		}
		captured, err := read()
		if err != nil {
			return nil, err
		}
		if steps.CreateCollection == nil {
			return nil, linkDesktopStateObjectPending("actual virtual Control.CreateControlCollection")
		}
		collection, err := steps.CreateCollection(control)
		if err != nil {
			return nil, err
		}
		if captured == nil {
			return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.Controls store")
		}
		if steps.StoreControls == nil {
			return nil, linkDesktopStateObjectPending("actual shared OccasionalFields.Controls store")
		}
		if err := steps.StoreControls(captured, collection); err != nil {
			return nil, err
		}
	}
	fields, err = read()
	if err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "OccasionalFields.Controls return")
	}
	return fields.Controls, nil
}

// Select only after proving the real virtual CreateControlCollection slot is
// Control's base 06002ECD. The saved ControlCollection constructor establishes
// default capacity/growth and owner; it does not attach itself to its owner.
func linkDesktopAddUserConcreteCreateBaseCollection(control *linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error) {
	return newLinkDesktopControlCollectionDefault(control)
}
