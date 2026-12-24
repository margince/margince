import { useCallback, useEffect, useLayoutEffect, useRef } from "react";
import type { components } from "../../../api/schema";
import { formatNumber } from "../../../format/format";
import type { Locale } from "../../../i18n";
import type { MessageKey } from "../../../i18n/en";
import { coldFieldLabelKey } from "../../../lib/coldfieldlabels";
import type { BuildStage } from "./conversation-machine";

type CompanySiteRead = components["schemas"]["CompanySiteRead"];
type VoiceCorpusSummary = components["schemas"]["VoiceCorpusSummary"];
type VoiceBuildStatus = components["schemas"]["VoiceBuild"]["status"];

// Narration is derived, never invented: every event below is a delta between
// two server snapshots, and every parameter it carries comes from the server
// payload. The queue paces delivery so a burst of findings reads like a
// conversation.
//
// Terminal copy has ONE owner: the reducer's READ_TERMINAL / BUILD_TERMINAL
// outcome entries. The diffs never narrate a terminal state themselves — on
// a fresh terminal they emit a "flush" event, which drains all queued
// progress narration immediately. Wiring contract for the shell: push the
// diff output into the queue first (the flush drains it), THEN dispatch the
// terminal machine event, so progress always lands before the outcome.

export type NarrationSayEvent = {
  kind: "say";
  /** Scoped to the run/operation, stable across repeated diffs. */
  id: string;
  i18nKey: MessageKey;
  /** Already RENDERED for the reader — see conversation-types' ThreadEntry.
   * A diff is where the server's raw counter is, so a diff is where the
   * decision to group it belongs. */
  params?: Record<string, string>;
  /** Params that are i18n keys themselves; the renderer translates them. */
  paramKeys?: Record<string, MessageKey>;
  findingIds?: string[];
};

export type NarrationFlushEvent = { kind: "flush"; id: string };

/** A build stage the machine must hear about but the thread does not word.
 * It rides the same queue so it never overtakes an earlier stage's line. */
export type NarrationStageEvent = {
  kind: "stage";
  id: string;
  stage: BuildStage;
};

export type NarrationEvent =
  | NarrationSayEvent
  | NarrationFlushEvent
  | NarrationStageEvent;

const VALUE_PREVIEW_LIMIT = 80;

// Truncates by Unicode code points so a surrogate pair is never split.
function previewValue(value: string): string {
  const points = Array.from(value);
  if (points.length <= VALUE_PREVIEW_LIMIT) return value;
  return `${points.slice(0, VALUE_PREVIEW_LIMIT - 1).join("")}…`;
}

// The four states a running read can freshly end in. `confirmed` and
// `abandoned` are post-outcome lifecycle states (the human already acted on
// a terminal read) — transitioning into them announces nothing new.
const freshReadTerminals = new Set<CompanySiteRead["status"]>([
  "ready",
  "partial",
  "failed",
  "deferred",
]);

function newFieldEvents(
  prev: CompanySiteRead | null,
  next: CompanySiteRead,
): NarrationEvent[] {
  const known = new Set((prev?.profile_fields ?? []).map((f) => f.field));
  return next.profile_fields
    .filter((field) => !known.has(field.field))
    .map((field): NarrationEvent => {
      const labelKey = coldFieldLabelKey(field.field);
      const params: Record<string, string> = {
        value: previewValue(field.value),
      };
      if (!labelKey) {
        params.field = field.field.replace(/_/g, " ");
      }
      return {
        kind: "say",
        id: `${next.id}:field:${field.field}`,
        i18nKey: "ob.conv.read.learnedField",
        params,
        ...(labelKey ? { paramKeys: { field: labelKey } } : {}),
        findingIds: [field.field],
      };
    });
}

function newWarningEvents(
  prev: CompanySiteRead | null,
  next: CompanySiteRead,
): NarrationEvent[] {
  const known = new Set(prev?.warnings ?? []);
  return next.warnings
    .filter((warning) => !known.has(warning))
    .map((warning) => ({
      kind: "say" as const,
      id: `${next.id}:warning:${warning}`,
      i18nKey: "ob.conv.read.warning" as const,
      params: { warning },
    }));
}

export function diffSiteRead(
  prevSnapshot: CompanySiteRead | null,
  next: CompanySiteRead,
  locale: Locale,
): NarrationEvent[] {
  // A snapshot from another run is no baseline: a NEW read diffs against
  // nothing, so its findings narrate fresh and its terminal flushes even
  // when the statuses happen to match.
  const prev =
    prevSnapshot !== null && prevSnapshot.id === next.id ? prevSnapshot : null;
  const events: NarrationEvent[] = [];
  const run = next.id;

  // Page progress is a monotonic counter: its id is stable per run and only
  // the params carry the count, so the machine REPLACES the earlier bubble
  // in place instead of stacking one near-identical line per poll.
  const prevPages = prev?.pages_read ?? 0;
  const nextPages = next.pages_read ?? 0;
  if (nextPages > prevPages) {
    events.push({
      kind: "say",
      id: `${run}:pages`,
      i18nKey: "ob.conv.read.pages",
      params: { pages: formatNumber(nextPages, locale) },
    });
  }

  events.push(...newFieldEvents(prev, next), ...newWarningEvents(prev, next));

  if (freshReadTerminals.has(next.status) && prev?.status !== next.status) {
    events.push({ kind: "flush", id: `${run}:flush:${next.status}` });
  }

  return events;
}

