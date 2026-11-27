package repository

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

const bookViewAddWitnessUserColumns = "userid,siteid,username,nickname,password,managerlvl,sex,age,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,money,moneyname,moneyregular,RegTime,LastLoginIP,LastLoginTime,LoginTimes,LockUser,headimg,remark,sitename,siteimg,siteuptip,sitedowntip,siteposition,siterowremark,sitelistflag,sitelist,sitetype,MaxPerPage_Default,MaxPerPage_Content,MaxFileSize,SaveUpFilesPath,UpFileType,CharFilter,UAFilter,SessionTimeout,MailServer,MailServerUserName,MailServerPassWord,sitemoneyname,sitespace,myspace,siteRight,SidTimeOut,lvlNumer,lvlTimeImg,lvlRegular,myBankMoney,myBankTime,chuiNiu,expR,endTime,version,RMB,siteVIP,ZoneCount,HangBiaoShi,isCheck,bbsCount,bbsReCount,actionTime,actionState,TJCount"
const bookViewAddWitnessClassColumns = "classid,childid,userid,classname,typeid,position,smallimg,siteimg,sitelist,siterowremark,sitedowntip,hits,articlenum,adminusername,introduce,rank,creatdate,ismodel,ishidden,password,needMoney,subMoney,allowUser,topicID,bbsFace,bbsType,total,HangBiaoShi,isCheck"

func bookViewAddWitnessFixture(t *testing.T, file string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
}

func bookViewAddWitnessPool(t *testing.T) (NativeAdminDirectPool, sqlmock.Sqlmock) {
	t.Helper()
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
	return NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second,
		Binding: NativeMemberCommonEffectsBinding{ServerUUID: "post-witness-server", Schema: "kelin", Actor: "fixture@localhost"}}, mock
}

func bookViewAddWitnessBinding(mock sqlmock.Sqlmock, server string) {
	mock.ExpectQuery(nativeMemberOnlineBindingSQL).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).
		AddRow(server, "kelin", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}

