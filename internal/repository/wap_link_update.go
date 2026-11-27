package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const linkUpdateSQL = "UPDATE `wap_link` SET `userid`=?,`book_classid`=?,`book_title`=?,`book_author`=?,`book_pub`=?,`book_content`=?,`book_re`=?,`book_click`=?,`book_date`=?,`book_good`=?,`book_top`=?,`ishidden`=?,`smalltype`=?,`makerid`=?,`HangBiaoShi`=? WHERE `id`=?"

type linkUpdateSnapshot [16]any

func snapshotWAPLinkUpdate(m *auth.WAPLinkModel) (linkUpdateSnapshot, error) {
	if m == nil {
		return linkUpdateSnapshot{}, legacy.ErrCLRNullString
	}
	// Original DAL captures all16 Value getters before DbHelper opens a connection.
	return linkUpdateSnapshot{m.ID, m.UserID, m.ClassID, m.Title, m.Author, m.Pub, m.Content,
		m.Re, m.Click, m.BookDate, m.Good, m.Top, m.Hidden, m.SmallType, m.MakerID, m.HangBiaoShi}, nil
}

func planWAPLinkUpdate(values linkUpdateSnapshot) (userVisitWritePlan, error) {
	converted := make([]any, len(values))
	limits := [16]int{3: 255, 4: 50, 5: 1000, 6: 2000}
	var date legacy.CLRDateTimeValue
	hasDate := false
	for i, value := range values {
		switch v := value.(type) {
		case legacy.Text:
			if v == nil {
				continue
			}
			if limits[i] == 0 || !replyAddWellFormed(v) || len(v) > limits[i] {
				return userVisitWritePlan{}, linkStoragePending(fmt.Sprintf("Update parameter%d NVARCHAR destination/UTF16 domain", i))
			}
			converted[i] = v.String()
		case int64:
			kind := int32(0)
			if i == 10 || i == 11 || i == 15 {
				kind = 8
			} else if i == 12 {
				kind = 16
			}
			integer, err := replyInt64Provider(v, kind)
			if err != nil {
				return userVisitWritePlan{}, fmt.Errorf("Update parameter%d provider: %w", i, err)
			}
			converted[i] = integer
		case legacy.CLRDateTimeValue:
			if i != 9 || v.Validate() != nil {
				return userVisitWritePlan{}, linkStoragePending("Update DateTime value domain")
			}
			// Provider validation happens at slot9. Destination conversion waits
			// until subsequent Int32/SmallInt providers have succeeded.
			_, _, err := replySQLDateTime300(v)
			if err != nil {
				var provider *replyDateSqlTypeError
				if errors.As(err, &provider) {
					return userVisitWritePlan{}, fmt.Errorf("Update parameter9 provider: %w", err)
				}
				return userVisitWritePlan{}, linkStoragePending("Update DATETIME provider domain")
			}
			date, hasDate = v, true
		default:
			return userVisitWritePlan{}, linkStoragePending("Update typed16 parameters")
		}
	}
	if !hasDate {
		return userVisitWritePlan{}, linkStoragePending("Update missing DateTime parameter9")
	}
	// The actor column is datetime, but the original destination is SMALLDATETIME.
	civil, err := bbsAddDateTime(date, true)
	if err != nil {
		return userVisitWritePlan{}, linkStoragePending("Update SMALLDATETIME destination error/zero-row domain")
	}
	converted[9] = civil
	// Provider validation follows0..15; positional SQL places @id last.
	args := append(converted[1:], converted[0])
	return userVisitWritePlan{table: "wap_link", query: linkUpdateSQL, args: args}, nil
}

// Original BLL/DAL Update is void, has an id-only predicate and ignores a
// successful zero-row result. No allocator/identity query or transaction occurs.
func (b *WAPLinkBLL) Update(ctx context.Context, m *auth.WAPLinkModel) error {
	if b == nil {
		return legacy.ErrCLRNullString
	}
	values, err := snapshotWAPLinkUpdate(m)
	if err != nil {
		return err
	}
	c := b.connection
	if c == nil || c.CommandDB == nil {
		return linkStoragePending("Update saved command pool")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPLinkUpdate(values)
	if err != nil {
		return err
	}
	if err := guardLinkViewWrite(ctx, conn, plan); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, plan.query, plan.args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n < 0 || n > math.MaxInt32 {
		return linkStoragePending("Update ExecuteNonQuery Int32 domain")
	}
	return nil
}
