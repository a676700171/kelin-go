package repository

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeBookViewAddStorage = errors.New("native Book_View_add storage is unproven or changed")

type NativeBookViewAddSchema struct{ UserDDL, ClassDDL string }

// There is deliberately no generic DDL allowlist expansion for attachment.
// The current shared guard does not admit wap2_attachment. Upload posts remain
// pending until its full 14-column original mapping has a dedicated witness.
type NativeBookViewAddRepository struct {
	Pool   NativeAdminDirectPool
	Schema NativeBookViewAddSchema
}

type NativeBookViewAddActorExtras struct {
	SiteID, UserID, Count int64
	ActionTime            time.Time
	ActionState           string
	RawCount              sql.NullInt64
	RawNickname           string
}

type NativeBookViewAddProfile struct {
	User   *auth.UserInfo
	Extras NativeBookViewAddActorExtras
}

type NativeBookViewAddAttachment struct {
	Title, Ext, Size, File, Content string
}

type NativeBookViewAddWrite struct {
	Policy         auth.NativeBookViewAddPolicy
	Extras         NativeBookViewAddActorExtras
	Prepared       auth.NativeBookViewAddPrepared
	Content, Image string
	Attachments    []NativeBookViewAddAttachment
	IP             string
}

type NativeBookViewAddWriteProgress struct {
	Attempted                               bool
	PostID                                  int64
	MainConfirmed, RewardConfirmed          bool
	AttachmentsConfirmed, BankLogsConfirmed int
}

func (r NativeBookViewAddRepository) witness(ctx context.Context, conn *sql.Conn, table string) error {
	var ddl string
	switch table {
	case "user":
		ddl = r.Schema.UserDDL
	case "class":
		ddl = r.Schema.ClassDDL
	default:
		return ErrNativeBookViewAddStorage
	}
	if ddl == "" {
		return ErrNativeBookViewAddStorage
	}
	columns := nativeBookViewAddSchemaColumns(table, ddl)
	needed := []string{"userid", "siteid", "money", "expR", "bbsCount", "actionTime", "actionState", "LockUser", "managerlvl", "password", "nickname", "SidTimeOut", "SessionTimeout"}
	if table == "class" {
		needed = []string{"classid", "userid", "smallimg", "topicID", "bbsFace", "bbsType", "adminusername"}
	}
	for _, name := range needed {
		if !slices.Contains(columns, name) {
			return ErrNativeBookViewAddStorage
		}
	}
	return guardWAPWriteTableMetadata(ctx, conn, table, func(actual string) bool {
		return nativeBookViewAddDDLMatches(table, ddl, actual)
	}, r.Pool.Binding.Schema)
}

// Exact latest getUserInfo projection and decoder, including its nullable
// counter/date defaults and different nickname getter, on one selected lease.
// The original older NativeMemberPages profile lacks these properties.
func (r NativeBookViewAddRepository) ReadBookViewAddProfile(ctx context.Context, user, site int64, at time.Time) (out NativeBookViewAddProfile, err error) {
	if user <= 0 || site <= 0 || at.IsZero() {
		return out, ErrNativeBookViewAddStorage
	}
	conn, held, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return out, err
	}
	defer cancel()
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := r.witness(held, conn, "user"); err != nil {
		return out, err
	}
	if err := guardWAPWriteTableMetadata(held, conn, "wap2_smalltype", smallTypeListDDLProven, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	fcount := visitCommandDDLProven(userVisitWritePlan{table: "fcount"})
	if fcount == nil {
		return out, ErrNativeBookViewAddStorage
	}
	if err := guardWAPWriteTableMetadata(held, conn, "fcount", fcount, r.Pool.Binding.Schema); err != nil {
		return out, err
	}
	var cells [48]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	names := strings.Split("userid,HangBiaoShi,siteid,username,nickname,password,managerlvl,sex,age,shenggao,tizhong,xingzuo,aihao,fenfuo,zhiye,city,mobile,email,money,moneyname,moneyregular,RegTime,LastLoginIP,LastLoginTime,LoginTimes,LockUser,headimg,remark,MaxPerPage_Content,SessionTimeout,MailServerUserName,isCheck,endTime,SidTimeOut,myBankMoney,myBankTime,chuiNiu,expR,RMB,ZoneCount,dtimes,isonline,idname,bbsCount,bbsReCount,actionTime,actionState,TJCount", ",")
	if err := nativeBankOneRow(held, conn, referenceUserInfoByID, names, dest, siteLookupDay(at), site, user); err != nil {
		return out, err
	}
	model, err := decodeReferenceUserInfo(cells, user, site)
	if err != nil {
		return out, err
	}
	out.User = userInfoProjection(model.WAPUserModel)
	out.User.BBSCount, out.User.ActionTime, out.User.ActionState = model.BBSCount, model.ActionTime, model.ActionState.String()
	out.User.BBSReCount, out.User.TJCount = model.BBSReplyCount, model.TJCount
	out.User.LatestProfileFieldsRead = true
	out.Extras = NativeBookViewAddActorExtras{SiteID: site, UserID: user, Count: model.BBSCount, ActionTime: model.ActionTime, ActionState: model.ActionState.String(), RawNickname: cells[4].String}
	if cells[43].Valid && cells[43].String != "" {
		n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(cells[43].String))
		if err != nil {
			return NativeBookViewAddProfile{}, err
		}
		out.Extras.RawCount = sql.NullInt64{Int64: n, Valid: true}
	}
	return out, nil
}

