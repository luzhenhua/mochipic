package ui

import (
	"crypto/sha256"
	"os"
	"runtime"
	"slices"
	"testing"

	"imageflow/internal/files"
	"imageflow/internal/testkit"

	"github.com/egoist/mygo/transfer"
	native "github.com/egoist/mygo/ui"
)

func pasteIntoWindow(w *native.Tester, data transfer.Data) {
	w.SetClipboardData(data)
	if runtime.GOOS == "darwin" {
		w.Command("paste")
	} else {
		w.Key(native.Cmd, native.KeyV)
	}
	w.Frame()
}

func TestNativePasteImagesAndFiles(t *testing.T) {
	var staged string
	t.Cleanup(func() {
		if staged != "" {
			if _, err := os.Stat(staged); !os.IsNotExist(err) {
				t.Errorf("temporary input after closing: %v", err)
			}
		}
	})
	d, w, wait := testWorkspace(t)
	m := d.model
	w.SetLocale("zh-Hans")
	out := t.TempDir()
	m.SetOutput(files.Settings{Directory: out, Conflict: files.Rename})
	w.Frame()
	url := transfer.Bytes(transfer.URIList, []byte("https://example.invalid/photo.png"))
	pasteIntoWindow(w, transfer.New(transfer.NewItem(url)))
	if m.Scanning || d.importAttempted || d.page != importHome {
		t.Fatal("pasting a remote link started an import")
	}
	png, err := os.ReadFile("assets/mochipic-128.png")
	if err != nil {
		t.Fatal(err)
	}
	bitmap := transfer.Bytes(transfer.PNG, png)
	pasteIntoWindow(w, transfer.New(transfer.NewItem(url, bitmap)))
	wait("pasted image preview", func() bool { return !m.Scanning && m.OriginalReady() && d.page == pictures })
	staged = m.Selected
	if len(m.Sources) != 1 || testkit.Hash(t, staged) != sha256.Sum256(png) {
		t.Fatal("pasted image changed")
	}
	w.Key(native.Cmd, native.KeyZ)
	w.Frame()
	if d.page != importHome || len(m.Sources) != 0 {
		t.Fatal("undo did not restore the welcome screen")
	}
	w.Key(native.Cmd|native.Shift, native.KeyZ)
	w.Frame()
	wait("restored image preview", func() bool { return m.Selected == staged && m.OriginalReady() && d.page == pictures })
	paths := filmstripFixtures(t, 2)
	hashes := [][32]byte{testkit.Hash(t, paths[0]), testkit.Hash(t, paths[1])}
	local, err := transfer.FileData(paths...)
	if err != nil {
		t.Fatal(err)
	}
	list, err := local.Read(transfer.FileList)
	if err != nil {
		t.Fatal(err)
	}
	pasteIntoWindow(w, transfer.New(transfer.NewItem(transfer.Bytes(transfer.FileList, list), bitmap)))
	wait("pasted selection", func() bool { return !m.Scanning && m.OriginalReady() })
	if len(m.Sources) != 3 || !slices.Equal(pathsOf(m.Sources[1:]), paths) || len(m.EditSelection) != 2 || !m.EditSelection[paths[0]] || !m.EditSelection[paths[1]] || m.Selected != paths[0] {
		t.Fatalf("expected two original files, got %v, selection %v", pathsOf(m.Sources), m.EditSelection)
	}
	w.Key(native.Cmd, native.KeyZ)
	w.Frame()
	if len(m.Sources) != 1 || m.Selected != staged || len(m.EditSelection) != 1 {
		t.Fatal("undo must restore the previous selection in one step")
	}
	w.Key(native.Cmd|native.Shift, native.KeyZ)
	w.Frame()
	wait("restored export plan", func() bool { return !m.Planning && len(m.Plan.Entries) == 3 })
	if err := m.Start(nil); err != nil {
		t.Fatal(err)
	}
	wait("export", func() bool { return !m.Working && m.Progress.Done() == 3 })
	entries, err := os.ReadDir(out)
	if err != nil || m.Progress.Success != 3 || len(entries) != 3 {
		t.Fatalf("pasted inputs did not export: %v, %+v", err, m.Progress)
	}
	for i, path := range paths {
		if testkit.Hash(t, path) != hashes[i] {
			t.Fatal("original changed")
		}
	}
}

func TestNativePasteRespectsTextFocus(t *testing.T) {
	d, w, wait := testWorkspace(t)
	w.SetLocale("zh-Hans")
	w.Frame()
	paths := filmstripFixtures(t, 2)
	local, err := transfer.FileData(paths...)
	if err != nil {
		t.Fatal(err)
	}
	pasteIntoWindow(w, local)
	wait("file paste on welcome", func() bool { return len(d.model.Sources) == 2 && d.model.OriginalReady() && d.page == pictures })
	clickWorkspace(t, w, "蒙版")
	clickHistoryControl(t, w, native.RoleTextField, "标题")
	png, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	pasteIntoWindow(w, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, png), transfer.Bytes(transfer.Text, []byte("PUMP-50")))))
	if d.model.Scanning || d.page != captionPage || d.model.Caption().Text != "PUMP-50" {
		t.Fatalf("paste interrupted title input, got %q", d.model.Caption().Text)
	}
}

func TestNativePasteKeepsAnimationAndCleansNewBatch(t *testing.T) {
	var paths []string
	t.Cleanup(func() {
		for _, path := range paths {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("old batch input left behind: %s", path)
			}
		}
	})
	d, w, wait := testWorkspace(t)
	w.Frame()
	data := func(path string) []byte {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	gif, jpeg := data("../imaging/testdata/timed.gif"), data("assets/welcome/front.jpg")
	// MyGo's in-memory test clipboard combines items into one set of
	// representations. Exercise two successive image pastes here.
	pasteIntoWindow(w, transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data("assets/mochipic-128.png")), transfer.Bytes("image/gif", gif))))
	wait("pasted animation", func() bool { return !d.model.Scanning && d.model.OriginalReady() })
	if s := d.model.SelectedSource(); s.Series.Count != 3 || s.Selection.Scope != "" {
		t.Fatalf("animation scope should await a choice: %+v", s)
	}
	pasteIntoWindow(w, transfer.New(transfer.NewItem(transfer.Bytes("image/jpeg", jpeg))))
	wait("pasted JPEG", func() bool { return !d.model.Scanning && d.model.OriginalReady() })
	paths = pathsOf(d.model.Sources)
	if len(paths) != 2 || testkit.Hash(t, paths[0]) != sha256.Sum256(gif) || testkit.Hash(t, paths[1]) != sha256.Sum256(jpeg) {
		t.Fatalf("pasted items lost original bytes: %v", paths)
	}
	d.newBatch()
	w.Frame()
}
