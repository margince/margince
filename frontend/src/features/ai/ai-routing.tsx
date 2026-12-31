import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button, EmptyState } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { QueryGate, QueryStates } from "../../design-system/querystates";
import { stable } from "../../format/collate";
import { formatNumber } from "../../format/format";
import { lockFor } from "../../format/settinglocks";
import { type Translator, useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useAiModelCatalogue, withBorrowedRows } from "../../lib/ai-models";
import { useProviderKeys } from "../../lib/ai-provider-key-hooks";
import { providerName } from "../../lib/ai-provider-names";
import {
  type RoutingRead,
  refreshAfterBindingSaved,
  useRouting,
} from "../../lib/ai-routing-query";
import { TIER_ORDER, tierLabel, tierRank } from "../../lib/ai-tier-label";
import { useCan, useCanWrite } from "../../lib/capability";
import { valueFor } from "../../lib/labelfor";
import { problemMessageOf, throwProblem } from "../../lib/problem";
import { useMe } from "../../lib/session";
import { SETUP_PROVIDERS } from "../../lib/setup-providers";
import { useAiStatus } from "./ai-admin";
import { BindingEditor } from "./ai-binding-editor";
import { useAiHealth } from "./ai-health";
import { unkeyedProviders } from "./ai-key-rows";
import { reachableProviders } from "./ai-provider-reach";
import { DECISION_PROVIDERS } from "./ai-routing-fields";
import { type AddableLane, type Lane, TiersTable } from "./ai-routing-lane";
import { SheetFooter } from "./ai-routing-sheet";
import {
  type DecisionTier,
  decisionField,
  type SliceValue,
  sliceOf,
} from "./ai-routing-slice";
import { useAnswersFromStandIn } from "./ai-settings";
import { PanelTitle } from "./ai-terms";
import "./ai-settings.css";

// Which provider and model each tier uses. The bindings need `ai_routing`; the
// health column needs `ai_diagnostics`, and that grant alone shows the lanes unbound.
//
// Edit saves one binding. The tiers come from the task contract, so a row
// re-points a lane and never adds one; only the decision model may be absent.

type Routing = components["schemas"]["AiRouting"];

export function AiRoutingCard() {
  const t = useT();
  // The read grant gates the QUERY, not only the rows: asking without it draws
  // a 403 error box, which reads as a broken installation.
  const canSee = useCan("ai_routing", "read");
  const canWrite = useCanWrite("ai_routing", "update");
  const canReadBudget = useCan("ai_budget", "read");
  const canManage = canWrite && canReadBudget;
  const query = useRouting(canSee);

  if (!canSee) {
    return <HealthOnly />;
  }

  return (
    <QueryGate query={query} pendingLabel={t("aiRouting.title")}>
      {(read) => <ModelTiers read={read} canManage={canManage} />}
    </QueryGate>
  );
}

// A tier off the ladder still renders, last: it must appear rather than vanish
// from the only screen that binds it.
function orderedTiers(tiers: Routing["tiers"] | undefined): string[] {
  return Object.keys(tiers ?? {}).sort(
    (a, b) => tierRank(a) - tierRank(b) || stable(a, b),
  );
}

// A bound provider with no key fails every lane on it closed; said once here, not per row.
function UnkeyedNote({
  lanes,
  unkeyed,
}: Readonly<{ lanes: readonly Lane[]; unkeyed: ReadonlySet<string> | null }>) {
  const t = useT();
  const stranded = lanes.filter(
    (lane) => lane.binding && unkeyed?.has(lane.binding.provider),
  );
  const standIn = useAnswersFromStandIn();
  if (stranded.length === 0) return null;
  const providers = [
    ...new Set(stranded.flatMap((lane) => lane.binding?.provider ?? [])),
  ];
  const names = {
    providers: providers.map((p) => providerName(p, t)).join(", "),
    lanes: stranded.map((lane) => tierLabel(lane.name, t)).join(", "),
  };
  // On the offline stand-in these tiers answer with canned text, so "cannot
  // answer" would contradict the green dots beside them.
  return standIn ? (
    <Callout tone="info" kind="standing" title={t("aiRouting.standIn.title")}>
      {t("aiRouting.standIn.body", names)}
    </Callout>
  ) : (
    <Callout
      tone="warning"
      kind="standing"
      title={t("aiRouting.unkeyed.title")}
    >
      {t("aiRouting.unkeyed.body", names)}
    </Callout>
  );
}

