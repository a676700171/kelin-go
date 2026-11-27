// NOT RUN. A read-only verifier; it never prints configuration values.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/config"
)

const originalCulture = "E:/kelin-go/.tools/nls-source/SortDefault.nls"
const originalCultureLine = `  culture_resource: "E:/kelin-go/.tools/nls-source/SortDefault.nls"`

type configProof struct {
	Schema           string `json:"schema"`
	SourceSHA256     string `json:"source_sha256"`
	DerivedSHA256    string `json:"derived_sha256"`
	DerivedCulture   string `json:"derived_culture"`
	ReversibleBytes  bool   `json:"reversible_bytes"`
	SingleFieldEqual bool   `json:"single_field_equal"`
	RuntimeVerified  bool   `json:"runtime_verified"`
}

func configSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func verifyDerivedConfig(data []byte, sourceSHA, culture string) (configProof, error) {
	var result configProof
	if !regexp.MustCompile(`^[0-9A-F]{64}$`).MatchString(sourceSHA) || len(data) > 4<<20 || !utf8.Valid(data) ||
		!regexp.MustCompile(`^D:/kelin-go-runtime/original-parity-rollback-bundle-[a-f0-9]{32}/readonly/culture\.bin$`).MatchString(culture) {
		return result, errors.New("CONFIG_INPUT_SCHEMA")
	}
	line := `  culture_resource: "` + culture + `"`
	matches := regexp.MustCompile(`(?m)^  culture_resource: "[^"\r\n]+"\r?$`).FindAll(data, -1)
	if len(matches) != 1 || string(bytes.TrimSuffix(matches[0], []byte{'\r'})) != line {
		return result, errors.New("CONFIG_SINGLE_SCALAR_SCOPE")
	}
	reconstructed := bytes.Replace(data, []byte(line), []byte(originalCultureLine), 1)
	if configSHA(reconstructed) != sourceSHA {
		return result, errors.New("CONFIG_NON_CULTURE_BYTES_CHANGED")
	}
	before, e1 := config.Decode(bytes.NewReader(reconstructed))
	after, e2 := config.Decode(bytes.NewReader(data))
	if e1 != nil || e2 != nil || before.Legacy.CultureResource != originalCulture || after.Legacy.CultureResource != culture {
		return result, errors.New("CONFIG_STRICT_DECODE")
	}
	before.Legacy.CultureResource, after.Legacy.CultureResource = "", ""
	if !reflect.DeepEqual(before, after) {
		return result, errors.New("CONFIG_OTHER_PARSED_FIELDS_CHANGED")
	}
	return configProof{Schema: "original-parity-config-proof-v1", SourceSHA256: sourceSHA, DerivedSHA256: configSHA(data), DerivedCulture: culture, ReversibleBytes: true, SingleFieldEqual: true}, nil
}

func runConfigCheck(path, sourceSHA, culture string, output io.Writer) error {
	if !filepath.IsAbs(path) {
		return errors.New("CONFIG_PATH_SCHEMA")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return errors.New("CONFIG_FILE_SCOPE")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.New("CONFIG_READ_FAILED")
	}
	proof, err := verifyDerivedConfig(data, sourceSHA, culture)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(proof)
}

func main() {
	path := flag.String("derived", "", "derived runtime YAML")
	sourceSHA := flag.String("source-sha256", "", "independently approved original config SHA256")
	culture := flag.String("culture", "", "the bundle culture path using forward slashes")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "CONFIG_POSITIONAL_ARGUMENTS")
		os.Exit(1)
	}
	if err := runConfigCheck(*path, *sourceSHA, *culture, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
