package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"

	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type wapRegistrationCommandPlan struct {
	kind                              string
	insert                            registrationWritePlan
	siteID, userID, money, experience int64
	code                              string
}

type wapRegistrationCommandParser struct {
	userVisitWriteParser
	err error
}

func (p *wapRegistrationCommandParser) reject(edge string) {
	if p.err == nil {
		p.err = registrationWritePending("raw WapReg command " + edge)
	}
}

func (p *wapRegistrationCommandParser) expect(token string) {
	if p.err == nil && !p.take(token) {
		p.reject("expected " + token)
	}
}

func (p *wapRegistrationCommandParser) column(name string) {
	if p.err == nil && p.ident() != name {
		p.reject("column " + name)
	}
}

func (p *wapRegistrationCommandParser) columns(names ...string) {
	p.expect("(")
	for i, name := range names {
		if i != 0 {
			p.expect(",")
		}
		p.column(name)
	}
	p.expect(")")
	p.expect("values")
	p.expect("(")
}

func (p *wapRegistrationCommandParser) literal() legacy.Text {
	if p.err != nil {
		return nil
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
		p.reject("single non-N literal")
		return nil
	}
	i, _ := strconv.Atoi(p.tokens[p.pos].text)
	p.pos++
	return p.literals[i]
}

func (p *wapRegistrationCommandParser) text(width int) string {
	raw := p.literal()
	if p.err != nil {
		return ""
	}
	value, err := legacy.ClassSQLText(raw, width)
	if err != nil {
		p.reject("CP936/assignment width domain")
	}
	return value
}

func (p *wapRegistrationCommandParser) quotedInteger(bits int) int64 {
	value := p.text(0)
	if p.err != nil {
		return 0
	}
	n, err := registrationIntegerAssignment(value, bits)
	if err != nil {
		p.err = err
	}
	return n
}

func (p *wapRegistrationCommandParser) integer() int64 {
	if p.err != nil {
		return 0
	}
	sign := ""
	if p.take("-") {
		sign = "-"
	} else {
		p.take("+")
	}
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "integer" {
		p.reject("unquoted integer")
		return 0
	}
	digits := p.tokens[p.pos].text
	p.pos++
	for _, c := range digits {
		if c < '0' || c > '9' {
			p.reject("unquoted integer digits")
			return 0
		}
	}
	n, err := strconv.ParseInt(sign+digits, 10, 64)
	if err != nil {
		p.reject("unquoted integer range")
	}
	return n
}

func (p *wapRegistrationCommandParser) fixedInteger(value int64) {
	if p.integer() != value {
		p.reject("fixed integer")
	}
}

