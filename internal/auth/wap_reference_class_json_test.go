package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

const referenceClassJSONOracleSHA256 = "AE286C5C84D8B9372D40560D9EFAD587A0D6C47B3B1342CD85FD4CE874002EF4"

type referenceClassJSONOracle struct {
	XMLName    xml.Name                   `xml:"homepage-json-oracle"`
	Version    string                     `xml:"version,attr"`
	Count      int                        `xml:"vector_count,attr"`
	ByteOrder  string                     `xml:"utf16_byte_order,attr"`
	Serializer string                     `xml:"serializer,attr"`
	Assembly   string                     `xml:"json_assembly"`
	Timezone   string                     `xml:"local_timezone"`
	Offset     int64                      `xml:"local_base_utc_offset_ticks"`
	DST        string                     `xml:"local_supports_dst"`
	Vectors    []referenceClassJSONVector `xml:"vector"`
}

type referenceClassJSONVector struct {
	Name   string                   `xml:"name,attr"`
	Input  referenceClassJSONInput  `xml:"input"`
	Output referenceClassJSONOutput `xml:"output"`
}

type referenceClassJSONInput struct {
	NullList string                  `xml:"null_list,attr"`
	Count    string                  `xml:"row_count,attr"`
	Rows     []referenceClassJSONRow `xml:"row"`
}

type referenceClassJSONRow struct {
	Index      string                       `xml:"index,attr"`
	Null       string                       `xml:"null,attr"`
	Properties []referenceClassJSONProperty `xml:"property"`
}

type referenceClassJSONProperty struct {
	Name   string `xml:"name,attr"`
	Type   string `xml:"type,attr"`
	Null   string `xml:"null,attr"`
	Kind   string `xml:"kind,attr"`
	Offset string `xml:"local_offset_ticks,attr"`
	Value  string `xml:",chardata"`
}

type referenceClassJSONOutput struct {
	Status    string                  `xml:"status,attr"`
	Units     int                     `xml:"utf16_code_units"`
	UTF16     referenceClassJSONBytes `xml:"utf16"`
	UTF8      referenceClassJSONBytes `xml:"utf8"`
	Exception string                  `xml:"exception_type"`
}

type referenceClassJSONBytes struct {
	Count  int    `xml:"bytes,attr"`
	SHA256 string `xml:"sha256,attr"`
	Value  string `xml:",chardata"`
}

func referenceClassJSONEvidence(t *testing.T) referenceClassJSONOracle {
	t.Helper()
	raw, err := os.ReadFile("testdata/reference_homepage_json_20261109.xml")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%X", sha256.Sum256(raw)) != referenceClassJSONOracleSHA256 {
		t.Fatal("original Newtonsoft JSON oracle fixture digest differs")
	}
	var evidence referenceClassJSONOracle
	if err := xml.Unmarshal(raw, &evidence); err != nil {
		t.Fatal(err)
	}
	if evidence.Version != "1" || evidence.Count != 131 || len(evidence.Vectors) != 131 ||
		evidence.ByteOrder != "little-endian" || evidence.Serializer != "JsonConvert.SerializeObject(object)" ||
		evidence.Assembly != "Newtonsoft.Json, Version=192.0.2.8, Culture=neutral, PublicKeyToken=30ad4fe6b2a6aeed" ||
		evidence.Timezone != "China Standard Time" || evidence.Offset != 288000000000 || evidence.DST != "false" {
		t.Fatal("original Newtonsoft oracle scope or environment differs")
	}
	seen := make(map[string]bool, len(evidence.Vectors))
	for _, vector := range evidence.Vectors {
		if vector.Name == "" || seen[vector.Name] || vector.Output.Status != "serialized" || vector.Output.Exception != "" {
			t.Fatal("duplicate, unnamed or unsuccessful original vector", vector.Name)
		}
		seen[vector.Name] = true
	}
	return evidence
}

func referenceClassJSONDecodeText(t *testing.T, encoded string) legacy.Text {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(raw)%2 != 0 {
		t.Fatal("invalid original UTF16 payload", err)
	}
	// No string/UTF8 intermediate: empty strings and lone surrogates survive.
	text := make(legacy.Text, len(raw)/2)
	for index := range text {
		text[index] = binary.LittleEndian.Uint16(raw[index*2:])
	}
	return text
}

func referenceClassJSONDecodeBytes(t *testing.T, payload referenceClassJSONBytes) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(payload.Value))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != payload.Count || fmt.Sprintf("%X", sha256.Sum256(raw)) != payload.SHA256 {
		t.Fatal("original encoded output length or digest differs")
	}
	return raw
}

