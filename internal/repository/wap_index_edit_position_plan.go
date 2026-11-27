package repository

import (
	"errors"
	"fmt"
	"reflect"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWapIndexEditPositionPlanPending = errors.New("WapIndexEdit position SQL shape pending")

// A parsed command is not permission to execute. Position is the original
// NVarChar value, not a UTF8/CP936 value or a column-width-truncated string.
type WapIndexEditPositionPlan struct {
	Table      string
	Column     string
	Query      string
	Position   legacy.Text
	SiteID     int64
	ClassID    int64
	HasClassID bool
}

func ParseWapIndexEditPositionPlan(command auth.WapIndexEditPositionCommand) (WapIndexEditPositionPlan, error) {
	plan := WapIndexEditPositionPlan{}
	pending := func(reason string) (WapIndexEditPositionPlan, error) {
		return WapIndexEditPositionPlan{}, fmt.Errorf("%w: %s", ErrWapIndexEditPositionPlanPending, reason)
	}
	if command.CommandType != 1 {
		return pending("CommandType")
	}
	names := []string{"@siteposition", "@siteid"}
	switch {
	case reflect.DeepEqual(command.SQL, legacy.TextFromString(auth.WapIndexEditPositionUserSQL)):
		plan.Table, plan.Column, plan.Query = "user", "siteposition", "UPDATE `user` SET `siteposition`=? WHERE `userid`=?"
	case reflect.DeepEqual(command.SQL, legacy.TextFromString(auth.WapIndexEditPositionClassSQL)):
		plan.Table, plan.Column, plan.Query = "class", "position", "UPDATE `class` SET `position`=? WHERE `userid`=? AND `classid`=?"
		plan.HasClassID = true
		names = []string{"@position", "@siteid", "@classid"}
	default:
		return pending("SQL")
	}
	if len(command.Parameters) != len(names) {
		return pending("parameter count")
	}
	for n, parameter := range command.Parameters {
		wantType := 0
		if n == 0 {
			wantType = 12
		}
		if parameter.Name != names[n] || parameter.SQLType != wantType || parameter.DeclaredSize != 0 || parameter.Direction != 1 {
			return pending("parameter declaration")
		}
		if n == 0 {
			value, ok := parameter.Value.(legacy.Text)
			if !ok || parameter.Size != len(value) {
				return pending("NVarChar value")
			}
			if value != nil {
				plan.Position = append(legacy.Text{}, value...)
			}
			continue
		}
		value, ok := parameter.Value.(int64)
		if !ok || parameter.Size != 0 {
			return pending("BigInt value")
		}
		if n == 1 {
			plan.SiteID = value
		} else {
			plan.ClassID = value
		}
	}
	// classid=0 has a different original branch and must not be retargeted.
	if plan.HasClassID && plan.ClassID == 0 {
		return pending("non-root branch key")
	}
	return plan, nil
}
