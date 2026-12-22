// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/calendarevent"
	"github.com/margince/margince/backend/internal/shared/kernel/credentialmask"
	"github.com/margince/margince/backend/internal/shared/kernel/mailquote"
	"github.com/margince/margince/backend/internal/shared/kernel/mailsubject"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// MailProjectionVersion invalidates reuse when the evidence format changes.
const MailProjectionVersion = "email-v5"

// MailDelivery carries observed facts for private classification. A guessed
// direction never establishes authorship.
type MailDelivery struct {
	FileTitles                                              string
	Direction                                               string
	Authenticated, Sent, Calendar, List, Original, Document bool
}

// MailSource is transient. Only the revision digest and bounded decisions may persist.
//
//nolint:tagliatelle // These keys participate in the persisted evidence digest.
type MailSource struct {
	Delivery                                                                    MailDelivery
	ImagesOnly                                                                  bool `json:",omitempty"`
	BusinessFile                                                                bool `json:",omitempty"`
	serviceEvent                                                                mailServiceEvent
	Tasks                                                                       []EarlierTask `json:",omitempty"`
	NoticeDigest                                                                string        `json:",omitempty"`
	Activity, Seat, Mailbox, SourceRevision, ParticipantRevision, OwnerRevision string
	At                                                                          time.Time
	Subject, Body                                                               string
	Role                                                                        storekit.MailRoleProof
	BodyState, DocumentState, DocumentRevision, Origin                          string
	Prior                                                                       []EarlierMail
}

// EarlierMail must have been visible and strictly earlier than the message.
//
//nolint:tagliatelle // The revision digest includes the original direction key.
type EarlierMail struct {
	At             time.Time
	Revision, Body string
	Direction      string `json:",omitempty"`
}

const (
	maxEarlierTasks = 4
	maxEarlierTurns = 16
)

// MailTurn carries only the visible author's words. Revisions stay inside the digest.
//
//nolint:tagliatelle // The review prompt names the direction and text fields by their Go names.
type MailTurn struct {
	Direction string `json:",omitempty"`
	Text      string
}

// EarlierTask binds the visible task to the revision of its source.
type EarlierTask struct {
	Revision string
	AsOf     time.Time
	Task     MailTaskFact
}

// MailTaskFact excludes the task identifier and the assignee from the prompt.
//
//nolint:tagliatelle // The review prompt uses the same field spelling for all task facts.
type MailTaskFact struct {
	Subject string
	Done    bool
	Due     *time.Time `json:",omitempty"`
}

// MailEvidence separates authored text from context that cannot create an obligation.
type MailEvidence struct {
	Quoted                                         string
	Delivery                                       MailDelivery
	imagesOnly                                     bool
	businessFile                                   bool
	serviceEvent                                   mailServiceEvent
	Tasks                                          []MailTaskFact
	Prior                                          []MailTurn
	ContextCut                                     bool
	Digest                                         string
	At                                             time.Time
	Role                                           storekit.MailRoleProof
	Subject, Authored                              string
	Wrapper, BodyState, DocumentState, Origin      string
	Forwarded, HasContext, Excerpt, ProviderNotice bool
}

// ProjectMail binds the raw revision before limiting and masking the excerpt.
func ProjectMail(s MailSource) (MailEvidence, error) {
	if err := s.validate(); err != nil {
		return MailEvidence{}, err
	}
	var tasks []MailTaskFact
	taskCut := len(s.Tasks) > maxEarlierTasks
	// The extra row signals overflow. Its contents cannot influence the decision.
	s.Tasks = s.Tasks[:min(len(s.Tasks), maxEarlierTasks)]
	for _, prior := range s.Tasks {
		fact := prior.Task
		title := credentialmask.MaskText(fact.Subject)
		fact.Subject = textcut.Runes(title, 120)
		taskCut = taskCut || title != fact.Subject
		tasks = append(tasks, fact)
	}
	encoded, err := json.Marshal(struct {
		Version      string
		Source       MailSource
		ServiceEvent mailServiceEvent `json:",omitempty"` //nolint:tagliatelle // Keep the persisted digest stable.
		TaskCut      bool             `json:",omitempty"` //nolint:tagliatelle // Keep the persisted digest stable.
	}{MailProjectionVersion, s, s.serviceEvent, taskCut})
	if err != nil {
		return MailEvidence{}, err
	}
	digest := sha256.Sum256(encoded)
	e := MailEvidence{
		Delivery:     s.Delivery,
		serviceEvent: s.serviceEvent, imagesOnly: s.ImagesOnly, businessFile: s.BusinessFile, Tasks: tasks, ContextCut: taskCut,
		Digest: hex.EncodeToString(digest[:]), At: s.At, Role: s.Role, Origin: s.Origin,
		Subject: credentialmask.MaskText(textcut.Runes(s.Subject, 256)), BodyState: s.BodyState, DocumentState: s.DocumentState,
		Forwarded: mailsubject.IsForward(s.Subject),
	}
	e.ProviderNotice = s.serviceEvent == serviceMeetingNotes || calendarCopy(s.NoticeDigest, s.Subject, s.Body, s.BodyState, e.Forwarded)
	for i, turn := range s.Prior {
		if i >= maxEarlierTurns || textcut.Runes(turn.Body, 20000) != turn.Body {
			e.ContextCut = true
			continue
		}
		previous := authoredMail(turn.Body)
		if previous == "" {
			e.ContextCut = true
			continue
		}
		excerpt := textcut.HeadTail(previous, 512)
		e.ContextCut = e.ContextCut || excerpt != previous
		e.Prior = append(e.Prior, MailTurn{Direction: turn.Direction, Text: excerpt})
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
			e.Forwarded = strings.TrimSpace(body) == ""
			e.Subject = ""
		}
	}
	authored := authoredMail(body)
	e.HasContext = e.Forwarded || !slices.Equal(strings.Fields(plain), strings.Fields(authored))
	if s.Origin == mailMachine {
		e.Wrapper, authored = splitMailWrapper(authored)
	}
	bounded := textcut.HeadTail(authored, 2400)
	if bounded != authored {
		e.Excerpt = e.BodyState == mailComplete
		e.BodyState = "incomplete"
	}
	e.Authored = bounded
	if authored != "" && !e.Excerpt {
		e.Quoted = quotedHistory(body, s.Subject)
	}
	return e, nil
}

