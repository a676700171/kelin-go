package auth

import (
	"context"

	"kelin-go/internal/legacy"
)

const WAPReferenceLockUserCommand = "SELECT lockdate, DATEDIFF(dd, GETDATE(), operdate + lockdate) AS dd FROM user_lock where siteid=@siteid and (classid=@classid or classid=0) and lockuserid=@userid"

type WAPReferenceLockUserParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPReferenceLockUserSteps struct {
	Guard          WAPReplyGuardSteps
	ExecuteDataset func(any, int32, legacy.Text, []*WAPReferenceLockUserParameter) (*WAPCounterDataset, error)
}

type WAPReferenceLockUserConnection interface {
	QueryWAPReferenceLockUser(context.Context, int32, legacy.Text, []*WAPReferenceLockUserParameter) (*WAPCounterDataset, error)
}

// S validates inputs before building BigInt parameters, then reads _ConnStr.
// F retains its distinct raw-SQL helper; neither variant owns an inner catch.
func IsWAPReferenceLockUser(site, user, class legacy.Text, p WAPReferenceLockUserSteps) (result int64, err error) {
	defer replyGuardRecover(&err)
	r := replyGuardRun{p.Guard}
	for _, value := range []legacy.Text{site, user, class} {
		numeric := replyGuardOperation(r, "numeric", "", []any{value}, func() (bool, error) {
			r.need(p.Guard.IsNumeric != nil, "S WapTool.IsNumeric")
			return p.Guard.IsNumeric(value)
		})
		if !numeric {
			return -1, nil
		}
	}
	parameters := make([]*WAPReferenceLockUserParameter, 3)
	for i, field := range []struct {
		name  string
		value legacy.Text
	}{{"@siteid", site}, {"@classid", class}, {"@userid", user}} {
		parameter := replyGuardOperation(r, "parameter", field.name, []any{legacy.TextFromString(field.name), int32(0)}, func() (*WAPReferenceLockUserParameter, error) {
			return &WAPReferenceLockUserParameter{Name: legacy.TextFromString(field.name), Type: 0}, nil
		})
		value := r.parse(field.value)
		replyGuardOperation(r, "parameter-value", field.name, []any{parameter, value}, func() (bool, error) {
			parameter.Value = value
			return true, nil
		})
		parameters[i] = parameter
	}
	owner := r.connection()
	source := legacy.TextFromString(WAPReferenceLockUserCommand)
	data := replyGuardOperation(r, "query", "", []any{owner, source, parameters}, func() (*WAPCounterDataset, error) {
		r.need(p.ExecuteDataset != nil, "S parameterized DbHelperSQL.ExecuteDataset")
		return p.ExecuteDataset(owner, 1, source, parameters)
	})
	lock, dd := int64(-1), int64(0)
	if data != nil && r.count(data) > 0 {
		lock = r.parse(r.text(data, "lockdate"))
		dd = r.parse(r.text(data, "dd"))
	}
	if lock == 0 {
		return 0, nil
	}
	if dd == 0 {
		return -1, nil
	}
	return dd, nil
}

func (r *WAPCacheRuntime) ReferenceLockUserSteps(ctx context.Context) WAPReferenceLockUserSteps {
	guard := r.ReplyGuardSteps(ctx)
	// S Numeric is selected by the caller; the F default accepts negative inputs.
	guard.IsNumeric = nil
	return WAPReferenceLockUserSteps{
		Guard: guard,
		ExecuteDataset: func(owner any, command int32, source legacy.Text, parameters []*WAPReferenceLockUserParameter) (*WAPCounterDataset, error) {
			connection, ok := owner.(WAPReferenceLockUserConnection)
			if !ok {
				return nil, replyGuardPending("saved S WapTool parameterized command adapter")
			}
			return connection.QueryWAPReferenceLockUser(ctx, command, source, parameters)
		},
	}
}
