import type { Locale } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { effectiveDisplayLocale, isLocale } from "../i18n/locale";
import {
  ConnectivityError,
  RequestTimeoutError,
  writeFailureKey,
} from "./connectivity";
import {
  type FieldLabels,
  faultSentence,
  wordsFaultInEnglish,
} from "./faultsentence";
import {
  type FieldProblem,
  isRecord,
  problemCode,
  problemDetails,
  problemFieldErrors,
  problemRequestId,
} from "./problembody";
import {
  archivedRecordCopy,
  heldByColleagueCopy,
  legalReviewRefusalCopy,
  PROBLEM_CODE_COPY,
  reportingIntervalCopy,
  roleCannotCaptureCopy,
} from "./problemcodecopy";

export { blankRequired } from "./blankrequired";
export type { FieldLabel, FieldLabels } from "./faultsentence";
export {
  faultSentence,
  fieldCheckSentence,
  moneyLimit,
  percentLimit,
} from "./faultsentence";
export type { FieldProblem } from "./problembody";
export {
  problemCode,
  problemExistingId,
  problemFieldErrors,
} from "./problembody";

// Known codes select localized copy. Compatibility API details are English;
// other readers receive local fallback wording for an unknown code. A field
// fault always has words, so it never reads as a failure with no cause.
function problemDetail(
  problem: unknown,
  t?: (key: MessageKey) => string,
  {
    labels,
    serverText = true,
  }: { labels?: FieldLabels; serverText?: boolean } = {},
): string | null {
  const copyKey =
    archivedRecordCopy(problem) ??
    heldByColleagueCopy(problem) ??
    roleCannotCaptureCopy(problem) ??
    legalReviewRefusalCopy(problem) ??
    reportingIntervalCopy(problem) ??
    PROBLEM_CODE_COPY.get(problemCode(problem) ?? "") ??
    fieldCopyKey(problem);
  if (t && copyKey) return t(copyKey);
  const fault = problemFieldErrors(problem)[0];
  const locale = t ? problemLocale(t) : null;
  if (
    locale &&
    fault &&
    (locale !== "en" || wordsFaultInEnglish(fault, labels))
  ) {
    return faultSentence(fault, locale, labels);
  }
  if (!serverText || (locale && locale !== "en")) return null;
  if (isRecord(problem)) {
    // A field present but blank puts no words on the screen, like an absent one.
    // So it falls through to the title, then to the caller's own copy, instead
    // of rendering an error state with nothing in it.
    const detail = readableField(problem.detail);
    const title = readableField(problem.title);
    return detail ?? title;
  }
  return null;
}

function problemLocale(t: (key: MessageKey) => string): Locale {
  return "locale" in t && typeof t.locale === "string" && isLocale(t.locale)
    ? t.locale
    : effectiveDisplayLocale();
}

// faultSentence in the translator's own language, for a caller holding only t.
export function faultSentenceFor(
  fault: FieldProblem,
  t: (key: MessageKey) => string,
  labels?: FieldLabels,
): string {
  return faultSentence(fault, problemLocale(t), labels);
}

// A module's own refusal reaches the wire as a `validation_error` with its code
// only on the field fault, so the top-level code never names it.
function fieldCopyKey(problem: unknown): MessageKey | undefined {
  for (const fault of problemFieldErrors(problem)) {
    const key = PROBLEM_CODE_COPY.get(fault.code);
    if (key) return key;
  }
  return undefined;
}

function readableField(value: unknown): string | null {
  return typeof value === "string" && value.trim() !== "" ? value : null;
}

export function problemMessage(
  problem: unknown,
  t?: (key: MessageKey) => string,
): string {
  // A body with no reader text still has to answer something here. This is
  // also the message a ProblemError carries into a stack trace, where an empty
  // string would name nothing. problemMessageOf is the reader's path and
  // answers that same body with catalog copy in the reader's own language.
  return (
    problemDetail(problem, t) ??
    (t ? t("common.errorNoCause") : "request failed")
  );
}

// A create/update whose server error must stay structured (not just its
// message) throws this. The raw RFC-7807 body rides along, so the form can
// read details.existing_id for the dedupe "view existing" link.
export class ProblemError extends Error {
  readonly problem: unknown;
  /** The response's own status, for a body that states none, as a proxy's does. */
  readonly httpStatus: number | undefined;
  /** The surface's own words, for a body that has none. */
  readonly sentence: string | undefined;
  constructor(
    problem: unknown,
    t?: (key: MessageKey) => string,
    httpStatus?: number,
    sentence?: string,
  ) {
    super(sentence ?? problemMessage(problem, t));
    this.name = "ProblemError";
    this.problem = problem;
    this.httpStatus = httpStatus;
    this.sentence = sentence;
  }
}

