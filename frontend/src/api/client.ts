import type { paths } from "@composition/schema";
import createClient from "openapi-fetch";
import { effectiveDisplayLocale } from "../i18n/locale";
import {
  ConnectivityError,
  connectivityNow,
  RequestTimeoutError,
  reportReached,
  reportUnreached,
} from "../lib/connectivity";
import { EmptySuccessError } from "../lib/problem";
import { problemWithoutBody } from "../lib/problembody";
import { asksForRecentSignIn, reauthenticate } from "../lib/reauthentication";
import { beginModelCall, endModelCall } from "./model-inflight";
import { withRequestReference } from "./requestreference";

// The ONE API seam (architecture/01: the frontend depends on the generated
// contract, never Go internals). Types come from src/api/schema.d.ts —
// regenerate with `pnpm gen:api` after a crm.yaml change; never hand-edit.
//
// The specifier is the composition alias, not "./schema", and that is the whole
// of what makes an extension unit's screen able to use this client (ADR-0120).
// The VANILLA lane resolves it to src/api/schema.d.ts — the base contract — so
// `api.GET("/ext/notes")` is correctly a type error there: that
// installation does not serve the route. The COMPOSED lane
// (tsconfig.composed.json, `make fe-typecheck-composed`) resolves it to the
// types generated from the MERGED contract, where the route exists and is
// typed. One client, no wrapper, no cast, and the vanilla tree still refuses to
// compile a call it could not answer.
//
// It is a TYPE-ONLY import, so nothing changes at runtime and no bundler alias
// is needed: `verbatimModuleSyntax` erases the line entirely.
//
// One installation serves one company (ADR-0061): the server
// resolves its singleton company itself — the client sends no tenant
// selector, only the session cookie.

// How long a request may stay open before this client stops waiting for it.
//
// This used to be derived from the API's 30s WriteTimeout — "no answer this
// client can legitimately receive takes longer than that". That stopped being
// true: the endpoints that call a model and wait (a reply draft, a dossier, a
// growth-fit read) run 13 to 45 seconds against a cloud provider, and the
// server now allows them the AI layer's own ceiling rather than cutting the
// response at 30s.
//
// So this deadline was cutting exactly the answers it was written to be
// generous towards, and the reader saw a request that failed for no stated
// reason. It sits above the server's own ceiling now, so the SERVER is what
// ends a hopeless request — it knows what the work was — and this remains what
// it was for: the request that opened and will never answer at all.
//
// NOT what a request to a model route waits for — see MODEL_ROUTE_TIMEOUT_MS
// below. This value covers "sits above CallCeiling" and stops there: it is
// well below RouteWriteDeadline, the bound that actually governs the response
// a model route is writing, so a request to one of those routes must use the
// longer of the two or it gives up on work the server is still doing.
export const REQUEST_TIMEOUT_MS = 360_000;

// How long a request to a MODEL route may stay open — a declared mirror of
// the server's ai.RouteWriteDeadline (backend/internal/modules/ai/outboundtransport.go),
// held to it (never shorter) by backend/gates/modelroutes_test.go's
// TestTheClientsModelRouteDeadlineMatchesTheServers.
//
// Using REQUEST_TIMEOUT_MS here was the bug this constant exists to fix: 360s
// sits 1470s — 24.5 minutes — short of the server's own deadline, so the
// client gave up on a model route that was still legitimately working, the
// reader saw a stall, and their own retry served the answer instantly from
// cache because the first request had finished in the meantime.
//
// 30 seconds ABOVE the server's own ai.RouteWriteDeadline (1,800,000ms),
// mirroring the headroom the server's own formula already adds for the same
// reason (writeHeadroom, outboundtransport.go): this clock starts when fetch
// is called, before the request has even reached the network, while the
// server's starts only once the request has arrived — so a client deadline
// merely EQUAL to the server's is still shorter in practice by however long
// that transit took.
//
// Deliberately its OWN constant rather than raising REQUEST_TIMEOUT_MS itself:
// this client seam is shared by every route, and a single 30-minute deadline
// on GET /v1/contacts would leave a request into a dead socket "pending" for
// half an hour — exactly the eternal-pending state this deadline exists to
// remove. modelWaitOf (below) is what routes a request to the right one of
// the two.
export const MODEL_ROUTE_TIMEOUT_MS = 1_860_000;

