package repository

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestNativeAdminIdentityInfoRealQueryScopeCaseWidthAndAmbiguousTOP(t *testing.T) {
	for _, scenario := range []string{"missing", "found", "ambiguous", "unproved-kind"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			smallTypeExpectGuard(mock, smallTypeCapturedDDL(t))
			rows := sqlmock.NewRows(smallTypeListColumns[:6])
			if scenario != "missing" {
				kind := "\uff23ARD_INFO "
				if scenario == "unproved-kind" {
					kind = "c\u00e1rd_info"
				}
				rows.AddRow("12", "1000", "[b]actual[/b]", "1001", "0", kind)
				if scenario == "ambiguous" {
					rows.AddRow("13", "1000", "other", "1001", "0", "card_info")
				}
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT `id`,`siteid`,`subclassName`,`maker`,`rank`,`systype` FROM `wap2_smalltype` WHERE `siteid`=?")).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
			resolves := 0
			repository := NativeAdminUserEditorRoutesRepository{Instance: legacy.TextFromString("saved"), Runtime: &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				resolves++
				if instance.String() != "saved" {
					t.Fatal("instance changed")
				}
				return &WAPBLLConnection{CommandDB: db}, nil
			}}}
			model, err := repository.NativeAdminIdentityInfo(context.Background(), 1000)
			if scenario == "ambiguous" || scenario == "unproved-kind" {
				if err == nil || model != nil {
					t.Fatal("unknown TOP/comparison was guessed", model, err)
				}
			} else if err != nil || scenario == "missing" && model != nil || scenario == "found" && (model == nil || model.ID != 12 || model.SubclassName.String() != "[b]actual[/b]") {
				t.Fatal("actual info read failed", model, err)
			}
			if resolves != 1 {
				t.Fatal("saved BLL receiver was not retained", resolves)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
