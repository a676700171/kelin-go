package httpapp

import (
	"context"
	"errors"
	"net/http"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeAdminUserAccessExpiryService struct {
	reads   *NativeAdminReads
	command func(repository.NativeAdminUserAccessExpiryAuthorizer) (repository.NativeAdminUserAccessExpiryWriter, error)
}

// The production constructor binds both concrete providers to the exact same
// read/command pools and current UserDDL witness used by the existing writer.
func NewNativeAdminUserAccessExpiryService(reads *NativeAdminReads, pool repository.NativeAdminDirectPool, schema repository.NativeAdminUserBulkLockSchema) (*NativeAdminUserAccessExpiryService, error) {
	if reads == nil {
		return nil, repository.ErrNativeAdminUserAccessExpiryDependency
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	var userPool, accountPool repository.NativeAdminDirectPool
	switch users := reads.dependencies.Users.(type) {
	case repository.NativeAdminDirectUsersRepository:
		userPool = users.Pool
	case *repository.NativeAdminDirectUsersRepository:
		if users == nil {
			return nil, repository.ErrNativeAdminUserAccessExpiryDependency
		}
		userPool = users.Pool
	default:
		return nil, repository.ErrNativeAdminUserAccessExpiryDependency
	}
	switch accounts := reads.dependencies.Accounts.(type) {
	case repository.NativeAdminDirectAccountsRepository:
		accountPool = accounts.Pool
	case *repository.NativeAdminDirectAccountsRepository:
		if accounts == nil {
			return nil, repository.ErrNativeAdminUserAccessExpiryDependency
		}
		accountPool = accounts.Pool
	default:
		return nil, repository.ErrNativeAdminUserAccessExpiryDependency
	}
	if userPool != pool || accountPool != pool {
		return nil, repository.ErrNativeAdminUserAccessExpiryDependency
	}
	service := &NativeAdminUserAccessExpiryService{reads: reads}
	service.command = func(authorizer repository.NativeAdminUserAccessExpiryAuthorizer) (repository.NativeAdminUserAccessExpiryWriter, error) {
		return repository.NewNativeAdminDirectUserAccessExpiryRepository(pool, schema, authorizer)
	}
	if _, err := service.command(&nativeAdminUserAccessExpiryAuthorizer{}); err != nil {
		return nil, err
	}
	return service, nil
}

func (s *NativeAdminReads) InstallNativeAdminUserAccessExpiry(service *NativeAdminUserAccessExpiryService) error {
	if s == nil || service == nil || service.reads != s || service.command == nil || s.userAccessExpiry != nil {
		return repository.ErrNativeAdminUserAccessExpiryDependency
	}
	s.userAccessExpiry = service
	return nil
}

type NativeAdminUserAccessExpiryResult struct {
	Texts                    map[int64]string
	Entries                  []repository.NativeAdminUserAccessExpiryReceipt
	Complete, RetryForbidden bool
}

type NativeAdminUserAccessExpiryError struct {
	Result NativeAdminUserAccessExpiryResult
	Cause  error
}

func (e *NativeAdminUserAccessExpiryError) Error() string {
	return "native user access expiry incomplete: " + e.Cause.Error()
}
func (e *NativeAdminUserAccessExpiryError) Unwrap() error { return e.Cause }

func nativeAdminUserAccessExpirySame(a, b repository.NativeAdminUserAccessExpirySnapshot) bool {
	return a.UserID == b.UserID && a.SiteID == b.SiteID && a.Identity == b.Identity && a.RawEndTime == b.RawEndTime &&
		((a.HelperEndTime == nil && b.HelperEndTime == nil) || (a.HelperEndTime != nil && b.HelperEndTime != nil && *a.HelperEndTime == *b.HelperEndTime))
}

type nativeAdminUserAccessExpiryAuthorizer struct {
	service              *NativeAdminUserAccessExpiryService
	page                 *adminPageContext
	request              *http.Request
	expected             repository.NativeAdminUserAccessExpirySnapshot
	scopeSiteID, actorID int64
	role, proof          string
}

func (a *nativeAdminUserAccessExpiryAuthorizer) AuthorizeNativeAdminUserAccessExpiry(ctx context.Context, snapshot repository.NativeAdminUserAccessExpirySnapshot) (repository.NativeAdminUserAccessExpiryAdmission, error) {
	var result repository.NativeAdminUserAccessExpiryAdmission
	if a == nil || a.service == nil || a.service.reads == nil || a.page == nil || a.page.session == nil || a.request == nil || ctx == nil ||
		(a.request.Method != http.MethodGet && a.request.Method != http.MethodPost) || a.proof == "" || !nativeAdminUserAccessExpirySame(a.expected, snapshot) {
		return result, repository.ErrNativeAdminUserAccessExpiryDependency
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	proof, _ := a.page.session.GetString(nativeAdminLoginProofKey)
	if proof != a.proof {
		return result, repository.ErrNativeAdminUserAccessExpiryDenied
	}
	actor, owner, siteID, ok, err := a.service.reads.fresh(ctx, a.page)
	if err != nil {
		return result, err
	}
	if !ok || actor == nil || owner == nil || siteID != a.scopeSiteID || actor.UserID != a.actorID || actor.ManagerLevel != a.role ||
		(a.role != "00" && a.role != "01") || (a.role != "00" && snapshot.SiteID != siteID) {
		return result, repository.ErrNativeAdminUserAccessExpiryDenied
	}
	services, err := newDirectNativeAdminOperationFactory(a.service.reads.dependencies.Accounts, a.service.reads.dependencies.Settings, a.service.reads.dependencies.Matching, a.service.reads.dependencies.Now)(ctx, siteID, actor.UserID, a.request)
	if err != nil {
		return result, err
	}
	if services.Identity == nil || services.Identity.SiteID != siteID || services.Identity.UserID != actor.UserID || services.Identity.ManagerLevel.String() != actor.ManagerLevel {
		return result, repository.ErrNativeAdminUserAccessExpiryDenied
	}
	gate, err := services.Authorization.Authorize(ctx, services.Identity, legacyIP(a.request), legacy.Text{})
	if err != nil {
		return result, err
	}
	if gate.Outcome != auth.NativeAdminOperationGranted || gate.SiteID != siteID || gate.UserID != actor.UserID || len(gate.SetCookies) != 0 {
		return result, repository.ErrNativeAdminUserAccessExpiryDenied
	}
	result = repository.NativeAdminUserAccessExpiryAdmission{ScopeSiteID: siteID, ActorSiteID: actor.SiteID, ActorID: actor.UserID, OwnerID: owner.UserID, UserID: snapshot.UserID, TargetSiteID: snapshot.SiteID, ActorRole: actor.ManagerLevel}
	if !result.Valid() {
		return repository.NativeAdminUserAccessExpiryAdmission{}, repository.ErrNativeAdminUserAccessExpiryDenied
	}
	return result, nil
}

func (s *NativeAdminUserAccessExpiryService) project(ctx context.Context, r *http.Request, page *adminPageContext, users []repository.AdminManagedUser, siteID, actorID int64, role string) (result NativeAdminUserAccessExpiryResult, err error) {
	result.Texts = make(map[int64]string, len(users))
	if s == nil || s.reads == nil || s.command == nil || ctx == nil || r == nil || page == nil || page.session == nil {
		return result, repository.ErrNativeAdminUserAccessExpiryDependency
	}
	proof, _ := page.session.GetString(nativeAdminLoginProofKey)
	if proof == "" || (role != "00" && role != "01") {
		return result, repository.ErrNativeAdminUserAccessExpiryDenied
	}
	defer func() {
		if err != nil {
			result.Texts = nil
		}
	}()
	// Freeze all provider-owned buffers before the first row's clock/effect.
	snapshots := make([]repository.NativeAdminUserAccessExpirySnapshot, len(users))
	seen := make(map[int64]bool, len(users))
	for i, user := range users {
		if user.AccessExpiry == nil || user.AccessExpiry.UserID != user.UserID || user.AccessExpiry.SiteID != user.SiteID || seen[user.UserID] || role != "00" && user.SiteID != siteID {
			return result, repository.ErrNativeAdminUserAccessExpiryConflict
		}
		snapshots[i] = user.AccessExpiry.Clone()
		if err := snapshots[i].Validate(); err != nil {
			return result, err
		}
		identity, identityPresent := user.Values["SessionTimeout"]
		end, endPresent := user.Values["endTime"]
		if identityPresent != snapshots[i].Identity.Valid || identityPresent && identity != snapshots[i].Identity.String ||
			endPresent != snapshots[i].RawEndTime.Valid || endPresent && end != snapshots[i].RawEndTime.String[:19] {
			return result, repository.ErrNativeAdminUserAccessExpiryConflict
		}
		seen[user.UserID] = true
	}
	for _, snapshot := range snapshots {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		plan, err := repository.PlanNativeAdminUserAccessExpiry(snapshot, func() (legacy.CLRDateTimeValue, error) {
			if s.reads.dependencies.Now == nil {
				return legacy.CLRDateTimeValue{}, repository.ErrNativeAdminUserAccessExpiryDependency
			}
			return legacy.CLRBusinessDateTime(s.reads.dependencies.Now(), 2)
		})
		if err != nil {
			return result, err
		}
		receipt := repository.NativeAdminUserAccessExpiryReceipt{UserID: snapshot.UserID, SiteID: snapshot.SiteID, State: "not_due"}
		if plan.Unlimited {
			receipt.State = "unlimited"
		}
		if plan.RequiresClear {
			authorizer := &nativeAdminUserAccessExpiryAuthorizer{service: s, page: page, request: r, expected: snapshot.Clone(), scopeSiteID: siteID, actorID: actorID, role: role, proof: proof}
			writer, err := s.command(authorizer)
			if err != nil || nativeMemberLoginMissing(writer) {
				return result, errors.Join(repository.ErrNativeAdminUserAccessExpiryDependency, err)
			}
			receipt, err = writer.ClearNativeAdminUserAccessExpiry(ctx, plan.Snapshot.Clone())
			result.Entries = append(result.Entries, receipt)
			result.RetryForbidden = result.RetryForbidden || receipt.Attempted
			if err != nil {
				return result, err
			}
			if receipt.UserID != snapshot.UserID || receipt.SiteID != snapshot.SiteID || receipt.State != "clear_confirmed" || !receipt.Attempted || !receipt.Confirmed || receipt.Affected != 1 {
				return result, repository.ErrNativeAdminUserAccessExpiryUnconfirmed
			}
		} else {
			result.Entries = append(result.Entries, receipt)
		}
		result.Texts[snapshot.UserID] = plan.Text
	}
	result.Complete = true
	return result, nil
}