// A request the caller abandoned says nothing about the connection. One the
// deadline ended does, unless a model was still working on it.
function reportFailure(
  failure: unknown,
  request: Request,
  deadline: AbortSignal,
  unsent: boolean,
): unknown {
  if (request.signal.aborted) {
    return failure;
  }
  if (!deadline.aborted) {
    const outage = reportUnreached();
    return outage === null
      ? failure
      : new ConnectivityError(outage, request, failure, unsent);
  }
  if (modelWaitOf(request) === null) {
    reportUnreached();
  }
  return failure;
}

// A deadline on every request through this seam, because a request that opens
// and never answers is indistinguishable, to everything above, from one still
// arriving: `isPending` stays true, no error state is ever reached, and the
// authenticated shell — which holds every route on a splash until two reads
// settle (App.tsx) — leaves the reader with no error, no retry and no
// explanation. A proxy holding a connection open, or a laptop resuming into a
// dead socket, is enough to do it. A rejected fetch is a state every caller on
// this client already renders; an eternal pending one is a state nothing does.
//
// An AbortController on a timer rather than the shorter `AbortSignal.timeout`:
// that one counts on a clock inside the platform, which no test can advance, and
// a deadline nothing can exercise is a deadline nobody knows still works.
async function fetchWithDeadline(
  request: Request,
  mayProveAgain = true,
): Promise<Response> {
  // A model route gets the longer deadline; every other request keeps the
  // shorter one. modelWaitOf is declared further down this file — safe to
  // call here because nothing calls fetchWithDeadline until the module has
  // finished loading and every binding below is initialised.
  const timeoutMs =
    modelWaitOf(request) === null ? REQUEST_TIMEOUT_MS : MODEL_ROUTE_TIMEOUT_MS;
  const deadline = new AbortController();
  // The REQUEST's own signal is what React Query aborts when a screen unmounts
  // or a query is cancelled. Without this the deadline was the only way a call
  // could end, so navigating away from a 45-second draft left it running and a
  // manual retry ran a second model call beside the first.
  if (request.signal.aborted) {
    deadline.abort(request.signal.reason);
  } else {
    request.signal.addEventListener(
      "abort",
      () => deadline.abort(request.signal.reason),
      {
        once: true,
      },
    );
  }
  const expiry = globalThis.setTimeout(() => {
    deadline.abort(
      new RequestTimeoutError(request.method, request.url, timeoutMs),
    );
  }, timeoutMs);
  // Read as the request leaves: a device offline then sent nothing at all.
  const unsent = connectivityNow() === "offline";
  // Taken before the send consumes the body, for sendOnceProved.
  const again = mayProveAgain ? copyForAgain(request) : null;
  let response: Response;
  try {
    response = await globalThis.fetch(request, {
      signal: deadline.signal,
    });
  } catch (failure) {
    throw reportFailure(failure, request, deadline.signal, unsent);
  } finally {
    // Whatever the outcome. A cleared timer is what keeps a settled request
    // from holding the page awake, and — on a request that failed for its own
    // reasons — from aborting a controller nobody is listening to any more.
    globalThis.clearTimeout(expiry);
  }
  reportAnswer(response, request);
  refuseForeignReadAnswer(response, request);
  // Only a failure waits for its body, so no success arrives any later for it.
  const answer =
    response.status < 400
      ? response
      : await withProblemBody(withGatewayProblem(response, request));
  return answer.status === 403 && again !== null
    ? sendOnceProved(answer, again)
    : withRequestReference(answer);
}

// A request without a body can be sent twice as it is.
function copyForAgain(request: Request): Request {
  return request.body === null ? request : request.clone();
}

// A call refused for an old sign-in is sent once more after the member proves
// who they are. A read can be refused too: the member handover reads what a
// retirement moves.
async function sendOnceProved(
  refused: Response,
  again: Request,
): Promise<Response> {
  if (!(await asksForRecentSignIn(refused)) || !(await reauthenticate())) {
    return withRequestReference(refused);
  }
  return fetchWithDeadline(again, false);
}

