package frontend

import (
	"io/fs"
	"regexp"
	"testing"
)

func TestEmbeddedApp(t *testing.T) {
	page, err := Assets.ReadFile("dist/index.html")
	if err != nil {
		t.Fatal(err)
	}
	refs := regexp.MustCompile(`(?:src|href)="/(assets/[^"]+)"`).FindAllSubmatch(page, -1)
	if len(refs) < 2 {
		t.Fatal("expected local JavaScript and CSS")
	}
	for _, ref := range refs {
		if _, err := fs.Stat(Assets, "dist/"+string(ref[1])); err != nil {
			t.Error(err)
		}
	}
}
