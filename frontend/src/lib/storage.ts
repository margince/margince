// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The one door to the browser's Web Storage. `census/rules/storage-spelling.census.ts` fails
// any other file that reaches for `localStorage` or `sessionStorage`.

type StorageArea = "local" | "session";

// `seat`: what whoever is signed in on this browser did or holds, erased by
// `forgetSeat`; `device` (a preference) and `account` (named by one) stay.
type Lifetime = "device" | "seat" | "account";

type Declared = Readonly<{ area: StorageArea; lifetime: Lifetime }> &
  (Readonly<{ name: string }> | Readonly<{ prefix: string }>);

/** Every key the app keeps; a `prefix` declares a family of per-record keys.
 *  Names are what earlier builds wrote: renaming one strands stored values. */
export const STORAGE_KEYS = {
  messengerDraft: {
    prefix: "margince.messenger.draft.",
    area: "session",
    lifetime: "seat",
  },
  // Searches and record references belong to the current seat on this browser.
  paletteRecents: {
    name: "margince.palette.recents",
    area: "local",
    lifetime: "seat",
  },
  locale: { name: "margince.locale", area: "local", lifetime: "device" },
  theme: { name: "margince.theme", area: "local", lifetime: "device" },
  sidebarCollapsed: {
    name: "margince.sidebarCollapsed",
    area: "local",
    lifetime: "device",
  },
  // One answer for every record kind: this reader keeps More details open or shut.
  recordMoreDetailsOpen: {
    name: "margince.recordDetails.moreOpen",
    area: "local",
    lifetime: "seat",
  },
  edgeLight: { name: "margince.edgeLight", area: "local", lifetime: "device" },
  singleKeyShortcuts: {
    name: "margince.shortcuts.singleKey",
    area: "local",
    lifetime: "device",
  },
  worklistDrawerWide: {
    name: "margince.worklist.drawerWide",
    area: "local",
    lifetime: "device",
  },
  // Whether Documents tabs draw files as tiles or as rows.
  documentsView: {
    name: "margince.documents.view",
    area: "local",
    lifetime: "device",
  },
  // v2: widths saved under content sizing pin columns wrongly under shares.
  tableWidths: {
    prefix: "margince.table.widths.v2.",
    area: "local",
    lifetime: "device",
  },
  tableOrder: {
    prefix: "margince.table.order.",
    area: "local",
    lifetime: "device",
  },
  tableHidden: {
    prefix: "margince.table.hidden.",
    area: "local",
    lifetime: "device",
  },
  tableDense: {
    prefix: "margince.table.dense.",
    area: "local",
    lifetime: "device",
  },
  faultsSeen: {
    name: "margince.agent.faults-seen",
    area: "local",
    lifetime: "seat",
  },
  segregationNoteDismissed: {
    name: "margince.leads.segregationNoteDismissed",
    area: "local",
    lifetime: "seat",
  },
  // A "Just in" item a reader set aside with "Noticed", keyed by activity id.
  latestInboundNoticed: {
    prefix: "margince.latestInbound.noticed:",
    area: "local",
    lifetime: "seat",
  },
  platformDeclined: {
    prefix: "margince.first-run.platform-declined:",
    area: "local",
    lifetime: "account",
  },
  aiDeclined: {
    prefix: "margince.first-run.ai-declined:",
    area: "local",
    lifetime: "account",
  },
  oauthAttempt: {
    name: "ob.connect.oauthAttempt",
    area: "session",
    lifetime: "seat",
  },
  overnightChoice: {
    name: "ob.connect.overnightChoice",
    area: "session",
    lifetime: "seat",
  },
  // What a member was turning on when a provider sign-in left the page.
  grantToResume: {
    name: "margince.grant.resume",
    area: "session",
    lifetime: "seat",
  },
  // The hash route a reader asked for before a provider sign-in left the page.
  signInReturnRoute: {
    name: "margince.signin.returnRoute",
    area: "session",
    lifetime: "seat",
  },
  // When this tab last reloaded onto a newer build, so it reloads once per deploy.
  staleBuildReloadedAt: {
    name: "margince.staleBuildReloadedAt",
    area: "session",
    lifetime: "device",
  },
  // "Hide until next sign-in": local so a new tab keeps it, seat so the end of
  // the session brings the reminder back.
  setupReminderHidden: {
    name: "margince.setup.reminderHidden",
    area: "local",
    lifetime: "seat",
  },
  // What the last Undo of many deals answered for each deal. The server keeps
  // no record of a run, so this browser keeps the last one.
  lastBulkUndo: {
    name: "margince.changes.lastBulkUndo",
    area: "local",
    lifetime: "seat",
  },
  // The call outcomes this seller recorded on Home today and may still take back.
  // The server keeps the undo receipt on the call, so this holds only the names.
  homeCallOutcomes: {
    name: "margince.home.callOutcomes",
    area: "local",
    lifetime: "seat",
  },
  // The call the Worklist drawer's panel is on, until its outcome is recorded.
  homePinnedCall: {
    name: "margince.home.pinnedCall",
    area: "session",
    lifetime: "seat",
  },
  // The task reminders this browser has shown as a notification, so each is
  // shown once across its tabs. Seat: the next seat to sign in starts afresh.
  taskRemindersShown: {
    name: "margince.taskReminders.shown",
    area: "local",
    lifetime: "seat",
  },
  // Fingerprints of machine-written text this browser has played in, so each
  // arrives with the reveal once. Seat: the next seat to sign in starts afresh.
  aiRevealSeen: {
    name: "margince.aiReveal.seen",
    area: "local",
    lifetime: "seat",
  },
  // The Overview view a reader chose before choices were kept per account.
  // Read once as a fallback and removed by the next choice.
  analyticsOverviewView: {
    name: "margince.analytics.overviewView",
    area: "local",
    lifetime: "seat",
  },
  // The Overview view and each view's dials a reader chose, per account id.
  analyticsOverview: {
    prefix: "margince.analytics.overview:",
    area: "local",
    lifetime: "seat",
  },
  // Each Overview view's dials as this tab last showed them, per account id.
  // A shared link lands here and never in the account's own choice above.
  analyticsOverviewTab: {
    prefix: "margince.analytics.overviewTab:",
    area: "session",
    lifetime: "seat",
  },
  sessionSeen: {
    name: "margince.session.seen",
    area: "local",
    lifetime: "seat",
  },
  // A user whose journey read "complete", per user id, so the splash skips it.
  onboardingComplete: {
    prefix: "margince.onboarding.complete:",
    area: "local",
    lifetime: "seat",
  },
  trialNoticeHiddenOn: {
    name: "margince.trial.noticeHiddenOn",
    area: "local",
    lifetime: "seat",
  },
  // The install hint's schedule: the day this device first ran the app, and
  // what the reader did with the hint since. Device: a new seat changes neither.
  installHint: {
    name: "margince.installHint",
    area: "local",
    lifetime: "device",
  },
  // Each milestone the Daily edition showed, and whether it was folded or
  // closed, by event id. Kept here alone until the server keeps the answer.
  dailyMilestones: {
    name: "margince.daily.milestones",
    area: "local",
    lifetime: "seat",
  },
  billingLater: {
    prefix: "margince.billingLater.",
    area: "session",
    lifetime: "seat",
  },
  // Keep the original order so finishing a row never adds another to the round.
  dailyRound: {
    name: "margince.daily.round",
    area: "session",
    lifetime: "seat",
  },
} as const satisfies Record<string, Declared>;

