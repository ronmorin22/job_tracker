package appicon

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"os"
	"testing"
)

func TestICO(t *testing.T) {
	ico := ICO()
	le := binary.LittleEndian
	if le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 {
		t.Fatalf("bad ICO header % x", ico[:6])
	}
	count := int(le.Uint16(ico[4:]))
	if count == 0 {
		t.Fatal("no images")
	}
	for i := 0; i < count; i++ {
		e := ico[6+16*i:]
		want := int(e[0])
		if want == 0 {
			want = 256
		}
		size, off := le.Uint32(e[8:]), le.Uint32(e[12:])
		img, err := png.Decode(bytes.NewReader(ico[off : off+size]))
		if err != nil {
			t.Fatalf("image %d: %v", i, err)
		}
		if b := img.Bounds(); b.Dx() != want || b.Dy() != want {
			t.Errorf("image %d: got %dx%d, directory says %d", i, b.Dx(), b.Dy(), want)
		}
	}
	// Set APPICON_PREVIEW=path.png to look at the icon.
	if p := os.Getenv("APPICON_PREVIEW"); p != "" {
		os.WriteFile(p, PNG(), 0o644)
	}
}
