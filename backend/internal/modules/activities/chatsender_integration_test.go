// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"testing"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// chatShape is one chat message as a chat transport stores it. The sender row
// holds only the member's channel id.
type chatShape struct {
	direction string
	others    []string
	filed     []ids.UUID
	company   *ids.UUID
}

func (e *promiseEnv) seedChat(t *testing.T, shape chatShape) ids.UUID {
	t.Helper()
	id := ids.NewV7()
	e.exec(t, `INSERT INTO activity (id, kind, channel_provider, direction, body, occurred_at, source, captured_by)
		VALUES ($1, 'message', 'linkedin', $2, 'We need two more engineers from March.', now(), 'import', $3)`,
		id, shape.direction, "connector:linkedin:"+e.rep.String())
	e.exec(t, `INSERT INTO activity_participant (id, activity_id, role, channel_user_id) VALUES ($1, $2, 'from', 'ACoAAMember')`, ids.NewV7(), id)
	for _, other := range shape.others {
		if other == "none" {
			continue
		}
		if other == "seat" {
			e.exec(t, `INSERT INTO activity_participant (id, activity_id, role, user_id) VALUES ($1, $2, 'to', $3)`, ids.NewV7(), id, e.rep)
			continue
		}
		e.exec(t, `INSERT INTO activity_participant (id, activity_id, role, address) VALUES ($1, $2, 'to', $3)`, ids.NewV7(), id, other)
	}
	if shape.company != nil {
		e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, company_id) VALUES ($1, $2, 'company', $3)`, ids.NewV7(), id, *shape.company)
	}
	for _, contact := range shape.filed {
		e.exec(t, `INSERT INTO activity_link (id, activity_id, entity_type, contact_id) VALUES ($1, $2, 'contact', $3)`, ids.NewV7(), id, contact)
	}
	return id
}

// An inbound one-to-one chat message is written by the one contact it is filed
// under. Any other shape keeps an unnamed sender: a second contact could have
// written it, or the reader may not see the one who did.
func TestAChatMessageIsWrittenByTheOneContactItIsFiledUnder(t *testing.T) {
	t.Parallel()
	e := setupPromises(t)
	daniel, stefan, private := ids.NewV7(), ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, source, captured_by) VALUES
		($1, 'Daniel Terwersche', $3, 'seed', 'system'), ($2, 'Stefan Weber', $3, 'seed', 'system')`, daniel, stefan, e.rep)
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, visibility, source, captured_by)
		VALUES ($1, 'Private Contact', $2, 'owner', 'seed', 'system')`, private, e.other)
	account := ids.NewV7()
	e.exec(t, `INSERT INTO company (id, display_name, owner_id, visibility, source, captured_by)
		VALUES ($1, 'newgen AG', $2, 'workspace', 'seed', 'system')`, account, e.rep)
	// The archived contact's id sorts first, so a limit taken before the
	// archived filter would keep it and drop one of the two live contacts.
	archived := ids.NewV7()
	archived[0], archived[1] = 0, 0
	e.exec(t, `INSERT INTO contact (id, full_name, owner_id, source, captured_by, archived_at)
		VALUES ($1, 'Archived Contact', $2, 'seed', 'system', now())`, archived, e.rep)
	store := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws)))

	cases := map[string]struct {
		shape chatShape
		want  *ids.UUID
	}{
		"one contact, us on the other side": {chatShape{"inbound", []string{"seat"}, []ids.UUID{daniel}, &account}, &daniel},
		"two contacts filed":                {chatShape{"inbound", []string{"seat"}, []ids.UUID{daniel, stefan}, nil}, nil},
		"two live contacts beside an archived one": {
			chatShape{"inbound", []string{"seat"}, []ids.UUID{archived, daniel, stefan}, nil}, nil,
		},
		"a party that is not our seat":     {chatShape{"inbound", []string{"seat", "office@newgen.example"}, []ids.UUID{daniel}, nil}, nil},
		"a contact the reader may not see": {chatShape{"inbound", []string{"seat"}, []ids.UUID{private}, &account}, nil},
		"an outbound message":              {chatShape{"outbound", []string{"seat"}, []ids.UUID{daniel}, nil}, nil},
		"no party besides the sender":      {chatShape{"inbound", []string{"none"}, []ids.UUID{daniel}, nil}, nil},
	}
	for name, c := range cases {
		id := e.seedChat(t, c.shape)
		got, err := store.GetActivity(e.as(), ids.From[ids.ActivityKind](id), storekit.LiveOnly)
		if err != nil {
			t.Fatalf("%s: reading the message: %v", name, err)
		}
		if got.Voice == nil || got.Voice.Author == nil {
			t.Fatalf("%s: no author at all: %+v", name, got.Voice)
		}
		author := got.Voice.Author
		if c.want == nil {
			if author.ContactId != nil {
				t.Errorf("%s: the sender was named contact %s", name, author.ContactId)
			}
			continue
		}
		if author.Kind != commonapi.ActivityAuthorKindContactRecord || author.ContactId == nil ||
			ids.UUID(*author.ContactId) != *c.want || author.DisplayName == nil || *author.DisplayName != "Daniel Terwersche" {
			t.Errorf("%s: author = %+v, want Daniel's contact", name, author)
		}
	}

	// A bare connector stamp names no mailbox, so the seat row beside the
	// sender is only an inferred owner and proves nothing.
	inferred := e.seedChat(t, chatShape{"inbound", []string{"seat"}, []ids.UUID{daniel}, nil})
	e.exec(t, `UPDATE activity SET captured_by = 'connector:linkedin' WHERE id = $1`, inferred)
	got, err := store.GetActivity(e.as(), ids.From[ids.ActivityKind](inferred), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the inferred-seat message: %v", err)
	}
	if got.Voice == nil || got.Voice.Author == nil {
		t.Fatalf("a message whose only seat row is inferred has no author at all: %+v", got.Voice)
	}
	if got.Voice.Author.ContactId != nil {
		t.Errorf("a message whose only seat row is inferred was credited to %s", got.Voice.Author.ContactId)
	}

	// The sender's channel id bound to another contact names who wrote it, so
	// the filing contact is not credited.
	bound := e.seedChat(t, chatShape{"inbound", []string{"seat"}, []ids.UUID{daniel}, nil})
	e.exec(t, `INSERT INTO contact_channel_identity (id, contact_id, provider, channel_user_id, source, captured_by)
		VALUES ($1, $2, 'linkedin', 'ACoAAMember', 'seed', 'system')`, ids.NewV7(), stefan)
	got, err = store.GetActivity(e.as(), ids.From[ids.ActivityKind](bound), storekit.LiveOnly)
	if err != nil {
		t.Fatalf("reading the bound message: %v", err)
	}
	if got.Voice != nil && got.Voice.Author != nil && got.Voice.Author.ContactId != nil &&
		ids.UUID(*got.Voice.Author.ContactId) == daniel {
		t.Errorf("a sender id bound to Stefan was credited to Daniel")
	}
}
