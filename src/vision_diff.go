package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/draw"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// Never certify a comparison against a reference file that was overwritten.
// A fingerprint is kept only in memory; no screenshot or path is recorded.
func visionFingerprint(f *os.File, initial os.FileInfo) ([32]byte, error) {
	var digest [32]byte
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, 64*1024*1024+1))
	if err != nil {
		return digest, err
	}
	end, err := f.Stat()
	if err != nil {
		return digest, err
	}
	if n > 64*1024*1024 || n != initial.Size() || n != end.Size() || !end.ModTime().Equal(initial.ModTime()) {
		return digest, fmt.Errorf("image changed during inspection; capture a stable image first")
	}
	copy(digest[:], h.Sum(nil))
	_, err = f.Seek(0, io.SeekStart)
	return digest, err
}

// Equal raw rows can skip a per-pixel scan, but changed rows are compared
// as decoded premultiplied RGBA values (including alpha). This is exact pixel
// comparison, not perceptual similarity, and does not interpret EXIF metadata.
func visionRow(img image.Image, y int) ([]byte, int) {
	b := img.Bounds()
	switch x := img.(type) {
	case *image.RGBA:
		i := x.PixOffset(b.Min.X, b.Min.Y+y)
		return x.Pix[i : i+b.Dx()*4], 1
	case *image.NRGBA:
		i := x.PixOffset(b.Min.X, b.Min.Y+y)
		return x.Pix[i : i+b.Dx()*4], 2
	case *image.RGBA64:
		i := x.PixOffset(b.Min.X, b.Min.Y+y)
		return x.Pix[i : i+b.Dx()*8], 3
	case *image.NRGBA64:
		i := x.PixOffset(b.Min.X, b.Min.Y+y)
		return x.Pix[i : i+b.Dx()*8], 4
	default:
		return nil, 0
	}
}

const visionTileEdge = 256

func visionChanges(a, b image.Image) (image.Rectangle, int64, []image.Point) {
	ab, bb := a.Bounds(), b.Bounds()
	minX, minY, maxX, maxY := ab.Dx(), ab.Dy(), -1, -1
	var changed int64
	cols := (ab.Dx() + visionTileEdge - 1) / visionTileEdge
	dirty := make([]bool, cols*((ab.Dy()+visionTileEdge-1)/visionTileEdge))
	for y := 0; y < ab.Dy(); y++ {
		left, lkind := visionRow(a, y)
		right, rkind := visionRow(b, y)
		if lkind != 0 && lkind == rkind && bytes.Equal(left, right) {
			continue
		}
		for x := 0; x < ab.Dx(); x++ {
			r, g, bl, al := a.At(ab.Min.X+x, ab.Min.Y+y).RGBA()
			r2, g2, bl2, al2 := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			if r == r2 && g == g2 && bl == bl2 && al == al2 {
				continue
			}
			changed++
			dirty[(y/visionTileEdge)*cols+x/visionTileEdge] = true
			minX, minY, maxX, maxY = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y)
		}
	}
	if changed == 0 {
		return image.Rectangle{}, 0, nil
	}
	var tiles []image.Point
	for i, yes := range dirty {
		if yes {
			tiles = append(tiles, image.Pt((i%cols)*visionTileEdge, (i/cols)*visionTileEdge))
		}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), changed, tiles
}

// A bounding box around scattered differences may span the entire screen.
// Only if compact and profitable, assemble ALL dirty source tiles into one
// exact-pixel atlas. A coordinate map preserves the original positions.
// Gutters are blank; the atlas is not a full-screen reconstruction.
func visionAtlas(src image.Image, tiles []image.Point, pad int, full int64) (image.Image, string, int64, bool) {
	if len(tiles) < 2 {
		return nil, "", 0, false
	}
	cell := visionTileEdge + 2*pad + 4
	if cell > 2576 {
		return nil, "", 0, false
	}
	cols := int(math.Ceil(math.Sqrt(float64(len(tiles)))))
	rows := (len(tiles) + cols - 1) / cols
	w, h := cols*cell, rows*cell
	if max(w, h) > 2576 || visualTokens(w, h) >= full {
		return nil, "", 0, false
	}
	var mapping strings.Builder
	bounds := src.Bounds()
	rects := make([]image.Rectangle, 0, len(tiles))
	for i, pt := range tiles {
		r := image.Rect(max(0, pt.X-pad), max(0, pt.Y-pad), min(bounds.Dx(), pt.X+visionTileEdge+pad), min(bounds.Dy(), pt.Y+visionTileEdge+pad))
		rects = append(rects, r)
		x, y := (i%cols)*cell, (i/cols)*cell
		fmt.Fprintf(&mapping, "source %d,%d %dx%d -> atlas %d,%d\n", r.Min.X, r.Min.Y, r.Dx(), r.Dy(), x, y)
	}
	patches := visualTokens(w, h)
	// Include a rough lexical cost for the coordinate map itself. If even
	// that conservative estimate isn't smaller, do not create another image.
	if patches+int64(estimatedTokens([]byte(mapping.String())))+64 >= full {
		return nil, "", 0, false
	}
	dst := image.NewNRGBA64(image.Rect(0, 0, w, h))
	for i, r := range rects {
		pt := image.Pt((i%cols)*cell, (i/cols)*cell)
		draw.Draw(dst, image.Rectangle{Min: pt, Max: pt.Add(r.Size())}, src, r.Min.Add(bounds.Min), draw.Src)
	}
	return dst, mapping.String(), patches, true
}

