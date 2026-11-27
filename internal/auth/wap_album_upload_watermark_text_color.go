package auth

import "kelin-go/internal/legacy"

// Default color callbacks are local to one AddWater invocation, never shared
// across concurrent requests. Keep supplied callbacks, including partial pairs.
func AddWAPAlbumWatermarkTextWithColor(source, target, text, logo legacy.Text, size int64, color legacy.Text, p WAPAlbumWatermarkTextSteps, colorSteps legacy.WAPWatermarkColorSteps) error {
	if p.NewColorConverter == nil && p.ConvertColor == nil {
		var converter *legacy.WAPWatermarkColorConverter
		p.NewColorConverter = func() error {
			converter = legacy.NewWAPWatermarkColorConverter(colorSteps)
			return nil
		}
		p.ConvertColor = func(value legacy.Text) (uint32, error) {
			return converter.ConvertFromString(value)
		}
	}
	return AddWAPAlbumWatermarkText(source, target, text, logo, size, color, p)
}
