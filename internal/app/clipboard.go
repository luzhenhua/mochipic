package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"imageflow/internal/batch"
	"imageflow/internal/imaging"
	"imageflow/internal/l10n"
)

// The scan worker owns this store until the scan finishes. Keep its files
// through removal and undo so history can restore the original pixels.
type clipboardStore struct {
	dir   string
	files []os.FileInfo
}

func (s *clipboardStore) stage(ctx context.Context, images [][]byte, available int) ([]string, error) {
	if len(images) > available {
		return nil, l10n.Error("import.limitReached", l10n.Args{"limit": batch.MaxFiles})
	}
	// Name by the bytes, never the clipboard's filename or supplied MIME
	// type. The regular scanner validates the container and frame count.
	extensions := make([]string, len(images))
	for i, data := range images {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(data) > imaging.MaxInputBytes {
			return nil, l10n.Error("error.inputFileLimit", l10n.Args{"megabytes": imaging.MaxInputBytes >> 20})
		}
		switch http.DetectContentType(data) {
		case "image/png":
			extensions[i] = ".png"
		case "image/jpeg":
			extensions[i] = ".jpg"
		case "image/gif":
			extensions[i] = ".gif"
		case "image/webp":
			extensions[i] = ".webp"
		default:
			return nil, l10n.New("error.corruptOrWrongExtension")
		}
	}
	if s.dir == "" {
		dir, err := os.MkdirTemp("", "MochiPic-")
		if err != nil {
			return nil, l10n.Wrap("error.pasteImage", err)
		}
		s.dir = dir
	}
	paths := make([]string, 0, len(images))
	for i, data := range images {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		path := filepath.Join(s.dir, fmt.Sprintf("MochiPic-%03d%s", len(s.files)+1, extensions[i]))
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, l10n.Wrap("error.pasteImage", err)
		}
		_, writeErr := f.Write(data)
		info, statErr := f.Stat()
		if statErr == nil {
			s.files = append(s.files, info)
		}
		if err := errors.Join(writeErr, statErr, f.Close()); err != nil {
			return nil, l10n.Wrap("error.pasteImage", err)
		}
		paths = append(paths, path)
	}
	return paths, nil
}

func (s *clipboardStore) clean() error {
	if s.dir == "" {
		return nil
	}
	var result error
	for _, file := range s.files {
		path := filepath.Join(s.dir, file.Name())
		info, err := os.Lstat(path)
		if err == nil && os.SameFile(file, info) && file.Size() == info.Size() {
			err = os.Remove(path)
		}
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			result = errors.Join(result, err)
		}
	}
	// Only remove an empty directory. A user may have exported files here.
	if entries, err := os.ReadDir(s.dir); err == nil && len(entries) == 0 {
		result = errors.Join(result, os.Remove(s.dir))
	}
	return result
}
