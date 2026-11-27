package httpapp

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const nativeAdminUserModifyCSRF = "NativeAdminUserModify:CSRF"
const nativeAdminUserModifyReservation = "NativeAdminUserModify:Reservation"
const nativeAdminUserModifyFlash = "NativeAdminUserModify:Flash"

// URLs must be supplied by the actual registered original popup services.
// They are not inferred from a pathname, role, test renderer or fake callback.
type NativeAdminUserModifyAuxiliaryNavigation interface {
	NativeAdminUserModifyAuxiliaryURLs(int64, int64) (string, string, bool)
}

type NativeAdminUserModifyService struct {
	reads      *NativeAdminReads
	store      *repository.NativeAdminUserModifyRepository
	auxiliary  NativeAdminUserModifyAuxiliaryNavigation
	registered bool
}

func NewNativeAdminUserModifyService(reads *NativeAdminReads, store *repository.NativeAdminUserModifyRepository, auxiliary NativeAdminUserModifyAuxiliaryNavigation) (*NativeAdminUserModifyService, error) {
	if reads == nil || store == nil || nativeMemberLoginMissing(auxiliary) || reads.userAccessExpiry == nil {
		return nil, repository.ErrNativeAdminUserModify
	}
	if _, err := NewNativeAdminReads(reads.dependencies); err != nil {
		return nil, err
	}
	var userPool, accountPool repository.NativeAdminDirectPool
	switch users := reads.dependencies.Users.(type) {
	case repository.NativeAdminDirectUsersRepository:
		userPool = users.Pool
	case *repository.NativeAdminDirectUsersRepository:
		if users == nil {
			return nil, repository.ErrNativeAdminUserModify
		}
		userPool = users.Pool
	default:
		return nil, repository.ErrNativeAdminUserModify
	}
	switch accounts := reads.dependencies.Accounts.(type) {
	case repository.NativeAdminDirectAccountsRepository:
		accountPool = accounts.Pool
	case *repository.NativeAdminDirectAccountsRepository:
		if accounts == nil {
			return nil, repository.ErrNativeAdminUserModify
		}
		accountPool = accounts.Pool
	default:
		return nil, repository.ErrNativeAdminUserModify
	}
	if userPool != accountPool || !store.UsesNativeAdminDirectPool(userPool) {
		return nil, repository.ErrNativeAdminUserModify
	}
	return &NativeAdminUserModifyService{reads: reads, store: store, auxiliary: auxiliary}, nil
}

func nativeAdminUserModifyURL(raw string, site int64, requiredPath string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" || u.Path != requiredPath {
		return false
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || query.Get("siteid") != strconv.FormatInt(site, 10) {
		return false
	}
	for key, values := range query {
		if len(values) != 1 || strings.EqualFold(key, "sid") {
			return false
		}
	}
	return true
}

func (s *NativeAdminUserModifyService) RegisterNativeRoutes(router *gin.Engine) error {
	if s == nil || router == nil || s.store == nil || s.registered || s.reads == nil || nativeMemberLoginMissing(s.auxiliary) {
		return repository.ErrNativeAdminUserModify
	}
	for _, route := range router.Routes() {
		if route.Path == frontend.AdminUserModifyPath && (route.Method == http.MethodGet || route.Method == http.MethodPost) {
			return repository.ErrNativeAdminUserModify
		}
	}
	handler := func(c *gin.Context) {
		result, err := s.LoadAdminUserModifyPage(c.Request.Context(), c.Request)
		if err != nil {
			nativeAdminResponseHandler(func(context.Context, *http.Request) (Response, error) { return Response{}, err })(c)
			return
		}
		if result.RedirectURL != "" {
			for _, cookie := range result.SetCookies {
				c.Writer.Header().Add("Set-Cookie", cookie)
			}
			c.Header("Cache-Control", "no-store")
			c.Redirect(result.Status, result.RedirectURL)
			return
		}
		var body strings.Builder
		if err := frontend.RenderAdminUserModify(io.Writer(&body), result.View); err != nil {
			nativeAdminResponseHandler(func(context.Context, *http.Request) (Response, error) { return Response{}, err })(c)
			return
		}
		for _, cookie := range result.SetCookies {
			c.Writer.Header().Add("Set-Cookie", cookie)
		}
		c.Header("Cache-Control", "no-store")
		c.Data(result.Status, "text/html; charset=utf-8", []byte(body.String()))
	}
	// Existing add-only registrar owns editor CSS/JS, so this adds no assets.
	router.GET(frontend.AdminUserModifyPath, handler)
	router.POST(frontend.AdminUserModifyPath, handler)
	s.registered = true
	return nil
}

