package repository

import (
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

func nativeMessageSourceCondition(q NativeMemberMessageQuery) (legacy.Text, legacy.Text, error) {
	if !nativeMessageScopeValid(q.Scope) || q.Key == nil {
		return nil, nil, auth.ErrNativeMemberMessage
	}
	text := " siteid= " + strconv.FormatInt(q.Scope.SiteID, 10) + " and touserid=" + strconv.FormatInt(q.Scope.UserID, 10)
	if q.Outbox {
		text += " and isnew=2 "
	} else {
		text += " and isnew < 2 "
	}
	if q.System != nil {
		text += " and issystem = " + strconv.FormatInt(*q.System, 10)
	}
	base := legacy.TextFromString(text)
	condition := slices.Clone(base)
	if len(q.Key.Trim()) > 0 {
		condition = append(condition, legacy.TextFromString(" and  title like '%")...)
		condition = append(condition, q.Key...)
		condition = append(condition, legacy.TextFromString("%' ")...)
	}
	return condition, base, nil
}

// SqlClient infers the source VarChar parameter's byte size, then the original
// procedure receives varchar(1000). A split CP936 character is not admitted.
func nativeMessageProcedureCondition(value legacy.Text) (legacy.Text, error) {
	if value == nil {
		return nil, auth.ErrNativeMemberMessage
	}
	wire, e := legacy.EncodeSQLVarCharCP936(value)
	if e != nil {
		return nil, e
	}
	if len(wire) > 1000 {
		end := 0
		for end < 1000 {
			width := 1
			if wire[end] >= 0x81 && wire[end] <= 0xfe {
				width = 2
			}
			if end+width > 1000 {
				break
			}
			end += width
		}
		wire = wire[:end]
	}
	return legacy.DecodeBytes(wire, "cp936")
}

func nativeMessageConditionLiteral(condition, base legacy.Text) (legacy.Text, error) {
	prefix := append(slices.Clone(base), legacy.TextFromString(" and  title like '")...)
	if len(condition) < len(prefix) || !slices.Equal(condition[:len(prefix)], prefix) {
		return nil, auth.ErrNativeMemberMessage
	}
	value := legacy.Text{}
	for i := len(prefix); i < len(condition); i++ {
		if condition[i] != '\'' {
			value = append(value, condition[i])
			continue
		}
		if i+1 < len(condition) && condition[i+1] == '\'' {
			value = append(value, '\'')
			i++
			continue
		}
		if len(condition[i+1:].Trim()) != 0 {
			return nil, auth.ErrNativeMemberMessage
		}
		return value, nil
	}
	// This is the actual narrowly reproduced unclosed string-literal branch,
	// not a guessed CLR exception or a fallback pattern.
	return nil, &WAPBBSListSQLError{Number: 105}
}

func nativeMessageTitlePattern(q NativeMemberMessageQuery, procedure bool) (*sql80resources.PatternBundle, sql80resources.SQLText, error) {
	var pattern sql80resources.SQLText
	condition, base, e := nativeMessageSourceCondition(q)
	if e != nil {
		return nil, pattern, e
	}
	if len(q.Key.Trim()) == 0 {
		return nil, pattern, auth.ErrNativeMemberMessage
	}
	if procedure {
		condition, e = nativeMessageProcedureCondition(condition)
		if e != nil {
			return nil, pattern, e
		}
	}
	literal, e := nativeMessageConditionLiteral(condition, base)
	if e != nil {
		return nil, pattern, e
	}
	// Count CommandText is Unicode, but its pattern is a non-N SQL literal.
	// List first converts its WHOLE VarChar WHERE, then the same non-N literal.
	pattern.Units, e = legacy.SQLVarCharCP936(literal)
	if e != nil {
		return nil, pattern, e
	}
	bundle, e := sql80resources.OriginalPatternBundle()
	if e != nil {
		return nil, pattern, fmt.Errorf("%w: message title pattern resource: %w", auth.ErrNativeMemberMessage, e)
	}
	return bundle, pattern, nil
}

func nativeMessageTitleMatches(cell sql.NullString, bundle *sql80resources.PatternBundle, pattern sql80resources.SQLText) (bool, error) {
	if bundle == nil {
		return false, auth.ErrNativeMemberMessage
	}
	subject := sql80resources.SQLText{Null: !cell.Valid}
	if cell.Valid {
		if !utf8.ValidString(cell.String) {
			return false, auth.ErrNativeMemberMessage
		}
		subject.Units = legacy.TextFromString(cell.String)
	}
	truth, e := bundle.Like(subject, pattern)
	if e != nil {
		return false, fmt.Errorf("%w: message title pattern execution: %w", auth.ErrNativeMemberMessage, e)
	}
	if truth != sql80resources.SQLTrue && truth != sql80resources.SQLFalse && truth != sql80resources.SQLUnknown {
		return false, auth.ErrNativeMemberMessage
	}
	return truth == sql80resources.SQLTrue, nil
}
