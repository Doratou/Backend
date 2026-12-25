package media

import (
	"encoding/binary"
	"image"
	"image/color"
)

// Read just the EXIF orientation, without exposing camera/GPS metadata. Offsets
// are bounded to the APP1 segment and malformed EXIF falls back to orientation 1.
func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 255 || data[1] != 216 {
		return 1
	}
	for at := 2; at+4 <= len(data); {
		if data[at] != 255 {
			return 1
		}
		marker := data[at+1]
		at += 2
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		if marker == 255 {
			at--
			continue
		}
		length := int(binary.BigEndian.Uint16(data[at : at+2]))
		if length < 2 || length > len(data)-at {
			return 1
		}
		segment := data[at+2 : at+length]
		at += length
		if marker != 0xE1 || len(segment) < 14 || string(segment[:6]) != "Exif\x00\x00" {
			continue
		}
		tiff := segment[6:]
		var order binary.ByteOrder
		if string(tiff[:2]) == "II" {
			order = binary.LittleEndian
		} else if string(tiff[:2]) == "MM" {
			order = binary.BigEndian
		} else {
			return 1
		}
		if order.Uint16(tiff[2:4]) != 42 {
			return 1
		}
		offset := uint64(order.Uint32(tiff[4:8]))
		if offset > uint64(len(tiff)-2) {
			return 1
		}
		count := int(order.Uint16(tiff[offset : offset+2]))
		start := int(offset) + 2
		for i := 0; i < count; i++ {
			if start > len(tiff)-12 {
				return 1
			}
			entry := tiff[start : start+12]
			start += 12
			if order.Uint16(entry[:2]) == 0x0112 && order.Uint16(entry[2:4]) == 3 && order.Uint32(entry[4:8]) == 1 {
				orientation := int(order.Uint16(entry[8:10]))
				if orientation >= 1 && orientation <= 8 {
					return orientation
				}
				return 1
			}
		}
		return 1
	}
	return 1
}

type orientedJPEG struct {
	source        image.Image
	orientation   int
	width, height int
}

func orientJPEG(source image.Image, orientation int) image.Image {
	if orientation == 1 {
		return source
	}
	b := source.Bounds()
	return orientedJPEG{source, orientation, b.Dx(), b.Dy()}
}
func (i orientedJPEG) ColorModel() color.Model { return i.source.ColorModel() }
func (i orientedJPEG) Bounds() image.Rectangle {
	if i.orientation >= 5 {
		return image.Rect(0, 0, i.height, i.width)
	}
	return image.Rect(0, 0, i.width, i.height)
}
func (i orientedJPEG) At(x, y int) color.Color {
	var sx, sy int
	switch i.orientation {
	case 2:
		sx, sy = i.width-1-x, y
	case 3:
		sx, sy = i.width-1-x, i.height-1-y
	case 4:
		sx, sy = x, i.height-1-y
	case 5:
		sx, sy = y, x
	case 6:
		sx, sy = y, i.height-1-x
	case 7:
		sx, sy = i.width-1-y, i.height-1-x
	case 8:
		sx, sy = i.width-1-y, x
	default:
		sx, sy = x, y
	}
	b := i.source.Bounds()
	return i.source.At(sx+b.Min.X, sy+b.Min.Y)
}
