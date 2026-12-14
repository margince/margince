// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

// An assistant's reply runs at once, except on a conversation filed under a
// project. Filing a reply there marks it as commercial correspondence, which
// only a member may start. That reply waits for a member, and the approval covers
// the filing (activities.releasedReplyProjects). The MCP tool and the REST route
// ask the one question below.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

type replyTierArgs struct {
	FiledUnderProject bool `json:"filed_under_project"`
}

// sendReplyTier raises a reply on a project conversation to confirm-first and
// leaves every other reply auto-executing. An unreadable answer resolves
// confirm-first, because a resolver may only raise.
func sendReplyTier(in mcp.TierResolverInput) mcp.RiskTier {
	var args replyTierArgs
	if err := json.Unmarshal(in.Args, &args); err != nil || args.FiledUnderProject {
		return mcp.TierConfirmationRequired
	}
	return mcp.TierAutoExecute
}

// replyTierInput reads the anchor once. It answers what the tier turns on and
// the version that read saw.
func replyTierInput(ctx context.Context, anchor *anchoredRecord, id ids.UUID) (mcp.TierResolverInput, error) {
	rec, err := anchor.row(ctx, id)
	if err != nil {
		return mcp.TierResolverInput{}, err
	}
	filed, err := filedUnderProject(rec)
	if err != nil {
		return mcp.TierResolverInput{}, err
	}
	args, err := json.Marshal(replyTierArgs{FiledUnderProject: filed})
	if err != nil {
		return mcp.TierResolverInput{}, fmt.Errorf("crmagents: encoding the reply tier: %w", err)
	}
	resolved := mcp.TierResolverInput{Args: args}
	if rec.Version > 0 {
		resolved.ObservedVersion = &rec.Version
	}
	return resolved, nil
}

// filedUnderProject says whether the activity's links, as the caller reads
// them, include a project.
func filedUnderProject(rec datasource.Record) (bool, error) {
	var fields struct {
		Links []struct {
			EntityType string `json:"entity_type"`
		} `json:"links"`
	}
	if err := json.Unmarshal(rec.Fields, &fields); err != nil {
		return false, fmt.Errorf("crmagents: activity %s read back with unreadable fields: %w", rec.Ref.ID, err)
	}
	for _, link := range fields.Links {
		if link.EntityType == string(datasource.EntityProject) {
			return true, nil
		}
	}
	return false, nil
}

// refuseScheduledProjectReply refuses scheduling a reply on a project
// conversation. A scheduled send files its reply when it fires, and the approval
// does not travel to that moment.
func refuseScheduledProjectReply(ctx context.Context, anchor *anchoredRecord, cmd SendEmailCommand) error {
	var field string
	switch {
	case cmd.ScheduledAt != "":
		field = "scheduled_at"
	case cmd.ScheduledIntent != nil:
		field = "scheduled_intent"
	default:
		return nil
	}
	rec, err := anchor.row(ctx, cmd.ActivityID)
	if err != nil {
		return err
	}
	filed, err := filedUnderProject(rec)
	if err != nil || !filed {
		return err
	}
	return &BadArgsError{
		Field: field,
		Cause: errors.New("this conversation is filed under a project, and an approval cannot cover a message " +
			"that files itself later"),
		Guidance: "send the reply now so the member can approve it, or leave the scheduling to them in the app",
	}
}

// replyTieredCall is a bound reply plus the question its tier turns on. The REST
// door answers it from the same command the staging path resolves.
type replyTieredCall struct {
	GovernedCall
	anchor   *anchoredRecord
	activity ids.UUID
}

func (c replyTieredCall) tierInput(ctx context.Context, _ json.RawMessage) (mcp.TierResolverInput, error) {
	return replyTierInput(ctx, c.anchor, c.activity)
}

// ResolverInput names the conversation's project filing and version, the same
// answer the REST door gives for the same reply (replyTieredCall).
func (t sendEmailTool) ResolverInput(ctx context.Context, in json.RawMessage) (mcp.TierResolverInput, error) {
	var args sendEmailToolArgs
	if err := decodeArgs(in, &args); err != nil {
		return mcp.TierResolverInput{}, err
	}
	return replyTierInput(ctx, &anchoredRecord{records: t.p, entityType: datasource.EntityActivity}, args.ActivityID)
}

// ResolverInput is sendEmailTool's, for a channel reply.
func (t sendMessageTool) ResolverInput(ctx context.Context, in json.RawMessage) (mcp.TierResolverInput, error) {
	var args sendMessageToolArgs
	if err := decodeArgs(in, &args); err != nil {
		return mcp.TierResolverInput{}, err
	}
	return replyTierInput(ctx, &anchoredRecord{records: t.p, entityType: datasource.EntityActivity}, args.ActivityID)
}

// requireAnchorAt is the first fence on a reply: it refuses when the
// conversation moved since the tier was read. The checks under the conversation's
// row lock, in activities.SendOrigin.holdReplyAnchor, are the ones that decide,
// because this read commits before the write opens.
func requireAnchorAt(ctx context.Context, anchor *anchoredRecord, id ids.UUID, pin *int64) error {
	if pin == nil {
		return nil
	}
	rec, err := anchor.row(ctx, id)
	if err != nil {
		return err
	}
	if rec.Version != *pin {
		return &apperrors.VersionSkewError{Message: "The conversation changed after this reply was approved or " +
			"admitted, so nothing was sent. Send the reply again."}
	}
	return nil
}