type Registered = (typeof STORAGE_KEYS)[keyof typeof STORAGE_KEYS];

type KeyFamily = Extract<Registered, { prefix: string }>;

/** A registered key, or one member of a registered family. */
export type StorageKey =
  | Extract<Registered, { name: string }>
  | Readonly<{ family: KeyFamily; member: string }>;

function locate(
  key: StorageKey,
): Readonly<{ name: string; area: StorageArea }> {
  return "family" in key
    ? { name: key.family.prefix + key.member, area: key.family.area }
    : key;
}

// Private windows, disabled site data, a full quota and runtimes without Web
// Storage answer `whenRefused`: an unkeepable value is absent, not an error.
function withStorage<T>(
  area: StorageArea,
  use: (storage: Storage) => T,
  whenRefused: T,
): T {
  try {
    const storage =
      area === "local" ? globalThis.localStorage : globalThis.sessionStorage;
    return storage ? use(storage) : whenRefused;
  } catch {
    return whenRefused;
  }
}

export function readStored(key: StorageKey): string | null {
  const { name, area } = locate(key);
  return withStorage(area, (storage) => storage.getItem(name), null);
}

export type StorageChange = "write" | "remove" | "clear";

type StorageListener = {
  area: StorageArea;
  name: string;
  changed: (change: StorageChange) => void;
};
const storageListeners = new Set<StorageListener>();
function storedChanged(area: StorageArea, name: string, change: StorageChange) {
  for (const listener of [...storageListeners]) {
    if (listener.area === area && listener.name === name)
      listener.changed(change);
  }
}
export function watchStored(
  key: StorageKey,
  changed: (change: StorageChange) => void,
) {
  const { name, area } = locate(key);
  const listener = { name, area, changed };
  const external = (event: StorageEvent) => {
    if (
      event.storageArea &&
      !withStorage(area, (storage) => storage === event.storageArea, false)
    )
      return;
    if (event.key === name || event.key === null)
      changed(
        event.key === null
          ? "clear"
          : event.newValue === null
            ? "remove"
            : "write",
      );
  };
  storageListeners.add(listener);
  globalThis.addEventListener?.("storage", external);
  return () => {
    storageListeners.delete(listener);
    globalThis.removeEventListener?.("storage", external);
  };
}

