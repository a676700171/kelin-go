package repository

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

// Minimal synthetic parser examples, NOT witnesses for any live book table.
func nativeReplyDeleteToyDDL(table,field,kind,key string) string {
	return "CREATE TABLE `"+table+"` (\n  `id` bigint NOT NULL,\n  `"+field+"` "+kind+" DEFAULT NULL,\n  "+key+" (`id`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"
}

func TestNativeReplyDeleteBookSchemaRequiresActualCompleteWitnesses(t *testing.T) {
	if ValidateNativeAdminForumRepliesDeleteSchema(NativeAdminForumRepliesDeleteSchema{},true) == nil { t.Fatal("missing current DDL admitted") }
	for _,table := range []string{"wap_book","wap_bookre"} {
		field := "book_re"; source := table == "wap_bookre"; if source { field = "bookid" }
		ddl := nativeReplyDeleteToyDDL(table,field,"bigint","UNIQUE KEY `PK_id`")
		if nativeAdminForumReplyDeleteCounterColumns(table,ddl,source) == nil { t.Fatal("unique ID not recognized",table) }
		for _,bad := range []string{"",strings.ReplaceAll(ddl,"UNIQUE KEY `PK_id`","KEY `PK_id`"),strings.ReplaceAll(ddl,"ENGINE=InnoDB","ENGINE=MyISAM"),strings.ReplaceAll(ddl,"`"+field+"`","`other`")} {
			if nativeAdminForumReplyDeleteCounterColumns(table,bad,source) != nil { t.Fatal("missing structure guessed",bad) }
		}
	}
}

func TestNativeReplyDeleteCounterSchemaRejectsFloatUnsignedAndGeneratedEffects(t *testing.T) {
	for _,kind := range []string{"float","varchar(40)","bigint unsigned","bigint GENERATED ALWAYS AS (1) STORED"} {
		if nativeAdminForumReplyDeleteCounterColumns("wap_book",nativeReplyDeleteToyDDL("wap_book","book_re",kind,"PRIMARY KEY"),false) != nil { t.Fatal("unproved decrement shape",kind) }
	}
}

func TestNativeReplyDeleteDDLColumnsRejectUnsafeIdentifiersAndDuplicates(t *testing.T) {
	ddl := nativeReplyDeleteToyDDL("wap_book","book_re","bigint","PRIMARY KEY")
	for _,bad := range []string{strings.ReplaceAll(ddl,"`book_re`","`bad-name`"),strings.ReplaceAll(ddl,"`book_re`","`id`"),strings.ReplaceAll(ddl,"CREATE TABLE `wap_book`","CREATE TABLE `wap_bbs`")} {
		if nativeAdminForumReplyDeleteDDLColumns("wap_book",bad) != nil { t.Fatal("unsafe captured name",bad) }
	}
}

func TestNativeReplyDeletePrivilegesRequireAllLaterWritesBeforeFiles(t *testing.T) {
	required := map[string][]string{"wap2_attachment":{"SELECT","DELETE"},"wap_bbsre":{"SELECT","DELETE"},"wap_book":{"SELECT","UPDATE"},"wap_bookre":{"SELECT"}}
	base := []string{"GRANT SELECT, DELETE ON `owned`.* TO `actor`@`host`","GRANT UPDATE ON `owned`.`wap_book` TO `actor`@`host`"}
	if !nativeAdminForumReplyDeletePrivileges("owned",required,base,0) { t.Fatal("complete existing grants rejected") }
	for _,grants := range [][]string{base[:1],{"GRANT SELECT ON *.* TO `actor`@`host`"},append(append([]string{},base...),"REVOKE UPDATE ON `owned`.`wap_book` FROM `actor`@`host`")} {
		if nativeAdminForumReplyDeletePrivileges("owned",required,grants,0) { t.Fatal("later DML qualification missing",grants) }
	}
}

func TestNativeReplyDeletePrivilegesExactScopeHandlesPartialRevokes(t *testing.T) {
	required := map[string][]string{"wap_book":{"UPDATE"}}
	escaped := []string{"GRANT UPDATE ON `owned\\_x`.* TO `actor`@`host`"}
	if !nativeAdminForumReplyDeletePrivileges("owned_x",required,escaped,0) || nativeAdminForumReplyDeletePrivileges("owned_x",required,escaped,1) { t.Fatal("database-pattern scope guessed") }
	if nativeAdminForumReplyDeletePrivileges("owned",required,[]string{"GRANT UPDATE (`book_re`) ON `owned`.`wap_book` TO `actor`@`host`"},0) { t.Fatal("column-only UPDATE accepted as whole-command authority") }
}

func TestNativeReplyDeleteMetadataRejectsInvisibleZeroBeforeDML(t *testing.T) {
	db,mock,err := sqlmock.New(); if err != nil { t.Fatal(err) }; defer db.Close()
	conn,err := db.Conn(context.Background()); if err != nil { t.Fatal(err) }; defer conn.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT SELECT, DELETE, UPDATE, TRIGGER ON `owned`.* TO `actor`@`host`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(0))
	if err := nativeAdminForumReplyDeleteMetadata(context.Background(),conn,"owned",false); err == nil { t.Fatal("invisible cross-schema child FKs accepted") }
	if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
}

func TestNativeReplyDeleteMetadataScopedCounterEffectsMustBeIndependentlyZero(t *testing.T) {
	db,mock,err := sqlmock.New(); if err != nil { t.Fatal(err) }; defer db.Close()
	conn,err := db.Conn(context.Background()); if err != nil { t.Fatal(err) }; defer conn.Close()
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT REFERENCES ON *.* TO `actor`@`host`").AddRow("GRANT SELECT, DELETE, UPDATE, TRIGGER ON `owned`.* TO `actor`@`host`"))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(0))
	for i,table := range []string{"wap2_attachment","wap_bbsre","wap_book"} {
		effects := 0; if i == 2 { effects = 1 }
		mock.ExpectQuery("SELECT .*information_schema.TRIGGERS.*REFERENTIAL_CONSTRAINTS").WithArgs("owned",table,"owned",table,"owned",table).WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(effects))
	}
	if err := nativeAdminForumReplyDeleteMetadata(context.Background(),conn,"owned",false); err == nil { t.Fatal("scoped book counter trigger/FK effect admitted") }
	if err := mock.ExpectationsWereMet(); err != nil { t.Fatal(err) }
}
