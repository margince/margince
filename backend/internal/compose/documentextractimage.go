// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"fmt"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/imagenorm"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// imageSource hands a photo or scan to the model through ai.PrepareImage, the
// image policy a card photo takes as well. Each refusal becomes the detail a
// rep reads on the panel.
func (d *DocumentExtractor) imageSource(
	meta crmcontracts.Attachment, mime string, bytes []byte,
) (documentSource, string, error) {
	img, err := ai.PrepareImage(d.brain.AttachmentMIMEs(),
		model.Attachment{MIME: mime, Bytes: bytes, Name: meta.Filename})
	var notCarried *ai.ImageNotCarriedError
	switch {
	case errors.As(err, &notCarried):
		return documentSource{}, fmt.Sprintf(documentWords.UnsupportedType.In(d.said.Lang()), mime), nil
	case errors.Is(err, ai.ErrImageTooLarge):
		return documentSource{}, fmt.Sprintf(documentWords.Bytes.In(d.said.Lang()), imagenorm.MaxReadImageBytes>>20), nil
	case err != nil:
		return documentSource{}, "", err
	}
	return documentSource{Part: img, Filename: meta.Filename, Parent: attachmentParent(meta)}, "", nil
}

// sourceOf picks the lane for a document already in hand. The certification
// case calls it with a fixture's bytes. A scenario then takes the lane a stored
// document of that type takes on the binding under test.
func (d *DocumentExtractor) sourceOf(
	ctx context.Context, meta crmcontracts.Attachment, mime string, bytes []byte, question documentQuestion,
) (documentSource, string, error) {
	if ai.CarriesImage(mime) {
		return d.imageSource(meta, mime, bytes)
	}
	// A chat is read from a photo type only. Any other file reaching here was
	// stored before the door refused it, and no lane below reads a chat.
	if question.name == activities.ExtractionQuestionChatCapture {
		return documentSource{}, fmt.Sprintf(documentWords.UnsupportedType.In(d.said.Lang()), mime), nil
	}
	return d.laneFor(ctx, meta, mime, bytes)
}
