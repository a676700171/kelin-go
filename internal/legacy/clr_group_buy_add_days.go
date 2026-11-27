package legacy

// CLRDateTimeAddWholeDays covers the Int32 argument produced by the original
// unchecked month count * 30. Framework AddDays preserves civil ticks and Kind;
// adding calendar months or a Go time.Duration would change those semantics.
func CLRDateTimeAddWholeDays(value CLRDateTimeValue, days int32) (CLRDateTimeValue, error) {
	if err := value.Validate(); err != nil {
		return CLRDateTimeValue{}, err
	}
	const ticksPerDay int64 = 864000000000
	const maxWholeDays = CLRDateTimeMaxTicks / ticksPerDay
	// Reject before multiplication: the full Int32 domain exceeds Int64 ticks.
	if int64(days) < -maxWholeDays || int64(days) > maxWholeDays {
		return CLRDateTimeValue{}, ErrLegacyDateRange
	}
	delta := int64(days) * ticksPerDay
	if delta < -value.Ticks || delta > CLRDateTimeMaxTicks-value.Ticks {
		return CLRDateTimeValue{}, ErrLegacyDateRange
	}
	return CLRDateTimeValue{Ticks: value.Ticks + delta, Kind: value.Kind}, nil
}
