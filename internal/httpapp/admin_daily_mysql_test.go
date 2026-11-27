package httpapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
	"kelin-go/internal/repository"
)

// This opt-in test clones only table definitions into a newly owned catalog.
// No business rows are copied or written in the source catalog.
func TestAdminDailyOwnedMySQL(t *testing.T) {
	if os.Getenv("KELIN_ADMIN_TEST_MYSQL") != "owned-admin-daily" {
		t.Skip("owned MySQL integration is opt-in")
	}
	cfg, err := config.Load(os.Getenv("KELIN_ADMIN_TEST_CONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 {
		t.Fatal("unexpected test MySQL endpoint")
	}
	source := cfg.MySQL.Database
	if source != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" {
		t.Fatal("unexpected source catalog")
	}
	cfg.MySQL.Username, cfg.MySQL.PasswordEnv = "root", "KELIN_ADMIN_TEST_ROOT_PASSWORD"
	creator, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = creator.Close() })
	ctx := context.Background()
	var selected string
	if err := creator.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&selected); err != nil || selected != source {
		t.Fatal("source identity differs", err)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	owned := "kelin_admin_daily_verify_" + hex.EncodeToString(nonce[:])
	if _, err := creator.ExecContext(ctx, "CREATE DATABASE `"+owned+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !strings.HasPrefix(owned, "kelin_admin_daily_verify_") || len(owned) != len("kelin_admin_daily_verify_")+32 {
			t.Error("unsafe cleanup catalog")
			return
		}
		if _, err := creator.ExecContext(ctx, "DROP DATABASE `"+owned+"`"); err != nil {
			t.Error("owned catalog cleanup failed", err)
		}
		var exists int
		if err := creator.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", owned).Scan(&exists); err != nil || exists != 0 {
			t.Error("owned catalog cleanup not confirmed", err)
		}
	})
	for _, table := range []string{"user", "wap_card", "class", "systype", "wap_bbs", "wap2_smalltype", "siteType", "domainname", "wap_sms_reg", "wap_log", "fcount", "vcount"} {
		if _, err := creator.ExecContext(ctx, "CREATE TABLE `"+owned+"`.`"+table+"` LIKE `"+source+"`.`"+table+"`"); err != nil {
			t.Fatal("clone table definition", table, err)
		}
	}
	cfg.MySQL.Database = owned
	db, err := database.Open(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	commands, err := database.OpenLegacyCommandPool(cfg.MySQL)
	if err != nil {
		t.Fatal(err)
	}
	defer commands.Close()
	if err := db.QueryRow("SELECT DATABASE()").Scan(&selected); err != nil || selected != owned {
		t.Fatal("owned identity differs", err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err != nil {
			t.Fatal("owned fixture statement failed", err)
		}
	}
	exec("INSERT INTO `user` (userid,siteid,username,nickname,password,managerlvl,sitename,version,endTime,CharFilter,UAFilter,UpFileType,MailServer,MailServerPassword,SiteMoneyName,lvlRegular,moneyregular,isCheck) VALUES (7,7,'adminfixture','owner',?,'01','fixture site',?, '2035-01-01','','','','','0','coin','','',0)", legacy.MD5("fixture-only"), strings.Repeat("0|", 32)+"fixture")
	// Site registration creates this owner counter; Visit only reads/updates it.
	// Seed the owned catalog, never create missing counters in the source catalog.
	exec("INSERT INTO vcount (vuser,vemail,vtitle,vurl,vcontent,vbanzhu) VALUES ('adminfixture','','fixture site','http://adminfixture.root.test','fixture','owner')")
	exec("INSERT INTO `user` (userid,siteid,username,nickname,password,managerlvl,endTime,money) VALUES (72,7,'memberfixture','old',?,'02','2035-01-01',123)", legacy.MD5("fixture-only"))
	exec("INSERT INTO systype (typeid,typename,typepath) VALUES (9,'forum','bbs/index.aspx')")
	exec("INSERT INTO sitetype (`ID`,`classname`,`rank`,`HangBiaoShi`) VALUES (1,'fixture type',1,0)")
	exec("INSERT INTO `class` (classid,userid,classname,typeid,total) VALUES (9,7,'fixture forum',9,1)")
	exec("INSERT INTO wap_bbs (id,userid,book_classid,book_title,book_author,book_content,book_date,reDate,MakerID,isCheck,topic,isVote,sendMoney,hasMoney,isdown,smalltype,viewType,viewMoney,book_img,freeRule) VALUES (77,7,9,'fixture post','owner','body',NOW(),NOW(),72,1,0,0,0,0,0,0,0,0,'','')")
	exec("INSERT INTO domainname (`ID`,`domain`,`isUseDNS`,`siteid`) VALUES (1,'root.test',1,1)")
	fixtureSettings := make(map[string]*string, len(cfg.Legacy.AppSettings)+2)
	for name, value := range cfg.Legacy.AppSettings {
		fixtureSettings[name] = value
	}
	// These policies apply only to this owned template-site/login-log fixture.
	templateLogin, recordLogin, sessionCaptcha := "1", "0", "0"
	fixtureSettings["KL_ModelSite_Close_Login"] = &templateLogin
	fixtureSettings["KL_CLOSE_LOG_INFO"] = &recordLogin
	fixtureSettings["KL_WEB_RegUser_CheckCode"] = &sessionCaptcha
	fixtureSettings["KL_WAPAdmin_NeedPassWord"] = &sessionCaptcha
	settings, err := legacy.NewAppSettings(fixtureSettings)
	if err != nil {
		t.Fatal(err)
	}
	resource := cfg.Legacy.CultureResource
	if !filepath.IsAbs(resource) {
		resource = filepath.Join(filepath.Dir(os.Getenv("KELIN_ADMIN_TEST_CONFIG")), resource)
	}
	culture, err := clrculture.LoadFile(resource)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewDefaultASPNETSessionStore()
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	users := repository.Users{DB: db, Timeout: 5 * time.Second}
	flow := LegacyFlow{Users: users, Sessions: store, WAPSettings: settings, WAPBLL: repository.NewWAPBLLRuntimeWithCommands(users, commands, time.Now), Culture: culture, Now: time.Now}
	flow.WAPCache = NewWAPCacheRuntime(settings, flow.WAPBLL, time.Now, culture)
	flow.WAPStatics, err = NewWAPPageStatics(settings)
	if err != nil {
		t.Fatal(err)
	}
	self, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "owned-self.json"), "", true)
	if err != nil {
		t.Fatal(err)
	}
	_, code, err := self.Issue(licensing.IssueInput{Domain: "127.0.0.1", SiteID: 7, Version: "3", RequestID: strings.Repeat("a", 32)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := self.Activate(code, "127.0.0.1", 7, time.Now()); err != nil {
		t.Fatal(err)
	}
	flow.SelfLicenses = self
	router, err := NativeRouter(ownedAdminDailyFlow{LegacyFlow: flow, t: t}, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(router)
	defer server.Close()
	client := server.Client()
	client.Jar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Timeout = 45 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	request := func(t *testing.T, method, path string, form url.Values) string {
		t.Helper()
		r, err := http.NewRequest(method, server.URL+path, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
		if method == http.MethodPost {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		response, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("%s %s status=%d err=%v owned-body=%s", method, path, response.StatusCode, err, body)
		}
		return string(body)
	}
	formFrom := func(t *testing.T, body string) url.Values {
		t.Helper()
		doc, err := html.Parse(strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		values := url.Values{}
		var visit func(*html.Node)
		visit = func(n *html.Node) {
			attrs := map[string]string{}
			for _, a := range n.Attr {
				attrs[a.Key] = a.Val
			}
			if n.Type == html.ElementNode && n.Data == "input" && attrs["name"] != "" && attrs["type"] != "submit" {
				values.Set(attrs["name"], attrs["value"])
			}
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				visit(child)
			}
		}
		visit(doc)
		return values
	}
	testDomain := func(t *testing.T) {
		// The actual login subtest must establish this identity first.
		if level, _ := session.GetString("Cache:ManagerLvl"); level != "01" {
			t.Fatal("native domain test requires real authenticated Session")
		}
		form := formFrom(t, request(t, "GET", "/admin/domain.html", nil))
		form.Set("domain", "new.test")
		body := request(t, "POST", "/admin/domain.html", form)
		if !strings.Contains(body, "保存成功") {
			t.Fatal("domain bind not confirmed")
		}
		var domain, realpath, title, clockText string
		readDomain := func() {
			t.Helper()
			if err := db.QueryRow("SELECT domain,realpath,title,siteimg FROM domainname WHERE ID<>1 AND siteid=7").Scan(&domain, &realpath, &title, &clockText); err != nil {
				t.Fatal("domain readback failed", err)
			}
		}
		readDomain()
		if domain != "new.test" || realpath != "http://new.test/?siteid=7" || title != "7" || clockText == "" {
			t.Fatal("native domain stored values differ")
		}
		oldClock := clockText
		form = formFrom(t, request(t, "GET", "/admin/domain.html", nil))
		// Use a domain not transformed by the configured KL_In keyword filter.
		form.Set("domain", "another.test")
		if body := request(t, "POST", "/admin/domain.html", form); !strings.Contains(body, "保存成功") {
			t.Fatal("domain update not confirmed")
		}
		readDomain()
		if domain != "another.test" || realpath != "http://another.test/?siteid=7" || clockText != oldClock {
			t.Fatal("native domain update changed original defaults")
		}
		form.Set("domain", "")
		if body := request(t, "POST", "/admin/domain.html", form); !strings.Contains(body, "绑定已解除") {
			t.Fatal("domain unbind not confirmed")
		}
		var remaining, roots int
		if err := db.QueryRow("SELECT COUNT(*) FROM domainname WHERE ID<>1 AND siteid=7").Scan(&remaining); err != nil || remaining != 0 {
			t.Fatal("domain unbind readback failed", err)
		}
		if err := db.QueryRow("SELECT COUNT(*) FROM domainname WHERE ID=1 AND domain='root.test' AND isUseDNS=1").Scan(&roots); err != nil || roots != 1 {
			t.Fatal("root domain changed", err)
		}
	}
	t.Run("native admin login captcha session and log", func(t *testing.T) {
		body := request(t, "GET", "/admin/login.html", nil)
		if !strings.Contains(body, `action="/admin/login.html"`) || strings.Contains(body, ".aspx") {
			t.Fatal("login is not native HTML")
		}
		request(t, "GET", "/admin/captcha.gif", nil)
		code, ok := session.GetString("CheckCode")
		if !ok || len(code) != 4 {
			t.Fatal("captcha missing from same Session")
		}
		form := url.Values{"ActionStatus": {"login"}, "UserName": {"adminfixture"}, "Password": {"wrong-fixture-password"}, "CheckCode": {code}}
		body = request(t, "POST", "/admin/login.html", form)
		if !strings.Contains(body, "密码错误") {
			t.Fatal("password rejection missing")
		}
		if level, _ := session.GetString("Cache:ManagerLvl"); level != "" {
			t.Fatal("failed login assigned identity")
		}
		form.Set("Password", "fixture-only")
		form.Set("CheckCode", "bad")
		body = request(t, "POST", "/admin/login.html", form)
		if !strings.Contains(body, "验证码有误") {
			t.Fatal("captcha rejection missing")
		}
		var logs int
		if err := db.QueryRow("SELECT COUNT(*) FROM wap_log").Scan(&logs); err != nil || logs != 0 {
			t.Fatal("rejected login wrote log", err)
		}
		form.Set("CheckCode", code)
		if body = request(t, "POST", "/admin/login.html", form); body != nativeAdminLoginSuccess {
			t.Fatal("native login failed")
		}
		for key, want := range map[string]string{"Cache:ManagerLvl": "01", "Cache:UserID": "7", "Cache:SiteId": "7"} {
			if got, _ := session.GetString(key); got != want {
				t.Fatal("login identity differs", key)
			}
		}
		if err := db.QueryRow("SELECT COUNT(*) FROM wap_log WHERE siteid=7 AND oper_userid=7 AND oper_type=2").Scan(&logs); err != nil || logs != 1 {
			t.Fatal("native login log not persisted", err)
		}
		var digest string
		if err := db.QueryRow("SELECT SidTimeOut FROM `user` WHERE userid=7").Scan(&digest); err != nil || digest == "" {
			t.Fatal("native login SID not persisted", err)
		}
		token, err := legacy.EncodeSIDPayload("7_888_7_0_" + digest)
		if sid, _ := session.GetString("Cache:SID"); err != nil || sid != token+"-2-0-0-0-320" {
			t.Fatal("native login SID format differs", err)
		}
		if !strings.Contains(request(t, "GET", "/admin/index.html", nil), `/admin/left.html`) {
			t.Fatal("native authenticated frames missing")
		}
	})
	t.Run("native domain bind update unbind and root preservation", testDomain)
	t.Run("native member account and complete SID storage", func(t *testing.T) {
		r := repository.NativeMemberLoginAccountsRepository{ReadDB: db, CommandDB: commands, Timeout: 5 * time.Second}
		account, err := r.FindMemberLoginByID(ctx, 7, 72)
		if err != nil || account == nil || account.UserID != 72 || account.SiteID != 0 || account.Password != legacy.MD5("fixture-only") {
			t.Fatal("native five-field account read failed", err)
		}
		byName, err := r.FindMemberLoginByName(ctx, 7, legacy.TextFromString("MEMBERFIXTURE"))
		if err != nil || byName == nil || byName.UserID != 72 || byName.Password != account.Password {
			t.Fatal("native original username comparison failed", err)
		}
		digestValue, err := legacy.WAPSessionDigest(72, account.Password)
		if err != nil {
			t.Fatal(err)
		}
		digest := legacy.TextFromString(digestValue)
		for _, repeat := range []bool{false, true} {
			confirmed, err := r.StoreMemberLoginSID(ctx, 7, 72, digest)
			if err != nil || !confirmed {
				t.Fatal("native SID store/readback failed", repeat, err)
			}
		}
		confirmed, err := r.StoreMemberLoginSID(ctx, 8, 72, legacy.TextFromString(legacy.MD5("different owned SID fixture")))
		if err != nil || confirmed {
			t.Fatal("cross-site SID persistence was accepted", err)
		}
		var stored string
		var money int64
		if err := db.QueryRow("SELECT SidTimeOut,money FROM `user` WHERE userid=72 AND siteid=7").Scan(&stored, &money); err != nil || stored != digest.String() || money != 123 {
			t.Fatal("native SID scope or balance readback changed", err)
		}
	})
	t.Run("user save readback second save", func(t *testing.T) {
		form := formFrom(t, request(t, "GET", "/Admin/UserModify.html?UserID=72", nil))
		// Submit the narrow edited fields; read-only identity is never writable.
		form = url.Values{"csrf": {form.Get("csrf")}, "bt_ok": {"save"}, "tb_nickname": {"<n>&x"}, "tb_realname": {"card raw <x>"}, "tb_money": {"999999"}}
		body := request(t, "POST", "/Admin/UserModify.html?UserID=72", form)
		if !strings.Contains(body, "保存成功!") {
			t.Fatal("profile save not confirmed")
		}
		fresh := formFrom(t, request(t, "GET", "/Admin/UserModify.html?UserID=72", nil))
		if fresh.Get("tb_nickname") != "<n>&x" || fresh.Get("tb_realname") != "card raw <x>" {
			t.Fatal("readback representation changed")
		}
		form.Set("tb_nickname", fresh.Get("tb_nickname"))
		request(t, "POST", "/Admin/UserModify.html?UserID=72", form)
		var nickname, realname string
		if err := db.QueryRow("SELECT nickname FROM `user` WHERE userid=72").Scan(&nickname); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow("SELECT realname FROM wap_card WHERE userid=72").Scan(&realname); err != nil {
			t.Fatal(err)
		}
		if nickname != "&lt;n&gt;&amp;x" || realname != "card raw <x>" {
			t.Fatal("second save or card persistence changed")
		}
		var balance int64
		if err := db.QueryRow("SELECT money FROM `user` WHERE userid=72").Scan(&balance); err != nil || balance != 123 {
			t.Fatal("ordinary profile save changed the read-only balance", err)
		}
	})
	t.Run("forum top and approval", func(t *testing.T) {
		form := formFrom(t, request(t, "GET", "/Admin/Forum.html", nil))
		form = url.Values{"csrf": {form.Get("csrf")}, "id": {"77"}, "action": {"top"}}
		request(t, "POST", "/Admin/Forum.html", form)
		form.Set("action", "approve")
		request(t, "POST", "/Admin/Forum.html", form)
		var top, check int
		if err := db.QueryRow("SELECT book_top,isCheck FROM wap_bbs WHERE id=77").Scan(&top, &check); err != nil || top != 1 || check != 0 {
			t.Fatal("forum persistence not confirmed", err)
		}
		if !strings.Contains(request(t, "GET", "/Admin/Forum.html", nil), "取消置顶") {
			t.Fatal("forum readback not rendered")
		}
	})
	t.Run("site defaults save reload", func(t *testing.T) {
		body := request(t, "GET", "/admin/sitedefaults.html", nil)
		if !strings.Contains(body, `name="needpassword"`) {
			t.Fatal("first defaults request did not require real operation-password approval")
		}
		approval := formFrom(t, body)
		approval.Set("action", "authorize")
		approval.Set("needpassword", "fixture-only")
		body = request(t, "POST", "/admin/sitedefaults.html", approval)
		if !strings.Contains(body, `name="revision"`) || strings.Contains(body, `name="needpassword"`) {
			t.Fatal("real operation approval did not unlock complete defaults form")
		}
		origin, err := url.Parse(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		cookieFound := false
		for _, cookie := range client.Jar.Cookies(origin) {
			if cookie.Name == "GET7" && len(cookie.Value) == 16 {
				cookieFound = true
			}
		}
		if !cookieFound {
			t.Fatal("latest operation approval did not preserve its daily Cookie")
		}
		var onlineRows int
		if err := db.QueryRow("SELECT COUNT(*) FROM fcount").Scan(&onlineRows); err != nil || onlineRows != 0 {
			t.Fatal("latest password approval unexpectedly visited or wrote ADMPASS", err)
		}
		form := adminSiteSettingsTestForm(true)
		form.Set("csrf", formFrom(t, body).Get("csrf"))
		form.Set("revision", formFrom(t, body).Get("revision"))
		form.Set("par29", "owned signature")
		body = request(t, "POST", "/admin/sitedefaults.html", form)
		if !strings.Contains(body, "默认参数已保存，并已从数据库完整回读确认。") {
			t.Fatalf("site defaults save not confirmed: owned-body=%s", body)
		}
		var version string
		if err := db.QueryRow("SELECT version FROM `user` WHERE userid=7").Scan(&version); err != nil {
			t.Fatal(err)
		}
		if strings.Split(version, "|")[29] != "owned signature" || !strings.Contains(request(t, "GET", "/admin/sitedefaults.html", nil), "owned signature") {
			t.Fatal("defaults persistence/readback differs")
		}
	})
	t.Run("site basic information save reload", func(t *testing.T) {
		body := request(t, "GET", "/admin/siteinfo.html", nil)
		form := adminSiteSettingsTestForm(false)
		form.Set("csrf", formFrom(t, body).Get("csrf"))
		form.Set("sitename", "<site>&x")
		body = request(t, "POST", "/admin/siteinfo.html", form)
		if !strings.Contains(body, "保存成功") {
			t.Fatal("basic information save not confirmed")
		}
		fresh := formFrom(t, request(t, "GET", "/admin/siteinfo.html", nil))
		if fresh.Get("sitename") != "<site>&x" {
			t.Fatal("site name readback changed")
		}
		var name string
		if err := db.QueryRow("SELECT sitename FROM `user` WHERE userid=7").Scan(&name); err != nil || name != "&lt;site&gt;&amp;x" {
			t.Fatal("basic information persistence differs", err)
		}
	})
	t.Run("native registration policy full readback and SMS preservation", func(t *testing.T) {
		instance, err := settings.GetAppString(legacy.TextFromString("InstanceName"))
		if err != nil {
			t.Fatal("registration instance unavailable", err)
		}
		r := repository.NativeAdminRegistrationPolicyRepository{Runtime: flow.WAPBLL, Instance: instance}
		initial, err := r.Read(ctx, 7)
		if err != nil || initial.Exists || initial.Revision == "" {
			t.Fatal("initial registration policy read failed", err)
		}
		created, err := r.Save(ctx, 7, repository.NativeAdminRegistrationPolicyInput{Mode: 3, Remark: "owned 注册说明", Revision: initial.Revision})
		if err != nil || created.State != repository.NativeAdminRegistrationPolicySaved || created.Policy.Mode != 3 || created.Policy.Remark != "owned 注册说明" {
			t.Fatal("registration insert not confirmed", err)
		}
		exec("UPDATE wap_sms_reg SET myorder='owned-provider',myorderid=13,checkCode='owned-code',firstName='owned',HangBiaoShi=5 WHERE siteid=7")
		exec("INSERT INTO wap_sms_reg (siteid,myorder,myorderid,checkCode,isClose,remark,firstName,HangBiaoShi) VALUES (8,'other-provider',11,'other-code',1,'other details','other',7)")
		current, err := r.Read(ctx, 7)
		if err != nil {
			t.Fatal("registration refreshed revision unavailable", err)
		}
		updated, err := r.Save(ctx, 7, repository.NativeAdminRegistrationPolicyInput{Mode: 4, Remark: "updated 注册说明", Revision: current.Revision})
		if err != nil || updated.State != repository.NativeAdminRegistrationPolicySaved {
			t.Fatal("registration update not confirmed", err)
		}
		var provider, receivingCode, firstName string
		var orderID, marker int64
		if err := db.QueryRow("SELECT myorder,myorderid,checkCode,firstName,HangBiaoShi FROM wap_sms_reg WHERE siteid=7").Scan(&provider, &orderID, &receivingCode, &firstName, &marker); err != nil || provider != "owned-provider" || orderID != 13 || receivingCode != "owned-code" || firstName != "owned" || marker != 5 {
			t.Fatal("unmodified SMS fields were not preserved", err)
		}
		stale, err := r.Save(ctx, 7, repository.NativeAdminRegistrationPolicyInput{Mode: 2, Remark: "stale", Revision: current.Revision})
		if err == nil || stale.State != repository.NativeAdminRegistrationPolicyConflict || stale.WriteAttempted {
			t.Fatal("stale revision was not rejected before write")
		}
		unchanged, err := r.Save(ctx, 7, repository.NativeAdminRegistrationPolicyInput{Mode: 4, Remark: "updated 注册说明", Revision: updated.Policy.Revision})
		if err != nil || unchanged.State != repository.NativeAdminRegistrationPolicyUnchanged || unchanged.WriteAttempted {
			t.Fatal("unchanged configuration was not confirmed", err)
		}
		other, err := r.Read(ctx, 8)
		if err != nil || other.Mode != 1 || other.Remark != "other details" {
			t.Fatal("other site's registration policy changed", err)
		}
		exec("INSERT INTO wap_sms_reg (siteid,myorder,myorderid,checkCode,isClose,remark,firstName,HangBiaoShi) VALUES (7,'duplicate',0,'duplicate',2,'duplicate','',0)")
		conflicted, err := r.Save(ctx, 7, repository.NativeAdminRegistrationPolicyInput{Mode: 0, Remark: "must not write", Revision: updated.Policy.Revision})
		if err == nil || conflicted.State != repository.NativeAdminRegistrationPolicyConflict || conflicted.WriteAttempted {
			t.Fatal("duplicate policy records did not prevent writes")
		}
	})
	t.Log("owned HTTP/MySQL fixture", owned, "source rows unchanged; cleanup scheduled")
}
