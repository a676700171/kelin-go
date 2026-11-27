package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminUserAddReadbackFixture(t *testing.T) (registrationWritePlan, AdminManagedUser, string, string, int64) {
	t.Helper()
	plan, err := planRegistrationUserInsert(RegistrationInput{SiteID: 2000, Username: "newuser", Nickname: "newnick", Password: " pass ", Sex: "2", Mobile: "13", Email: "opaque-email", InitialMoney: 7, IP: "127.0.0.1", MaxPerPage: 20, Remark: "original source remark"})
	if err != nil {
		t.Fatal(err)
	}
	user := AdminManagedUser{UserID: 2042, SiteID: 2000, Values: map[string]string{"userid": "2042"}}
	for _, field := range []struct {
		name  string
		index int
	}{{"siteid", 0}, {"username", 1}, {"nickname", 2}, {"managerlvl", 4}, {"sex", 5}, {"mobile", 6}, {"email", 7}, {"money", 8}, {"remark", 11}} {
		switch value := plan.args[field.index].(type) {
		case string:
			user.Values[field.name] = value
		case int64:
			user.Values[field.name] = strconv.FormatInt(value, 10)
		default:
			t.Fatal("unexpected qualified plan type")
		}
	}
	return plan, user, plan.args[3].(string), plan.args[9].(string), plan.args[10].(int64)
}

func TestNativeAdminUserAddFinalSelectedConnectionReadbackAndLateFailure(t *testing.T) {
	for _, mode := range []string{"confirmed", "missing-user", "credential-query-error", "different-password", "different-nickname"} {
		t.Run(mode, func(t *testing.T) {
			plan, wanted, password, ip, page := nativeAdminUserAddReadbackFixture(t)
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
			query := "SELECT `" + strings.Join(adminUserProfileColumns, "`,`") + "` FROM `user` WHERE `userid`=?"
			first := mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(2042))
			if mode == "missing-user" {
				first.WillReturnRows(sqlmock.NewRows(adminUserProfileColumns))
			} else {
				if mode == "different-nickname" {
					wanted.Values["nickname"] = "other"
				}
				row := make([]driver.Value, len(adminUserProfileColumns))
				for i, column := range adminUserProfileColumns {
					row[i] = wanted.Values[column]
				}
				first.WillReturnRows(sqlmock.NewRows(adminUserProfileColumns).AddRow(row...))
				second := mock.ExpectQuery(regexp.QuoteMeta("SELECT password,lastloginip,maxperpage_content FROM `user` WHERE userid=?")).WithArgs(int64(2042))
				if mode == "credential-query-error" {
					second.WillReturnError(errors.New("controlled readback failure"))
				} else {
					if mode == "different-password" {
						password = "different"
					}
					second.WillReturnRows(sqlmock.NewRows([]string{"password", "lastloginip", "maxperpage_content"}).AddRow(password, ip, page))
				}
			}
			user, err := nativeAdminUserAddReadback(context.Background(), conn, 2042, plan)
			if mode == "confirmed" {
				if err != nil || user.UserID != 2042 || user.SiteID != 2000 || user.Values["username"] != "newuser" {
					t.Fatalf("actual readback: %+v %v", user, err)
				}
				if _, exposed := user.Values["password"]; exposed {
					t.Fatal("credential leaked into managed user result")
				}
			} else if err == nil || !reflect.DeepEqual(user, AdminManagedUser{}) {
				t.Fatal("unconfirmed readback returned a usable user")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminUserAddFinalReadbackConfirmsActualOriginalAssignments(t *testing.T) {
	plan, user, password, ip, page := nativeAdminUserAddReadbackFixture(t)
	if err := nativeAdminUserAddConfirmReadback(2042, user, plan, password, ip, page); err != nil {
		t.Fatal(err)
	}
	if _, exposed := user.Values["password"]; exposed {
		t.Fatal("readback view exposed stored credential")
	}
	user.Values["money"] = "12"
	if err := nativeAdminUserAddConfirmReadback(2042, user, plan, password, ip, page); err != nil {
		t.Fatal("legitimate later referral cash change rejected")
	}
}

func TestNativeAdminUserAddFinalReadbackRejectsMissingDifferentOrUnconfirmedState(t *testing.T) {
	for _, mutation := range []string{"userid", "site", "password", "ip", "max-page", "username", "nickname", "managerlvl", "sex", "mobile", "email", "remark", "missing-email"} {
		t.Run(mutation, func(t *testing.T) {
			plan, user, password, ip, page := nativeAdminUserAddReadbackFixture(t)
			switch mutation {
			case "userid":
				user.UserID++
			case "site":
				user.SiteID++
			case "password":
				password = "not-the-current-created-digest"
			case "ip":
				ip = "different"
			case "max-page":
				page++
			case "missing-email":
				delete(user.Values, "email")
			default:
				user.Values[mutation] = "changed"
			}
			if err := nativeAdminUserAddConfirmReadback(2042, user, plan, password, ip, page); err == nil {
				t.Fatal("changed or missing save readback accepted")
			}
		})
	}
}
