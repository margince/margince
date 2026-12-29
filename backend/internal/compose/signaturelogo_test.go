// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/margince/margince/backend/internal/platform/blobstore"
)

func storeLogo(t *testing.T, blob blobstore.Store, key string, width, height int) {
	t.Helper()
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := range width {
		picture.Set(x, height/2, color.RGBA{R: 40, G: 160, B: 110, A: 255})
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, picture); err != nil {
		t.Fatal(err)
	}
	if err := blob.Put(context.Background(), key, bytes.NewReader(encoded.Bytes()), int64(encoded.Len()), "image/png"); err != nil {
		t.Fatal(err)
	}
}

// A large stored logo goes out fitted to the 300px edge a signature embeds.
func TestTheSignatureLogoIsSizedForMail(t *testing.T) {
	t.Parallel()
	blob := blobstore.NewMemory()
	storeLogo(t, blob, "logos/wide.png", 1200, 400)
	got, ok, err := newSignatureLogo(blob).SignatureLogo(context.Background(), "logos/wide.png")
	if err != nil || !ok {
		t.Fatalf("reading the logo: ok=%v err=%v", ok, err)
	}
	sized, err := png.Decode(bytes.NewReader(got.Body))
	if err != nil {
		t.Fatalf("the embedded logo is not a PNG: %v", err)
	}
	if bounds := sized.Bounds(); bounds.Dx() > signatureLogoEdge || bounds.Dy() > signatureLogoEdge {
		t.Fatalf("embedded logo is %dx%d, want at most %d on its longest edge", bounds.Dx(), bounds.Dy(), signatureLogoEdge)
	}
}

// A logo deleted since the message was staged embeds nothing and fails nothing.
func TestADeletedLogoEmbedsNothing(t *testing.T) {
	t.Parallel()
	_, ok, err := newSignatureLogo(blobstore.NewMemory()).SignatureLogo(context.Background(), "logos/gone.png")
	if err != nil || ok {
		t.Fatalf("a deleted logo: ok=%v err=%v", ok, err)
	}
}

// Replaced logos do not pile up in memory: the cache holds a bounded set.
func TestTheSizedLogoCacheIsBounded(t *testing.T) {
	t.Parallel()
	blob := blobstore.NewMemory()
	logo := newSignatureLogo(blob)
	for i := range signatureLogoCacheSize * 2 {
		key := fmt.Sprintf("logos/%d.png", i)
		storeLogo(t, blob, key, 10, 10)
		if _, ok, err := logo.SignatureLogo(context.Background(), key); err != nil || !ok {
			t.Fatalf("reading %s: ok=%v err=%v", key, ok, err)
		}
	}
	if len(logo.sized) > signatureLogoCacheSize {
		t.Fatalf("the cache holds %d logos, want at most %d", len(logo.sized), signatureLogoCacheSize)
	}
}

// A logo too heavy for mail at 300px is refitted smaller until it fits the cap.
func TestAHeavyLogoIsRefittedUnderTheByteCap(t *testing.T) {
	t.Parallel()
	blob := blobstore.NewMemory()
	noise := image.NewRGBA(image.Rect(0, 0, 1200, 400))
	seed := uint32(1)
	for i := range noise.Pix {
		seed = seed*1664525 + 1013904223
		noise.Pix[i] = byte(seed >> 24)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, noise); err != nil {
		t.Fatal(err)
	}
	if err := blob.Put(context.Background(), "logos/noise.png", bytes.NewReader(encoded.Bytes()), int64(encoded.Len()), "image/png"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := newSignatureLogo(blob).SignatureLogo(context.Background(), "logos/noise.png")
	if err != nil || !ok {
		t.Fatalf("reading the logo: ok=%v err=%v", ok, err)
	}
	if len(got.Body) > signatureLogoMaxBytes {
		t.Fatalf("the embedded logo is %d bytes, want at most %d", len(got.Body), signatureLogoMaxBytes)
	}
	sized, err := png.Decode(bytes.NewReader(got.Body))
	if err != nil {
		t.Fatal(err)
	}
	if sized.Bounds().Dx() >= signatureLogoEdge {
		t.Fatalf("the heavy logo kept its %dpx edge", sized.Bounds().Dx())
	}
}

// A logo that stays over the cap at the smallest legible edge is left out, so
// the mail carries the name alone rather than a heavy image on every message.
// Square noise cannot be compressed: at 150px it is still about 90 KiB.
func TestALogoOverTheCapAtEveryEdgeIsLeftOut(t *testing.T) {
	t.Parallel()
	blob := blobstore.NewMemory()
	noise := image.NewRGBA(image.Rect(0, 0, 1000, 1000))
	seed := uint32(7)
	for i := range noise.Pix {
		seed = seed*1664525 + 1013904223
		noise.Pix[i] = byte(seed >> 24)
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, noise); err != nil {
		t.Fatal(err)
	}
	if err := blob.Put(context.Background(), "logos/square-noise.png", bytes.NewReader(encoded.Bytes()), int64(encoded.Len()), "image/png"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := newSignatureLogo(blob).SignatureLogo(context.Background(), "logos/square-noise.png")
	if err != nil || ok || len(got.Body) != 0 {
		t.Fatalf("an incompressible logo: ok=%v err=%v, %d bytes; want it left out", ok, err, len(got.Body))
	}
}
