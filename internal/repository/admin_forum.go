package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrAdminForumInput = errors.New("invalid forum management input")
var ErrAdminForumNotFound = errors.New("forum post is absent from current site")
var ErrAdminForumState = errors.New("forum post cannot accept this action in its current state")

type AdminForumClass struct {
	ID          int64
	Name, Admin string
}

type AdminForumPost struct {
	ID, SiteID, ClassID                                           int64
	Title, Author, AuthorID, ClassName, ClassAdmin, Date, WhyLock string
	Replies, Clicks                                               int64
	Top, Good, Check, Lock                                        int
}

type AdminForumFilter struct {
	Keyword, Status string
	StorageKeyword  *string
	ClassID         int64
	Page, PageSize  int
	Restricted      bool
	AllowedClasses  []int64
}

type AdminForumList struct {
	Posts                 []AdminForumPost
	Total                 int64
	Page, PageSize, Pages int
}

type AdminForumActor struct {
	SiteID, UserID int64
	Nickname, IP   string
	Now            time.Time
}

type AdminForumRepository struct {
	DB      *sql.DB
	Timeout time.Duration
}

func (b AdminForumRepository) context(ctx context.Context) (context.Context, context.CancelFunc, error) {
	if b.DB == nil {
		return ctx, func() {}, errors.New("forum database is unavailable")
	}
	timeout := b.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	next, cancel := context.WithTimeout(ctx, timeout)
	return next, cancel, nil
}

