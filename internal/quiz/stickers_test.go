package quiz

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	stickerart "github.com/daknoblo/quiz/internal/stickers"
)

func TestExpandedStickersAreFlattenedIntoOpaqueGameImages(t *testing.T) {
	original := image.NewRGBA(image.Rect(0, 0, 100, 100))
	source := color.RGBA{R: 123, G: 45, B: 67, A: 255}
	draw.Draw(original, original.Bounds(), image.NewUniform(source), image.Point{}, draw.Src)
	for _, style := range stickerart.All() {
		t.Run(style.Kind, func(t *testing.T) {
			v := Sticker{Kind: style.Kind, X: .5, Y: .5, Size: .8}
			if !validSticker(v) {
				t.Fatal("catalogue style is rejected by API validation")
			}
			img, err := renderStickers(original, []Sticker{v})
			if err != nil {
				t.Fatal(err)
			}
			if img.RGBAAt(50, 50) == source {
				t.Fatal("original center remains visible")
			}
			var data bytes.Buffer
			if err := png.Encode(&data, img); err != nil {
				t.Fatal(err)
			}
			if data.Bytes()[25] != 2 {
				t.Fatal("game image must be opaque RGB without layers")
			}
		})
	}
	if _, err := renderStickers(original, []Sticker{{Kind: "unknown", X: .5, Y: .5, Size: .8}}); err == nil {
		t.Fatal("invalid sticker produced an unmasked success response")
	}
}

func TestNewStickerStylesSaveAndHaveLocalPaletteAssets(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/images/"+f.quiz.Images[0].ID+"/stickers",
		map[string]any{"stickers": []Sticker{{Kind: "robot", X: .3, Y: .4, Size: .4}, {Kind: "hearts", X: .7, Y: .4, Size: .3}, {Kind: "mosaic", X: .5, Y: .8, Size: .3}}},
		200, &f.quiz)
	if len(f.quiz.Images[0].Stickers) != 3 || f.quiz.Images[0].Stickers[0].Kind != "robot" {
		t.Fatal("new kinds were not persisted")
	}
	guest := testClient(t)
	raw := f.request(guest, "GET", "/assets/stickers/hearts", nil, nil, 200)
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	f.request(guest, "GET", "/assets/stickers/unknown", nil, nil, 404)
}
