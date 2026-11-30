package images

import (
	"errors"
	"fmt"
	"io"

	"github.com/davidbyttow/govips/v2/vips"
	"github.com/google/uuid"
)

const (
	SourceMaxEdge       = 2560
	SourceMaxEdgeSquare = 2048
	SourceQuality       = 85
	ThumbHeight         = 400
	ThumbQuality        = 75
	// Square product cards (grid tiles on the browse page) need a square
	// variant even for landscape/portrait images. The source is contained
	// over a blurred, cover-cropped copy of itself so no content is lost.
	SquareThumbSize    = 512
	SquareThumbQuality = 75
	MaxUploadSize      = 25 << 20 // 25MB
	// Logos are small, simple graphics - 25MB (sized for product/issue photos) is
	// an oversized allowance that likely signals a wrong file was picked.
	LogoMaxUploadSize = 5 << 20 // 5MB
)

// Format aspect ratios (w:h)
var formatAspect = map[string][2]int{
	"landscape": {4, 3},
	"portrait":  {3, 4},
	"square":    {1, 1},
}

// Thumbnail dimensions at 400px height
var formatThumb = map[string][2]int{
	"landscape": {533, 400},
	"portrait":  {300, 400},
	"square":    {400, 400},
}

// ErrAlreadySquare is returned by ProcessSquareThumbnail when the source image
// already has a 1:1 aspect ratio. Callers should serve the existing thumbnail
// instead of creating a padded square variant.
var ErrAlreadySquare = errors.New("image is already square")

type ProcessResult struct {
	ID        string
	Source    []byte
	Thumbnail []byte
	// Square is the 512x512 blurred-cover variant. It is nil for square-format
	// product images, which already have a square thumbnail.
	Square []byte
}

func InitVips() {
	vips.LoggingSettings(nil, vips.LogLevelWarning)
	vips.Startup(nil)
}

func ShutdownVips() {
	vips.Shutdown()
}

// ProcessProductImage loads an image, strips EXIF, auto-rotates, center-crops to the given format, and produces source + thumbnail WebP.
func ProcessProductImage(r io.Reader, format string) (*ProcessResult, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}

	img, err := vips.NewImageFromBuffer(data)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	defer img.Close()

	if err := img.AutoRotate(); err != nil {
		return nil, fmt.Errorf("auto-rotate: %w", err)
	}

	aspect, ok := formatAspect[format]
	if !ok {
		aspect = formatAspect["landscape"]
	}
	if err := centerCrop(img, aspect[0], aspect[1]); err != nil {
		return nil, fmt.Errorf("crop: %w", err)
	}

	thumb := formatThumb[format]
	if thumb == [2]int{} {
		thumb = formatThumb["landscape"]
	}

	maxEdge := SourceMaxEdge
	if format == "square" {
		maxEdge = SourceMaxEdgeSquare
	}

	result, err := encodeVariants(img, thumb[0], thumb[1], maxEdge)
	if err != nil {
		return nil, err
	}

	// Square-format images already fill a 1:1 thumbnail; no padded variant
	// needed. Every other format gets a 512x512 blurred-cover variant.
	if format != "square" {
		square, err := generateSquareVariant(img)
		if err != nil {
			return nil, fmt.Errorf("square variant: %w", err)
		}
		result.Square = square
	}

	return result, nil
}

// ProcessSquareThumbnail builds a 512x512 blurred-cover square variant from an
// already-processed source image (e.g. {id}.webp). It returns ErrAlreadySquare
// when the source is 1:1, in which case the caller should serve the thumbnail.
func ProcessSquareThumbnail(data []byte) ([]byte, error) {
	img, err := vips.NewImageFromBuffer(data)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	defer img.Close()

	if err := img.AutoRotate(); err != nil {
		return nil, fmt.Errorf("auto-rotate: %w", err)
	}

	if img.Width() == img.Height() {
		return nil, ErrAlreadySquare
	}

	img.RemoveMetadata()
	return generateSquareVariant(img)
}

