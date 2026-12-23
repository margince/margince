// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/text/unicode/norm"

	"github.com/margince/margince/backend/internal/compose/draftcheck"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/salutation"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

func ownGreetingReader(pool *pgxpool.Pool) draftfloor.OpeningReader {
	store := activities.NewStore(InstallationDB(pool)).WithOwnDomains(ownDomainReader{store: capture.NewOwnDomainStore(InstallationDB(pool))})
	return func(ctx context.Context, to draftfloor.GreetingRecipient, envelope draftfloor.Envelope) (string, error) {
		actor, ok := principal.Actor(ctx)
		if !ok || !actor.HumanOrItsAgent() {
			return "", nil
		}
		kind, limit := fieldEmail, 1
		in := activities.ListActivitiesInput{
			WrittenByHuman: true, EntityType: &to.RecordType, EntityID: &to.ID,
			Kind: &kind, Limit: &limit, OnlySentByReader: true, ReadableOnly: true,
		}
		if to.RecordType == string(recordTypeContact) {
			contact := ids.From[ids.ContactKind](to.ID)
			in.PartyContactID = &contact
		}
		rows, _, err := store.ListActivities(ctx, in)
		if err != nil {
			return "", err
		}
		if len(rows) == 0 || rows[0].Body == nil {
			return "", nil
		}
		opening := learnedOpening(*rows[0].Body, to.Name, envelope.Lang())
		recipient := draftcheck.Grounds{FirstName: to.FirstName, LastName: to.LastName}
		if recipient.FirstName == "" && recipient.LastName == "" {
			recipient.FirstName = to.Name
		}
		return draftcheck.OpeningWithSavedChoices(opening, envelope, recipient), nil
	}
}

func learnedOpening(body, name string, lang textlang.Lang) string {
	first, _, _ := strings.Cut(norm.NFC.String(textlang.MessageOpening(body, draftfloor.IdentityMaxRunes+1)), "\n")
	first = strings.TrimSpace(first)
	if len([]rune(first)) > draftfloor.IdentityMaxRunes {
		return ""
	}
	greeting, ok := draftcheck.OpeningPastTitles(first, draftcheck.Grounds{FirstName: name})
	if !ok || !greeting.Closed || !strings.HasSuffix(first, ",") || greeting.End != len(first) || !slices.Contains(greeting.Langs, lang) {
		return ""
	}
	names := strings.Fields(salutation.FoldName(name))
	if len(greeting.Names) == 0 {
		return ""
	}
	for _, greeted := range greeting.Names {
		if !slices.Contains(names, greeted) {
			return ""
		}
	}
	return first
}

func replyGreetingRecipient(to activities.ReplyAddressee) draftfloor.GreetingRecipient {
	id, err := ids.Parse(to.ContactID)
	if err != nil {
		return draftfloor.GreetingRecipient{}
	}
	return draftfloor.GreetingRecipient{RecordType: string(recordTypeContact), ID: id}
}
