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
// Use the largest proportional integer dimensions that meet BOTH the edge
// and patch ceiling. The same rounding is used in the local PNG encoder.
func visionDimensions(w, h, edge int) (int, int) {
	scale := min(1.0, float64(edge)/float64(max(w, h)))
	return max(1, int(math.Round(float64(w)*scale))), max(1, int(math.Round(float64(h)*scale)))
}
func fitVisionDimensions(w, h, edge, maxTokens int) (int, int) {
	lo, hi := 1, min(edge, max(w, h))
	for lo < hi {
		mid := lo + (hi-lo+1)/2
		ww, hh := visionDimensions(w, h, mid)
		if visualTokens(ww, hh) <= int64(maxTokens) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return visionDimensions(w, h, lo)
}
func visualTokensAt(w, h, edge, maxTokens int) int64 {
	ww, hh := fitVisionDimensions(w, h, edge, maxTokens)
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
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || opened.Size() > 64*1024*1024 || !os.SameFile(info, opened) {
		f.Close()
		return nil, cfg, fmt.Errorf("image changed or is not a bounded regular file")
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
	nw, nh := visionDimensions(b.Dx(), b.Dy(), edge)
	return visionResize(src, nw, nh)
}
func visionResize(src image.Image, nw, nh int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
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

// Crop without scaling; use source image coordinates for every subimage.
func visionCrop(src image.Image, rect image.Rectangle) image.Image {
	rect = rect.Add(src.Bounds().Min)
	if sub, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		return sub.SubImage(rect)
	}
	dst := image.NewNRGBA64(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	draw.Draw(dst, dst.Bounds(), src, rect.Min, draw.Src)
	return dst
}

func runVision(args []string, out, errOut io.Writer) int {
	failed := func(err error) int { fmt.Fprintln(errOut, "Lodecut vision:", err); return 1 }
	usage := func() int {
		fmt.Fprintln(errOut, "usage: lodecut vision info IMAGE | preview IMAGE NEW.png [max-edge] | budget IMAGE NEW.png TOKENS [standard|high] | crop IMAGE NEW.png X Y WIDTH HEIGHT | diff BEFORE AFTER [NEW.png [padding]]")
		return 2
	}
	if len(args) < 2 {
		return usage()
	}
	if args[0] == "diff" {
		if len(args) < 3 || len(args) > 5 {
			return usage()
		}
		if err := runVisionDiff(args[1:], out); err != nil {
			return failed(err)
		}
		return 0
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
	case "budget":
		if len(args) != 4 && len(args) != 5 {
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
	label := "high-resolution"
	if args[0] == "info" {
		fmt.Fprintf(out, "%d x %d | approx Claude high-resolution visual tokens: %d; 1280px preview: %d (not billing)\n", cfg.Width, cfg.Height, base, visualTokensAt(cfg.Width, cfg.Height, 1280, 4784))
		fmt.Fprintf(out, "Approx standard-tier visual tokens: %d; 1280px preview: %d. File compression alone does not reduce pixel-patch cost.\n", visualTokensAt(cfg.Width, cfg.Height, 1568, 1568), visualTokensAt(cfg.Width, cfg.Height, 1280, 1568))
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
	} else if args[0] == "budget" {
		maxEdge, maxBudget, tier := 2576, 4784, "high"
		if len(args) == 5 {
			tier = args[4]
			switch tier {
			case "standard":
				maxEdge, maxBudget = 1568, 1568
			case "high":
			default:
				return usage()
			}
		}
		budget, e := strconv.Atoi(args[3])
		if e != nil || budget < 1 || budget > maxBudget {
			return usage()
		}
		nw, nh := fitVisionDimensions(cfg.Width, cfg.Height, maxEdge, budget)
		if nw == cfg.Width && nh == cfg.Height {
			fmt.Fprintf(out, "Original already fits the %s-tier target (%d visual tokens <= %d); no new image created.\n", tier, visualTokens(nw, nh), budget)
			return 0
		}
		base = visualTokensAt(cfg.Width, cfg.Height, maxEdge, maxBudget)
		if tier == "standard" {
			label = "standard-tier"
		}
		result = visionResize(img, nw, nh)
		fmt.Fprintf(out, "Requested %s-tier budget: %d visual tokens; actual local PNG dimensions use %d patches.\n", tier, budget, visualTokens(nw, nh))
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
		result = visionCrop(img, image.Rect(x, y, x+w, y+h))
	}
	if err = writeVision(args[2], result); err != nil {
		return failed(err)
	}
	b := result.Bounds()
	shown := visualTokensAt(b.Dx(), b.Dy(), 2576, 4784)
	fmt.Fprintf(out, "Original %dx%d kept unchanged; new %dx%d PNG: %s. Estimated %s visual tokens %d -> %d. Use original/full-detail crop when needed; not billing.\n", cfg.Width, cfg.Height, b.Dx(), b.Dy(), args[2], label, base, shown)
	return 0
}
