package legacy

import (
	_ "embed"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"time"
)

//go:embed testdata/csharp_lunar.json.tables.json
var clrLunarTableJSON []byte

type clrLunarTables struct {
	Numbers map[string][]int32 `json:"numeric_tables"`
	Strings map[string][]Text  `json:"string_tables"`
}

var clrLunarData = func() clrLunarTables {
	var tables clrLunarTables
	if err := json.Unmarshal(clrLunarTableJSON, &tables); err != nil {
		panic("original Lunar table evidence is invalid")
	}
	for key, length := range map[string]int{"n": 151, "o": 12, "t": 24} {
		if len(tables.Numbers[key]) != length {
			panic("original Lunar numeric table is incomplete")
		}
	}
	for key, length := range map[string]int{"p": 10, "q": 12, "r": 12, "s": 24, "u": 11, "v": 11, "w": 5, "x": 12, "y": 12, "z": 101, "aa": 15, "ab": 12} {
		if len(tables.Strings[key]) != length {
			panic("original Lunar string table is incomplete")
		}
	}
	// These are the original fixed ASCII records, not a general CLR Regex port.
	for _, key := range []string{"z", "aa", "ab"} {
		for _, row := range tables.Strings[key] {
			if len(row) < 6 || (row[4] != ' ' && row[4] != '*') {
				panic("original Lunar festival record changed")
			}
			for _, c := range row[:4] {
				if c < '0' || c > '9' {
					panic("original Lunar festival digits changed")
				}
			}
		}
	}
	return tables
}()

var ErrCLRLunarIndex = errors.New("original Lunar array index out of range")

type CLRLunar struct {
	Year          Text `json:"lunarYearValue"`
	Month         Text `json:"lunarMonthValue"`
	Day           Text `json:"lunarDayValue"`
	GanZhi        Text `json:"lunarGanZhiValue"`
	Zodiac        Text `json:"lunarShengXiaoValue"`
	WeekText      Text `json:"weekValue"`
	WeekNumber    Text `json:"weekNumValue"`
	Festival      Text `json:"feteValue"`
	LunarFestival Text `json:"lunarFeteValue"`
	WeekFestival  Text `json:"wordFeteValue"`
}

func clrLunarString(table string, index int32) (Text, error) {
	values := clrLunarData.Strings[table]
	if index < 0 || int64(index) >= int64(len(values)) {
		return nil, ErrCLRLunarIndex
	}
	// A CLR getter returns an immutable string, not the embedded slice's storage.
	return append(Text{}, values[index]...), nil
}

func clrLunarNumber(table string, index int32) (int32, error) {
	values := clrLunarData.Numbers[table]
	if index < 0 || int64(index) >= int64(len(values)) {
		return 0, ErrCLRLunarIndex
	}
	return values[index], nil
}

// CLR DateTime subtraction uses civil ticks, NOT elapsed time across Shanghai
// DST/LMT transitions. TimeSpan.TotalDays multiplies ticks by this double.
func clrLunarBusinessTicks(date time.Time) (int64, error) {
	date = date.In(Shanghai())
	if date.Year() < 1 || date.Year() > 9999 {
		return 0, ErrLegacyDateRange
	}
	civil := time.Date(date.Year(), date.Month(), date.Day(), date.Hour(), date.Minute(), date.Second(), 0, time.UTC)
	return (civil.Unix()+62135596800)*10000000 + int64(date.Nanosecond()/100), nil
}

func CLRLunarTotalDays(date time.Time) (float64, error) {
	ticks, err := clrLunarBusinessTicks(date)
	if err != nil {
		return 0, err
	}
	return CLRLunarTotalDaysTicks(ticks)
}

// Ticks retain .NET civil DateTime values, including wall times inside historical
// Shanghai DST gaps that cannot be represented as a Go time.Time instant.
func CLRLunarTotalDaysTicks(ticks int64) (float64, error) {
	if ticks < 0 || ticks > 3155378975999999999 {
		return 0, ErrLegacyDateRange
	}
	const baseTicks int64 = 599292000000000000 // 1900-01-31, no timezone offset
	return float64(ticks-baseTicks) * 1.1574074074074074e-12, nil
}

func CLRLunarDayOffset(date time.Time) (int32, error) {
	days, err := CLRLunarTotalDays(date)
	if err != nil {
		return 0, err
	}
	return int32(math.RoundToEven(days)), nil
}

func clrLunarDateTime(ticks int64) time.Time {
	return time.Unix(ticks/10000000-62135596800, ticks%10000000*100).UTC()
}

func CLRLunarLeapMonth(year int32) (int32, error) {
	value, err := clrLunarNumber("n", year-1900)
	return value & 15, err
}

func CLRLunarLeapDays(year int32) (int32, error) {
	leap, err := CLRLunarLeapMonth(year)
	if err != nil || leap == 0 {
		return 0, err
	}
	value, err := clrLunarNumber("n", year-1900)
	if err != nil {
		return 0, err
	}
	if value&65536 != 0 {
		return 30, nil
	}
	return 29, nil
}

