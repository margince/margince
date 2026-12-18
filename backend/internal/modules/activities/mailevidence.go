// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarevent"
	"github.com/margince/margince/backend/internal/shared/kernel/credentialmask"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// MailProjectionVersion invalidates reuse when the evidence format changes.
const MailProjectionVersion = "email-v1"

// MailSource is transient. Only the revision digest and bounded decisions may persist.
type MailSource struct {
	NoticeDigest                                                                string `json:",omitempty"`
	Activity, Seat, Mailbox, SourceRevision, ParticipantRevision, OwnerRevision string
	At                                                                          time.Time
	Subject, Body                                                               string
	Role                                                                        storekit.MailRoleProof
	BodyState, DocumentState, DocumentRevision, Origin                          string
	Prior                                                                       *EarlierMail
}

// EarlierMail must have been visible and strictly earlier than the message.
type EarlierMail struct {
	At             time.Time
	Revision, Body string
}

// MailEvidence separates authored text from context that cannot create an obligation.
type MailEvidence struct {
	Digest                                         string
	At                                             time.Time
	Role                                           storekit.MailRoleProof
	Subject, Authored, Prior                       string
	Wrapper, BodyState, DocumentState, Origin      string
	Forwarded, HasContext, Excerpt, ProviderNotice bool
}

// ProjectMail binds the raw revision before limiting and masking the excerpt.
func ProjectMail(s MailSource) (MailEvidence, error) {
	if err := s.validate(); err != nil {
		return MailEvidence{}, err
	}
	encoded, err := json.Marshal(struct {
		Version string
		Source  MailSource
	}{MailProjectionVersion, s})
	if err != nil {
		return MailEvidence{}, err
	}
	digest := sha256.Sum256(encoded)
	e := MailEvidence{
		Digest: hex.EncodeToString(digest[:]), At: s.At, Role: s.Role, Origin: s.Origin,
		Subject: credentialmask.MaskText(textcut.Runes(s.Subject, 256)), BodyState: s.BodyState, DocumentState: s.DocumentState,
		Forwarded: mailsubject.IsForward(s.Subject),
	}
	e.ProviderNotice = s.NoticeDigest != "" && !e.Forwarded && s.BodyState == mailComplete && s.NoticeDigest == calendarevent.CopyDigest(s.Subject, s.Body)
	if s.Prior != nil {
		e.Prior = credentialmask.MaskText(textcut.Runes(textlang.SenderText(textcut.Runes(s.Prior.Body, 4096)), 512))
	}
	if s.DocumentState == "read" && s.DocumentRevision == "" {
		e.DocumentState = mailUnknown
	}
	body := textcut.Runes(s.Body, 20000)
	if len(body) != len(s.Body) || strings.TrimSpace(body) == "" {
		e.BodyState = "incomplete"
	}
	_, plain := mailquote.Preamble(body)
	// A forwarded subject alone cannot distinguish an author's note from the forwarded sender.
	if e.Forwarded {
		lines := strings.Split(plain, "\n")
		if blocks := mailquote.ForwardedBlocks(lines, s.Subject); len(blocks) > 0 && blocks[0].Header > 0 {
			body = strings.Join(lines[:blocks[0].Header], "\n")
			e.Forwarded = false
			e.Subject = ""
		}
	}
	authored := strings.TrimSpace(textlang.SenderText(body))
	e.HasContext = e.Forwarded || strings.TrimSpace(plain) != authored
	if s.Origin == mailMachine {
		e.Wrapper, authored = splitMailWrapper(authored)
	}
	bounded := textcut.Runes(authored, 2400)
	if len(bounded) != len(authored) {
		e.Excerpt = e.BodyState == mailComplete
		e.BodyState = "incomplete"
	}
	e.Authored = credentialmask.MaskText(bounded)
	return e, nil
}

var (
	notices   = []string{"a file was shared with you.", "eine datei wurde für sie freigegeben.", "calendar invitation updated.", "this is an automatic reply."}
	campaigns = []string{"you are subscribed to this newsletter.", "sie erhalten diesen newsletter."}
)

func splitMailWrapper(text string) (string, string) {
	first, rest, _ := strings.Cut(text, "\n")
	line := strings.ToLower(strings.TrimSpace(first))
	if slices.Contains(notices, line) {
		return "automation", strings.TrimSpace(rest)
	}
	if slices.Contains(campaigns, line) {
		return "marketing", strings.TrimSpace(rest)
	}
	return "", text
}

// A deterministic exit changes owner attention only. Privacy still sees the entire source.
func (e MailEvidence) deterministicWork() string {
	if e.ProviderNotice {
		return "automation"
	}
	if e.BodyState != mailComplete || e.DocumentState != mailNoFiles || e.Forwarded || e.HasContext {
		return ""
	}
	if e.Authored == "" && e.Wrapper != "" {
		return e.Wrapper
	}
	if e.Origin == OriginHuman && e.Subject == "" && e.Prior == "" {
		switch strings.ToLower(e.Authored) {
		case "thank you.", "thanks!", "danke!", "vielen dank.":
			return "noise"
		}
	}
	return ""
}

func (s MailSource) validate() error {
	if s.Activity == "" || s.Seat == "" || s.SourceRevision == "" || s.At.IsZero() || s.ParticipantRevision == "" || s.OwnerRevision == "" {
		return errors.New("mail evidence lacks a source, owner or revision")
	}
	if s.Prior != nil && (!s.Prior.At.Before(s.At) || s.Prior.At.IsZero() || s.Prior.Revision == "") {
		return errors.New("mail context must precede the message")
	}
	return nil
}