func bookViewAddWitnessDDL(mock sqlmock.Sqlmock, requested, returned, ddl string) {
	mock.ExpectQuery("SHOW CREATE TABLE `" + requested + "`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(returned, ddl))
}

func bookViewAddWitnessMetadata(mock sqlmock.Sqlmock, table, ddl string) {
	bookViewAddWitnessDDL(mock, table, table, ddl)
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `kelin`.`" + table + "` TO 'fixture'@'localhost'"))
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func TestNativeBookViewAddWitnessExtractsAllProvenColumnsInOrder(t *testing.T) {
	for _, tc := range []struct{ table, file, columns string }{
		{"user", "admin_site_settings_runtime_user_ddl.txt", bookViewAddWitnessUserColumns},
		{"user", "mysql_wap_user_write_ddl.txt", strings.TrimSuffix(bookViewAddWitnessUserColumns, ",bbsCount,bbsReCount,actionTime,actionState,TJCount")},
		{"class", "wap_link_return_current_class_ddl.txt", bookViewAddWitnessClassColumns},
		{"class", "wap_index_edit_class_ddl.txt", bookViewAddWitnessClassColumns},
	} {
		t.Run(tc.file, func(t *testing.T) {
			ddl := bookViewAddWitnessFixture(t, tc.file)
			want := strings.Split(tc.columns, ",")
			for _, text := range []string{ddl, strings.ReplaceAll(ddl, "\n", "\r\n")} {
				if got := nativeBookViewAddSchemaColumns(tc.table, text); !slices.Equal(got, want) {
					t.Fatalf("full column witness differs: got %v, want %v", got, want)
				}
			}
		})
	}
}

func TestNativeBookViewAddWitnessNeverTreatsPartialDDLAsProven(t *testing.T) {
	for _, tc := range []struct{ table, ddl string }{
		{"user", ""},
		{"class", ""},
		{"user", "CREATE TABLE `user` (\n  `userid` bigint,\n  `bbsCount` int\n) ENGINE=InnoDB"},
		{"class", "CREATE TABLE `class` (\n  `classid` bigint,\n  `userid` bigint,\n  `smallimg` longtext\n) ENGINE=InnoDB"},
		{"other", bookViewAddWitnessFixture(t, "wap_link_return_current_class_ddl.txt")},
		{"user", bookViewAddWitnessFixture(t, "wap_link_return_current_class_ddl.txt")},
		{"class", bookViewAddWitnessFixture(t, "admin_site_settings_runtime_user_ddl.txt")},
	} {
		if nativeBookViewAddSchemaColumns(tc.table, tc.ddl) != nil || nativeBookViewAddDDLMatches(tc.table, tc.ddl, tc.ddl) {
			t.Fatalf("partial, foreign or unproven DDL admitted for %q", tc.table)
		}
	}
	classDDL := bookViewAddWitnessFixture(t, "wap_link_return_current_class_ddl.txt")
	if nativeDefaultsSchemaColumns(classDDL) != nil {
		t.Fatal("post repair broadened the shared defaults guard")
	}
}

func TestNativeBookViewAddWitnessAllowsOnlyExistingAllocatorAndCRLFNormalization(t *testing.T) {
	for _, tc := range []struct{ table, file string }{
		{"user", "admin_site_settings_runtime_user_ddl.txt"},
		{"user", "mysql_wap_user_write_ddl.txt"},
		{"class", "wap_link_return_current_class_ddl.txt"},
		{"class", "wap_index_edit_class_ddl.txt"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			ddl := bookViewAddWitnessFixture(t, tc.file)
			lines := strings.Split(ddl, "\n")
			last := len(lines) - 1
			lines[last] = userVisitWriteAutoIncrement.ReplaceAllString(lines[last], "AUTO_INCREMENT=999999")
			advanced := strings.Join(lines, "\n")
			if advanced == ddl {
				t.Fatal("allocator fixture did not change")
			}
			for _, observed := range []string{ddl, advanced, strings.ReplaceAll(advanced, "\n", "\r\n")} {
				if !nativeBookViewAddDDLMatches(tc.table, ddl, observed) || !nativeBookViewAddDDLMatches(tc.table, observed, ddl) {
					t.Fatal("exact proven allocator witness rejected")
				}
			}
		})
	}
}

func TestNativeBookViewAddWitnessRejectsAnyCapturedDeclarationDrift(t *testing.T) {
	for _, tc := range []struct{ table, file string }{
		{"user", "admin_site_settings_runtime_user_ddl.txt"},
		{"class", "wap_link_return_current_class_ddl.txt"},
	} {
		t.Run(tc.table, func(t *testing.T) {
			ddl := bookViewAddWitnessFixture(t, tc.file)
			lines := strings.Split(ddl, "\n")
			reordered := slices.Clone(lines)
			reordered[1], reordered[2] = reordered[2], reordered[1]
			duplicate := append(slices.Clone(lines[:2]), lines[1])
			duplicate = append(duplicate, lines[2:]...)
			withoutColumn := append(slices.Clone(lines[:2]), lines[3:]...)
			firstName, _, _ := strings.Cut(lines[1][3:], "` ")
			for name, changed := range map[string]string{
				"type":             strings.Replace(ddl, " bigint", " int", 1),
				"default":          strings.Replace(ddl, "DEFAULT '0'", "DEFAULT '1'", 1),
				"case":             strings.Replace(ddl, "`"+firstName+"`", "`"+strings.ToUpper(firstName)+"`", 1),
				"name":             strings.Replace(ddl, "`"+firstName+"`", "`unknown_column`", 1),
				"order":            strings.Join(reordered, "\n"),
				"duplicate":        strings.Join(duplicate, "\n"),
				"removed":          strings.Join(withoutColumn, "\n"),
				"extra":            strings.Replace(ddl, "\n  PRIMARY KEY", "\n  `unproven` int DEFAULT NULL,\n  PRIMARY KEY", 1),
				"collation":        strings.Replace(ddl, "COLLATE utf8mb4_bin", "COLLATE utf8mb4_general_ci", 1),
				"charset-spelling": strings.Replace(ddl, "COLLATE utf8mb4_bin", "CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", 1),
				"options":          strings.Replace(ddl, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
				"trailing-newline": ddl + "\n",
				"comment":          strings.Replace(ddl, "\n  PRIMARY KEY", "\n  /* changed */ PRIMARY KEY", 1),
			} {
				t.Run(name, func(t *testing.T) {
					if changed == ddl {
						t.Fatal("drift fixture did not change")
					}
					if nativeBookViewAddDDLMatches(tc.table, ddl, changed) || nativeBookViewAddDDLMatches(tc.table, changed, ddl) {
						t.Fatal("captured DDL drift admitted")
					}
				})
			}
		})
	}
}

func TestNativeBookViewAddWitnessCaptureUsesActualPoolAndBothMetadataGuards(t *testing.T) {
	user := bookViewAddWitnessFixture(t, "admin_site_settings_runtime_user_ddl.txt")
	for _, file := range []string{"wap_link_return_current_class_ddl.txt", "wap_index_edit_class_ddl.txt"} {
		t.Run(file, func(t *testing.T) {
			pool, mock := bookViewAddWitnessPool(t)
			class := bookViewAddWitnessFixture(t, file)
			bookViewAddWitnessBinding(mock, pool.Binding.ServerUUID)
			bookViewAddWitnessDDL(mock, "user", "user", user)
			bookViewAddWitnessDDL(mock, "class", "class", class)
			bookViewAddWitnessMetadata(mock, "user", user)
			bookViewAddWitnessMetadata(mock, "class", class)
			got, err := CaptureNativeBookViewAddSchema(context.Background(), pool, user)
			if err != nil || got != (NativeBookViewAddSchema{UserDDL: user, ClassDDL: class}) {
				t.Fatalf("actual captured schema and lease chain rejected: %v, %v", got, err)
			}
		})
	}
}

func TestNativeBookViewAddWitnessCaptureRejectsReobservedMetadataDrift(t *testing.T) {
	user := bookViewAddWitnessFixture(t, "admin_site_settings_runtime_user_ddl.txt")
	class := bookViewAddWitnessFixture(t, "wap_link_return_current_class_ddl.txt")
	for _, table := range []string{"user", "class"} {
		for _, failure := range []string{"ddl", "table-name", "grants", "trigger", "query"} {
			t.Run(table+"/"+failure, func(t *testing.T) {
				pool, mock := bookViewAddWitnessPool(t)
				bookViewAddWitnessBinding(mock, pool.Binding.ServerUUID)
				bookViewAddWitnessDDL(mock, "user", "user", user)
				bookViewAddWitnessDDL(mock, "class", "class", class)
				ddl := user
				if table == "class" {
					bookViewAddWitnessMetadata(mock, "user", user)
					ddl = class
				}
				switch failure {
				case "query":
					mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnError(errors.New("metadata interrupted"))
				case "ddl":
					bookViewAddWitnessDDL(mock, table, table, strings.Replace(ddl, "DEFAULT '0'", "DEFAULT '1'", 1))
				case "table-name":
					bookViewAddWitnessDDL(mock, table, "wrong_table", ddl)
				case "grants":
					bookViewAddWitnessDDL(mock, table, table, ddl)
					mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT SELECT ON `kelin`.* TO 'fixture'@'localhost'"))
				case "trigger":
					bookViewAddWitnessDDL(mock, table, table, ddl)
					mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow("GRANT TRIGGER ON `kelin`.* TO 'fixture'@'localhost'"))
					mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
				}
				got, err := CaptureNativeBookViewAddSchema(context.Background(), pool, user)
				if err == nil || got != (NativeBookViewAddSchema{}) {
					t.Fatal("unproven capture leaked a usable schema", got, err)
				}
			})
		}
	}
}

func TestNativeBookViewAddWitnessMissingRequiredColumnsStillFailsBeforeMetadata(t *testing.T) {
	old := bookViewAddWitnessFixture(t, "mysql_wap_user_write_ddl.txt")
	if len(nativeBookViewAddSchemaColumns("user", old)) != 66 {
		t.Fatal("original full user fixture is not proven")
	}
	for _, tc := range []struct {
		schema NativeBookViewAddSchema
		table  string
	}{
		{NativeBookViewAddSchema{UserDDL: old}, "user"},
		{NativeBookViewAddSchema{}, "user"},
		{NativeBookViewAddSchema{}, "class"},
		{NativeBookViewAddSchema{}, "other"},
	} {
		r := NativeBookViewAddRepository{Schema: tc.schema}
		if err := r.witness(context.Background(), nil, tc.table); !errors.Is(err, ErrNativeBookViewAddStorage) {
			t.Fatal("required-column admission weakened", err)
		}
	}
}

func TestNativeBookViewAddWitnessCaptureBindingAndPoolContractsRemainRequired(t *testing.T) {
	user := bookViewAddWitnessFixture(t, "admin_site_settings_runtime_user_ddl.txt")
	for _, failure := range []string{"binding", "timeout", "command-matched-rows"} {
		t.Run(failure, func(t *testing.T) {
			pool, mock := bookViewAddWitnessPool(t)
			if failure == "command-matched-rows" {
				conn, _, cancel, err := pool.OpenCommand(context.Background())
				cancel()
				if err == nil || conn != nil {
					t.Fatal("unqualified command pool admitted", err)
				}
				return
			}
			if failure == "timeout" {
				pool.Timeout = 0
			} else {
				bookViewAddWitnessBinding(mock, "other-server")
			}
			got, err := CaptureNativeBookViewAddSchema(context.Background(), pool, user)
			if !errors.Is(err, ErrNativeAdminDirectPool) || got != (NativeBookViewAddSchema{}) {
				t.Fatal("real pool admission weakened", got, err)
			}
		})
	}
}
