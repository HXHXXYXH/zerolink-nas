package web

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEmbeddedStaticAssetsExistAndHaveZeroExternalCDN(t *testing.T) {
	sfs, err := StaticFS()
	if err != nil {
		t.Fatalf("StaticFS failed: %v", err)
	}

	required := []string{"index.html", "styles.css", "i18n.js", "app.js"}
	for _, name := range required {
		data, err := fs.ReadFile(sfs, name)
		if err != nil {
			t.Fatalf("missing embedded static asset %q: %v", name, err)
		}
		if len(data) == 0 {
			t.Fatalf("embedded static asset %q is empty", name)
		}
		text := string(data)
		// Allow xmlns="http://www.w3.org/2000/svg" inside inline SVG tag, block all external CDN URLs.
		cleaned := strings.ReplaceAll(text, "http://www.w3.org/2000/svg", "")
		if strings.Contains(cleaned, "https://") || strings.Contains(cleaned, "http://") {
			t.Fatalf("embedded asset %q contains unexpected external URL (must be 100%% offline zero-CDN)", name)
		}
	}
}
