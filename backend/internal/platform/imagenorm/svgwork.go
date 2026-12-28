// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imagenorm

// A few hundred bytes of SVG can ask for billions of drawing steps, and the
// renderer takes no deadline while it holds a decode slot. So the drawing is
// measured first, and a document that asks for more than a mark needs is not
// drawn.

import (
	"fmt"
	"image"
	"math"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
	"golang.org/x/image/math/fixed"
)

const (
	// maxSVGPaintedPixels sums the area under every fill and stroke: about two
	// thousand shapes that each cover the whole canvas.
	maxSVGPaintedPixels = 1 << 29
	// maxSVGOutline bounds the flattened outline, in pixels and in segments.
	maxSVGOutline = 4_000_000
	// maxSVGDashes bounds the dash steps of all dashed strokes together.
	maxSVGDashes = 100_000
)

var errSVGTooMuchToDraw = fmt.Errorf("%w: the SVG asks for too much drawing", ErrSVGNotDrawable)

// drawingMeter stands in for the rasterizer and adds up what it is asked to do.
type drawingMeter struct {
	canvas                  fixed.Rectangle26_6
	at                      fixed.Point26_6
	extent                  fixed.Rectangle26_6
	outline, segments, area float64
}

// meterSpent unwinds the renderer once the outline bound is passed; it offers
// no other way to stop a path part way.
type meterSpent struct{}

func (m *drawingMeter) Start(a fixed.Point26_6) { m.at = a; m.grow(a) }

func (m *drawingMeter) Line(b fixed.Point26_6) {
	m.outline += math.Hypot(float64(b.X-m.at.X), float64(b.Y-m.at.Y)) / 64
	m.segments++
	if m.outline > maxSVGOutline || m.segments > maxSVGOutline {
		panic(meterSpent{})
	}
	m.at = b
	m.grow(b)
}

func (m *drawingMeter) grow(p fixed.Point26_6) {
	m.extent.Min.X, m.extent.Min.Y = min(m.extent.Min.X, p.X), min(m.extent.Min.Y, p.Y)
	m.extent.Max.X, m.extent.Max.Y = max(m.extent.Max.X, p.X), max(m.extent.Max.Y, p.Y)
}

// Draw counts the pixels one fill or stroke would composite.
func (m *drawingMeter) Draw() {
	width := min(m.extent.Max.X, m.canvas.Max.X) - max(m.extent.Min.X, m.canvas.Min.X)
	height := min(m.extent.Max.Y, m.canvas.Max.Y) - max(m.extent.Min.Y, m.canvas.Min.Y)
	if width > 0 && height > 0 {
		m.area += float64(width) / 64 * float64(height) / 64
	}
}

func (m *drawingMeter) Clear() {
	m.extent = fixed.Rectangle26_6{
		Min: fixed.Point26_6{X: math.MaxInt32, Y: math.MaxInt32},
		Max: fixed.Point26_6{X: math.MinInt32, Y: math.MinInt32},
	}
}

func (m *drawingMeter) GetPathExtent() fixed.Rectangle26_6 { return m.extent }
func (m *drawingMeter) SetBounds(int, int)                 {}

//craft:ignore naked-any rasterx.Scanner declares SetColor over any
func (m *drawingMeter) SetColor(any)            {}
func (m *drawingMeter) SetWinding(bool)         {}
func (m *drawingMeter) SetClip(image.Rectangle) {}

// subpathCounter counts the places a path starts again, where the renderer
// walks the dash offset from the beginning.
type subpathCounter struct{ starts int }

func (c *subpathCounter) Start(fixed.Point26_6)              { c.starts++ }
func (c *subpathCounter) Line(fixed.Point26_6)               {}
func (c *subpathCounter) QuadBezier(_, _ fixed.Point26_6)    {}
func (c *subpathCounter) CubeBezier(_, _, _ fixed.Point26_6) {}
func (c *subpathCounter) Stop(bool)                          {}

// refuseCostlySVG measures the drawing against the bounds, without dashes and
// without pixels, and then works out what the dashes would add.
func refuseCostlySVG(icon *oksvg.SvgIcon, canvas image.Rectangle) (err error) {
	meter := &drawingMeter{canvas: fixed.R(canvas.Min.X, canvas.Min.Y, canvas.Max.X, canvas.Max.Y)}
	defer func() {
		switch r := recover(); r.(type) {
		case nil:
		case meterSpent:
			err = errSVGTooMuchToDraw
		default:
			panic(r)
		}
	}()
	dasher := rasterx.NewDasher(canvas.Dx(), canvas.Dy(), meter)
	dashes := 0.0
	for _, path := range icon.SVGPaths {
		solid := path
		solid.Dash = nil
		before := meter.outline
		solid.DrawTransformed(dasher, 1, icon.Transform)
		dashes += dashSteps(path, meter.outline-before)
		if meter.area > maxSVGPaintedPixels || dashes > maxSVGDashes {
			return errSVGTooMuchToDraw
		}
	}
	return nil
}

// dashSteps is how many times the renderer steps from one dash to the next. It
// counts along the outline, and through the offset at the start of every subpath.
// It reads the pattern in the renderer's own fixed-point units.
func dashSteps(path oksvg.SvgPath, outline float64) float64 {
	total := 0.0
	for _, dash := range path.Dash {
		total += float64(max(0, fixed.Int26_6(dash*64))) / 64
	}
	if total == 0 {
		return 0
	}
	var subpaths subpathCounter
	path.Path.AddTo(&subpaths)
	offset := float64(subpaths.starts) * max(0, path.DashOffset)
	return (outline + offset) * float64(len(path.Dash)) / total
}
