package repository

// TitleOrderPolicy separates exact engine-order comparison from the source SQL
// contract. SourceKeyOrder retains ORDER BY, but makes no promise for equal keys.
type TitleOrderPolicy uint8

const (
	TitleExactEngineOrder TitleOrderPolicy = iota
	TitleSourceKeyOrder
)

func (p TitleOrderPolicy) permitsEqualSourceKeys() bool {
	return p == TitleSourceKeyOrder
}