func CLRLunarYearDays(year int32) (int32, error) {
	value, err := clrLunarNumber("n", year-1900)
	if err != nil {
		return 0, err
	}
	days := int32(348)
	for bit := int32(32768); bit > 8; bit >>= 1 {
		if value&bit != 0 {
			days++
		}
	}
	leap, err := CLRLunarLeapDays(year)
	return days + leap, err
}

func CLRLunarMonthDays(year, month int32) (int32, error) {
	value, err := clrLunarNumber("n", year-1900)
	if err != nil {
		return 0, err
	}
	// CLR masks Int32 shift counts even for negative or oversized months.
	if value&(int32(65536)>>(uint32(month)&31)) != 0 {
		return 30, nil
	}
	return 29, nil
}

// solarDays takes a ZERO-based month. Do not replace this with DaysInMonth.
func CLRLunarSolarDays(year, month int32) (int32, error) {
	if month != 1 {
		return clrLunarNumber("o", month)
	}
	if year%4 == 0 && year%100 != 0 || year%400 == 0 {
		return 29, nil
	}
	return 28, nil
}

func clrLunarCycle(a, b int32) (Text, error) {
	stem, err := clrLunarString("p", a)
	if err != nil {
		return nil, err
	}
	branch, err := clrLunarString("q", b)
	if err != nil {
		return nil, err
	}
	return append(stem, branch...), nil
}

func CLRLunarCyclical(year int32) (Text, error) {
	return clrLunarCycle((year-4)%60%10, (year-4)%60%12)
}

func CLRLunarCyclicalMonthDay(number int32) (Text, error) {
	return clrLunarCycle(number%10, number%12)
}

func clrLunarYear(year int32) (Text, error) {
	digits := [4]int32{year / 1000, year % 1000 / 100, year % 100 / 10, year % 10}
	result := Text{}
	for _, digit := range digits {
		value, err := clrLunarString("v", digit)
		if err != nil {
			return nil, err
		}
		result = append(result, value...)
	}
	return result, nil
}

func clrLunarDay(day int32) (Text, error) {
	switch day {
	case 10:
		return TextFromString("\u521d\u5341"), nil
	case 20:
		return TextFromString("\u4e8c\u5341"), nil
	case 30:
		return TextFromString("\u4e09\u5341"), nil
	}
	prefix, err := clrLunarString("w", day/10)
	if err != nil {
		return nil, err
	}
	value, err := clrLunarString("u", day%10)
	if err != nil {
		return nil, err
	}
	return append(prefix, value...), nil
}

func clrLunarFestival(table string, month, day int32) Text {
	for _, row := range clrLunarData.Strings[table] {
		m, d := int32(row[0]-'0')*10+int32(row[1]-'0'), int32(row[2]-'0')*10+int32(row[3]-'0')
		if m == month && d == day {
			return append(Text{}, row[5:]...)
		}
	}
	return Text{}
}

func CLRLunarFete(month, day int32) Text      { return clrLunarFestival("z", month, day) }
func CLRLunarLunarFete(month, day int32) Text { return clrLunarFestival("aa", month, day) }

func CLRLunarWordFete(month, number, week int32) Text {
	for _, row := range clrLunarData.Strings["ab"] {
		m, n := int32(row[0]-'0')*10+int32(row[1]-'0'), int32(row[2]-'0')
		// Original compares Regex group TWO to both number and week; group
		// three's weekday is ignored. Preserve this bug rather than fixing it.
		if m == month && n == number && n == week {
			return append(Text{}, row[5:]...)
		}
	}
	return Text{}
}

func CLRLunarWeekDay(year, month, day int32) int32 {
	if month == 1 {
		month, year = 13, year-1
	} else if month == 2 {
		month, year = 14, year-1
	}
	value := (day + 2*month + 3*(month+1)/5 + year + year/4 - year/100 + year/400) % 7
	if value >= 0 && value <= 6 {
		return value + 1
	}
	return 0
}

func CLRLunarWeekNum(year, month, day int32) int32 {
	week := CLRLunarWeekDay(year, month, day)
	if week == 7 {
		week = 0
	}
	if day <= week {
		return 1
	}
	if (day-week)%7 != 0 {
		return (day-week)/7 + 2
	}
	return (day-week)/7 + 1
}

type clrLunarDateParts struct {
	year, month, day, monthCycle, dayCycle int32
	leap                                   bool
}

