package httpapp

import "sync"

// One mapped application domain owns the ArrayList static field, independently
// of request-local ToolbarList and ArrayList instances. Do not copy this holder
// after its first read, or create a new holder inside a per-request constructor.
type linkDesktopAddUserToolbarArrayStatics struct {
	once       sync.Once
	emptyArray *linkDesktopAddUserToolbarObjectArray
}

var linkDesktopAddUserToolbarApplicationStatics = &linkDesktopAddUserToolbarArrayStatics{}

// Saved mscorlib .cctor 0600166B (168D02000002805C0900042A): new Object[0],
// then store that reference in emptyArray 0400095C. A nonzero-size wrapper keeps
// identity even though the nonnull array backing has zero length. This models
// the successful initializer and serializes its first read; it does not prove
// CLR beforefieldinit scheduling or recoverable type-initialization failures.
func (s *linkDesktopAddUserToolbarArrayStatics) readEmptyArray() (*linkDesktopAddUserToolbarObjectArray, error) {
	if s == nil {
		return nil, linkDesktopStateObjectPending("ArrayList application static-field owner")
	}
	s.once.Do(func() {
		items := &linkDesktopAddUserToolbarObjectArray{Values: make([]any, 0)}
		s.emptyArray = items
	})
	return s.emptyArray, nil
}

// Wire the saved static body to the original ctor's ldsfld slot. Binding does
// not initialize the field early or synthesize auth.Values. ToolbarList live
// Add/enumeration and ArrayList _items replacement remain separate providers.
func bindLinkDesktopAddUserToolbarStaticConstructor(p *linkDesktopAddUserOrderedProvider) (*linkDesktopAddUserToolbarIdentityHost, error) {
	return newLinkDesktopAddUserToolbarIdentityHost(p, linkDesktopAddUserToolbarIdentitySteps{
		ReadEmptyArray: linkDesktopAddUserToolbarApplicationStatics.readEmptyArray,
	})
}
