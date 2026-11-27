package repository

import (
	"context"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkUpdateTestModel() *auth.WAPLinkModel {
	x := legacy.TextFromString
	return &auth.WAPLinkModel{ID: 9201, UserID: 1000, ClassID: 42, Title: x(" title "), Author: nil, Pub: x(""), Content: x("raw\r\n<text>"),
		Re: 2, Click: 3, BookDate: legacy.CLRDateTimeValue{Ticks: replyCivilTicks(2026, 11, 13) + (12*3600+34*60+12)*10000000, Kind: 2},
		Good: 4, Top: 5, Hidden: -1, SmallType: 6, MakerID: 7, HangBiaoShi: 8, LastTime: legacy.CLRDateTimeValue{Ticks: 1234}}
}

func TestWAPLinkUpdateRepositoryIncrement(t *testing.T) {
	t.Run("snapshot16-provider-order-positional-id-last", func(t *testing.T) {
		m := linkUpdateTestModel()
		v, err := snapshotWAPLinkUpdate(m)
		if err != nil || v[0] != int64(9201) || v[9] != m.BookDate || v[15] != int64(8) {
			t.Fatal(v, err)
		}
		m.ID, m.UserID, m.Title = 999, 888, legacy.TextFromString("later")
		plan, err := planWAPLinkUpdate(v)
		want := []any{int64(1000), int64(42), " title ", nil, "", "raw\r\n<text>", int64(2), int64(3), "2026-11-13 12:34:00", int64(4), int64(5), int64(-1), int64(6), int64(7), int64(8), int64(9201)}
		if err != nil || plan.query != linkUpdateSQL || !reflect.DeepEqual(plan.args, want) {
			t.Fatal(plan, err)
		}
	})
	t.Run("saved-pool-zero-and-one-success-no-identity-or-extra-set", func(t *testing.T) {
		for _, n := range []int64{0, 1} {
			c, mock := userVisitReadTestConnection(t)
			m := linkUpdateTestModel()
			expectLinkAdminDelGuard(mock)
			mock.ExpectExec(regexp.QuoteMeta(linkUpdateSQL)).WithArgs(int64(1000), int64(42), " title ", nil, "", "raw\r\n<text>", int64(2), int64(3), "2026-11-13 12:34:00", int64(4), int64(5), int64(-1), int64(6), int64(7), int64(8), int64(9201)).WillReturnResult(sqlmock.NewResult(0, n))
			if err := (&WAPLinkBLL{connection: c}).Update(context.Background(), m); err != nil {
				t.Fatal(n, err)
			}
			if strings.Contains(linkUpdateSQL, "last_time") || strings.Contains(linkUpdateSQL, "redirectURL") || strings.Contains(linkUpdateSQL, "LIMIT") || strings.Contains(linkUpdateSQL, "book_img") {
				t.Fatal(linkUpdateSQL)
			}
		}
	})
	t.Run("null-model-before-open-open-before-provider", func(t *testing.T) {
		b := &WAPLinkBLL{connection: &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}}
		before := userVisitReadOpenCalls.Load()
		if err := b.Update(context.Background(), nil); err != legacy.ErrCLRNullString || userVisitReadOpenCalls.Load() != before {
			t.Fatal(err)
		}
		m := linkUpdateTestModel()
		m.BookDate.Ticks = 0
		m.Good = math.MaxInt32 + 1
		if err := b.Update(context.Background(), m); err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
			t.Fatal(err)
		}
	})
	t.Run("int32-smallint-provider-errors-before-metadata", func(t *testing.T) {
		for _, field := range []string{"good", "top", "hidden", "hang"} {
			c, _ := userVisitReadTestConnection(t)
			m := linkUpdateTestModel()
			switch field {
			case "good":
				m.Good = math.MaxInt32 + 1
			case "top":
				m.Top = math.MinInt32 - 1
			case "hidden":
				m.Hidden = math.MaxInt16 + 1
			case "hang":
				m.HangBiaoShi = math.MaxInt32 + 1
			}
			if err := (&WAPLinkBLL{connection: c}).Update(context.Background(), m); !errors.Is(err, legacy.ErrCLROverflow) {
				t.Fatal(field, err)
			}
		}
	})
	t.Run("nvarchar-utf16-limits-unknown-domain-never-writes", func(t *testing.T) {
		for _, field := range []string{"title", "author", "pub", "content", "surrogate"} {
			c, _ := userVisitReadTestConnection(t)
			m := linkUpdateTestModel()
			x := legacy.TextFromString
			switch field {
			case "title":
				m.Title = x(strings.Repeat("x", 256))
			case "author":
				m.Author = x(strings.Repeat("x", 51))
			case "pub":
				m.Pub = x(strings.Repeat("x", 1001))
			case "content":
				m.Content = x(strings.Repeat("x", 2001))
			case "surrogate":
				m.Title = legacy.Text{0xde00}
			}
			if err := (&WAPLinkBLL{connection: c}).Update(context.Background(), m); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(field, err)
			}
		}
	})
	t.Run("minimum-date-provider-vs-destination-pending", func(t *testing.T) {
		c, _ := userVisitReadTestConnection(t)
		m := linkUpdateTestModel()
		m.BookDate.Ticks = 0
		err := (&WAPLinkBLL{connection: c}).Update(context.Background(), m)
		var provider *replyDateSqlTypeError
		if !errors.As(err, &provider) {
			t.Fatal(err)
		}
		c, _ = userVisitReadTestConnection(t)
		m = linkUpdateTestModel()
		m.BookDate.Ticks = replyCivilTicks(1800, 1, 1)
		if err := (&WAPLinkBLL{connection: c}).Update(context.Background(), m); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(err)
		}
	})
	t.Run("date-destination-after-later-integer-provider", func(t *testing.T) {
		c, _ := userVisitReadTestConnection(t)
		m := linkUpdateTestModel()
		m.BookDate.Ticks, m.Good = replyCivilTicks(1800, 1, 1), math.MaxInt32+1
		if err := (&WAPLinkBLL{connection: c}).Update(context.Background(), m); !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal("Destination failure masked later provider overflow", err)
		}
	})
	t.Run("native-update-error-and-non-int32-result-domains", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		failure := errors.New("native Update")
		expectLinkAdminDelGuard(mock)
		mock.ExpectExec(regexp.QuoteMeta(linkUpdateSQL)).WillReturnError(failure)
		if err := (&WAPLinkBLL{connection: c}).Update(context.Background(), linkUpdateTestModel()); err != failure {
			t.Fatal(err)
		}
		c, mock = userVisitReadTestConnection(t)
		expectLinkAdminDelGuard(mock)
		mock.ExpectExec(regexp.QuoteMeta(linkUpdateSQL)).WillReturnResult(sqlmock.NewResult(0, -1))
		if err := (&WAPLinkBLL{connection: c}).Update(context.Background(), linkUpdateTestModel()); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(err)
		}
	})
}