// Only SQL shapes emitted by WriteWAPRegistration are planned. Literal units
// stay UTF-16 until SQL's non-N conversion; the password is already hashed.
func planWAPRegistrationCommand(source legacy.Text, scalar bool) (out wapRegistrationCommandPlan, err error) {
	if scalar {
		suffix := legacy.TextFromString(";select @@IDENTITY")
		if len(source) < len(suffix) || !slices.Equal(source[len(source)-len(suffix):], suffix) {
			return out, registrationWritePending("raw WapReg identity batch shape")
		}
		source = source[:len(source)-len(suffix)]
	}
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return out, fmt.Errorf("%w: raw WapReg tokens: %w", ErrRegistrationWritePending, err)
	}
	p := wapRegistrationCommandParser{userVisitWriteParser: userVisitWriteParser{
		visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals,
	}}
	if p.take("insert") {
		p.expect("into")
		table := p.ident()
		if scalar && table != "user" || !scalar && table == "user" {
			return out, registrationWritePending("raw WapReg executor mode")
		}
		out.kind, out.insert.table = table, table
		switch table {
		case "user":
			p.columns("siteid", "username", "nickname", "password", "managerlvl", "sex", "mobile", "email", "money", "lastloginip", "maxperpage_content", "remark")
			args := []any{p.integer()}
			for _, width := range []int{50, 16, 20, 2} {
				p.expect(",")
				args = append(args, p.text(width))
			}
			if args[4] != "02" {
				p.reject("manager level")
			}
			p.expect(",")
			args = append(args, p.quotedInteger(16))
			for _, width := range []int{15, 50} {
				p.expect(",")
				args = append(args, p.text(width))
			}
			p.expect(",")
			args = append(args, p.quotedInteger(64))
			p.expect(",")
			args = append(args, p.text(20))
			p.expect(",")
			args = append(args, p.quotedInteger(32))
			p.expect(",")
			args = append(args, p.text(50))
			out.insert.query, out.insert.args = registrationUserInsertQuery(), args
		case "wap_message":
			p.columns("siteid", "userid", "nickname", "title", "content", "touserid", "issystem")
			args := []any{p.integer()}
			p.expect(",")
			args = append(args, p.integer())
			for _, width := range []int{50, 0, 0} {
				p.expect(",")
				args = append(args, p.text(width))
			}
			p.expect(",")
			args = append(args, p.integer())
			p.expect(",")
			p.fixedInteger(1)
			out.insert.query, out.insert.args = registrationMessageInsertQuery(), args
		case "wap_friends":
			p.columns("siteid", "userid", "frienduserid", "friendusername", "friendnickname", "rank", "addtime", "friendtype")
			args := []any{p.integer()}
			for range 2 {
				p.expect(",")
				args = append(args, p.integer())
			}
			p.expect(",")
			empty := p.text(50)
			if empty != "" {
				p.reject("friend username")
			}
			p.expect(",")
			args = append(args, empty, p.text(50))
			p.expect(",")
			p.fixedInteger(0)
			p.expect(",")
			p.expect("getdate")
			p.expect("(")
			p.expect(")")
			p.expect(",")
			p.fixedInteger(5)
			out.insert.query, out.insert.args = registrationFriendInsertQuery(), args
		default:
			p.reject("INSERT table")
		}
		p.expect(")")
	} else if p.take("update") && !scalar {
		table := p.ident()
		p.expect("set")
		switch table {
		case "user":
			out.kind = "reward"
			p.column("money")
			p.expect("=")
			p.column("money")
			p.expect("+")
			out.money = p.integer()
			p.expect(",")
			p.column("expr")
			p.expect("=")
			p.column("expr")
			p.expect("+")
			out.experience = p.integer()
			p.expect("where")
			p.column("userid")
			p.expect("=")
			out.userID = p.integer()
		case "user_regcode":
			out.kind = "invite"
			p.column("userid")
			p.expect("=")
			out.userID = p.integer()
			p.expect("where")
			p.column("siteid")
			p.expect("=")
			out.siteID = p.integer()
			p.expect("and")
			p.column("regcode")
			p.expect("=")
			out.code = p.text(0)
		default:
			p.reject("UPDATE table")
		}
	} else {
		p.reject("statement")
	}
	if p.pos != len(p.tokens) {
		p.reject("trailing expression/batch")
	}
	if p.err != nil {
		return wapRegistrationCommandPlan{}, p.err
	}
	return out, nil
}

// Admission must prove the complete selected registration path before its
// first INSERT, without evaluating future business values. It is not optional.
// Each call executes just the reached original command on this captured owner.
// Admission borrows source and must not mutate it or execute the command itself.
type WAPRegistrationCommandAdmission func(context.Context, *WAPBLLConnection, *sql.Conn, bool, legacy.Text) error

func (c *WAPBLLConnection) ExecuteWAPRegistrationAdmitted(ctx context.Context, command int32, source legacy.Text, scalar bool, admit WAPRegistrationCommandAdmission) (any, error) {
	if c == nil || command != 1 || admit == nil {
		return nil, registrationWritePending("raw WapReg command owner/type/admission")
	}
	if c.Users.DB == nil || !database.RegistrationUsesBoundedIO(c.Users.DB) {
		return nil, registrationWritePending("raw WapReg bounded connector")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := c.Users.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return executeWAPRegistrationCommand(ctx, conn, source, scalar, func() error {
		return admit(ctx, c, conn, scalar, source)
	})
}

func executeWAPRegistrationCommand(ctx context.Context, conn *sql.Conn, source legacy.Text, scalar bool, admit func() error) (any, error) {
	if conn == nil || admit == nil {
		return nil, registrationWritePending("raw WapReg held connection/admission")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	plan, err := planWAPRegistrationCommand(source, scalar)
	if err != nil {
		return nil, err
	}
	if err := admit(); err != nil {
		return nil, err
	}
	switch plan.kind {
	case "user":
		result, err := executeRegistrationUserCommand(ctx, conn, plan.insert)
		if err != nil {
			return nil, err
		}
		if result.Commit != registrationUserCommitConfirmed {
			return nil, errRegistrationUserCommitUnknown
		}
		// Only the trigger-free admitted BIGINT identity domain is reached here.
		// Retain SqlClient's boxed Decimal instead of returning a bare Go int64.
		return legacy.ParseDecimal(strconv.FormatInt(result.Identity, 10))
	case "wap_message", "wap_friends":
		return nil, executeRegistrationContinuationInsert(ctx, conn, plan.insert)
	case "reward":
		return nil, executeRegistrationReward(ctx, conn, plan.userID, plan.money, plan.experience)
	case "invite":
		if plan.userID <= 0 {
			return nil, registrationWritePending("registration invitation connection/identity")
		}
		return nil, executeRegistrationInvitationValue(ctx, conn, plan.siteID, plan.userID, plan.code)
	default:
		return nil, registrationWritePending("raw WapReg command dispatch")
	}
}
