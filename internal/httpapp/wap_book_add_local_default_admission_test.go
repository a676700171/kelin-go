package httpapp

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestWAPBookAddLocalDefaultAddReachesAdmissionWithoutInsert(t *testing.T) {
	if bookAddNormalFlowVerified {
		t.Fatal("local admission was promoted to compatibility proof")
	}
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	x := legacy.TextFromString
	saved := &repository.WAPBLLConnection{CommandDB: db, Identity: x("local-default-admission-saved-owner")}
	resolves := 0
	f := LegacyFlow{
		AllowUnverifiedLocalBookAdd: true,
		WAPBLL: &repository.WAPBLLRuntime{Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
			resolves++
			if instance.String() != "kelinkWAP_Check" {
				t.Fatal("default Add changed the saved BLL instance", instance)
			}
			return saved, nil
		}},
	}
	h, _ := bookAddTransportHTTP(http.MethodPost, "", "")
	r, err := h.incoming()
	if err != nil {
		t.Fatal(err)
	}
	r.RemoteAddr = "127.0.0.1:45000"
	s := bookAddTransportState(t)
	s.BLL = nil
	p := f.bindBookAddSubmit(ctx, s, h, auth.WAPHomepageSteps{}, nil, auth.WAPBookAddSubmitSteps{})
	owner, err := p.NewBBSBLL(x("kelinkWAP_Check"))
	if err != nil || resolves != 1 {
		t.Fatal("default BLL constructor did not capture its single saved owner", err, resolves)
	}
	date, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 7, 12, 0, 0, 0, legacy.Shanghai()), 0)
	if err != nil {
		t.Fatal(err)
	}
	model := auth.NewWAPBBSModel()
	model.UserID, model.BookClassID = 1000, 42
	model.BookTitle, model.BookAuthor, model.BookPub = x("local admission fixture"), x("member"), x("17")
	model.BookContent, model.BookDate, model.ReDate = x("ordinary fixture content"), date, date
	ddl, err := os.ReadFile("../repository/testdata/mysql_wap_bbs_xinuhan_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	// These are the existing post guards, not a replacement admission or INSERT.
	mock.ExpectExec("SET SESSION information_schema_stats_expiry=0").WillReturnResult(driver.RowsAffected(0))
	mock.ExpectQuery("SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.auto_increment_increment,@@session.auto_increment_offset,@@session.max_allowed_packet").
		WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "db", "role", "increment", "offset", "packet"}).
			AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 1, 1, 67108864)).RowsWillBeClosed()
	mock.ExpectQuery("SHOW CREATE TABLE `wap_bbs`").
		WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_bbs", string(ddl))).RowsWillBeClosed()
	mock.ExpectQuery("SHOW GRANTS").
		WillReturnRows(sqlmock.NewRows([]string{"grants"}).AddRow("GRANT INSERT, TRIGGER ON `kelin`.`wap_bbs` TO `fixture`@`localhost`")).RowsWillBeClosed()
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_bbs'").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0)).RowsWillBeClosed()
	mock.ExpectQuery("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_bbs' AND TABLE_TYPE='BASE TABLE'").
		WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(21)).RowsWillBeClosed()

	// A false inner gate would stop with auth.Pending; the missing MainBLL must
	// instead be reached after all post guards, before any INSERT or reward.
	id, err := p.Add(owner, model)
	if id != 0 || err != legacy.ErrCLRNullString || errors.Is(err, auth.ErrWAPBookAddPending) || resolves != 1 {
		t.Fatal("default Add did not carry the local decision through both gates", id, err, resolves)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("default Add skipped the saved post guard path", err)
	}
	if bookAddNormalFlowVerified {
		t.Fatal("guard failure promoted compatibility proof")
	}
}
