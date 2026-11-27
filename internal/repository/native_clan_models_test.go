package repository

import (
	"database/sql"
	"strings"
	"testing"
)

func clanModelCell(text string) sql.NullString { return sql.NullString{String: text, Valid: true} }

func TestNativeClanSettingDALNullNumbersRemainZeroAndRawNull(t *testing.T) {
	var raw [12]sql.NullString
	raw[0] = clanModelCell("1")
	raw[1] = clanModelCell("1000")
	raw[9] = clanModelCell("2")
	m, err := nativeClanSettingModel(raw)
	if err != nil || m.ID != 1 || m.SiteID != 1000 || m.MaxClan != 2 || m.CreateMoney != 0 || m.Raw[2].Valid {
		t.Fatal(m, err)
	}
}

func TestNativeClanListDALStringNullEmptyAndBoolean(t *testing.T) {
	var raw [17]sql.NullString
	raw[0] = clanModelCell("7")
	raw[1] = clanModelCell("1000")
	raw[3] = clanModelCell("")
	raw[11] = clanModelCell("1")
	raw[7] = clanModelCell("2026-11-20 12:34:56.123")
	m, err := nativeClanModel(raw)
	if err != nil || !m.OpenJoin || m.Name != "" || !m.Raw[3].Valid || m.Raw[9].Valid || m.Image != "" || m.Created.Nanosecond() != 123000000 {
		t.Fatal(m, err)
	}
}

func TestNativeClanListDALNoRowIsNotZeroModel(t *testing.T) {
	var raw [17]sql.NullString
	m, err := nativeClanModel(raw)
	if err != nil || m.Created.Year() != 1 || m.OpenJoin {
		t.Fatal(m, err)
	}
	// GetModel checks the row count before constructing this value. The model
	// scanner alone cannot turn a missing SQL row into a present family.
}

func TestNativeClanMembersReadActualViewNames(t *testing.T) {
	if strings.Join(nativeClanMemberColumns, ",") != "id,siteid,userid,ismaster,clan_id,clan_joindate,power,mark,pk_attack,pk_attacked,HangBiaoShi,clan_name,clan_memberCount,clan_maxMemberCount,nickname,idname" {
		t.Fatal(nativeClanMemberColumns)
	}
	var raw [16]sql.NullString
	raw[2] = clanModelCell("123")
	raw[3] = clanModelCell("true")
	raw[11] = clanModelCell("family")
	raw[14] = clanModelCell("nick")
	raw[15] = clanModelCell("badge#abcdef")
	m, err := nativeClanMemberModel(raw)
	if err != nil || m.UserID != 123 || !m.IsMaster || m.ClanName != "family" || m.Nickname != "nick" || m.IDName != "badge#abcdef" {
		t.Fatal(m, err)
	}
}

func TestNativeClanRequestsRetainIDNameAndOriginalState(t *testing.T) {
	var raw [12]sql.NullString
	raw[5] = clanModelCell("0")
	raw[6] = clanModelCell("why [br] join")
	raw[8] = clanModelCell("1")
	raw[10] = clanModelCell("nickname")
	raw[11] = clanModelCell("badge#123456")
	m, err := nativeClanRequestModel(raw)
	if err != nil || m.State != 0 || m.Type != 1 || m.Message != "why [br] join" || m.IDName != "badge#123456" {
		t.Fatal(m, err)
	}
}

func TestNativeClanModelsOriginalBooleanElseAndInvalidNumberDateUTF8(t *testing.T) {
	var raw [17]sql.NullString
	raw[11] = clanModelCell("yes")
	model, err := nativeClanModel(raw)
	if err != nil || model.OpenJoin {
		t.Fatal("latest DAL's explicit false else changed", model, err)
	}
	raw[11] = sql.NullString{}
	raw[4] = clanModelCell("1.5")
	if _, err := nativeClanModel(raw); err == nil {
		t.Fatal("fractional number accepted")
	}
	raw[4] = sql.NullString{}
	raw[7] = clanModelCell("not-a-date")
	if _, err := nativeClanModel(raw); err == nil {
		t.Fatal("invalid date accepted")
	}
	raw[7] = sql.NullString{}
	raw[3] = clanModelCell(string([]byte{0xff}))
	if _, err := nativeClanModel(raw); err == nil {
		t.Fatal("invalid UTF8 accepted")
	}
}

func TestNativeClanDateUsesEmbeddedBusinessZoneIncludingDST(t *testing.T) {
	at, err := nativeClanDate(clanModelCell("1991-07-01 12:00:00"))
	if err != nil {
		t.Fatal(err)
	}
	_, offset := at.Zone()
	if at.Location().String() != "Asia/Shanghai" || offset != 9*3600 {
		t.Fatal("historical business time replaced by fixed offset", at, offset)
	}
}

func TestNativeClanSettingTypedArgumentsKeepSignedInt32AndOriginalSlotOrder(t *testing.T) {
	m := NativeClanSetting{SiteID: 1000, CreateMoney: -1, WeekMember: 50, Power: 1000, TransferMoney: 3000, NeedLevels: 500, AddMemberNeedMoney: 100, MaxClan: 2, MaxClanAdd: 3, AddPowerNeedMoney: 1}
	args, err := nativeClanSettingArguments(m)
	if err != nil || len(args) != 11 || args[1] != int32(-1) || args[6] != int32(0) || args[7] != int32(100) || args[10] != int32(1) {
		t.Fatal(args, err)
	}
	m.Power = 2147483648
	if _, err := nativeClanSettingArguments(m); err == nil {
		t.Fatal("original Int parameter overflow accepted")
	}
}

func TestNativeClanSchemaDigestPreservesViewDefinitionAndIgnoresAllocator(t *testing.T) {
	one := "CREATE TABLE `wap_clan_list` (\n  `id` bigint NOT NULL AUTO_INCREMENT\n) ENGINE=InnoDB AUTO_INCREMENT=7 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"
	two := strings.Replace(one, "AUTO_INCREMENT=7", "AUTO_INCREMENT=999", 1)
	if NativeClanSchemaDigest(one) != NativeClanSchemaDigest(two) {
		t.Fatal("legitimate allocator changed schema")
	}
	if NativeClanSchemaDigest(one) == NativeClanSchemaDigest(strings.Replace(one, "bigint", "int", 1)) {
		t.Fatal("real type change ignored")
	}
	view := "CREATE ALGORITHM=UNDEFINED DEFINER=`fixture`@`localhost` SQL SECURITY DEFINER VIEW `wap_clan_user_view` AS select `userid` from `wap_clan_user`"
	if NativeClanSchemaDigest(view) == NativeClanSchemaDigest(strings.Replace(view, "SQL SECURITY DEFINER", "SQL SECURITY INVOKER", 1)) {
		t.Fatal("view security change ignored")
	}
}

func TestNativeClanReceiptsCannotClaimUnverifiedOrPartialSuccess(t *testing.T) {
	if NativeClanReceiptsVerified(nil) {
		t.Fatal("empty receipts succeeded")
	}
	good := NativeClanReceipt{Attempted: true, Committed: true, ReadBackVerified: true}
	if !NativeClanReceiptsVerified([]NativeClanReceipt{good}) {
		t.Fatal("verified receipt refused")
	}
	if NativeClanReceiptsVerified([]NativeClanReceipt{good, {Attempted: true, Committed: true}}) {
		t.Fatal("partial readback succeeded")
	}
}
