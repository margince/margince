// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package releasefeed checks publisher notices without identifying the installation.
package releasefeed

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/mod/semver"

	"github.com/margince/margince/backend/internal/platform/outbound"
	"github.com/margince/margince/backend/internal/shared/buildinfo"
)

const endpoint = "https://raw.githubusercontent.com/margince/margince/security-feed/releases.json"

// PublicKey pins the publisher in the build, independent of the feed.
var PublicKey string

// Release binds the warning and its validity window under one signature.
type Release struct {
	Version  string    `json:"version"`
	Severity string    `json:"severity"`
	Advisory string    `json:"advisory"`
	Issued   time.Time `json:"issued"`
	Expires  time.Time `json:"expires"`
}

var (
	latest     atomic.Pointer[Release]
	advisoryID = regexp.MustCompile(`^GHSA-[a-z0-9]{4}-[a-z0-9]{4}-[a-z0-9]{4}$`)
)

// Current hides expired notices and fixes already installed.
func Current() *Release {
	return latest.Load().available(buildinfo.ReleaseVersion, time.Now())
}

func (r *Release) available(installed string, now time.Time) *Release {
	installed = "v" + strings.TrimPrefix(installed, "v")
	if r == nil || !semver.IsValid(installed) || semver.Compare(installed, r.Version) >= 0 || now.Before(r.Issued) || !now.Before(r.Expires) {
		return nil
	}
	return r
}

func verified(body []byte, key ed25519.PublicKey, now time.Time) (*Release, error) {
	var envelope struct{ Payload, Signature []byte }
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, err
	}
	if len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, envelope.Payload, envelope.Signature) {
		return nil, errors.New("invalid release signature")
	}
	var r Release
	if err := json.Unmarshal(envelope.Payload, &r); err != nil {
		return nil, err
	}
	if !semver.IsValid(r.Version) || semver.Canonical(r.Version) != r.Version || semver.Prerelease(r.Version) != "" || !advisoryID.MatchString(r.Advisory) {
		return nil, errors.New("invalid release or advisory")
	}
	switch r.Severity {
	case "low", "moderate", "high", "critical":
	default:
		return nil, errors.New("invalid severity")
	}
	if r.Issued.After(now) || !r.Expires.After(now) || r.Expires.Sub(r.Issued) > 48*time.Hour {
		return nil, errors.New("release feed outside its validity window")
	}
	return &r, nil
}

// Start makes no outbound requests unless the operator opts in.
func Start(ctx context.Context, log *slog.Logger, enabled bool) {
	if enabled {
		go watch(ctx, log)
	}
}

func watch(ctx context.Context, log *slog.Logger) {
	key, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		log.Warn("Security release notices require a build with the publisher's public key")
		return
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		if err := refresh(ctx, client, key); err != nil && ctx.Err() == nil {
			log.Warn("Could not verify the public security release feed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func refresh(ctx context.Context, client *http.Client, key ed25519.PublicKey) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", outbound.ReleaseCheckHeader)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("release feed returned HTTP %d", resp.StatusCode)
	}
	const limit = 8192
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return err
	}
	if len(body) > limit {
		return errors.New("release feed exceeds size limit")
	}
	r, err := verified(body, key, time.Now())
	if err != nil {
		return err
	}
	if prev := latest.Load(); prev != nil && (r.Issued.Before(prev.Issued) || semver.Compare(r.Version, prev.Version) < 0) {
		return errors.New("release feed went backwards")
	}
	latest.Store(r)
	return nil
}
