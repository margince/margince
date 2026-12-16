// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package mailshare

import (
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
)

// Register puts the accept, its precheck and the decline on the deciding
// approvals service.
func Register(svc *approvals.Service, db *database.DB, share ThreadSharer) {
	svc.WithEffect(Kind, acceptEffect(svc, share))
	svc.WithPrecheck(Kind, precheck(db))
	svc.WithDeclinedEffect(Kind, tell(declined))
}

// RegisterExpiry puts the expiry line on the service the clock's sweep runs.
func RegisterExpiry(svc *approvals.Service) *approvals.Service {
	return svc.WithExpiredEffect(Kind, tell(expired))
}
