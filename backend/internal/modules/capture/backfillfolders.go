// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// The optional folder pick of a history import. The connector lists what may
// be picked and a pick is checked against that list. The run stores the pick,
// and the connector reads it back from the context.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ErrBackfillFolderUnknown marks a picked folder the mailbox's offered list
// does not hold (422 folder_unknown).
var ErrBackfillFolderUnknown = errors.New("capture: the picked folder is not one this mailbox offers")

// BackfillFolders lists the folders the owner may pick for a history import.
// A provider with no folder picker offers none. The bool says the list is cut short.
func (r *Registry) BackfillFolders(ctx context.Context, mailbox Mailbox, userID ids.UserID) ([]connector.BackfillFolder, bool, error) {
	c, unseal, err := r.backfillConnector(ctx, mailbox, userID)
	if err != nil {
		return nil, false, err
	}
	lister, ok := c.(connector.BackfillFolderLister)
	if !ok {
		return nil, false, nil
	}
	auth, err := unseal()
	if err != nil {
		return nil, false, err
	}
	return lister.ListBackfillFolders(ctx, auth)
}

// ResolveBackfillMailbox names the one live connection a request without
// connection_id means, so folder validation, estimate and start all address
// the same row. If it disconnects meanwhile, the later steps find no connection
// and refuse instead of landing on another mailbox.
func (r *Registry) ResolveBackfillMailbox(ctx context.Context, mailbox Mailbox, userID ids.UserID) (Mailbox, error) {
	if err := r.requireCapturingMember(ctx, userID); err != nil {
		return Mailbox{}, err
	}
	var id ids.UUID
	err := r.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		id, err = r.connectionForUser(ctx, tx, mailbox, userID)
		return err
	})
	if err != nil {
		return Mailbox{}, err
	}
	return Mailbox{Provider: mailbox.Provider, ID: id}, nil
}

// WithPickedBackfillFolders checks each picked id against the mailbox's
// offered list and answers a context carrying the pick, which the estimate and
// the start read. No ids means no pick, and no provider call.
func (r *Registry) WithPickedBackfillFolders(ctx context.Context, mailbox Mailbox, userID ids.UserID, pick []string) (context.Context, error) {
	if len(pick) == 0 {
		return ctx, nil
	}
	offered, _, err := r.BackfillFolders(ctx, mailbox, userID)
	if err != nil {
		return ctx, err
	}
	var chosen []connector.BackfillFolder
	for _, id := range slices.Compact(slices.Sorted(slices.Values(pick))) {
		i := slices.IndexFunc(offered, func(f connector.BackfillFolder) bool { return f.ID == id })
		if i < 0 {
			return ctx, ErrBackfillFolderUnknown
		}
		chosen = append(chosen, connector.BackfillFolder{ID: id, Path: offered[i].Path})
	}
	return connector.WithBackfillFolders(ctx, chosen), nil
}

// pickedFoldersJSON is the pick as the run stores it, nil when there is none.
// Sorted by id, so two starts of one pick store the same bytes.
func pickedFoldersJSON(ctx context.Context) (json.RawMessage, error) {
	picked := connector.BackfillFoldersFrom(ctx)
	if len(picked) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(picked)
	if err != nil {
		return nil, fmt.Errorf("capture: encoding the picked folders: %w", err)
	}
	return encoded, nil
}

// storedFolderIDs is the sorted ids of the pick a run stored, '[]' for none.
const storedFolderIDs = `(SELECT coalesce(jsonb_agg(e->'id' ORDER BY (e->>'id') COLLATE "C"), '[]'::jsonb)
	FROM jsonb_array_elements(coalesce(b.folders, '[]'::jsonb)) e)`

// pickedIDsJSON is the current pick's ids, sorted, to compare with storedFolderIDs.
func pickedIDsJSON(ctx context.Context) (json.RawMessage, error) {
	picked := connector.BackfillFoldersFrom(ctx)
	idList := make([]string, 0, len(picked))
	for _, f := range picked {
		idList = append(idList, f.ID)
	}
	slices.Sort(idList)
	return json.Marshal(idList)
}

// withStoredFolders puts the pick a run stored back on the context.
func withStoredFolders(ctx context.Context, stored []byte) (context.Context, error) {
	if len(stored) == 0 {
		return ctx, nil
	}
	var picked []connector.BackfillFolder
	if err := json.Unmarshal(stored, &picked); err != nil {
		return ctx, fmt.Errorf("capture: reading the run's picked folders: %w", err)
	}
	return connector.WithBackfillFolders(ctx, picked), nil
}

// pageStart answers the page token the cursor holds and the context carrying
// the run's stored pick.
func pageStart(ctx context.Context, cursor, folders []byte) (context.Context, string, error) {
	token, err := backfillPageCursor(cursor)
	if err != nil {
		return ctx, "", err
	}
	ctx, err = withStoredFolders(ctx, folders)
	return ctx, token, err
}

// backfillConnector resolves the user's connection to its connector. A member
// who may not capture gets nothing before anything else is read. unseal opens
// the credential only for a caller that goes on to ask the provider.
//
//nolint:ireturn // the connector port's own seam; each provider is a different struct behind it.
func (r *Registry) backfillConnector(ctx context.Context, mailbox Mailbox, userID ids.UserID) (connector.Connector, func() (connector.Auth, error), error) {
	if err := r.requireCapturingMember(ctx, userID); err != nil {
		return nil, nil, err
	}
	var name string
	var credentialRef *string
	var authBytes []byte
	err := r.db.Tx(ctx, func(tx pgx.Tx) error {
		id, err := r.connectionForUser(ctx, tx, mailbox, userID)
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `
			SELECT provider, credential_ref, auth FROM capture_connection WHERE id = $1`, id).
			Scan(&name, &credentialRef, &authBytes)
	})
	if err != nil {
		return nil, nil, err
	}
	c, err := r.connector(name)
	if err != nil {
		return nil, nil, err
	}
	return c, func() (connector.Auth, error) { return r.resolveCredential(ctx, credentialRef, authBytes) }, nil
}
