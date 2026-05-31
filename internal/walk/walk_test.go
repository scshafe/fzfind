package walk

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFilesHonorsIncludesExcludesAndIgnoredDirs(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "src/main.go")
	writeFile(t, root, "src/main_test.go")
	writeFile(t, root, "README.md")
	writeFile(t, root, "vendor/vendor.go")
	writeFile(t, root, "node_modules/package/index.js")

	files, err := Files(Options{
		Root:     root,
		Includes: []string{"*.go"},
		Excludes: []string{"*_test.go"},
	})
	if err != nil {
		t.Fatal(err)
	}

	if got, want := filePaths(files), []string{"src/main.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Files() = %v, want %v", got, want)
	}
}

func TestFilesHandlesHiddenFilesExplicitly(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "visible.go")
	writeFile(t, root, ".secret.go")
	writeFile(t, root, ".hidden/inside.go")

	files, err := Files(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := filePaths(files), []string{"visible.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Files() without hidden = %v, want %v", got, want)
	}

	files, err = Files(Options{Root: root, IncludeHidden: true})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := filePaths(files), []string{".hidden/inside.go", ".secret.go", "visible.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Files() with hidden = %v, want %v", got, want)
	}
}

func TestFilesSortsDeterministically(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "zeta.go")
	writeFile(t, root, "alpha.go")
	writeFile(t, root, "nested/beta.go")

	files, err := Files(Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := filePaths(files), []string{"alpha.go", "nested/beta.go", "zeta.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Files() = %v, want %v", got, want)
	}
}

func writeFile(t *testing.T, root, rel string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func filePaths(files []File) []string {
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.Path
	}
	return paths
}