export function throwProblem(
  problem: unknown,
  t?: (key: MessageKey) => string,
): never {
  throw new ProblemError(problem, t);
}

// Whether a body says why, in words or a code, as every problem of the server's
// does. A proxy's own answer says neither.
function saysWhy(problem: unknown): boolean {
  if (!isRecord(problem)) return false;
  const why =
    problemCode(problem) ??
    readableField(problem.title) ??
    readableField(problem.detail);
  return why !== null;
}

/** Whether the server itself answered this failure, and not a proxy before it. */
export function answeredByServer(error: unknown): boolean {
  return error instanceof ProblemError && saysWhy(error.problem);
}

// throwProblem for a surface with a sentence of its own, already in the reader's
// language. It stands in for a body that does not say why.
export function throwProblemOr(
  problem: unknown,
  sentence: string,
  httpStatus: number,
): never {
  throw new ProblemError(
    problem,
    undefined,
    httpStatus,
    saysWhy(problem) ? undefined : sentence,
  );
}

// The data arm of an API call's result: the arm whose error is absent.
type ApiAnswer<R> = R extends { data: infer D; error?: undefined } ? D : never;

// EmptySuccessError is a success that carried no body where the contract says
// one belongs: a proxy's interstitial with a 200 on it, or a truncated answer.
//
// It is an Error rather than `undefined` data so a reader fails where the call
// is, not later where a field is read.
//
// Not retried. An intermediary can answer a read with a challenge carrying a
// success status.
//
// A retry would ask it again for every attempt the policy allows, and the
// challenge still stands.
//
// queryclient.test.ts holds that, under "never retries a challenge an
// intermediary answered with".
export class EmptySuccessError extends Error {
  readonly status: number;
  constructor(status: number, t?: (key: MessageKey) => string) {
    super(problemMessage(null, t));
    this.name = "EmptySuccessError";
    this.status = status;
  }
}

// bodilessStatuses are the answers whose data is absent BY the contract, so an
// absent body is the documented one rather than a broken one.
const bodilessStatuses = new Set([202, 204, 205, 304]);

// unwrap answers an API call's data, or throws its problem with the response's
// status. A failure with no body, as some proxies answer one, throws too.
//
// A success with no data throws too, but only when a real response says a body
// was due. A result assembled by hand carries no response, and those keep the
// old reading: the invariant is about what a server sent.
export function unwrap<
  R extends { data?: unknown; error?: unknown; response?: { status: number } },
>(result: R, t?: (key: MessageKey) => string): ApiAnswer<R>;
export function unwrap(
  result: { data?: unknown; error?: unknown; response?: { status: number } },
  t?: (key: MessageKey) => string,
): unknown {
  const status = result.response?.status;
  if (result.error) throw new ProblemError(result.error, t, status);
  if (result.data === undefined && status !== undefined && status >= 400) {
    throw new ProblemError(null, t, status);
  }
  if (
    result.data === undefined &&
    status !== undefined &&
    status >= 200 &&
    status < 300 &&
    !bodilessStatuses.has(status)
  ) {
    throw new EmptySuccessError(status, t);
  }
  return result.data;
}

// `fetch` rejects a dropped connection with a TypeError, and an answer cut
// short or replaced by a page fails to parse with a SyntaxError.
const NO_ANSWER_ERRORS = [
  EmptySuccessError,
  RequestTimeoutError,
  TypeError,
  SyntaxError,
] as const;

// writeMayHaveLanded tells a failed write that may still have been saved from
// one that was refused. The server may have failed after its commit, a proxy
// may have stopped waiting, or the connection may have dropped in flight.
export function writeMayHaveLanded(error: unknown): boolean {
  if (error instanceof ConnectivityError) return !error.unsent;
  if (error instanceof ProblemError) return problemStatus(error) >= 500;
  return NO_ANSWER_ERRORS.some((kind) => error instanceof kind);
}

// The same discriminator, read off a query/mutation failure rather than a raw
// body. Only a ProblemError carries a server problem, so a network exception
// or a thrown Error never claims a server code it doesn't have.
export function problemCodeOf(error: unknown): string | null {
  return error instanceof ProblemError ? problemCode(error.problem) : null;
}

