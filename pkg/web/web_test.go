package web

import (
	"regexp"
	"strings"
	"testing"
)

func TestPage(t *testing.T) {
	page, err := NewPage()
	if err != nil {
		t.Fatal(err)
	}
	html := string(page.HTML)
	if strings.Contains(html, "{{") {
		t.Error("a placeholder was not replaced")
	}
	if external := regexp.MustCompile(`(src|href)="?(https?:)?//|url\("?https?:|@import`).FindString(html); external != "" {
		t.Errorf("the page loads an external file: %s", external)
	}
	for tag, directive := range map[string]string{"style": "style-src", "script": "script-src"} {
		parts := regexp.MustCompile(`(?s)<`+tag+`>(.*?)</`+tag+`>`).FindAllStringSubmatch(html, -1)
		if len(parts) != 1 {
			t.Errorf("%d %s elements, want 1", len(parts), tag)
			continue
		}
		if want := directive + " '" + digest(parts[0][1]) + "'"; !strings.Contains(page.Policy, want) {
			t.Errorf("the policy blocks the %s: %s", tag, page.Policy)
		}
	}
}
