package auth

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminForumWebScopedCommandInput      = errors.New("invalid native scoped WEB forum command")
	ErrNativeAdminForumWebScopedCommandDependency = errors.New("native scoped WEB forum command dependency is not admitted")
)

type NativeAdminForumWebScopedCommandRequest struct {
	Command, Selection string
	Value              int64
}

func (r NativeAdminForumWebScopedCommandRequest) Valid() bool {
	switch r.Command {
	case "top", "good":
		return r.Value == 1
	case "canceltop", "cancelgood":
		return r.Value == 0
	case "myitem":
		return r.Value > 0
	case "mytopic":
		return r.Value >= 0
	}
	return false
}

type NativeAdminForumWebScopedCommandAdmission struct {
	SiteID, ActorID, ActorSiteID, OwnerID int64
	Role, Command                         string
	Value                                 int64
	Index                                 int
	PostID                                int64
}

func (a NativeAdminForumWebScopedCommandAdmission) ScopeValid() bool {
	if a.SiteID <= 0 || a.ActorID <= 0 || a.ActorSiteID <= 0 || a.OwnerID != a.SiteID || !(NativeAdminForumWebScopedCommandRequest{Command: a.Command, Value: a.Value}).Valid() {
		return false
	}
	switch a.Role {
	case "00":
		return true
	case "01", "03", "04":
		return a.ActorSiteID == a.SiteID
	}
	return false
}

func (a NativeAdminForumWebScopedCommandAdmission) Valid() bool {
	return a.ScopeValid() && a.Index >= 0 && a.PostID > 0
}

type NativeAdminForumWebScopedCommandAuthorizer interface {
	AuthorizeNativeAdminForumWebScopedCommandBatch(context.Context, NativeAdminForumWebScopedCommandRequest) (NativeAdminForumWebScopedCommandAdmission, error)
	AuthorizeNativeAdminForumWebScopedCommandItem(context.Context, int, int64, int64) (NativeAdminForumWebScopedCommandAdmission, error)
	RevalidateNativeAdminForumWebScopedCommand(context.Context, NativeAdminForumWebScopedCommandAdmission) error
}

type NativeAdminForumWebScopedCommandEntry struct {
	Index                  int
	PostID, Value, Matched int64
	Attempted, Confirmed   bool
}

type NativeAdminForumWebScopedCommandResult struct {
	Entries      []NativeAdminForumWebScopedCommandEntry
	Complete     bool
	FailureStage string
	Refreshes    int
}

type NativeAdminForumWebScopedCommandLease interface {
	Apply(context.Context, int, int64, int64) (NativeAdminForumWebScopedCommandEntry, error)
	Close() error
}

// The authorizer is supplied by this request. Repositories must not cache a
// previous HTTP request's principal, Session or selected dropdown value.
type NativeAdminForumWebScopedCommandWriter interface {
	OpenNativeAdminForumWebScopedCommand(context.Context, NativeAdminForumWebScopedCommandRequest, NativeAdminForumWebScopedCommandAuthorizer) (NativeAdminForumWebScopedCommandLease, error)
}

func NativeAdminForumWebScopedCommandMissing(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

// Parse at each original DOM position: a malformed later token must not erase
// a previous autocommitted item. Refresh and Session receipts belong to content.
func ApplyNativeAdminForumWebScopedCommand(ctx context.Context, request NativeAdminForumWebScopedCommandRequest, writer NativeAdminForumWebScopedCommandWriter, authorizer NativeAdminForumWebScopedCommandAuthorizer) (out NativeAdminForumWebScopedCommandResult, err error) {
	out.Entries = []NativeAdminForumWebScopedCommandEntry{}
	if !request.Valid() {
		out.FailureStage = "input"
		return out, ErrNativeAdminForumWebScopedCommandInput
	}
	if ctx == nil || NativeAdminForumWebScopedCommandMissing(writer) || NativeAdminForumWebScopedCommandMissing(authorizer) {
		out.FailureStage = "dependency"
		return out, ErrNativeAdminForumWebScopedCommandDependency
	}
	if err := ctx.Err(); err != nil {
		out.FailureStage = "open"
		return out, err
	}
	if request.Selection == "" {
		return out, nil
	}
	lease, err := writer.OpenNativeAdminForumWebScopedCommand(ctx, request, authorizer)
	if err != nil {
		out.FailureStage = "open"
		return out, err
	}
	if NativeAdminForumWebScopedCommandMissing(lease) {
		out.FailureStage = "open"
		return out, ErrNativeAdminForumWebScopedCommandDependency
	}
	closed := false
	defer func() {
		if !closed {
			err = errors.Join(err, lease.Close())
		}
	}()
	parts := strings.Split(request.Selection, ",")
	for index, raw := range parts {
		id, parseErr := legacy.ParseInt64(legacy.TextFromString(raw).Trim().String())
		if parseErr != nil || id <= 0 {
			out.FailureStage = "input"
			err = errors.Join(ErrNativeAdminForumWebScopedCommandInput, parseErr)
			break
		}
		entry, itemErr := lease.Apply(ctx, index, id, request.Value)
		if entry.Index != index || entry.PostID != id || entry.Value != request.Value || entry.Matched < 0 || entry.Matched > 1 || entry.Confirmed && !entry.Attempted || !entry.Attempted && entry.Matched != 0 {
			entry = NativeAdminForumWebScopedCommandEntry{Index: index, PostID: id, Value: request.Value, Attempted: entry.Attempted}
			itemErr = errors.Join(itemErr, ErrNativeAdminForumWebScopedCommandDependency)
		}
		out.Entries = append(out.Entries, entry)
		if itemErr != nil || !entry.Confirmed {
			out.FailureStage = "item"
			err = errors.Join(itemErr, ErrNativeAdminForumWebScopedCommandDependency)
			break
		}
	}
	closed = true
	if closeErr := lease.Close(); closeErr != nil {
		if out.FailureStage == "" {
			out.FailureStage = "close"
		}
		err = errors.Join(err, closeErr)
	}
	out.Complete = err == nil && len(out.Entries) == len(parts)
	return out, err
}
