package repository

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func nativeAdminDeleteMetadataTestGrants(catalog string, tables []string) []string {
	grants := []string{"GRANT REFERENCES ON *.* TO `fixture`@`localhost`"}
	for _, table := range tables {
		grants = append(grants, "GRANT TRIGGER ON `"+catalog+"`.`"+table+"` TO `fixture`@`localhost`")
	}
	return grants
}
func nativeAdminDeleteMetadataTestExpect(mock sqlmock.Sqlmock, catalog string, tables []string) {
	rows := sqlmock.NewRows([]string{"Grants"})
	for _, grant := range nativeAdminDeleteMetadataTestGrants(catalog, tables) {
		rows.AddRow(grant)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(rows).RowsWillBeClosed()
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
}

func TestNativeAdminDeleteMetadataAllowsGlobalReferencesOrSelectAndExactTableTriggers(t *testing.T) {
	tables := []string{"wap2_attachment", "wap_bbs", "wap_bbsre"}
	for _, privilege := range []string{"REFERENCES", "SELECT"} {
		grants := nativeAdminDeleteMetadataTestGrants("owned", tables)
		grants[0] = "GRANT " + privilege + " ON *.* TO `fixture`@`localhost`"
		for _, mode := range []int{0, 1} {
			if !nativeAdminDeleteMetadataGrantsVisible("owned", tables, grants, mode) {
				t.Fatal(privilege, mode, grants)
			}
		}
	}
	if !nativeAdminDeleteMetadataGrantsVisible("owned", tables, []string{"GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`"}, 0) {
		t.Fatal("existing complete global grant rejected")
	}
}

func TestNativeAdminDeleteMetadataRejectsSchemaOnlyFKPrivilegesAndMissingTableTrigger(t *testing.T) {
	tables := []string{"wap2_attachment", "wap_bbs", "wap_bbsre"}
	for _, grant := range []string{"GRANT SELECT, TRIGGER ON `owned`.* TO `fixture`@`localhost`", "GRANT REFERENCES, TRIGGER ON `owned`.* TO `fixture`@`localhost`", "GRANT REFERENCES ON `owned`.`wap_bbs` TO `fixture`@`localhost`"} {
		if nativeAdminDeleteMetadataGrantsVisible("owned", tables, []string{grant}, 0) {
			t.Fatal("unseen child schemas accepted", grant)
		}
	}
	grants := nativeAdminDeleteMetadataTestGrants("owned", tables)
	if nativeAdminDeleteMetadataGrantsVisible("owned", tables, grants[:len(grants)-1], 0) {
		t.Fatal("last table's triggers were not visible")
	}
	grants[len(grants)-1] = "GRANT TRIGGER ON `different`.`wap_bbsre` TO `fixture`@`localhost`"
	if nativeAdminDeleteMetadataGrantsVisible("owned", tables, grants, 0) {
		t.Fatal("wrong schema trigger grant accepted")
	}
}

func TestNativeAdminDeleteMetadataRejectsPartialRevokesUnknownModesAndMalformedProof(t *testing.T) {
	tables := []string{"wap_bbs"}
	grants := nativeAdminDeleteMetadataTestGrants("owned", tables)
	for _, revoke := range []string{"REVOKE REFERENCES ON `unseen_child_schema`.* FROM `fixture`@`localhost`", "REVOKE SELECT ON `unseen_child_schema`.* FROM `fixture`@`localhost`", "REVOKE UPDATE ON `owned`.* FROM `fixture`@`localhost`", "REVOKE malformed"} {
		for _, mode := range []int{0, 1} {
			if nativeAdminDeleteMetadataGrantsVisible("owned", tables, append(slices.Clone(grants), revoke), mode) {
				t.Fatal("partial restriction accepted", mode, revoke)
			}
		}
	}
	for _, mode := range []int{-1, 2} {
		if nativeAdminDeleteMetadataGrantsVisible("owned", tables, grants, mode) {
			t.Fatal(mode)
		}
	}
	for _, invalid := range []string{"malformed", "GRANT REFERENCES ON *.*", "GRANT REFERENCES ON *.* TO "} {
		if nativeAdminDeleteMetadataGrantsVisible("owned", tables, append(slices.Clone(grants), invalid), 0) {
			t.Fatal(invalid)
		}
	}
	if nativeAdminDeleteMetadataGrantsVisible("owned", nil, grants, 0) || nativeAdminDeleteMetadataGrantsVisible("owned", []string{"wap_bbs", "wap_bbs"}, grants, 0) {
		t.Fatal("empty/duplicate scope accepted")
	}
}

func TestNativeAdminDeleteMetadataDistinguishesDatabasePatternsAndLiteralTableScopes(t *testing.T) {
	base := "GRANT REFERENCES ON *.* TO `fixture`@`localhost`"
	escaped := []string{base, "GRANT TRIGGER ON `owned\\_mock`.* TO `fixture`@`localhost`"}
	if !nativeAdminDeleteMetadataGrantsVisible("owned_mock", []string{"wap_bbs"}, escaped, 0) || nativeAdminDeleteMetadataGrantsVisible("owned_mock", []string{"wap_bbs"}, escaped, 1) {
		t.Fatal("escaped database pattern confused with partial-revokes literal DB")
	}
	literal := []string{base, "GRANT TRIGGER ON `owned_mock`.`wap_bbs` TO `fixture`@`localhost`"}
	for _, mode := range []int{0, 1} {
		if !nativeAdminDeleteMetadataGrantsVisible("owned_mock", []string{"wap_bbs"}, literal, mode) {
			t.Fatal("literal table scope rejected", mode)
		}
	}
	rawBackslash := []string{base, "GRANT TRIGGER ON `owned\\db`.* TO `fixture`@`localhost`"}
	if nativeAdminDeleteMetadataGrantsVisible("owned\\db", []string{"wap_bbs"}, rawBackslash, 0) {
		t.Fatal("raw backslash pattern falsely treated as exact DB")
	}
}

func TestNativeAdminDeleteMetadataSQLFailsClosedOnReadModeAndCloseErrors(t *testing.T) {
	for _, failure := range []string{"query", "row", "close", "mode"} {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		cause := errors.New("metadata " + failure)
		expected := mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS"))
		if failure == "query" {
			expected.WillReturnError(cause)
		} else {
			rows := sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`")
			if failure == "row" {
				rows.RowError(0, cause)
			}
			if failure == "close" {
				rows.CloseError(cause)
			}
			expected.WillReturnRows(rows).RowsWillBeClosed()
			if failure == "mode" {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnError(cause)
			}
		}
		if err := nativeAdminDeleteMetadataVisibility(context.Background(), conn, "owned", []string{"wap_bbs"}); !errors.Is(err, cause) {
			t.Fatal(failure, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
		conn.Close()
		db.Close()
	}
}

func TestNativeAdminForumDeleteReferencesAndPerTableTriggerStillRejectActualFK(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tables := []string{"wap2_attachment", "wap_bbs", "wap_bbsre"}
	nativeAdminDeleteMetadataTestExpect(mock, "owned", tables)
	for i, table := range tables {
		effects := 0
		if i == len(tables)-1 {
			effects = 1
		}
		mock.ExpectQuery("SELECT .*information_schema.TRIGGERS.*REFERENTIAL_CONSTRAINTS").WithArgs("owned", table, "owned", table, "owned", table).WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(effects))
	}
	if err := nativeAdminForumDeleteMetadata(context.Background(), conn, "owned"); !errors.Is(err, auth.ErrNativeAdminForumDelete) {
		t.Fatal("actual FK/trigger was not rejected", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminUserDeleteProvesMetadataBeforeAnyTargetReadOrDML(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t)
	conn := nativeDirectAccountLease(t, fixture)
	nativeDirectAccountBinding(mock, false)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT SELECT, TRIGGER ON `kelin`.* TO `fixture`@`localhost`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial_revokes"}).AddRow(0))
	r := &NativeAdminDirectUserDeleteRepository{pool: fixture.Pool}
	if err := r.guard(context.Background(), conn); !errors.Is(err, ErrNativeAdminDeleteMetadataVisibility) || !errors.Is(err, auth.ErrNativeAdminUserDeleteDependency) {
		t.Fatal("metadata denial was not the early guard", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminUserAndForumDeleteRequireExactlyFourteenRelatedTriggerTables(t *testing.T) {
	userTables := make([]string, len(nativeAdminUserDeleteTables))
	union := map[string]bool{}
	for i, spec := range nativeAdminUserDeleteTables {
		userTables[i] = spec.table
		union[spec.table] = true
	}
	forumTables := []string{"wap2_attachment", "wap_bbs", "wap_bbsre"}
	for _, table := range forumTables {
		union[table] = true
	}
	all := make([]string, 0, len(union))
	for table := range union {
		all = append(all, table)
	}
	if len(all) != 14 {
		t.Fatal("original deletion scope changed", all)
	}
	grants := nativeAdminDeleteMetadataTestGrants("owned", all)
	if !nativeAdminDeleteMetadataGrantsVisible("owned", userTables, grants, 0) || !nativeAdminDeleteMetadataGrantsVisible("owned", forumTables, grants, 0) {
		t.Fatal("exact related-table grant set did not cover both modules")
	}
	for _, grant := range grants {
		if strings.Contains(grant, "TRIGGER ON *.*") || strings.Contains(grant, "TRIGGER ON `owned`.*") {
			t.Fatal("test accidentally relied on broader trigger privileges")
		}
	}
}
