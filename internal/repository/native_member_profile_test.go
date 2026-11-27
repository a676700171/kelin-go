package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type nativeMemberProfileIdentityFixture struct {
	record *auth.NativeMemberIdentityRecord
}

func (f nativeMemberProfileIdentityFixture) LoadNativeMemberIdentity(context.Context, int64, int64) (*auth.NativeMemberIdentityRecord, error) {
	return f.record, nil
}

func nativeMemberProfileTestSnapshot(t *testing.T) NativeMemberProfileSnapshot {
	t.Helper()
	record := &auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: legacy.TextFromString("old-password"), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("digest")}
	token, err := legacy.EncodeSIDPayload("1000_1_1001_unused_digest")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeMemberProfileIdentityFixture{record}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatal("test identity not verified", err)
	}
	columns := append([]string{"userid", "siteid", "password", "SidTimeOut", "managerlvl", "LockUser"}, wapUserPersonalNames[:12]...)
	columns = append(columns, "nickname", "headimg", "money", "untouchedNullable")
	cells := make([]sql.NullString, len(columns))
	for name, value := range map[string]string{"userid": "1001", "siteid": "1000", "password": "old-password", "SidTimeOut": "digest", "managerlvl": "02", "LockUser": "0", "sex": "1", "age": "20", "nickname": "member", "money": "999"} {
		cells[nativeMemberProfileColumn(columns, name)] = sql.NullString{String: value, Valid: true}
	}
	return NativeMemberProfileSnapshot{member: identity.Member, columns: columns, cells: cells}
}

func nativeMemberProfileTestInputs() map[string]legacy.Text {
	values := map[string]legacy.Text{}
	for _, name := range []string{"sex", "age", "shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "qq", "email", "remark"} {
		values[name] = legacy.TextFromString("")
	}
	values["sex"], values["age"] = legacy.TextFromString("1"), legacy.TextFromString("20")
	return values
}

func TestNativeMemberProfileDetailsOriginalSlotsAndCityLimit(t *testing.T) {
	values := nativeMemberProfileTestInputs()
	values["city"] = legacy.TextFromString("abcdefgh")
	values["aihao"], values["qq"] = legacy.TextFromString("hobbies"), legacy.TextFromString("123")
	mutation, err := PlanNativeMemberProfileDetails(values, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mutation.names, wapUserPersonalNames[:12]) || mutation.kind != "details" || len(mutation.values) != 12 {
		t.Fatal("original whitelist changed")
	}
	if mutation.values[slices.Index(mutation.names, "city")].String != "abcd" || mutation.values[slices.Index(mutation.names, "aihao")].String != "hobbies_123" {
		t.Fatal("latest city or combined QQ transform lost")
	}
}

func TestNativeMemberProfileDetailsRejectsMissingSmallIntOverflowAndMalformedUTF16(t *testing.T) {
	for _, change := range []func(map[string]legacy.Text){
		func(v map[string]legacy.Text) { delete(v, "qq") },
		func(v map[string]legacy.Text) { v["age"] = legacy.TextFromString("32768") },
		func(v map[string]legacy.Text) { v["sex"] = legacy.TextFromString("no-number") },
		func(v map[string]legacy.Text) { v["remark"] = legacy.Text{0xD800} },
	} {
		values := nativeMemberProfileTestInputs()
		change(values)
		if _, err := PlanNativeMemberProfileDetails(values, 50); err == nil {
			t.Fatal("invalid original parameter accepted")
		}
	}
	if _, err := PlanNativeMemberProfileDetails(nativeMemberProfileTestInputs(), -1); err == nil {
		t.Fatal("negative Substring domain accepted")
	}
}

func TestNativeMemberProfileLatestDALDoesNotApplyOldTextSizes(t *testing.T) {
	values := nativeMemberProfileTestInputs()
	values["remark"] = legacy.TextFromString(strings.Repeat("r", 201))
	values["mobile"] = legacy.TextFromString(strings.Repeat("1", 16))
	values["city"] = legacy.TextFromString(strings.Repeat("c", 70))
	mutation, err := PlanNativeMemberProfileDetails(values, 60)
	if err != nil {
		t.Fatal("latest un-sized NVarChar values rejected", err)
	}
	for name, length := range map[string]int{"remark": 200, "mobile": 16, "city": 60} {
		if len(legacy.TextFromString(mutation.values[slices.Index(mutation.names, name)].String)) != length {
			t.Fatal("latest page truncation or DAL size altered", name)
		}
	}
}

