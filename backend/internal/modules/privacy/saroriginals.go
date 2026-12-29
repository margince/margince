// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package privacy

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/originalstore"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// subjectOriginals is what the export's original query is asked with, beside the
// contact and its addresses.
type subjectOriginals struct {
	ids []ids.UUID
	// authorKeys find the originals that only quote the contact. Those are
	// listed without their content, which holds the sender's data.
	authorKeys []string
}

func subjectExternalOriginalsTx(ctx context.Context, tx pgx.Tx, contact ids.ContactID, emails []string) (subjectOriginals, error) {
	channels, err := contactChannelIdentities(ctx, tx, contact)
	if err != nil {
		return subjectOriginals{}, err
	}
	matched, err := matchingExternalOriginalsTx(ctx, tx, rawSubjectScope{contact, emails, channels})
	return subjectOriginals{ids: matched.ids, authorKeys: authorKeysOf(channels)}, err
}

// The SQL disclosure gate runs before hydration; withheld originals never read
// their object and storage metadata never leaves the export boundary.
func resolveSAROriginals(ctx context.Context, rows []map[string]any) error {
	for _, row := range rows {
		value := row["payload"]
		if value == nil {
			continue
		}
		wrapped, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode original export value: %w", err)
		}
		payload, err := originalstore.Decode(ctx, wrapped)
		if err != nil {
			row["payload"] = nil
			row["content_disclosed"] = false
			slog.WarnContext(ctx, "subject original could not be restored; content withheld")
			continue
		}
		if err := json.Unmarshal(payload, &value); err != nil {
			return fmt.Errorf("decode original export value: %w", err)
		}
		row["payload"] = value
	}
	return nil
}

// sarOriginalArgs binds the export's original query and names its array
// placeholders. quoted is the test for an original that only quotes the contact.
func sarOriginalArgs(contact ids.ContactID, emails []string, external subjectOriginals) (args []any, externalIDs, patterns, quoted string) {
	args = append(args, contact, external.ids)
	externalIDs = fmt.Sprintf("$%d::uuid[]", len(args))
	args = append(args, rawAddressPatterns(emails))
	patterns = fmt.Sprintf("$%d::text[]", len(args))
	args = append(args, external.authorKeys)
	return args, externalIDs, patterns, fmt.Sprintf("coalesce(rc.channel_subjects && $%d::text[], false)", len(args))
}
