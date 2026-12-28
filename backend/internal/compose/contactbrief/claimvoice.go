// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contactbrief

// Who a captured claim is credited to. A claim is filed for a contact, but a
// note filed for them that no contact wrote is not their words. The contact brief
// and the meeting brief both word their lines through Credit.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

// ClaimNotedRule tells a brief prompt how to word a claim with no stated_by.
const ClaimNotedRule = `A claim without "stated_by" names no author: the record holds it and does not say who wrote it. Never write that a contact said, named, asked, promised or objected to it, and never name a colleague or anyone else as its author. Write that the record notes it.`

// ClaimSpeakerRule tells a prompt that reads Input.Claims whom a claim may be
// credited to.
const ClaimSpeakerRule = `A claim carries "stated_by" only when a contact wrote the conversation it was read from, and names that writer, who may be someone other than this contact. The claim is still about this contact: a writer whose "stated_by_id" is not this contact's id is only who reported it, whatever the names say. Such a claim is not this contact's own words: write that the writer reported it, and never that this contact said, promised or objected to it. ` + ClaimNotedRule

// ContactAuthor is the contact record a voice names as a message's author.
func ContactAuthor(voice *commonapi.ActivityVoice) (ids.UUID, string, bool) {
	if voice == nil || voice.Author == nil || voice.Author.ContactId == nil ||
		voice.Author.Kind != commonapi.ActivityAuthorKindContactRecord || voice.Author.DisplayName == nil {
		return ids.Nil, "", false
	}
	name := strings.TrimSpace(*voice.Author.DisplayName)
	return ids.UUID(*voice.Author.ContactId), name, name != ""
}

// Credit picks the words for a line that credits a claim, and whom they name.
// A contact who wrote the claim's source (statedBy) is named as its speaker.
// Any other claim is the record's note about the contacts it was filed for.
// Its author may be a colleague, a sending system or nobody on record.
func Credit(say langcopy.Spoken, statedBy, filedFor string, spoken, noted langcopy.Phrase) (string, string) {
	if statedBy != "" {
		return say.Say(spoken), statedBy
	}
	return say.Say(noted), filedFor
}

// ReadInput folds the 360 into the brief's input and names the contact who
// wrote each claim's source. The authors are read under the caller's own
// gates, so a source the caller may not read names nobody.
func ReadInput(ctx context.Context, pool *pgxpool.Pool, view contactsapi.Contact360, asOf time.Time) (Input, error) {
	in := FromView(view)
	if len(in.Claims) == 0 {
		return in, nil
	}
	sources := make([]ids.UUID, 0, len(in.Claims))
	for _, claim := range in.Claims {
		source, err := ids.Parse(claim.SourceID)
		if err != nil {
			return Input{}, fmt.Errorf("read the source of a claim: %w", err)
		}
		sources = append(sources, source)
	}
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		voices, err := activities.VoicesByIDBatch(ctx, tx, sources, asOf)
		if err != nil {
			return err
		}
		for i, source := range sources {
			if id, name, ok := ContactAuthor(voices[source]); ok {
				in.Claims[i].StatedBy, in.Claims[i].StatedByID = name, id.String()
			}
		}
		return nil
	})
	return in, err
}
