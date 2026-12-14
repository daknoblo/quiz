package quiz

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"net/http"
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

func TestStickerCountAndCoverageInImageAPI(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.upload(f.quiz.Persons[1], "")
	covered, bare := f.quiz.Images[0].ID, f.quiz.Images[1].ID
	counts := func() map[string]int {
		var list []struct {
			ID           string          `json:"id"`
			StickerCount *int            `json:"sticker_count"`
			Stickers     json.RawMessage `json:"stickers"`
		}
		f.api("GET", "/quizzes/"+f.quiz.ID+"/images", nil, 200, &list)
		got := map[string]int{}
		for _, image := range list {
			if image.StickerCount == nil {
				t.Fatalf("image %s lacks sticker_count", image.ID)
			}
			got[image.ID] = *image.StickerCount
		}
		return got
	}
	if got := counts(); got[covered] != 0 || got[bare] != 0 {
		t.Fatalf("fresh images report stickers: %v", got)
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/images/"+covered+"/stickers",
		map[string]any{"stickers": []Sticker{{Kind: "robot", X: .3, Y: .4, Size: .4}, {Kind: "hearts", X: .7, Y: .4, Size: .3}}}, 200, &f.quiz)
	if got := counts(); got[covered] != 2 || got[bare] != 0 {
		t.Fatalf("sticker_count does not follow the stickers: %v", got)
	}
	var single struct {
		StickerCount int `json:"sticker_count"`
	}
	f.api("GET", "/quizzes/"+f.quiz.ID+"/images/"+covered, nil, 200, &single)
	if single.StickerCount != 2 {
		t.Fatalf("single image reports %d stickers", single.StickerCount)
	}
	var quiz struct {
		Images []struct {
			ID           string `json:"id"`
			StickerCount int    `json:"sticker_count"`
		} `json:"images"`
	}
	f.api("GET", "/quizzes/"+f.quiz.ID, nil, 200, &quiz)
	for _, image := range quiz.Images {
		if want := map[string]int{covered: 2, bare: 0}[image.ID]; image.StickerCount != want {
			t.Fatalf("quiz detail: image %s has %d stickers, want %d", image.ID, image.StickerCount, want)
		}
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/images/"+covered+"/stickers", map[string]any{"stickers": []Sticker{}}, 200, &f.quiz)
	if got := counts(); got[covered] != 0 {
		t.Fatalf("removing all stickers left a count: %v", got)
	}
}

func TestAdminThumbnailIncludesStickers(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	path := "/quizzes/" + f.quiz.ID + "/images/" + f.quiz.Images[0].ID
	center := func() color.RGBA {
		img, err := png.Decode(bytes.NewReader(f.request(f.admin, "GET", "/api/v1"+path+"/thumbnail", nil,
			map[string]string{"Authorization": "Bearer " + f.app.config.APIToken}, 200)))
		if err != nil {
			t.Fatal(err)
		}
		b := img.Bounds()
		return color.RGBAModel.Convert(img.At(b.Dx()/2, b.Dy()/2)).(color.RGBA)
	}
	before := center()
	f.api("PUT", path+"/stickers", map[string]any{"stickers": []Sticker{{Kind: "square", X: .5, Y: .5, Size: 1}}}, 200, &f.quiz)
	if after := center(); after == before {
		t.Fatal("thumbnail still shows the uncovered original")
	}
	f.api("PUT", path+"/stickers", map[string]any{"stickers": []Sticker{}}, 200, &f.quiz)
	if again := center(); again != before {
		t.Fatalf("removing the stickers did not restore the thumbnail: %v vs %v", again, before)
	}
}

func TestModeratorSeesImagesWithoutCoverageBeforeStart(t *testing.T) {
	f := newFixture(t)
	f.upload(f.quiz.Persons[0], "")
	f.upload(f.quiz.Persons[1], "")
	player := f.openAndJoin("Player")
	csrf := loginAdmin(f)
	moderate := func() map[string]any {
		var state map[string]any
		if err := json.Unmarshal(f.request(f.admin, "GET", "/moderate/"+f.quiz.ID+"/state", nil, nil, 200), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	if got := moderate()["uncovered_images"]; got != float64(2) {
		t.Fatalf("lobby moderator state: uncovered_images=%v, want 2", got)
	}
	f.api("PUT", "/quizzes/"+f.quiz.ID+"/images/"+f.quiz.Images[0].ID+"/stickers",
		map[string]any{"stickers": []Sticker{{Kind: "circle", X: .5, Y: .5, Size: .5}}}, 200, &f.quiz)
	if got := moderate()["uncovered_images"]; got != float64(1) {
		t.Fatalf("after covering one image: uncovered_images=%v, want 1", got)
	}
	if _, present := f.statePayload(player)["uncovered_images"]; present {
		t.Fatal("participant state exposes the coverage")
	}
	f.request(f.admin, "POST", "/moderate/"+f.quiz.ID+"/control/start", nil, map[string]string{"X-CSRF-Token": csrf}, 200)
	if _, present := moderate()["uncovered_images"]; present {
		t.Fatal("coverage is still reported after the start")
	}
}

func (f *fixture) statePayload(client *http.Client) map[string]any {
	f.t.Helper()
	var state map[string]any
	if err := json.Unmarshal(f.request(client, "GET", "/public/quizzes/"+f.quiz.ID+"/state", nil, nil, 200), &state); err != nil {
		f.t.Fatal(err)
	}
	return state
}
