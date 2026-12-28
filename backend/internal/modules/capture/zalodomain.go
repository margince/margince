// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Zalo refuses a webhook URL until the Zalo app has verified the URL's domain.
// Of Zalo's three methods, the HTML file is the one the api can answer alone.
// Zalo names a file zalo_verifier<code>.html and fetches it from the domain root.
// The api serves that one file for the one saved code.

import (
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ZaloVerifierPrefix opens the name of every file Zalo's domain check fetches.
const ZaloVerifierPrefix = "/zalo_verifier"

const zaloVerifierSuffix = ".html"

// zaloVerifierCode is the code in the name of Zalo's file. The bound keeps a
// stray word from being saved and serves nothing a path could not already say.
var zaloVerifierCode = regexp.MustCompile(`^[A-Za-z0-9_-]{8,128}$`)

// zaloMetaTag is the tag Zalo shows for the meta tag method. It carries the
// code the file method names, so a pasted tag saves the same file.
var zaloMetaTag = regexp.MustCompile(`zalo-platform-site-verification["']?\s+content\s*=\s*["']([^"']*)["']`)

// ErrZaloVerifierUnreadable is a pasted value that holds no Zalo code.
var ErrZaloVerifierUnreadable = errors.New("capture: no zalo verification code in the value")

// ZaloDomainVerifier is the code of the file the api serves. A boot source
// sets it for a stack whose admin cannot reach the screen, such as a dev tunnel.
var ZaloDomainVerifier = config.DefineStored(config.Spec[string]{
	Key:      "capture.zalo_domain_verifier",
	Env:      "MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER",
	Type:     config.String,
	Default:  config.Some(""),
	Validate: validZaloVerifier,
	Roles:    []config.Role{config.RoleAPI},
	Doc:      "The code in the name of the domain check file a Zalo app issued; the api serves zalo_verifier<code>.html at the root of its host.",
}, config.Store{
	RBACObject: channelConnectionObject, AuditVerb: captureAuditVerb,
	// The file is fetched by Zalo, which holds no session to read it with.
	MachineryApplied: true,
})

func validZaloVerifier(code string) error {
	if code != "" && !zaloVerifierCode.MatchString(code) {
		return ErrZaloVerifierUnreadable
	}
	return nil
}

// ReadZaloVerifier reads what an admin pasted from Zalo: the file's name, its
// address, the bare code or the meta tag. Empty answers empty, which stops
// serving the file.
func ReadZaloVerifier(pasted string) (string, error) {
	value := strings.TrimSpace(pasted)
	if value == "" {
		return "", nil
	}
	if tag := zaloMetaTag.FindStringSubmatch(value); tag != nil {
		value = tag[1]
	} else {
		if address, err := url.Parse(value); err == nil && address.Host != "" {
			value = address.Path
		}
		value = zaloVerifierFileCode(value)
	}
	if !zaloVerifierCode.MatchString(value) {
		return "", ErrZaloVerifierUnreadable
	}
	return value, nil
}

// zaloVerifierFileCode takes the code out of a whole file name. Anything else is
// the code as pasted, so a code that itself starts with the prefix stays whole.
func zaloVerifierFileCode(value string) string {
	name, named := strings.CutPrefix(strings.TrimPrefix(value, "/"), ZaloVerifierPrefix[1:])
	if code, whole := strings.CutSuffix(name, zaloVerifierSuffix); named && whole {
		return code
	}
	return value
}

// ZaloDomainSettings reads and saves the code for the admin's screen. Its zero
// value answers 503, for a role that composes no stored settings.
type ZaloDomainSettings struct {
	Config *config.Config
	Locks  func(context.Context, []config.Any) *[]commonapi.SettingLock
}

// WithZaloDomainSettings returns a copy that serves the verification file's settings.
func (h ChannelHandlers) WithZaloDomainSettings(settings ZaloDomainSettings) ChannelHandlers {
	h.domain = settings
	return h
}

// GetZaloDomainVerification answers the file the api serves now.
func (h ChannelHandlers) GetZaloDomainVerification(w http.ResponseWriter, r *http.Request) {
	if !h.domainComposed(w, r) {
		return
	}
	code, err := config.StoredVal(r.Context(), h.domain.Config, ZaloDomainVerifier)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireZaloDomain(r.Context(), code))
}

