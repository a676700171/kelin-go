package repository

import (
	"database/sql"
	"errors"
	"testing"
)

type nativeGamesChatCellsFixture struct {
	cells []sql.NullString
	err   error
}

func (s nativeGamesChatCellsFixture) Scan(args ...any) error {
	if s.err != nil {
		return s.err
	}
	if len(args) != len(s.cells) {
		return errors.New("wrong original chat field count")
	}
	for i, cell := range s.cells {
		*(args[i].(*sql.NullString)) = cell
	}
	return nil
}

func TestNativeGamesChatLatestTenFieldsAndBothRightBrackets(t *testing.T) {
	values := []string{"17", "1000", "waBao", "game", "42", "nick", "[img]payload[/img]", "2026-11-19 08:00:00", "3", "9"}
	cells := make([]sql.NullString, len(values))
	for i, value := range values {
		cells[i] = sql.NullString{String: value, Valid: true}
	}
	row, err := nativeGamesChatModel(nativeGamesChatCellsFixture{cells: cells})
	if err != nil || row.ID != 17 || row.SiteID != 1000 || row.UserID != 42 || row.IsCheck != 3 || row.HangBiaoShi != 9 || row.At.Year() != 2026 || row.Content != "\uff3dimg\uff3dpayload\uff3d/img\uff3d" {
		t.Fatal(row, err)
	}
	for _, index := range []int{0, 1, 4, 8, 9} {
		broken := append([]sql.NullString(nil), cells...)
		broken[index].String = "bad-int"
		if _, err := nativeGamesChatModel(nativeGamesChatCellsFixture{cells: broken}); err == nil {
			t.Fatal("undisplayed numeric field parse skipped", index)
		}
	}
	cells[7] = sql.NullString{}
	row, err = nativeGamesChatModel(nativeGamesChatCellsFixture{cells: cells})
	if err != nil || row.At.Year() != 1 {
		t.Fatal("original default DateTime lost", row, err)
	}
}
