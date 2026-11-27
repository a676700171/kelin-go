package frontend

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

type nativeLayoutDownloadKey struct {
	slot, path, signature string
}

type nativeLayoutDownloadLedger map[nativeLayoutDownloadKey]int

func (approved nativeLayoutDownloadLedger) copy() nativeLayoutDownloadLedger {
	result := make(nativeLayoutDownloadLedger, len(approved))
	for key, count := range approved {
		result[key] = count
	}
	return result
}

func (remaining nativeLayoutDownloadLedger) complete() bool {
	for _, count := range remaining {
		if count != 0 {
			return false
		}
	}
	return true
}

func (remaining nativeLayoutDownloadLedger) consume(n *html.Node) bool {
	key, ok := nativeLayoutDownloadNodeKey(n)
	if !ok || remaining[key] < 1 {
		return false
	}
	remaining[key]--
	return true
}

// Bind the entire node to its position within the nearest protected body slot.
func nativeLayoutDownloadNodeKey(n *html.Node) (nativeLayoutDownloadKey, bool) {
	if n == nil || n.Type != html.ElementNode || n.Data != "a" {
		return nativeLayoutDownloadKey{}, false
	}
	var path []string
	for current := n; current != nil; current = current.Parent {
		if slot := nodeAttr(current, "data-native-slot"); slot != "" {
			if slot != "body" || !nodeClass(current, "kl-native-main") {
				return nativeLayoutDownloadKey{}, false
			}
			return nativeLayoutDownloadKey{slot: slot, path: strings.Join(path, "/"), signature: renderHTMLNode(n)}, true
		}
		index := 0
		for previous := current.PrevSibling; previous != nil; previous = previous.PrevSibling {
			index++
		}
		path = append(path, strconv.Itoa(index))
	}
	return nativeLayoutDownloadKey{}, false
}

func nativeLayoutApprovedAlbumFile(link BookListLink, view MemberAlbumView) error {
	if err := memberAlbumFileURL(link.URL); err != nil {
		return err
	}
	if err := memberAlbumDownload(link, view); err != nil {
		return err
	}
	if layoutURLHasLegacyTarget(link.URL) {
		return errors.New("native layout approved download contains a legacy target")
	}
	return nil
}

func nativeLayoutAlbumDownloadSignature(link BookListLink) string {
	n := &html.Node{Type: html.ElementNode, Data: "a", Attr: []html.Attribute{
		{Key: "href", Val: link.URL}, {Key: "data-album-link", Val: link.Key},
	}}
	n.AppendChild(&html.Node{Type: html.TextNode, Data: link.Label})
	return renderHTMLNode(n)
}

func nativeLayoutBaselineDownloads(baseline []byte, data nativeLayoutData) (nativeLayoutDownloadLedger, error) {
	album, ok := data.Page.(memberAlbumData)
	if !ok || album.View.Kind != MemberAlbumResize || album.Safe || album.PasswordGate || album.View.Editor == nil {
		return nil, nil
	}
	// Revalidate actual admission, selected path, presets and committed receipts.
	prepared, err := memberAlbumPrepare(album.View)
	if err != nil {
		return nil, err
	}
	if prepared.Safe || prepared.PasswordGate || prepared.View.Editor == nil || prepared.View.Editor.OriginalDownload == nil {
		return nil, errors.New("native layout has no admitted resize download body")
	}
	if len(album.GeneratedFiles) != len(prepared.GeneratedFiles) {
		return nil, errors.New("native layout generated downloads differ from validated resize DTO")
	}
	for index, link := range prepared.GeneratedFiles {
		if album.GeneratedFiles[index] != link {
			return nil, errors.New("native layout generated download was changed after validation")
		}
	}
	links := append([]BookListLink{*prepared.View.Editor.OriginalDownload}, prepared.GeneratedFiles...)
	wanted := make(map[string]int, len(links))
	for _, link := range links {
		if err := nativeLayoutApprovedAlbumFile(link, prepared.View); err != nil {
			return nil, err
		}
		wanted[nativeLayoutAlbumDownloadSignature(link)]++
	}
	root, err := html.Parse(bytes.NewReader(baseline))
	if err != nil {
		return nil, err
	}
	approved := make(nativeLayoutDownloadLedger)
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if key, ok := nativeLayoutDownloadNodeKey(n); ok && wanted[key.signature] > 0 {
			approved[key]++
			wanted[key.signature]--
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	for _, count := range wanted {
		if count != 0 {
			return nil, errors.New("native baseline omitted a complete typed resize download anchor")
		}
	}
	return approved, nil
}