// An open editor: the document it opened on, and where its fields start.
type Editing = { opened: RoutingRead; initial: SliceValue; label: string };

// A reader who may see how the lanes are doing and not how they are bound gets
// the health rows alone, so the page that opens for them still answers the
// question it opens for. With neither grant the card keeps its place and says
// so: an absent card would read as lanes that are fine.
function HealthOnly() {
  const t = useT();
  const { locale } = useLocale();
  const canDiagnose = useCan("ai_diagnostics", "read");
  const health = useAiHealth(canDiagnose);
  const me = useMe();
  return (
    <Panel title={<PanelTitle term="tier">{t("aiRouting.title")}</PanelTitle>}>
      {canDiagnose && health.isSuccess && health.data.rungs.length > 0 ? (
        <TiersTable
          lanes={[]}
          health={health.data}
          features={undefined}
          catalogue={undefined}
          canManage={false}
        />
      ) : canDiagnose ? (
        <PanelBody>
          <QueryStates query={health} pendingLabel={t("aiRouting.title")}>
            <EmptyState>
              {t("aiHealth.noCalls", {
                hours: formatNumber(health.data?.window_hours ?? 0, locale),
              })}
            </EmptyState>
          </QueryStates>
        </PanelBody>
      ) : (
        <PanelBody>
          <QueryGate query={me} pendingLabel={t("aiRouting.title")}>
            {() => <EmptyState>{t("aiRouting.withheld")}</EmptyState>}
          </QueryGate>
        </PanelBody>
      )}
    </Panel>
  );
}

function ModelTiers({
  read,
  canManage,
}: Readonly<{
  read: RoutingRead;
  canManage: boolean;
}>) {
  const t = useT();
  const { routing } = read;
  // One read for every row. The hook answers an empty list rather than
  // throwing when the sheet's own grant is withheld.
  const catalogue = useAiModelCatalogue();
  // Which vendors hold a credential, joined into the rows and the editor. Same
  // grant as this card, so no second denial to answer.
  const keys = useProviderKeys(true);
  const sheet = withBorrowedRows(catalogue.data, keys.data?.providers);
  const canDiagnose = useCan("ai_diagnostics", "read");
  const canBudget = useCan("ai_budget", "read");
  const health = useAiHealth(canDiagnose).data;
  const features = useAiStatus(canDiagnose && canBudget).data?.features;
  const [editing, setEditing] = useState<Editing | null>(null);
  const unkeyed = unkeyedProviders(keys.data?.providers);
  const open = (initial: SliceValue, lane: string) =>
    setEditing({ opened: read, initial, label: tierLabel(lane, t) });

  // Defensive on a field the contract marks required: a client that dies on an
  // unexpected shape takes the whole settings page with it.
  const tiers = orderedTiers(routing.tiers);
  if (tiers.length === 0) {
    return (
      <Panel
        title={<PanelTitle term="tier">{t("aiRouting.title")}</PanelTitle>}
      >
        <PanelBody>
          <FirstBinding
            read={read}
            providers={keys.data?.providers}
            canManage={canManage}
          />
        </PanelBody>
      </Panel>
    );
  }

  // One row per bound lane. The embedder binds SEPARATELY on purpose: retrieval
  // has to survive a chat-budget exhaustion, and its model is a different one
  // even on the same vendor.
  const editDecisions = (tier: DecisionTier) =>
    open(
      {
        kind: "decisions",
        tier,
        binding: routing[decisionField(tier)] ?? {
          provider: firstDecisionProvider(keys.data?.providers),
          model: "",
        },
      },
      decisionField(tier),
    );
  const lanes: Lane[] = [
    ...tiers.map((tier) => ({
      name: tier,
      lane: "chat" as const,
      binding: routing.tiers[tier],
      onEdit: () => open(sliceOf(routing, { kind: "tier", tier }), tier),
    })),
    {
      name: "embeddings",
      lane: "embeddings" as const,
      binding: routing.embeddings,
      testId: "ai-routing-embeddings",
      onEdit: () =>
        open(sliceOf(routing, { kind: "embeddings" }), "embeddings"),
    },
    ...DECISION_LANES.flatMap(({ tier, testId }) => {
      const binding = routing[decisionField(tier)];
      return binding
        ? [
            {
              name: decisionField(tier),
              lane: "decisions" as const,
              binding,
              testId,
              onEdit: () => editDecisions(tier),
            },
          ]
        : [];
    }),
  ];
  // The decision lanes the document leaves out, each offered to add.
  const addable: AddableLane[] = DECISION_LANES.filter(
    ({ tier }) => !routing[decisionField(tier)],
  ).map(({ tier, testId }) => ({
    name: decisionField(tier),
    lane: "decisions" as const,
    testId,
    onAdd: () => editDecisions(tier),
  }));

  return (
    <Panel
      title={<PanelTitle term="tier">{t("aiRouting.title")}</PanelTitle>}
      footer={
        <SheetFooter
          catalogue={catalogue.data}
          profile={profileName(routing.profile, t)}
        />
      }
    >
      <PanelBody className="form-stack">
        <PanelIntro>{t("aiRouting.intro")}</PanelIntro>
        {!canManage && addable.length > 0 && <p>{t("aiRouting.adminOnly")}</p>}
        <UnkeyedNote lanes={lanes} unkeyed={unkeyed} />
      </PanelBody>
      <TiersTable
        lanes={lanes}
        health={health}
        features={features}
        catalogue={sheet}
        canManage={canManage}
        addable={addable}
      />
      {editing && (
        <BindingEditor
          opened={editing.opened}
          initial={editing.initial}
          label={editing.label}
          keys={keys.data?.providers}
          catalogue={sheet}
          canManage={canManage}
          onClose={() => setEditing(null)}
        />
      )}
    </Panel>
  );
}

