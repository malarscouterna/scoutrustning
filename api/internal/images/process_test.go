package images

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"testing"

	"github.com/davidbyttow/govips/v2/vips"
)

func TestMain(m *testing.M) {
	InitVips()
	code := m.Run()
	ShutdownVips()
	os.Exit(code)
}

// makeTestJPEG builds a small gradient JPEG in memory. A gradient gives the
// blurred background something to work with, unlike a solid colour.
func makeTestJPEG(t *testing.T, width, height int) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(x * 255 / width),
				G: uint8(y * 255 / height),
				B: 128,
				A: 255,
			})
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode test jpeg: %v", err)
	}
	return buf.Bytes()
}

// assertWebpSize decodes WebP bytes with govips and checks the dimensions.
func assertWebpSize(t *testing.T, data []byte, wantWidth, wantHeight int) {
	t.Helper()

	img, err := vips.NewImageFromBuffer(data)
	if err != nil {
		t.Fatalf("decode generated webp: %v", err)
	}
	defer img.Close()

	if img.Width() != wantWidth || img.Height() != wantHeight {
		t.Fatalf("generated webp is %dx%d, want %dx%d", img.Width(), img.Height(), wantWidth, wantHeight)
	}
}

func TestProcessProductImageSquareVariant(t *testing.T) {
	tests := []struct {
		name   string
		format string
		width  int
		height int
	}{
		{name: "landscape", format: "landscape", width: 800, height: 600},
		{name: "portrait", format: "portrait", width: 600, height: 800},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ProcessProductImage(bytes.NewReader(makeTestJPEG(t, tc.width, tc.height)), tc.format)
			if err != nil {
				t.Fatalf("ProcessProductImage: %v", err)
			}
			if len(result.Square) == 0 {
				t.Fatal("expected a square variant")
			}
			assertWebpSize(t, result.Square, SquareThumbSize, SquareThumbSize)
		})
	}
}

func TestProcessProductImageSquareFormatSkipsSquareVariant(t *testing.T) {
	result, err := ProcessProductImage(bytes.NewReader(makeTestJPEG(t, 600, 600)), "square")
	if err != nil {
		t.Fatalf("ProcessProductImage: %v", err)
	}
	if len(result.Square) != 0 {
		t.Fatalf("expected no square variant for square format, got %d bytes", len(result.Square))
	}
}

func TestProcessSquareThumbnailLandscape(t *testing.T) {
	data, err := ProcessSquareThumbnail(makeTestJPEG(t, 800, 600))
	if err != nil {
		t.Fatalf("ProcessSquareThumbnail: %v", err)
	}
	assertWebpSize(t, data, SquareThumbSize, SquareThumbSize)
}

func TestProcessSquareThumbnailPortrait(t *testing.T) {
	data, err := ProcessSquareThumbnail(makeTestJPEG(t, 600, 800))
	if err != nil {
		t.Fatalf("ProcessSquareThumbnail: %v", err)
	}
	assertWebpSize(t, data, SquareThumbSize, SquareThumbSize)
}

func TestProcessSquareThumbnailAlreadySquare(t *testing.T) {
	_, err := ProcessSquareThumbnail(makeTestJPEG(t, 600, 600))
	if !errors.Is(err, ErrAlreadySquare) {
		t.Fatalf("expected ErrAlreadySquare, got %v", err)
	}
}
