import { skipToken, useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { createContext, useContext, useEffect, useState } from "react";
import { api } from "../../../api/client";
import type { components } from "../../../api/schema";
import { AiRuntimeChip } from "../../../design-system/airuntimechip";
import type { MarginceCoreState } from "../../../design-system/margince-core";
import {
  OnboardingStage,
  type StageProgress,
  useStageTitleRescue,
} from "../../../design-system/onboarding-stage";
import { type Translator, useLocale, useT } from "../../../i18n";
import { useCan } from "../../../lib/capability";
import {
  modelUnbound,
  useInstallationSetup,
} from "../../../lib/installation-setup-query";
import { labelFor } from "../../../lib/labelfor";
import { throwProblem, unwrap } from "../../../lib/problem";
import { OnboardingAccount } from "../onboarding-account";
import type { ConversationState } from "./conversation-types";
import { isDetour, railStops, stopState } from "./rail";

// The one room every conversation act is played in: the band, the Core, the
// board, the rail. Acts supply only what differs — the question, the scene that
// answers it, and the way onward.
//
// Not a chat rail beside an artifact pane: a reader crossing from the gate into
// the journey would change rooms halfway through one setup.

type AiRunSummary = components["schemas"]["AiRunSummary"];
type AiProfile = components["schemas"]["AiProfile"];
type CompanySiteRead = components["schemas"]["CompanySiteRead"];

const tierKeys = {
  local_small: "ob.ai.tier.localSmall",
  cheap_cloud: "ob.ai.tier.cheapCloud",
  premium: "ob.ai.tier.premium",
  frontier: "ob.ai.tier.frontier",
  local_large: "ob.ai.tier.localLarge",
} as const;

export function configuredModelLabel(
  profile: AiProfile | undefined,
  t: Translator,
) {
  const configured = profile?.configured_models
    ?.map(
      (binding) =>
        `${binding.provider}/${binding.model} · ${t(labelFor(tierKeys, binding.tier))}`,
    )
    .filter((binding, index, all) => binding && all.indexOf(binding) === index);
  if (configured?.length) return configured.join(" + ");
  if (profile?.providers?.length) return profile.providers.join(" + ");
  return "";
}

// The detailed AI profile, and the label every onboarding surface names the
// configured model with. Empty when nothing is configured or readable, and
// every surface then leaves the model row out. The gate, the read theatre and
// the workbench share one hook, so they name the same model. They also share
// one ["ai-profile"] cache entry, so three names cost one request.
export function useConfiguredModel(shown = true): string {
  const t = useT();
  // GET /ai/profile is gated on automation:update server-side, so a rep's
  // journey skips the read and names no model rather than drawing a 403.
  const canReadProfile = useCan("automation", "update");
  const profile = useQuery({
    queryKey: ["ai-profile"],
    enabled: shown && canReadProfile,
    queryFn: async (): Promise<AiProfile> => {
      return unwrap(await api.GET("/ai/profile"));
    },
    staleTime: Number.POSITIVE_INFINITY,
  });
  // A disabled query still exposes cached data, so the permission decides.
  return canReadProfile ? configuredModelLabel(profile.data, t) : "";
}

// The read the restore found at mount. A read started later is shown by its
// own act, which already holds it.
const RestoredRead = createContext<string | null>(null);
export const RestoredReadScope = RestoredRead.Provider;

/**
 * What this cold start has spent, for every screen that is not the one holding
 * the number.
 *
 * THE READ IS WHERE A COLD START SPENDS. The crawl, the extract and each
 * clarify are charged to the site read; nothing before it or after it calls a
 * model. So the read's own summary is the setup's bill rather than a fragment
 * of it, and a screen later in the flow showing nothing was not being careful,
 * it was dropping the figure on the floor.
 *
 * A FALLBACK, never an override: an act holding the live summary passes it and
 * wins, because during a running read that copy is fresher than any poll of
 * this one. Both go through the same `["onboarding-conv-read", readId]` entry,
 * so naming it on five screens still costs one request.
 */
function useSetupRuntime(shown: boolean): AiRunSummary | undefined {
  const restored = useContext(RestoredRead);
  const readId = shown ? restored : null;
  const read = useQuery({
    queryKey: ["onboarding-conv-read", readId],
    queryFn:
      readId !== null
        ? async (): Promise<CompanySiteRead | null> => {
            const { data, error, response } = await api.GET(
              "/company/site-reads/{readId}",
              { params: { path: { readId } } },
            );
            if (error) {
              // absent-404: a read the server no longer serves costs the band
              // its figure, not the screen; the chip says it has nothing.
              if (response.status === 404) {
                return null;
              }
              throwProblem(error);
            }
            return data;
          }
        : skipToken,
  });
  return read.data?.ai_runtime;
}

type ShownStore = Readonly<{ seen: () => boolean; markSeen: () => void }>;

function shownStore(): ShownStore {
  let shown = false;
  return {
    seen: () => shown,
    markSeen: () => {
      shown = true;
    },
  };
}

/**
 * Whether the stage appearing right now is the FIRST one of this setup.
 *
 * Each act mounts its own shell, so the entrance animation replayed on every act
 * change: the rail, the brand line, the orb and the runtime chip — the parts that
 * are meant to be the stable frame — faded and rose again each time the reader
 * moved forward. The shell cannot remember this itself, because it is exactly
 * what unmounts; the scope sits above the act switch, which does not.
 * What is shared is a store, not a boolean, because the answer flips when a
 * shell appears. The company act opens on the full-screen gate, so a flag set
 * at the scope's own mount would flip before the first workbench rendered.
 */
// Outside a scope no earlier stage is known, so every shell is the first. A
// module-wide default store would carry one mount's history into the next.
const WorkbenchShown = createContext<ShownStore | null>(null);

export function WorkbenchEntranceScope({
  children,
}: Readonly<{ children: ReactNode }>) {
  const [shown] = useState(shownStore);
  return (
    <WorkbenchShown.Provider value={shown}>{children}</WorkbenchShown.Provider>
  );
}

// Frozen per mount in state, not recomputed per render: the shell re-renders on
// every poll, and an entrance that evaluated again would drop its own class
// mid-animation.
function useFirstWorkbench(): boolean {
  const shown = useContext(WorkbenchShown);
  const [first] = useState(() => shown === null || !shown.seen());
  useEffect(() => {
    shown?.markSeen();
  }, [shown]);
  return first;
}

export function ConversationWorkbench({
  core,
  coreHidden = false,
  progress,
  status,
  runtime,
  railState,
  eyebrow,
  title,
  sub,
  where,
  hint,
  actions,
  children,
}: Readonly<{
  core: MarginceCoreState;
  /** The board draws its own Core on this screen, so the room stands its own
   * down rather than showing the reader two of the same object. */
  coreHidden?: boolean;
  progress?: number;
  status: string;
  runtime?: AiRunSummary;
  railState: ConversationState;
  eyebrow?: string;
  /** The question this screen is asking, as the board's own headline. */
  title: string;
  sub?: string;
  /**
   * Which part of the current stop this screen is, beside the stop's name.
   *
   * A stop can take several screens — Confirm holds the fact deck AND the
   * entity question — and the dashes cannot say that: they count stops.
   */
  where?: string;
  hint?: string;
  actions?: ReactNode;
  /** The board: what the reader is here to answer. */
  children: ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  // A member's journey reads no site and runs no research, so its band names
  // neither: the status and the chip would describe the administrator's setup.
  // Nor does a journey whose model step was skipped: "Ready to research" and a
  // chip waiting for the first model call promise research that cannot run.
  const setup = useInstallationSetup(!railState.memberPath);
  const showsRuntime = !railState.memberPath && !modelUnbound(setup.data);
  const configured = useConfiguredModel(showsRuntime);
  const setupRuntime = useSetupRuntime(showsRuntime);
  const first = useFirstWorkbench();
  useStageTitleRescue(railState.phase, !first);
  // Built here rather than per act, so four acts cannot drift into four
  // different ideas of where the journey is.
  const stops = railStops(railState.memberPath, railState.voiceStep);
  const steps = stops.map((stop) => ({
    label: t(stop.labelKey),
    state: stopState(stop.key, railState),
  }));
  // Which dash is lit, and which stop the band names. The read runs before any
  // stop is current, and the band has nothing to say then rather than an
  // invented first one.
  const current = steps.findIndex((step) => step.state === "now");
  const stageProgress: StageProgress | undefined =
    current < 0
      ? undefined
      : { steps: steps.map((step) => step.label), at: current };
  // A detour is not a stop: it is somewhere the flow went from one, so it takes
  // the sub-label beside the stop's name rather than a dash of its own. The
  // screen's own `where` wins, because it knows which detour this is.
  const bandWhere =
    where ?? (isDetour(railState) ? t("ob.conv.scene.detour") : undefined);
  return (
    // ob-workbench-panel stays although the workbench does not: entries.tsx
    // resolves the composer through it, so it is a behavioural contract rather
    // than a styling hook.
    //
    // ob-panel carries nothing but the entrance, so it is worn once: the room
    // assembles when it first appears, and thereafter the frame is simply there
    // while the acts change inside it.
    <section className={`ob-workbench-panel${first ? " ob-panel" : ""}`}>
      <OnboardingStage
        flow={t("ob.stage.flow")}
        // Nothing reaches an act until first run has bound a model, so the room
        // is lit for all of them. Deriving it per act would be a second trigger
        // for the one thing the indigo means.
        lit
        coreState={core}
        coreProgress={progress}
        coreHidden={coreHidden}
        coreScale="work"
        anchor="start"
        coreStateLabel={showsRuntime ? status : undefined}
        aside={
          // The band's right slot, and the reason this screen can be trusted
          // about what it costs.
          showsRuntime && (
            <AiRuntimeChip
              runtime={runtime ?? setupRuntime}
              configured={configured}
              locale={locale}
              labels={{
                configured: t("ob.ai.configured"),
                used: t("ob.ai.modelsUsed"),
                route: t("ob.ai.route"),
                calls: t("ob.ai.calls"),
                tokens: t("ob.ai.tokens"),
                latency: t("ob.ai.latency"),
                estimatedCost: t("ob.ai.estimatedCost"),
                partial: t("ob.ai.partialEstimate"),
                awaiting: t("ob.ai.awaitingModel"),
                unavailable: t("ob.ai.notAvailableYet"),
                chip: t("ob.ai.runtimeChip"),
                answering: t("ob.ai.answeringNow"),
                scope: t("ob.ai.runScope"),
              }}
            />
          )
        }
        account={<OnboardingAccount />}
        progress={stageProgress}
        where={bandWhere}
        eyebrow={eyebrow}
        title={title}
        sub={sub}
        hint={hint}
        actions={actions}
      >
        {children}
      </OnboardingStage>
    </section>
  );
}