export function writeStored(key: StorageKey, value: string): void {
  const { name, area } = locate(key);
  const changed = withStorage(
    area,
    (storage) => {
      const previous = storage.getItem(name);
      storage.setItem(name, value);
      return previous !== value;
    },
    false,
  );
  if (changed) storedChanged(area, name, "write");
}

export function removeStored(key: StorageKey): void {
  const { name, area } = locate(key);
  withStorage(area, (storage) => storage.removeItem(name), undefined);
  storedChanged(area, name, "remove");
}

/** The stored JSON as `parse` shapes it, or null when there is none to read. */
export function readStoredJson<T>(
  key: StorageKey,
  parse: (value: unknown) => T | null,
): T | null {
  const raw = readStored(key);
  if (raw === null) {
    return null;
  }
  let value: unknown;
  try {
    value = JSON.parse(raw);
  } catch {
    // Text some earlier build wrote in another shape reads as never written.
    return null;
  }
  return parse(value);
}

function registeredAs(area: StorageArea, name: string): Registered | undefined {
  return Object.values(STORAGE_KEYS).find(
    (key) =>
      key.area === area &&
      ("name" in key ? key.name === name : name.startsWith(key.prefix)),
  );
}

/** Whether this browser holds any member of the family. */
export function storedInFamily(family: KeyFamily): boolean {
  return withStorage(
    family.area,
    (storage) =>
      Array.from({ length: storage.length }, (_, index) =>
        storage.key(index),
      ).some((name) => name?.startsWith(family.prefix) === true),
    false,
  );
}

/** Erase every `seat` key, in both areas and every family, at sign-out. */
export function forgetSeat(): void {
  for (const area of ["local", "session"] as const) {
    const erased = new Set<string>();
    withStorage(
      area,
      (storage) => {
        const names = Array.from({ length: storage.length }, (_, index) =>
          storage.key(index),
        );
        for (const name of names) {
          if (name !== null && registeredAs(area, name)?.lifetime === "seat") {
            storage.removeItem(name);
            erased.add(name);
          }
        }
      },
      undefined,
    );
    // A pending write may have no value yet, so its watcher still needs the reset.
    for (const listener of storageListeners) {
      if (
        listener.area === area &&
        registeredAs(area, listener.name)?.lifetime === "seat"
      )
        erased.add(listener.name);
    }
    for (const name of erased) storedChanged(area, name, "remove");
  }
}