func nativeBookViewAddRawCount(extras NativeBookViewAddActorExtras) any {
	if extras.RawCount.Valid {
		return extras.RawCount.Int64
	}
	return nil
}

func (r NativeBookViewAddRepository) ListBookViewAddClasses(ctx context.Context, site int64) (out []*auth.ClassInfo, err error) {
	if site <= 0 {
		return nil, ErrNativeBookViewAddStorage
	}
	conn, held, cancel, err := r.Pool.OpenRead(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	defer func() { err = errors.Join(err, conn.Close()) }()
	if err := r.witness(held, conn, "class"); err != nil {
		return nil, err
	}
	// typePath is a systype join, not a made-up class column. Existing Users
	// supplies each complete class projection using its real GetClassInfo.
	rows, err := conn.QueryContext(held, "SELECT b.`classid`,b.`classname` FROM `systype` AS a JOIN `class` AS b ON a.`typeid`=b.`typeid` WHERE b.`userid`=? AND BINARY a.`typepath`=BINARY 'bbs/index.aspx'", site)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	names, err := rows.Columns()
	if err != nil || !slices.Equal(names, []string{"classid", "classname"}) {
		return nil, errors.Join(ErrNativeBookViewAddStorage, err)
	}
	seen := map[int64]bool{}
	for rows.Next() {
		var id sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if !id.Valid || id.Int64 <= 0 || seen[id.Int64] || !name.Valid || !utf8.ValidString(name.String) {
			return nil, ErrNativeBookViewAddStorage
		}
		seen[id.Int64] = true
		out = append(out, &auth.ClassInfo{ClassID: id.Int64, UserID: site, Name: name.String, TypePath: "bbs/index.aspx"})
	}
	return out, rows.Err()
}

var nativeBookViewAddInsertColumns = strings.Split("userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,book_good,book_top,sysid,reDate,reShow,suport,oppose,topic,islock,isCheck,isVote,whylock,sendMoney,hasMoney,isdown,smalltype,HangBiaoShi,viewType,viewMoney,freeMoney,freeleftMoney,freeRule,book_img,MarkSixBetID,MarkSixWin", ",")

func nativeBookViewAddWriteValid(w NativeBookViewAddWrite) error {
	if w.Policy.Site == nil || w.Policy.Class == nil || w.Policy.User == nil || w.Policy.User.UserID <= 0 || w.Policy.Site.UserID != w.Policy.User.SiteID || w.Policy.Class.UserID != w.Policy.Site.UserID || w.Policy.Class.ClassID <= 0 ||
		w.Extras.SiteID != w.Policy.Site.UserID || w.Extras.UserID != w.Policy.User.UserID || w.Extras.Count == math.MaxInt64 || w.Prepared.Code != "" || w.Prepared.StoredTitle == "" || w.Prepared.ViewType < 0 || w.Prepared.ViewType > 7 || len(w.Attachments) != 0 {
		return ErrNativeBookViewAddStorage
	}
	if w.Extras.RawCount.Valid && w.Extras.RawCount.Int64 != w.Extras.Count || !w.Extras.RawCount.Valid && w.Extras.Count != 0 {
		return ErrNativeBookViewAddStorage
	}
	for _, value := range []string{w.Prepared.StoredTitle, w.Content, w.Image, w.Policy.User.Nickname, w.IP} {
		if !utf8.ValidString(value) {
			return ErrNativeBookViewAddStorage
		}
	}
	if len(legacy.TextFromString(w.Prepared.StoredTitle)) > 200 || len(legacy.TextFromString(w.Policy.User.Nickname)) > 50 || len(legacy.TextFromString(w.IP)) > 30 {
		return ErrNativeBookViewAddStorage
	}
	return nil
}

func nativeBookViewAddInsertPlan(w NativeBookViewAddWrite) (query string, args []any, err error) {
	if err := nativeBookViewAddWriteValid(w); err != nil {
		return "", nil, err
	}
	u, c := w.Policy.User, w.Policy.Class
	clock := visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)")
	args = []any{w.Policy.Site.UserID, c.ClassID, w.Prepared.StoredTitle, u.Nickname, strconv.FormatInt(u.UserID, 10), w.Content, int64(0), int64(0), int64(0), int64(0), int64(0), w.Prepared.Reshow, int64(0), int64(0), int64(0), int64(0), w.Policy.Site.IsCheck, int64(0), nil, w.Prepared.SendMoney, int64(0), int64(0), int64(0), int64(0), w.Prepared.ViewType, w.Prepared.ViewMoney, int64(0), int64(0), nil, w.Image, int64(0), int64(0)}
	values := make([]string, 34)
	for i := range values {
		values[i] = "?"
	}
	values[8], values[12] = clock, clock
	quoted := make([]string, len(nativeBookViewAddInsertColumns))
	for i, name := range nativeBookViewAddInsertColumns {
		quoted[i] = "`" + name + "`"
	}
	query = "INSERT INTO `wap_bbs` (" + strings.Join(quoted, ",") + ") SELECT " + strings.Join(values, ",") + " FROM `user` AS a LEFT JOIN `wap2_smalltype` AS s ON a.`SessionTimeout`=s.`id` JOIN `class` AS c ON c.`classid`=? AND c.`userid`=? WHERE a.`siteid`=? AND a.`userid`=? AND (a.`LockUser`<>1 OR a.`LockUser` IS NULL)"
	args = append(args, c.ClassID, w.Policy.Site.UserID, w.Policy.Site.UserID, u.UserID)
	// Server-side scope and authority/config CAS on the actual INSERT lease.
	for _, item := range []struct {
		column string
		value  any
	}{
		{"a.`managerlvl`", u.ManagerLevel}, {"a.`password`", u.Password}, {"a.`SidTimeOut`", u.SIDTimeOut}, {"a.`nickname`", w.Extras.RawNickname}, {"IFNULL(s.`subclassName`,'')", u.IDName}, {"a.`SessionTimeout`", u.SessionTimeout}, {"a.`money`", u.Money}, {"a.`expR`", u.Expr}, {"a.`bbsCount`", nativeBookViewAddRawCount(w.Extras)},
		{"c.`smallimg`", c.SmallImg}, {"c.`topicID`", c.TopicID}, {"c.`bbsFace`", c.BBSFace}, {"c.`bbsType`", c.BBSType}, {"c.`adminusername`", c.Admin},
	} {
		query += " AND BINARY " + item.column + " <=> BINARY ?"
		args = append(args, item.value)
	}
	return query, args, nil
}