// A write the caller's access refused: the role's denial, or a record they can
// see but not add to (`attach_authority`).
export function isAccessRefusal(error: unknown): boolean {
  const code = problemCodeOf(error);
  return code === "permission_denied" || code === "attach_authority";
}

// The free-form details of a failure, on the same terms as problemCodeOf.
export function problemDetailsOf(
  error: unknown,
): Record<string, unknown> | null {
  return error instanceof ProblemError ? problemDetails(error.problem) : null;
}

// The one way a caught failure becomes words. Only a ProblemError's detail was
// written for a reader, so a bug, a thrown string or a bare fetch error cannot.
//
// A problem body with no words in it, a proxy's 502 among them, reads as the
// shared line too. A body that carries text always keeps its own.
//
// A caller's `fallback` is its own translated copy and beats the shared line.
// A write the network refused beats both, as only it knows whether it was sent.
export function problemMessageOf(
  error: unknown,
  t: (key: MessageKey) => string,
  fallback?: string,
  labels?: FieldLabels,
): string {
  const refusedWrite = writeFailureKey(error);
  if (refusedWrite !== null) return t(refusedWrite);
  const detail =
    error instanceof ProblemError
      ? problemDetail(error.problem, t, { labels })
      : null;
  const sentence = error instanceof ProblemError ? error.sentence : undefined;
  const message = detail ?? sentence ?? fallback ?? t("common.errorNoCause");
  const reference = problemReferenceOf(error, t);
  return reference ? `${message} ${reference}` : message;
}

/** "Reference: <id>" for a failure the server stamped with its request id. */
export function problemReferenceOf(
  error: unknown,
  t: (key: MessageKey) => string,
): string | null {
  const reference =
    error instanceof ProblemError ? problemRequestId(error.problem) : null;
  return reference ? `${t("common.errorReference")}: ${reference}` : null;
}

// Its counterpart: writes a failure the reader is not shown to the console. A
// ProblemError is the server's own answer, and an outage is on its banner.
//
// The client's mutation-cache sink (app/queryclient.ts) calls it once for every
// mutation that rejects, even after the reader left. So a screen calls it only
// from a mutation that resolves on failure.
export function logUnexpectedError(error: unknown): void {
  if (!(error instanceof ProblemError || error instanceof ConnectivityError)) {
    console.error(error);
  }
}

/**
 * A failure in the catalog's own words with its request reference. Null where
 * only the server's text would say it, under a heading that names the failure.
 */
export function problemCatalogMessageOf(
  error: unknown,
  t: (key: MessageKey) => string,
): string | null {
  if (!(error instanceof ProblemError)) return null;
  const parts = [
    problemDetail(error.problem, t, { serverText: false }),
    problemReferenceOf(error, t),
  ].filter((part) => part !== null);
  return parts.length > 0 ? parts.join(" ") : null;
}

// The same per-field assertions read off a query/mutation failure, on the same
// terms as problemCodeOf. Only a ProblemError carries a server problem, so a
// network exception never claims field errors it doesn't have.
export function problemFieldErrorsOf(error: unknown): FieldProblem[] {
  return error instanceof ProblemError ? problemFieldErrors(error.problem) : [];
}

// Each field a refusal names, with its sentence opening a line and ending in a
// full stop, to sit under that field. The server writes a fragment.
export function problemFieldSentencesOf(
  error: unknown,
  locale: Locale,
  labels?: FieldLabels,
): ReadonlyMap<string, string> {
  return new Map(
    problemFieldErrorsOf(error).map((fault) => [
      fault.field,
      faultSentence(fault, locale, labels),
    ]),
  );
}

export type RefusalSentences = Readonly<{
  // The sentence for each field of the form the refusal names, by wire path,
  // for that field's `error` slot.
  byField: ReadonlyMap<string, string>;
  // What the foot of the form says: null once every fault stands beside a
  // field, and for no refusal at all.
  rest: string | null;
}>;