// generateSquareVariant composes a contained copy of img over a blurred,
// cover-cropped, slightly darkened/desaturated copy of itself. This fills the
// square canvas with related colour instead of letterbox bars.
func generateSquareVariant(img *vips.ImageRef) ([]byte, error) {
	// Background: cover-crop to fill 512x512, blur heavily, then darken and
	// desaturate a little so the sharp foreground stands out.
	bg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for square background: %w", err)
	}
	defer bg.Close()

	if err := bg.ThumbnailWithSize(SquareThumbSize, SquareThumbSize, vips.InterestingCentre, vips.SizeBoth); err != nil {
		return nil, fmt.Errorf("resize square background: %w", err)
	}
	if err := bg.GaussianBlur(18); err != nil {
		return nil, fmt.Errorf("blur square background: %w", err)
	}
	if err := bg.Modulate(0.85, 0.9, 0); err != nil {
		return nil, fmt.Errorf("modulate square background: %w", err)
	}

	// Foreground: fit within 512x512 without cropping or upscaling.
	fg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for square foreground: %w", err)
	}
	defer fg.Close()

	if err := fg.ThumbnailWithSize(SquareThumbSize, SquareThumbSize, vips.InterestingNone, vips.SizeDown); err != nil {
		return nil, fmt.Errorf("resize square foreground: %w", err)
	}

	x := (SquareThumbSize - fg.Width()) / 2
	y := (SquareThumbSize - fg.Height()) / 2
	if err := bg.Composite(fg, vips.BlendModeOver, x, y); err != nil {
		return nil, fmt.Errorf("composite square foreground: %w", err)
	}

	data, err := encodeWebp(bg, SquareThumbQuality)
	if err != nil {
		return nil, fmt.Errorf("encode square webp: %w", err)
	}
	return data, nil
}

// ProcessIssueImage loads an image, strips EXIF, auto-rotates, and produces source + thumbnail WebP. No crop — thumbnail is resized to fit within 400px height.
func ProcessIssueImage(r io.Reader) (*ProcessResult, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read input: %w", err)
	}

	img, err := vips.NewImageFromBuffer(data)
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	defer img.Close()

	if err := img.AutoRotate(); err != nil {
		return nil, fmt.Errorf("auto-rotate: %w", err)
	}

	img.RemoveMetadata()
	id := uuid.New().String()

	// Source: resize longest edge, no crop
	sourceImg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for source: %w", err)
	}
	defer sourceImg.Close()
	if err := resizeLongestEdge(sourceImg, SourceMaxEdge); err != nil {
		return nil, fmt.Errorf("resize source: %w", err)
	}
	sourceBytes, _, err := sourceImg.ExportWebp(&vips.WebpExportParams{Quality: SourceQuality})
	if err != nil {
		return nil, fmt.Errorf("encode source webp: %w", err)
	}

	// Thumbnail: resize longest edge to ThumbHeight, no crop
	thumbImg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for thumb: %w", err)
	}
	defer thumbImg.Close()
	if err := resizeLongestEdge(thumbImg, ThumbHeight); err != nil {
		return nil, fmt.Errorf("resize thumb: %w", err)
	}
	thumbBytes, _, err := thumbImg.ExportWebp(&vips.WebpExportParams{Quality: ThumbQuality})
	if err != nil {
		return nil, fmt.Errorf("encode thumb webp: %w", err)
	}

	return &ProcessResult{ID: id, Source: sourceBytes, Thumbnail: thumbBytes}, nil
}

func centerCrop(img *vips.ImageRef, aspectW, aspectH int) error {
	w := img.Width()
	h := img.Height()

	targetW := w
	targetH := w * aspectH / aspectW
	if targetH > h {
		targetH = h
		targetW = h * aspectW / aspectH
	}

	left := (w - targetW) / 2
	top := (h - targetH) / 2

	return img.ExtractArea(left, top, targetW, targetH)
}