// A lease carries a monotonic command phase. An uncertain DML is consumed and
// is never retried; no transaction, rollback, compensation or shared pool swap.
type NativeBookViewAddOperation struct {
	repository NativeBookViewAddRepository
	conn       *sql.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	write      NativeBookViewAddWrite
	phase      int
	progress   NativeBookViewAddWriteProgress
}

func (r NativeBookViewAddRepository) OpenBookViewAddWrite(ctx context.Context, w NativeBookViewAddWrite) (*NativeBookViewAddOperation, error) {
	if w.Policy.Site != nil {
		copy := *w.Policy.Site
		w.Policy.Site = &copy
	}
	if w.Policy.Class != nil {
		copy := *w.Policy.Class
		w.Policy.Class = &copy
	}
	if w.Policy.User != nil {
		copy := *w.Policy.User
		w.Policy.User = &copy
	}
	if err := nativeBookViewAddWriteValid(w); err != nil {
		return nil, err
	}
	conn, held, cancel, err := r.Pool.OpenCommand(ctx)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*NativeBookViewAddOperation, error) {
		cancel()
		return nil, errors.Join(err, conn.Close())
	}
	if err := r.witness(held, conn, "user"); err != nil {
		return fail(err)
	}
	if err := r.witness(held, conn, "class"); err != nil {
		return fail(err)
	}
	if err := guardWAPWriteTableMetadata(held, conn, "wap2_smalltype", smallTypeListDDLProven, r.Pool.Binding.Schema); err != nil {
		return fail(err)
	}
	if err := guardWAPWriteTableMetadata(held, conn, "wap_bbs", nativeAdminForumReviewBBSProven, r.Pool.Binding.Schema); err != nil {
		return fail(err)
	}
	if err := checkMyBankCandidatePrivilege(held, conn, "wap_bbs", "INSERT"); err != nil {
		return fail(err)
	}
	if err := checkMyBankCandidatePrivilege(held, conn, "user", "UPDATE"); err != nil {
		return fail(err)
	}
	// Both original branches unconditionally save the forum-post bank log,
	// including zero/negative rewards. Missing banklog blocks before INSERT.
	if err := guardWAPWriteTableMetadata(held, conn, "wap_banklog", nativeBankLogDDLProven, r.Pool.Binding.Schema); err != nil {
		return fail(err)
	}
	if err := checkMyBankCandidatePrivilege(held, conn, "wap_banklog", "INSERT"); err != nil {
		return fail(err)
	}
	return &NativeBookViewAddOperation{repository: r, conn: conn, ctx: held, cancel: cancel, write: w}, nil
}

