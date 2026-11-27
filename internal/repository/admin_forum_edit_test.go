package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Promotion target: internal/repository/admin_forum_edit_test.go.
func TestAdminForumEditPlanReusesOriginalFullModelParameters(t *testing.T) {
	model := bbsAddTestModel(t)
	model.ID = 101
	base := bbsUpdateTestPlan(t, model)
	plan, err := adminForumEditPlan(AdminForumEditExpected{SiteID: model.UserID, ID: model.ID, ClassID: model.BookClassID}, model)
	if err != nil || plan.query != base.query+" AND `userid`=? AND `book_classid`=?" || len(plan.args) != 34 || !reflect.DeepEqual(plan.args[:32], base.args) || plan.args[32] != model.UserID || plan.args[33] != model.BookClassID {
		t.Fatal(plan, err)
	}
	if strings.Contains(plan.query, "`MakerID`=") || strings.Contains(plan.query, "money=money+") {
		t.Fatal("desktop full-model edit invented new columns/rewards")
	}
}

func TestAdminForumEditPlanRejectsSiteIdentityReplacement(t *testing.T) {
	model := bbsAddTestModel(t)
	model.ID = 101
	if _, err := adminForumEditPlan(AdminForumEditExpected{SiteID: 9999, ID: 101, ClassID: 2}, model); !errors.Is(err, ErrAdminForumInput) {
		t.Fatal(err)
	}
}

func TestAdminForumEditSaveUsesOriginalGuardAndScopedFinalUpdate(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	model := bbsAddTestModel(t)
	model.ID = 101
	expected := AdminForumEditExpected{SiteID: model.UserID, ID: 101, ClassID: model.BookClassID}
	plan, err := adminForumEditPlan(expected, model)
	if err != nil {
		t.Fatal(err)
	}
	expectBBSUpdateGuard(t, m, plan.packetBytes)
	args := make([]driver.Value, len(plan.args))
	for i, value := range plan.args {
		args[i] = value
	}
	m.ExpectExec(regexp.QuoteMeta(plan.query)).WithArgs(args...).WillReturnResult(sqlmock.NewResult(0, 1))
	changed, err := (AdminForumEditRepository{DB: db}).Save(context.Background(), expected, model)
	if !changed || err != nil {
		t.Fatal(changed, err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminForumEditScopedModelReadUsesOriginalMapper(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	columns := strings.Split(wapBBSViewModelColumns, ",")
	values := make([]driver.Value, len(columns)+1)
	for i, name := range columns {
		switch strings.ToLower(name) {
		case "id":
			values[i] = "91"
		case "userid":
			values[i] = "1000"
		case "book_classid":
			values[i] = "7"
		case "book_title":
			values[i] = "&lt;title&gt;"
		case "book_author":
			values[i] = "author"
		case "book_pub":
			values[i] = "1003"
		case "book_content":
			values[i] = "first[br]second"
		case "book_date", "redate":
			values[i] = "2026-11-15 12:34:00"
		case "whylock", "freerule":
			values[i] = ""
		default:
			values[i] = "0"
		}
	}
	values[len(columns)] = "1"
	query := strings.Replace(wapBBSViewModelNativeSQL(), "WHERE `id`=? LIMIT 1", "WHERE `userid`=? AND `id`=? LIMIT 1", 1)
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(1000, 91).WillReturnRows(sqlmock.NewRows(append(columns, "__view_model_id_count")).AddRow(values...))
	model, err := (AdminForumEditRepository{DB: db}).Model(context.Background(), 1000, 91)
	if err != nil || model == nil || model.ID != 91 || model.UserID != 1000 || model.BookClassID != 7 || model.BookTitle.String() != "&lt;title&gt;" || model.BookPub.String() != "1003" || model.BookContent.String() != "first[br]second" {
		t.Fatal(model, err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