func referenceClassJSONTimeFromTicks(t *testing.T, ticks int64, location *time.Location) time.Time {
	t.Helper()
	if ticks < 0 || ticks > 3155378975999999999 {
		t.Fatal("invalid original DateTime ticks", ticks)
	}
	const dayTicks int64 = 864000000000
	day := time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(ticks/dayTicks))
	remaining := ticks % dayTicks
	hour := remaining / 36000000000
	remaining %= 36000000000
	minute := remaining / 600000000
	remaining %= 600000000
	second := remaining / 10000000
	nanosecond := (remaining % 10000000) * 100
	return time.Date(day.Year(), day.Month(), day.Day(), int(hour), int(minute), int(second), int(nanosecond), location)
}

func referenceClassJSONRows(t *testing.T, input referenceClassJSONInput) (*WAPClassList, map[*WAPClassModel]legacy.CLRDateTimeValue) {
	t.Helper()
	dates := make(map[*WAPClassModel]legacy.CLRDateTimeValue)
	if input.NullList == "true" {
		if input.Count != "" || len(input.Rows) != 0 {
			t.Fatal("null original list has row metadata")
		}
		return nil, dates
	}
	if input.NullList != "false" || input.Count != strconv.Itoa(len(input.Rows)) {
		t.Fatal("original list shape differs")
	}
	modelType := reflect.TypeOf(WAPClassModel{})
	fields := make(map[string]int, modelType.NumField())
	for index := 0; index < modelType.NumField(); index++ {
		name := modelType.Field(index).Tag.Get("legacy")
		if name == "" {
			t.Fatal("model field lacks its original property name")
		}
		if _, exists := fields[name]; exists {
			t.Fatal("model has duplicate original property names", name)
		}
		fields[name] = index
	}
	if len(fields) != 30 {
		t.Fatal("expected all 30 original model properties")
	}
	rows := &WAPClassList{Rows: make([]*WAPClassModel, len(input.Rows))}
	for index, original := range input.Rows {
		if original.Index != strconv.Itoa(index) {
			t.Fatal("original row order differs")
		}
		if original.Null == "true" {
			if len(original.Properties) != 0 {
				t.Fatal("null original row has properties")
			}
			continue
		}
		if original.Null != "false" || len(original.Properties) != 30 {
			t.Fatal("original row property coverage differs")
		}
		model := &WAPClassModel{}
		value := reflect.ValueOf(model).Elem()
		seen := make(map[string]bool, 30)
		for _, property := range original.Properties {
			fieldIndex, exists := fields[property.Name]
			if !exists || seen[property.Name] {
				t.Fatal("unknown or duplicate original property", property.Name)
			}
			seen[property.Name] = true
			field := value.Field(fieldIndex)
			switch property.Type {
			case "System.Int64":
				if field.Kind() != reflect.Int64 || property.Null != "" || property.Kind != "" || property.Offset != "" {
					t.Fatal("original integer field type differs", property.Name)
				}
				number, err := strconv.ParseInt(strings.TrimSpace(property.Value), 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				field.SetInt(number)
			case "System.String":
				if field.Type() != reflect.TypeOf(legacy.Text(nil)) || property.Kind != "" || property.Offset != "" {
					t.Fatal("original string field type differs", property.Name)
				}
				if property.Null == "true" {
					if strings.TrimSpace(property.Value) != "" {
						t.Fatal("null original string has bytes", property.Name)
					}
					field.SetZero()
				} else if property.Null == "false" {
					field.Set(reflect.ValueOf(referenceClassJSONDecodeText(t, property.Value)))
				} else {
					t.Fatal("original string lacks its null flag", property.Name)
				}
			case "System.DateTime":
				if property.Name != "creatdate" || field.Type() != reflect.TypeOf(time.Time{}) || property.Null != "" || property.Offset != "288000000000" {
					t.Fatal("original DateTime field type or timezone differs")
				}
				kinds := map[string]int32{"Unspecified": 0, "Utc": 1, "Local": 2}
				kind, exists := kinds[property.Kind]
				if !exists {
					t.Fatal("unknown original DateTimeKind", property.Kind)
				}
				ticks, err := strconv.ParseInt(strings.TrimSpace(property.Value), 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				date := legacy.CLRDateTimeValue{Ticks: ticks, Kind: kind}
				if err := date.Validate(); err != nil {
					t.Fatal(err)
				}
				dates[model] = date
				// Typed CLR ticks/kind stay in dates; a Go Location never determines Kind.
				field.Set(reflect.ValueOf(referenceClassJSONTimeFromTicks(t, ticks, time.UTC)))
			default:
				t.Fatal("unsupported original property type", property.Type)
			}
		}
		if len(seen) != len(fields) {
			t.Fatal("original row did not bind every model field")
		}
		if _, exists := dates[model]; !exists {
			t.Fatal("original row lacks typed DateTime input")
		}
		rows.Rows[index] = model
	}
	return rows, dates
}

func referenceClassJSONCheckOutput(t *testing.T, got legacy.Text, output referenceClassJSONOutput) {
	t.Helper()
	wantRaw := referenceClassJSONDecodeBytes(t, output.UTF16)
	want := referenceClassJSONDecodeText(t, output.UTF16.Value)
	if len(wantRaw) != output.Units*2 || len(want) != output.Units {
		t.Fatal("original output UTF16 unit count differs")
	}
	if !slices.Equal(got, want) {
		index := 0
		for index < len(got) && index < len(want) && got[index] == want[index] {
			index++
		}
		t.Fatalf("original JSON UTF16 differs at unit %d: got %d units, want %d", index, len(got), len(want))
	}
	// This is the actual Text/HTTP UTF8 encoding boundary, checked against CLR bytes.
	wantUTF8 := referenceClassJSONDecodeBytes(t, output.UTF8)
	if !bytes.Equal([]byte(got.String()), wantUTF8) {
		t.Fatal("original Framework UTF8 response bytes differ")
	}
}

func TestWAPReferenceClassJSONOriginalVectors(t *testing.T) {
	evidence := referenceClassJSONEvidence(t)
	for _, vector := range evidence.Vectors {
		t.Run(vector.Name, func(t *testing.T) {
			rows, dates := referenceClassJSONRows(t, vector.Input)
			before, _ := referenceClassJSONRows(t, vector.Input)
			calls := make(map[*WAPClassModel]int, len(dates))
			got, err := serializeWAPReferenceClassListJSON(rows, func(model *WAPClassModel) (legacy.CLRDateTimeValue, error) {
				date, exists := dates[model]
				if !exists {
					return legacy.CLRDateTimeValue{}, fmt.Errorf("serializer requested an unknown model's date")
				}
				calls[model]++
				return date, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			referenceClassJSONCheckOutput(t, got, vector.Output)
			for model := range dates {
				if calls[model] != 1 {
					t.Fatal("serializer did not read each original DateTime once")
				}
			}
			if !reflect.DeepEqual(rows, before) {
				t.Fatal("serialization mutated the original list or model fields")
			}
		})
	}
}

func TestWAPReferenceClassJSONPublicConstructorsAndChildProjection(t *testing.T) {
	evidence := referenceClassJSONEvidence(t)
	vectors := make(map[string]referenceClassJSONVector, len(evidence.Vectors))
	for _, vector := range evidence.Vectors {
		vectors[vector.Name] = vector
	}
	cases := []struct {
		name   string
		vector string
		rows   *WAPClassList
	}{
		{"class-constructor", "default-row", &WAPClassList{Rows: []*WAPClassModel{NewWAPClassModel()}}},
		{"homepage-class-constructor", "default-row", &WAPClassList{Rows: []*WAPClassModel{NewWAPHomepageState().Class}}},
		{"homepage-empty-children", "empty-list", NewWAPHomepageState().Children},
		{"null-child-list", "null-list", WAPClassListFromRows(nil)},
		{"empty-child-list", "empty-list", WAPClassListFromRows([]*WAPClassModel{})},
		{"null-child-model", "null-row", WAPClassListFromRows([]*WAPClassModel{WAPClassModelFromInfo(nil)})},
		{"empty-child-projection", "text-empty", WAPClassListFromRows([]*WAPClassModel{WAPClassModelFromInfo(&ClassInfo{Created: NewWAPClassModel().Created})})},
	}
	dateVector, exists := vectors["date-unspecified-fractional-second"]
	if !exists {
		t.Fatal("missing public Unspecified DateTime original vector")
	}
	_, dates := referenceClassJSONRows(t, dateVector.Input)
	if len(dates) != 1 {
		t.Fatal("public Unspecified DateTime vector has an unexpected shape")
	}
	for _, date := range dates {
		if date.Kind != 0 {
			t.Fatal("public DateTime expectation is not Unspecified")
		}
		model := NewWAPClassModel()
		model.Created = referenceClassJSONTimeFromTicks(t, date.Ticks, legacy.Shanghai()).In(time.UTC)
		cases = append(cases, struct {
			name   string
			vector string
			rows   *WAPClassList
		}{"unspecified-business-time-with-utc-location", dateVector.Name, &WAPClassList{Rows: []*WAPClassModel{model}}})
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			vector, exists := vectors[test.vector]
			if !exists {
				t.Fatal("missing public path original expectation", test.vector)
			}
			got, err := SerializeWAPReferenceClassListJSON(test.rows)
			if err != nil {
				t.Fatal(err)
			}
			referenceClassJSONCheckOutput(t, got, vector.Output)
		})
	}
}
