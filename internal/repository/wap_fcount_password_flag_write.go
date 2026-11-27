package repository

import "kelin-go/internal/legacy"

// CheckUserView constructs the full non-N value before UpdateSQL. Preserve that
// assignment, including old/duplicate CPASS markers; do not append in the DAL.
func planFcountPasswordFlagWrite(source legacy.Text) (userVisitWritePlan, error) {
	tokens, literals, err := userVisitWriteTokens(source)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "fcount" || !p.take("set") || p.ident() != "submoneyflag" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("password fcount flag assignment shape")
	}
	flag, err := p.literalWithByteLimit(0)
	if err != nil {
		return userVisitWritePlan{}, err
	}
	if !p.take("where") || p.ident() != "fip" || !p.take("=") {
		return userVisitWritePlan{}, userVisitStoragePending("password fcount flag fip predicate")
	}
	ip, err := p.literal()
	if err != nil {
		return userVisitWritePlan{}, err
	}
	key, err := userVisitIPKey(legacy.TextFromString(ip))
	if err != nil {
		return userVisitWritePlan{}, err
	}
	args := []any{flag}
	for _, column := range []string{"fuserid", "userid"} {
		if !p.take("and") || p.ident() != column || !p.take("=") {
			return userVisitWritePlan{}, userVisitStoragePending("password fcount flag numeric predicate order")
		}
		value, err := p.number()
		if err != nil {
			return userVisitWritePlan{}, err
		}
		args = append(args, value)
	}
	if p.pos != len(tokens) {
		return userVisitWritePlan{}, userVisitStoragePending("password fcount flag trailing expression/batch")
	}
	args = append(args, key)
	// This is the same guarded atomic ASCII predicate as the witnessed online
	// fcount writer; unsupported stored keys abort the complete InnoDB statement.
	query := "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE CASE WHEN `fuserid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) THEN" +
		" CASE WHEN `fip` IS NULL THEN 0" +
		" WHEN CHAR_LENGTH(`fip`)<=200 AND NOT REGEXP_LIKE(`fip`,'[^-a-zA-Z0-9._@ :]','c')" +
		" THEN CAST(LOWER(RTRIM(`fip`)) AS BINARY)=CAST(? AS BINARY)" +
		" ELSE CAST(JSON_EXTRACT(CONCAT('KELIN_FCOUNT_COMPARISON_PENDING:',`fip`),'$') AS SIGNED) END ELSE 0 END"
	return userVisitWritePlan{table: "fcount", query: query, args: args}, nil
}