func runVisionDiff(args []string, out io.Writer) error {
	before, ac, err := openVision(args[0])
	if err != nil {
		return err
	}
	defer before.Close()
	after, bc, err := openVision(args[1])
	if err != nil {
		return err
	}
	defer after.Close()
	ai, err := before.Stat()
	if err != nil {
		return err
	}
	bi, err := after.Stat()
	if err != nil {
		return err
	}
	if os.SameFile(ai, bi) {
		return fmt.Errorf("before and after must be separate preserved image files")
	}
	pad := 32
	if len(args) == 4 {
		pad, err = strconv.Atoi(args[3])
		if err != nil || pad < 0 {
			return fmt.Errorf("padding must be a nonnegative integer")
		}
		pad = min(pad, max(bc.Width, bc.Height))
	}
	ah, err := visionFingerprint(before, ai)
	if err != nil {
		return err
	}
	bh, err := visionFingerprint(after, bi)
	if err != nil {
		return err
	}
	if ah == bh {
		fmt.Fprintf(out, "Byte-identical reference and current image (%dx%d). No new image created. Reuse the previous visual evidence only if it remains available to the current agent.\n", bc.Width, bc.Height)
		return nil
	}
	if ac.Width != bc.Width || ac.Height != bc.Height {
		fmt.Fprintf(out, "Different dimensions: %dx%d -> %dx%d. No coordinate comparison or crop. Inspect the new image at an appropriate budget.\n", ac.Width, ac.Height, bc.Width, bc.Height)
		return nil
	}
	if int64(ac.Width)*int64(ac.Height)+int64(bc.Width)*int64(bc.Height) > visionMaxPixels {
		return fmt.Errorf("combined decoded image dimensions exceed the existing 64 megapixel memory budget; compare focused source crops instead")
	}
	a, _, err := image.Decode(before)
	if err != nil {
		return err
	}
	b, _, err := image.Decode(after)
	if err != nil {
		return err
	}
	if a.Bounds().Dx() != ac.Width || a.Bounds().Dy() != ac.Height || b.Bounds().Dx() != bc.Width || b.Bounds().Dy() != bc.Height {
		return fmt.Errorf("image decode disagrees with header")
	}
	// Catch changes during decode as well, before reporting a result or writing.
	for _, pair := range []struct {
		f       *os.File
		initial os.FileInfo
	}{{before, ai}, {after, bi}} {
		current, e := pair.f.Stat()
		if e != nil {
			return e
		}
		if current.Size() != pair.initial.Size() || !current.ModTime().Equal(pair.initial.ModTime()) {
			return fmt.Errorf("image changed during comparison; capture a stable image first")
		}
	}
	rect, changed, tiles := visionChanges(a, b)
	if changed == 0 {
		fmt.Fprintln(out, "Decoded RGBA pixels match, but encoded bytes/metadata differ. No crop created. Skip a resend only for pixel-based QA where metadata is irrelevant and the reference remains in context.")
		return nil
	}
	total := int64(bc.Width) * int64(bc.Height)
	fmt.Fprintf(out, "Changed pixels: %d of %d (%.6f%%). Exact bounding box: x=%d y=%d width=%d height=%d (source pixels).\n", changed, total, 100*float64(changed)/float64(total), rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy())
	if len(args) < 3 {
		return nil
	}
	rect = image.Rect(max(0, rect.Min.X-pad), max(0, rect.Min.Y-pad), min(bc.Width, rect.Max.X+pad), min(bc.Height, rect.Max.Y+pad))
	full := visualTokensAt(bc.Width, bc.Height, 2576, 4784)
	crop := visualTokensAt(rect.Dx(), rect.Dy(), 2576, 4784)
	if crop >= full {
		if atlas, mapping, patches, ok := visionAtlas(b, tiles, pad, full); ok {
			if err := writeVision(args[2], atlas); err != nil {
				return err
			}
			fmt.Fprintf(out, "Exact changed-tile atlas: %s. All %d dirty tiles included; unchanged areas omitted. Use the source coordinate map, not atlas click positions. Approx high-resolution patches %d -> %d plus map text; not billing.\n%s", args[2], len(tiles), full, patches, mapping)
			return nil
		}
		fmt.Fprintln(out, "Changes span a region with no estimated high-resolution patch saving. No crop created; inspect the full image or a budgeted overview.")
		return nil
	}
	if err := writeVision(args[2], visionCrop(b, rect)); err != nil {
		return err
	}
	fmt.Fprintf(out, "Exact current-image crop: %s (source x=%d y=%d width=%d height=%d; padding %d). Approx high-resolution tokens %d -> %d. Unchanged areas omitted from this crop, originals unchanged; not billing.\n", args[2], rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy(), pad, full, crop)
	return nil
}
