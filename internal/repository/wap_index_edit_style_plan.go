package repository

import (
	"errors"
	"fmt"
	"reflect"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWapIndexEditStylePlanPending = errors.New("WapIndexEdit default style SQL shape pending")

// Parsing does not grant permission to execute or combine the two statements.
type WapIndexEditStylePlan struct {
	Query            string
	ID, SiteID       int64
	HasSiteID, Clear bool
}

func ParseWapIndexEditStylePlan(command auth.WapIndexEditStyleCommand) (WapIndexEditStylePlan, error) {
	p := WapIndexEditStylePlan{}
	pending := func(reason string) (WapIndexEditStylePlan, error) {
		return WapIndexEditStylePlan{}, fmt.Errorf("%w: %s", ErrWapIndexEditStylePlanPending, reason)
	}
	if command.CommandType != 1 {
		return pending("CommandType")
	}
	switch {
	case reflect.DeepEqual(command.SQL, legacy.TextFromString(auth.WapIndexEditStyleSelectSiteSQL)):
		p.HasSiteID = true
	case reflect.DeepEqual(command.SQL, legacy.TextFromString(auth.WapIndexEditStyleClearSiteSQL)):
		p.HasSiteID, p.Clear = true, true
	case reflect.DeepEqual(command.SQL, legacy.TextFromString(auth.WapIndexEditStyleSelectSystemSQL)):
	case reflect.DeepEqual(command.SQL, legacy.TextFromString(auth.WapIndexEditStyleClearSystemSQL)):
		p.Clear = true
	default:
		return pending("SQL")
	}
	names := []string{"@ID"}
	if p.HasSiteID {
		names = append(names, "@siteid")
	}
	if len(command.Parameters) != len(names) {
		return pending("parameter count")
	}
	for n, parameter := range command.Parameters {
		if parameter.Name != names[n] || parameter.SQLType != 0 || parameter.DeclaredSize != 0 || parameter.Size != 0 || parameter.Direction != 1 {
			return pending("BigInt declaration")
		}
		if n == 0 {
			p.ID = parameter.Value
		} else {
			p.SiteID = parameter.Value
		}
	}
	if p.HasSiteID && p.SiteID == 0 {
		return pending("nonzero site branch")
	}
	value, comparison := "1", "="
	if p.Clear {
		value, comparison = "0", "<>"
	}
	p.Query = "UPDATE `wap2_style` SET `style_type`=" + value + " WHERE `ID`" + comparison + "?"
	if p.HasSiteID {
		p.Query += " AND `siteid`=? AND `issystem`<>1"
	} else {
		p.Query += " AND `issystem`=1"
	}
	return p, nil
}