// UpdateZaloDomainVerification saves the code of the file Zalo issued.
func (h ChannelHandlers) UpdateZaloDomainVerification(w http.ResponseWriter, r *http.Request) {
	if !h.domainComposed(w, r) {
		return
	}
	// The grant and the lock come before the value, so a caller who may not
	// save it learns nothing from how the value reads.
	ctx := r.Context()
	if err := auth.RequireHuman(ctx); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := auth.Require(ctx, channelConnectionObject, principal.ActionUpdate); err != nil {
		httperr.Write(w, r, err)
		return
	}
	var req connectorsapi.UpdateZaloDomainVerificationRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// Empty text stops serving the file; a body that forgot the field, or sent null, must not.
	const valueRequired = "send value: Zalo's file name or meta tag, or empty text to stop serving the file"
	err := httperr.RequireSent(r, "value", valueRequired)
	if err == nil && slices.Contains(httperr.ClearedFields(r), "value") {
		err = httperr.Validation("value", "required", valueRequired)
	}
	if err != nil {
		httperr.Write(w, r, h.domain.Config.LockFirst(ctx, ZaloDomainVerifier.Key(), err))
		return
	}
	code, err := ReadZaloVerifier(req.Value)
	if err != nil {
		httperr.Write(w, r, h.domain.Config.LockFirst(ctx, ZaloDomainVerifier.Key(), httperr.Validation("value", "zalo_verifier_unreadable",
			"Paste the name of the HTML file Zalo gives, zalo_verifier<code>.html, or its meta tag.")))
		return
	}
	if err := config.Save(r.Context(), h.domain.Config, ZaloDomainVerifier, code); err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, h.wireZaloDomain(r.Context(), code))
}

func (h ChannelHandlers) domainComposed(w http.ResponseWriter, r *http.Request) bool {
	if h.domain.Config != nil {
		return true
	}
	httperr.Write(w, r, &httperr.DetailedError{
		Status: http.StatusServiceUnavailable, Code: "zalo_domain_settings_not_configured",
		Detail: "This deployment stores no settings, so it serves no Zalo domain file.",
	})
	return false
}

func (h ChannelHandlers) wireZaloDomain(ctx context.Context, code string) connectorsapi.ZaloDomainVerification {
	var out connectorsapi.ZaloDomainVerification
	if h.domain.Locks != nil {
		out.Locks = h.domain.Locks(ctx, []config.Any{ZaloDomainVerifier})
	}
	if code == "" {
		return out
	}
	name := ZaloVerifierPrefix[1:] + code + zaloVerifierSuffix
	out.FileName = &name
	if root, err := url.Parse(h.webhookBaseURL); err == nil && root.Scheme != "" && root.Host != "" {
		address := (&url.URL{Scheme: root.Scheme, Host: root.Host, Path: "/" + name}).String()
		out.FileUrl = &address
	}
	return out
}

// zaloFileCallsPerMinute bounds how often one caller may ask for a file name:
// each ask that names one reads the database.
const zaloFileCallsPerMinute = 60

// ZaloDomainFile serves Zalo's verification file in front of the api's mux.
// Any other request, and a caller over the limit, goes on to the mux. It gets
// the answer it would get were this not there; only a failed read differs.
type ZaloDomainFile struct {
	code    func(context.Context) (string, error)
	perPeer *ratelimit.Limiter
	next    http.Handler
}

// NewZaloDomainFile serves the file for the code stored through db, and hands
// every other request to next.
func NewZaloDomainFile(db *database.DB, next http.Handler) ZaloDomainFile {
	return zaloDomainFileOn(func(ctx context.Context) (code string, err error) {
		err = db.Tx(ctx, func(tx pgx.Tx) error {
			code, err = config.StoredApplyTx(ctx, tx, config.Bound(ctx), ZaloDomainVerifier)
			return err
		})
		return code, err
	}, ratelimit.New, next)
}

func zaloDomainFileOn(code func(context.Context) (string, error), newLimiter func(string, ratelimit.Kind, int, time.Duration) *ratelimit.Limiter, next http.Handler) ZaloDomainFile {
	return ZaloDomainFile{code: code, perPeer: newLimiter("zalo-domain-file/per-ip", ratelimit.FailClosed, zaloFileCallsPerMinute, time.Minute), next: next}
}

func (f ZaloDomainFile) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	asked, named := strings.CutPrefix(r.URL.Path, ZaloVerifierPrefix)
	asked, file := strings.CutSuffix(asked, zaloVerifierSuffix)
	if !named || !file || !zaloVerifierCode.MatchString(asked) || (r.Method != http.MethodGet && r.Method != http.MethodHead) ||
		!f.perPeer.Allow(httpserver.ClientIP(r)) {
		f.next.ServeHTTP(w, r)
		return
	}
	saved, err := f.code(r.Context())
	if err != nil {
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusServiceUnavailable, Code: "zalo_domain_file_unavailable",
			Detail: "The file cannot be read now. Try again later.",
		})
		return
	}
	if saved == "" || subtle.ConstantTimeCompare([]byte(saved), []byte(asked)) != 1 {
		f.next.ServeHTTP(w, r)
		return
	}
	header := w.Header()
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy", "default-src 'none'")
	header.Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = io.WriteString(w, zaloVerifierPage(saved))
}

// zaloVerifierPage is the file as Zalo issues it: its meta tag names the code,
// which zaloVerifierCode holds to letters, digits, "_" and "-".
func zaloVerifierPage(code string) string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
<meta property="zalo-platform-site-verification" content="` + code + `" />
</head>
<body>
There Is No Limit To What You Can Accomplish Using Zalo!
</body>
</html>
`
}
