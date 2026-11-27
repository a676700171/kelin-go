package repository

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
)

func nativeAdminForumDeleteCurrentSchemaFixture(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("testdata/native_admin_forum_delete_least_metadata_schema_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Schema string            `json:"schema"`
		Tables map[string]string `json:"tables"`
	}
	if err := json.Unmarshal(raw, &captured); err != nil {
		t.Fatal(err)
	}
	if captured.Schema != "native-admin-forum-delete-readonly-ddl-v1" || len(captured.Tables) != 3 {
		t.Fatal("incomplete actual read-only fixture")
	}
	return captured.Tables
}

func TestNativeAdminForumDeleteAttachmentParserKeepsAllSixteenPhysicalFields(t *testing.T) {
	ddl := nativeAdminForumDeleteCurrentSchemaFixture(t)["wap2_attachment"]
	if columns := nativeAdminForumDeleteAttachmentDDLColumns(ddl); !slices.Equal(columns, nativeAdminForumDeleteAttachmentColumns) || len(columns) != 16 || columns[10] != "book_date" {
		t.Fatal(columns)
	}
	if nativeDefaultsSchemaColumns(ddl) != nil {
		t.Fatal("fixture no longer demonstrates the original user-only parser mismatch")
	}
	if !slices.Equal(nativeAdminForumDeleteAttachmentDDLColumns(strings.ReplaceAll(ddl, "\n", "\r\n")), nativeAdminForumDeleteAttachmentColumns) {
		t.Fatal("CRLF capture not accepted")
	}
	for _, invalid := range []string{
		strings.Replace(ddl, "  `book_date` datetime(3) DEFAULT NULL,\n", "", 1),
		strings.Replace(ddl, "`wap2_attachment`", "`user`", 1),
		strings.Replace(ddl, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
		strings.Replace(ddl, "  PRIMARY KEY", "  `extra` int,\n  PRIMARY KEY", 1),
		strings.Replace(ddl, "  `ID` bigint NOT NULL AUTO_INCREMENT,", "  `ID` ", 1),
		ddl + string([]byte{0xff}),
	} {
		if nativeAdminForumDeleteAttachmentDDLColumns(invalid) != nil {
			t.Fatal("incomplete/nonattachment witness accepted", invalid)
		}
	}
}

func TestNativeAdminForumDeleteCaptureAcceptsAndRetainsCompleteAttachmentDDL(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t)
	current := nativeAdminForumDeleteCurrentSchemaFixture(t)
	user, post, reply := nativeDeleteRepositorySchema(t).TableDDL["user"], current["wap_bbs"], current["wap_bbsre"]
	if !nativeAdminForumReviewBBSProven(post) || !bookReplyAddDDLProven(reply) {
		t.Fatal("current full supporting table fixtures are not admitted")
	}
	attachment := current["wap2_attachment"]
	nativeDirectAccountBinding(mock, false)
	nativeDirectAccountBinding(mock, false)
	for _, input := range []struct{ table, ddl string }{{"user", user}, {"wap2_attachment", attachment}, {"wap_bbsre", reply}, {"wap_bbs", post}} {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + input.table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(input.table, input.ddl))
	}
	got, err := CaptureNativeAdminForumDeleteSchema(context.Background(), fixture.Pool, user)
	if err != nil || got.UserDDL != user || got.AttachmentDDL != attachment || got.ReplyDDL != reply {
		t.Fatal("capture stopped at the former user-only projection or truncated its witness", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNativeAdminForumDeleteCaptureRejectsFifteenColumnDALProjection(t *testing.T) {
	fixture, mock := nativeDirectAccountTestRepository(t)
	user := nativeDeleteRepositorySchema(t).TableDDL["user"]
	attachment := strings.Replace(nativeAdminForumDeleteCurrentSchemaFixture(t)["wap2_attachment"], "  `book_date` datetime(3) DEFAULT NULL,\n", "", 1)
	nativeDirectAccountBinding(mock, false)
	nativeDirectAccountBinding(mock, false)
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `user`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("user", user))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap2_attachment`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap2_attachment", attachment))
	got, err := CaptureNativeAdminForumDeleteSchema(context.Background(), fixture.Pool, user)
	if err == nil || got.UserDDL != "" || got.AttachmentDDL != "" || got.ReplyDDL != "" {
		t.Fatal("partial witness escaped failed capture", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

type nativeAdminForumDeleteConstructorFixture struct{}

func (nativeAdminForumDeleteConstructorFixture) AuthorizeNativeAdminForumDeleteBatch(context.Context, auth.NativeAdminForumDeleteRequest) (auth.NativeAdminForumDeleteAdmission, error) {
	return auth.NativeAdminForumDeleteAdmission{}, auth.ErrNativeAdminForumDelete
}
func (nativeAdminForumDeleteConstructorFixture) AuthorizeNativeAdminForumDeleteItem(context.Context, int, int64) (auth.NativeAdminForumDeleteAdmission, error) {
	return auth.NativeAdminForumDeleteAdmission{}, auth.ErrNativeAdminForumDelete
}
func (nativeAdminForumDeleteConstructorFixture) RevalidateNativeAdminForumDelete(context.Context, auth.NativeAdminForumDeleteAdmission) error {
	return auth.ErrNativeAdminForumDelete
}
func (nativeAdminForumDeleteConstructorFixture) DeleteNativeAdminForumFiles(context.Context, auth.NativeAdminForumDeleteAdmission, []string, auth.NativeAdminForumDeleteAuthorizer) (auth.NativeAdminForumDeleteFilesReceipt, error) {
	return auth.NativeAdminForumDeleteFilesReceipt{}, auth.ErrNativeAdminForumDelete
}

func TestNativeAdminForumDeleteConstructorAdmitsActualCompleteAttachmentAndRejectsDALProjection(t *testing.T) {
	fixture, _ := nativeDirectAccountTestRepository(t)
	t.Setenv("KELIN_FORUM_DELETE_CONSTRUCTOR_TEST_PASSWORD", "unused-constructor-only")
	// This is the actual lazy command-pool factory, not a fabricated matched-row
	// flag or a connected MySQL instance. No Conn/Ping/query/command is requested.
	command, err := database.OpenLegacyCommandPool(config.MySQL{Host: "127.0.0.1", Port: 1, Database: "kelin", Username: "fixture", PasswordEnv: "KELIN_FORUM_DELETE_CONSTRUCTOR_TEST_PASSWORD", TLS: "false", Charset: "utf8mb4", Collation: "utf8mb4_bin", ConnectTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer command.Close()
	pool := fixture.Pool
	pool.CommandDB = command
	current := nativeAdminForumDeleteCurrentSchemaFixture(t)
	schema := NativeAdminForumDeleteSchema{UserDDL: nativeDeleteRepositorySchema(t).TableDDL["user"], AttachmentDDL: current["wap2_attachment"], ReplyDDL: current["wap_bbsre"]}
	r, err := NewNativeAdminDirectForumDeleteRepository(pool, schema, nativeAdminForumDeleteConstructorFixture{}, nativeAdminForumDeleteConstructorFixture{})
	if err != nil || r == nil {
		t.Fatal("actual 16-column witness rejected by constructor", err)
	}
	schema.AttachmentDDL = strings.Replace(schema.AttachmentDDL, "  `book_date` datetime(3) DEFAULT NULL,\n", "", 1)
	if r, err := NewNativeAdminDirectForumDeleteRepository(pool, schema, nativeAdminForumDeleteConstructorFixture{}, nativeAdminForumDeleteConstructorFixture{}); err == nil || r != nil {
		t.Fatal("15-field DAL projection enabled deletion")
	}
}
