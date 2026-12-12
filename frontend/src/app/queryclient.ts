import {
  MutationCache,
  onlineManager,
  type Query,
  QueryCache,
  QueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import { ENTITY_NAME_KEY } from "../components/entityref.queries";
import {
  isRecordRead,
  isTimelineRead,
  isTranscriptReadingRead,
} from "../lib/activitykeys";
import {
  ConnectivityError,
  connectivityNow,
  subscribeConnectivity,
} from "../lib/connectivity";
import { refreshTrialLock } from "../lib/license-posture";
import {
  logUnexpectedError,
  problemCodeOf,
  refusalShown,
} from "../lib/problem";
import { serverMayRecover } from "../lib/readretry";
import { INSTALLATION_SETTINGS_KEY } from "../lib/uploadlimit";
import { SEND_PERMISSION_KEY } from "../lib/usesendpermission";
import {
  HOME_DAY_FRESH_MS,
  isHandledRead,
  isHomeDayRead,
  isLiveWorkRead,
} from "../lib/workkeys";

// The data layer's parameters (architecture/frontend, FE-PARAM-1..5). The
// library's defaults are not this product's: they hold nothing back from the
// network, retry a refusal the server has already made final, and drop every
// failure on the floor. Each value below is chosen, and the ones the reader
// can feel are pinned by the tests next to this file.

// FE-PARAM-1. A query serves its cached answer for this long before a mount
// refetches in the background. A surface that needs a different window sets
// its own (the /me probe holds five minutes and refetches on focus, because a
// grant change must not sit behind a stale snapshot).
const STALE_TIME_MS = 30_000;

const LIVE_RECORD_MS = 60_000;

// Live-read keys give every consumer the same refresh policy.
// Deal status refreshes facts without asking a model.
export function liveInterval(query: { queryKey: QueryKey }): number | false {
  if (isHomeDayRead(query.queryKey)) return HOME_DAY_FRESH_MS;
  // "Done for you" changes when the reader or Margince acts, and each of those
  // invalidates it. Nobody watches it change, so it is not polled.
  if (isHandledRead(query.queryKey)) return false;
  return isLiveRead(query.queryKey) && LIVE_RECORD_MS;
}

/** How long a read serves its cached answer before a mount or return reads again. */
export function staleFor(query: { queryKey: QueryKey }): number {
  return isHomeDayRead(query.queryKey) ? HOME_DAY_FRESH_MS : STALE_TIME_MS;
}

// "always" and not `true`, which is the same word meaning something weaker:
// `true` refetches on return only if the read is already STALE, so inside
// FE-PARAM-1's thirty seconds a reader who tabs away and back is served the
// cache and waits out the interval. That is the case the minute-long cadence
// above is priced against — the return is what covers the reader who leaves —
// so the return has to actually read.
export function liveOnReturn(query: {
  queryKey: QueryKey;
}): "always" | boolean {
  if (isHomeDayRead(query.queryKey)) return true;
  return (
    (isLiveRead(query.queryKey) ||
      isInstallationRead(query.queryKey) ||
      isTimelineRead(query.queryKey) ||
      isTranscriptReadingRead(query.queryKey)) &&
    "always"
  );
}

// A timeline comes back with the reader too, and does not poll. Every row says
// whether the reader may change it, and a grant expires while the page sits
// there. It pages, so a cadence would refetch every page already scrolled.
//
// The installation read comes back with the reader, and it is one small object.
// A policy on it decides whether figures already on screen may stay there. So a
// session left on a tab must not go on showing them.
function isInstallationRead(key: QueryKey): boolean {
  return key[0] === INSTALLATION_SETTINGS_KEY[0];
}

// A live work read is read again on every mount, so a screen never opens on an
// answer fetched before it. The exception is the answer the shell prefetched
// for the screen being opened (app/homeprefetch.ts). It serves that mount for
// as long as a slow load takes to reach it, or each read is sent a second time.
// Home's day is the exception: it is read again only once HOME_DAY_FRESH_MS old.
export const LIVE_ANSWER_CURRENT_MS = 10_000;

const prefetchedAnswers = new Map<string, number>();

/** Records the answer a prefetch fetched, by query hash and its stamp. */
export function notePrefetched(queryHash: string, answeredAt: number): void {
  prefetchedAnswers.set(queryHash, answeredAt);
}

export function liveOnMount(
  query: {
    queryKey: QueryKey;
    queryHash: string;
    state: { dataUpdatedAt: number };
  },
  now = Date.now(),
): "always" | true {
  if (!isLiveWorkRead(query.queryKey) || isHomeDayRead(query.queryKey)) {
    return true;
  }
  const answeredAt = query.state.dataUpdatedAt;
  const prefetched = prefetchedAnswers.get(query.queryHash) === answeredAt;
  return prefetched && now - answeredAt < LIVE_ANSWER_CURRENT_MS
    ? true
    : "always";
}

// Decisions and receipt controls can change in another tab or a worker.
// Their current state must refresh just like the records they act on.
function isLiveRead(key: QueryKey): boolean {
  return isRecordRead(key) || isLiveWorkRead(key);
}

// FE-PARAM-2. Two retries, and only for a failure the server reported as its
// own fault.
export const MAX_RETRIES = 2;

// FE-PARAM-2: retry only a fault the server may recover from.
export function retryQuery(failureCount: number, error: Error): boolean {
  return serverMayRecover(error) && failureCount < MAX_RETRIES;
}

// FE-PARAM-4: the ONE place a query failure is reported. This installation
// has no telemetry sink, so reporting means the browser console — where an
// operator can read it and the reader never sees it. It must stay that way:
// the surface whose query failed renders its own error state, and a second,
// global one would talk over it. An outage is not reported per read: the
// connectivity banner already states it, once.
function reportQueryError(
  error: Error,
  query: Query<unknown, unknown, unknown, QueryKey>,
): void {
  if (error instanceof ConnectivityError) return;
  if (refusalShown(query.meta, error)) return;
  console.error("margince: query failed", error);
}

// A write can rename the record it touches, and the chrome around the reader is
// naming that record: the trail at the top of the window and every reference
// chip read the name on their own key, with a freshness window measured in
// minutes, so nothing a screen invalidates brings them back. A company renamed
// on its own page kept the old name in the trail until the reader reloaded.
//
// Invalidated for every successful mutation rather than beside each rename,
// because "which writes can change a display name" is a list — twelve PATCH
// sites today — and the thirteenth would be written without it. Only MOUNTED
// reads refetch, and the chrome holds one per named reference on screen.
function refreshNamedReferences(client: QueryClient): void {
  client.invalidateQueries({
    predicate: (query) => query.queryKey[1] === ENTITY_NAME_KEY,
  });
}

// A record's history is a read of what has just been written to it, so ANY
// successful write makes the open history stale — including one made from
// another panel on the same page, and including a restore, whose whole purpose
// is to add a line to the list the reader is looking at.
//
// Invalidated for every successful mutation, for the same reason the named
// references are: "which writes change a record's history" is every write, and
// a list of them is a list the next one written is left off. Only MOUNTED
// reads refetch, so a reader with no history panel open pays nothing.
function refreshRecordHistory(client: QueryClient): void {
  client.invalidateQueries({
    predicate: (query) =>
      query.queryKey[0] === "record-history" ||
      query.queryKey[0] === "field-history",
  });
}

// A transcript's reading shows words drawn from it. An erasure deletes the
// reading on the server, so any successful write re-reads the mounted ones.
function refreshTranscriptReadings(client: QueryClient): void {
  client.invalidateQueries({
    predicate: (query) => isTranscriptReadingRead(query.queryKey),
  });
}

// Who can see a record changes with a share, a visibility or owner change, or
// a role or team edit, and each of those is a different write. Invalidated for
// every successful mutation for the reason the two above are.
function refreshRecordAccess(client: QueryClient): void {
  client.invalidateQueries({
    predicate: (query) => query.queryKey[0] === "record-access",
  });
}

// The library listens to the browser's online events alone, which cannot see a
// server that stopped answering on a working network.
function followConnectivity(): void {
  onlineManager.setEventListener((setOnline) => {
    const follow = () => setOnline(connectivityNow() === "online");
    follow();
    return subscribeConnectivity(follow);
  });
}

// Built per call rather than exported as a module singleton so the policy can
// be exercised without importing main.tsx, which mounts the application into
// the document as a side effect of being imported.
export function createQueryClient(): QueryClient {
  followConnectivity();
  const client: QueryClient = new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: staleFor,
        retry: retryQuery,
        // FE-PARAM-5. A record on screen re-reads itself; everything else is
        // answered from cache exactly as before.
        refetchInterval: liveInterval,
        // The library's default, restated because it is the half that keeps a
        // tab forgotten on a second monitor from re-reading all night: the
        // interval runs only while the window has focus.
        refetchIntervalInBackground: false,
        // FE-PARAM-3. Returning to the tab refetches nothing by default; a
        // query whose freshness matters opts in for itself. A record does:
        // coming back to one is exactly when the cached answer is wrong, and
        // exactly when the reader acts on it.
        refetchOnWindowFocus: liveOnReturn,
        refetchOnMount: liveOnMount,
      },
      // Reads wait out an outage and rerun when it clears. A write never
      // waits: a paused one would run on reconnect, after the reader moved on.
      mutations: { networkMode: "always" },
    },
    queryCache: new QueryCache({ onError: reportQueryError }),
    // FE-PARAM-4 for the other half of the data layer. A mutation has no
    // shared cache entry a screen sits on, so nothing observes its failure
    // unless something is wired to — and wiring that per mutation is how the
    // next one written loses it: the failure the reader is shown as one
    // generic sentence would then exist nowhere at all.
    //
    // logUnexpectedError rather than the unconditional report the query half
    // makes: a server problem is already on the screen in the reader's own
    // words, and a refusal a form renders field by field is a routine answer
    // to a mutation, not a fault anyone should open a console for.
    mutationCache: new MutationCache({
      onError: (error) => {
        logUnexpectedError(error);
        // The installation locked under an open session: show the lock now,
        // not at the next read of /me.
        const code = problemCodeOf(error);
        if (code === "trial_ended" || code === "license_lapsed") {
          refreshTrialLock(client);
        }
      },
      onSuccess: () => {
        refreshNamedReferences(client);
        refreshRecordHistory(client);
        refreshRecordAccess(client);
        refreshTranscriptReadings(client);
        // A write can revoke the facts a mounted message relies on.
        client
          .cancelQueries({ queryKey: SEND_PERMISSION_KEY })
          .then(() =>
            client.invalidateQueries({ queryKey: SEND_PERMISSION_KEY }),
          )
          .catch(logUnexpectedError);
      },
    }),
  });
  return client;
}