// The success statuses no read in the contract answers with; client.test.ts
// derives that from crm.yaml. A read answered with one heard an intermediary.
const NO_READ_ANSWERS = new Set([202, 205]);

// An intermediary can answer a read with a challenge, such as a bodiless 202.
// openapi-fetch reads that as no data and no error, so it is refused here.
// It runs after the request's try block: the connection answered, so this is
// no outage.
function refuseForeignReadAnswer(response: Response, request: Request): void {
  if (request.method === "GET" && NO_READ_ANSWERS.has(response.status)) {
    throw new EmptySuccessError(response.status);
  }
}

// The statuses a PROXY answers with when it gave up on the app behind it,
// rather than the app refusing something.
const GATEWAY_STATUSES = new Set([502, 503, 504]);

function carriesProblem(response: Response): boolean {
  const contentType = response.headers.get("Content-Type") ?? "";
  return contentType.includes("application/problem+json");
}

// The api writes every 5xx of its own as a problem body, so a bare gateway
// status is a proxy reporting it gone; on a model route it only stopped waiting.
function reportAnswer(response: Response, request: Request): void {
  if (!GATEWAY_STATUSES.has(response.status) || carriesProblem(response)) {
    reportReached();
  } else if (modelWaitOf(request) === null) {
    reportUnreached();
  }
}

// The routes whose handler calls a model and waits, and whether they do so on
// every call.
//
// A MIRROR of the contract, never a second opinion: each entry is an operation
// `backend/api/crm.yaml` marks `x-waits-on-model`, spelled as the contract
// spells it, and `backend/gates/modelroutes_test.go` fails when the two
// disagree in either direction. Read the handler before you mark an operation
// there; the entry here then follows. The list used to be nine path suffixes
// checked for POST only, and it was one edit behind the contract for a long
// time in both directions: it named a route that calls a data provider and no
// model, and it missed the intro drafts, the role proposals, the onboarding
// conversation — and every GET that generates, which is how the meeting brief
// came to run two model calls with the chrome at rest.
//
// TWO readers want this set, for the same reason: duration. A model call runs
// for tens of seconds, so a proxy giving up on one really does leave work in
// flight and really does make a retry a second call rather than a repeat
// (`withGatewayProblem`), and a contact who pressed the button really is waiting
// on the agent for that whole time (`model-inflight.ts`, which is what lights
// the AI-activity rail the instant the request leaves rather than at its next
// poll of the feed).
//
// `always` is a handler that generates on every call. `on-miss` is one that
// serves a stored reading and generates only when it has none: the dossier, the
// growth-fit band, the contact brief, the deal status, the morning brief. Those
// answer from the store in well under a second and from the model in many, and
// the two are told apart by nothing the client can see at the moment the
// request leaves. So an `on-miss` call is counted as the agent working only
// once it has outlived CACHE_ANSWER_GRACE_MS — a stored answer never lights the
// orb, which is the reader's own click, and a generation does, a moment late.
//
// A route that ENQUEUES model work rather than waiting for it does not belong
// here in either reader's sense: it answers at once, so there is no long
// request for a proxy to cut and nothing for this tab to wait on, and its
// occurrence reaches the chrome the way every background run does, through the
// feed. The deep read, the document extraction, the account scan, the
// transcript proposals and the technical enrich are all that shape.
type ModelWait = "always" | "on-miss";

