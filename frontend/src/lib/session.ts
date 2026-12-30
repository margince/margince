import { AuthProbeError, readSession, sessionRefused } from "./session.read";

export {
  AuthProbeError,
  type AuthProbeKind,
  readSession,
} from "./session.read";

import {
  type QueryClient,
  queryOptions,
  type UseQueryResult,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import type { Middleware } from "openapi-fetch";
import { useEffect } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { healthScope } from "./healthscopekey";
import { endIdBatches } from "./idbatch";
import { unwrap } from "./problem";
import { forgetSeat, STORAGE_KEYS, watchStored } from "./storage";

// authExitNotice marks a chosen sign-out so the boundary's next 401 reads
// as "signed out", not "session expired". Module-scoped: one boundary
// consumes it.
let authExitNotice: "signed-out" | null = null;

export function consumeAuthExitNotice(): "signed-out" | null {
  const notice = authExitNotice;
  authExitNotice = null;
  return notice;
}

// The session principal (GET /v1/me): identity + effective role keys. One
// spelling, one ["me"] cache entry: the App auth gate, the settings identity
// card, and role-aware affordances all read the same probe. The server binds
// the installation's singleton company itself, so the probe needs nothing but
// the session cookie.
export const SESSION_STALE_MS = 5 * 60_000;

type Session = components["schemas"]["MeResponse"];

// One mark per end of a client's held answer: /me refused it, or a tab of this
// browser signed out. React Query keeps the data beside every later error, so
// without this an outage after a refusal would bring the old page back.
const endMarks = new WeakMap<QueryClient, symbol>();

async function probeSession(
  client: QueryClient,
  signal: AbortSignal,
): Promise<Session> {
  const before = endMarks.get(client);
  try {
    const session = await readSession(signal);
    // The session ended while this was on its way, so it confirms nothing.
    if (endMarks.get(client) !== before) return probeSession(client, signal);
    endMarks.delete(client);
    return session;
  } catch (error) {
    if (!(error instanceof AuthProbeError)) throw error;
    if (error.endsAnswer) endMarks.set(client, Symbol());
    throw endMarks.has(client) ? error.endingAnswer() : error;
  }
}

/** Ends the held answer when any tab of this browser gives up its session. */
export function watchSessionEnd(client: QueryClient): () => void {
  return watchStored(STORAGE_KEYS.sessionSeen, (change) => {
    if (change === "write") return;
    endMarks.set(client, Symbol());
    // A page that already stands through an outage goes now. Any other learns of
    // it from its next read of /me.
    const query = client
      .getQueryCache()
      .find({ queryKey: sessionOptions.queryKey, exact: true });
    const error = query?.state.error;
    if (error instanceof AuthProbeError && !error.endsAnswer)
      query?.setState({ error: error.endingAnswer() });
  });
}

export const sessionOptions = queryOptions({
  queryKey: ["me"],
  staleTime: SESSION_STALE_MS,
  // A role change does not revoke live sessions, and the UI scopes
  // affordances by the grants this snapshot carries. So it must not sit stale
  // for its full staleTime. "always", not `true`: `true`
  // refetches on focus only once the entry is stale, and that five-minute
  // window is the one this needs to close.
  refetchOnWindowFocus: "always",
  retry: false,
  // A refused probe is asked again by sign-in or Retry. A mount after the
  // startup prefetch was refused would only repeat the refusal.
  retryOnMount: false,
  queryFn: ({ client, signal }) => probeSession(client, signal),
});

const channels = new WeakMap<QueryClient, BroadcastChannel>();

// Share the signal only. Each tab checks its own grants before restoring content.
export function watchAccessChanges(
  client: QueryClient,
  receive: (change: "denied" | "role" | "refresh") => void,
) {
  if (typeof BroadcastChannel === "undefined") return;
  const channel = new BroadcastChannel("home-access-withdrawn");
  channels.set(client, channel);
  channel.onmessage = ({ data }) =>
    receive(
      data?.recheck !== true
        ? "denied"
        : data.refreshOnly === true
          ? "refresh"
          : "role",
    );
  return () => {
    channel.close();
    channels.delete(client);
  };
}

export function notifyHomeRefresh(client: QueryClient) {
  channels.get(client)?.postMessage({ recheck: true, refreshOnly: true });
}

export function notifyAccessChange(client: QueryClient, recheck: boolean) {
  channels.get(client)?.postMessage({ recheck });
}

// The last signed-in principal each client cleaned up for. It is kept across a
// signed-out gap, because an expired session that ends in another seat's
// sign-in reuses its QueryClient. One mark per client, not per useMe instance, so a
// seat change clears the cache once. A late instance clearing it again would
// drop the next seat's reads mid-flight, and their observers would ask twice.
const seatSeen = new WeakMap<
  QueryClient,
  { scope: string; user: string | undefined }
>();

function forgetPreviousSeat(
  client: QueryClient,
  scope: string,
  user: string | undefined,
) {
  const previous = seatSeen.get(client);
  seatSeen.set(client, { scope, user });
  if (!previous || previous.scope === scope) return;
  // A role change can remove the previous Home before its next read completes.
  notifyAccessChange(client, previous.user === user);
  if (previous.user !== user)
    // Most record caches are keyed by record, not by reader. Only the
    // snapshot itself (the bare ["me"] key) survives; ["me", ...] reads such
    // as the reader's own sessions and two-step state belong to the seat.
    client.removeQueries({
      predicate: (entry) =>
        entry.queryKey[0] !== "me" || entry.queryKey.length > 1,
    });
  else
    client.removeQueries({
      predicate: (entry) =>
        entry.queryKey.includes(previous.scope) ||
        entry.queryKey[0] === "reader-rendering" ||
        entry.queryKey[0] === "scheduling-profile",
    });
}

/** Whether this failure of /me leaves the client's held answer over. The mark
 *  counts too: a cancelled read puts back the error from before the end. */
export function endedAnswer(client: QueryClient, error: unknown): boolean {
  return (
    error instanceof AuthProbeError &&
    (error.endsAnswer || endMarks.has(client))
  );
}

// Whether the last read failed in a way that leaves the held answer standing.
function inDoubt(client: QueryClient, query: UseQueryResult<Session>): boolean {
  return (
    query.isRefetchError &&
    query.error instanceof AuthProbeError &&
    !endedAnswer(client, query.error)
  );
}

// An outage is no answer about the account, so the one held still stands for
// every reader of the session. As an error it would take down the page and each
// card that waits on /me, and their drafts. `useSessionDoubt` reports it.
function standingAnswer(
  client: QueryClient,
  query: UseQueryResult<Session>,
): UseQueryResult<Session> {
  if (!query.isRefetchError || !inDoubt(client, query)) return query;
  return {
    ...query,
    status: "success",
    error: null,
    isError: false,
    isRefetchError: false,
    isSuccess: true,
  };
}

/** Whether the session shown is an earlier answer that /me could not confirm,
 *  and the read that settles it. It never asks by itself. */
export function useSessionDoubt() {
  const client = useQueryClient();
  const query = useQuery({ ...sessionOptions, enabled: false });
  return {
    doubted: inDoubt(client, query),
    recheck: () => void query.refetch({ cancelRefetch: false }),
  };
}

export function useMe(enabled = true): UseQueryResult<Session> {
  const client = useQueryClient();
  const query = useQuery({ ...sessionOptions, enabled });
  const scope = healthScope(query.data);
  const user = query.data?.user?.id;
  useEffect(() => {
    if (scope !== undefined) forgetPreviousSeat(client, scope, user);
  }, [client, scope, user]);
  return standingAnswer(client, query);
}

/** A write stopped between its requests, because its reader is signed in no more. */
export class SeatChangedError extends Error {
  constructor() {
    super("The session ended before the write did");
    this.name = "SeatChangedError";
  }
}

/**
 * For a write of more than one request. Call it at the start, and await the
 * check it returns before each later request. The check asks the server who is
 * signed in, because a switch in another tab shows in no cache here.
 */
export function holdSeat(client: QueryClient): () => Promise<void> {
  const holder = client.getQueryData(sessionOptions.queryKey)?.user.id;
  return async () => {
    const reader = await readSession().catch((error: unknown) => {
      if (sessionRefused(error)) return null;
      throw error;
    });
    if (reader === null || reader.user.id !== holder) {
      void client.invalidateQueries({
        queryKey: sessionOptions.queryKey,
        exact: true,
      });
      throw new SeatChangedError();
    }
  };
}

/** True when /me gives the boundary any answer but the connection screen. */
export function sessionAnswers(): Promise<boolean> {
  return readSession().then(
    () => true,
    (error: unknown) =>
      error instanceof AuthProbeError && error.kind !== "connection",
  );
}

// Order matters, and it is why this is one function rather than four
// spellings. queryClient.clear() destroys every Query in the cache, ["me"]
// included. A reset after clear() finds no ["me"] to reset, and clear() alone
// never refetches, so AuthGate keeps rendering its last authenticated snapshot.
// So drop every other entry first, then reset ["me"]. That query still has a
// mounted observer, and resetQueries refetches it at once: 401, then login.
//
// Every caller learns the session is over: the chosen sign-out, or a 401 a
// long-lived read finds. A cached answer must not outlive its member, or the
// next contact to sign in within the cache lifetime would be served it.
export function resetToSignedOut(queryClient: QueryClient): Promise<void> {
  notifyAccessChange(queryClient, false);
  // The next member must not inherit what this one stored in the browser.
  forgetSeat();
  // A name batch still reading must not ask its next page as the next member.
  endIdBatches();
  queryClient.removeQueries({
    predicate: (query) => query.queryKey[0] !== "me",
  });
  return queryClient.resetQueries({ queryKey: ["me"] });
}

export function useLogout() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async () => {
      unwrap(await api.POST("/auth/logout"));
    },
    onSuccess: async () => {
      // The next 401 at the boundary is this chosen exit, not an expired
      // session, and the login screen greets it accordingly.
      authExitNotice = "signed-out";
      await resetToSignedOut(queryClient);
    },
  });
}

