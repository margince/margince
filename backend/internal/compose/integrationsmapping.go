// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Mapping between the integrations module's own types and the generated
// contract shapes. Named toProviderConnection rather than
// toContractConnection because capture already owns that name for its own
// channel connections — two different things called "a connection".

import (
	"maps"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	integrationsapi "github.com/margince/margince/backend/internal/contracts/integrations"
	"github.com/margince/margince/backend/internal/modules/integrations"
)

func toProviderConnection(c integrations.Connection) integrationsapi.ProviderConnection {
	cats := commonapi.ProviderCategorySelection{}
	for _, name := range c.Categories {
		cats[name] = true
	}

	cfg := commonapi.ProviderConfiguration{
		Mode:                      commonapi.ProviderConnectionMode(c.Mode),
		Preset:                    c.Preset,
		AutomaticIndividualCreate: c.AutomaticCreate,
		AutomaticImport:           c.AutomaticImport,
		Categories:                cats,
		RefreshAfterDays:          c.RefreshAfterDays,
		DailyRunLimit:             c.DailyRunLimit,
	}

	// Budgets and credits are two readings of the same pools: what the
	// customer told us to spend, and what the provider says is left.
	if len(c.Budgets) > 0 {
		budgets := map[string]commonapi.ProviderPoolBudget{}
		for _, b := range c.Budgets {
			budgets[b.Pool] = commonapi.ProviderPoolBudget{
				MonthlyCeiling:    b.MonthlyCeiling,
				PauseBelowBalance: b.PauseBelowBalance,
			}
		}
		cfg.Budgets = &budgets
	}

	credits := integrationsapi.ProviderCredits{Pools: map[string]*int{}}
	for _, b := range c.Budgets {
		credits.Pools[b.Pool] = b.LastKnownBalance
		if b.BalanceReadAt != nil && credits.ReadAt == nil {
			credits.ReadAt = b.BalanceReadAt
		}
	}

	out := integrationsapi.ProviderConnection{
		Provider:      commonapi.Provider(c.Provider),
		Status:        integrationsapi.ProviderConnectionStatus(c.Status),
		Configuration: cfg,
		Credits:       credits,
		// Ours, not theirs. The balance above is what the PROVIDER says is
		// left; this is what this installation consumed, and the card must
		// never let a reader take one for the other.
		Spend: toProviderSpend(c.Spend),
		// Absent rather than zeroed for a provider nobody has connected: a
		// backlog of 0 would read as "everybody is looked up" where the truth
		// is that nothing can look anybody up yet.
		LookupBacklog: toProviderBacklog(c.Backlog),
		// The ONLY credential fact that ever leaves: whether one is set.
		CredentialPresent: c.CredentialPresent,
		Catalog:           catalogWire(c.Catalog),
		ConnectedAt:       c.ConnectedAt,
		LastVerifiedAt:    c.LastVerifiedAt,
		LastUsedAt:        c.LastUsedAt,
		CreatedAt:         c.CreatedAt,
		UpdatedAt:         c.UpdatedAt,
	}
	if c.SafeStatusCode != "" {
		code := c.SafeStatusCode
		out.SafeStatusCode = &code
	}
	if c.Version != 0 {
		v := commonapi.RowVersion(c.Version)
		out.Version = &v
	}
	return out
}

// toProviderSpend renders the consumption series. Always a value, never
// absent: a card with no history yet shows an empty series and says so, where
// an omitted field would read as "we do not track this".
func toProviderSpend(months []integrations.MonthlySpend) *integrationsapi.ProviderSpend {
	out := integrationsapi.ProviderSpend{Months: []integrationsapi.ProviderMonthlySpend{}}
	for _, m := range months {
		out.Months = append(out.Months, integrationsapi.ProviderMonthlySpend{
			Month:          openapi_types.Date{Time: m.Month},
			Pool:           m.Pool,
			ChargedCredits: m.Charged,
			HeldCredits:    m.Held,
			Runs:           m.Runs,
		})
	}
	return &out
}

