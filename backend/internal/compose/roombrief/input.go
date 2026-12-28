// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package roombrief

import (
	"sort"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
)

// The input's bounds. A room is small, but a long negotiation can carry many
// threads, and past these the prompt is spent on history nobody is waiting on.
const (
	maxThreads        = 12
	maxThreadComments = 4
	maxDocuments      = 30
	maxBuyers         = 20
	maxCommentRunes   = 400
)

// The two sides a comment can come from, as the prompt names them. The
// reader's colleagues are "your_side", so a model cannot attribute a
// colleague's words to the buyer.
const (
	speakerBuyer    = "buyer"
	speakerYourSide = "your_side"
)

// The contract's own words for a comment's side and a settled thread.
const (
	sideBuyer      = "buyer"
	threadResolved = "resolved"
)

// Input is the room as the model is shown it. Dates are calendar days in UTC,
// the form the grounding filter reads a stated date against.
type Input struct {
	// Room names every participant, revoked seats and comment authors included,
	// for a restriction of processing; the prompt never shows it.
	Room         ids.UUID     `json:"-"`
	Title        string       `json:"title"`
	State        string       `json:"state"`
	AccessEndsOn string       `json:"access_ends_on,omitempty"`
	Buyers       []BuyerIn    `json:"buyers"`
	Documents    []DocumentIn `json:"documents"`
	Threads      []ThreadIn   `json:"threads"`
}

// BuyerIn is one seat a buyer still holds. Revoked seats are left out: nobody
// is waiting on a buyer who can no longer enter.
type BuyerIn struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	SignedIn          bool     `json:"signed_in"`
	LastSeenOn        string   `json:"last_seen_on,omitempty"`
	AskedForNewLinkOn string   `json:"asked_for_new_link_on,omitempty"`
	Downloaded        []string `json:"downloaded,omitempty"`
	// Email names the buyer's contact for a restriction of processing; the
	// prompt never shows it.
	Email string `json:"-"`
}

// DocumentIn is one shared document.
type DocumentIn struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Group string `json:"group"`
}

// ThreadIn is one conversation, with its newest comments.
type ThreadIn struct {
	ID string `json:"id"`
	// DocumentID and About are empty for a thread about the whole room.
	DocumentID     string `json:"document_id,omitempty"`
	About          string `json:"about,omitempty"`
	Resolved       bool   `json:"resolved"`
	WaitingOnYou   bool   `json:"waiting_on_you"`
	RequiredChange bool   `json:"required_change,omitempty"`
	// BuyerSetsCondition marks a waiting thread whose last comment says the buyer
	// will not sign or go ahead until something is met. It is read from the
	// words, so a condition phrased another way, or in another language, is
	// unmarked and the model reads it as before.
	BuyerSetsCondition bool        `json:"buyer_sets_condition,omitempty"`
	Comments           []CommentIn `json:"comments"`
	latest             time.Time
}

// CommentIn is one comment, newest last.
type CommentIn struct {
	Speaker string `json:"speaker"`
	Author  string `json:"author"`
	// AuthorID is the buyer seat that wrote it, so the brief cites who set a
	// condition instead of guessing from the buyer list.
	AuthorID string `json:"author_id,omitempty"`
	On       string `json:"on"`
	Body     string `json:"body"`
}

// FromRoom folds the room's reads into the input.
func FromRoom(
	room dealsapi.DealRoom,
	participants []dealsapi.DealRoomParticipant,
	documents []dealsapi.DealRoomDocument,
	threads []commonapi.DealRoomThread,
) Input {
	in := Input{Room: ids.UUID(room.Id), Title: room.Title, State: string(room.State)}
	if room.ExpiresAt != nil {
		in.AccessEndsOn = day(*room.ExpiresAt)
	}
	in.Buyers = buyersFrom(participants)
	titles := make(map[string]string, len(documents))
	for _, doc := range documents {
		titles[doc.Id.String()] = doc.Title
		if len(in.Documents) < maxDocuments {
			in.Documents = append(in.Documents, DocumentIn{
				ID: doc.Id.String(), Title: doc.Title, Group: string(doc.GroupKey),
			})
		}
	}
	in.Threads = threadsFrom(threads, titles, seatsByName(in.Buyers))
	return in
}

