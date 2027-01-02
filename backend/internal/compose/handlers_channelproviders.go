// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The transport directory (GET /v1/channel-providers): which messaging
// transports this installation registered, and what to call them.
//
// It is the resolver for `ProviderRef` (ADR-0107/A158). A provider vocabulary is
// a DEPLOYMENT fact — what this binary composed, including any unit present
// under extensions/ — so the contract cannot enumerate it without asserting that
// the legal set is identical everywhere, which is false. The contract states the
// invariant and this operation resolves it, moving the typing from build time to
// a runtime capability document.
//
// It lives in compose for the same reason the extension inventory does, and one
// more besides: the composed set is the composition root's fact, and
// `channel_provider` carries no workspace_id, so a module could not read it
// without an unscoped pool it is not allowed to open.

import (
	"context"
	"net/http"
	"sort"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/pkg/extension"
)

// channelProvidersHandlers serves the directory from the composition the server
// binds (bindExtensions). It copies none of the composition's values, so they
// cannot go stale.
type channelProvidersHandlers struct {
	// extensions is the composition whose units may capture on a transport.
	extensions *Extensions
}

// ListChannelProviders (GET /v1/channel-providers). Any authenticated seat.
//
// Deliberately NOT admin-only, which is where it parts company with its closest
// precedent (GET /v1/extensions). That one enumerates the installation's
// internal surface — routes, jobs, unit versions — which is operator
// information. This one answers "what do I call the transport this message
// arrived on", and EVERY member's timeline needs it: gating it on admin would
// leave every other seat rendering raw provider ids.
//
// The authorization argument has two halves, and both have to hold.
//
// The first is label PROVENANCE: every `label` here, on both arrays, is derived
// or compiled in and never operator-configured (see channelproviderfacts.go). An
// administrator-typed name would make this a disclosure decision instead of a
// display one.
//
// The second is the SET. `capture_sources` publishes which units this binary
// composed and which external system each one captures from, to every seat and
// to any read-scope passport. That is deliberately unprivileged, on the same
// ground LoadChannelProviderDirectory already records for a unit's provider id: a
// member whose row arrived through a unit needs to know what to call it, and what
// is gated is the ACT rather than the NAME. The one thing it widens is that a
// CAPTURE-ONLY unit — no channel, possibly nothing the caller may read — becomes
// visible; that is fingerprinting, not access, and the alternative is the raw
// `ext:` form on a member's own capture-activity window, which they can already
// reach without a grant. Anything privileged about a unit (its version, routes,
// jobs, RBAC objects) stays on the admin-only /v1/extensions.
//
// Authentication itself is the chassis's, applied to every /v1 route before a
// handler runs — hence no gate call in the body, unlike ListExtensions.
func (h channelProvidersHandlers) ListChannelProviders(w http.ResponseWriter, r *http.Request) {
	registered, sending := h.extensions.channelDirectory()
	httperr.WriteJSON(w, http.StatusOK, activitiesapi.ChannelProviderDirectory{
		Data:           publishedChannelProviders(registered, sending),
		CaptureSources: publishedCaptureSources(h.extensions.Units()),
	})
}

// publishedCaptureSources shapes the provenance ids a unit's records land under
// for the wire — the half of the directory a reader resolves a NON-transport
// provenance id against.
//
// It is served from the composed declaration set rather than from a table. A
// unit's ingress sources are a fact about what this binary composed. They are
// fixed for the life of the process, and no row records them.
//
// Sorted for publishedChannelProviders' reason — a directory that reorders
// between calls makes a diff of two deployments unreadable.
//
// Nil rather than an empty slice, which is what the field's optionality on the
// wire means; the test that pins it says why.
func publishedCaptureSources(exts []extension.Extension) *[]activitiesapi.CaptureSourceEntry {
	facts := captureSourceFactsFor(exts)
	if len(facts) == 0 {
		return nil
	}
	out := make([]activitiesapi.CaptureSourceEntry, 0, len(facts))
	for _, f := range facts {
		out = append(out, activitiesapi.CaptureSourceEntry{Source: f.source, Label: f.label})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Source < out[j].Source })
	return &out
}

