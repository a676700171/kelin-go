package httpapp

import (
 "fmt"
 "strings"
 "unicode/utf16"

 "github.com/dlclark/regexp2"
 "kelin-go/internal/legacy"
)

// The latest BasePage has six replacements, unlike the older shared helper
// that doubles $. Keep the original empty-pattern and catch behavior here.
func nativeAdminForumReplyEditToHTML(value legacy.Text, config func(legacy.Text) (legacy.Text, error)) (legacy.Text, error) {
 if len(value) == 0 { return legacy.Text{}, nil }
 current := append(legacy.Text{}, value...)
 for _, pair := range [][2]string{{"&", "&amp;"}, {"\"", "\u201c"}, {"'", "\u2018"}, {"<", "&lt;"}, {">", "&gt;"}, {"\r\n", "[br]"}} { current = current.Replace(pair[0], pair[1]) }
 patterns, err := legacy.GetAppString(legacy.TextFromString("KL_In"), config)
 if err != nil { return nil, err }
 if len(patterns) == 0 { return current, nil }
 for _, pattern := range strings.Split(patterns.String(), "|") {
  var encoded strings.Builder
  for _, r := range pattern {
   if r <= 0xffff { encoded.WriteRune(r) } else { high, low := utf16.EncodeRune(r); fmt.Fprintf(&encoded, `\u%04X\u%04X`, high, low) }
  }
  expression, err := regexp2.Compile(encoded.String(), regexp2.IgnoreCase)
  if err != nil { continue }
  units := make([]rune, len(current))
  for i, unit := range current { units[i] = rune(unit) }
  match, err := expression.FindRunesMatch(units)
  if err != nil { continue }
  out, copied := make(legacy.Text, 0, len(current)), 0
  failed := false
  for match != nil {
   out = append(out, current[copied:match.Index]...)
   out = append(out, '*')
   copied = match.Index+match.Length
   match, err = expression.FindNextMatch(match)
   if err != nil { failed = true; break }
  }
  if !failed { current = append(out, current[copied:]...) }
 }
 return current, nil
}
