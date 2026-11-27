package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPLinkClassTotalNativeScopesDatabaseCount(t *testing.T) {
	users, mock := testRepo(t)
	x := legacy.TextFromString
	class := &auth.WAPClassModel{UserID: 1000, ClassID: 27, TypeID: 6, TypePath: x("link/index.aspx"), Total: 912}
	resolves := 0
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		resolves++
		if name.String() != "tool-fixed" {
			t.Fatal("refresh lost the WapTool instance")
		}
		return &WAPBLLConnection{CommandDB: users.DB}, nil
	}}
	instance := func() (legacy.Text, error) { return x("tool-fixed"), nil }
	classTotalExpectGuard(t, mock)
	mock.ExpectQuery("SHOW CREATE TABLE `wap_link`").
		WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_link", linkAddDDL))
	mock.ExpectQuery("SHOW CREATE TABLE `systype`").
		WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("systype",
			linkClassConfigAllFixtureDDL(t, "testdata/wap_link_configall_current_systype_ddl.txt")))
	want := "UPDATE `class` AS c JOIN `systype` AS s ON c.`typeid`=s.`typeid` " +
		"CROSS JOIN (SELECT COUNT(*) AS n FROM `wap_link` WHERE `userid`=? AND `book_classid`=?) AS fresh " +
		"SET c.`total`=fresh.n WHERE c.`userid`=? AND c.`classid`=? AND c.`typeid`=? " +
		"AND CAST(s.`typepath` AS BINARY)=CAST('link/index.aspx' AS BINARY) " +
		"AND c.`total` IS NOT NULL AND c.`total`<>fresh.n AND fresh.n<=2147483647"
	mock.ExpectExec(want).
		WithArgs(int64(1000), int64(27), int64(1000), int64(27), int64(6)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	if err := runtime.RefreshWAPLinkClassTotal(context.Background(), instance, 1000, 27, class); err != nil {
		t.Fatal(err)
	}
	if resolves != 1 || class.Total != 912 {
		t.Fatalf("resolver/model changed: resolves=%d total=%d", resolves, class.Total)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWAPLinkClassTotalNativeRejectsUnprovenMetadataBeforeWrite(t *testing.T) {
	for _, scenario := range []string{"class nullable total", "class trigger", "link ownership type", "systype identity"} {
		t.Run(scenario, func(t *testing.T) {
			users, mock := testRepo(t)
			mock.ExpectQuery(classTotalSessionQuery).WillReturnRows(sqlmock.NewRows([]string{"mode", "auto", "client", "connection", "results", "catalog", "roles"}).
				AddRow("STRICT_TRANS_TABLES", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned_mock", "NONE"))
			ddl := classTotalDDL(t)
			if scenario == "class nullable total" {
				ddl = strings.Replace(ddl, "`total` bigint NOT NULL", "`total` bigint NULL", 1)
			}
			mock.ExpectQuery(classTotalDDLQuery).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("class", ddl))
			if scenario != "class nullable total" {
				mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `owned_mock`.`class` TO 'mock'@'localhost'"))
				triggers := 0
				if scenario == "class trigger" {
					triggers = 1
				}
				mock.ExpectQuery(classTotalTriggersQuery).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(triggers))
				if triggers == 0 {
					linkDDL := linkAddDDL
					if scenario == "link ownership type" {
						linkDDL = strings.Replace(linkDDL, "`userid` bigint", "`userid` int", 1)
					}
					mock.ExpectQuery("SHOW CREATE TABLE `wap_link`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("wap_link", linkDDL))
					if scenario == "systype identity" {
						systypeDDL := linkClassConfigAllFixtureDDL(t, "testdata/wap_link_configall_current_systype_ddl.txt")
						systypeDDL = strings.Replace(systypeDDL, "PRIMARY KEY (`typeid`)", "KEY `typeid` (`typeid`)", 1)
						mock.ExpectQuery("SHOW CREATE TABLE `systype`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("systype", systypeDDL))
					}
				}
			}
			x := legacy.TextFromString
			r := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return &WAPBLLConnection{CommandDB: users.DB}, nil }}
			class := &auth.WAPClassModel{UserID: 1000, ClassID: 27, TypeID: 6, TypePath: x("link/index.aspx")}
			err := r.RefreshWAPLinkClassTotal(context.Background(), func() (legacy.Text, error) { return x("fixture"), nil }, 1000, 27, class)
			if !errors.Is(err, ErrWAPClassTotalStoragePending) || strings.Contains(err.Error(), "was not expected") || strings.Contains(err.Error(), "could not match actual sql") {
				t.Fatalf("guard did not stop cleanly: %v", err)
			}
		})
	}
}

func TestWAPLinkClassTotalNativeRejectsMismatchedClassBeforeResolve(t *testing.T) {
	ctx := context.Background()
	x := legacy.TextFromString
	runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("unexpected Resolve"); return nil, nil }}
	instance := func() (legacy.Text, error) { t.Fatal("unexpected WapTool state"); return nil, nil }
	if err := runtime.RefreshWAPLinkClassTotal(ctx, instance, 1000, 0, nil); err != nil {
		t.Fatalf("synthetic class=0: %v", err)
	}
	for _, model := range []*auth.WAPClassModel{
		nil,
		{UserID: 2000, ClassID: 27, TypeID: 6, TypePath: x("link/index.aspx")},
		{UserID: 1000, ClassID: 28, TypeID: 6, TypePath: x("link/index.aspx")},
		{UserID: 1000, ClassID: 27, TypeID: 6, TypePath: x("forum/index.aspx")},
	} {
		if err := runtime.RefreshWAPLinkClassTotal(ctx, instance, 1000, 27, model); !errors.Is(err, ErrWAPClassTotalStoragePending) {
			t.Fatalf("invalid class %v: %v", model, err)
		}
	}
}
