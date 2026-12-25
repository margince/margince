// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build demoseed

package demoreview

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type example struct {
	Kind, Match, Why, Action, Sender string
}

func (e example) matches(f homereview.Fact) bool {
	if f.Kind != e.Kind {
		return false
	}
	if e.Sender == "" {
		return strings.HasPrefix(f.Summary, e.Match)
	}
	// A linked contact adds a display name around the same mailbox.
	return strings.HasSuffix(f.Summary, " "+e.Sender+": "+e.Match) ||
		strings.HasSuffix(f.Summary, "<"+e.Sender+">: "+e.Match)
}

type editionClient struct {
	*ai.FakeClient
	examples []example
}

func (c *editionClient) Complete(ctx context.Context, req model.Request) (model.Response, error) {
	for _, msg := range req.Messages {
		start := strings.Index(msg.Content, `{"Clock":`)
		if start < 0 {
			continue
		}
		var input struct{ Facts []homereview.Fact }
		if err := json.NewDecoder(strings.NewReader(msg.Content[start:])).Decode(&input); err != nil {
			return model.Response{}, err
		}
		var ranked []homereview.Decision
		seen := map[string]bool{}
		for _, e := range c.examples {
			for _, f := range input.Facts {
				if seen[f.ID] || !e.matches(f) {
					continue
				}
				ranked = append(ranked, homereview.Decision{ID: f.ID, Action: e.Action, Why: e.Why})
				seen[f.ID] = true
			}
		}
		for _, f := range input.Facts {
			if !seen[f.ID] {
				return model.Response{}, errors.New("unrecognized demo fact")
			}
		}
		if len(ranked) == 0 {
			return model.Response{}, errors.New("no matching rehearsal")
		}
		type answer struct {
			First     string                `json:"first"`
			Decisions []homereview.Decision `json:"decisions"`
		}
		raw, err := json.Marshal(map[string]answer{"final": {First: ranked[0].ID, Decisions: ranked}})
		if err != nil {
			return model.Response{}, err
		}
		return ai.NewFakeClient().Script(string(raw)).Complete(ctx, req)
	}
	return model.Response{}, errors.New("missing portfolio")
}

func TestEditionReview(t *testing.T) {
	slug := os.Getenv("DEV_SLUG")
	if !regexp.MustCompile(`^fictional-demo-(en|de|vi)-[a-z0-9-]+$`).MatchString(slug) {
		t.Fatal("isolated demo required")
	}
	client := &editionClient{FakeClient: ai.NewFakeClient()}
	if err := json.NewDecoder(os.Stdin).Decode(&client.examples); err != nil {
		t.Fatal(err)
	}
	ctx := principal.WithCorrelationID(t.Context(), ids.NewV7())
	name := "margince_dev_" + slug
	base, err := url.Parse(os.Getenv("DEMO_LOCAL_BASE"))
	if err != nil || base.Scheme != "postgres" || base.Host != "localhost:15432" || base.Path != "/" || base.RawQuery != "" || base.Fragment != "" || base.User.Username() != "margince_app" {
		t.Fatal("default local app connection required")
	}
	base.Path = "/" + name
	pool, err := database.NewPool(ctx, base.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var ok bool
	err = pool.QueryRow(ctx, `SELECT current_database()=$1
 AND NOT EXISTS(SELECT FROM home_review)
 AND (SELECT count(*) FROM deal)=250
 AND (SELECT count(*) FROM contact)=1200
 AND (SELECT count(*) FROM activity WHERE source_system='edition' AND kind='task')=716
 AND NOT EXISTS(SELECT FROM app_user WHERE email NOT LIKE '%@lattice.example' AND email<>'admin@demo.test')
 AND NOT EXISTS(SELECT FROM agent_standing_grant g JOIN app_user u ON g.user_id=u.id
 WHERE g.state='granted' AND (g.agent_spec<>'home_review' OR u.email NOT IN ('admin@demo.test','seat0@lattice.example','seat10@lattice.example')))`, name).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("unexpected demo census: %v", err)
	}
	path, err := compose.NewLocalModelPath(ai.FakeRoutingConfig(), ai.WithHarnessClient(ai.ProviderFake, client), ai.WithoutResultCache())
	if err != nil {
		t.Fatal(err)
	}
	service := compose.NewRunnerService(pool, path.AgentLoop, path.DraftReply, search.NewRetriever(search.NewStore(compose.InstallationDB(pool)), path.Embedder), slog.Default(), compose.SendPath{}, compose.WithHomeReviewer(path.HomeReview))
	if err := service.Tick(ctx, clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM home_review`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("found %d reviews: %v", count, err)
	}
}
