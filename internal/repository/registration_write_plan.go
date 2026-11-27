package repository

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/legacy"
)

var ErrRegistrationWritePending = errors.New("original registration write compatibility pending")

type registrationWritePlan struct {
	table string
	query string
	args  []any
}

func registrationUserInsertQuery() string {
	clock := visitSmallClockSQL("CURRENT_TIMESTAMP(6)")
	return "INSERT INTO `user` (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark,RegTime,LastLoginTime) VALUES (?,?,?,?,?,?,?,?,?,?,?,?," + clock + "," + clock + ")"
}

func registrationMessageInsertQuery() string {
	return "INSERT INTO wap_message(siteid,userid,nickname,title,content,touserid,issystem,addtime) VALUES (?,?,?,?,?,?,1," + visitSmallClockSQL("CURRENT_TIMESTAMP(6)") + ")"
}

func registrationFriendInsertQuery() string {
	return "INSERT INTO wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,`rank`,addtime,friendtype) VALUES (?,?,?,?,?,0," + visitDateTimeClockSQL("CURRENT_TIMESTAMP(6)") + ",5)"
}

func registrationWritePending(domain string) error {
	return fmt.Errorf("%w: %s", ErrRegistrationWritePending, domain)
}

// WapReg concatenates non-N literals, unlike the NVARCHAR existence queries.
// Decode SQL doubled quotes before the original CP936 assignment conversion.
func registrationQuotedText(raw string, maxUnits int) (string, error) {
	if !utf8.ValidString(raw) {
		return "", registrationWritePending("literal UTF8 transport")
	}
	tokens, literals, err := userVisitWriteTokens(legacy.TextFromString("'" + raw + "'"))
	if err != nil || len(tokens) != 1 || tokens[0].kind != "string" || len(literals) != 1 {
		return "", registrationWritePending("original single non-N literal syntax")
	}
	value, err := legacy.ClassSQLText(literals[0], maxUnits)
	if err != nil {
		return "", registrationWritePending("original CP936/assignment width/failed identity domain")
	}
	return value, nil
}

// Keep quoted SQL assignment separate from CLR Int64.Parse and unquoted TJ.
// Original SQL2008 observations (F04DB252) admit ASCII spaces after a sign and
// map empty/space/sign-only strings to zero; tabs, CR/LF and NULs are not space.
func registrationIntegerLiteral(raw string, bits int) (int64, error) {
	if bits != 16 && bits != 32 && bits != 64 {
		return 0, registrationWritePending("integer assignment type")
	}
	value, err := registrationQuotedText(raw, 0)
	if err != nil {
		return 0, err
	}
	return registrationIntegerAssignment(value, bits)
}

// value has already passed SQL literal unescaping and the non-N CP936 boundary.
func registrationIntegerAssignment(value string, bits int) (int64, error) {
	if bits != 16 && bits != 32 && bits != 64 {
		return 0, registrationWritePending("integer assignment type")
	}
	value = strings.TrimLeft(value, " ")
	negative := false
	if len(value) > 0 && (value[0] == '+' || value[0] == '-') {
		negative = value[0] == '-'
		value = value[1:]
	}
	value = strings.Trim(value, " ")
	if value == "" {
		return 0, nil
	}
	for i := range len(value) {
		if value[i] < '0' || value[i] > '9' {
			return 0, registrationWritePending("SQL integer literal grammar/failed identity domain")
		}
	}
	limit := (uint64(1) << (bits - 1)) - 1
	if negative {
		limit++
	}
	var magnitude uint64
	for i := range len(value) {
		digit := uint64(value[i] - '0')
		if magnitude > (limit-digit)/10 {
			return 0, registrationWritePending("SQL integer overflow/failed identity domain")
		}
		magnitude = magnitude*10 + digit
	}
	if negative {
		if magnitude == uint64(1)<<63 {
			return math.MinInt64, nil
		}
		return -int64(magnitude), nil
	}
	return int64(magnitude), nil
}

// This plans only the first command. It does not authorize a schema/session,
// execute SQL, choose an identity, or pre-run any welcome/referral command.
func planRegistrationUserInsert(in RegistrationInput) (registrationWritePlan, error) {
	if !utf8.ValidString(in.Password) || in.MaxPerPage < math.MinInt32 || in.MaxPerPage > math.MaxInt32 {
		return registrationWritePlan{}, registrationWritePending("password transport/INT page-size assignment")
	}
	fields := []struct {
		raw   string
		width int
	}{
		{in.Username, 50}, {in.Nickname, 16}, {in.Mobile, 15},
		{in.Email, 50}, {in.IP, 20}, {in.Remark, 50},
	}
	text := make([]string, len(fields))
	for i, field := range fields {
		value, err := registrationQuotedText(field.raw, field.width)
		if err != nil {
			return registrationWritePlan{}, err
		}
		text[i] = value
	}
	sex, err := registrationIntegerLiteral(in.Sex, 16)
	if err != nil {
		return registrationWritePlan{}, err
	}
	money := in.InitialMoney
	if in.InitialMoneyLiteral != nil {
		money, err = registrationIntegerLiteral(*in.InitialMoneyLiteral, 64)
		if err != nil {
			return registrationWritePlan{}, err
		}
	}
	// The original hashes the filtered password before constructing SQL. Do
	// not SQL-unescape it first or change the existing 16-character MD5 slice.
	password := legacy.MD5(in.Password)
	return registrationWritePlan{table: "user", query: registrationUserInsertQuery(), args: []any{
		in.SiteID, text[0], text[1], password, "02", sex, text[2], text[3],
		money, text[4], in.MaxPerPage, text[5],
	}}, nil
}

// Both WapReg system messages use this shape, but must be planned/executed
// at their original positions, after the user and any preceding writes commit.
func planRegistrationSystemMessage(siteID, senderID, recipientID int64, nickname, title, content string) (registrationWritePlan, error) {
	fields := []struct {
		raw   string
		width int
	}{{nickname, 50}, {title, 0}, {content, 0}}
	text := make([]string, len(fields))
	for i, field := range fields {
		value, err := registrationQuotedText(field.raw, field.width)
		if err != nil {
			return registrationWritePlan{}, err
		}
		text[i] = value
	}
	return registrationWritePlan{table: "wap_message", query: registrationMessageInsertQuery(), args: []any{
		siteID, senderID, text[0], text[1], text[2], recipientID,
	}}, nil
}

func planRegistrationFriendInsert(siteID, referrerID, newUserID int64, nickname string) (registrationWritePlan, error) {
	name, err := registrationQuotedText(nickname, 50)
	if err != nil {
		return registrationWritePlan{}, err
	}
	return registrationWritePlan{table: "wap_friends", query: registrationFriendInsertQuery(), args: []any{
		siteID, referrerID, newUserID, "", name,
	}}, nil
}
