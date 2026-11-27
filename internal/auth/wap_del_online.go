package auth

import "kelin-go/internal/legacy"

// This is the original saved-DAL procedure call, not a replacement DELETE.
// Procedure varchar conversion/truncation and DATEDIFF remain DAL adapters.
type WAPDelOnlineParameter struct {
	Name, SQLType string
	Value         legacy.Text
	Size          int
	IsDBNull      bool
}

type WAPDelOnlineCommand struct {
	SQL         legacy.Text
	CommandType string
	Timeout     int
	Parameters  []WAPDelOnlineParameter
}

func BuildWAPDelOnlineCommand(site, interval legacy.Text) *WAPDelOnlineCommand {
	if textEqual(interval, "0") {
		return nil
	}
	return &WAPDelOnlineCommand{
		SQL: legacy.TextFromString("exec DelOnline @siteid,@delTime"), CommandType: "Text", Timeout: 120,
		Parameters: []WAPDelOnlineParameter{
			{Name: "@siteid", SQLType: "VarChar", Value: site, Size: len(site), IsDBNull: site == nil},
			{Name: "@delTime", SQLType: "VarChar", Value: interval, Size: len(interval), IsDBNull: interval == nil},
		},
	}
}

func ExecuteWAPDelOnline(site, interval legacy.Text, execute func(*WAPDelOnlineCommand) (int64, error)) error {
	command := BuildWAPDelOnlineCommand(site, interval)
	if command == nil {
		return nil
	}
	if execute == nil {
		return wapLoadTailPending("saved user_DAL DelOnline procedure adapter")
	}
	_, err := execute(command)
	return err
}
