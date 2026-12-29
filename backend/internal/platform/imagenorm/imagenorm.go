// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package imagenorm turns an untrusted source image into pixels this server
// owns. Callers choose the display shape: SquarePNG centres a mark on a square
// canvas, while FitPNG keeps a wordmark's natural aspect. This package is
// technical plumbing — it holds no opinion about what the picture is FOR, so
// the dimension and aspect policy stays with the caller.
//
// Two properties make it safe to point at bytes a third-party website served:
//   - Nothing passes through. Every output is this package's own PNG encoder's
//     work, so markup smuggled inside an image-typed response cannot reach a
//     caller that serves the result back. An SVG is not an exception: it is
//     rasterized on the way in (svg.go), so what leaves is pixels, never the
//     document — and a scripted one has nothing left to script.
//   - Declared dimensions are checked before pixels are allocated, so a
//     kilobyte-sized header claiming 30000x30000 is refused rather than
//     turned into gigabytes of image buffer.
//   - Decode work is bounded: a JPEG with more scans than any encoder writes
//     is refused, and decodes share a fixed number of cores.
package imagenorm

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	// Registered for image.Decode's format sniffing: GIF and JPEG are the
	// other two shapes a site's mark commonly arrives in.
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"runtime"
	"time"

	xdraw "golang.org/x/image/draw"
	// WebP is the one modern image format the stdlib carries no decoder for,
	// and a site that ships its mark as one is not unusual.
	_ "golang.org/x/image/webp"
)

// MaxMarkBytes is what a company mark may arrive as. Generous because refusing a
// contact's own file costs them image software, while accepting it costs one decode
// of an image this server immediately shrinks.
const MaxMarkBytes = 5_000_000

// MaxReadImageBytes bounds one image a model reads, before and after any
// conversion. Inline bytes are base64 on every carrying adapter, so this is
// about 10.7 MB of request body, an order of magnitude under the vendors'
// ceilings. An upload route that hands an image to a reading reads no more
// than this, so a larger file is never buffered.
const MaxReadImageBytes = 8 << 20

// ContentType is the media type of every normalized image this package
// produces. Callers store it beside the bytes rather than carrying the
// source's own type: the source format is not what gets served.
const ContentType = "image/png"

// MaxSourcePixels bounds a decode. An image header is cheap to forge and
// costs the decoder its whole canvas to believe. The declared size is
// therefore refused before any of it is allocated.
//
// The bound is deliberately well under what a machine could survive, because
// the cost per pixel is not fixed: a 16-bit RGBA PNG allocates 8 bytes per
// pixel, twice what the common 8-bit case suggests, and the deep-read queue
// runs several of these at once. 8 Mpx is a 2828x2828 source — far past any
// logo or sharing image a site actually publishes — and caps one decode near
// 64 MiB even in the widest pixel format.
const MaxSourcePixels = 8 << 20

// MaxSourceSide bounds one side of a decoded image. Scaling holds a row for
// every source line, so a strip within MaxSourcePixels still costs far more
// than a square of the same area.
const MaxSourceSide = 16 << 10

// ErrUnsupported reports bytes this package cannot turn into a picture: a
// format it carries no decoder for (SVG, a bitmap-only ICO), a truncated
// body, or something that was never an image. It is a property of the input,
// not a fault — callers treat it as "this candidate is unusable" and move on.
var ErrUnsupported = errors.New("imagenorm: unsupported or undecodable image")

// ErrTooManyPixels is a readable image past MaxSourcePixels or MaxSourceSide. It wraps ErrUnsupported, so a
// candidate chain still skips it, while an upload route can name the bound to its sender.
var ErrTooManyPixels = fmt.Errorf("%w: the image has more pixels than one decode may hold", ErrUnsupported)

// decodeSlots leaves one core free of decoding, so a burst of uploads cannot
// take the cores that serve requests.
var decodeSlots = make(chan struct{}, max(1, runtime.GOMAXPROCS(0)-1))

// decodeQueue bounds the decodes waiting for a slot. Each holds its whole source, so an
// unbounded queue is a burst of uploads held in memory.
var decodeQueue = make(chan struct{}, 4*cap(decodeSlots))

// decodeSlotWait bounds one wait for a slot, well inside a request's own deadline.
const decodeSlotWait = 10 * time.Second

// decodePixels is the pixel decode every bound above stands in front of. A test counts its
// calls to prove a refusal came before any pixel work.
var decodePixels = image.Decode

// ErrDecodeBusy reports that no decode slot freed in time. It is a property of the load, not
// of the input: the same bytes may decode on a retry.
var ErrDecodeBusy = errors.New("imagenorm: every decode slot stayed busy")

