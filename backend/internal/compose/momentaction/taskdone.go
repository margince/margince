// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package momentaction

// Whether our later mail kept a promise task. Every surface that lists such
// tasks asks it the same way: the Worklist, the company page and the contact
// page.

import (
	"context"
	"errors"
	"maps"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// OpenRecipient says whether a recipient's claim on a promise still waits on it.
// The Worklist and the company page both build a candidate's Recipients from it.
func OpenRecipient(status string) bool {
	return status == string(contactsapi.ConversationClaimStatusOpen)
}

// DoneCandidate is a promise task the reader may be asked about: the message
// the promise was read from, who holds it, and its open recipients.
type DoneCandidate struct {
	TaskID           ids.UUID
	SourceActivityID ids.UUID
	Assignee         *ids.UUID
	Recipients       []ids.UUID
}

// AskTasksDone answers, per task, the question its newest unanswered follow-up
// asks, in the shape the Worklist and the company page's rows carry.
func AskTasksDone(ctx context.Context, tx pgx.Tx, candidates []DoneCandidate, asOf time.Time) (map[ids.UUID]commonapi.WorklistMayBeDone, error) {
	asked, err := TasksDoneTx(ctx, tx, candidates, asOf)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.UUID]commonapi.WorklistMayBeDone, len(asked))
	for task, q := range asked {
		out[task] = commonapi.WorklistMayBeDone{
			ContactId: openapi_types.UUID(q.Contact), EmailActivityId: openapi_types.UUID(q.Sent.EmailID),
			WroteAt: q.Sent.At, WrotePrecision: commonapi.OccurredPrecision(q.Sent.Precision),
			ClaimKey: q.Key, EvidenceFingerprint: q.Fingerprint,
		}
	}
	return out, nil
}

// TaskAsked is the question one promise task asks. It names the recipient our
// mail reached, that mail, and the key and fingerprint a Not yet is tied to.
// The recipient's contact page keeps the Not yet.
type TaskAsked struct {
	Contact     ids.UUID
	Sent        activities.PromiseFollowUp
	Key         string
	Fingerprint string
}

// TasksDoneTx is, per task, the question its newest unanswered follow-up asks.
// Every surface that lists a promise task asks through it. It reads the
// follow-up rule claims are asked by (activities.PromiseFollowUpsTx). A Not
// yet the reader gave, on any surface, keeps the plain row. Only a reader who
// may complete a task is asked.
func TasksDoneTx(ctx context.Context, tx pgx.Tx, candidates []DoneCandidate, asOf time.Time) (map[ids.UUID]TaskAsked, error) {
	candidates, err := completable(ctx, tx, candidates)
	if err != nil {
		return nil, err
	}
	var bases []activities.PromiseBasis
	var keys []string
	owners := map[ids.UUID]DoneCandidate{}
	for _, task := range candidates {
		keys = append(keys, DoneKey(openapi_types.UUID(task.TaskID)))
		for _, contact := range task.Recipients {
			id := ids.NewV7()
			owners[id] = task
			bases = append(bases, activities.PromiseBasis{PromiseID: id, SourceActivityID: task.SourceActivityID, RecipientContactID: contact})
		}
	}
	if len(bases) == 0 {
		return map[ids.UUID]TaskAsked{}, nil
	}
	followUps, err := activities.PromiseFollowUpsTx(ctx, tx, bases, asOf)
	if err != nil {
		return nil, err
	}
	setAside, err := DoneSetAsidesTx(ctx, tx, keys)
	if err != nil {
		return nil, err
	}
	return askTasks(ctx, bases, owners, followUps, setAside), nil
}

func completable(ctx context.Context, tx pgx.Tx, candidates []DoneCandidate) ([]DoneCandidate, error) {
	if len(candidates) == 0 {
		return nil, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	named := make([]ids.UUID, len(candidates))
	for i, task := range candidates {
		named[i] = task.TaskID
	}
	writable, err := auth.ActivityWritableSubset(ctx, tx, named)
	if err != nil {
		return nil, err
	}
	out := candidates[:0:0]
	for _, task := range candidates {
		if writable[task.TaskID] {
			out = append(out, task)
		}
	}
	return out, nil
}

// The newest delivery determines the question. A Not yet for any
// recipient of that delivery holds the entire task until another send.
func askTasks(ctx context.Context, bases []activities.PromiseBasis, owners map[ids.UUID]DoneCandidate,
	followUps map[ids.UUID]activities.PromiseFollowUp, setAside map[DoneSetAside]bool,
) map[ids.UUID]TaskAsked {
	newest := map[ids.UUID]TaskAsked{}
	answered := func(q TaskAsked) bool {
		return setAside[DoneSetAside{Contact: q.Contact, Key: q.Key, Fingerprint: q.Fingerprint}]
	}
	for _, basis := range bases {
		sent, ok := followUps[basis.PromiseID]
		if !ok {
			continue
		}
		task := owners[basis.PromiseID]
		if prev, seen := newest[task.TaskID]; seen {
			order := sent.At.Compare(prev.Sent.At)
			if order == 0 {
				order = strings.Compare(sent.EmailID.String(), prev.Sent.EmailID.String())
			}
			if order < 0 || order == 0 && answered(prev) {
				continue
			}
		}
		id := openapi_types.UUID(task.TaskID)
		newest[task.TaskID] = TaskAsked{
			Contact: basis.RecipientContactID, Sent: sent, Key: DoneKey(id),
			Fingerprint: DoneFingerprint(id, sent, HeldMarker(ctx, task.Assignee)),
		}
	}
	maps.DeleteFunc(newest, func(_ ids.UUID, q TaskAsked) bool { return answered(q) })
	return newest
}

// TaskClaims reads the recipient claims filed on tasks, and the customer
// promises follow-up tasks chase.
type TaskClaims interface {
	ClaimsOnOrChasedByTasks(ctx context.Context, tasks []ids.UUID) ([]contacts.TaskClaim, error)
}

// PromiseTask is a task a surface lists: the system that wrote it, the message
// it was read out of, and who holds it.
type PromiseTask struct {
	ID       ids.UUID
	System   string
	Source   *ids.UUID
	Assignee *ids.UUID
}

// DoneCandidates are the listed tasks written for a promise read out of a
// message. Each carries the recipients whose claim on it is still open and the
// customers whose open promise it chases. A reply reminder has its own judge,
// and a hand task names no promise.
func DoneCandidates(ctx context.Context, claims TaskClaims, tasks []PromiseTask) ([]DoneCandidate, error) {
	byTask := map[ids.UUID]*DoneCandidate{}
	var named []ids.UUID
	for _, task := range tasks {
		if task.System != activities.CommitmentTaskSource || task.Source == nil {
			continue
		}
		byTask[task.ID] = &DoneCandidate{TaskID: task.ID, SourceActivityID: *task.Source, Assignee: task.Assignee}
		named = append(named, task.ID)
	}
	if len(named) == 0 {
		return nil, nil
	}
	recipients, err := claims.ClaimsOnOrChasedByTasks(ctx, named)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	for _, claim := range recipients {
		if claim.Task == nil || !OpenRecipient(claim.Status) {
			continue
		}
		if candidate, ok := byTask[*claim.Task]; ok {
			candidate.Recipients = append(candidate.Recipients, claim.Contact)
		}
	}
	out := make([]DoneCandidate, 0, len(named))
	for _, id := range named {
		out = append(out, *byTask[id])
	}
	return out, nil
}