func (b AdminForumRepository) Classes(ctx context.Context, siteID int64) ([]AdminForumClass, error) {
	if siteID <= 0 {
		return nil, ErrAdminForumInput
	}
	ctx, cancel, err := b.context(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := b.DB.QueryContext(ctx, "SELECT c.`classid`,COALESCE(c.`classname`,''),COALESCE(c.`adminusername`,'') FROM `class` c INNER JOIN `systype` s ON c.`typeid`=s.`typeid` WHERE c.`userid`=? AND LOWER(s.`typepath`)='bbs/index.aspx' ORDER BY c.`classid`", siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var values []AdminForumClass
	for rows.Next() {
		var c AdminForumClass
		if err := rows.Scan(&c.ID, &c.Name, &c.Admin); err != nil {
			return nil, err
		}
		values = append(values, c)
	}
	return values, rows.Err()
}

func adminForumWhere(siteID int64, filter AdminForumFilter) (string, []any, error) {
	if siteID <= 0 || filter.ClassID < 0 || len(legacy.TextFromString(filter.Keyword)) > 200 {
		return "", nil, ErrAdminForumInput
	}
	where, args := "b.`userid`=?", []any{siteID}
	switch filter.Status {
	case "", "active":
		where += " AND COALESCE(b.`ischeck`,0)<>2"
	case "pending":
		where += " AND b.`ischeck`=1"
	case "published":
		where += " AND COALESCE(b.`ischeck`,0)=0"
	case "locked":
		where += " AND b.`islock`=1 AND COALESCE(b.`ischeck`,0)<>2"
	case "top":
		where += " AND b.`book_top`<>0 AND COALESCE(b.`ischeck`,0)<>2"
	case "good":
		where += " AND b.`book_good`<>0 AND COALESCE(b.`ischeck`,0)<>2"
	case "deleted":
		where += " AND b.`ischeck`=2"
	default:
		return "", nil, ErrAdminForumInput
	}
	if filter.ClassID > 0 {
		where += " AND b.`book_classid`=?"
		args = append(args, filter.ClassID)
	}
	keyword := filter.Keyword
	if filter.StorageKeyword != nil {
		keyword = *filter.StorageKeyword
	}
	if keyword != "" {
		where += " AND b.`book_title` LIKE ?"
		args = append(args, "%"+keyword+"%")
	}
	if filter.Restricted {
		if len(filter.AllowedClasses) == 0 {
			where += " AND 1=0"
		} else {
			placeholders := make([]string, len(filter.AllowedClasses))
			for i, id := range filter.AllowedClasses {
				if id <= 0 {
					return "", nil, ErrAdminForumInput
				}
				placeholders[i] = "?"
				args = append(args, id)
			}
			where += " AND b.`book_classid` IN (" + strings.Join(placeholders, ",") + ")"
		}
	}
	return where, args, nil
}

func ValidateAdminForumFilter(siteID int64, filter AdminForumFilter) error {
	_, _, err := adminForumWhere(siteID, filter)
	return err
}

const adminForumJoin = " FROM `wap_bbs` b LEFT JOIN `class` c ON c.`classid`=b.`book_classid` AND c.`userid`=b.`userid`"
const adminForumColumns = "b.`id`,b.`userid`,COALESCE(b.`book_classid`,0),COALESCE(b.`book_title`,''),COALESCE(b.`book_author`,''),COALESCE(b.`book_pub`,''),COALESCE(c.`classname`,''),COALESCE(c.`adminusername`,''),COALESCE(CAST(b.`book_date` AS CHAR),''),COALESCE(b.`whylock`,''),COALESCE(b.`book_re`,0),COALESCE(b.`book_click`,0),COALESCE(b.`book_top`,0),COALESCE(b.`book_good`,0),COALESCE(b.`ischeck`,0),COALESCE(b.`islock`,0)"

func adminForumScan(scan func(...any) error) (AdminForumPost, error) {
	var p AdminForumPost
	err := scan(&p.ID, &p.SiteID, &p.ClassID, &p.Title, &p.Author, &p.AuthorID, &p.ClassName, &p.ClassAdmin, &p.Date, &p.WhyLock, &p.Replies, &p.Clicks, &p.Top, &p.Good, &p.Check, &p.Lock)
	return p, err
}

func (b AdminForumRepository) List(ctx context.Context, siteID int64, filter AdminForumFilter) (AdminForumList, error) {
	var result AdminForumList
	where, args, err := adminForumWhere(siteID, filter)
	if err != nil {
		return result, err
	}
	ctx, cancel, err := b.context(ctx)
	if err != nil {
		return result, err
	}
	defer cancel()
	if err = b.DB.QueryRowContext(ctx, "SELECT COUNT(*)"+adminForumJoin+" WHERE "+where, args...).Scan(&result.Total); err != nil {
		return result, err
	}
	result.PageSize = filter.PageSize
	if result.PageSize <= 0 {
		result.PageSize = 20
	}
	if result.PageSize > 100 {
		result.PageSize = 100
	}
	result.Pages = int((result.Total + int64(result.PageSize) - 1) / int64(result.PageSize))
	if result.Pages < 1 {
		result.Pages = 1
	}
	result.Page = filter.Page
	if result.Page < 1 {
		result.Page = 1
	}
	if result.Page > result.Pages {
		result.Page = result.Pages
	}
	args = append(args, result.PageSize, (result.Page-1)*result.PageSize)
	rows, err := b.DB.QueryContext(ctx, "SELECT "+adminForumColumns+adminForumJoin+" WHERE "+where+" ORDER BY b.`id` DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		p, err := adminForumScan(rows.Scan)
		if err != nil {
			return result, err
		}
		result.Posts = append(result.Posts, p)
	}
	return result, rows.Err()
}

func (b AdminForumRepository) Post(ctx context.Context, siteID, id int64) (*AdminForumPost, error) {
	if siteID <= 0 || id <= 0 {
		return nil, ErrAdminForumInput
	}
	ctx, cancel, err := b.context(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	p, err := adminForumScan(b.DB.QueryRowContext(ctx, "SELECT "+adminForumColumns+adminForumJoin+" WHERE b.`userid`=? AND b.`id`=? LIMIT 1", siteID, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrAdminForumNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (b AdminForumRepository) SiteAudit(ctx context.Context, siteID int64) (bool, error) {
	if siteID <= 0 {
		return false, ErrAdminForumInput
	}
	ctx, cancel, err := b.context(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	var flag int
	err = b.DB.QueryRowContext(ctx, "SELECT COALESCE(`isCheck`,0) FROM `user` WHERE `userid`=? AND `siteid`=? LIMIT 1", siteID, siteID).Scan(&flag)
	return flag == 1, err
}

func (b AdminForumRepository) SetFlag(ctx context.Context, siteID, id, expectedClass int64, action string, value int) (bool, error) {
	columns := map[string]string{"top": "book_top", "good": "book_good", "check": "ischeck"}
	column, ok := columns[action]
	if !ok || siteID <= 0 || id <= 0 || expectedClass <= 0 || value < 0 || value > 1 {
		return false, ErrAdminForumInput
	}
	ctx, cancel, err := b.context(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	result, err := b.DB.ExecContext(ctx, "UPDATE `wap_bbs` SET `"+column+"`=? WHERE `userid`=? AND `id`=? AND `book_classid`=? AND COALESCE(`ischeck`,0)<>2 AND COALESCE(`"+column+"`,0)<>?", value, siteID, id, expectedClass, value)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return true, &AdminForumPartialError{Stage: "post row count", Err: err}
	}
	if n == 0 {
		return false, ErrAdminForumState
	}
	return true, nil
}

// The legacy lock/delete business executes independent writes, not a transaction.
// A later failure must not be reported as a rollback or a successful operation.
type AdminForumPartialError struct {
	Stage string
	Err   error
}

func (e *AdminForumPartialError) Error() string {
	return "forum action partially applied at " + e.Stage + ": " + e.Err.Error()
}
func (e *AdminForumPartialError) Unwrap() error { return e.Err }

func adminForumDate(now time.Time, short bool) (string, error) {
	d, err := legacy.CLRBusinessDateTime(now, 0)
	if err != nil {
		return "", err
	}
	var text legacy.Text
	if short {
		text, err = legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), d)
	} else {
		text, err = legacy.FormatCLRVisitGeneralDateZhCN(d)
	}
	return text.String(), err
}

const adminForumMessageSQL = "INSERT INTO `wap_message` (`siteid`,`userid`,`nickname`,`title`,`content`,`touserid`,`issystem`) VALUES (?,?,?,?,?,?,0)"
const adminForumLogSQL = "INSERT INTO `wap_log` (`siteid`,`oper_userid`,`oper_nickname`,`oper_type`,`log_info`,`oper_ip`) VALUES (?,?,?,0,?,?)"

func (b AdminForumRepository) SetLock(ctx context.Context, actor AdminForumActor, p AdminForumPost, value int, reason string) (bool, error) {
	if actor.SiteID <= 0 || actor.UserID <= 0 || p.SiteID != actor.SiteID || p.ID <= 0 || p.ClassID <= 0 || value < 0 || value > 1 {
		return false, ErrAdminForumInput
	}
	if p.Check == 2 {
		return false, ErrAdminForumState
	}
	if p.Lock == value {
		return false, nil
	}
	pub, err := strconv.ParseInt(p.AuthorID, 10, 64)
	if err != nil || pub <= 0 {
		return false, ErrAdminForumInput
	}
	short, err := adminForumDate(actor.Now, true)
	if err != nil {
		return false, err
	}
	general, err := adminForumDate(actor.Now, false)
	if err != nil {
		return false, err
	}
	reason = strings.ReplaceAll(reason, "|", "")
	operation, messageTitle, history := "取消锁定", "您的一个主题取消锁定!", fmt.Sprintf("{%s(ID%d)解锁帖子%s}<br/>", actor.Nickname, actor.UserID, short)
	if value == 1 {
		operation, messageTitle = "锁定", "您的一个主题被锁定"
		history = fmt.Sprintf("{%s(ID%d)锁定原因:%s%s}<br/>", actor.Nickname, actor.UserID, reason, short)
	}
	history += p.WhyLock
	ctx, cancel, err := b.context(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	result, err := b.DB.ExecContext(ctx, "UPDATE `wap_bbs` SET `islock`=?,`whylock`=? WHERE `userid`=? AND `id`=? AND `book_classid`=? AND COALESCE(`ischeck`,0)<>2 AND COALESCE(`islock`,0)<>?", value, history, actor.SiteID, p.ID, p.ClassID, value)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return true, &AdminForumPartialError{"post row count", err}
	}
	if n == 0 {
		return false, ErrAdminForumState
	}
	title := strings.NewReplacer("[", "［", "]", "］").Replace(p.Title)
	content := fmt.Sprintf("设置时间：%s[br]论坛主题:[url=/bbs/book_view.aspx?siteid=%d&amp;classid=%d&amp;id=%d&amp;sid=[sid]]%s[/url]", general, actor.SiteID, p.ClassID, p.ID, title)
	if _, err = b.DB.ExecContext(ctx, adminForumMessageSQL, actor.SiteID, actor.UserID, actor.Nickname, messageTitle, content, pub); err != nil {
		return true, &AdminForumPartialError{"notification", err}
	}
	log := fmt.Sprintf("用户ID:%d%s用户ID:%s发表的ID=%d主题:%s", actor.UserID, operation, p.AuthorID, p.ID, title)
	if value == 1 {
		log += "  原因:" + history
	}
	if _, err = b.DB.ExecContext(ctx, adminForumLogSQL, actor.SiteID, actor.UserID, actor.Nickname, log, actor.IP); err != nil {
		return true, &AdminForumPartialError{"log", err}
	}
	return true, nil
}

// SoftDelete is Book_View_del's moderation path. It intentionally does not
// remove replies/files: the separate desktop bulk hard-delete path does that.
func (b AdminForumRepository) SoftDelete(ctx context.Context, actor AdminForumActor, p AdminForumPost, sub int, reason string) (bool, error) {
	if actor.SiteID <= 0 || actor.UserID <= 0 || p.SiteID != actor.SiteID || p.ID <= 0 || p.ClassID <= 0 || sub < 0 || sub > 2 {
		return false, ErrAdminForumInput
	}
	if p.Check != 0 || p.Lock == 1 {
		return false, ErrAdminForumState
	}
	ctx, cancel, err := b.context(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	result, err := b.DB.ExecContext(ctx, "UPDATE `wap_bbs` SET `ischeck`=2 WHERE `userid`=? AND `id`=? AND `book_classid`=? AND COALESCE(`ischeck`,0)=0 AND COALESCE(`islock`,0)<>1", actor.SiteID, p.ID, p.ClassID)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return true, &AdminForumPartialError{"post row count", err}
	}
	if n == 0 {
		return false, ErrAdminForumState
	}
	if _, err = b.DB.ExecContext(ctx, "UPDATE `class` SET `total`=`total`-1 WHERE `userid`=? AND `classid`=?", actor.SiteID, p.ClassID); err != nil {
		return true, &AdminForumPartialError{"class count", err}
	}
	// Rule lookup belongs after the two original independent writes. A failed
	// lookup must retain and report those effects, not become pre-write admission.
	var moneyRule, levelRule string
	err = b.DB.QueryRowContext(ctx, "SELECT COALESCE(`moneyregular`,''),COALESCE(`lvlRegular`,'') FROM `user` WHERE `userid`=? AND `siteid`=? LIMIT 1", actor.SiteID, actor.SiteID).Scan(&moneyRule, &levelRule)
	if err != nil {
		return true, &AdminForumPartialError{"reward rules", err}
	}
	pub, err := strconv.ParseInt(p.AuthorID, 10, 64)
	if err != nil || pub <= 0 {
		return true, &AdminForumPartialError{"author identity", ErrAdminForumInput}
	}
	money := legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(moneyRule), 0)
	level := legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(levelRule), 0)
	if money < 0 || level < 0 {
		return true, &AdminForumPartialError{"reward rules", ErrAdminForumInput}
	}
	if actor.UserID == pub || sub == 2 {
		if money > int64(^uint64(0)>>1)/2 || level > int64(^uint64(0)>>1)/2 {
			return true, &AdminForumPartialError{"reward rules", ErrAdminForumInput}
		}
		money *= 2
		level *= 2
	} else if sub == 0 {
		money, level = 0, 0
	}
	text := ""
	if actor.UserID == pub {
		reason = "自己删除自己帖子！"
		text = reason
	}
	if _, err = b.DB.ExecContext(ctx, "UPDATE `user` SET `money`=`money`-?,`expR`=`expR`-? WHERE `siteid`=? AND `userid`=?", money, level, actor.SiteID, pub); err != nil {
		return true, &AdminForumPartialError{"author reward", err}
	}
	general, err := adminForumDate(actor.Now, false)
	if err != nil {
		return true, &AdminForumPartialError{"notification date", err}
	}
	messageTitle := fmt.Sprintf("您的一个主题删除，扣除:%d个币，扣除:%d个经验", money, level)
	content := fmt.Sprintf("%s[br]删除时间：%s[br]论坛主题:%s[br]删帖理由:%s", text, general, p.Title, reason)
	if _, err = b.DB.ExecContext(ctx, adminForumMessageSQL, actor.SiteID, actor.UserID, actor.Nickname, messageTitle, content, pub); err != nil {
		return true, &AdminForumPartialError{"notification", err}
	}
	log := fmt.Sprintf("用户ID:%d删除用户ID:%s发表的ID=%d主题:%s", actor.UserID, p.AuthorID, p.ID, p.Title)
	if _, err = b.DB.ExecContext(ctx, adminForumLogSQL, actor.SiteID, actor.UserID, actor.Nickname, log, actor.IP); err != nil {
		return true, &AdminForumPartialError{"log", err}
	}
	return true, nil
}