func TestNativeMemberProfileDetailsIgnoresUnrelatedInputWithoutWritingIt(t *testing.T) {
	values := nativeMemberProfileTestInputs()
	values["money"], values["userid"], values["siteid"], values["password"] = legacy.TextFromString("0"), legacy.TextFromString("9999"), legacy.TextFromString("9999"), legacy.TextFromString("new")
	mutation, err := PlanNativeMemberProfileDetails(values, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"money", "userid", "siteid", "password", "managerlvl", "SidTimeOut"} {
		if slices.Contains(mutation.names, forbidden) {
			t.Fatal("unrelated input escaped whitelist")
		}
	}
}

func TestNativeMemberProfilePasswordValidationCodes(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	for _, test := range []struct{ old, password, repeat, code string }{
		{"old-password", " ", " ", "NULL"}, {"old-password", "new", "other", "TWOERR"}, {"bad-old", "new", "new", "OLDERR"},
	} {
		mutation, code, err := PlanNativeMemberProfilePassword(snapshot, legacy.TextFromString(test.old), legacy.TextFromString(test.password), legacy.TextFromString(test.repeat))
		if err != nil || code != test.code || len(mutation.names) != 0 {
			t.Fatal("password validation mutated or disclosed data", err)
		}
	}
}

func TestNativeMemberProfilePasswordHashesRawNotTrimmedValue(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	mutation, code, err := PlanNativeMemberProfilePassword(snapshot, legacy.TextFromString("old-password"), legacy.TextFromString(" new-password "), legacy.TextFromString("new-password"))
	if err != nil || code != "" {
		t.Fatal("trim-only validation failed", err)
	}
	digest, err := legacy.MD5Text(legacy.TextFromString(" new-password "))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mutation.names, []string{"password", "SidTimeOut"}) || mutation.values[0].String != digest.String() || mutation.values[1].Valid {
		t.Fatal("raw hash or NULL session invalidation changed")
	}
}

func TestNativeMemberProfilePasswordAcceptsCaseInsensitiveStoredDigest(t *testing.T) {
	digest, err := legacy.MD5Text(legacy.TextFromString("old-password"))
	if err != nil {
		t.Fatal(err)
	}
	record := &auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: legacy.TextFromString(strings.ToLower(digest.String())), ManagerLevel: legacy.TextFromString("02"), SIDTimeOut: legacy.TextFromString("digest")}
	token, err := legacy.EncodeSIDPayload("1000_1_1001_unused_digest")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeMemberProfileIdentityFixture{record}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatal("identity missing", err)
	}
	snapshot := nativeMemberProfileTestSnapshot(t)
	snapshot.member, snapshot.cells[nativeMemberProfileColumn(snapshot.columns, "password")] = identity.Member, sql.NullString{String: strings.ToLower(digest.String()), Valid: true}
	if _, code, err := PlanNativeMemberProfilePassword(snapshot, legacy.TextFromString("old-password"), legacy.TextFromString("new"), legacy.TextFromString("new")); err != nil || code != "" {
		t.Fatal("original MD5 old-password comparison changed", err)
	}
}

func TestNativeMemberProfileSQLIncludesOwnerLockAndEveryRawCell(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	mutation, err := PlanNativeMemberProfileDetails(nativeMemberProfileTestInputs(), 50)
	if err != nil {
		t.Fatal(err)
	}
	query, args, packet, expected, err := nativeMemberProfileMutationSQL(snapshot, mutation)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(query, "WHERE `userid`=? AND `siteid`=? AND `LockUser`<>1") || strings.Count(query, " <=> BINARY ?") != len(snapshot.columns) || len(args) != 12+2+len(snapshot.columns) || packet <= int64(len(query)) {
		t.Fatal("owner/full CAS not complete")
	}
	if args[12] != int64(1001) || args[13] != int64(1000) || expected[nativeMemberProfileColumn(snapshot.columns, "money")] != snapshot.cells[nativeMemberProfileColumn(snapshot.columns, "money")] || expected[len(expected)-1].Valid {
		t.Fatal("owner or unrelated/null raw cell mutated")
	}
	if snapshot.cells[nativeMemberProfileColumn(snapshot.columns, "remark")].Valid {
		t.Fatal("snapshot mutated in plan")
	}
}

func TestNativeMemberProfileSQLRejectsForgedMutation(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	for _, mutation := range []NativeMemberProfileMutation{
		{kind: "details", names: []string{"money"}, values: []sql.NullString{{String: "0", Valid: true}}},
		{kind: "nickname", names: []string{"nickname"}, values: []sql.NullString{{String: "x", Valid: true}}},
		{},
	} {
		if _, _, _, _, err := nativeMemberProfileMutationSQL(snapshot, mutation); err == nil {
			t.Fatal("unbound or forged mutation accepted")
		}
	}
}

