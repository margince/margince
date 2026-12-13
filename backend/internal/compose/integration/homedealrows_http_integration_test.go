// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// GET /home/deals/rows over the real HTTP app: the cap on one request.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestTheBoardRowsRequestTakesAHundredDealsAndRefusesMore(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	askFor := func(n int) string {
		parts := make([]string, n)
		for i := range parts {
			parts[i] = "id=" + ids.NewV7().String()
		}
		return "/v1/home/deals/rows?" + strings.Join(parts, "&")
	}
	for _, c := range []struct {
		asked, want int
	}{{1, http.StatusOK}, {100, http.StatusOK}, {101, http.StatusUnprocessableEntity}} {
		t.Run(fmt.Sprintf("%d ids", c.asked), func(t *testing.T) {
			var out crmcontracts.HomeDealRows
			if status := e.Call(t, "GET", askFor(c.asked), nil, nil, &out); status != c.want {
				t.Fatalf("%d ids answered %d, want %d", c.asked, status, c.want)
			}
		})
	}
}