func clrLunarParts(ticks int64) (clrLunarDateParts, error) {
	daysFloat, err := CLRLunarTotalDaysTicks(ticks)
	if err != nil {
		return clrLunarDateParts{}, err
	}
	offset := int32(math.RoundToEven(daysFloat))
	year, days, monthCycle, dayCycle := int32(1900), int32(0), int32(14), offset+40
	for year < 2050 && offset > 0 {
		days, err = CLRLunarYearDays(year)
		if err != nil {
			return clrLunarDateParts{}, err
		}
		offset -= days
		monthCycle += 12
		year++
	}
	if offset < 0 {
		offset += days
		year--
		monthCycle -= 12
	}
	leapMonth, err := CLRLunarLeapMonth(year)
	if err != nil {
		return clrLunarDateParts{}, err
	}
	month, leap := int32(1), false
	for month < 13 && offset > 0 {
		if leapMonth > 0 && month == leapMonth+1 && !leap {
			month--
			leap = true
			days, err = CLRLunarLeapDays(year)
		} else {
			days, err = CLRLunarMonthDays(year, month)
		}
		if err != nil {
			return clrLunarDateParts{}, err
		}
		if leap && month == leapMonth+1 {
			leap = false
		}
		offset -= days
		if !leap {
			monthCycle++
		}
		month++
	}
	if offset == 0 && leapMonth > 0 && month == leapMonth+1 {
		if leap {
			leap = false
		} else {
			leap = true
			month--
			monthCycle--
		}
	}
	if offset < 0 {
		offset += days
		month--
		monthCycle--
	}
	return clrLunarDateParts{year, month, offset + 1, monthCycle, dayCycle, leap}, nil
}

func NewCLRLunar(date time.Time) (*CLRLunar, error) {
	ticks, err := clrLunarBusinessTicks(date)
	if err != nil {
		return nil, err
	}
	return NewCLRLunarTicks(ticks)
}

func NewCLRLunarTicks(ticks int64) (*CLRLunar, error) {
	parts, err := clrLunarParts(ticks)
	if err != nil {
		return nil, err
	}
	date := clrLunarDateTime(ticks)
	month, err := clrLunarString("y", parts.month-1)
	if err != nil {
		return nil, err
	}
	if parts.leap {
		month = append(TextFromString("\u95f0"), month...)
	}
	year, err := clrLunarYear(parts.year)
	if err != nil {
		return nil, err
	}
	day, err := clrLunarDay(parts.day)
	if err != nil {
		return nil, err
	}
	cycle, err := CLRLunarCyclical(parts.year)
	if err != nil {
		return nil, err
	}
	zodiac, err := clrLunarString("r", (parts.year-4)%60%12)
	if err != nil {
		return nil, err
	}
	week := CLRLunarWeekDay(int32(date.Year()), int32(date.Month()), int32(date.Day()))
	var weekText Text
	if week >= 1 && week <= 7 {
		weekText = TextFromString([]string{"\u4e00", "\u4e8c", "\u4e09", "\u56db", "\u4e94", "\u516d", "\u65e5"}[week-1])
	}
	return &CLRLunar{
		Year: year, Month: month, Day: day, GanZhi: cycle, Zodiac: zodiac, WeekText: weekText,
		WeekNumber: TextFromString(strconv.FormatInt(int64(CLRLunarWeekNum(int32(date.Year()), int32(date.Month()), int32(date.Day()))), 10)),
		Festival:   CLRLunarFete(int32(date.Month()), int32(date.Day())), LunarFestival: CLRLunarLunarFete(parts.month, parts.day),
		// Original constructor never calls WordFete or assigns wordFeteValue.
	}, nil
}

func (l *CLRLunar) Week() (Text, error) {
	if l == nil {
		return nil, ErrCLRNullString
	}
	if l.WeekText == nil {
		return nil, nil
	}
	return append(Text{}, l.WeekText...), nil
}

// Date recomputes from its argument and does not read or update the constructor's
// mutable properties. Its original month/day stem-branch counters are retained.
func (l *CLRLunar) Date(date time.Time) (Text, error) {
	if l == nil {
		return nil, ErrCLRNullString
	}
	ticks, err := clrLunarBusinessTicks(date)
	if err != nil {
		return nil, err
	}
	return l.DateTicks(ticks)
}

func (l *CLRLunar) DateTicks(ticks int64) (Text, error) {
	if l == nil {
		return nil, ErrCLRNullString
	}
	parts, err := clrLunarParts(ticks)
	if err != nil {
		return nil, err
	}
	year, err := clrLunarYear(parts.year)
	if err != nil {
		return nil, err
	}
	month, err := clrLunarString("y", parts.month-1)
	if err != nil {
		return nil, err
	}
	day, err := clrLunarDay(parts.day)
	if err != nil {
		return nil, err
	}
	zodiac, err := clrLunarString("r", (parts.year-4)%60%12)
	if err != nil {
		return nil, err
	}
	cycle, err := CLRLunarCyclical(parts.year)
	if err != nil {
		return nil, err
	}
	monthCycle, err := CLRLunarCyclicalMonthDay(parts.monthCycle)
	if err != nil {
		return nil, err
	}
	dayCycle, err := CLRLunarCyclicalMonthDay(parts.dayCycle)
	if err != nil {
		return nil, err
	}
	result := append(year, TextFromString("\u5e74")...)
	if parts.leap {
		result = append(result, TextFromString("\u95f0")...)
	}
	for _, value := range []Text{month, day, TextFromString("\u65e5 "), CLRLunarLunarFete(parts.month, parts.day), TextFromString("<br/>"), zodiac, TextFromString("\u5e74"), cycle, TextFromString("\u5e74"), monthCycle, TextFromString("\u6708"), dayCycle, TextFromString("\u65e5")} {
		result = append(result, value...)
	}
	return result, nil
}