// The reader's own user id, for the provenance tags on this screen. Undefined
// while /me is in flight. The tags then read "a contact, not provably you",
// the only claim they can make until the session is known.
export function useViewerId(enabled = true): string | undefined {
  return useMe(enabled).data?.user.id;
}

// Whether the probe's last refusal already says what `status` would: sign-in
// answers every refusal, a lock answers a 403 but not a lapse.
function refusalKnown(queryClient: QueryClient, status: number): boolean {
  const { error } = queryClient.getQueryState(sessionOptions.queryKey) ?? {};
  if (!(error instanceof AuthProbeError)) return false;
  if (error.kind === "unauthorized") return true;
  return (
    status === 403 &&
    (error.kind === "must-change-password" || error.kind === "must-enrol-mfa")
  );
}

// A 403 means the session snapshot is stale: grants changed, or the account is
// now confined. A 401 may be a wrong code or a lapsed session, and the contract
// gives both one answer. So /me is asked again at once, not at the next focus.
export function sessionRefusalWatch(queryClient: QueryClient): Middleware {
  return {
    onResponse({ request, response }) {
      if (
        (response.status === 401 || response.status === 403) &&
        !new URL(request.url).pathname.endsWith("/me") &&
        !refusalKnown(queryClient, response.status)
      ) {
        // Exact, and never cancelling: a prefix match re-asks the ["me", …] read
        // that just 403'd, and a cancel discards the probe's own answer.
        void queryClient.invalidateQueries(
          { queryKey: ["me"], exact: true },
          { cancelRefetch: false },
        );
      }
      return response;
    },
  };
}