func (s *NativeAdminUserModifyService) NativeAdminUserModifyNavigation(site int64) (render.NativeAdminUserReadNavigation, bool) {
	if s == nil || !s.registered || site <= 0 {
		return render.NativeAdminUserReadNavigation{}, false
	}
	return render.NativeAdminUserReadNavigation{URL: frontend.AdminUserModifyPath + "?siteid=" + strconv.FormatInt(site, 10), SelectionParameter: "userid", SingleSelection: true}, true
}

func nativeAdminUserModifyInput(values legacy.RequestValues, post bool) error {
	queryFields := map[string]bool{"siteid": true, "classid": true, "userid": true, "update": true}
	forms := map[string]bool{"siteid": true, "classid": true, "userid": true, "csrf": true, "update": true, "bt_ok": true, "bt_return": true, "tb_userid": true, "tb_username": true,
		"tb_nickname": true, "tb_password": true, "tb_repw": true, "ddl_right": true, "ddl_subtype": true, "tb_showidendtime": true, "tb_changdate": true, "tb_rmb": true, "tb_money": true,
		"tb_expr": true, "tb_mybankmoney": true, "tb_moneyname": true, "ddl_sex": true, "tb_age": true, "tb_shenggao": true, "tb_tizhong": true, "tb_xingzuo": true, "tb_aihao": true,
		"ddl_fenfuo": true, "tb_city": true, "tb_qq": true, "tb_remark": true, "tb_mailserverusername": true, "tb_ltd": true, "tb_realname": true, "tb_zhiye": true,
		"tb_tel": true, "tb_mobile": true, "tb_email": true, "tb_website": true, "tb_address": true, "tb_postcode": true, "tb_sale": true, "tb_id": true, "tb_bank": true,
		"tb_account": true, "tb_logintimes": true, "ddl_lockuser": true}
	for _, pair := range []struct {
		fields  legacy.Values
		allowed map[string]bool
	}{{values.Query, queryFields}, {values.Form, forms}} {
		seen := map[string]bool{}
		for _, field := range pair.fields {
			key := strings.ToLower(field.Name.String())
			if !pair.allowed[key] || seen[key] {
				return repository.ErrNativeAdminUserModify
			}
			seen[key] = true
		}
	}
	if post && (values.Form.Get("userid") == nil || values.Form.Get("siteid") == nil || values.Form.Get("csrf") == nil || values.Form.Get("bt_ok") == nil && values.Form.Get("bt_return") == nil) {
		return repository.ErrNativeAdminUserModify
	}
	return nil
}

