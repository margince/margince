// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package notices

import (
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/contracts/common"
)

func TestTheFinalNotificationPageHasAnArrayAndNoCursor(t *testing.T) {
	t.Parallel()
	body, err := json.Marshal(centrePageWire(CentrePage{}))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["items"]) != "[]" || string(fields["unread_count"]) != "0" || fields["next_cursor"] != nil {
		t.Errorf("empty notification page: %s", body)
	}
}

func TestAnUnreadNotificationSharesItsOriginWithTheNotice(t *testing.T) {
	t.Parallel()
	origin := &common.NoticeOrigin{ActorName: new("Morgan")}
	page := centrePageWire(CentrePage{
		Items:       []CentreItem{{Notice: Notice{Origin: origin, Subject: "A change"}, Counted: true}},
		NextCursor:  "older",
		UnreadCount: 2,
	})
	if len(page.Items) != 1 || !page.Items[0].Counted || page.UnreadCount != 2 || page.NextCursor == nil || *page.NextCursor != "older" {
		t.Fatalf("notification page lost its count or next cursor: %+v", page)
	}
	item := page.Items[0]
	if item.Origin == nil || item.Origin.ActorName == nil || *item.Origin.ActorName != "Morgan" || item.ReadAt != nil {
		t.Errorf("wrong origin or read state: %+v", item)
	}
}
