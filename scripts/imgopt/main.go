// Command imgopt optimizes the site's raster images in place.
//
// JPEGs are decoded and re-encoded at a fixed quality with the standard
// library, which strips the EXIF payload the WordPress uploads still carried.
// PNGs are left to oxipng, which the shell wrapper runs.
//
// A file is only replaced when the result is actually smaller, so running the
// task repeatedly is safe and idempotent.
//
// This lives in scripts/ because it is build tooling, not part of the server.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	quality := flag.Int("quality", 82, "JPEG quality (1-100)")
	dir := flag.String("dir", "web/static/img", "directory to walk")
	flag.Parse()

	if *quality < 1 || *quality > 100 {
		fmt.Fprintf(os.Stderr, "quality must be between 1 and 100, got %d\n", *quality)
		os.Exit(1)
	}

	var totalBefore, totalAfter int64
	err := filepath.WalkDir(*dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".jpg" && ext != ".jpeg" {
			return nil
		}

		before, after, err := optimizeJPEG(path, *quality)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		totalBefore += before
		totalAfter += after

		switch {
		case after < before:
			fmt.Printf("jpeg  %-44s %7d -> %7d bytes (-%d%%)\n",
				path, before, after, 100-(after*100/before))
		default:
			fmt.Printf("jpeg  %-44s %7d bytes (already optimal, kept)\n", path, before)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "imgopt:", err)
		os.Exit(1)
	}

	if totalBefore > 0 {
		fmt.Printf("\nJPEG total: %d -> %d bytes\n", totalBefore, totalAfter)
	}
}

// optimizeJPEG re-encodes one JPEG, returning the sizes before and after.
// The file is only overwritten when the new encoding is smaller.
func optimizeJPEG(path string, quality int) (before, after int64, err error) {
	orig, err := os.ReadFile(path)
	if err != nil {
		return 0, 0, err
	}
	before = int64(len(orig))

	img, err := jpeg.Decode(bytes.NewReader(orig))
	if err != nil {
		return 0, 0, fmt.Errorf("decode: %w", err)
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return 0, 0, fmt.Errorf("encode: %w", err)
	}

	if int64(buf.Len()) >= before {
		return before, before, nil
	}
	// Write via a temporary file so an interrupted run cannot truncate the
	// original.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return 0, 0, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return 0, 0, err
	}
	return before, int64(buf.Len()), nil
}