const buildStageEvents: Partial<Record<BuildStage, MessageKey>> = {
  snapshot: "ob.conv.build.snapshot",
  extract: "ob.conv.build.extract",
  activate: "ob.conv.build.activate",
};

const buildTerminals = new Set<VoiceBuildStatus>([
  "succeeded",
  "failed",
  "deferred",
]);

export type VoiceBuildSnapshot = {
  id: string;
  status: VoiceBuildStatus;
  stage: BuildStage | null;
};

export function diffVoiceBuild(
  prevSnapshot: VoiceBuildSnapshot | null,
  next: VoiceBuildSnapshot,
): NarrationEvent[] {
  // Dedupe is per build: a NEW build's identical status or stage is fresh.
  const prev =
    prevSnapshot !== null && prevSnapshot.id === next.id ? prevSnapshot : null;
  if (buildTerminals.has(next.status)) {
    // A poll repeating an already-seen terminal announces nothing.
    return prev?.status === next.status
      ? []
      : [{ kind: "flush", id: `${next.id}:flush:${next.status}` }];
  }
  if (!next.stage || next.stage === prev?.stage) {
    return [];
  }
  const id = `${next.id}:stage:${next.stage}`;
  const i18nKey = buildStageEvents[next.stage];
  return [
    i18nKey === undefined
      ? { kind: "stage", id, stage: next.stage }
      : { kind: "say", id, i18nKey },
  ];
}

export const bandLabelKeys: Record<
  VoiceCorpusSummary["quality_band"],
  MessageKey
> = {
  thin: "settings.voice.bandThin",
  good: "settings.voice.bandGood",
  rich: "settings.voice.bandRich",
  sharp: "settings.voice.bandSharp",
};

export const DEFAULT_PACE_MS = 1800;

type NarrationQueueOptions = {
  onEmit: (event: NarrationSayEvent) => void;
  /** Receives stage events, which take no pacing slot of their own. */
  onStage?: (event: NarrationStageEvent) => void;
  paceMs?: number;
};

// Paces narration to one bubble per paceMs so bursts stay readable. A flush
// event drains the whole queue synchronously; the user is never left
// watching a paced trickle after the outcome is already known.
export function useNarrationQueue({
  onEmit,
  onStage,
  paceMs = DEFAULT_PACE_MS,
}: NarrationQueueOptions) {
  const queue = useRef<(NarrationSayEvent | NarrationStageEvent)[]>([]);
  const timer = useRef<ReturnType<typeof globalThis.setTimeout> | null>(null);
  const handlers = useRef({ onEmit, onStage });
  // A layout effect, so a push from a passive effect of this commit reads it.
  useLayoutEffect(() => {
    handlers.current = { onEmit, onStage };
  }, [onEmit, onStage]);
  const deliver = useCallback(
    (event: NarrationSayEvent | NarrationStageEvent) => {
      if (event.kind === "stage") {
        handlers.current.onStage?.(event);
      } else {
        handlers.current.onEmit(event);
      }
    },
    [],
  );

  const flush = useCallback(() => {
    if (timer.current !== null) {
      globalThis.clearTimeout(timer.current);
      timer.current = null;
    }
    const pending = queue.current;
    queue.current = [];
    for (const event of pending) {
      deliver(event);
    }
  }, [deliver]);

  const pump = useCallback(() => {
    const step = () => {
      if (timer.current !== null) return;
      let next = queue.current.shift();
      while (next?.kind === "stage") {
        deliver(next);
        next = queue.current.shift();
      }
      if (!next) return;
      deliver(next);
      // The timer arms even when the queue is now empty: it is the pacing
      // window for whatever arrives next, not just for the current backlog.
      timer.current = globalThis.setTimeout(() => {
        timer.current = null;
        step();
      }, paceMs);
    };
    step();
  }, [paceMs, deliver]);

  const push = useCallback(
    (events: readonly NarrationEvent[]) => {
      let sawFlush = false;
      for (const event of events) {
        if (event.kind === "flush") {
          sawFlush = true;
        } else {
          queue.current.push(event);
        }
      }
      if (sawFlush) {
        flush();
        return;
      }
      pump();
    },
    [flush, pump],
  );

  useEffect(
    () => () => {
      if (timer.current !== null) {
        globalThis.clearTimeout(timer.current);
        timer.current = null;
      }
    },
    [],
  );

  return { push, flush };
}
