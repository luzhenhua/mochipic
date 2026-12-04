package app

import (
	"context"
	"image"
	"maps"
	"path/filepath"
	"time"

	"imageflow/internal/files"
	"imageflow/internal/imaging"
	"imageflow/internal/l10n"
	"imageflow/internal/preview"
)

type collageTitle struct {
	request captionRequest
	art     imaging.CaptionPreview
}

type collageCaptions struct {
	work   *preview.Latest[[]captionRequest, previewResult[map[string]collageTitle]]
	wanted map[string]captionRequest
	shown  map[string]collageTitle
}

func (m *Model) initCollageCaptions() {
	s := &m.collage.captions
	s.shown = make(map[string]collageTitle)
	s.work = previewWorker(m, 25*time.Millisecond, func(ctx context.Context, jobs []captionRequest) (map[string]collageTitle, error) {
		rendered := make(map[string]collageTitle, len(jobs))
		for _, job := range jobs {
			art, err := imaging.RenderPreviewCaption(ctx, job.canvas, job.font)
			if err != nil {
				return rendered, l10n.WrapWithArgs("error.collageMaterial", err, l10n.Args{"file": filepath.Base(job.path)})
			}
			rendered[job.path] = collageTitle{job, art}
		}
		return rendered, nil
	}, func(done map[string]collageTitle, err error) { maps.Copy(s.shown, done); m.Collage.CaptionErr = err })
}

func (m *Model) clearCollageCaptions() {
	s := &m.collage.captions
	s.work.Cancel()
	clear(s.shown)
	s.wanted = nil
	m.Collage.CaptionErr = nil
}

func (m *Model) syncCollageCaptions() {
	s := &m.collage.captions
	c := &m.Collage
	g, err := c.Options.Geometry(len(c.Items))
	if c.Loading || err != nil {
		m.clearCollageCaptions()
		return
	}
	wanted := make(map[string]captionRequest)
	var jobs []captionRequest
	for i, item := range c.Items {
		title := m.CaptionFor(item)
		if !title.Active() {
			continue
		}
		tile, ok := c.Tiles[item.Path]
		if !ok {
			continue
		}
		target := c.Options.TilePlacement(item.Path, g.Cells[i], tile.Size).Target
		if target.Empty() {
			continue
		}
		req := captionRequest{item.Path, target.Size(), title.Typography()}
		wanted[item.Path] = req
		if s.shown[item.Path].request != req {
			jobs = append(jobs, req)
		}
	}
	if maps.Equal(wanted, s.wanted) {
		return
	}
	s.wanted = wanted
	for path := range s.shown {
		if _, keep := wanted[path]; !keep {
			delete(s.shown, path)
		}
	}
	c.CaptionErr = nil
	if len(jobs) == 0 {
		s.work.Cancel()
		return
	}
	s.work.Submit(jobs)
}

func (m *Model) CollageCaptionLayers(item files.Source, size image.Point) []imaging.PreviewLayer {
	return m.collage.captions.shown[item.Path].art.Layers(size, m.CaptionFor(item))
}