func (o *NativeBookViewAddOperation) take(ctx context.Context, phase int) error {
	if o == nil || o.conn == nil || ctx == nil || o.phase != phase {
		return ErrNativeBookViewAddStorage
	}
	o.phase = -1
	if err := ctx.Err(); err != nil {
		return err
	}
	return guardNativeAdminDirectBinding(o.ctx, o.conn, o.repository.Pool.Binding)
}

func (o *NativeBookViewAddOperation) Close() error {
	if o == nil || o.conn == nil {
		return ErrNativeBookViewAddStorage
	}
	conn := o.conn
	o.conn = nil
	defer o.cancel()
	return conn.Close()
}

func (o *NativeBookViewAddOperation) Progress() NativeBookViewAddWriteProgress {
	if o == nil {
		return NativeBookViewAddWriteProgress{}
	}
	return o.progress
}

func (o *NativeBookViewAddOperation) SetContentBeforeMain(content string) error {
	if o == nil || o.conn == nil || o.phase != 0 || !utf8.ValidString(content) {
		return ErrNativeBookViewAddStorage
	}
	o.write.Content = content
	return nil
}

func (o *NativeBookViewAddOperation) InsertMain(ctx context.Context) (int64, error) {
	if err := o.take(ctx, 0); err != nil {
		return 0, err
	}
	query, args, err := nativeBookViewAddInsertPlan(o.write)
	if err != nil {
		return 0, err
	}
	var packet int64
	if err := o.conn.QueryRowContext(o.ctx, "SELECT @@max_allowed_packet").Scan(&packet); err != nil {
		return 0, err
	}
	needed := int64(len(query) + 8192)
	for _, arg := range args {
		if value, ok := arg.(string); ok {
			if len(value) > math.MaxInt32 {
				return 0, ErrNativeBookViewAddStorage
			}
			needed += int64(len(value))*2 + 64
		}
	}
	if packet <= needed {
		return 0, ErrNativeBookViewAddStorage
	}
	o.progress.Attempted = true
	result, err := o.conn.ExecContext(o.ctx, query, args...)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return 0, errors.Join(ErrNativeBookViewAddStorage, err)
	}
	var id int64
	if err := o.conn.QueryRowContext(o.ctx, "SELECT LAST_INSERT_ID()").Scan(&id); err != nil || id <= 0 {
		return 0, errors.Join(ErrNativeBookViewAddStorage, err)
	}
	o.progress.PostID = id
	var site, class int64
	var title, content, image string
	var check int64
	if err := o.conn.QueryRowContext(o.ctx, "SELECT `userid`,`book_classid`,`book_title`,`book_content`,`book_img`,`isCheck` FROM `wap_bbs` WHERE `id`=?", id).Scan(&site, &class, &title, &content, &image, &check); err != nil {
		return id, err
	}
	w := o.write
	if site != w.Policy.Site.UserID || class != w.Policy.Class.ClassID || title != w.Prepared.StoredTitle || content != w.Content || image != w.Image || check != w.Policy.Site.IsCheck {
		return id, ErrNativeBookViewAddStorage
	}
	o.progress.PostID, o.progress.MainConfirmed, o.phase = id, true, 1
	return id, nil
}

