// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// fileChatLabels files a chat contact under the labels a chat hook chose.
// A label is a word the workspace already defines. The tag store refuses an
// unknown or retired id, which is skipped, and none is ever created. A label
// changes who reads nothing. A label a human
// removed stays removed: that conflict is a skip. A failure is logged and never fails the capture.
// It returns the labels that were filed.
func (p contactsEnsurer) fileChatLabels(ctx context.Context, contact ids.ContactID, labels []ids.UUID) []ids.UUID {
	tags := collections.NewStore(InstallationDB(p.pool))
	var filed []ids.UUID
	for _, label := range labels {
		err := tags.ApplyTagKeepingRemoval(ctx, ids.From[ids.TagKind](label), "contact", contact.UUID)
		if err != nil && !errors.Is(err, apperrors.ErrConflict) {
			p.log.WarnContext(ctx, "capture: a chat hook label was not filed", "contact", contact.String(), "label", label.String(), "err", err)
		}
		if err == nil {
			filed = append(filed, label)
		}
	}
	return filed
}
