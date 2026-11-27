package legacy

import "time"

// CLRVisitWeek accepts the original GregorianCalendar FirstDay/Monday call.
// The input already contains civil ticks; Kind is not a timezone conversion.
func CLRVisitWeek(value CLRDateTimeValue, rule, firstDay int32) (int32, error) {
	if rule != 0 || firstDay != 1 {
		return 0, ErrCLRVisitFormatPending
	}
	date, err := visitCivilTime(value)
	if err != nil {
		return 0, err
	}
	jan1 := time.Date(date.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	return int32((date.YearDay()-1+(int(jan1.Weekday())+6)%7)/7 + 1), nil
}
