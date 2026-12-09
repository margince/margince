// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { isImportWindow } from "../mail-history/window-picker";
import { unwrap } from "./problem";

// The connect-time import, as both of its surfaces need it: the run row, the
// four operations on it, and the window pick that ties them together.

type BackfillStatus = components["schemas"]["BackfillStatus"];
type BackfillPreview = components["schemas"]["BackfillPreview"];
type Provider = components["schemas"]["CaptureConnection"]["provider"];

/** The startable windows. `none` is expressed by never starting a run at all. */
export type ImportWindow =
  components["schemas"]["StartBackfillRequest"]["window"];

/**
 * The window a picker opens on. A multi-year import is worth offering and wrong
 * to default into: it spends the customer's own inference budget on the day they
 * have least reason to trust the estimate.
 */
export const DEFAULT_IMPORT_WINDOW: ImportWindow = "6m";

/** A run that can still move. Every other state is terminal. */
export function isLiveRun(state: BackfillStatus["state"] | undefined): boolean {
  return state === "queued" || state === "running";
}

// The status read is a single indexed row (CAP-PARAM-2), so polling it is
// indistinguishable from a push — and one cadence, so one mailbox is never
// watched at two rates by the two surfaces that watch it.
const POLL_MS = 2500;

/** The one spelling of the run-row cache key: a start or a stop on either
 *  surface invalidates the read on both. */
export const statusQueryKey = (mailbox: Mailbox) => [
  "backfill-status",
  mailbox.provider,
  mailbox.id,
];

/** The mailbox a run belongs to. The id names one of several mailboxes of one
 *  provider; a caller that holds no row yet names the provider alone. */
export type Mailbox = Readonly<{ provider: Provider; id?: string }>;

function runParams(mailbox: Mailbox) {
  return {
    path: { provider: mailbox.provider },
    ...(mailbox.id && { query: { connection_id: mailbox.id } }),
  };
}

async function readRun(mailbox: Mailbox): Promise<BackfillStatus> {
  return unwrap(
    await api.GET("/connectors/{provider}/backfill", {
      params: runParams(mailbox),
    }),
  );
}

async function previewRun(
  mailbox: Mailbox,
  window: ImportWindow,
): Promise<BackfillPreview> {
  return unwrap(
    await api.POST("/connectors/{provider}/backfill/preview", {
      params: runParams(mailbox),
      body: { window },
    }),
  );
}

async function startRun(
  mailbox: Mailbox,
  window: ImportWindow,
  startOver: boolean,
  internalMailToken?: string,
): Promise<BackfillStatus> {
  return unwrap(
    await api.POST("/connectors/{provider}/backfill", {
      params: runParams(mailbox),
      // Without start_over the server continues a run that stopped on an error
      // whose window covers this one, so only an explicit "start over" sends it.
      body: {
        window,
        ...(startOver ? { start_over: true } : {}),
        ...(internalMailToken
          ? { internal_mail_preview_token: internalMailToken }
          : {}),
      },
    }),
  );
}

async function cancelRun(mailbox: Mailbox): Promise<BackfillStatus> {
  return unwrap(
    await api.DELETE("/connectors/{provider}/backfill", {
      params: runParams(mailbox),
    }),
  );
}

/**
 * The run row and the four operations on it, in one spelling.
 *
 * Two surfaces draw a connect-time import: the Settings connections card
 * (backfill.tsx) and the last step of onboarding (onboarding-backread.tsx).
 * They ask the reader different questions and say different things about the
 * answer — that is theirs — but the read, the estimate, the start, the stop and
 * the pick that ties them together are ONE behaviour, and they held two copies
 * of it. The copies had already begun to disagree in the way copies do: each
 * carried its own spelling of the cache key under a comment claiming the key
 * was shared, so an invalidation from one surface reached the other only
 * because the two strings happened to still match.
 *
 * What stays with each caller is what genuinely differs: which refusals it can
 * name, whether an estimate it has not seen may be acted on, and every word on
 * screen.
 */