func (o *NativeBookViewAddOperation) UpdateReward(ctx context.Context) error {
	if err := o.take(ctx, 1); err != nil {
		return err
	}
	w := o.write
	u := w.Policy.User
	// Source assigns bbscount from the original snapshot; it is not +=1.
	result, err := o.conn.ExecContext(o.ctx, "UPDATE `user` SET `money`=`money`+?,`expR`=`expR`+?,`bbsCount`=? WHERE `siteid`=? AND `userid`=? AND `money`=? AND `expR`=? AND `bbsCount` <=> ?", w.Prepared.MoneyDelta, w.Prepared.ExprDelta, w.Extras.Count+1, w.Policy.Site.UserID, u.UserID, u.Money, u.Expr, nativeBookViewAddRawCount(w.Extras))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return errors.Join(ErrNativeBookViewAddStorage, err)
	}
	var count, money, expr int64
	if err := o.conn.QueryRowContext(o.ctx, "SELECT `bbsCount`,`money`,`expR` FROM `user` WHERE `siteid`=? AND `userid`=?", w.Policy.Site.UserID, u.UserID).Scan(&count, &money, &expr); err != nil || count != w.Extras.Count+1 || money != u.Money+w.Prepared.MoneyDelta || expr != u.Expr+w.Prepared.ExprDelta {
		return errors.Join(ErrNativeBookViewAddStorage, err)
	}
	o.progress.RewardConfirmed, o.phase = true, 2
	return nil
}

func (o *NativeBookViewAddOperation) SaveBankLogs(ctx context.Context) error {
	if err := o.take(ctx, 2); err != nil {
		return err
	}
	w := o.write
	site, user := w.Policy.Site.UserID, w.Policy.User.UserID
	amount := w.Prepared.BaseMoney + w.Prepared.MoneyPercent
	logs := []struct{ action, money, remark string }{{"论坛发帖", strconv.FormatInt(amount, 10), "发新帖[" + strconv.FormatInt(o.progress.PostID, 10) + "]"}}
	if w.Prepared.SendMoney > 0 {
		logs = append(logs, struct{ action, money, remark string }{"发布赏帖", "-" + strconv.FormatInt(w.Prepared.SendMoney, 10), "发赏帖[" + strconv.FormatInt(o.progress.PostID, 10) + "]"})
	}
	for _, log := range logs {
		result, err := o.conn.ExecContext(o.ctx, nativeBankLogInsertSQL, site, user, log.action, log.money, user, w.Policy.User.Nickname, log.remark, w.IP, user, site)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil || n != 1 {
			return errors.Join(ErrNativeBookViewAddStorage, err)
		}
		var id int64
		if err := o.conn.QueryRowContext(o.ctx, "SELECT LAST_INSERT_ID()").Scan(&id); err != nil || id <= 0 {
			return errors.Join(ErrNativeBookViewAddStorage, err)
		}
		var gotSite, gotUser, operator int64
		var action, money, leftMoney, nickname, remark, ip string
		var at sql.NullString
		var marker sql.NullInt64
		if err := o.conn.QueryRowContext(o.ctx, "SELECT `siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,CAST(`addtime` AS CHAR),`HangBiaoShi` FROM `wap_banklog` WHERE `id`=?", id).Scan(&gotSite, &gotUser, &action, &money, &leftMoney, &operator, &nickname, &remark, &ip, &at, &marker); err != nil {
			return err
		}
		parsed, parseErr := time.ParseInLocation("2006-01-02 15:04:05.999999", at.String, legacy.Shanghai())
		if gotSite != site || gotUser != user || operator != user || action != log.action || money != log.money || leftMoney != strconv.FormatInt(w.Policy.User.Money+w.Prepared.MoneyDelta, 10) || nickname != w.Policy.User.Nickname || remark != log.remark || ip != w.IP || !at.Valid || parseErr != nil || parsed.Year() < 1753 || marker.Valid {
			return ErrNativeBookViewAddStorage
		}
		o.progress.BankLogsConfirmed++
	}
	o.phase = 3
	return nil
}
