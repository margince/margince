// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestSignedOrderKeepsTheAddendumRequestOpen(t *testing.T) {
	now := time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)
	reader, owner := ids.NewV7(), ids.NewV7()
	d := deals.HomeDeal{ID: ids.NewV7(), CompanyOwnerID: &reader, OwnerID: &owner}
	note := touchAt(commonapi.ActivityKindNote, commonapi.ActivityDirectionInbound, now.AddDate(0, 0, -10), "Budget frozen.")
	noteID := ids.UUID(note.Id)
	filings := map[ids.UUID]filing{noteID: {count: 1}}
	history := []commonapi.Activity{note}
	files := []homereview.DealDocument{
		{Version: ids.NewV7(), Name: "Order.pdf", SignedOn: "2026-05-05"},
		{Version: ids.NewV7(), Name: "Signed addendum.pdf"},
	}
	task := touchAt(commonapi.ActivityKindTask, commonapi.ActivityDirectionOutbound, now.AddDate(0, 0, -9), "Request a signature on the addendum")
	history = append(history, task)
	filings[ids.UUID(task.Id)] = filing{count: 1}
	if quietDeal(d, reader, now, history, filings) {
		t.Fatal("an open task must prevent reuse")
	}
	fact := reviewDeal(d, reader, now, history, filings, nil, time.UTC, time.UTC)
	fact.Documents = files
	in := homereview.Input{
		Reader: reader.String(), Day: now.Format(time.DateOnly), Language: "en", Policy: "rank", Revision: "initial",
		Subjects: &model.Subjects{Deals: []ids.UUID{d.ID}, Activities: []ids.UUID{noteID, ids.UUID(task.Id)}},
		Facts:    []homereview.Fact{fact},
	}
	r, err := homereview.Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if !r.NeedsModel() || !strings.Contains(r.Evidence, *task.Body) || strings.Contains(r.Evidence, files[0].Version.String()) {
		t.Fatalf("expected an open request with local record labels: %s", r.Evidence)
	}
	var wire struct {
		Facts []struct {
			Documents []struct {
				Name, Version string
				SignedOn      string `json:"signed_on"`
			}
		}
	}
	if err := json.Unmarshal([]byte(r.Evidence), &wire); err != nil {
		t.Fatal(err)
	}
	if len(wire.Facts) != 1 || len(wire.Facts[0].Documents) != 2 {
		t.Fatal(r.Evidence)
	}
	for i, doc := range wire.Facts[0].Documents {
		_, readable := r.Record(doc.Version)
		if readable || !strings.HasPrefix(doc.Version, "d") || (i > 0 && doc.Version == wire.Facts[0].Documents[0].Version) {
			t.Fatalf("expected distinct local document labels, got %q", doc.Version)
		}
		if doc.Name != files[i].Name || doc.SignedOn != files[i].SignedOn {
			t.Fatalf("document %d lost its own signature state: %+v", i, doc)
		}
	}
}
