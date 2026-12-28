// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package roombrief

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Rooms is the room's own gated reads, the ones the tab beside the brief makes.
type Rooms interface {
	GetRoom(ctx context.Context, id ids.DealRoomID) (dealsapi.DealRoom, error)
	ListParticipants(ctx context.Context, roomID ids.DealRoomID, activeOnly bool) ([]dealsapi.DealRoomParticipant, error)
	ListDocuments(ctx context.Context, roomID ids.DealRoomID) ([]dealsapi.DealRoomDocument, error)
	ListThreads(ctx context.Context, roomID ids.DealRoomID, documentID *ids.UUID) ([]commonapi.DealRoomThread, error)
}

// Service writes the brief.
type Service struct {
	pool  *pgxpool.Pool
	rooms Rooms
	lane  Completer
	now   func() time.Time
}

// NewService binds the brief to the room's reads, with no model lane: the
// deterministic floor answers until WithLane binds one.
func NewService(pool *pgxpool.Pool, rooms Rooms, now func() time.Time) *Service {
	return &Service{pool: pool, rooms: rooms, now: now}
}

// WithLane binds the summarize lane that writes the brief.
func (s *Service) WithLane(lane Completer) *Service {
	s.lane = lane
	return s
}

// Get writes the brief for one room.
func (s *Service) Get(ctx context.Context, roomID ids.DealRoomID) (dealsapi.DealRoomBrief, error) {
	// A reading aid for the reader, or for their agent; automatic work with no
	// passport has the records themselves.
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return dealsapi.DealRoomBrief{}, err
	}
	in, err := s.assemble(ctx, roomID)
	if err != nil {
		return dealsapi.DealRoomBrief{}, err
	}
	lang := identity.ReaderLanguageForPrompt(ctx, s.pool)
	lane, _ := ai.ReadLane(ctx, s.lane)
	sentences, by := Write(ai.WithSubject(ctx, roomID.Ref(), in.Title), lane, in, lang)
	return dealsapi.DealRoomBrief{
		RoomId:      openapi_types.UUID(roomID.UUID),
		GeneratedAt: s.now().UTC(),
		GeneratedBy: by,
		Sentences:   wireSentences(sentences),
	}, nil
}

// assemble reads the room first: a room the caller cannot see refuses before
// anything about it is read.
func (s *Service) assemble(ctx context.Context, roomID ids.DealRoomID) (Input, error) {
	room, err := s.rooms.GetRoom(ctx, roomID)
	if err != nil {
		return Input{}, err
	}
	participants, err := s.rooms.ListParticipants(ctx, roomID, true)
	if err != nil {
		return Input{}, fmt.Errorf("room brief: reading who may enter: %w", err)
	}
	documents, err := s.rooms.ListDocuments(ctx, roomID)
	if err != nil {
		return Input{}, fmt.Errorf("room brief: reading the documents: %w", err)
	}
	threads, err := s.rooms.ListThreads(ctx, roomID, nil)
	if err != nil {
		return Input{}, fmt.Errorf("room brief: reading the conversation: %w", err)
	}
	return FromRoom(room, participants, documents, threads), nil
}

// wireSentences drops the whole sentence when any citation is not an id,
// rather than showing a claim on partial evidence.
func wireSentences(in []Line) []dealsapi.DealRoomBriefSentence {
	out := make([]dealsapi.DealRoomBriefSentence, 0, len(in))
	for _, sentence := range in {
		evidence := make([]dealsapi.DealRoomBriefEvidence, 0, len(sentence.Evidence))
		for _, cited := range sentence.Evidence {
			parsed, err := ids.Parse(cited.EntityID)
			if err != nil {
				evidence = nil
				break
			}
			evidence = append(evidence, dealsapi.DealRoomBriefEvidence{
				EntityId:   openapi_types.UUID(parsed),
				EntityType: dealsapi.DealRoomBriefEvidenceEntityType(cited.EntityType),
			})
		}
		if len(evidence) == 0 {
			continue
		}
		wired := dealsapi.DealRoomBriefSentence{
			Text:     sentence.Text,
			Nature:   dealsapi.DealRoomBriefSentenceNature(sentence.Nature),
			Evidence: evidence,
		}
		if sentence.Action != "" {
			action := dealsapi.DealRoomBriefSentenceAction(sentence.Action)
			wired.Action = &action
		}
		out = append(out, wired)
	}
	return out
}