// An installation that binds nothing needs a FIRST binding, and it has to be
// reachable from HERE: `seeds.ai_routing` is consumed once, at company
// creation, so an installation that already exists can never take one.
//
// The one whole-document write on this card. A per-lane save cannot produce a
// valid document from nothing — the server requires every tier's sibling
// embeddings binding and a profile — so the preset writes them all at once, and
// every lane is then edited like any other.
function FirstBinding({
  read,
  providers,
  canManage,
}: Readonly<{
  read: RoutingRead;
  providers: readonly { provider: string; configured: boolean }[] | undefined;
  canManage: boolean;
}>) {
  const t = useT();
  const queryClient = useQueryClient();
  const bind = useMutation({
    mutationFn: async (vars: {
      id: keyof typeof SETUP_PROVIDERS;
      stored: string;
      version: string;
    }) => {
      const { data, error, response } = await api.PUT("/ai/routing", {
        body: firstBinding(vars.id, vars.stored),
        headers: { "If-Match": vars.version },
      });
      if (error) {
        throwProblem(error);
      }
      if (!data) throw new Error("AI routing unavailable");
      return { routing: data, version: response.headers.get("ETag") ?? "" };
    },
    onSuccess: async (saved) => {
      await refreshAfterBindingSaved(queryClient, saved);
    },
  });
  const lock = lockFor(read.routing.locks, "ai.routing", t);
  const startable = startableProviders(providers);
  if (startable.length === 0) {
    // No key, so nothing to bind TO; adding one is the part a reader of THIS
    // screen can act on.
    return (
      <EmptyState title={t("aiRouting.unboundTitle")}>
        {t("aiRouting.unboundUnkeyed")}
      </EmptyState>
    );
  }
  if (!canManage) {
    return (
      <EmptyState title={t("aiRouting.unboundTitle")}>
        {t("aiRouting.adminOnly")}
      </EmptyState>
    );
  }
  return (
    <>
      <EmptyState
        title={t("aiRouting.unboundTitle")}
        action={startable.map(({ id, label }) => (
          <Button
            key={id}
            pending={bind.isPending && bind.variables?.id === id}
            disabled={bind.isPending}
            reason={lock.disabled ? lock.reason : undefined}
            onClick={() =>
              bind.mutate({
                id,
                stored: read.routing.profile,
                version: read.version,
              })
            }
          >
            {t("aiRouting.unboundStart", { provider: label })}
          </Button>
        ))}
      >
        {t("aiRouting.unboundKeyed")}
      </EmptyState>
      {bind.isError && (
        <Callout tone="danger" kind="outcome" title={t("aiRouting.saveFailed")}>
          {problemMessageOf(bind.error, t)}
        </Callout>
      )}
    </>
  );
}

