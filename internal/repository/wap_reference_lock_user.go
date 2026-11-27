package repository

import (
	"context"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func planWAPReferenceLockUser(command int32, source legacy.Text, parameters []*auth.WAPReferenceLockUserParameter) (replyGuardReadPlan, error) {
	plan := replyGuardReadPlan{kind: "lock"}
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPReferenceLockUserCommand)) || len(parameters) != 3 {
		return plan, replyGuardReadPending("S lock fixed CommandType.Text/SQL/three parameters")
	}
	values := []*int64{&plan.site, &plan.class, &plan.user}
	for i, name := range []string{"@siteid", "@classid", "@userid"} {
		p := parameters[i]
		if p == nil || p.Type != 0 || !slices.Equal(p.Name, legacy.TextFromString(name)) {
			return plan, replyGuardReadPending("S lock BigInt parameter name/type/order")
		}
		value, ok := p.Value.(int64)
		if !ok {
			return plan, replyGuardReadPending("S lock boxed Int64 parameter value")
		}
		*values[i] = value
	}
	return plan, nil
}

// Use the saved command handle and typed plan directly, never the F raw lexer.
func (c *WAPBLLConnection) QueryWAPReferenceLockUser(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPReferenceLockUserParameter) (*auth.WAPCounterDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, replyGuardReadPending("saved S WapTool CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPReferenceLockUser(command, source, parameters)
	if err != nil {
		return nil, err
	}
	return queryWAPReplyGuardPlan(ctx, conn, plan)
}
