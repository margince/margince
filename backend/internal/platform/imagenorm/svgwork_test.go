// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package imagenorm

import (
	"errors"
	"strings"
	"testing"
)

func svgDoc(body string) []byte {
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512">` + body + `</svg>`)
}

func TestASVGThatAsksForTooMuchDrawingIsNotDrawn(t *testing.T) {
	for name, body := range map[string]string{
		"a long dash offset":                     `<path fill="none" stroke="#000" stroke-dasharray="0.016" stroke-dashoffset="33000000" d="M0 0h500M0 1h500"/>`,
		"tiny dashes over a long outline":        `<path fill="none" stroke="#000" stroke-dasharray="0.016" d="M0 0h32000000h-32000000h32000000"/>`,
		"very many shapes that cover the canvas": strings.Repeat(`<rect width="512" height="512"/>`, 3000),
		"a very long outline":                    `<path d="M0 0` + strings.Repeat("C 9000000 0 0 9000000 0 0", 2000) + `"/>`,
	} {
		if _, err := rasterizeSVG(svgDoc(body)); !errors.Is(err, errSVGTooMuchToDraw) {
			t.Errorf("%s: err = %v, want errSVGTooMuchToDraw", name, err)
		}
	}
}

func TestAnOrdinaryDashedMarkIsStillDrawn(t *testing.T) {
	body := `<rect width="512" height="512" fill="#fff"/>` +
		`<circle cx="256" cy="256" r="200" fill="none" stroke="#000" stroke-width="20" stroke-dasharray="30 10" stroke-dashoffset="15"/>` +
		strings.Repeat(`<path d="M10 10C 100 0 200 100 10 200Z"/>`, 200)
	if _, err := rasterizeSVG(svgDoc(body)); err != nil {
		t.Fatalf("rasterizeSVG: %v", err)
	}
}
