// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The licensed-data-provider surface (ADR-0101, PI-WIRE-1..6): read the
// connections, connect or rotate a key, patch the saved policy, disconnect,
// delete retained data, and queue or read a contact's enrichment run.
//
// Thin transport. The integrations store owns every RBAC gate and every write;
// what happens here is decoding, mapping and who may act on a provider.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/providerwire"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	integrationsapi "github.com/margince/margince/backend/internal/contracts/integrations"
	"github.com/margince/margince/backend/internal/modules/integrations"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	opt "github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/ports/provider"
)

type integrationsHandlers struct {
	store *integrations.Store
	runs  provider.RunService
	// pool is here for ONE read: whether the caller may see the contact a paid
	// lookup is about. The store carries its own handle for everything else.
	pool *pgxpool.Pool
}

func (h integrationsHandlers) ListProviderConnections(w http.ResponseWriter, r *http.Request) {
	if h.store == nil {
		httperr.NotImplemented(w, r, "ListProviderConnections")
		return
	}
	conns, err := h.store.List(r.Context())
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	out := make([]integrationsapi.ProviderConnection, 0, len(conns))
	for _, c := range conns {
		out = append(out, toProviderConnection(c))
	}
	httperr.WriteJSON(w, http.StatusOK, struct {
		Data []integrationsapi.ProviderConnection `json:"data"`
	}{Data: out})
}

func (h integrationsHandlers) ConnectProvider(w http.ResponseWriter, r *http.Request, name commonapi.Provider, _ integrationsapi.ConnectProviderParams) {
	if h.store == nil {
		httperr.NotImplemented(w, r, "ConnectProvider")
		return
	}
	// Human-only (x-agent-access): an agent never binds a paid credential.
	if err := auth.RequireHuman(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	var body integrationsapi.ConnectProviderRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	// An omitted key becomes empty, and the store refuses an empty one by name.
	conn, err := h.store.Connect(r.Context(), integrations.ConnectInput{
		Provider: string(name),
		APIKey:   opt.OrEmpty(body.ApiKey),
		Config:   fromProviderConfig(body.Configuration),
	})
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, toProviderConnection(conn))
}

func (h integrationsHandlers) UpdateProviderConnection(w http.ResponseWriter, r *http.Request, name commonapi.Provider, params integrationsapi.UpdateProviderConnectionParams) {
	if h.store == nil {
		httperr.NotImplemented(w, r, "UpdateProviderConnection")
		return
	}
	if err := auth.RequireHuman(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	var body integrationsapi.UpdateProviderConnectionRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	// Read off the header rather than the generated params struct, which is
	// the house spelling (contacts, deals, roles): httperr.IfMatchVersion
	// is where "a bare integer, not a quoted ETag" and the malformed-header
	// refusal are decided once, for every surface.
	ifVersion, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	var version int64
	if ifVersion != nil {
		version = *ifVersion
	}
	patch := fromProviderConfigPatch(body.Configuration)
	conn, err := h.store.UpdateConfig(r.Context(), string(name), patch, version)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, toProviderConnection(conn))
}

