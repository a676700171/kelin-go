package legacy

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// VisitWeek uses the original GregorianCalendar FirstDay/Monday rule, not ISO.
func VisitWeek(t time.Time) int {
	t = t.In(Shanghai())
	jan1 := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, Shanghai())
	return (t.YearDay()-1+(int(jan1.Weekday())+6)%7)/7 + 1
}

type WAPVisitInput struct {
	Action, UA, SiteID, UserID, ClassID string
	Owner, Nickname, IP, LevelRegular   string
}

type WAPVisitCounter struct {
	Date                   time.Time
	Month, Year, Week, IP  string
	Today, NowMonth, Total int64
}

type WAPVisitSteps struct {
	Now            func() (time.Time, error)
	Browser        func(string) (string, error)
	OS             func(string) (string, error)
	Request        func() error
	ServerVariable func(string) (Text, error)
	IsOnline       func(siteID, userID, ip string) (bool, error)
	Elapsed        func(siteID, userID, ip, unit string) (int64, error)
	Regular        func(string, int) (int64, error)
	Update         func(string) error
	Config         func(string) (string, error)
	NewCounter     func(string) error
	ReadCounter    func(string) (*WAPVisitCounter, error)
	// Contains must preserve the original culture search. It is not EqualFold.
	Contains func(string, string) (bool, error)
}

var ErrWAPVisitDependencies = errors.New("original visit dependencies are missing")
var ErrWAPVisitNullCounter = errors.New("original visit counter was null")

// RunWAPVisit returns the diagnostic swallowed by the original catch. A nil
// result only means this interval returned; it does not authenticate a user.
// SQL stays in original syntax for a separately verified storage adapter.
func RunWAPVisit(p WAPVisitInput, s WAPVisitSteps) error {
	if s.Now == nil || s.Browser == nil || s.OS == nil || s.Request == nil || s.ServerVariable == nil || s.IsOnline == nil || s.Elapsed == nil || s.Regular == nil || s.Update == nil || s.Config == nil || s.NewCounter == nil || s.ReadCounter == nil || s.Contains == nil {
		return ErrWAPVisitDependencies
	}
	action := strings.ReplaceAll(p.Action, "'", "\u2019")
	now, err := s.Now()
	if err != nil {
		return err
	}
	now = now.In(Shanghai())
	browser, err := s.Browser(p.UA)
	if err != nil {
		return err
	}
	system, err := s.OS(p.UA)
	if err != nil {
		return err
	}
	if err = s.Request(); err != nil {
		return err
	}
	referer, err := s.ServerVariable("HTTP_REFERER")
	if err != nil {
		return err
	}
	referer = referer[:min(250, len(referer))]
	online, err := s.IsOnline(p.SiteID, p.UserID, p.IP)
	if err != nil {
		return err
	}
	if online {
		sql := "update fcount set userid=" + p.UserID + ",nickname='" + p.Nickname + "',classid=" + p.ClassID + ",classname='" + action + "',ftime=getdate() where fip='" + p.IP + "' and fuserid=" + p.SiteID + " and userid=" + p.UserID
		if err = s.Update(sql); err != nil {
			return err
		}
		elapsed, err := s.Elapsed(p.SiteID, p.UserID, p.IP, "n")
		if err != nil {
			return err
		}
		if elapsed > 0 && elapsed <= 30 {
			rate, err := s.Regular(p.LevelRegular, 10)
			if err != nil {
				return err
			}
			// Original unchecked Int64 multiplication wraps on overflow.
			sql = "update [user] set lastLogintime=getdate(),LoginTimes=LoginTimes+" + strconv.FormatInt(elapsed*60, 10) + ",expR=expR+" + strconv.FormatInt(elapsed*rate, 10) + " where userid=" + p.UserID
			if err = s.Update(sql); err != nil {
				return err
			}
		}
		for _, needle := range []string{"\u6d4f\u89c8", "\u8fdb\u5165", "\u7ad9\u5185\u4fe1\u606f"} {
			found, err := s.Contains(action, needle)
			if err != nil || found {
				return err
			}
		}
		return s.Update("insert into wap_log(siteid,oper_userid,oper_nickname,oper_type,log_info,oper_ip)values(" + p.SiteID + "," + p.UserID + ",'" + p.Nickname + "',1,'" + action + "','" + p.IP + "')")
	}
	sql := fmt.Sprintf("insert into fcount (fuser,fyear,fmonth,fday,fweek,fweeknum,fhour,fsystem,fwindows,furl,fip,userid,nickname,classname,fuserid,classid) values('%s','%d','%d','%d','%d','%d','%d','%s','%s','%s','%s',%s,'%s','%s',%s,%s)",
		p.Owner, now.Year(), now.Month(), now.Day(), int(now.Weekday())+1, VisitWeek(now), now.Hour(), browser, system, referer.String(), p.IP, p.UserID, p.Nickname, action, p.SiteID, p.ClassID)
	if err = s.Update(sql); err != nil {
		return err
	}
	if p.UserID != "0" {
		if err = s.Update("update [user] set LastLoginIP='" + p.IP + "',logintimes=logintimes+100 , LastLoginTime=getdate() where userid=" + p.UserID); err != nil {
			return err
		}
	}
	instance, err := s.Config("InstanceName")
	if err != nil {
		return err
	}
	if err = s.NewCounter(instance); err != nil {
		return err
	}
	counter, err := s.ReadCounter(p.Owner)
	if err != nil {
		return err
	}
	if counter == nil {
		return ErrWAPVisitNullCounter
	}
	return s.Update(wapVisitCounterSQL(p, now, counter))
}

func wapVisitDate(t time.Time) string {
	t = t.In(Shanghai())
	return fmt.Sprintf("%03d-%02d-%02d 00:00:00", t.Year(), t.Month(), t.Day())
}

func wapVisitCounterSQL(p WAPVisitInput, now time.Time, c *WAPVisitCounter) string {
	var b strings.Builder
	date := wapVisitDate(now)
	if date == wapVisitDate(c.Date) {
		b.WriteString("update vcount set vtoday=vtoday+1,vtotal=vtotal+1")
	} else {
		fmt.Fprintf(&b, "update vcount set vtoday=1,vyestaday=%d,vtotal=vtotal+1,vdate='%s'", c.Today, date)
	}
	month, year, week := strconv.Itoa(int(now.Month())), strconv.Itoa(now.Year()), strconv.Itoa(VisitWeek(now))
	if month == c.Month {
		b.WriteString(", vnowmonth=vnowmonth+1")
	} else {
		fmt.Fprintf(&b, ",vpremonth=%d,vnowmonth=1,vmonth='%s'", c.NowMonth, month)
	}
	if year == c.Year {
		b.WriteString(",vnowyear=vnowyear+1")
	} else {
		fmt.Fprintf(&b, ",vnowyear=1,vyear='%s'", year)
	}
	if week == c.Week {
		b.WriteString(",vweek=vweek+1")
	} else {
		fmt.Fprintf(&b, ",vweek=1,vweeknum='%s'", week)
	}
	if c.Total == 0 {
		fmt.Fprintf(&b, ", vstarttime='%04d/%d/%d %d:%02d:%02d'", now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second())
	}
	if p.IP != c.IP {
		fmt.Fprintf(&b, ", vip='%s',vtotal1=vtotal1+1", p.IP)
	}
	fmt.Fprintf(&b, " where vuser='%s'", p.Owner)
	return b.String()
}