func TestNativeMemberProfileAuthorityChangeRejectsBeforeSQL(t *testing.T) {
	for _, name := range []string{"userid", "siteid", "password", "SidTimeOut", "managerlvl", "LockUser"} {
		snapshot := nativeMemberProfileTestSnapshot(t)
		snapshot.cells[nativeMemberProfileColumn(snapshot.columns, name)] = sql.NullString{String: "changed", Valid: true}
		if !errors.Is(nativeMemberProfileIdentity(snapshot), ErrNativeMemberProfileDenied) {
			t.Fatal("authority change accepted", name)
		}
	}
	if !errors.Is(nativeMemberProfileIdentity(NativeMemberProfileSnapshot{}), ErrNativeMemberProfileDenied) {
		t.Fatal("empty identity accepted")
	}
	// DataRow.ToString's DBNull-to-empty projection remains attested, while
	// complete CAS still distinguishes the raw NULL from a new empty string.
	record := &auth.NativeMemberIdentityRecord{SiteID: 1000, UserID: 1001, Password: legacy.Text{}, ManagerLevel: legacy.Text{}, SIDTimeOut: legacy.TextFromString("digest")}
	token, err := legacy.EncodeSIDPayload("1000_1_1001_unused_digest")
	if err != nil {
		t.Fatal(err)
	}
	identity, err := (auth.NativeMemberIdentityService{Store: nativeMemberProfileIdentityFixture{record}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || identity.Member == nil {
		t.Fatal("nullable identity fixture missing", err)
	}
	snapshot := nativeMemberProfileTestSnapshot(t)
	snapshot.member = identity.Member
	snapshot.cells[nativeMemberProfileColumn(snapshot.columns, "password")] = sql.NullString{}
	snapshot.cells[nativeMemberProfileColumn(snapshot.columns, "managerlvl")] = sql.NullString{}
	if err := nativeMemberProfileIdentity(snapshot); err != nil {
		t.Fatal("original DBNull text meaning changed", err)
	}
}

func TestNativeMemberProfileSnapshotCannotExportSecrets(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	for _, name := range []string{"password", "SidTimeOut", "managerlvl", "money", "userid", "siteid"} {
		if _, err := snapshot.Value(name); !errors.Is(err, ErrNativeMemberProfileDenied) {
			t.Fatal("private column export accepted", name)
		}
	}
	if _, err := snapshot.Value("remark"); err != nil {
		t.Fatal("ordinary field unavailable", err)
	}
}

func TestNativeMemberProfileMissingWriterCannotProduceSuccess(t *testing.T) {
	var store *NativeMemberProfileRepository
	receipt, err := store.WriteNativeMemberProfile(context.Background(), NativeMemberProfileSnapshot{}, NativeMemberProfileMutation{})
	if err == nil || receipt.Attempted || receipt.Committed || receipt.ReadBackVerified || receipt.PasswordSessionsInvalidated {
		t.Fatal("missing writer manufactured success")
	}
	if _, err := NewNativeMemberProfileRepository(NativeAdminDirectPool{}, NativeAdminUserBulkLockSchema{}); err == nil {
		t.Fatal("empty pool/schema accepted")
	}
}

func TestNativeMemberProfileSignatureUsesActualConfiguredUTF16Limit(t *testing.T) {
	mutation, err := PlanNativeMemberProfileSignature(legacy.TextFromString(strings.Repeat("r", 80)), 70)
	if err != nil || mutation.kind != "signature" || !slices.Equal(mutation.names, []string{"remark"}) || len(mutation.values[0].String) != 70 {
		t.Fatal("Version49 override silently replaced by old50", err)
	}
	if _, err := PlanNativeMemberProfileSignature(legacy.TextFromString("x"), -1); err == nil {
		t.Fatal("negative left limit accepted")
	}
	if _, err := PlanNativeMemberProfileSignature(legacy.Text{0xD83D, 0xDE00}, 1); err == nil {
		t.Fatal("split surrogate silently rewritten")
	}
}

func TestNativeMemberProfileSignatureCASPreservesAllOtherRawCells(t *testing.T) {
	snapshot := nativeMemberProfileTestSnapshot(t)
	mutation, err := PlanNativeMemberProfileSignature(legacy.TextFromString("signature"), 70)
	if err != nil {
		t.Fatal(err)
	}
	query, _, _, expected, err := nativeMemberProfileMutationSQL(snapshot, mutation)
	if err != nil || !strings.HasPrefix(query, "UPDATE `user` SET `remark`=? WHERE ") {
		t.Fatal("signature whitelist changed", err)
	}
	for i, column := range snapshot.columns {
		if column != "remark" && expected[i] != snapshot.cells[i] {
			t.Fatal("signature changed unrelated field", column)
		}
	}
}
