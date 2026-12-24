package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

const visionMaxPixels = 64 * 1024 * 1024

func visualTokens(w, h int) int64 { return int64((w+27)/28) * int64((h+27)/28) }

// Estimate the high-resolution Claude vision tier without a provider request.
// Other models have different limits and actual plan accounting is not inferred.
func visualTokensAt(w, h, edge, maxTokens int) int64 {
	scale := min(1.0, float64(edge)/float64(max(w, h)), math.Sqrt(float64(maxTokens)*784/float64(w)/float64(h)))
	ww, hh := max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	for visualTokens(ww, hh) > int64(maxTokens) {
		if ww >= hh {
			ww--
			hh = max(1, int(float64(hh)*float64(ww)/float64(ww+1)))
		} else {
			hh--
			ww = max(1, int(float64(ww)*float64(hh)/float64(hh+1)))
		}
	}
	return visualTokens(ww, hh)
}

func openVision(path string) (*os.File, image.Config, error) {
	var cfg image.Config
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64*1024*1024 {
		return nil, cfg, fmt.Errorf("vision expects a regular PNG/JPEG up to 64 MiB")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, cfg, err
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || format != "png" && format != "jpeg" || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > visionMaxPixels {
		f.Close()
		return nil, cfg, fmt.Errorf("vision expects a valid PNG/JPEG up to 64 megapixels")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		f.Close()
		return nil, cfg, err
	}
	return f, cfg, nil
}

// A box average is inexpensive and antialiases small labels/edges without
// an extra dependency. Preview is explicitly lossy; original and exact
// crop remain available. Premultiplied alpha is averaged correctly.
func visionPreview(src image.Image, edge int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	scale := min(1.0, float64(edge)/float64(max(w, h)))
	nw, nh := max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	if nw == w && nh == h {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	for y := 0; y < nh; y++ {
		y0, y1 := y*h/nh, max(y*h/nh+1, (y+1)*h/nh)
		for x := 0; x < nw; x++ {
			x0, x1 := x*w/nw, max(x*w/nw+1, (x+1)*w/nw)
			var rs, gs, bs, as, n uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, b0, a := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					rs += uint64(r)
					gs += uint64(g)
					bs += uint64(b0)
					as += uint64(a)
					n++
				}
			}
			dst.Set(x, y, color.RGBA64{R: uint16(rs / n), G: uint16(gs / n), B: uint16(bs / n), A: uint16(as / n)})
		}
	}
	return dst
}

func writeVision(path string, img image.Image) error {
	if filepath.Ext(path) != ".png" && filepath.Ext(path) != ".PNG" {
		return fmt.Errorf("choose a new .png output path")
	}
	// Never overwrite the source, a user's existing artifact, or an existing link.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err = png.Encode(f, img); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err = f.Close(); err != nil {
		os.Remove(path)
	}
	return err
}

func runVision(args []string, out, errOut io.Writer) int {
	failed := func(err error) int { fmt.Fprintln(errOut, "Lodecut vision:", err); return 1 }
	usage := func() int {
		fmt.Fprintln(errOut, "usage: lodecut vision info IMAGE | preview IMAGE NEW.png [max-edge] | crop IMAGE NEW.png X Y WIDTH HEIGHT")
		return 2
	}
	if len(args) < 2 {
		return usage()
	}
	switch args[0] {
	case "info":
		if len(args) != 2 {
			return usage()
		}
	case "preview":
		if len(args) != 3 && len(args) != 4 {
			return usage()
		}
	case "crop":
		if len(args) != 7 {
			return usage()
		}
	default:
		return usage()
	}
	f, cfg, err := openVision(args[1])
	if err != nil {
		return failed(err)
	}
	defer f.Close()
	base := visualTokensAt(cfg.Width, cfg.Height, 2576, 4784)
	if args[0] == "info" {
		fmt.Fprintf(out, "%d x %d | approx Claude high-resolution visual tokens: %d; 1280px preview: %d (not billing)\n", cfg.Width, cfg.Height, base, visualTokensAt(cfg.Width, cfg.Height, 1280, 4784))
		return 0
	}
	img, _, err := image.Decode(f)
	if err != nil || img.Bounds().Dx() != cfg.Width || img.Bounds().Dy() != cfg.Height {
		return failed(fmt.Errorf("image decode disagrees with header"))
	}
	var result image.Image
	if args[0] == "preview" {
		edge := 1280
		if len(args) == 4 {
			edge, err = strconv.Atoi(args[3])
			if err != nil || edge < 64 || edge > 2576 {
				return usage()
			}
		}
		result = visionPreview(img, edge)
	} else {
		var n [4]int
		for i := range n {
			n[i], err = strconv.Atoi(args[3+i])
			if err != nil {
				return usage()
			}
		}
		x, y, w, h := n[0], n[1], n[2], n[3]
		if x < 0 || y < 0 || w < 1 || h < 1 || x > cfg.Width || y > cfg.Height || w > cfg.Width-x || h > cfg.Height-y {
			return failed(fmt.Errorf("crop must be inside original image in source pixels"))
		}
		rect := image.Rect(x, y, x+w, y+h).Add(img.Bounds().Min)
		if sub, ok := img.(interface {
			SubImage(image.Rectangle) image.Image
		}); ok {
			result = sub.SubImage(rect)
		} else {
			dst := image.NewNRGBA64(image.Rect(0, 0, w, h))
			draw.Draw(dst, dst.Bounds(), img, rect.Min, draw.Src)
			result = dst
		}
	}
	if err = writeVision(args[2], result); err != nil {
		return failed(err)
	}
	b := result.Bounds()
	shown := visualTokensAt(b.Dx(), b.Dy(), 2576, 4784)
	fmt.Fprintf(out, "Original %dx%d kept unchanged; new %dx%d PNG: %s. Estimated high-resolution visual tokens %d -> %d. Use original/full-detail crop when needed; not billing.\n", cfg.Width, cfg.Height, b.Dx(), b.Dy(), args[2], base, shown)
	return 0
}
