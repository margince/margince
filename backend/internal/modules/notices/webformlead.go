// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import "slices"

// KindWebFormLead tells a record's owner that a website form post landed on
// it. Its class is spelled as the kind, the way the approval class is.
const (
	KindWebFormLead  = "web_form_lead"
	ClassWebFormLead = KindWebFormLead
)

// mailedClasses are the classes whose producers stage a message in the
// transaction that writes the notice. Email for any other would never be sent.
var mailedClasses = []string{ClassApprovalPending, ClassWebFormLead}

// WebFormLeadKey names one post's notice, so a sender's retry of the same post
// collapses onto the line its first delivery wrote.
func WebFormLeadKey(sourceKey string) string { return KindWebFormLead + ":" + sourceKey }

// MailedClasses answers the classes a reader may choose email for, sorted, for
// the gate that holds the settings page to the same list.
func MailedClasses() []string { return slices.Sorted(slices.Values(mailedClasses)) }