// seatsByName links a buyer comment to its seat. A comment's author carries
// only a name, so a name two seats share links to neither.
func seatsByName(buyers []BuyerIn) map[string]string {
	seats := make(map[string]string, len(buyers))
	shared := map[string]bool{}
	for _, buyer := range buyers {
		if _, seen := seats[buyer.Name]; seen {
			shared[buyer.Name] = true
		}
		seats[buyer.Name] = buyer.ID
	}
	for name := range shared {
		delete(seats, name)
	}
	return seats
}

func buyersFrom(participants []dealsapi.DealRoomParticipant) []BuyerIn {
	out := make([]BuyerIn, 0, min(len(participants), maxBuyers))
	for _, p := range participants {
		if p.RevokedAt != nil || len(out) == maxBuyers {
			continue
		}
		buyer := BuyerIn{ID: p.Id.String(), Name: p.FullName, SignedIn: p.HasSignedIn != nil && *p.HasSignedIn, Email: string(p.Email)}
		if p.LastSeenAt != nil {
			buyer.LastSeenOn = day(*p.LastSeenAt)
		}
		if linkStillOwed(p) {
			buyer.AskedForNewLinkOn = day(*p.LinkRequestedAt)
		}
		if p.DocumentsDownloaded != nil {
			buyer.Downloaded = *p.DocumentsDownloaded
		}
		out = append(out, buyer)
	}
	return out
}

// linkStillOwed reports a link request the buyer has not been in since. A
// seller's new link clears the request; a buyer who asked and then came in
// again is no longer waiting either. The access panel reads it the same way.
func linkStillOwed(p dealsapi.DealRoomParticipant) bool {
	if p.LinkRequestedAt == nil {
		return false
	}
	return p.LastSeenAt == nil || p.LinkRequestedAt.After(*p.LastSeenAt)
}

// threadsFrom keeps the threads a reader most needs. Waiting threads come
// first, a waiting change request ahead of the others, then the most recently
// active. The cap then never drops a waiting change request for
// newer small asks, and the floor quotes it first.
func threadsFrom(threads []commonapi.DealRoomThread, titles, seats map[string]string) []ThreadIn {
	out := make([]ThreadIn, 0, len(threads))
	for _, thread := range threads {
		folded := ThreadIn{
			ID:             thread.Id.String(),
			Resolved:       thread.State == threadResolved,
			RequiredChange: thread.RequiredChange,
			latest:         thread.CreatedAt,
		}
		if thread.DocumentId != nil {
			folded.DocumentID = thread.DocumentId.String()
			folded.About = titles[folded.DocumentID]
		}
		comments := thread.Comments
		if len(comments) > 0 {
			last := comments[len(comments)-1]
			folded.latest = last.CreatedAt
			folded.WaitingOnYou = !folded.Resolved && last.Author.Side == sideBuyer
			folded.BuyerSetsCondition = folded.WaitingOnYou && setsCondition(last.Body)
		}
		for _, comment := range comments[max(0, len(comments)-maxThreadComments):] {
			folded.Comments = append(folded.Comments, commentFrom(comment, seats))
		}
		out = append(out, folded)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].WaitingOnYou != out[j].WaitingOnYou {
			return out[i].WaitingOnYou
		}
		if out[i].WaitingOnYou && out[i].RequiredChange != out[j].RequiredChange {
			return out[i].RequiredChange
		}
		return out[i].latest.After(out[j].latest)
	})
	return out[:min(len(out), maxThreads)]
}

func commentFrom(comment commonapi.DealRoomComment, seats map[string]string) CommentIn {
	folded := CommentIn{
		Speaker: speakerYourSide,
		Author:  comment.Author.Name,
		On:      day(comment.CreatedAt),
		Body:    textcut.Runes(comment.Body, maxCommentRunes),
	}
	if comment.Author.Side == sideBuyer {
		folded.Speaker = speakerBuyer
		folded.AuthorID = seats[comment.Author.Name]
	}
	return folded
}

func day(at time.Time) string {
	return at.UTC().Format(time.DateOnly)
}
