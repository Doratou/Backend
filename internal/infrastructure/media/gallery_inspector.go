// Package media validates gallery originals and produces small image previews.
// Video files remain original MP4 files; no external encoder is required.
package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"

	"github.com/Doratou/Backend/internal/application/adapter"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type GalleryInspector struct{ imageSlots chan struct{} }

func NewGalleryInspector() *GalleryInspector {
	return &GalleryInspector{imageSlots: make(chan struct{}, 1)}
}

var errInvalidMedia = errors.New("invalid gallery media")

func (p *GalleryInspector) Inspect(ctx context.Context, r io.Reader, mime string, size int64) (adapter.GalleryMediaInfo, error) {
	if err := ctx.Err(); err != nil {
		return adapter.GalleryMediaInfo{}, err
	}
	if mime == "video/mp4" {
		return inspectMP4(ctx, r, size)
	}
	if mime != "image/jpeg" && mime != "image/png" && mime != "image/webp" {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	if size <= 0 || size > 10<<20 {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	if p.imageSlots != nil {
		select {
		case p.imageSlots <- struct{}{}:
			defer func() { <-p.imageSlots }()
		case <-ctx.Done():
			return adapter.GalleryMediaInfo{}, ctx.Err()
		}
	}
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil || int64(len(data)) != size {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 40_000_000 {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	expected := map[string]string{"image/jpeg": "jpeg", "image/png": "png", "image/webp": "webp"}
	if expected[mime] != format {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	if err = ctx.Err(); err != nil {
		return adapter.GalleryMediaInfo{}, err
	}
	if format == "jpeg" {
		im = orientJPEG(im, jpegOrientation(data))
	}
	width, height := im.Bounds().Dx(), im.Bounds().Dy()
	w, h := width, height
	if w > 512 || h > 512 {
		scale := math.Min(512/float64(w), 512/float64(h))
		w = max(1, int(float64(w)*scale))
		h = max(1, int(float64(h)*scale))
	}
	thumb := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(thumb, thumb.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), im, im.Bounds(), draw.Over, nil)
	var output bytes.Buffer
	if err = jpeg.Encode(&output, thumb, &jpeg.Options{Quality: 78}); err != nil {
		return adapter.GalleryMediaInfo{}, err
	}
	return adapter.GalleryMediaInfo{Width: width, Height: height, PreviewJPEG: output.Bytes()}, nil
}

// MP4 boxes are scanned with bounded reads and seeking. Large mdat payloads are
// never loaded into memory, and malformed box lengths/nesting are rejected.
type mp4Box struct {
	kind             string
	start, end, data int64
}

func boxes(f *os.File, start, end int64) ([]mp4Box, error) {
	var out []mp4Box
	for pos := start; pos < end; {
		if len(out) >= 10000 || end-pos < 8 {
			return nil, errInvalidMedia
		}
		var header [16]byte
		if _, err := f.ReadAt(header[:8], pos); err != nil {
			return nil, errInvalidMedia
		}
		size := int64(binary.BigEndian.Uint32(header[:4]))
		head := int64(8)
		if size == 1 {
			if end-pos < 16 {
				return nil, errInvalidMedia
			}
			if _, err := f.ReadAt(header[8:16], pos+8); err != nil {
				return nil, errInvalidMedia
			}
			u := binary.BigEndian.Uint64(header[8:])
			if u > math.MaxInt64 {
				return nil, errInvalidMedia
			}
			size = int64(u)
			head = 16
		}
		if size == 0 {
			size = end - pos
		}
		if size < head || size > end-pos {
			return nil, errInvalidMedia
		}
		out = append(out, mp4Box{string(header[4:8]), pos, pos + size, pos + head})
		pos += size
	}
	return out, nil
}

func readBox(f *os.File, b mp4Box, n int) ([]byte, error) {
	if int64(n) > b.end-b.data {
		return nil, errInvalidMedia
	}
	data := make([]byte, n)
	_, err := f.ReadAt(data, b.data)
	return data, err
}

func inspectMP4(ctx context.Context, r io.Reader, size int64) (adapter.GalleryMediaInfo, error) {
	if size < 24 || size > 50<<20 {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	f, err := os.CreateTemp("", "doratou-gallery-*.mp4")
	if err != nil {
		return adapter.GalleryMediaInfo{}, err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	n, err := io.Copy(f, io.LimitReader(r, size+1))
	if err != nil || n != size {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	root, err := boxes(f, 0, size)
	if err != nil {
		return adapter.GalleryMediaInfo{}, err
	}
	ftyp, mdat := false, false
	var moov *mp4Box
	for i, b := range root {
		switch b.kind {
		case "ftyp":
			ftyp = b.end-b.data >= 8
		case "mdat":
			mdat = b.end > b.data
		case "moov":
			moov = &root[i]
		}
	}
	if !ftyp || !mdat || moov == nil {
		return adapter.GalleryMediaInfo{}, errInvalidMedia
	}
	tracks, err := boxes(f, moov.data, moov.end)
	if err != nil {
		return adapter.GalleryMediaInfo{}, err
	}
	for _, track := range tracks {
		if err = ctx.Err(); err != nil {
			return adapter.GalleryMediaInfo{}, err
		}
		if track.kind != "trak" {
			continue
		}
		children, err := boxes(f, track.data, track.end)
		if err != nil {
			return adapter.GalleryMediaInfo{}, err
		}
		var tkhd *mp4Box
		var mdia *mp4Box
		for i, b := range children {
			if b.kind == "tkhd" {
				tkhd = &children[i]
			}
			if b.kind == "mdia" {
				mdia = &children[i]
			}
		}
		if tkhd == nil || mdia == nil {
			continue
		}
		fields, err := boxes(f, mdia.data, mdia.end)
		if err != nil {
			return adapter.GalleryMediaInfo{}, err
		}
		video := false
		var duration int64
		for _, b := range fields {
			if b.kind == "hdlr" {
				data, e := readBox(f, b, 12)
				if e != nil {
					return adapter.GalleryMediaInfo{}, errInvalidMedia
				}
				video = string(data[8:12]) == "vide"
			}
			if b.kind == "mdhd" {
				data, e := readBox(f, b, 24)
				if e != nil {
					return adapter.GalleryMediaInfo{}, errInvalidMedia
				}
				var ticks uint64
				var scale uint32
				if data[0] == 0 {
					scale = binary.BigEndian.Uint32(data[12:16])
					ticks = uint64(binary.BigEndian.Uint32(data[16:20]))
				} else if data[0] == 1 {
					data, e = readBox(f, b, 32)
					if e != nil {
						return adapter.GalleryMediaInfo{}, errInvalidMedia
					}
					scale = binary.BigEndian.Uint32(data[20:24])
					ticks = binary.BigEndian.Uint64(data[24:32])
				} else {
					return adapter.GalleryMediaInfo{}, errInvalidMedia
				}
				if scale == 0 || ticks > uint64(math.MaxInt64/1000) {
					return adapter.GalleryMediaInfo{}, errInvalidMedia
				}
				duration = int64(ticks * 1000 / uint64(scale))
			}
		}
		if !video {
			continue
		}
		header, e := readBox(f, *tkhd, 4)
		if e != nil {
			return adapter.GalleryMediaInfo{}, errInvalidMedia
		}
		length := 84
		if header[0] == 1 {
			length = 96
		} else if header[0] != 0 {
			return adapter.GalleryMediaInfo{}, errInvalidMedia
		}
		header, e = readBox(f, *tkhd, length)
		if e != nil {
			return adapter.GalleryMediaInfo{}, errInvalidMedia
		}
		w := int(binary.BigEndian.Uint32(header[length-8:length-4]) >> 16)
		h := int(binary.BigEndian.Uint32(header[length-4:]) >> 16)
		if w <= 0 || h <= 0 || w > 16384 || h > 16384 || duration <= 0 {
			return adapter.GalleryMediaInfo{}, errInvalidMedia
		}
		return adapter.GalleryMediaInfo{Width: w, Height: h, DurationMS: &duration}, nil
	}
	return adapter.GalleryMediaInfo{}, errInvalidMedia
}
