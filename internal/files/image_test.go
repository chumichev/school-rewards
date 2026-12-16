package files

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

// jpegWithExif builds a JPEG carrying an EXIF block with orientation and a GPS-ish marker string.
func jpegWithExif(t *testing.T, w, h, orientation int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 0, 255})
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, img, nil)
	raw := b.Bytes()
	// TIFF: little-endian, one IFD entry (Orientation), then a secret string.
	tiff := []byte("II*\x00\x08\x00\x00\x00\x01\x00")
	entry := make([]byte, 12)
	binary.LittleEndian.PutUint16(entry[0:], 0x0112)
	binary.LittleEndian.PutUint16(entry[2:], 3)
	binary.LittleEndian.PutUint32(entry[4:], 1)
	binary.LittleEndian.PutUint16(entry[8:], uint16(orientation))
	tiff = append(tiff, entry...)
	tiff = append(tiff, 0, 0, 0, 0)
	tiff = append(tiff, []byte("GPS-SECRET-55.75,37.61")...)
	app1 := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(app1)+2))
	seg = append(seg, app1...)
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg...)
	return append(out, raw[2:]...)
}

func TestProcessStripsExifAndRotates(t *testing.T) {
	src := jpegWithExif(t, 40, 20, 6) // 6 = rotate 90° clockwise
	if jpegOrientation(src) != 6 {
		t.Fatal("orientation not read")
	}
	p, err := Process(src, 2048, 10)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(p.Full, []byte("GPS-SECRET")) || bytes.Contains(p.Full, []byte("Exif")) {
		t.Fatal("metadata survived")
	}
	if p.Width != 20 || p.Height != 40 {
		t.Fatalf("not rotated: %dx%d", p.Width, p.Height)
	}
	th, _, _ := image.DecodeConfig(bytes.NewReader(p.Thumb))
	if th.Width != 5 || th.Height != 10 {
		t.Fatalf("thumb %dx%d", th.Width, th.Height)
	}
}

func TestProcessRejectsNonImage(t *testing.T) {
	if _, err := Process([]byte("hello"), 100, 10); err != ErrNotImage {
		t.Fatal(err)
	}
}