func (h integrationsHandlers) DisconnectProvider(w http.ResponseWriter, r *http.Request, name commonapi.Provider) {
	if h.store == nil {
		httperr.NotImplemented(w, r, "DisconnectProvider")
		return
	}
	if err := auth.RequireHumanOrItsAgent(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := h.store.Disconnect(r.Context(), string(name)); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h integrationsHandlers) DeleteProviderData(w http.ResponseWriter, r *http.Request, name commonapi.Provider) {
	if h.store == nil {
		httperr.NotImplemented(w, r, "DeleteProviderData")
		return
	}
	if err := auth.RequireHuman(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	if err := h.store.DeleteProviderData(r.Context(), string(name)); err != nil {
		httperr.Write(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h integrationsHandlers) CreateContactEnrichmentRun(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ integrationsapi.CreateContactEnrichmentRunParams) {
	if h.runs == nil {
		httperr.NotImplemented(w, r, "CreateContactEnrichmentRun")
		return
	}
	if err := auth.RequireHumanOrItsAgent(r.Context()); err != nil {
		httperr.Write(w, r, err)
		return
	}
	// The contact has to be one this caller may SEE. Human-alone was the whole
	// gate, so any seat could spend money looking up any contact — and on a
	// capture-private row, which 404s on read, the only thing standing in the
	// way was not knowing the id. An id is not a secret.
	//
	// Visibility is the floor. A lookup also needs the right to edit the
	// contact, because every run writes the provider's details onto it.
	// QueueRun asks for the contact write grant and EnsureWritableLive. There
	// is no separate spend grant.
	//
	// EnsureVisibleLive, so an invisible or archived contact answers not-found
	// exactly as reading it would. A different refusal here would confirm the
	// row exists to somebody who cannot read it.
	if err := h.requireVisibleContact(r.Context(), id); err != nil {
		httperr.Write(w, r, err)
		return
	}
	var body integrationsapi.CreateContactEnrichmentRunRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	run, err := h.runs.QueueRun(r.Context(), provider.QueueInput{
		ContactID: id.String(),
		Provider:  string(body.Provider),
		// What this ONE press buys. Absent means the connection's selection;
		// named, it is how a reader purchases a single priced detail without
		// changing what every future run spends.
		Categories: requestedCategories(body.Categories),
		// A user asking explicitly is not fenced by the duplicate or freshness
		// checks: they know something the timestamps do not. An agent's run is.
		Trigger: provider.TriggerManual,
	})
	if err != nil {
		writeRunError(w, r, err)
		return
	}
	// 202: the run is durable, and the provider has not been called yet.
	httperr.WriteJSON(w, http.StatusAccepted, providerwire.Run(run))
}

func (h integrationsHandlers) GetContactEnrichmentRun(w http.ResponseWriter, r *http.Request, id commonapi.Id, runID openapi_types.UUID) {
	if h.runs == nil {
		httperr.NotImplemented(w, r, "GetContactEnrichmentRun")
		return
	}
	run, err := h.runs.GetRun(r.Context(), id.String(), runID.String())
	if err != nil {
		writeRunError(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, providerwire.Run(run))
}

// requestedCategories converts the wire's optional list into the port's.
func requestedCategories(in *[]string) []provider.Category {
	if in == nil {
		return nil
	}
	out := make([]provider.Category, 0, len(*in))
	for _, c := range *in {
		out = append(out, provider.Category(c))
	}
	return out
}

// writeRunError maps the port's not-connected state onto a 404. It is a
// supported configuration rather than a fault: asking for an enrichment when
// no provider is connected is answered honestly, not with a 500.
func writeRunError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, provider.ErrNotConnected) {
		httperr.Write(w, r, apperrors.ErrNotFound)
		return
	}
	if errors.Is(err, integrations.ErrAgentNeedsDailyLimit) || errors.Is(err, integrations.ErrConnectionNotHealthyForAgent) {
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusConflict, Code: "provider_not_open_to_agent",
			Detail: strings.TrimPrefix(err.Error(), "integrations: "),
		})
		return
	}
	if errors.Is(err, integrations.ErrSubjectRestricted) {
		httperr.Write(w, r, &httperr.DetailedError{
			Status: http.StatusConflict, Code: "subject_restricted",
			Detail: strings.TrimPrefix(err.Error(), "integrations: "),
		})
		return
	}
	if errors.Is(err, integrations.ErrNothingFreeToBuy) {
		httperr.Write(w, r, httperr.Validation("categories", "name_what_to_buy",
			"nothing this connection buys is free; ask the user, then name the category to buy"))
		return
	}
	if errors.Is(err, integrations.ErrCategoryNotPermitted) {
		// The caller's mistake, not a provider condition: retrying it
		// unchanged buys nothing, so it is a 422 rather than a retryable
		// failure.
		//
		// The store's own sentence is passed through rather than replaced.
		// This sentinel now covers three different mistakes and only one of
		// them is "the connection does not buy that": the others are a
		// fallback asked for without its trigger, and a category asked for
		// without the one it needs an answer from. A reader told the
		// connection does not buy a category it visibly does buy cannot act
		// on that, and the mobile case is exactly that shape.
		//
		// Safe to surface: every message behind this sentinel names category
		// keys off the descriptor, which the same caller already reads from
		// the catalog on the connection. No vendor prose, no identifier,
		// nothing internal.
		httperr.Write(w, r, httperr.Validation("categories", "not_permitted",
			strings.TrimPrefix(err.Error(), "integrations: ")))
		return
	}
	httperr.Write(w, r, err)
}

// newIntegrationsHandlers builds the surface. A nil registry or vault means
// the provider platform is not wired on this role, which is a supported
// configuration rather than a broken one: every operation answers 501 and no
// code path exists that could reach a provider (PI-AC-9). A nil run service
// leaves only the run endpoints on 501 — the connection lifecycle still
// serves. Construction with live dependencies must succeed: a store that
// cannot be built with the vault and registry in hand is a wiring bug, and a
// boot that panics is more honest than a production surface quietly serving
// 501s.
func newIntegrationsHandlers(pool *pgxpool.Pool, vault keyvault.Vault, reg *integrations.Registry, runs provider.RunService) integrationsHandlers {
	if reg == nil || vault == nil {
		return integrationsHandlers{}
	}
	store, err := integrations.NewStore(InstallationDB(pool), vault, reg, time.Now)
	if err != nil {
		panic("compose: integrations store construction failed with live dependencies: " + err.Error())
	}
	return integrationsHandlers{store: store, runs: runs, pool: pool}
}

// requireVisibleContact refuses a paid lookup on a contact the caller cannot
// open, answering not-found so existence stays hidden.
func (h integrationsHandlers) requireVisibleContact(ctx context.Context, id commonapi.Id) error {
	// No pool is no transaction to ask through, so the check cannot be
	// performed — and an authority check that cannot run refuses. The gate in
	// backend/gates/enrichmentpool_test.go keeps a wiring from reaching here.
	if h.pool == nil {
		return apperrors.ErrPermissionDenied
	}
	return database.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
		return auth.EnsureVisibleLive(ctx, tx, "contact", ids.UUID(id))
	})
}
