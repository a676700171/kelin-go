package legacy

import (
	_ "embed"
	"errors"
)

//go:embed testdata/cp936_sql_encode.bin
var sqlCP936Encoder []byte

// EncodeSQLVarCharCP936 reproduces SqlClient's legacy CP936 VarChar bytes.
// The CLR best-fit table is not the inverse of the CP936 decoder. Its unit-wise
// composition was verified against actual SQL Server parameters for the entire
// UTF-16 range and mixed/surrogate sequences. No OS encoding APIs are required.
func EncodeSQLVarCharCP936(value Text) ([]byte, error) {
	if len(sqlCP936Encoder) != 65536*3 {
		return nil, errors.New("verified SQL CP936 encoder table is incomplete")
	}
	encoded := make([]byte, 0, len(value))
	for _, unit := range value {
		offset := int(unit) * 3
		width := int(sqlCP936Encoder[offset])
		if width < 1 || width > 2 {
			return nil, errors.New("verified SQL CP936 encoder cell is invalid")
		}
		encoded = append(encoded, sqlCP936Encoder[offset+1:offset+1+width]...)
	}
	return encoded, nil
}

// SQLVarCharCP936 applies only the old parameter's code-page roundtrip. The
// resulting Unicode value can be bound to MySQL; SQL collation is a separate,
// unresolved compatibility boundary, not an excuse to normalize the username.
func SQLVarCharCP936(value Text) (Text, error) {
	encoded, err := EncodeSQLVarCharCP936(value)
	if err != nil {
		return nil, err
	}
	return DecodeBytes(encoded, "cp936")
}
