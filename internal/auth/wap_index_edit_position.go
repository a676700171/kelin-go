package auth

import (
	"errors"
	"strconv"

	"kelin-go/internal/legacy"
)

const (
	WapIndexEditPositionUserSQL  = "update [user] set siteposition=@siteposition  where userid=@siteid"
	WapIndexEditPositionClassSQL = "update [class] set position=@position  where userid=@siteid and classid=@classid"
)

var ErrWapIndexEditPositionPending = errors.New("WapIndexEdit position dependency pending")

type WapIndexEditPositionParameter struct {
	Name         string
	SQLType      int
	DeclaredSize int
	Size         int
	Direction    int
	Value        any
}

type WapIndexEditPositionCommand struct {
	Connection  legacy.Text
	CommandType int
	SQL         legacy.Text
	Parameters  []WapIndexEditPositionParameter
}

type WapIndexEditPositionSteps struct {
	Event   func(string) error
	Execute func(WapIndexEditPositionCommand) (int, error)
}

func positionTextClone(value legacy.Text) legacy.Text {
	if value == nil {
		return nil
	}
	return append(legacy.Text{}, value...)
}

// The original method uses NVarChar, not a non-N SQL literal. Retain full
// UTF16 (including lone surrogates and null) until storage admission.
func BuildWapIndexEditPositionCommand(connection legacy.Text, site, column int64, position legacy.Text) WapIndexEditPositionCommand {
	command, _ := buildWapIndexEditPositionCommand(connection, site, column, position, nil)
	return command
}

func buildWapIndexEditPositionCommand(connection legacy.Text, site, column int64, position legacy.Text, event func(string) error) (WapIndexEditPositionCommand, error) {
	command := WapIndexEditPositionCommand{}
	step := func(name string) error {
		if event != nil {
			return event(name)
		}
		return nil
	}
	if err := step("builder:new"); err != nil {
		return command, err
	}
	parts := []string{"update [class] set ", "position=@position ", " where userid=@siteid and classid=@classid"}
	names := []string{"@position", "@siteid", "@classid"}
	if column == 0 {
		parts = []string{"update [user] set ", "siteposition=@siteposition ", " where userid=@siteid"}
		names = []string{"@siteposition", "@siteid"}
	}
	var sql legacy.Text
	for n, part := range parts {
		if err := step("builder:append:" + strconv.Itoa(n+1)); err != nil {
			return command, err
		}
		sql = append(sql, legacy.TextFromString(part)...)
	}
	parameters := make([]WapIndexEditPositionParameter, len(names))
	for n, name := range names {
		if err := step("parameter:new:" + strconv.Itoa(n+1)); err != nil {
			return command, err
		}
		parameters[n] = WapIndexEditPositionParameter{Name: name, Direction: 1}
		if n == 0 {
			parameters[n].SQLType = 12 // SqlDbType.NVarChar; Size is value-inferred.
		}
	}
	for n := range parameters {
		if err := step("parameter:value:" + strconv.Itoa(n+1)); err != nil {
			return command, err
		}
		switch n {
		case 0:
			parameters[n].Value = positionTextClone(position)
			parameters[n].Size = len(position)
		case 1:
			parameters[n].Value = site
		case 2:
			parameters[n].Value = column
		}
	}
	if err := step("builder:text"); err != nil {
		return command, err
	}
	return WapIndexEditPositionCommand{Connection: positionTextClone(connection), CommandType: 1, SQL: sql, Parameters: parameters}, nil
}

func RunWapIndexEditPosition(connection legacy.Text, site, column int64, position legacy.Text, steps WapIndexEditPositionSteps) error {
	command, err := buildWapIndexEditPositionCommand(connection, site, column, position, steps.Event)
	if err != nil {
		return err
	}
	if steps.Event != nil {
		if err := steps.Event("execute"); err != nil {
			return err
		}
	}
	if steps.Execute == nil {
		return ErrWapIndexEditPositionPending
	}
	_, err = steps.Execute(command)
	return err
}