func nativeAdminUserModifyFields(user repository.AdminManagedUser, card map[string]string, expiry string) (frontend.AdminUserModifyFields, error) {
	v := user.Values
	f := frontend.AdminUserModifyFields{UserID: strconv.FormatInt(user.UserID, 10), Username: v["username"], Nickname: v["nickname"], Role: v["managerlvl"], Identity: v["SessionTimeout"], AccessExpiry: expiry,
		RMB: v["RMB"], Money: v["money"], Experience: v["expr"], BankMoney: v["myBankMoney"], Medals: v["moneyname"], Sex: v["sex"], Age: v["age"], Height: v["shenggao"], Weight: v["tizhong"],
		Constellation: v["xingzuo"], MaritalStatus: v["fenfuo"], City: v["city"], Remark: v["remark"], PhoneModel: v["MailServerUserName"], Occupation: v["zhiye"], Mobile: v["mobile"], Email: v["email"],
		RegisteredAt: v["RegTime"], LastLoginAt: v["LastLoginTime"], LastLoginIP: v["LastLoginIP"], LoginSeconds: v["LoginTimes"], LockState: v["LockUser"]}
	parts := strings.Split(v["aihao"]+"_", "_")
	f.Hobby, f.QQ = parts[0], parts[1]
	if f.Identity == "" {
		f.Identity = "0"
	}
	if f.MaritalStatus != "\u5df2\u5a5a" && f.MaritalStatus != "\u672a\u5a5a" && f.MaritalStatus != " " {
		f.MaritalStatus = "\u5df2\u5a5a"
	}
	decimal, err := legacy.ParseDecimal(f.RMB)
	if err != nil {
		return frontend.AdminUserModifyFields{}, err
	}
	rmb, err := legacy.FormatCLRDecimalFixed2ZhCN(decimal)
	if err != nil {
		return frontend.AdminUserModifyFields{}, err
	}
	f.RMB = rmb.String()
	for _, date := range []*string{&f.RegisteredAt, &f.LastLoginAt} {
		if *date == "" {
			continue
		}
		parsed, err := time.ParseInLocation("2006-01-02 15:04:05.999999", *date, legacy.Shanghai())
		if err != nil {
			return frontend.AdminUserModifyFields{}, err
		}
		*date = parsed.Format("2006/1/2")
	}
	if len(card) != 0 {
		f.Company, f.RealName, f.Occupation, f.Telephone = card["ltd"], card["realname"], card["zhiye"], card["tel"]
		f.Mobile, f.Email, f.Website, f.Address, f.PostalCode = card["mobile"], card["email"], card["website"], card["address"], card["post"]
		f.BusinessScope, f.IdentityNumber, f.Bank, f.BankAccount = card["sale"], card["nameID"], card["bank"], card["cardnum"]
	}
	return f, nil
}

func nativeAdminUserModifyRedirect(path string) frontend.AdminUserModifyResult {
	return frontend.AdminUserModifyResult{Status: http.StatusSeeOther, RedirectURL: path}
}

func nativeAdminUserModifyEcho(fields *frontend.AdminUserModifyFields, form legacy.Values) {
	for name, destination := range map[string]*string{"tb_nickname": &fields.Nickname, "tb_changDate": &fields.ChangeDate, "tb_expr": &fields.Experience, "tb_mybankmoney": &fields.BankMoney, "tb_moneyname": &fields.Medals,
		"tb_age": &fields.Age, "tb_shenggao": &fields.Height, "tb_tizhong": &fields.Weight, "tb_xingzuo": &fields.Constellation, "tb_aihao": &fields.Hobby, "tb_qq": &fields.QQ, "tb_city": &fields.City,
		"tb_remark": &fields.Remark, "tb_MailServerUserName": &fields.PhoneModel, "tb_ltd": &fields.Company, "tb_realname": &fields.RealName, "tb_zhiye": &fields.Occupation,
		"tb_tel": &fields.Telephone, "tb_mobile": &fields.Mobile, "tb_email": &fields.Email, "tb_website": &fields.Website, "tb_address": &fields.Address, "tb_postcode": &fields.PostalCode,
		"tb_sale": &fields.BusinessScope, "tb_id": &fields.IdentityNumber, "tb_bank": &fields.Bank, "tb_account": &fields.BankAccount, "tb_logintimes": &fields.LoginSeconds} {
		if value := form.Get(name); value != nil {
			*destination = value.String()
		}
	}
	// Read-only fields/passwords and unadmitted select values are never echoed.
	for _, pair := range []struct {
		name    string
		target  *string
		allowed []string
	}{{"ddl_right", &fields.Role, []string{"00", "01", "02", "03", "04"}}, {"ddl_sex", &fields.Sex, []string{"0", "1"}}, {"ddl_LockUser", &fields.LockState, []string{"0", "1"}}, {"ddl_fenfuo", &fields.MaritalStatus, []string{"\u5df2\u5a5a", "\u672a\u5a5a", " "}}} {
		if value := form.Get(pair.name); value != nil {
			for _, accepted := range pair.allowed {
				if value.String() == accepted {
					*pair.target = accepted
				}
			}
		}
	}
}

