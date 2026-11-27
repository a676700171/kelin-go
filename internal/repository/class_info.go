package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const classInfoView = "SELECT c.classid,c.childid,c.userid,c.classname,c.typeid,c.position,c.smallimg,c.siteimg,c.sitelist,c.siterowremark,c.sitedowntip,c.hits,c.articlenum,c.adminusername,c.introduce,c.`rank`,c.creatdate,c.ismodel,c.ishidden,c.password,c.needMoney,c.subMoney,c.allowUser,c.topicID,c.bbsFace,c.bbsType,s.typename,s.typepath,s.type,s.remark,c.HangBiaoShi,c.total FROM `class` c INNER JOIN systype s ON c.typeid=s.typeid"
const classInfoColumns = "a.classid,a.childid,a.userid,a.classname,a.typeid,a.position,a.smallimg,a.siteimg,a.sitelist,a.siterowremark,a.sitedowntip,a.hits,a.articlenum,a.adminusername,a.introduce,a.`rank`,a.creatdate,a.ismodel,a.ishidden,a.password,a.needMoney,a.subMoney,a.allowUser,a.topicID,a.bbsFace,a.bbsType,a.typeName,a.typepath,a.total"
const classInfoByID = "SELECT " + classInfoColumns + " FROM (" + classInfoView + ") AS a WHERE a.userid=? AND a.classid=? LIMIT 1"

type ClassInfoColumnError struct {
	Column string
	Cause  error
}

func (e *ClassInfoColumnError) Error() string {
	return "legacy class info conversion failed at " + e.Column
}
func (e *ClassInfoColumnError) Unwrap() error { return e.Cause }

// GetClassInfo preserves the view's INNER JOIN, site predicate and unordered
// first row. It does not replace a missing/deleted column with a root model.
func (r Users) GetClassInfo(ctx context.Context, siteID, classID int64) (*auth.ClassInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var cells [29]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err := r.DB.QueryRowContext(ctx, classInfoByID, siteID, classID).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeClassInfo(cells)
}

func decodeClassInfo(cells [29]sql.NullString) (*auth.ClassInfo, error) {
	m := &auth.ClassInfo{Created: time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())}
	fields := []struct {
		name     string
		index    int
		dest     any
		required bool
	}{
		{"classid", 0, &m.ClassID, false}, {"childid", 1, &m.ParentID, false}, {"userid", 2, &m.UserID, false}, {"classname", 3, &m.Name, false},
		{"typeid", 4, &m.TypeID, false}, {"position", 5, &m.Position, false}, {"smallimg", 6, &m.SmallImg, false}, {"siteimg", 7, &m.SiteImg, false},
		{"sitelist", 8, &m.SiteList, false}, {"siterowremark", 9, &m.RowRemark, false}, {"sitedowntip", 10, &m.DownTip, false},
		{"hits", 11, &m.Hits, false}, {"articlenum", 12, &m.ArticleNum, false}, {"adminusername", 13, &m.Admin, false}, {"introduce", 14, &m.Introduce, false},
		{"rank", 15, &m.Rank, false}, {"creatdate", 16, &m.Created, false}, {"ismodel", 17, &m.IsModel, false}, {"ishidden", 18, &m.IsHidden, false},
		{"password", 19, &m.Password, false}, {"needMoney", 20, &m.NeedMoney, false}, {"subMoney", 21, &m.SubMoney, false}, {"allowUser", 22, &m.AllowUser, false},
		{"topicID", 23, &m.TopicID, false}, {"bbsFace", 24, &m.BBSFace, false}, {"bbsType", 25, &m.BBSType, false},
		{"typeName", 26, &m.TypeName, false}, {"typePath", 27, &m.TypePath, false}, {"total", 28, &m.Total, true},
	}
	for _, f := range fields {
		value := cells[f.index].String
		var err error
		switch target := f.dest.(type) {
		case *string:
			*target = value
		case *int64:
			if value != "" || f.required {
				*target, err = legacy.ParseInt64(value)
			}
		case *time.Time:
			if value != "" {
				var parsed time.Time
				parsed, err = time.ParseInLocation("2006-01-02 15:04:05", value, legacy.Shanghai())
				if err != nil || parsed.Year() < 1 {
					err = legacy.ErrCLRFormat
				} else {
					*target = parsed.Truncate(time.Second)
				}
			}
		}
		if err != nil {
			return nil, &ClassInfoColumnError{Column: f.name, Cause: err}
		}
	}
	return m, nil
}
