// Package web builds the web interface. The style sheet, the scripts and the
// font are placed inside the page itself, so it needs no Internet access and
// works under any path of a reverse proxy.
package web

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"fmt"
	"strings"
)

//go:embed assets
var assets embed.FS

// scripts lists the scripts in order of dependency.
var scripts = []string{
	"vendor/uPlot.iife.min.js",
	"js/format.js",
	"js/dom.js",
	"js/samples.js",
	"js/sparkline.js",
	"js/table.js",
	"js/card.js",
	"js/chart.js",
	"js/dialog.js",
	"js/stream.js",
	"js/app.js",
}

// Page is the complete web interface.
type Page struct {
	HTML []byte
	// ETag identifies the content in the HTTP cache of a browser.
	ETag string
	// Policy is a Content-Security-Policy that allows nothing but the parts of
	// the page and requests to its own server.
	Policy string
}

// NewPage builds the page from the embedded files.
func NewPage() (*Page, error) {
	files := make(map[string]string)
	for _, name := range append([]string{"index.html", "style.css", "vendor/uPlot.min.css", "vendor/JetBrainsMono.woff2"}, scripts...) {
		data, err := assets.ReadFile("assets/" + name)
		if err != nil {
			return nil, err
		}
		files[name] = string(data)
	}

	font := "data:font/woff2;base64," + base64.StdEncoding.EncodeToString([]byte(files["vendor/JetBrainsMono.woff2"]))
	style := files["vendor/uPlot.min.css"] + strings.Replace(files["style.css"], "{{font}}", font, 1)
	var script strings.Builder
	for _, name := range scripts {
		script.WriteString(files[name])
		script.WriteByte('\n')
	}

	html := strings.NewReplacer("{{style}}", style, "{{script}}", script.String()).Replace(files["index.html"])
	return &Page{
		HTML: []byte(html),
		ETag: fmt.Sprintf(`"%x"`, sha256.Sum256([]byte(html))),
		Policy: fmt.Sprintf("default-src 'none'; base-uri 'none'; form-action 'none'; connect-src 'self'; "+
			"font-src data:; img-src data:; style-src '%s'; script-src '%s'", digest(style), digest(script.String())),
	}, nil
}

// digest returns the source expression that allows one inline element.
func digest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256-" + base64.StdEncoding.EncodeToString(sum[:])
}
