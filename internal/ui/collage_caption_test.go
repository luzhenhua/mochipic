package ui

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"imageflow/internal/caption"
	"imageflow/internal/files"
	"imageflow/internal/imaging"
	"imageflow/internal/testkit"

	native "github.com/egoist/mygo/ui"
	"golang.org/x/image/webp"
)

func TestCollagePerPhotoCaptions(t *testing.T) {
	d, w, wait := testWorkspace(t)
	w.SetLocale("zh-Hans")
	m := d.model
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	left, right := filepath.Join(dir, "A.png"), filepath.Join(dir, "B.png")
	fill := color.NRGBA{R: 172, G: 158, B: 131, A: 255}
	for _, path := range []string{left, right} {
		testkit.PNG(t, path, testkit.Solid(480, 270, fill))
	}
	original := testkit.Hash(t, left)
	d.importPaths([]string{left, right})
	wait("source import", func() bool { return !m.Scanning && m.OriginalReady() && len(m.Sources) == 2 })
	title := caption.Caption{Text: "PUMP A", Style: caption.Defaults()}
	title.Style.Opacity = 100
	title.Style.Height = 30
	m.Select(left)
	m.SetCaption(title)
	m.SelectAll()
	opts := m.Image
	opts.Format, opts.Lossless = imaging.WebP, true
	m.SetImage(opts)
	m.SetOutput(files.Settings{Directory: t.TempDir(), Conflict: files.Rename})
	d.beginCollage()
	w.Frame()
	s := &m.Collage
	wait("collage ready", func() bool { return len(s.Tiles) == 2 && !s.Loading })
	layout := s.Options
	layout.Width, layout.Height, layout.Layout = 1200, 800, imaging.CollageAcross
	m.SetCollageOptions(layout)
	w.Frame()
	target := func(i int) image.Rectangle {
		t.Helper()
		g, err := s.Options.Geometry(2)
		if err != nil {
			t.Fatal(err)
		}
		item := s.Items[i]
		return s.Options.TilePlacement(item.Path, g.Cells[i], s.Tiles[item.Path].Size).Target
	}
	layers := func(i int) []imaging.PreviewLayer { return m.CollageCaptionLayers(s.Items[i], target(i).Size()) }
	wait("inherited title", func() bool { return len(layers(0)) == 2 })
	base := s.Tiles[right].Image
	checkPaint := func(name string, expectBlack bool) {
		t.Helper()
		node := historyControl(t, w, native.RoleButton, name)
		b := node.Bounds
		pixel := w.Image().RGBAAt(int(b.X+b.W*.1), int(b.Y+b.H*.90))
		if (pixel.R < 10) != expectBlack {
			t.Fatalf("%s lower strip pixel %v; expect black %v", name, pixel, expectBlack)
		}
	}
	export := func() image.Image {
		t.Helper()
		last := s.LastOutput
		clickWorkspace(t, w, "导出拼图")
		wait("collage export", func() bool { return !s.Exporting && (s.LastOutput != "" && s.LastOutput != last || m.Error != nil) })
		if m.Error != nil {
			t.Fatal(m.Error)
		}
		f, err := os.Open(s.LastOutput)
		if err != nil {
			t.Fatal(err)
		}
		im, err := webp.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		return im
	}
	checkPaint("A.png", true)
	checkPaint("B.png", false)
	clickHistoryControl(t, w, native.RoleButton, "B.png")
	clickHistoryControl(t, w, native.RoleTextField, "标题")
	w.Type("MOTOR B")
	w.Frame()
	if m.Sources[0].Caption != title || m.Sources[1].Caption.Text != "MOTOR B" || len(m.EditSelection) != 2 || s.Tiles[right].Image != base || s.Loading {
		t.Fatal("editing second caption affected first caption, selection or base image")
	}
	wait("right preview", func() bool { return len(layers(1)) == 2 })
	ink := layers(1)[1].Pixels
	slider := historyControl(t, w, native.RoleSlider, "背景不透明度 (%)").Bounds
	w.ClickAt(slider.X+slider.W-1, slider.Y+slider.H/2)
	w.Frame()
	if m.Sources[1].Caption.Style.Opacity != 100 || layers(1)[1].Pixels != ink || s.Tiles[right].Image != base {
		t.Fatal("opacity did not reuse caption and base")
	}
	checkPaint("B.png", true)
	both := export()
	for i := range s.Items {
		// The source is solid and both titles use white ink on black. Verify the
		// exported ink occupies exactly the preview's title rectangle in each tile.
		scan := target(i)
		var white image.Rectangle
		for y := scan.Min.Y; y < scan.Max.Y; y++ {
			for x := scan.Min.X; x < scan.Max.X; x++ {
				r, g, b, _ := both.At(x, y).RGBA()
				if r > 0x8000 && r == g && g == b {
					white = white.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		bounds := layers(i)[1].Bounds.Add(scan.Min)
		if white.Empty() || !white.In(bounds) || bounds.Dx()-white.Dx() > 3 || bounds.Dy()-white.Dy() > 3 {
			t.Fatalf("photo %d exported title ink %v differs from preview bounds %v", i, white, bounds)
		}
	}

	clickHistoryControl(t, w, native.RoleTextField, "标题")
	w.Key(native.Cmd, native.KeyA)
	w.Key(0, native.KeyBackspace)
	w.Frame()
	if len(layers(1)) != 0 || m.Sources[0].Caption != title {
		t.Fatal("clearing did not remove only selected caption")
	}
	clickHistoryControl(t, w, native.RoleButton, "A.png")
	if !m.Undo() {
		t.Fatal("undo clear")
	}
	wait("undo restores right title on unfocused tile", func() bool { return m.Sources[1].Caption.Text == "MOTOR B" && len(layers(1)) == 2 })
	if !m.Redo() || len(layers(1)) != 0 {
		t.Fatal("redo clear")
	}
	m.MoveCollage(right, left)
	w.Frame()
	if s.Items[1].Path != left || len(layers(1)) != 2 || len(layers(0)) != 0 {
		t.Fatal("captions did not follow photos")
	}
	for _, mode := range []imaging.CollageLayout{imaging.CollageAcross, imaging.CollageGrid, imaging.CollageDown, imaging.CollageCustom} {
		o := s.Options
		o.Layout = mode
		o.Fit = imaging.Cover
		m.SetCollageOptions(o)
		if mode == imaging.CollageCustom {
			p, _ := s.Options.Photo(left)
			p.Corner, p.Radius = imaging.CornerRound, 30
			o = s.Options
			o.PutPhoto(p)
			m.SetCollageOptions(o)
		}
		w.Frame()
		wait("updated caption geometry", func() bool { return len(layers(1)) == 2 })
		checkPaint("A.png", true)
		checkPaint("B.png", false)
		im := export()
		for i, want := range []color.NRGBA{fill, {A: 255}} {
			b := target(i)
			point := image.Pt(b.Min.X+b.Dx()/10, b.Min.Y+b.Dy()*9/10)
			if got := color.NRGBAModel.Convert(im.At(point.X, point.Y)); got != want {
				t.Fatalf("layout=%v photo=%s bottom=%v want=%v", mode, s.Items[i].Path, got, want)
			}
		}
		if mode == imaging.CollageCustom {
			b := target(1)
			if got := color.NRGBAModel.Convert(im.At(b.Min.X, b.Max.Y-1)); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
				t.Fatalf("caption leaks outside round corner: %v", got)
			}
		}
	}
	if testkit.Hash(t, left) != original || testkit.Hash(t, right) != original {
		t.Fatal("source modified")
	}
}
