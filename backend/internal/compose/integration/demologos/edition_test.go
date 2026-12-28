// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build demoseed

package demologos

import (
	"bytes"
	"errors"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Reserved domains have no website. Publish local artwork through the same
// writer as a resolved logo without asking the crawler to visit those domains.
func TestEditionLogos(t *testing.T) {
	slug := os.Getenv("DEV_SLUG")
	base, err := url.Parse(os.Getenv("DEMO_LOCAL_BASE"))
	if err != nil || base.Scheme != "postgres" || base.Host != "localhost:15432" || base.Path != "/" || base.RawQuery != "" || base.Fragment != "" || base.User.Username() != "margince_app" || !regexp.MustCompile(`^fictional-demo-(en|de|vi)-[a-z0-9-]+$`).MatchString(slug) {
		t.Fatal("isolated local edition required")
	}
	base.Path = "/margince_dev_" + slug
	ctx := principal.WithCorrelationID(t.Context(), ids.NewV7())
	pool, err := database.NewPool(ctx, base.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var user ids.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM app_user WHERE email='admin@demo.test' AND (SELECT count(*) FROM company WHERE source='api')=350`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, Permissions: principal.Permissions{
		Objects: map[string]principal.ObjectGrant{"company": {Read: true, Update: true}}, RowScope: principal.RowScopeAll,
	}})
	cfg := blobstore.Config{Region: os.Getenv("MARGINCE_BLOBSTORE_REGION"), Endpoint: os.Getenv("MARGINCE_BLOBSTORE_ENDPOINT"), Bucket: os.Getenv("MARGINCE_BLOBSTORE_BUCKET"), AccessKey: os.Getenv("MARGINCE_BLOBSTORE_ACCESS_KEY"), SecretKey: os.Getenv("MARGINCE_BLOBSTORE_SECRET_KEY")}
	if cfg.Endpoint != "localhost:29000" || cfg.Bucket != "margince-dev-"+slug {
		t.Fatal("local edition storage required")
	}
	blobs, err := blobstore.New(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	store := contacts.NewStore(compose.InstallationDB(pool))
	rows, err := pool.Query(ctx, `SELECT id,split_part(email,'@',2),coalesce(logo_object_key,'')
 FROM company WHERE source='api' AND email ~ '^info@[a-z]+[.]example$'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id ids.CompanyID
		var domain, stored string
		if err := rows.Scan(&id, &domain, &stored); err != nil {
			t.Fatal(err)
		}
		if stored != "" {
			object, _, err := blobs.Get(ctx, stored)
			if err == nil {
				if err := object.Close(); err != nil {
					t.Fatal(err)
				}
				continue
			}
			if !errors.Is(err, blobstore.ErrNotFound) {
				t.Fatal(err)
			}
		}
		raw, err := os.ReadFile(filepath.Join(os.Getenv("DEMO_LOGOS"), domain+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
			t.Fatal(err)
		}
		key := stored
		if key == "" {
			key = "logos/" + ids.NewV7().String() + ".png"
		}
		if err := blobs.Put(ctx, key, bytes.NewReader(raw), int64(len(raw)), "image/png"); err != nil {
			t.Fatal(err)
		}
		if stored != "" {
			continue
		}
		written, _, err := store.SetCompanyLogo(ctx, id, key, "urn:demo:artwork:"+domain)
		if err != nil || !written {
			t.Fatalf("logo for %s: %v", domain, err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(DISTINCT logo_object_key) FROM company WHERE source='api'`).Scan(&count); err != nil || count != 350 {
		t.Fatalf("found %d logos: %v", count, err)
	}
}