func nativeAdminUserModifyTakeFlash(page *adminPageContext) (string, error) {
	if page == nil || page.session == nil {
		return "", repository.ErrNativeAdminUserModify
	}
	message, _ := page.session.GetString(nativeAdminUserModifyFlash)
	if message != "" && !page.session.SetString(nativeAdminUserModifyFlash, "") {
		return "", repository.ErrNativeAdminUserModify
	}
	return message, nil
}

func nativeAdminUserModifySaveControls(form legacy.Values) error {
	for _, name := range []string{"tb_nickname", "tb_mybankmoney", "tb_age", "tb_logintimes", "tb_shenggao", "tb_tizhong", "ddl_right", "ddl_subtype", "ddl_sex", "ddl_LockUser", "ddl_fenfuo"} {
		if form.Get(name) == nil {
			return repository.ErrNativeAdminUserModify
		}
	}
	return nil
}

func nativeAdminUserModifyValidateOriginal(form legacy.Values) (legacy.Values, string) {
	copy := make(legacy.Values, len(form))
	for i, field := range form {
		copy[i] = legacy.Parameter{Name: append(legacy.Text(nil), field.Name...), Value: append(legacy.Text(nil), field.Value...)}
	}
	if len(form.Get("tb_nickname").Trim()) == 0 {
		return copy, "\u8bf7\u8f93\u5165\u6635\u79f0\uff01"
	}
	password := form.Get("tb_password").Trim()
	if len(password) != 0 && password.String() != form.Get("tb_repw").Trim().String() {
		return copy, "\u4e24\u6b21\u5bc6\u7801\u4e0d\u4e00\u81f4,\u8bf7\u91cd\u8f93\uff01"
	}
	if _, err := strconv.ParseInt(form.Get("tb_mybankmoney").Trim().String(), 10, 32); err != nil {
		return copy, "\u94f6\u884c\u5b58\u6b3e\u8981\u6c42\u8f93\u5165\u6570\u503c\uff01"
	}
	replace := func(name, fallback string) {
		for i := range copy {
			if strings.EqualFold(copy[i].Name.String(), name) {
				copy[i].Value = legacy.TextFromString(fallback)
			}
		}
	}
	if _, err := strconv.ParseInt(form.Get("tb_age").Trim().String(), 10, 32); err != nil {
		replace("tb_age", "20")
	}
	if _, err := strconv.ParseInt(form.Get("tb_logintimes").Trim().String(), 10, 32); err != nil {
		return copy, "\u7ecf\u9a8c\u503c\u8981\u6c42\u8f93\u5165\u6570\u503c\uff01"
	}
	if _, err := strconv.ParseInt(form.Get("tb_shenggao").Trim().String(), 10, 32); err != nil {
		replace("tb_shenggao", "180")
	}
	if _, err := strconv.ParseInt(form.Get("tb_tizhong").Trim().String(), 10, 32); err != nil {
		replace("tb_tizhong", "120")
	}
	return copy, ""
}

