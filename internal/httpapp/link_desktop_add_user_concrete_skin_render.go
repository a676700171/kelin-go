package httpapp

import "kelin-go/internal/legacy"

type linkDesktopAddUserConcreteSkinSteps struct {
	ApplyControlStyleSheet       func(page, control *linkDesktopControlRuntime) (bool, error)
	StyleAlreadyAppliedException func() error
}

// ApplyStyleSheetSkin 06002E96 uses its Page ARGUMENT, not get_Page or a forced
// PageField. Page's real style-sheet method and localized exception are pending
// providers; no false theme/default result is invented when they are missing.
func linkDesktopAddUserConcreteApplyStyleSheetSkin(p *linkDesktopAddUserOrderedProvider, control, page *linkDesktopControlRuntime, steps linkDesktopAddUserConcreteSkinSteps) error {
	if page == nil {
		return nil
	}
	state, err := linkDesktopAddUserConcreteControl(p, control)
	if err != nil {
		return err
	}
	applied, err := linkDesktopAddUserConcreteFlagsItem(state, 16384)
	if err != nil {
		return err
	}
	if applied {
		if steps.StyleAlreadyAppliedException == nil {
			return linkDesktopStateObjectPending("original StyleSheetAreadyAppliedOnControl localized exception")
		}
		err := steps.StyleAlreadyAppliedException()
		if err == nil {
			return linkDesktopStateObjectPending("original skin exception provider returned no exception")
		}
		return err
	}
	if steps.ApplyControlStyleSheet == nil {
		return linkDesktopStateObjectPending("actual Page.ApplyControlStyleSheet")
	}
	result, err := steps.ApplyControlStyleSheet(page, control)
	if err != nil || !result {
		return err
	}
	return linkDesktopAddUserConcreteFlagsSet(state, 16384)
}

type linkDesktopAddUserConcreteRenderRareFields struct {
	RenderMethod *linkDesktopAddUserOrderedDelegate
}

type linkDesktopAddUserConcreteRenderMethodSteps struct {
	RareFieldsEnsured func(*linkDesktopControlRuntime) (*linkDesktopAddUserConcreteRenderRareFields, error)
	GetControls       func(*linkDesktopControlRuntime) (*linkDesktopControlCollectionState, error)
	SetReadOnly       func(*linkDesktopControlCollectionState, legacy.Text) (legacy.Text, error)
}

// SetRenderMethodDelegate 06002EE5 commits the delegate before fetching the
// collection and setting the RAW key (there is no SR.GetString call here).
// The shared rare fields/actual virtual getter must be provided, not allocated
// as an unrelated synthetic receiver merely to make this setter succeed.
func linkDesktopAddUserConcreteSetRenderMethod(control *linkDesktopControlRuntime, method *linkDesktopAddUserOrderedDelegate, steps linkDesktopAddUserConcreteRenderMethodSteps) error {
	if steps.RareFieldsEnsured == nil {
		return linkDesktopStateObjectPending("actual Control.get_RareFieldsEnsured shared receiver")
	}
	rare, err := steps.RareFieldsEnsured(control)
	if err != nil {
		return err
	}
	if rare == nil {
		return linkDesktopStateFailure("NullReferenceException", "ControlRareFields.RenderMethod store")
	}
	rare.RenderMethod = method
	if steps.GetControls == nil {
		return linkDesktopStateObjectPending("actual render-method Control.get_Controls")
	}
	collection, err := steps.GetControls(control)
	if err != nil {
		return err
	}
	if collection == nil {
		return linkDesktopStateFailure("NullReferenceException", "ControlCollection.SetCollectionReadOnly receiver")
	}
	if steps.SetReadOnly == nil {
		return linkDesktopStateObjectPending("actual ControlCollection.SetCollectionReadOnly")
	}
	_, err = steps.SetReadOnly(collection, legacy.TextFromString("Collection_readonly_Codeblocks"))
	return err
}

// 06002F31 reads/writes the same collection field; it is represented by the
// existing lifecycle owner's per-collection storage, not a global error flag.
func linkDesktopAddUserConcreteSetCollectionReadOnly(collection *linkDesktopControlCollectionState, value legacy.Text) (legacy.Text, error) {
	if collection == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "ControlCollection.SetCollectionReadOnly receiver")
	}
	if collection.ReadOnlyOwner == nil || collection.Collection == nil {
		return nil, linkDesktopStateObjectPending("actual collection read-only field owner")
	}
	return collection.ReadOnlyOwner.setReadOnly(collection.Collection, value)
}