// Decode decodes an untrusted image. Beyond the stdlib's PNG/JPEG/GIF it
// handles WebP, and it unwraps the ICO container by extracting the largest
// PNG frame inside it. A legacy ICO carrying only bitmap frames is
// ErrUnsupported: this package owns no decoder for their stride and
// transparency-mask rules. A call waits for a free decode slot first, and is
// ErrDecodeBusy when the queue is full or no slot frees in decodeSlotWait.
func Decode(src []byte) (image.Image, error) {
	release, err := acquireDecodeSlot()
	if err != nil {
		return nil, err
	}
	defer release()
	return decodeWithinCaps(src)
}

func acquireDecodeSlot() (release func(), err error) {
	select {
	case decodeQueue <- struct{}{}:
	default:
		return nil, ErrDecodeBusy
	}
	defer func() { <-decodeQueue }()
	wait := time.NewTimer(decodeSlotWait)
	defer wait.Stop()
	select {
	case decodeSlots <- struct{}{}:
		return func() { <-decodeSlots }, nil
	case <-wait.C:
		return nil, ErrDecodeBusy
	}
}

func decodeWithinCaps(src []byte) (image.Image, error) {
	if looksLikeSVG(src) {
		// A vector mark has no pixels of its own, so it is drawn here rather
		// than decoded — and never kept as the document it arrived as.
		return rasterizeSVG(src)
	}
	if frame, isICO := icoPNGFrame(src); isICO {
		if frame == nil {
			return nil, fmt.Errorf("%w: the ICO carries no PNG frame", ErrUnsupported)
		}
		src = frame
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, fmt.Errorf("%w: it declares a %dx%d canvas", ErrUnsupported, config.Width, config.Height)
	}
	if int64(config.Width)*int64(config.Height) > MaxSourcePixels {
		return nil, fmt.Errorf("%w: %dx%d exceeds the %d-pixel decode cap",
			ErrTooManyPixels, config.Width, config.Height, MaxSourcePixels)
	}
	if max(config.Width, config.Height) > MaxSourceSide {
		return nil, fmt.Errorf("%w: %dx%d is longer than %d on one side",
			ErrTooManyPixels, config.Width, config.Height, MaxSourceSide)
	}
	if bytes.HasPrefix(src, jpegMagic) {
		if err := checkJPEGScans(src, config.Width, config.Height); err != nil {
			return nil, err
		}
	}
	img, _, err := decodePixels(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnsupported, err)
	}
	return img, nil
}

// FitPNG re-encodes img as a PNG that keeps the source's aspect ratio. Its
// longest side is capped at maxEdge and a smaller source is never enlarged.
// This is the shape for a wordmark: unlike SquarePNG it adds no transparent
// canvas around a wide logo, so a wide display can use the pixels it stored.
// It waits for a decode slot as Decode does, and is ErrDecodeBusy without one.
func FitPNG(img image.Image, maxEdge int) ([]byte, error) {
	if maxEdge <= 0 {
		return nil, fmt.Errorf("imagenorm: a fitted image needs a positive edge, got %d", maxEdge)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("%w: it decoded to a %dx%d canvas", ErrUnsupported, width, height)
	}

	long := max(width, height)
	scale := min(1, float64(maxEdge)/float64(long))
	fitWidth := max(1, int(float64(width)*scale+0.5))
	fitHeight := max(1, int(float64(height)*scale+0.5))
	release, err := acquireDecodeSlot()
	if err != nil {
		return nil, err
	}
	defer release()
	fitted := image.NewNRGBA(image.Rect(0, 0, fitWidth, fitHeight))
	xdraw.CatmullRom.Scale(fitted, fitted.Bounds(), img, bounds, xdraw.Src, nil)

	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, fitted); err != nil {
		return nil, fmt.Errorf("imagenorm: encoding the fitted PNG: %w", err)
	}
	return out.Bytes(), nil
}

// TrimTransparentPNG removes only fully transparent canvas around a PNG. A
// logo is trimmed once when it is stored, and a logo stored before that is
// trimmed when it is served: those objects can carry a wide wordmark centred
// in a square transparent canvas. A painted square logo is returned
// byte-for-byte, while a letterboxed wordmark becomes the wide image the
// contact originally supplied.
func TrimTransparentPNG(src []byte) ([]byte, error) {
	img, err := Decode(src)
	if err != nil {
		return nil, fmt.Errorf("imagenorm: decoding the stored PNG for display: %w", err)
	}
	canvas := img.Bounds()
	visible, painted := paintedBounds(img)
	if !painted || visible == canvas {
		return src, nil
	}

	trimmed := image.NewNRGBA(image.Rect(0, 0, visible.Dx(), visible.Dy()))
	draw.Draw(trimmed, trimmed.Bounds(), img, visible.Min, draw.Src)
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, trimmed); err != nil {
		return nil, fmt.Errorf("imagenorm: encoding the trimmed PNG: %w", err)
	}
	return out.Bytes(), nil
}

