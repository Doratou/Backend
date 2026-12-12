package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestGalleryImageInspection(t *testing.T) {
	im := image.NewRGBA(image.Rect(0, 0, 1200, 600))
	im.Set(10, 10, color.RGBA{R: 100, A: 255})
	for _, kind := range []string{"image/jpeg", "image/png"} {
		t.Run(kind, func(t *testing.T) {
			var data bytes.Buffer
			if kind == "image/jpeg" {
				_ = jpeg.Encode(&data, im, nil)
			} else {
				_ = png.Encode(&data, im)
			}
			info, err := NewGalleryInspector().Inspect(context.Background(), bytes.NewReader(data.Bytes()), kind, int64(data.Len()))
			if err != nil {
				t.Fatal(err)
			}
			if info.Width != 1200 || info.Height != 600 || info.DurationMS != nil {
				t.Fatalf("wrong metadata: %+v", info)
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(info.PreviewJPEG))
			if err != nil || cfg.Width != 512 || cfg.Height != 256 {
				t.Fatalf("wrong preview %v %v", cfg, err)
			}
			if _, err = NewGalleryInspector().Inspect(context.Background(), bytes.NewReader(data.Bytes()), "image/webp", int64(data.Len())); err == nil {
				t.Fatal("accepted spoofed MIME")
			}
		})
	}
}

func atom(kind string, data []byte) []byte {
	out := make([]byte, 8+len(data))
	binary.BigEndian.PutUint32(out, uint32(len(out)))
	copy(out[4:8], kind)
	copy(out[8:], data)
	return out
}

func mp4Fixture() []byte {
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[76:80], 1920<<16)
	binary.BigEndian.PutUint32(tkhd[80:84], 1080<<16)
	mdhd := make([]byte, 24)
	binary.BigEndian.PutUint32(mdhd[12:16], 1000)
	binary.BigEndian.PutUint32(mdhd[16:20], 6000)
	hdlr := make([]byte, 12)
	copy(hdlr[8:], "vide")
	mdia := atom("mdia", append(atom("mdhd", mdhd), atom("hdlr", hdlr)...))
	track := atom("trak", append(atom("tkhd", tkhd), mdia...))
	data := atom("ftyp", []byte("isom0000isom"))
	data = append(data, atom("mdat", []byte{1, 2, 3, 4})...)
	return append(data, atom("moov", track)...)
}

func TestGalleryMP4Metadata(t *testing.T) {
	data := mp4Fixture()
	info, err := NewGalleryInspector().Inspect(context.Background(), bytes.NewReader(data), "video/mp4", int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if info.DurationMS == nil || *info.DurationMS != 6000 || info.Width != 1920 || info.Height != 1080 || info.PreviewJPEG != nil {
		t.Fatalf("wrong metadata %+v", info)
	}
}

func TestGalleryJPEGPhoneOrientation(t *testing.T) {
	var raw bytes.Buffer
	_ = jpeg.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 1200, 600)), nil)
	tiff := make([]byte, 26)
	copy(tiff, "II")
	binary.LittleEndian.PutUint16(tiff[2:4], 42)
	binary.LittleEndian.PutUint32(tiff[4:8], 8)
	binary.LittleEndian.PutUint16(tiff[8:10], 1)
	binary.LittleEndian.PutUint16(tiff[10:12], 0x0112)
	binary.LittleEndian.PutUint16(tiff[12:14], 3)
	binary.LittleEndian.PutUint32(tiff[14:18], 1)
	binary.LittleEndian.PutUint16(tiff[18:20], 6)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	segment := []byte{255, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:4], uint16(len(payload)+2))
	segment = append(segment, payload...)
	data := append([]byte{255, 216}, segment...)
	data = append(data, raw.Bytes()[2:]...)
	info, err := NewGalleryInspector().Inspect(context.Background(), bytes.NewReader(data), "image/jpeg", int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 600 || info.Height != 1200 {
		t.Fatal("phone orientation was ignored", info)
	}
	cfg, _, _ := image.DecodeConfig(bytes.NewReader(info.PreviewJPEG))
	if cfg.Width != 256 || cfg.Height != 512 {
		t.Fatal(cfg)
	}
	if jpegOrientation([]byte{255, 216, 255, 225, 255, 255}) != 1 {
		t.Fatal("invalid EXIF did not fall back")
	}
}

func TestGalleryInspectorRejectsInvalidFiles(t *testing.T) {
	for _, tc := range []struct {
		name, mime string
		size       int64
		data       []byte
	}{
		{"empty", "image/png", 0, nil}, {"not-image", "image/jpeg", 4, []byte("text")}, {"oversize-image", "image/jpeg", 10<<20 + 1, nil},
		{"oversize-video", "video/mp4", 50<<20 + 1, nil}, {"unsupported-svg", "image/svg+xml", 5, []byte("<svg>")},
		{"broken-mp4", "video/mp4", 24, bytes.Repeat([]byte{255}, 24)}, {"missing-moov", "video/mp4", 24, atom("ftyp", make([]byte, 16))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewGalleryInspector().Inspect(context.Background(), bytes.NewReader(tc.data), tc.mime, tc.size); err == nil {
				t.Fatal("accepted invalid media")
			}
		})
	}
	data := mp4Fixture()
	data[0] = 255
	if _, err := NewGalleryInspector().Inspect(context.Background(), bytes.NewReader(data), "video/mp4", int64(len(data))); err == nil {
		t.Fatal("accepted overflowing box")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewGalleryInspector().Inspect(ctx, bytes.NewReader(nil), "image/png", 1); err == nil {
		t.Fatal("ignored cancellation")
	}
}
