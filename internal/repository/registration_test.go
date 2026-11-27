package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"

	"github.com/DATA-DOG/go-sqlmock"
)

func registrationRepository(t *testing.T) (Users, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return Users{DB: db, Timeout: time.Second}, mock
}

func TestRegistrationCodeUserIDMatchesOriginalSentinels(t *testing.T) {
	repo, mock := registrationRepository(t)
	if got, err := repo.RegistrationCodeUserID(context.Background(), "  "); err != nil || got != -1 {
		t.Fatalf("blank got=%d err=%v", got, err)
	}
	query := regexp.QuoteMeta("SELECT userid FROM user_regcode WHERE regcode COLLATE utf8mb4_general_ci = ? COLLATE utf8mb4_general_ci LIMIT 1")
	mock.ExpectQuery(query).WithArgs("missing").WillReturnError(sql.ErrNoRows)
	if got, err := repo.RegistrationCodeUserID(context.Background(), " missing "); err != nil || got != -1 {
		t.Fatalf("missing got=%d err=%v", got, err)
	}
	mock.ExpectQuery(query).WithArgs("unused").WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow("0"))
	if got, err := repo.RegistrationCodeUserID(context.Background(), "unused"); err != nil || got != 0 {
		t.Fatalf("unused got=%d err=%v", got, err)
	}
	mock.ExpectQuery(query).WithArgs("used").WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow("1234"))
	if got, err := repo.RegistrationCodeUserID(context.Background(), "used"); err != nil || got != 1234 {
		t.Fatalf("used got=%d err=%v", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUserActionSecondsMatchesOriginalNoRowAndValueBehavior(t *testing.T) {
	repo, mock := registrationRepository(t)
	query := regexp.QuoteMeta("SELECT TIMESTAMPDIFF(SECOND,ftime,CURRENT_TIMESTAMP) FROM fcount WHERE fip=? AND fuserid=? AND userid=? LIMIT 1")
	mock.ExpectQuery(query).WithArgs("127.0.0.1", int64(1000), int64(0)).WillReturnError(sql.ErrNoRows)
	if got, err := repo.UserActionSeconds(context.Background(), 1000, 0, "127.0.0.1"); err != nil || got != 0 {
		t.Fatalf("no row got=%d err=%v", got, err)
	}
	mock.ExpectQuery(query).WithArgs("127.0.0.1", int64(1000), int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"seconds"}).AddRow(int64(29)))
	if got, err := repo.UserActionSeconds(context.Background(), 1000, 0, "127.0.0.1"); err != nil || got != 29 {
		t.Fatalf("row got=%d err=%v", got, err)
	}
	mock.ExpectQuery(query).WithArgs("127.0.0.1", int64(1000), int64(0)).
		WillReturnRows(sqlmock.NewRows([]string{"seconds"}).AddRow(nil))
	if _, err := repo.UserActionSeconds(context.Background(), 1000, 0, "127.0.0.1"); err == nil {
		t.Fatal("NULL elapsed time accepted")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterManualPreservesOriginalReferralAndInviteOrder(t *testing.T) {
	repo, mock := registrationRepository(t)
	referrer := int64(1000)
	in := RegistrationInput{SiteID: 1000, Username: "member", Nickname: "新人", Password: "secret", Mobile: "13", Sex: "0",
		Email: "member@example.test", IP: "127.0.0.1", Remark: "remark", InitialMoney: 8, MaxPerPage: 100,
		ReferrerID: &referrer, InviteMode: true, RegCode: "CODE0001"}
	site := &auth.SiteInfo{Nickname: "站长", SiteName: "测试站", MailServer: "欢迎内容", SiteMoneyName: "金币",
		MoneyRegular: "0|0|0|0|12", LvlRegular: "0|0|0|0|3"}
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)")).
		WithArgs(int64(1000), "member", "新人", legacy.MD5("secret"), "02", "0", "13", "member@example.test", int64(8), "127.0.0.1", int64(100), "remark").
		WillReturnResult(sqlmock.NewResult(1001, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO wap_message(siteid,userid,nickname,title,content,touserid,issystem) VALUES (?,?,?,?,?,?,1)")).
		WithArgs(int64(1000), int64(1000), "站长", "测试站 欢迎您！", "欢迎内容", int64(1001)).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET money=money+?,expr=expr+? WHERE userid=?")).
		WithArgs(int64(12), int64(3), int64(1000)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,`rank`,addtime,friendtype) VALUES (?,?,?,?,?,0,CURRENT_TIMESTAMP(3),5)")).
		WithArgs(int64(1000), int64(1000), int64(1001), "", "新人").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO wap_message(siteid,userid,nickname,title,content,touserid,issystem) VALUES (?,?,?,?,?,?,1)")).
		WithArgs(int64(1000), int64(1000), "站长", "新会员 新人 注册成功，你获得12个金币奖励！经验获得：3", "推荐成功", int64(1000)).WillReturnResult(sqlmock.NewResult(2, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE user_regcode SET userid=? WHERE siteid=? AND regcode COLLATE utf8mb4_general_ci = ? COLLATE utf8mb4_general_ci")).
		WithArgs(int64(1001), int64(1000), "CODE0001").WillReturnResult(sqlmock.NewResult(0, 1))
	got, err := repo.RegisterManual(context.Background(), in, site)
	if err != nil || got != 1001 {
		t.Fatalf("got=%d err=%v", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterManualKeepsInsertedUserWhenReferralWriteFails(t *testing.T) {
	repo, mock := registrationRepository(t)
	referrer := int64(1000)
	in := RegistrationInput{SiteID: 1000, Username: "member", Nickname: "新人", Password: "secret", ReferrerID: &referrer}
	site := &auth.SiteInfo{MoneyRegular: "0|0|0|0|12", LvlRegular: "0|0|0|0|3"}
	mock.ExpectExec("INSERT INTO `user`").WillReturnResult(sqlmock.NewResult(1001, 1))
	mock.ExpectExec("UPDATE `user` SET money").WillReturnError(errors.New("reward failure"))
	got, err := repo.RegisterManual(context.Background(), in, site)
	if err == nil || got != 1001 {
		t.Fatalf("got=%d err=%v", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationRuleAtUsesOriginalZeroFallback(t *testing.T) {
	for _, c := range []struct {
		value string
		want  int64
	}{{"0|1|2|3|4", 4}, {"0|1", 0}, {"0|1|2|3|bad", 0}, {"", 0}} {
		if got := registrationRuleAt(c.value, 4); got != c.want {
			t.Fatalf("registrationRuleAt(%q)=%d want=%d", c.value, got, c.want)
		}
	}
}