// fromProviderConfig maps a connect body's optional configuration. Absent
// resolves to the descriptor's defaults inside the store, so nil stays nil.
func fromProviderConfig(in *commonapi.ProviderConfiguration) *integrations.ConfigInput {
	if in == nil {
		return nil
	}
	out := &integrations.ConfigInput{
		Mode:             string(in.Mode),
		Preset:           in.Preset,
		Categories:       selectedCategories(in.Categories),
		AutomaticCreate:  &in.AutomaticIndividualCreate,
		AutomaticImport:  &in.AutomaticImport,
		RefreshAfterDays: in.RefreshAfterDays,
		DailyRunLimit:    in.DailyRunLimit,
		Budgets:          fromProviderBudgets(in.Budgets),
	}
	return out
}

// fromProviderConfigPatch maps a sparse PATCH body. Every field is optional
// here: an absent one means "leave it alone", which is what makes the patch
// sparse rather than a full replacement.
func fromProviderConfigPatch(in integrationsapi.ProviderConfigurationPatch) integrations.ConfigPatch {
	out := integrations.ConfigPatch{
		AutomaticCreate:  in.AutomaticIndividualCreate,
		AutomaticImport:  in.AutomaticImport,
		RefreshAfterDays: in.RefreshAfterDays,
		DailyRunLimit:    in.DailyRunLimit,
	}
	if in.Mode != nil {
		m := string(*in.Mode)
		out.Mode = &m
	}
	if in.Preset != nil {
		out.Preset = in.Preset
	}
	if in.Categories != nil {
		cats := selectedCategories(*in.Categories)
		out.Categories = &cats
	}
	if in.Budgets != nil {
		b := fromProviderBudgets(in.Budgets)
		out.Budgets = &b
	}
	return out
}

// selectedCategories keeps only the categories set to true. The contract
// carries a map of booleans, so an explicit false is a deselection rather
// than a selection — dropping it here is what makes "at least one selected"
// mean what it says.
func selectedCategories(sel commonapi.ProviderCategorySelection) []string {
	out := make([]string, 0, len(sel))
	for name, on := range sel {
		if on {
			out = append(out, name)
		}
	}
	return out
}

func fromProviderBudgets(in *map[string]commonapi.ProviderPoolBudget) []integrations.PoolBudget {
	if in == nil {
		return nil
	}
	out := make([]integrations.PoolBudget, 0, len(*in))
	for pool, b := range *in {
		out = append(out, integrations.PoolBudget{
			Pool:              pool,
			MonthlyCeiling:    b.MonthlyCeiling,
			PauseBelowBalance: b.PauseBelowBalance,
		})
	}
	return out
}

// derefString reads an optional contract string. The generated ApiKey is a
// pointer because the schema marks it writeOnly; absent is empty, which the
// store then refuses by name.
func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// catalogWire renders the category price list. Present on every connection,
// including a disconnected one: an admin deciding whether to connect at all is
// exactly who needs to know what it would cost.
func catalogWire(catalog []integrations.CategoryCost) *[]integrationsapi.ProviderCategoryCost {
	out := make([]integrationsapi.ProviderCategoryCost, 0, len(catalog))
	for _, entry := range catalog {
		cost := map[string]int{}
		maps.Copy(cost, entry.Cost)
		wire := integrationsapi.ProviderCategoryCost{
			Category: entry.Category,
			Free:     entry.Free,
			Cost:     cost,
		}
		if entry.Requires != "" {
			wire.Requires = &entry.Requires
		}
		if entry.Follows != "" {
			wire.Follows = &entry.Follows
		}
		out = append(out, wire)
	}
	return &out
}

// toProviderBacklog maps how much of the installation is still waiting.
func toProviderBacklog(b *integrations.BacklogCount) *integrationsapi.ProviderLookupBacklog {
	if b == nil {
		return nil
	}
	return &integrationsapi.ProviderLookupBacklog{Remaining: b.Remaining, Paused: b.Paused}
}