// quotedHistory is the text below the sender's own lines. Authored text drops
// blank lines and the capture preamble, so the cut is found on the body itself.
func quotedHistory(body, subject string) string {
	_, own := mailquote.Preamble(body)
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(own, "\r\n", "\n"), "\r", "\n"), "\n")
	// authoredMail drops an indented quote marker too, so the cut must find it.
	marked := make([]string, len(lines))
	for i, line := range lines {
		marked[i] = strings.TrimLeftFunc(line, unicode.IsSpace)
	}
	end := mailquote.OwnTextEnd(marked, subject)
	if end >= len(lines) {
		return ""
	}
	return textcut.HeadTail(strings.TrimSpace(credentialmask.MaskText(strings.Join(lines[end:], "\n"))), 1850)
}

// Remove marked quotes before checking for a sign-off so an inline answer survives.
func authoredMail(body string) string {
	return credentialmask.MaskText(textlang.NewTextOnly(textlang.SenderText(body)))
}

// Share templates describe the entire service envelope. Keep the pattern
// common to Go and PostgreSQL so an edit restores the waiting row immediately.
const (
	mailAutomation = "automation"
	shareName      = `[^[:space:][:punct:][:digit:][:cntrl:]](?:[^[:space:][:punct:][:digit:][:cntrl:]]|[.\x27’-]){0,39}`
	shareHeader    = `(?:a file was shared with you|eine datei wurde für sie freigegeben|` + shareName + `(?: ` + shareName + `){0,4} shared a (?:file|document) with you)[.]?`
	shareURL       = `https://(?:docs|drive)[.]google[.]com/[a-z0-9_./?=&%+#~-]+`
	shareNotice    = `(?i)^` + shareHeader + `(?:[[:space:]]+` + shareURL + `)?$`
)

var (
	pureShare  = regexp.MustCompile(shareNotice)
	shareStart = regexp.MustCompile(`(?i)^` + shareHeader + `(?:[[:space:]]+` + shareURL + `)?[[:space:]\p{Z}]+`)
	shareEnd   = regexp.MustCompile(`(?i)[[:space:]]+` + shareURL + `$`)
)

func splitMailWrapper(text string) (string, string) {
	if pureShare.MatchString(text) {
		return mailAutomation, ""
	}
	if prefix := shareStart.FindString(text); prefix != "" {
		note := text[len(prefix):]
		if !strings.Contains(strings.ToLower(prefix), "https://") {
			note = shareEnd.ReplaceAllString(note, "")
		}
		return mailAutomation, strings.TrimSpace(note)
	}
	return "", text
}

// A deterministic exit changes owner attention only. Privacy still sees the entire source.
func (e MailEvidence) deterministicWork() string {
	if e.ProviderNotice {
		return mailAutomation
	}
	if e.BodyState != mailComplete || e.DocumentState != mailNoFiles || e.Forwarded || e.HasContext {
		return ""
	}
	if e.Authored == "" && e.Wrapper != "" {
		return e.Wrapper
	}
	return ""
}

func (s MailSource) validate() error {
	if s.Activity == "" || s.Seat == "" || s.SourceRevision == "" || s.At.IsZero() || s.ParticipantRevision == "" || s.OwnerRevision == "" {
		return errors.New("mail evidence lacks a source, owner or revision")
	}
	if len(s.Prior) > maxEarlierTurns+1 {
		return errors.New("too many prior turns")
	}
	if len(s.Tasks) > maxEarlierTasks+1 {
		return errors.New("too many prior tasks")
	}
	for _, prior := range s.Tasks {
		if prior.Revision == "" || prior.AsOf.IsZero() || !prior.AsOf.Before(s.At) {
			return errors.New("mail task must predate the message")
		}
	}
	for i, turn := range s.Prior {
		if turn.Direction != "" && turn.Direction != directionInbound && turn.Direction != directionOutbound {
			return errors.New("invalid earlier mail direction")
		}
		if !turn.At.Before(s.At) || turn.At.IsZero() || turn.Revision == "" || (i > 0 && turn.At.After(s.Prior[i-1].At)) {
			return errors.New("mail context must precede the message, newest first")
		}
	}
	return nil
}

func calendarCopy(digest, subject, body, state string, forwarded bool) bool {
	return digest != "" && !forwarded && state == mailComplete && digest == calendarevent.CopyDigest(subject, body)
}
