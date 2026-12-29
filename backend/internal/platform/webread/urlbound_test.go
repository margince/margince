// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webread

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestAPagesAddressesStayWithinTheHarvestBound(t *testing.T) {
	base, err := url.Parse("https://acme.example.test/" + strings.Repeat("p", maxURLBytes-100) + "/")
	if err != nil {
		t.Fatal(err)
	}
	var body strings.Builder
	const references = 2 * maxHarvestBytes / maxURLBytes
	for i := range references {
		fmt.Fprintf(&body, `<link rel="icon" href="?%d"><a href="?%d">x</a><script src="?%d"></script>`, i, i, i)
	}
	scripts, _ := extractStackMarkers(body.String(), base)
	var icons []string
	for _, icon := range extractHeadAssets(body.String(), base).icons {
		icons = append(icons, icon.URL)
	}
	for name, harvested := range map[string][]string{
		"links": extractLinks(body.String(), base), "scripts": scripts, "icons": icons,
	} {
		total := 0
		for _, address := range harvested {
			total += len(address)
		}
		if total > maxHarvestBytes {
			t.Errorf("%s hold %d bytes of addresses, want at most %d", name, total, maxHarvestBytes)
		}
		if len(harvested) == 0 || !strings.HasSuffix(harvested[0], "/?0") {
			t.Errorf("%s lost the page's first address", name)
		}
	}
}

func TestAnOverlongAddressIsNeitherAskedForNorFollowed(t *testing.T) {
	long := "/" + strings.Repeat("p", maxURLBytes)
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.WriteHeader(http.StatusNotFound)
		case "/moved":
			http.Redirect(w, r, long, http.StatusFound)
		case "/near":
			http.Redirect(w, r, "/page", http.StatusFound)
		default:
			asked = append(asked, r.URL.Path)
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<p>Acme</p>"))
		}
	}))
	t.Cleanup(server.Close)
	fetcher := newFetcher(server.Client().Transport)

	for _, path := range []string{long, "/moved"} {
		if _, err := fetcher.FetchPage(context.Background(), server.URL+path); !errors.Is(err, ErrURLTooLong) {
			t.Errorf("reading %.12s… answered %v, want ErrURLTooLong", path, err)
		}
	}
	if len(asked) != 0 {
		t.Errorf("the server was asked for %d overlong addresses", len(asked))
	}
	if page, err := fetcher.FetchPage(context.Background(), server.URL+"/near"); err != nil || page.Text != "Acme" {
		t.Errorf("an ordinary redirect read as (%q, %v)", page.Text, err)
	}
}
