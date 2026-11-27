package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

const (
	WapIndexEditStyleSelectSiteSQL   = "update wap2_style set style_type=1 where ID=@ID and siteid=@siteid and issystem<>1"
	WapIndexEditStyleClearSiteSQL    = "update wap2_style set style_type=0 where ID<>@ID and siteid=@siteid and issystem<>1"
	WapIndexEditStyleSelectSystemSQL = "update wap2_style set style_type=1 where ID=@ID and issystem=1"
	WapIndexEditStyleClearSystemSQL  = "update wap2_style set style_type=0 where ID<>@ID and issystem=1"
)

var ErrWapIndexEditStylePending = errors.New("WapIndexEdit default style dependency pending")

type WapIndexEditStyleParameter struct {
	Name                                   string
	SQLType, DeclaredSize, Size, Direction int
	Value                                  int64
}

type WapIndexEditStyleCommand struct {
	Connection  legacy.Text
	CommandType int
	SQL         legacy.Text
	Parameters  []WapIndexEditStyleParameter
}

type WapIndexEditStyleSteps struct {
	Event   func(string) error
	Execute func(WapIndexEditStyleCommand) (int, error)
}

// A WapTool call creates a fresh DAL; it does not reuse the saved style BLL.
type WapIndexEditStyleToolSteps[Owner any] struct {
	Config     func(legacy.Text) (legacy.Text, error)
	NewDAL     func(legacy.Text) (Owner, error)
	SetDefault func(Owner, int64, int64) error
}

func RunWapIndexEditStyleTool[Owner any](id, site int64, steps WapIndexEditStyleToolSteps[Owner]) error {
	if steps.Config == nil {
		return ErrWapIndexEditStylePending
	}
	instance, err := steps.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return err
	}
	if steps.NewDAL == nil {
		return ErrWapIndexEditStylePending
	}
	owner, err := steps.NewDAL(instance)
	if err != nil {
		return err
	}
	if steps.SetDefault == nil {
		return ErrWapIndexEditStylePending
	}
	return steps.SetDefault(owner, id, site)
}

func styleTextClone(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

func buildWapIndexEditStyleCommand(connection legacy.Text, id, site int64, clear bool, event func(string) error) (WapIndexEditStyleCommand, error) {
	step := func(name string) error {
		if event != nil {
			return event(name)
		}
		return nil
	}
	command := WapIndexEditStyleCommand{}
	if err := step("builder:new"); err != nil {
		return command, err
	}
	first, predicate := "update wap2_style set style_type=1", " where ID=@ID"
	if clear {
		first, predicate = "update wap2_style set style_type=0", " where ID<>@ID"
	}
	names, values := []string{"@ID"}, []int64{id}
	if site != 0 {
		predicate += " and siteid=@siteid and issystem<>1"
		names, values = append(names, "@siteid"), append(values, site)
	} else {
		predicate += " and issystem=1"
	}
	var sql legacy.Text
	for _, part := range []string{first, predicate} {
		if err := step("builder:append"); err != nil {
			return command, err
		}
		sql = append(sql, legacy.TextFromString(part)...)
	}
	parameters := make([]WapIndexEditStyleParameter, len(names))
	for n, name := range names {
		if err := step("parameter:new:" + name); err != nil {
			return command, err
		}
		parameters[n] = WapIndexEditStyleParameter{Name: name, Direction: 1}
	}
	for n := range parameters {
		if err := step("parameter:value:" + parameters[n].Name); err != nil {
			return command, err
		}
		parameters[n].Value = values[n]
	}
	if err := step("builder:text"); err != nil {
		return command, err
	}
	return WapIndexEditStyleCommand{Connection: styleTextClone(connection), CommandType: 1, SQL: sql, Parameters: parameters}, nil
}

// These are separate nontransactional calls. Zero or negative rows do not
// suppress the second update; an error does, without rolling back the first.
func RunWapIndexEditStyle(connection legacy.Text, id, site int64, steps WapIndexEditStyleSteps) error {
	for n := 0; n < 2; n++ {
		command, err := buildWapIndexEditStyleCommand(connection, id, site, n == 1, steps.Event)
		if err != nil {
			return err
		}
		if steps.Event != nil {
			if err := steps.Event("execute:" + strconv.Itoa(n+1)); err != nil {
				return err
			}
		}
		if steps.Execute == nil {
			return ErrWapIndexEditStylePending
		}
		if _, err := steps.Execute(command); err != nil {
			return err
		}
	}
	return nil
}
