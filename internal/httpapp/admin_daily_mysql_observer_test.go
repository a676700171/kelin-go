package httpapp

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// This owned-fixture observer forwards every real operation exactly once.
// It records failures without replacing authorization, storage or Visit.
type ownedAdminDailyFlow struct {
	LegacyFlow
	t *testing.T
}

type ownedAdminOperationObserver struct {
	auth.NativeAdminOperationStore
	t *testing.T
}

func (s ownedAdminOperationObserver) VisitAdminOperation(ctx context.Context, key auth.NativeAdminOperationKey) error {
	err := s.NativeAdminOperationStore.VisitAdminOperation(ctx, key)
	if err != nil {
		s.t.Logf("owned native operation Visit error: %v", err)
	}
	return err
}

func (s ownedAdminOperationObserver) ReadAdminOperationFlag(ctx context.Context, key auth.NativeAdminOperationKey) (legacy.Text, error) {
	flag, err := s.NativeAdminOperationStore.ReadAdminOperationFlag(ctx, key)
	if err != nil {
		s.t.Logf("owned native operation flag error: %v", err)
	}
	return flag, err
}

func (s ownedAdminOperationObserver) AppendAdminOperationApproval(ctx context.Context, key auth.NativeAdminOperationKey, old legacy.Text) (bool, error) {
	confirmed, err := s.NativeAdminOperationStore.AppendAdminOperationApproval(ctx, key, old)
	if err != nil {
		s.t.Logf("owned native operation approval error: %v", err)
	}
	return confirmed, err
}

func (f ownedAdminDailyFlow) ServeNativeAdminDefaults(ctx context.Context, r *http.Request) (Response, error) {
	if f.WAPSettings == nil {
		return Response{}, auth.ErrNativeAdminOperationDependencies
	}
	instance, err := f.WAPSettings.GetAppString(legacy.TextFromString("InstanceName"))
	if err != nil {
		return Response{}, err
	}
	backend := repository.NativeAdminDefaultsRepository{Runtime: f.WAPBLL, Instance: instance}
	factory := func(ctx context.Context, siteID, userID int64, request *http.Request) (nativeAdminOperationServices, error) {
		services, err := f.nativeAdminOperationServices(ctx, siteID, userID, request)
		if err == nil && !slices.Equal(services.Instance, instance) {
			return nativeAdminOperationServices{}, auth.ErrNativeAdminOperationDependencies
		}
		return services, err
	}
	return f.serveNativeAdminDefaults(ctx, r, backend, factory)
}
