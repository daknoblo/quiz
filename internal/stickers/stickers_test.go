package stickers

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/png"
	"testing"
)

func TestPaletteImagesAreDistinctAndOpaque(t *testing.T) {
	seen := map[[32]byte]string{}
	for _, style := range All() {
		t.Run(style.Kind, func(t *testing.T) {
			data, err := PNG(style.Kind)
			if err != nil {
				t.Fatal(err)
			}
			hash := sha256.Sum256(data)
			if other, ok := seen[hash]; ok {
				t.Fatalf("%s looks identical to %s", style.Kind, other)
			}
			seen[hash] = style.Kind
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			_, _, _, alpha := img.At(128, 128).RGBA()
			if alpha != 65535 {
				t.Fatal("sticker center is not fully opaque")
			}
		})
	}
}

func TestMaskShapesAndUnknownKinds(t *testing.T) {
	for _, tc := range []struct {
		kind    string
		x, y    int
		covered bool
	}{
		{"circle", 1, 1, false}, {"circle", 8, 8, true},
		{"square", 1, 1, true}, {"robot", 1, 1, true}, {"mosaic", 1, 1, true},
		{"bar", 1, 8, true}, {"bar", 8, 1, false},
	} {
		img := image.NewRGBA(image.Rect(0, 0, 16, 16))
		if err := Draw(img, tc.kind, 8, 8, 8); err != nil {
			t.Fatal(err)
		}
		_, _, _, alpha := img.At(tc.x, tc.y).RGBA()
		if (alpha == 65535) != tc.covered {
			t.Errorf("%s coverage at %d/%d = %d", tc.kind, tc.x, tc.y, alpha)
		}
	}
	if _, err := PNG("unknown"); err == nil {
		t.Fatal("unknown palette image accepted")
	}
	if err := Draw(image.NewRGBA(image.Rect(0, 0, 16, 16)), "unknown", 8, 8, 8); err == nil {
		t.Fatal("unknown mask silently ignored")
	}
}