// A refusal split between a form's fields (those `labels` names) and its foot.
// `conflict` puts a 409 of its `code` ("conflict" by default) on one field.
export function refusalSentences(
  error: unknown,
  t: (key: MessageKey) => string,
  labels: FieldLabels,
  options: Readonly<{
    conflict?: Readonly<{ field: string; sentence: string; code?: string }>;
    fallback?: string;
  }> = {},
): RefusalSentences {
  const byField = new Map<string, string>();
  if (error === null || error === undefined) return { byField, rest: null };
  const { conflict, fallback } = options;
  if (conflict && problemCodeOf(error) === (conflict.code ?? CONFLICT)) {
    byField.set(conflict.field, conflict.sentence);
    return { byField, rest: null };
  }
  const locale = problemLocale(t);
  const faults = problemFieldErrorsOf(error);
  const unplaced = faults.filter(
    (fault) => !Object.hasOwn(labels, fault.field),
  );
  for (const fault of faults) {
    if (!byField.has(fault.field) && Object.hasOwn(labels, fault.field)) {
      byField.set(fault.field, faultSentence(fault, locale, labels));
    }
  }
  // One refusal with nothing beside a field keeps the problem's own words,
  // which a code the copy table knows can sharpen.
  if (byField.size === 0 && unplaced.length < 2) {
    return { byField, rest: problemMessageOf(error, t, fallback, labels) };
  }
  const rest = unplaced.map((fault) => faultSentence(fault, locale, labels));
  return { byField, rest: rest.length > 0 ? rest.join(" ") : null };
}

// The code of a 409 that says the value is already taken, naming no field.
const CONFLICT = "conflict";

// A 409 naming the If-Match precondition failure: the record changed under the
// caller since the form opened, which problemExistingId's duplicate is not.
export function isVersionSkew(problem: unknown): boolean {
  return problemCode(problem) === "version_skew";
}

// The same question, read off a query/mutation failure rather than a raw body,
// on the same terms as problemCodeOf. Only a ProblemError carries a server
// problem, so a dropped connection never reads as a concurrent edit. An
// instanceof-then-unwrap spelled by hand is one forgotten guard away from
// telling a reader somebody changed the record when the request never landed.
export function isVersionSkewOf(error: unknown): boolean {
  return error instanceof ProblemError && isVersionSkew(error.problem);
}

// A 403 whose code says an owner filter names someone the reader may not
// measure. A report the reader may not run at all has another code.
export function isOwnerNotMeasurable(problem: unknown): boolean {
  return problemCode(problem) === "owner_not_measurable";
}

// A 409 whose code names the "already decided" race. Another caller (or the
// same one, replayed) already approved or rejected this staged item before
// this request landed. Unlike version_skew, the row itself didn't change; the
// decision already happened. So the right response is to drop the stale
// pending row rather than offer a re-stage retry.
export function isAlreadyDecided(problem: unknown): boolean {
  return problemCode(problem) === "already_decided";
}

// A 409 whose code names the consent suppression gate: the send's recipients
// have no active `granted` contact_consent for the purpose it falls under
// (default-deny per purpose). Distinguished from RBAC (403) and
// validation (422) so the composer can point the user at the consent surface
// rather than showing a raw server detail.
export function isConsentNotGranted(problem: unknown): boolean {
  return problemCode(problem) === "consent_not_granted";
}

// A read whose surface shows some refusals as its own state, such as a not
// found page, names their statuses under this query `meta` key. The query
// failure sink then leaves them out of the console.
export const SHOWN_REFUSALS = "shownRefusals";

export function refusalShown(
  meta: Readonly<Record<string, unknown>> | undefined,
  error: unknown,
): boolean {
  const statuses = meta?.[SHOWN_REFUSALS];
  return Array.isArray(statuses) && statuses.includes(problemStatus(error));
}

// A read of a record or link that no retry can answer. The reader may see none
// (404, a row-scope miss too), it expired (410), or the id or token is invalid (422).
export function isGone(err: unknown): boolean {
  const status = problemStatus(err);
  return status === 404 || status === 410 || status === 422;
}

// Whether a read was refused for the reader: what it showed before is no
// longer theirs to see.
export function accessRefused(err: unknown): boolean {
  const status = problemStatus(err);
  return status === 401 || status === 403;
}

// The HTTP status of a thrown problem: the one its body states, else the one
// the response came with. 0 when nothing answered, as on a dropped connection.
export function problemStatus(err: unknown): number {
  if (!(err instanceof ProblemError)) return 0;
  const stated = isRecord(err.problem) ? err.problem.status : undefined;
  return typeof stated === "number" ? stated : (err.httpStatus ?? 0);
}

/**
 * Whether a request was refused for good: the server's own 4xx, other than a
 * timeout or a rate limit. A network failure, a 5xx, 408 or 429 may pass when
 * sent again. So may a proxy's refusal, except a 413: the same body is too large
 * again.
 */
export function refusedForGood(error: unknown): boolean {
  const status = problemStatus(error);
  if (status === 413) return true;
  if (!answeredByServer(error)) return false;
  return status >= 400 && status < 500 && status !== 408 && status !== 429;
}
