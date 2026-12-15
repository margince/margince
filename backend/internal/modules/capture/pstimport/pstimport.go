// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package pstimport turns a stored Outlook data file into history-import pages.
// It owns what is specific to a file: which folders are read, where a page
// stops and resumes, and how a refusal reads. Each message goes through the
// same mailmap and Sink as the provider imports, so every gate applies as is.
package pstimport

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Folder is one folder of the file and the messages it holds.
type Folder struct {
	ID       uint64
	Path     string
	Messages int
	// Special is the role the file records for the folder: Sent, Deleted,
	// Junk or "". A display name is in the language of the Outlook that wrote
	// the file, so no rule here reads one.
	Special string
}

// The roles a file can record for a folder.
const (
	Sent    = "sent"
	Deleted = "deleted"
	Junk    = "junk"
)

// Message is one message read from the file, as MIME bytes.
type Message struct {
	FolderID   uint64
	FolderPath string
	// FolderSpecial is the role of the message's folder, as in Folder.Special.
	FolderSpecial string
	ReceivedAt    time.Time
	MIME          []byte
	// Damaged is set, with no MIME, when the file cannot yield this message.
	// The walk goes on, so one bad message does not stop the rest.
	Damaged error
}

// Reader is the seam onto the file reader. Walk calls fn for each message of
// the named folders in file order and stops at the first error fn returns.
type Reader interface {
	Folders() ([]Folder, error)
	Walk(ctx context.Context, folderIDs []uint64, fn func(Message) error) error
}

// Source is what a run stores about its file: the blob key and the folders
// chosen. Empty Folders means the default selection.
type Source struct {
	File    string   `json:"file"`
	Name    string   `json:"name,omitempty"`
	Folders []uint64 `json:"folders,omitempty"`
}

// DefaultSelected says whether a folder is read when the contact picked none.
// Deleted and junk mail is left out because the owner threw it away. The
// preview shows each folder, so a contact can still pick them.
func DefaultSelected(f Folder) bool {
	return f.Messages > 0 && f.Special != Deleted && f.Special != Junk
}

// Plan is the ordered folders a run reads. The order is by path then id, so a
// resumed run walks the same sequence its token was made for.
func Plan(all []Folder, chosen []uint64) []Folder {
	var plan []Folder
	for _, f := range all {
		if f.Messages == 0 {
			continue
		}
		if len(chosen) == 0 && !DefaultSelected(f) {
			continue
		}
		if len(chosen) > 0 && !slices.Contains(chosen, f.ID) {
			continue
		}
		plan = append(plan, f)
	}
	slices.SortFunc(plan, func(a, b Folder) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return plan
}

// Total is how many messages the plan holds: the run's progress denominator.
func Total(plan []Folder) int {
	n := 0
	for _, f := range plan {
		n += f.Messages
	}
	return n
}

// Unknown names the chosen ids that match no folder with messages, so a start
// can refuse a selection the file does not hold.
func Unknown(all []Folder, chosen []uint64) []uint64 {
	var bad []uint64
	for _, id := range chosen {
		if !slices.ContainsFunc(all, func(f Folder) bool { return f.ID == id && f.Messages > 0 }) {
			bad = append(bad, id)
		}
	}
	return bad
}

// Token is a place in the plan: the folder index and how many of its messages
// are already read.
type Token struct{ Folder, Message int }

// ErrBadToken marks a page token that this plan cannot have produced.
var ErrBadToken = errors.New("pstimport: unreadable page token")

// String is the token the engine stores; the first page's token is "".
func (t Token) String() string { return strconv.Itoa(t.Folder) + "." + strconv.Itoa(t.Message) }

// ParseToken reads a stored token. "" is the first page.
func ParseToken(s string) (Token, error) {
	if s == "" {
		return Token{}, nil
	}
	f, m, ok := strings.Cut(s, ".")
	folder, err1 := strconv.Atoi(f)
	message, err2 := strconv.Atoi(m)
	if !ok || err1 != nil || err2 != nil || folder < 0 || message < 0 {
		return Token{}, fmt.Errorf("%w %q", ErrBadToken, s)
	}
	return Token{Folder: folder, Message: message}, nil
}

// MaxFileBytes is the largest file an upload keeps. The contract states the
// same number in prose, and the upload route's body ceiling derives from it.
const MaxFileBytes int64 = 2 << 30