export function useBackfillRun({
  provider,
  connectionId,
  initial,
  previewHeld = false,
  initialWindow,
}: Readonly<{
  provider: Provider;
  /** The mailbox's row id, which names it among several of one provider. */
  connectionId?: string;
  /** The run row already embedded in the `GET /connectors` roster row — seeds
   *  the first render, so a live run shows immediately and never offers to
   *  start a second one. */
  initial?: BackfillStatus;
  /** The caller draws no setup view right now (a Settings account row that
   *  only offers the import), so the scope must not be counted for a form
   *  nobody is looking at. */
  previewHeld?: boolean;
  /** The window the pick opens on: a window chosen at connect and held for
   *  the reader is counted first, never the default, and stays a pick on
   *  screen over a stopped run until a run of that window starts. */
  initialWindow?: ImportWindow;
}>) {
  const qc = useQueryClient();
  const mailbox: Mailbox = { provider, id: connectionId };
  const [window, setWindow] = useState<ImportWindow>(
    initialWindow ?? DEFAULT_IMPORT_WINDOW,
  );
  // A run that has stopped — cancelled, failed or finished — is history, not a
  // reason the mailbox can never be imported again. This puts the window pick
  // back in front of the reader; the server still decides whether the pick is
  // allowed (widen-only), exactly as it does the first time.
  const [restarting, setRestarting] = useState(false);
  // The reader chose "start over" on a run that could have been continued, so
  // the start this pick leads to reads the window again from the top.
  const [startOver, setStartOver] = useState(false);
  const [previewedWindow, setPreviewedWindow] = useState<ImportWindow | null>(
    null,
  );

  const status = useQuery({
    queryKey: statusQueryKey(mailbox),
    queryFn: () => readRun(mailbox),
    initialData: initial,
    // The embedded snapshot already answered this read once; skip the
    // mount-time revalidation react-query would otherwise run (it treats
    // fresh-but-present data as needing it) and rely on the live poll below, or
    // an explicit invalidate, for a fresher row. Without a seed, fetch on mount.
    staleTime: initial !== undefined ? Number.POSITIVE_INFINITY : 0,
    refetchInterval: (query) =>
      isLiveRun(query.state.data?.state) ? POLL_MS : false,
  });

  // A run that stops may have settled the mailbox's unread period, which only
  // the connections roster carries.
  const runState = status.data?.state;
  const wasLive = useRef(isLiveRun(runState));
  useEffect(() => {
    const live = isLiveRun(runState);
    if (wasLive.current && !live) {
      void qc.invalidateQueries({ queryKey: ["connectors"] });
    }
    wasLive.current = live;
  }, [runState, qc]);

  const preview = useMutation({
    mutationFn: (pick: ImportWindow) => previewRun(mailbox, pick),
  });

  const start = useMutation({
    // The start-over choice travels with the call rather than being read from
    // state inside the function, so a press always sends the choice that was
    // on screen when it was made.
    mutationFn: (pick: {
      window: ImportWindow;
      startOver: boolean;
      internalMailToken?: string;
    }) =>
      startRun(mailbox, pick.window, pick.startOver, pick.internalMailToken),
    onSuccess: () => {
      // The new run is what the reader watches now, so the pick they started it
      // from stands down with it.
      setRestarting(false);
      setStartOver(false);
      return qc.invalidateQueries({ queryKey: statusQueryKey(mailbox) });
    },
  });

  const cancel = useMutation({
    mutationFn: () => cancelRun(mailbox),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: statusQueryKey(mailbox) }),
  });

  // The scope loads itself for whichever window is selected: the first thing a
  // newly-connected reader sees is honest scope, not an empty form. A preview is
  // a read and spends nothing; the spend still waits for the explicit start.
  // Single-flight per window — `previewedWindow` stops it re-firing on unrelated
  // re-renders while still re-counting on a window change.
  const awaitsHeld =
    initialWindow !== undefined &&
    !isLiveRun(status.data?.state) &&
    status.data?.window !== initialWindow;
  const isSetup =
    !previewHeld && (status.data?.state === "none" || restarting || awaitsHeld);
  useEffect(() => {
    if (!isSetup || previewedWindow === window || preview.isPending) {
      return;
    }
    setPreviewedWindow(window);
    preview.mutate(window);
  }, [isSetup, window, previewedWindow, preview]);

  return {
    status,
    preview,
    start,
    cancel,
    /** Start the import on the picked window, from the top when the reader
     *  chose "start over", otherwise continuing a run that can be continued.
     *  `onStarted` is for a surface that steps aside once the run is queued. */
    begin: (
      pick: ImportWindow,
      onStarted?: () => void,
      internalMailToken?: string,
    ) =>
      start.mutate(
        { window: pick, startOver, internalMailToken },
        { onSuccess: onStarted },
      ),
    /** The window the picker is on. */
    window,
    setWindow,
    /** A start made outside the pick (the file path) was accepted: the pick
     *  stands down as it does after `begin`. */
    leaveSetup: () => {
      setRestarting(false);
      setStartOver(false);
    },
    /** The pick is on screen: no run has ever started, or a stopped one is
     *  being started again. */
    isSetup,
    /**
     * Reopen the pick on a stopped run.
     *
     * It opens on the window that run used, because the server refuses a
     * narrower one (widen-only) and a picker that opens on a refusal wastes the
     * reader's first press. The scope is re-counted rather than re-shown: the
     * estimate that consented to the run which just ended was measured before
     * that run captured anything.
     */
    restart: (run: BackfillStatus) => {
      setWindow(
        isImportWindow(run.window) ? run.window : DEFAULT_IMPORT_WINDOW,
      );
      setPreviewedWindow(null);
      setStartOver(run.resumable === true);
      setRestarting(true);
    },
    /**
     * Continue a run that stopped on an error, from the page it stopped at.
     * No pick and no new estimate: the window and the consent are the run's
     * own, and the server keeps its counts.
     */
    resume: (run: BackfillStatus) => {
      if (isImportWindow(run.window)) {
        start.mutate({ window: run.window, startOver: false });
      }
    },
  };
}
