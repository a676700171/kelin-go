package repository

import (
	"context"
	"errors"
	"sync"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeAdminDomainOwner = errors.New("native domain shared owner is unavailable")

var nativeDefaultDomainKey = legacy.TextFromString("NativeDomain:Default")

type nativeDefaultDomainValue struct{ domain legacy.Text }

// One owner is installed in NativeMemberPages before its copies are made and
// is also supplied to NativeAdminSite. Only domain is cached: contact notices,
// locks and all other DomainName fields remain fresh database observations.
type NativeAdminDirectDomainOwner struct {
	mu          sync.Mutex
	store       *NativeAdminDirectDomainRepository
	application *auth.WAPApplicationState
}

func NewNativeAdminDirectDomainOwner(store *NativeAdminDirectDomainRepository, application *auth.WAPApplicationState) (*NativeAdminDirectDomainOwner, error) {
	if application == nil || store.Validate() != nil {
		return nil, ErrNativeAdminDomainOwner
	}
	return &NativeAdminDirectDomainOwner{store: store, application: application}, nil
}

func (o *NativeAdminDirectDomainOwner) Validate() error {
	if o == nil || o.application == nil || o.store.Validate() != nil {
		return ErrNativeAdminDomainOwner
	}
	return nil
}

func (o *NativeAdminDirectDomainOwner) BoundTo(application *auth.WAPApplicationState) bool {
	return o.Validate() == nil && application != nil && o.application == application
}

func (o *NativeAdminDirectDomainOwner) Store() *NativeAdminDirectDomainRepository {
	if o.Validate() != nil {
		return nil
	}
	return o.store
}

func cloneNativeDomain(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

func (o *NativeAdminDirectDomainOwner) ResetDefaultDomain() error {
	if err := o.Validate(); err != nil {
		return err
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	// The same key is consumed below. Never clear unrelated Application state.
	return o.application.Set(nativeDefaultDomainKey, nil)
}

func (o *NativeAdminDirectDomainOwner) GetWAPAdminDomain(ctx context.Context, id int64) (*auth.WAPAdminDomainModel, error) {
	if err := o.Validate(); err != nil {
		return nil, err
	}
	if id != 1 {
		return o.store.model(ctx, nativeDirectDomainModelIDQuery, id)
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	model, err := o.store.Root(ctx)
	if err != nil || model == nil {
		return model, err
	}
	return o.applyDefaultDomain(model)
}

// Caller holds mu; this small seam tests actual consumed Application behavior
// without substituting a fake native store in production construction.
func (o *NativeAdminDirectDomainOwner) applyDefaultDomain(model *auth.WAPAdminDomainModel) (*auth.WAPAdminDomainModel, error) {
	value, _, err := o.application.Get(nativeDefaultDomainKey)
	if err != nil {
		return nil, err
	}
	cached, ok := value.(nativeDefaultDomainValue)
	if !ok || len(cached.domain) == 0 {
		if value != nil && !ok {
			return nil, ErrNativeAdminDomainOwner
		}
		cached = nativeDefaultDomainValue{domain: cloneNativeDomain(model.Domain)}
		if err := o.application.Set(nativeDefaultDomainKey, cached); err != nil {
			return nil, err
		}
	}
	copy := *model
	copy.Domain = cloneNativeDomain(cached.domain)
	return &copy, nil
}
