package repository

import (
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var ErrNativeClan = errors.New("native clan dependency or data is unconfirmed")

// Raw keeps the physical NULL state. Values follow the latest DAL's guarded
// numeric assignments and DataRow.ToString, not COALESCE in a replacement view.
type NativeClanSetting struct {
	ID, SiteID, CreateMoney, WeekMember, Power, TransferMoney, NeedLevels   int64
	HangBiaoShi, AddMemberNeedMoney, MaxClan, MaxClanAdd, AddPowerNeedMoney int64
	Raw                                                                     [12]sql.NullString
}

type NativeClan struct {
	ID, SiteID, CreateID, MemberCount, Money, Mark, JoinMoney int64
	BBS, Chat, HangBiaoShi, MaxMemberCount                    int64
	Name, Image, Notice, Administrators                       string
	Created                                                   time.Time
	OpenJoin                                                  bool
	Raw                                                       [17]sql.NullString
}

type NativeClanMember struct {
	ID, SiteID, UserID, ClanID, Power, Mark, Attacks, Attacked, HangBiaoShi int64
	MemberCount, MaxMemberCount                                             int64
	IsMaster                                                                bool
	JoinDate                                                                time.Time
	ClanName, Nickname, IDName                                              string
	Raw                                                                     [16]sql.NullString
}

type NativeClanRequest struct {
	ID, SiteID, UserID, DoID, ClanID, State, Type, HangBiaoShi int64
	Message, Nickname, IDName                                  string
	Time                                                       time.Time
	Raw                                                        [12]sql.NullString
}

var nativeClanSettingColumns = strings.Split("id,siteid,createmoney,weekmenber,power,transfermoney,needlvls,HangBiaoShi,addMenberNeedMoney,maxclan,maxclanadd,addPowerNeedMoney", ",")
var nativeClanColumns = strings.Split("id,siteid,createid,clan_name,clan_memberCount,clan_money,clan_mark,clan_createdate,clan_joinmoney,clan_img,clan_notice,clan_join,clan_bbs,clan_chat,HangBiaoShi,clan_maxMemberCount,adminstrator", ",")
var nativeClanMemberColumns = strings.Split("id,siteid,userid,ismaster,clan_id,clan_joindate,power,mark,pk_attack,pk_attacked,HangBiaoShi,clan_name,clan_memberCount,clan_maxMemberCount,nickname,idname", ",")
var nativeClanRequestColumns = strings.Split("id,siteid,userid,doid,clan_id,request_state,request_message,request_time,request_type,HangBiaoShi,nickname,idname", ",")

func nativeClanNumber(v sql.NullString) (int64, error) {
	if !v.Valid || v.String == "" {
		return 0, nil
	}
	return strconv.ParseInt(v.String, 10, 64)
}

func nativeClanDate(v sql.NullString) (time.Time, error) {
	if !v.Valid || v.String == "" {
		return time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai()), nil
	}
	for _, pattern := range []string{"2006-01-02 15:04:05.999999999", "2006-01-02 15:04:05"} {
		if value, e := time.ParseInLocation(pattern, v.String, legacy.Shanghai()); e == nil {
			return value, nil
		}
	}
	return time.Time{}, ErrNativeClan
}

func nativeClanBool(v sql.NullString) (bool, error) {
	if !v.Valid || v.String == "" {
		return false, nil
	}
	switch strings.ToLower(v.String) {
	case "1", "true":
		return true, nil
	default:
		return false, nil
	}
}

func nativeClanRawValid(raw []sql.NullString) error {
	for _, v := range raw {
		if !utf8.ValidString(v.String) || !v.Valid && v.String != "" {
			return ErrNativeClan
		}
	}
	return nil
}

func nativeClanSettingModel(raw [12]sql.NullString) (m NativeClanSetting, err error) {
	m.Raw = raw
	if err = nativeClanRawValid(raw[:]); err != nil {
		return m, err
	}
	values := []*int64{&m.ID, &m.SiteID, &m.CreateMoney, &m.WeekMember, &m.Power, &m.TransferMoney, &m.NeedLevels, &m.HangBiaoShi, &m.AddMemberNeedMoney, &m.MaxClan, &m.MaxClanAdd, &m.AddPowerNeedMoney}
	for i, target := range values {
		if *target, err = nativeClanNumber(raw[i]); err != nil {
			return m, err
		}
	}
	return m, nil
}

func nativeClanModel(raw [17]sql.NullString) (m NativeClan, err error) {
	m.Raw = raw
	if err = nativeClanRawValid(raw[:]); err != nil {
		return m, err
	}
	values := map[int]*int64{0: &m.ID, 1: &m.SiteID, 2: &m.CreateID, 4: &m.MemberCount, 5: &m.Money, 6: &m.Mark, 8: &m.JoinMoney, 12: &m.BBS, 13: &m.Chat, 14: &m.HangBiaoShi, 15: &m.MaxMemberCount}
	for i, target := range values {
		if *target, err = nativeClanNumber(raw[i]); err != nil {
			return m, err
		}
	}
	m.Name, m.Image, m.Notice, m.Administrators = raw[3].String, raw[9].String, raw[10].String, raw[16].String
	if m.Created, err = nativeClanDate(raw[7]); err != nil {
		return m, err
	}
	if m.OpenJoin, err = nativeClanBool(raw[11]); err != nil {
		return m, err
	}
	return m, nil
}

func nativeClanMemberModel(raw [16]sql.NullString) (m NativeClanMember, err error) {
	m.Raw = raw
	if err = nativeClanRawValid(raw[:]); err != nil {
		return m, err
	}
	values := map[int]*int64{0: &m.ID, 1: &m.SiteID, 2: &m.UserID, 4: &m.ClanID, 6: &m.Power, 7: &m.Mark, 8: &m.Attacks, 9: &m.Attacked, 10: &m.HangBiaoShi, 12: &m.MemberCount, 13: &m.MaxMemberCount}
	for i, target := range values {
		if *target, err = nativeClanNumber(raw[i]); err != nil {
			return m, err
		}
	}
	if m.IsMaster, err = nativeClanBool(raw[3]); err != nil {
		return m, err
	}
	if m.JoinDate, err = nativeClanDate(raw[5]); err != nil {
		return m, err
	}
	m.ClanName, m.Nickname, m.IDName = raw[11].String, raw[14].String, raw[15].String
	return m, nil
}

func nativeClanRequestModel(raw [12]sql.NullString) (m NativeClanRequest, err error) {
	m.Raw = raw
	if err = nativeClanRawValid(raw[:]); err != nil {
		return m, err
	}
	values := map[int]*int64{0: &m.ID, 1: &m.SiteID, 2: &m.UserID, 3: &m.DoID, 4: &m.ClanID, 5: &m.State, 8: &m.Type, 9: &m.HangBiaoShi}
	for i, target := range values {
		if *target, err = nativeClanNumber(raw[i]); err != nil {
			return m, err
		}
	}
	if m.Time, err = nativeClanDate(raw[7]); err != nil {
		return m, err
	}
	m.Message, m.Nickname, m.IDName = raw[6].String, raw[10].String, raw[11].String
	return m, nil
}