// The providers this installation could bind RIGHT NOW: keyed, and named by a
// preset so the binding opens on real model ids rather than blank fields.
//
// Deliberately the onboarding list rather than every keyed vendor: those two
// serve chat AND embeddings from one key, and a routing document REQUIRES an
// embeddings binding.
function startableProviders(
  providers: readonly { provider: string; configured: boolean }[] | undefined,
): readonly { id: keyof typeof SETUP_PROVIDERS; label: string }[] {
  const keyed = new Set(
    (providers ?? []).filter((p) => p.configured).map((p) => p.provider),
  );
  return (
    Object.keys(SETUP_PROVIDERS) as (keyof typeof SETUP_PROVIDERS)[]
  ).flatMap((id) => {
    const preset = SETUP_PROVIDERS[id];
    return keyed.has(preset.provider) ? [{ id, label: preset.label }] : [];
  });
}

// A complete, valid document on one provider's presets: every tier the contract
// declares, plus the embeddings binding without which the document is refused.
//
// The stored profile is kept when it is one: an operator who declared eu_hosted
// before binding anything must not be moved off it by a first click. A fresh
// installation stores an empty profile, which is no member of the enum, and
// then the preset's own profile is written instead.
export function firstBinding(
  id: keyof typeof SETUP_PROVIDERS,
  stored: string,
): Routing {
  const p = SETUP_PROVIDERS[id];
  const host = p.baseUrl ? { base_url: p.baseUrl } : {};
  const lane = {
    provider: p.provider,
    model: p.chatModel,
    ...host,
    ...(p.location ? { location: p.location } : {}),
  };
  return {
    profile: isProfile(stored) ? stored : p.profile,
    tiers: Object.fromEntries(TIER_ORDER.map((t) => [t, { ...lane }])),
    embeddings: {
      provider: p.provider,
      model: p.embedModel,
      ...host,
      ...(p.embedLocation ? { location: p.embedLocation } : {}),
    },
  };
}

// A declared mirror of the server's profiles, held both ways by
// backend/gates/frontendproviders_test.go, which reads this `[…] as const` form.
const PROFILES = ["eu_hosted", "sovereign", "cloud_frontier"] as const;

function isProfile(value: string): value is Routing["profile"] {
  return PROFILES.some((p) => p === value);
}

const PROFILE_LABEL: Record<(typeof PROFILES)[number], MessageKey> = {
  eu_hosted: "aiRouting.profile.eu_hosted",
  sovereign: "aiRouting.profile.sovereign",
  cloud_frontier: "aiRouting.profile.cloud_frontier",
};

// A profile newer than this bundle prints its id rather than nothing.
function profileName(profile: string, t: Translator): string {
  if (profile === "") return t("aiRouting.profile.unset");
  const label = isProfile(profile)
    ? valueFor(PROFILE_LABEL, profile, undefined)
    : undefined;
  return label ? t(label) : profile;
}

// The decision lanes in the order the card lists them.
const DECISION_LANES: readonly { tier: DecisionTier; testId: string }[] = [
  { tier: "default", testId: "ai-routing-decisions" },
  { tier: "premium", testId: "ai-routing-premium-decisions" },
];

// Where a new decision binding starts: the first decision adapter this
// installation can reach, so the editor does not open on one it would refuse.
function firstDecisionProvider(
  keys: Parameters<typeof reachableProviders>[1],
): string {
  return (
    reachableProviders(DECISION_PROVIDERS, keys, undefined)[0] ??
    DECISION_PROVIDERS[0]
  );
}