func encodeVariants(img *vips.ImageRef, thumbW, thumbH, maxEdge int) (*ProcessResult, error) {
	id := uuid.New().String()

	img.RemoveMetadata()

	// Source variant: resize longest edge
	sourceImg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for source: %w", err)
	}
	defer sourceImg.Close()

	if err := resizeLongestEdge(sourceImg, maxEdge); err != nil {
		return nil, fmt.Errorf("resize source: %w", err)
	}

	sourceBytes, err := encodeWebp(sourceImg, SourceQuality)
	if err != nil {
		return nil, fmt.Errorf("encode source webp: %w", err)
	}

	// Thumbnail variant
	thumbImg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for thumb: %w", err)
	}
	defer thumbImg.Close()

	if err := thumbImg.Thumbnail(thumbW, thumbH, vips.InterestingCentre); err != nil {
		return nil, fmt.Errorf("resize thumb: %w", err)
	}

	thumbBytes, err := encodeWebp(thumbImg, ThumbQuality)
	if err != nil {
		return nil, fmt.Errorf("encode thumb webp: %w", err)
	}

	return &ProcessResult{
		ID:        id,
		Source:    sourceBytes,
		Thumbnail: thumbBytes,
	}, nil
}

// encodeWebp encodes an image as lossy WebP at the given quality.
func encodeWebp(img *vips.ImageRef, quality int) ([]byte, error) {
	data, _, err := img.ExportWebp(&vips.WebpExportParams{
		Quality:  quality,
		Lossless: false,
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}

func resizeLongestEdge(img *vips.ImageRef, maxEdge int) error {
	w := img.Width()
	h := img.Height()

	if w <= maxEdge && h <= maxEdge {
		return nil
	}

	scale := float64(maxEdge) / float64(w)
	if h > w {
		scale = float64(maxEdge) / float64(h)
	}

	return img.Resize(scale, vips.KernelLanczos3)
}

// LogoMaxWidth / LogoMaxHeight define the bounding box for the web WebP variant.
// Height is the binding constraint for typical wide logos.
const (
	LogoMaxWidth  = 1600
	LogoMaxHeight = 300
	// Email PNG is sized for display at ~60px rendered height (2x retina).
	LogoEmailMaxWidth  = 600
	LogoEmailMaxHeight = 120
	// Square logo/icon variant, for narrow displays where a wide banner
	// logo would be squeezed illegibly small. Web display only, no email use.
	LogoSquareMaxSize = 400
	// Lossy fallback quality, used only when the lossless encode exceeds
	// LogoLosslessMaxBytes - visually indistinguishable from lossless for
	// typical flat-color/text logos, at a fraction of the file size.
	LogoWebpQuality = 90
	// Logos are simple, small graphics - if a lossless encode exceeds this,
	// something unusual is going on (large photo, gradients, noise) and it's
	// not worth the size cost; fall back to lossy instead.
	LogoLosslessMaxBytes = 300 * 1024
)

// LogoResult holds both variants produced from one govips decode pass.
type LogoResult struct {
	ID   string
	WebP []byte // for web display (lossless WebP, falling back to lossy above LogoLosslessMaxBytes)
	PNG  []byte // for email (universal client support)
}

// ProcessLogoImage decodes an uploaded logo, strips EXIF, and produces:
//   - a WebP sized to fit within LogoMaxWidth × LogoMaxHeight - lossless unless
//     that exceeds LogoLosslessMaxBytes, in which case it falls back to lossy
//   - a PNG sized to fit within LogoEmailMaxWidth × LogoEmailMaxHeight
//
// Both are derived from the same in-memory decoded image — no re-encoding chain.
func ProcessLogoImage(r io.Reader) (*LogoResult, error) {
	img, id, err := decodeLogoUpload(r)
	if err != nil {
		return nil, err
	}
	defer img.Close()

	// Web variant: WebP, fit within LogoMaxWidth × LogoMaxHeight
	webImg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for webp: %w", err)
	}
	defer webImg.Close()
	if err := fitWithin(webImg, LogoMaxWidth, LogoMaxHeight); err != nil {
		return nil, fmt.Errorf("resize webp: %w", err)
	}
	webpBytes, err := exportLogoWebp(webImg)
	if err != nil {
		return nil, fmt.Errorf("encode webp: %w", err)
	}

	// Email variant: PNG, fit within LogoEmailMaxWidth × LogoEmailMaxHeight
	emailImg, err := img.Copy()
	if err != nil {
		return nil, fmt.Errorf("copy for png: %w", err)
	}
	defer emailImg.Close()
	if err := fitWithin(emailImg, LogoEmailMaxWidth, LogoEmailMaxHeight); err != nil {
		return nil, fmt.Errorf("resize png: %w", err)
	}
	pngBytes, _, err := emailImg.ExportPng(&vips.PngExportParams{})
	if err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}

	return &LogoResult{ID: id, WebP: webpBytes, PNG: pngBytes}, nil
}

