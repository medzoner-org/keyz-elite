package steamlib

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func manifest(id, name string) string {
	return "\"AppState\"\n{\n\t\"appid\"\t\t\"" + id + "\"\n\t\"name\"\t\t\"" + name + "\"\n\t\"UserConfig\"\n\t{\n\t\t\"name\"\t\t\"other\"\n\t}\n}\n"
}

func TestInstalledReadsEveryLibraryOnce(t *testing.T) {
	home, other := t.TempDir(), filepath.Join(t.TempDir(), "disk [1]")
	apps := filepath.Join(home, roots[0], "steamapps")
	write(t, filepath.Join(apps, "libraryfolders.vdf"), "\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\""+other+"\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\"/missing\"\n\t}\n}\n")
	write(t, filepath.Join(apps, "appmanifest_70.acf"), manifest("70", `Half \"Life\"`))
	for id, name := range map[string]string{"70": "Duplicate", "730": "counter", "9": "Proton 11.0", "10": "Steam Linux Runtime 4.0", "0": "Zero", "x": "Bad", "11": ""} {
		write(t, filepath.Join(other, "steamapps", "appmanifest_"+id+".acf"), manifest(id, name))
	}
	write(t, filepath.Join(other, "steamapps", "appmanifest_12.acf"), "damaged")
	write(t, filepath.Join(other, "steamapps", "appmanifest_13.acf"), manifest("13", strings.Repeat("x", maxName+1)))
	if err := unix.Mkfifo(filepath.Join(other, "steamapps", "appmanifest_14.acf"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []Game{{730, "counter"}, {70, `Half "Life"`}}
	if got := Installed(home); !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	if got := Installed(t.TempDir()); got == nil || len(got) != 0 {
		t.Fatalf("%v", got)
	}
}