const MODEL_ROUTES: Readonly<Record<string, ModelWait>> = {
  "GET /channel-links/{record_type}/{id}/delivery-preview": "always",
  "POST /channel-links/{record_type}/{id}/notes": "always",
  "GET /activities/{id}/meeting-brief": "always",
  "GET /activities/{id}/task-explanation": "on-miss",
  "GET /deals/{id}/status": "on-miss",
  "GET /deal-rooms/{id}/brief": "always",
  "GET /companies/{id}/brief": "on-miss",
  "GET /companies/{id}/dossier": "on-miss",
  "GET /companies/{id}/growth-fit": "on-miss",
  "GET /contacts/{id}/brief": "on-miss",
  "POST /activities/{id}/draft-email": "always",
  "POST /brief": "on-miss",
  "POST /coldstart": "always",
  "POST /coldstart/preview": "always",
  "POST /company/site-reads/{readId}/messages": "always",
  "POST /deals/{id}/role-proposals": "always",
  "POST /filters/propose": "always",
  "POST /activities/{id}/reader-rendering": "on-miss",
  "POST /rewrites": "always",
  "POST /label-translations": "on-miss",
  "POST /analytics/assessment": "on-miss",
  "POST /analytics/setup-proposal": "always",
  "POST /analytics/progress/summary": "on-miss",
  "POST /analytics/sales-goals/{owner_id}/{year}/proposed-months": "always",
  "POST /knowledge/corpora/{id}/ask": "always",
  "POST /leads/{id}/draft-email": "always",
  "POST /offers/{id}/regenerate": "always",
  "POST /onboarding/company/messages": "always",
  "POST /companies/{id}/ask": "always",
  "POST /companies/{id}/brief": "always",
  "POST /companies/{id}/dossier": "always",
  "POST /companies/{id}/draft-email": "always",
  "POST /companies/{id}/enrich": "always",
  "POST /companies/{id}/growth-fit": "always",
  "POST /companies/{id}/intro-request-draft": "always",
  "POST /contacts/{id}/brief": "always",
  "POST /contacts/{id}/draft-email": "always",
  "POST /contacts/{id}/intro-note-draft": "always",
};

// How long an `on-miss` request may stay open before it counts as the agent
// working.
//
// Above what a stored reading costs to serve — a row read and a response, a
// few hundred milliseconds at the far end of a slow link — and well below the
// shortest model call a cloud provider answers. A cached answer therefore never
// lights the orb, and a generation lights it a second late rather than not at
// all, which was the alternative: a first open of a company dossier ran twenty
// seconds with the chrome reporting an agent at rest.
export const CACHE_ANSWER_GRACE_MS = 1_000;

// One compiled matcher per contract path, built once from the table: a path
// parameter matches one segment, and the template is anchored at the END so
// the client's `/v1` mount — or any other prefix a deployment serves under —
// needs no spelling here.
const MODEL_ROUTE_MATCHERS: readonly (readonly [
  method: string,
  path: RegExp,
  wait: ModelWait,
])[] = Object.entries(MODEL_ROUTES).map(([route, wait]) => {
  const [method = "", template = ""] = route.split(" ", 2);
  const pattern = template
    .split("/")
    .map((segment) =>
      /^\{[^}]+\}$/.test(segment)
        ? "[^/]+"
        : segment.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"),
    )
    .join("/");
  return [method, new RegExp(`${pattern}$`), wait] as const;
});

/**
 * Give a proxy's failure ON A SLOW AI ROUTE a problem body, so the reader is
 * told what happened instead of "the request failed".
 *
 * These responses come from the PROXY, not the app, so they carry no RFC 7807
 * body — `problemDetail` finds no code and the caller falls back to its own
 * generic sentence. That is how a reply draft that ran 45 seconds and had its
 * connection cut reached the screen as "The request failed. Please try again."
 *
 * Identified by CONTENT TYPE, not an empty body: nginx and Vite both answer
 * with an HTML error page, so a check for "no body at all" matches almost none
 * of the real cases. Anything the app itself answered is problem+json and
 * passes through untouched — the server's own sentence is always better.
 */
function withGatewayProblem(response: Response, request: Request): Response {
  if (
    !GATEWAY_STATUSES.has(response.status) ||
    modelWaitOf(request) === null ||
    carriesProblem(response)
  ) {
    return response;
  }
  return new Response(
    JSON.stringify({
      type: "about:blank",
      title: "Gateway",
      status: response.status,
      // problem-code:client the gateway sent no Problem, so this writes one
      code: "gateway_unavailable",
      detail: "the server did not finish this request",
    }),
    {
      status: response.status,
      statusText: response.statusText,
      headers: { "Content-Type": "application/problem+json" },
    },
  );
}