// SquareLogoResult holds the square logo/icon variant.
type SquareLogoResult struct {
	ID   string
	WebP []byte // web display only (lossless WebP, falling back to lossy above LogoLosslessMaxBytes)
}

// ProcessSquareLogoImage decodes an uploaded square logo/icon, strips EXIF, and
// produces a WebP fit within LogoSquareMaxSize × LogoSquareMaxSize - lossless
// unless that exceeds LogoLosslessMaxBytes, in which case it falls back to lossy.
func ProcessSquareLogoImage(r io.Reader) (*SquareLogoResult, error) {
	img, id, err := decodeLogoUpload(r)
	if err != nil {
		return nil, err
	}
	defer img.Close()

	if err := fitWithin(img, LogoSquareMaxSize, LogoSquareMaxSize); err != nil {
		return nil, fmt.Errorf("resize square webp: %w", err)
	}
	webpBytes, err := exportLogoWebp(img)
	if err != nil {
		return nil, fmt.Errorf("encode square webp: %w", err)
	}

	return &SquareLogoResult{ID: id, WebP: webpBytes}, nil
}

// exportLogoWebp encodes img as lossless WebP, falling back to lossy
// (LogoWebpQuality) only if the lossless encode exceeds LogoLosslessMaxBytes.
func exportLogoWebp(img *vips.ImageRef) ([]byte, error) {
	lossless, _, err := img.ExportWebp(&vips.WebpExportParams{Lossless: true})
	if err != nil {
		return nil, err
	}
	if len(lossless) <= LogoLosslessMaxBytes {
		return lossless, nil
	}
	lossy, _, err := img.ExportWebp(&vips.WebpExportParams{Quality: LogoWebpQuality})
	if err != nil {
		return nil, err
	}
	return lossy, nil
}

// decodeLogoUpload reads, decodes, auto-rotates, and strips metadata from an
// uploaded logo image. Shared by the wide and square logo processors.
func decodeLogoUpload(r io.Reader) (*vips.ImageRef, string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, "", fmt.Errorf("read input: %w", err)
	}

	img, err := vips.NewImageFromBuffer(data)
	if err != nil {
		return nil, "", fmt.Errorf("decode image: %w", err)
	}

	if err := img.AutoRotate(); err != nil {
		img.Close()
		return nil, "", fmt.Errorf("auto-rotate: %w", err)
	}
	img.RemoveMetadata()

	return img, uuid.New().String(), nil
}

// fitWithin resizes img to fit within maxW × maxH preserving aspect ratio.
// Does nothing if the image already fits.
func fitWithin(img *vips.ImageRef, maxW, maxH int) error {
	w := img.Width()
	h := img.Height()
	if w <= maxW && h <= maxH {
		return nil
	}
	scaleW := float64(maxW) / float64(w)
	scaleH := float64(maxH) / float64(h)
	scale := scaleW
	if scaleH < scaleW {
		scale = scaleH
	}
	return img.Resize(scale, vips.KernelLanczos3)
}

// ConvertToJPEG converts WebP bytes to JPEG for download/sharing.
func ConvertToJPEG(webpData []byte) ([]byte, error) {
	img, err := vips.NewImageFromBuffer(webpData)
	if err != nil {
		return nil, fmt.Errorf("decode webp: %w", err)
	}
	defer img.Close()

	data, _, err := img.ExportJpeg(&vips.JpegExportParams{
		Quality: 85,
	})
	if err != nil {
		return nil, fmt.Errorf("encode jpeg: %w", err)
	}
	return data, nil
}
