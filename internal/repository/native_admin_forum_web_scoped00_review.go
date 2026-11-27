package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"

	"kelin-go/internal/auth"
)

// This is a separate site-bound WEB00 writer. The old global repository supplies
// only its proven full schema/snapshot/CAS helpers, never its id-only Apply.
type NativeAdminForumWebScoped00ReviewRepository struct {
	base *NativeAdminDirectForumReviewRepository
}

func NewNativeAdminForumWebScoped00ReviewRepository(pool NativeAdminDirectPool, schema NativeAdminForumReviewSchema, authorizer auth.NativeAdminForumReviewAuthorizer) (*NativeAdminForumWebScoped00ReviewRepository, error) {
	base, err := NewNativeAdminDirectForumReviewRepository(pool, schema, authorizer)
	if err != nil {
		return nil, err
	}
	return &NativeAdminForumWebScoped00ReviewRepository{base: base}, nil
}

type nativeAdminForumWebScoped00ReviewLease struct {
	r      *NativeAdminDirectForumReviewRepository
	conn   *sql.Conn
	ctx    context.Context
	cancel context.CancelFunc
	batch  auth.NativeAdminForumReviewAdmission
	closed bool
}

func (r *NativeAdminForumWebScoped00ReviewRepository) OpenNativeAdminScopedForumReview(ctx context.Context, request auth.NativeAdminForumReviewRequest, desired int64) (auth.NativeAdminForumReviewLease, error) {
	if r == nil || r.base == nil || ctx == nil || request.Command != "check" && request.Command != "uncheck" || request.Command == "check" && desired != 0 || request.Command == "uncheck" && desired != 1 {
		return nil, ErrNativeAdminDirectForumReview
	}
	batch, err := r.base.authorizer.AuthorizeNativeAdminForumReviewBatch(ctx, request, desired)
	if err != nil {
		return nil, err
	}
	if !batch.ScopeValid() || batch.Index != -1 || batch.PostID != 0 || batch.Desired != desired {
		return nil, ErrNativeAdminDirectForumReviewDenied
	}
	conn, leased, cancel, err := r.base.pool.OpenCommand(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	if err := r.base.guard(leased, conn, 8192); err != nil {
		err = errors.Join(err, conn.Close())
		cancel()
		return nil, err
	}
	return &nativeAdminForumWebScoped00ReviewLease{r: r.base, conn: conn, ctx: leased, cancel: cancel, batch: batch}, nil
}

func (l *nativeAdminForumWebScoped00ReviewLease) Close() error {
	if l == nil || l.closed || l.conn == nil {
		return ErrNativeAdminDirectForumReview
	}
	l.closed = true
	defer l.cancel()
	return l.conn.Close()
}

func nativeAdminForumWebScoped00ReviewSQL(columns []string, post, actor, owner []sql.NullString, admission auth.NativeAdminForumReviewAdmission) (string, []any, int64, error) {
	if post != nil && (len(post) != 37 || post[1] != (sql.NullString{String: strconv.FormatInt(admission.ScopeSiteID, 10), Valid: true})) {
		return "", nil, 0, ErrNativeAdminDirectForumReviewDenied
	}
	query, args, packet, err := nativeAdminForumReviewSQL(columns, post, actor, owner, admission)
	if err != nil {
		return "", nil, 0, err
	}
	const suffix = " AND t.`userid`=?"
	if packet > math.MaxInt64-int64(len(suffix))-64 {
		return "", nil, 0, ErrNativeAdminDirectForumReview
	}
	// Explicit original userid scope is required even for an absent target; no
	// invocation can fall back to the existing global id-only UPDATE statement.
	return query + suffix, append(args, admission.ScopeSiteID), packet + int64(len(suffix)) + 64, nil
}

func (l *nativeAdminForumWebScoped00ReviewLease) Apply(ctx context.Context, index int, id, desired int64) (entry auth.NativeAdminForumReviewEntry, err error) {
	entry = auth.NativeAdminForumReviewEntry{Index: index, PostID: id, Desired: desired}
	if l == nil || l.closed || l.r == nil || l.conn == nil || ctx == nil || index < 0 || id <= 0 || desired != l.batch.Desired {
		return entry, ErrNativeAdminDirectForumReview
	}
	if err := ctx.Err(); err != nil {
		return entry, err
	}
	ctx = l.ctx
	r := l.r
	a, err := r.authorizer.AuthorizeNativeAdminForumReviewItem(ctx, index, id, desired)
	if err != nil {
		return entry, err
	}
	want := l.batch
	want.Index, want.PostID = index, id
	if !a.Valid() || a != want {
		return entry, ErrNativeAdminDirectForumReviewDenied
	}
	if err := r.guard(ctx, l.conn, 8192); err != nil {
		return entry, err
	}
	actor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return entry, err
	}
	owner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.ScopeSiteID, a.OwnerID)
	if err != nil {
		return entry, err
	}
	before, err := nativeAdminScopedForumReviewTarget(ctx, l.conn, a.ScopeSiteID, id)
	if err != nil {
		return entry, err
	}
	query, args, packet, err := nativeAdminForumWebScoped00ReviewSQL(r.userColumns, before, actor, owner, a)
	if err != nil {
		return entry, err
	}
	if err := r.guard(ctx, l.conn, packet); err != nil {
		return entry, err
	}
	if err := r.authorizer.RevalidateNativeAdminForumReview(ctx, a); err != nil {
		return entry, err
	}
	entry.WriteAttempted = true
	write, err := l.conn.ExecContext(ctx, query, args...)
	if err != nil {
		return entry, err
	}
	count, err := write.RowsAffected()
	wantCount := int64(1)
	if before == nil {
		wantCount = 0
	}
	if err != nil || count != wantCount {
		return entry, errors.Join(err, ErrNativeAdminDirectForumReviewConflict)
	}
	after, err := nativeAdminScopedForumReviewTarget(ctx, l.conn, a.ScopeSiteID, id)
	if err != nil {
		return entry, err
	}
	if !nativeAdminForumReviewReadback(before, after, desired) {
		return entry, ErrNativeAdminDirectForumReviewConflict
	}
	afterActor, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.ActorSiteID, a.ActorID)
	if err != nil {
		return entry, err
	}
	afterOwner, err := nativeAdminDirectReadUserSnapshot(ctx, l.conn, r.userColumns, a.ScopeSiteID, a.OwnerID)
	if err != nil {
		return entry, err
	}
	if !slices.Equal(actor, afterActor) || !slices.Equal(owner, afterOwner) {
		return entry, ErrNativeAdminDirectForumReviewDenied
	}
	if err := r.guard(ctx, l.conn, packet); err != nil {
		return entry, err
	}
	if err := r.authorizer.RevalidateNativeAdminForumReview(ctx, a); err != nil {
		return entry, err
	}
	entry.Confirmed, entry.Matched = true, before != nil
	entry.Changed = before != nil && before[24] != (sql.NullString{String: strconv.FormatInt(desired, 10), Valid: true})
	return entry, nil
}

var _ auth.NativeAdminScopedForumReviewWriter = (*NativeAdminForumWebScoped00ReviewRepository)(nil)
