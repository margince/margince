// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// What an outcome keeps so it can be taken back. The receipt lives on the
// logged call, in the call's own raw field, and never leaves the server. The
// answer names only the call. An undo reads the receipt from the call, so the
// caller cannot hand it a wider one. The call being archived is the receipt
// being used up.

import (
	"encoding/json"
	"fmt"
	"time"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// receiptKey is where the receipt sits in the call's raw field.
const receiptKey = "call_outcome_receipt"

// taskImage is a task as the outcome found it.
type taskImage struct {
	Subject    string     `json:"subject"`
	DueAt      *time.Time `json:"due_at"`
	DueHasTime bool       `json:"due_has_time"`
	IsDone     bool       `json:"is_done"`
}

// storedReceipt is everything an undo needs and may trust.
type storedReceipt struct {
	// Actor is the seller who recorded the outcome. Nobody else can take it back.
	Actor   string                             `json:"actor"`
	Item    briefapi.CallOutcomeItem           `json:"item"`
	Outcome briefapi.CallOutcomeReceiptOutcome `json:"outcome"`

	TaskID *string `json:"task_id,omitempty"`
	// TaskCreated is true when the outcome made the task.
	TaskCreated bool       `json:"task_created,omitempty"`
	TaskBefore  *taskImage `json:"task_before,omitempty"`
	// TaskVersionAfter is the task's version the outcome's own writes left. A
	// change of any kind after that makes the task a colleague's to keep.
	TaskVersionAfter int64 `json:"task_version_after,omitempty"`

	ContactBefore *string `json:"contact_before,omitempty"`
	ContactAfter  *string `json:"contact_after,omitempty"`

	// StageBefore and CloseHistoryID name the close of a deal: the stage it
	// left and the stage history row of the move to lost.
	StageBefore    *string `json:"stage_before,omitempty"`
	CloseHistoryID *string `json:"close_history_id,omitempty"`
	// CloseAuditID is the audit row of the close, which holds the override it cleared.
	CloseAuditID *string `json:"close_audit_id,omitempty"`
	// LeadVersionAfter is the lead's version the close left.
	LeadVersionAfter int64 `json:"lead_version_after,omitempty"`
	// StampedFirstResponse is true when the outcome set or moved the lead's
	// first-response stamp. The undo then re-derives it from the remaining touches.
	StampedFirstResponse bool `json:"stamped_first_response,omitempty"`
	// OpensDeal marks an outcome that turned the lead into a contact with a deal.
	// That cannot be taken back here, so its undo changes nothing.
	OpensDeal bool `json:"opens_deal,omitempty"`
}

// raw is the receipt as the call's raw field holds it.
func (r storedReceipt) raw() (map[string]any, error) {
	encoded, err := json.Marshal(r)
	if err != nil {
		return nil, fmt.Errorf("homeoutcome: encoding the receipt: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(encoded, &doc); err != nil {
		return nil, fmt.Errorf("homeoutcome: encoding the receipt: %w", err)
	}
	return map[string]any{receiptKey: doc}, nil
}

// receiptOf reads the receipt off a call. It answers false for a call that no outcome logged.
func receiptOf(call commonapi.Activity) (storedReceipt, bool) {
	var out storedReceipt
	if call.Raw == nil {
		return out, false
	}
	doc, ok := (*call.Raw)[receiptKey]
	if !ok {
		return out, false
	}
	encoded, err := json.Marshal(doc)
	if err != nil || json.Unmarshal(encoded, &out) != nil {
		return out, false
	}
	return out, out.Actor != "" && out.idsParse()
}

// idsParse says whether every id the receipt names is one.
func (r storedReceipt) idsParse() bool {
	for _, id := range []*string{r.TaskID, r.ContactBefore, r.ContactAfter, r.StageBefore, r.CloseHistoryID, r.CloseAuditID} {
		if id == nil {
			continue
		}
		if _, err := ids.Parse(*id); err != nil {
			return false
		}
	}
	return true
}

func imageOf(a commonapi.Activity) *taskImage {
	image := taskImage{DueAt: a.DueAt, DueHasTime: a.DueHasTime != nil && *a.DueHasTime, IsDone: a.IsDone != nil && *a.IsDone}
	if a.Subject != nil {
		image.Subject = *a.Subject
	}
	return &image
}

func versionOf(a commonapi.Activity) int64 {
	if a.Version == nil {
		return 0
	}
	return int64(*a.Version)
}