// publishedChannelProviders shapes the composed set for the wire. Split from the
// handler so the shaping is testable without a request, and sorted so the page
// is stable — a directory that reorders between calls makes a diff of two
// deployments unreadable.
// Two sources, and the split is the point.
//
// WHAT A TRANSPORT IS comes from the registry row, carried through the boot
// snapshot: its label, and whose credential it spends. Those are facts about the
// registration and the same on every role.
//
// WHETHER A REPLY CAN LEAVE comes from the COMPOSED set, and never from the row.
// `supplies_transport` answers "can this installation send on it", which is a
// question about what this binary compiled in — a role that composed no sender
// must publish false however the registry is stamped, or a rep is offered a
// reply box that parks every message it takes. Carriage rides along for the same
// reason: what a transport can carry alongside a message is a property of the
// sender, not of the registration.
func publishedChannelProviders(registered []channelProviderFacts, sending map[string]connector.Carriage) []activitiesapi.ChannelProviderEntry {
	out := make([]activitiesapi.ChannelProviderEntry, 0, len(registered))
	for _, f := range registered {
		carriage, sends := sending[f.provider]
		suppliedBy := activitiesapi.ChannelProviderEntrySuppliedBy(f.transport)
		entry := activitiesapi.ChannelProviderEntry{
			Provider:          f.provider,
			Label:             f.label,
			SuppliedBy:        &suppliedBy,
			CredentialModel:   activitiesapi.ChannelProviderEntryCredentialModel(f.credentialModel),
			SuppliesTransport: sends,
		}
		// Field by field rather than a shared struct: the contract's entry
		// declares the object inline, so there is no named type to convert to.
		entry.Attachments.Carries = carriage.Carries
		entry.Attachments.MaxFiles = carriage.MaxFiles
		entry.Attachments.MaxBytesPerFile = carriage.MaxBytesPerFile
		// The EFFECTIVE aggregate, from the same helper the carriage gate
		// refuses on, so the number a composer warns with is the number a send
		// applies. Publishing the provider's own would tell a composer nothing
		// about the budget that actually stops the message.
		entry.Attachments.MaxTotalBytes = comms.AggregateCarriageBound(carriage)
		entry.Attachments.MaxBodyWithFiles = carriage.MaxBodyWithFiles
		out = append(out, entry)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Provider < out[j].Provider })
	return out
}

// channelProviderDirectory adapts the boot snapshot to the agent surface's
// seam. It reports the same entries the HTTP directory serves, by calling the
// same shaping function — two surfaces answering one question two ways is
// exactly the drift this arc has spent its budget removing.
//
// It drops `supplied_by`, which only narrows a person's picker: log_activity
// accepts every listed provider. It also drops `attachments`, and the reason WAS a
// budget: the core listing rode in every Surface-B prompt and sat a few hundred
// tokens under a ceiling measured across the whole catalog, so the carriage
// object plus the copy explaining it would have pushed the listing past it.
//
// THAT GROUND IS GONE (#2355). The listing is now bounded per declared agent,
// and neither shipped agent attaches a channel tool at all — the field costs
// them nothing, and the whole-catalog measurement has thousands of tokens of
// room besides.
//
// The field stays dropped anyway, and the honest reason is smaller than the
// budget was and firmer than "no agent is wired for it": THE CHANNEL SEND TOOL
// CARRIES NO FILES. `send_message` takes an activity, a body and a consent
// purpose, and there is no attachment argument on it or on any other verb this
// surface offers — so `max_files` and `max_bytes_per_file` would state a bound
// on something an agent cannot do.
//
// That is a stronger reason than the scheduled-agent menus, and it is stated
// this way on purpose: an author who attached a channel tool to a scheduled
// agent would satisfy the weaker reason and still be adding a field nothing can
// read. The question becomes answerable when the send verb learns to carry a
// file — see #1985, whose budget premise this supersedes.
//
// IT ALSO DROPS `capture_sources`, for the same reason and with the same shape
// of consequence: a passport reading REST resolves a unit's `ext:` provenance and
// the same passport's tool listing does not. Nothing is governed differently by
// it — both surfaces are the one read-scope operation, and an id nothing resolves
// falls back to itself — so what an agent loses is a display string, not an
// answer. It is named here rather than left implicit because an unnamed
// divergence is how the two surfaces come to disagree about something that
// matters.
type channelProviderDirectory struct{ composed *Extensions }

func (d channelProviderDirectory) ChannelProviders(context.Context) ([]agents.ChannelProviderEntry, error) {
	registered, sending := d.composed.channelDirectory()
	published := publishedChannelProviders(registered, sending)
	out := make([]agents.ChannelProviderEntry, 0, len(published))
	for _, e := range published {
		out = append(out, agents.ChannelProviderEntry{
			Provider:          e.Provider,
			Label:             e.Label,
			CredentialModel:   string(e.CredentialModel),
			SuppliesTransport: e.SuppliesTransport,
		})
	}
	return out, nil
}