// openapi-fetch reads a failure with an empty body as no error at all, so a
// caller that checks only `error` takes it for a success. Such a failure gets a
// body with no title and no code: the server said neither.
async function withProblemBody(response: Response): Promise<Response> {
  if (!(await isEmpty(response))) return response;
  const headers = new Headers(response.headers);
  // A length of "0" would have openapi-fetch skip the new body as well.
  headers.delete("Content-Length");
  headers.set("Content-Type", "application/problem+json");
  return new Response(JSON.stringify(problemWithoutBody(response.status)), {
    status: response.status,
    statusText: response.statusText,
    headers,
  });
}

async function isEmpty(response: Response): Promise<boolean> {
  try {
    return (await response.clone().text()) === "";
  } catch {
    // Cut short, so not empty. openapi-fetch reads it again and reports that.
    return false;
  }
}

// Whether THIS request holds a model call open, and on which terms: by method
// AND path, because the dossier is read and refreshed at one path and only the
// refresh is the agent at work on every call. Null for every other request —
// the reader's own click, which the rail must not narrate in the agent's voice.
function modelWaitOf(request: Request): ModelWait | null {
  const path = URL.canParse(request.url)
    ? new URL(request.url).pathname
    : request.url;
  for (const [method, pattern, wait] of MODEL_ROUTE_MATCHERS) {
    if (request.method === method && pattern.test(path)) {
      return wait;
    }
  }
  return null;
}

// A request counted as the agent working for as long as it is open, from the
// moment it leaves.
function fetchCountedAtOnce(request: Request): Promise<Response> {
  beginModelCall();
  return fetchWithDeadline(request).finally(endModelCall);
}

// A request counted as the agent working only once it has outlived the time a
// stored answer takes — see CACHE_ANSWER_GRACE_MS. Ended in the same `finally`
// as the eager count, so a refusal and a stall release it as surely as an
// answer does, and a request that answered inside the grace releases nothing
// because it counted nothing.
function fetchCountedAfterGrace(request: Request): Promise<Response> {
  let counted = false;
  const grace = globalThis.setTimeout(() => {
    counted = true;
    beginModelCall();
  }, CACHE_ANSWER_GRACE_MS);
  return fetchWithDeadline(request).finally(() => {
    globalThis.clearTimeout(grace);
    if (counted) {
      endModelCall();
    }
  });
}

// The RFC 7240 preference with which a read that finds nothing yet answers 204
// instead of 404, so an empty page logs no failed request. Sent on every read:
// an operation that does not declare it ignores it, as the RFC asks.
export const ABSENT_PREFERENCE = "absent=204";

export const api = createClient<paths>({
  // same-origin absolute base + the /v1 mount: contract paths are
  // unprefixed, the server serves them under /v1 (same as curl :8080/v1/me)
  baseUrl:
    typeof globalThis.window === "undefined"
      ? "http://localhost/v1"
      : `${globalThis.location.origin}/v1`,
  credentials: "include",
  // resolve the CURRENT global fetch per call (test stubs, SW interception)
  fetch: (request) => {
    const language = effectiveDisplayLocale();
    if (language && !request.headers.has("X-Margince-Display-Locale")) {
      request.headers.set("X-Margince-Display-Locale", language);
    }
    if (request.method === "GET" && !request.headers.has("Prefer")) {
      request.headers.set("Prefer", ABSENT_PREFERENCE);
    }
    return send(request);
  },
});

function send(request: Request): Promise<Response> {
  // The chrome learns the agent is working here, where it is already known,
  // rather than on the next poll of the activity feed seconds later.
  switch (modelWaitOf(request)) {
    case "always":
      return fetchCountedAtOnce(request);
    case "on-miss":
      return fetchCountedAfterGrace(request);
    case null:
      return fetchWithDeadline(request);
  }
}

// The cursor a first page asks with: none. Named and typed once, because
// `initialPageParam: null` on its own narrows the page param to `null` and then
// rejects the string cursors every page after the first carries — so each call
// site that spelled the plain literal had to assert its way out, and seven of
// them did. A keyset walk is an API shape, so the value it starts from lives
// beside the client rather than being reinvented per screen.
export const FIRST_PAGE: string | null = null;