func (s *NativeAdminUserModifyService) LoadAdminUserModifyPage(ctx context.Context, request *http.Request) (frontend.AdminUserModifyResult, error) {
	var result frontend.AdminUserModifyResult
	if s == nil || s.reads == nil || s.store == nil || ctx == nil || request == nil || (request.Method != http.MethodGet && request.Method != http.MethodPost) {
		return result, repository.ErrNativeAdminUserModify
	}
	started := s.reads.dependencies.Now()
	page, err := openNativeAdminPage(s.reads.dependencies.Sessions, request)
	if err != nil {
		return result, err
	}
	defer page.session.LockRequest()()
	actor, owner, site, ok, err := s.reads.fresh(ctx, page)
	if err != nil {
		return result, err
	}
	if !ok {
		return nativeAdminUserModifyRedirect("/admin/login.html"), nil
	}
	if actor.ManagerLevel != "00" && actor.ManagerLevel != "01" {
		return nativeAdminUserModifyRedirect("/admin/sessiontimeout.html?type=01"), nil
	}
	if err := nativeAdminUserModifyInput(page.values, request.Method == http.MethodPost); err != nil {
		return result, err
	}
	query := page.values.Query
	if request.Method == http.MethodPost {
		query = page.values.Form
	}
	if siteText := query.Get("siteid").String(); siteText != "" && siteText != strconv.FormatInt(site, 10) {
		return result, repository.ErrNativeAdminUserModifyDenied
	}
	if request.Method == http.MethodPost {
		token, _ := page.session.GetString(nativeAdminUserModifyCSRF)
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(page.values.Form.Get("csrf").String())) != 1 {
			return result, repository.ErrNativeAdminUserModifyDenied
		}
		if page.values.Form.Get("bt_return") != nil {
			return nativeAdminUserModifyRedirect("/admin/usermanage.html"), nil
		}
	}
	id := actor.UserID
	if text := query.Get("userid").String(); text != "" {
		id, err = legacy.ParseInt64(text)
		if err != nil || id <= 0 {
			return result, repository.ErrNativeAdminUserModify
		}
	}
	mode := query.Get("update").String()
	if mode != "" && mode != "myinfo" || mode == "myinfo" && id != actor.UserID {
		return result, repository.ErrNativeAdminUserModifyDenied
	}
	class := query.Get("classid").String()
	if class == "" {
		class = "0"
	}
	if number, err := legacy.ParseInt64(class); err != nil || number < 0 {
		return result, repository.ErrNativeAdminUserModify
	}
	snapshot, err := s.store.Read(ctx, id, site, actor.ManagerLevel == "00")
	if err != nil {
		return result, err
	}
	user, err := snapshot.User()
	if err != nil {
		return result, err
	}
	if code := adminUserRightCode(actor.ManagerLevel, site, actor.UserID, &user, ""); code != "" {
		return nativeAdminUserModifyRedirect("/admin/sessiontimeout.html?type=" + code), nil
	}
	rename, identitiesURL, ready := s.auxiliary.NativeAdminUserModifyAuxiliaryURLs(site, actor.UserID)
	if !ready || !nativeAdminUserModifyURL(rename, site, "/admin/modifyusername00.html") || !nativeAdminUserModifyURL(identitiesURL, site, "/bbs/smalltypelist.html") {
		return result, repository.ErrNativeAdminUserModify
	}
	types, err := s.reads.dependencies.Users.AdminUserIdentities(ctx, site)
	if err != nil {
		return result, err
	}
	message := ""
	status := http.StatusOK
	if request.Method == http.MethodPost {
		if err := nativeAdminUserModifySaveControls(page.values.Form); err != nil {
			return result, err
		}
		validated, validationNotice := nativeAdminUserModifyValidateOriginal(page.values.Form)
		page.values.Form = validated
		patterns, err := s.reads.dependencies.Settings.GetAppString(legacy.TextFromString("KL_In"))
		if err != nil {
			return result, err
		}
		var changes map[string]any
		notice := validationNotice
		if notice == "" {
			changes, notice, err = adminUserProfileChanges(page.values, &user, legacy.InputFilter{KLIn: patterns.String()})
			if err != nil {
				return result, err
			}
		}
		message = notice
		if identity, exists := changes["SessionTimeout"]; exists {
			admitted := identity == int64(0)
			for _, item := range types {
				admitted = admitted || item.ID == identity.(int64)
			}
			if !admitted {
				return result, repository.ErrNativeAdminUserModifyDenied
			}
		}
		if marriage := page.values.Form.Get("ddl_fenfuo"); marriage != nil && marriage.String() != "\u5df2\u5a5a" && marriage.String() != "\u672a\u5a5a" && marriage.String() != " " {
			return result, repository.ErrNativeAdminUserModifyDenied
		}
		proposed := user.Values["managerlvl"]
		if value, exists := changes["managerlvl"]; exists {
			proposed = value.(string)
		}
		if code := adminUserRightCode(actor.ManagerLevel, site, actor.UserID, &user, proposed); code != "" {
			return nativeAdminUserModifyRedirect("/admin/sessiontimeout.html?type=" + code), nil
		}
		if message == "" {
			expiry, expiryNotice, err := adminUserExpiryChange(page.values.Form.Get("tb_changDate"), &user)
			if errors.Is(err, ErrCompatibilityPending) {
				expiry = nil
				expiryNotice = "\u6709\u6548\u671f\u65e5\u671f\u683c\u5f0f\u672a\u53d7\u652f\u6301\uff1b\u672a\u4fee\u6539\u6709\u6548\u671f\uff0c\u5176\u4ed6\u8d44\u6599\u7ee7\u7eed\u4fdd\u5b58\u3002"
			} else if err != nil {
				return result, err
			}
			card := snapshot.Card()
			for _, pair := range []struct{ form, column string }{{"tb_ltd", "ltd"}, {"tb_realname", "realname"}, {"tb_id", "nameID"}, {"tb_zhiye", "zhiye"}, {"tb_tel", "tel"}, {"tb_mobile", "mobile"}, {"tb_email", "email"}, {"tb_website", "website"}, {"tb_address", "address"}, {"tb_postcode", "post"}, {"tb_sale", "sale"}, {"tb_bank", "bank"}, {"tb_account", "cardnum"}} {
				if value := page.values.Form.Get(pair.form); value != nil {
					card[pair.column] = value.String()
				}
			}
			proof, _ := page.session.GetString(nativeAdminLoginProofKey)
			reservation := page.values.Form.Get("csrf").String()
			if proof == "" || !page.session.SetString(nativeAdminUserModifyCSRF, "") || !page.session.SetString(nativeAdminUserModifyReservation, reservation) {
				return result, repository.ErrNativeAdminUserModifyDenied
			}
			defer page.session.SetString(nativeAdminUserModifyReservation, "")
			admission := repository.NativeAdminUserModifyAdmission{ScopeSiteID: site, ActorSiteID: actor.SiteID, ActorID: actor.UserID, OwnerID: owner.UserID, TargetID: user.UserID, TargetSiteID: user.SiteID,
				ActorRole: actor.ManagerLevel, ActorPassword: actor.Password, OwnerPassword: owner.Password}
			authorize := func(checkCtx context.Context, target repository.AdminManagedUser, want string) (repository.NativeAdminUserModifyAdmission, error) {
				liveProof, _ := page.session.GetString(nativeAdminLoginProofKey)
				liveReservation, _ := page.session.GetString(nativeAdminUserModifyReservation)
				if checkCtx == nil || checkCtx.Err() != nil || proof != liveProof || reservation != liveReservation || target.UserID != user.UserID || target.SiteID != user.SiteID || adminUserRightCode(actor.ManagerLevel, site, actor.UserID, &target, want) != "" {
					return repository.NativeAdminUserModifyAdmission{}, repository.ErrNativeAdminUserModifyDenied
				}
				return admission, nil
			}
			receipt, writeErr := s.store.Save(ctx, snapshot, changes, card, expiry, s.reads.dependencies.Now(), authorize)
			invalidates := changes["password"] != nil
			if value, exists := changes["managerlvl"]; exists && value != user.Values["managerlvl"] {
				invalidates = true
			}
			if value, exists := changes["LockUser"]; exists && strconv.FormatInt(value.(int64), 10) != user.Values["LockUser"] {
				invalidates = true
			}
			if id == actor.UserID && receipt.ProfileAttempted && invalidates {
				defer nativeAdminClearLoginProof(page.session)
			}
			if writeErr == nil && receipt.Complete {
				if !page.session.SetString(nativeAdminUserModifyFlash, "\u4fdd\u5b58\u6210\u529f! "+expiryNotice) {
					return result, repository.ErrNativeAdminUserModify
				}
				path := "/admin/usermanage.html"
				if mode == "myinfo" {
					path = frontend.AdminUserModifyPath + "?siteid=" + strconv.FormatInt(site, 10) + "&userid=" + strconv.FormatInt(id, 10) + "&update=myinfo"
				}
				return nativeAdminUserModifyRedirect(path), nil
			}
			// A possibly attempted write is never automatically replayed. Only a
			// new complete read may feed the editor after a partial outcome.
			snapshot, err = s.store.Read(ctx, id, site, actor.ManagerLevel == "00")
			if err != nil {
				return result, errors.Join(writeErr, err)
			}
			user, err = snapshot.User()
			if err != nil {
				return result, err
			}
			message = "\u4fdd\u5b58\u672a\u5168\u90e8\u786e\u8ba4\uff0c\u5df2\u505c\u6b62\u3002\u53ef\u80fd\u5df2\u6709\u90e8\u5206\u5199\u5165\uff1b\u5df2\u663e\u793a\u5b9e\u9645\u56de\u8bfb\uff0c\u8bf7\u6838\u5bf9\uff0c\u4e0d\u8981\u91cd\u590d\u63d0\u4ea4\u3002"
			status = http.StatusConflict
		}
		if notice != "" {
			status = http.StatusUnprocessableEntity
		}
	}
	expiry, err := s.reads.userAccessExpiry.project(ctx, request, page, []repository.AdminManagedUser{user}, site, actor.UserID, actor.ManagerLevel)
	if err != nil {
		return result, err
	}
	options := []frontend.AdminUserEditorOption{}
	for _, identity := range types {
		options = append(options, frontend.AdminUserEditorOption{Value: strconv.FormatInt(identity.ID, 10), Label: strconv.FormatInt(identity.ID, 10) + "_" + identity.Name})
	}
	options = append(options, frontend.AdminUserEditorOption{Value: "0", Label: "0_\u666e\u901a\u4f1a\u5458"})
	token, err := nativeAdminReadCSRF(page, nativeAdminUserModifyCSRF)
	if err != nil {
		return result, err
	}
	if request.Method == http.MethodGet {
		flash, err := nativeAdminUserModifyTakeFlash(page)
		if err != nil {
			return result, err
		}
		if flash != "" {
			message = flash
		}
	}
	fields, err := nativeAdminUserModifyFields(user, snapshot.Card(), expiry.Texts[user.UserID])
	if err != nil {
		return result, err
	}
	selected := false
	for _, option := range options {
		selected = selected || option.Value == fields.Identity
	}
	if !selected {
		fields.Identity = options[0].Value
	}
	if status == http.StatusUnprocessableEntity {
		nativeAdminUserModifyEcho(&fields, page.values.Form)
	}
	result = frontend.AdminUserModifyResult{Status: status, View: frontend.AdminUserModifyView{SiteID: strconv.FormatInt(site, 10), ClassID: class, CSRF: token, UpdateMode: mode, Fields: fields,
		Identities: options, RenameURL: rename, IdentityManagementURL: identitiesURL, Message: message, ShowAlert: message != "", ExecutionMilliseconds: strconv.FormatFloat(float64(s.reads.dependencies.Now().Sub(started))/float64(time.Millisecond), 'f', 3, 64)}}
	return result, nil
}

var _ frontend.AdminUserModifyPageService = (*NativeAdminUserModifyService)(nil)