func paintedBounds(img image.Image) (image.Rectangle, bool) {
	canvas := img.Bounds()
	minX, minY := canvas.Max.X, canvas.Max.Y
	maxX, maxY := canvas.Min.X, canvas.Min.Y
	for y := canvas.Min.Y; y < canvas.Max.Y; y++ {
		for x := canvas.Min.X; x < canvas.Max.X; x++ {
			_, _, _, alpha := img.At(x, y).RGBA()
			if alpha == 0 {
				continue
			}
			minX, minY = min(minX, x), min(minY, y)
			maxX, maxY = max(maxX, x+1), max(maxY, y+1)
		}
	}
	if minX == canvas.Max.X {
		return image.Rectangle{}, false
	}
	return image.Rect(minX, minY, maxX, maxY), true
}

// SquarePNG re-encodes img as a transparent-background PNG square. The edge is
// the source's longest side, capped at maxEdge. The source is centred and keeps
// its aspect. It is never scaled up, which would cost bytes and sharpness. It
// waits for a decode slot as Decode does, and is ErrDecodeBusy without one.
func SquarePNG(img image.Image, maxEdge int) ([]byte, error) {
	if maxEdge <= 0 {
		return nil, fmt.Errorf("imagenorm: a square needs a positive edge, got %d", maxEdge)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("%w: it decoded to a %dx%d canvas", ErrUnsupported, width, height)
	}

	edge := min(max(width, height), maxEdge)
	scale := float64(edge) / float64(max(width, height))
	// Rounding up keeps a 1px source side from scaling to a 0px destination.
	fitWidth := max(1, int(float64(width)*scale+0.5))
	fitHeight := max(1, int(float64(height)*scale+0.5))

	release, err := acquireDecodeSlot()
	if err != nil {
		return nil, err
	}
	defer release()
	square := image.NewNRGBA(image.Rect(0, 0, edge, edge))
	target := image.Rect(
		(edge-fitWidth)/2, (edge-fitHeight)/2,
		(edge-fitWidth)/2+fitWidth, (edge-fitHeight)/2+fitHeight,
	)
	// CatmullRom over Src, not Over: the destination starts fully transparent
	// and the scaled source REPLACES it, so a source's own alpha survives
	// instead of being composited onto nothing.
	xdraw.CatmullRom.Scale(square, target, img, bounds, xdraw.Src, nil)

	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&out, square); err != nil {
		return nil, fmt.Errorf("imagenorm: encoding the normalized PNG: %w", err)
	}
	return out.Bytes(), nil
}

// ICO container layout (the parts that matter): a 6-byte header — 2 reserved
// zero bytes, a type of 1 for icons, then the frame count — followed by one
// 16-byte directory entry per frame. Each entry declares the frame's width and
// height in a single byte (0 meaning 256), and carries its payload's length
// and offset.
const (
	icoHeaderSize = 6
	icoEntrySize  = 16
	icoTypeIcon   = 1
)

// pngMagic is the 8-byte PNG signature. An ICO frame is either a PNG file
// verbatim or a headerless bitmap, and this is how they are told apart.
var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// icoPNGFrame reports whether src is an ICO container and, when it is,
// returns its largest PNG frame (nil when it holds none). Sizing goes by the
// declared pixel area with the payload length as the tie-break, so a file
// whose entries all declare 0x0 still yields its beefiest frame.
func icoPNGFrame(src []byte) (frame []byte, isICO bool) {
	if len(src) < icoHeaderSize {
		return nil, false
	}
	if binary.LittleEndian.Uint16(src[0:2]) != 0 || binary.LittleEndian.Uint16(src[2:4]) != icoTypeIcon {
		return nil, false
	}
	count := int(binary.LittleEndian.Uint16(src[4:6]))
	if count == 0 || len(src) < icoHeaderSize+count*icoEntrySize {
		return nil, true // an ICO header with an unreadable directory is still an ICO
	}

	var best []byte
	bestArea, bestSize := -1, -1
	for i := range count {
		entry := src[icoHeaderSize+i*icoEntrySize:]
		width, height := icoDimension(entry[0]), icoDimension(entry[1])
		size := int(binary.LittleEndian.Uint32(entry[8:12]))
		offset := int(binary.LittleEndian.Uint32(entry[12:16]))
		if size <= 0 || offset < 0 || offset+size > len(src) {
			continue // a frame pointing outside the file is not a frame
		}
		payload := src[offset : offset+size]
		if !bytes.HasPrefix(payload, pngMagic) {
			continue
		}
		if area := width * height; area > bestArea || (area == bestArea && size > bestSize) {
			best, bestArea, bestSize = payload, area, size
		}
	}
	return best, true
}

// icoDimension reads one directory-entry side, where a zero byte is the
// container's way of spelling 256 (the value does not fit in a byte).
func icoDimension(b byte) int {
	if b == 0 {
		return 256
	}
	return int(b)
}
