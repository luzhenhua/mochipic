package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestClipboardCleanupProtectsOtherFiles(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	store := clipboardStore{dir: t.TempDir()}
	if _, err := store.stage(t.Context(), [][]byte{buf.Bytes(), []byte("bad image")}, 2); err == nil {
		t.Fatal("invalid clipboard accepted")
	}
	if _, err := store.stage(t.Context(), [][]byte{buf.Bytes()}, 0); err == nil {
		t.Fatal("batch limit ignored")
	}
	entries, err := os.ReadDir(store.dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid paste wrote data: %v %v", entries, err)
	}
	paths, err := store.stage(t.Context(), [][]byte{buf.Bytes(), buf.Bytes()}, 2)
	if err != nil {
		t.Fatal(err)
	}
	// Replace a staged path with an unrelated file of the same size.
	other := filepath.Join(store.dir, "export.png")
	if err := os.Rename(paths[1], other); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths[1], buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.clean(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(paths[0]); !os.IsNotExist(err) {
		t.Fatal("staged file left behind")
	}
	for _, path := range []string{other, paths[1]} {
		if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, buf.Bytes()) {
			t.Fatalf("cleanup touched %s: %v", path, err)
		}
	}
}
