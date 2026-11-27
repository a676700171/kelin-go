package repository

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

type ClassCategory struct {
	ID   int64
	Name string
}

type ClassTemplate struct {
	ID       int64
	Category sql.NullInt64
	Name     sql.NullString
}

func (r Users) ClassCategories(ctx context.Context) ([]ClassCategory, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.DB.QueryContext(ctx, "SELECT typeid,typename FROM sys_wap_all_type WHERE systype='function' ORDER BY `rank` ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]ClassCategory, 0)
	for rows.Next() {
		var item ClassCategory
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (r Users) ClassParentName(ctx context.Context, id int64) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var name string
	// Original AddClass lookup is global, unlike the ClassTree site filter.
	err := r.DB.QueryRowContext(ctx, "SELECT classname FROM `class` WHERE classid=?", id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return name, err
}

func (r Users) ClassTemplates(ctx context.Context) ([]ClassTemplate, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.DB.QueryContext(ctx, "SELECT a.typeid,a.type,a.typename FROM systype a INNER JOIN `user` b ON a.createuserid=b.userid WHERE b.managerlvl='00' ORDER BY a.rank ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]ClassTemplate, 0)
	for rows.Next() {
		var item ClassTemplate
		if err := rows.Scan(&item.ID, &item.Category, &item.Name); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

type AddClassInput struct {
	ParentID, SiteID, TypeID, IsModel, IsHidden                              int64
	Name, AdminUsername, Password, RowRemark, NeedMoney, SubMoney, AllowUser string
	Rank                                                                     string
}

const addClassInsert = "INSERT INTO `class` (childid,userid,classname,typeid,siteimg,adminusername,ismodel,ishidden,password,siterowremark,needmoney,submoney,allowuser,creatdate) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)"

var classRankLiteral = regexp.MustCompile(`^[\t\r\n ]*[+-]?[0-9]+[\t\r\n ]*$`)

// AddClass preserves autocommit INSERT -> identity -> independent rank UPDATE.
// A later UPDATE error must not roll back a successfully inserted original row.
func (r Users) AddClass(ctx context.Context, in AddClassInput) (int64, error) {
	// Keep the admin caller's total deadline across both independent stages.
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	id, err := r.InsertClass(ctx, in)
	if err != nil {
		return id, err
	}
	rank := in.Rank
	if len(legacy.TextFromString(rank).Trim()) == 0 {
		rank = strconv.FormatInt(id, 10)
	} else if _, numeric := legacy.ParseNumeric(rank); !numeric {
		return id, nil // Original keeps rank=0 for non-numeric input.
	}
	return id, r.UpdateClassRankLiteral(ctx, rank, id)
}

// InsertClass exposes the original committed INSERT/identity boundary so the
// mobile Page_Load can make its own subsequent rank and template decisions.
func (r Users) InsertClass(ctx context.Context, in AddClassInput) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var clock string
	if err := r.DB.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP(6)").Scan(&clock); err != nil {
		return 0, err
	}
	at, err := time.ParseInLocation("2006-01-02 15:04:05", clock, legacy.Shanghai())
	if err != nil {
		return 0, err
	}
	created, err := legacy.ClassCreatedTime(at)
	if err != nil {
		return 0, err
	}
	result, err := r.DB.ExecContext(ctx, addClassInsert, in.ParentID, in.SiteID, in.Name, in.TypeID, "NetImages/no.gif", in.AdminUsername, in.IsModel, in.IsHidden, in.Password, in.RowRemark, in.NeedMoney, in.SubMoney, in.AllowUser, created.Format("2006-01-02 15:04:05"))
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil || id == 0 {
		return id, errors.New("original class identity unavailable after insert")
	}
	return id, nil
}

// UpdateClassRankLiteral is independent of INSERT: it never opens a transaction
// or rolls back a row when the original SQL literal cannot yet be translated.
func (r Users) UpdateClassRankLiteral(ctx context.Context, literal string, id int64) error {
	if !classRankLiteral.MatchString(literal) {
		return errors.New("original class rank SQL literal adapter pending after insert")
	}
	rank, err := legacy.ParseInt64(literal)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	_, err = r.DB.ExecContext(ctx, "UPDATE `class` SET `rank`=? WHERE classid=?", rank, id)
	return err
}
