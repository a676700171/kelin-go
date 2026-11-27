package frontend

import (
	"errors"
	"html/template"
	"io"
)

// These are transient ORIGINAL conversion inputs, never a response or trusted
// HTML capability. The backend must pass the entire emitted body through the
// real ToWML provider and then the existing native DOM/value projection.
type NativeGamesDirectorySourceSlots struct{ Introduce, AdTop, AdDown, DownTip string }

func NativeGamesDirectoryConversionSource(w io.Writer, view NativeGamesDirectoryView, slots NativeGamesDirectorySourceSlots) error {
	if view.Outcome != NativeGamesDirectoryReady || view.ConvertedBody != nil || view.Introduce != nil || view.AdTop != nil || view.AdDown != nil || view.DownTip != nil || view.OriginalError != nil {
		return errors.New("games conversion source requires the actual ready original DTO before conversion")
	}
	if err := ValidateNativeGamesDirectoryView(view); err != nil {
		return err
	}
	layout, err := newPageLayout(view.PageContext, view.ClassName)
	if err != nil {
		return err
	}
	data := nativeGamesDirectoryTemplateData{NativeGamesDirectoryView: view, Layout: layout, Ready: true,
		IntroduceHTML: template.HTML(slots.Introduce), AdTopHTML: template.HTML(slots.AdTop), AdDownHTML: template.HTML(slots.AdDown), DownTipHTML: template.HTML(slots.DownTip)}
	for i, definition := range nativeGamesDirectoryDefinitions {
		row := view.Rows[i]
		display := nativeGamesDirectoryDisplayRow{NativeGamesDirectoryRow: row,
			RowClass: definition.rowClass, Description: definition.description, LinkSuffix: definition.linkSuffix,
			CountLabel: definition.countLabel, CountSuffix: definition.countSuffix, AmountLabel: definition.amountLabel, AmountSuffix: definition.amountSuffix,
			PrimaryDisplay: nativeGamesDirectoryDisplayLink{row.Primary, definition.label}, HasMetrics: definition.key != "clan", DescriptionBreak: definition.key != "clan"}
		for j, label := range definition.extraLabels {
			display.ExtraDisplay = append(display.ExtraDisplay, nativeGamesDirectoryDisplayLink{row.Extra[j], label})
		}
		data.DisplayRows = append(data.DisplayRows, display)
	}
	data.ParentDisplay = nativeGamesDirectoryDisplayLink{view.ReturnParent, "\u8fd4\u56de\u4e0a\u7ea7"}
	data.HomeDisplay = nativeGamesDirectoryDisplayLink{view.ReturnHome, "\u8fd4\u56de\u9996\u9875"}
	// Execute only a request-local clone; the shared layout must remain clonable.
	bodyTemplate, err := nativeGamesDirectoryTemplate.Clone()
	if err != nil {
		return err
	}
	return bodyTemplate.ExecuteTemplate(w, "games-directory-ready-body", data)
}
