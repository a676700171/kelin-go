package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const siteInfoColumns = "userid,siteid,username,nickname,managerlvl,mobile,email,moneyregular,lockuser,sitename,siteimg,siteuptip,sitedowntip,siteposition,siterowremark,SiteListFlag,sitelist,sitetype,MaxPerpage_default,MaxPerpage_content,MaxFileSize,UpFileType,CharFilter,UAFilter,MailServer,MailServerPassWord,sitemoneyname,siteright,DATEDIFF(endTime, ?) AS isValid,endTime,lvlNumer,lvlTimeImg,lvlRegular,SaveupfilesPath,SidTimeOut,version,sitespace,myspace,sitevip,isCheck"
const siteInfoByID = "SELECT " + siteInfoColumns + " FROM `user` WHERE userid=siteid AND userid=? LIMIT 1"

// SiteInfoColumnError identifies a failing conversion without exposing row data.
type SiteInfoColumnError struct {
	Column string
	Cause  error
}

func (e *SiteInfoColumnError) Error() string {
	return "legacy site info conversion failed at " + e.Column
}
func (e *SiteInfoColumnError) Unwrap() error { return e.Cause }

// GetSiteInfo reads the original owner's row, not any member of the site.
// at is the injected original GETDATE instant. Supplying the live clock and
// converting the original string BigInt parameter remain caller boundaries.
func (r Users) GetSiteInfo(ctx context.Context, siteID int64, at time.Time) (*auth.SiteInfo, error) {
	m, err := r.GetWAPSiteInfo(ctx, siteID, at)
	if err != nil || m == nil {
		return nil, err
	}
	return siteInfoProjection(m), nil
}

// GetWAPSiteInfo preserves the full model's unassigned constructor properties.
// It does not replace the page/BLL cache, permission or language boundaries.
func (r Users) GetWAPSiteInfo(ctx context.Context, siteID int64, at time.Time) (*auth.WAPUserModel, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	return scanWAPSiteInfo(r.DB.QueryRowContext(ctx, siteInfoByID, siteLookupDay(at), siteID))
}

func scanWAPSiteInfo(row *sql.Row) (*auth.WAPUserModel, error) {
	var cells [40]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err := row.Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeSiteInfo(cells)
}

func siteLookupDay(at time.Time) string {
	at = at.In(legacy.Shanghai())
	// SQL datetime rounds to 1/300 second. Only a carry into the next day
	// affects DATEDIFF(day); truncating the instant first loses that carry.
	if (int64(at.Nanosecond())*300+500000000)/1000000000 == 300 {
		at = at.Add(time.Second)
	}
	return at.Format("2006-01-02")
}

func decodeSiteInfo(cells [40]sql.NullString) (*auth.WAPUserModel, error) {
	m := auth.NewWAPUserModel()
	fields := []struct {
		name     string
		dest     any
		optional bool
	}{
		{"userid", &m.UserID, false},
		{"siteid", &m.SiteID, false},
		{"username", &m.Username, false},
		{"nickname", &m.Nickname, false},
		{"managerlvl", &m.ManagerLevel, false},
		{"mobile", &m.Mobile, false},
		{"email", &m.Email, false},
		{"moneyregular", &m.MoneyRegular, false},
		{"LockUser", &m.LockUser, false},
		{"sitename", &m.SiteName, false},
		{"siteimg", &m.SiteImg, false},
		{"siteuptip", &m.SiteUpTip, false},
		{"sitedowntip", &m.SiteDownTip, false},
		{"siteposition", &m.SitePosition, false},
		{"siterowremark", &m.SiteRowRemark, false},
		{"SiteListFlag", &m.SiteListFlag, false},
		{"sitelist", &m.SiteList, false},
		{"sitetype", &m.SiteType, false},
		{"MaxPerpage_default", &m.MaxPerPageDefault, true},
		{"MaxPerpage_content", &m.MaxPerPageContent, true},
		{"MaxFileSize", &m.MaxFileSize, false},
		{"UpFileType", &m.UpFileType, false},
		{"CharFilter", &m.CharFilter, false},
		{"UAFilter", &m.UAFilter, false},
		{"MailServer", &m.MailServer, false},
		{"MailServerPassWord", &m.MailServerPassWord, false},
		{"sitemoneyname", &m.SiteMoneyName, false},
		{"siteright", &m.SiteRight, false},
		{"isValid", &m.IsValid, true},
		{"endTime", &m.EndTime, true},
		{"lvlNumer", &m.LvlNumer, false},
		{"lvlTimeImg", &m.LvlTimeImg, false},
		{"lvlRegular", &m.LvlRegular, false},
		{"SaveUpFilesPath", &m.SaveUpFilesPath, false},
		{"SidTimeOut", &m.SIDTimeOut, false},
		{"Version", &m.Version, false},
		{"sitespace", &m.SiteSpace, false},
		{"myspace", &m.MySpace, false},
		{"siteVIP", &m.SiteVIP, false},
		{"isCheck", &m.IsCheck, true},
	}
	for i, field := range fields {
		value := cells[i].String
		var err error
		switch target := field.dest.(type) {
		case *legacy.Text:
			*target = legacy.TextFromString(value)
			if field.name == "nickname" {
				*target, err = auth.ReadWAPNickname(target)
				*target = wapInfoUnbracket(*target)
			}
		case *int64:
			if value != "" || !field.optional {
				*target, err = legacy.ParseInt64(value)
			}
		case *time.Time:
			if value != "" {
				*target, err = time.ParseInLocation("2006-01-02 15:04:05", value, legacy.Shanghai())
				if err != nil || target.Year() < 1 {
					err = legacy.ErrCLRFormat
				} else {
					*target = target.Truncate(time.Second)
				}
			}
		}
		if err != nil {
			return nil, &SiteInfoColumnError{Column: field.name, Cause: err}
		}
		if field.name == "MaxPerpage_content" && m.MaxPerPageContent < 100 {
			m.MaxPerPageContent = 100
		}
	}
	m.IsCheckSite = m.IsCheck
	version := strings.Split(m.Version.String(), "|")
	if m.IsCheck == 1 || (len(version) > 30 && version[30] == "1") {
		m.IsCheck = 1
	} else {
		m.IsCheck = 0
	}
	return m, nil
}
