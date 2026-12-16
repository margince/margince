// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type Input struct {
	Subjects              *model.Subjects
	Language              string
	Check                 func(context.Context) error `json:"-"`
	Reader, Day, Revision string
	Facts                 []Fact
	Partial               bool
	Prior                 *Result
}

type Fact struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Record         string `json:"record,omitempty"`
	Summary        string `json:"summary"`
	Owner          string `json:"owner,omitempty"`
	Recipient      string `json:"recipient,omitempty"`
	SourceActivity string `json:"source_activity,omitempty"`
	Thread         string `json:"thread,omitempty"`
	Due            string `json:"due,omitempty"`
	Obligation     bool   `json:"obligation,omitempty"`
	WaitingUntil   string `json:"waiting_until,omitempty"`
}

type Decision struct {
	ID     string `json:"id"`
	Action string `json:"action"`
	Why    string `json:"why"`
	Review string `json:"review"`
}

type Result struct {
	UsedTools             bool
	Reader, Day, Revision string
	At, Next              time.Time
	First                 string
	Decisions             []Decision
	Unassessed            []string
	Partial               bool
}
