import type { components } from "../../api/schema";
import { LIFECYCLE_LABELS } from "../../components/companylookups";
import type { OverdueReading } from "../../components/financesummary";
import type { FocusSignal } from "../../design-system/focuscard";
import { formatMoneyCompact } from "../../format/format";
import type { Locale, Translator } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { Company360 } from "../../lib/company360";
import { labelFor } from "../../lib/labelfor";
import { problemCodeOf } from "../../lib/problem";

type FinanceSummary = components["schemas"]["CompanyFinanceSummary"];

// The caveat on a figure that is shown but is not current, and undefined when
// it needs none. Stale, error and syncing say different things about whether
// anything is broken, so they never fold into one.
function staleDetailKey(
  state?: components["schemas"]["FinanceSummaryState"],
): MessageKey | undefined {
  switch (state) {
    case "stale":
      // Beside a figure the caveat qualifies the figure (the last good one,
      // which may have moved since). The empty slot says it of the connection.
      return "co.strip.fin.notCurrent";
    case "error":
      return "co.strip.fin.errorFigure";
    case "syncing":
      // The first pass has not finished, so what is shown may be partial.
      return "co.strip.fin.syncing";
    default:
      return undefined;
  }
}

// The slot when there is no figure: the word it stands on and the reason under
// it. They are decided together, because each reason belongs in a different
// one of the two. A refusal and a read in flight are facts about the request
// and are the reading. A broken source explains itself underneath.
function financeAbsence({
  pending,
  withheld,
  failed,
  state,
  lifecycle,
}: Readonly<{
  pending: boolean;
  withheld: boolean;
  failed: boolean;
  state?: components["schemas"]["FinanceSummaryState"];
  lifecycle: StripLifecycle;
}>): Readonly<{ value: MessageKey; detail?: MessageKey }> {
  if (pending) {
    return { value: "co.strip.fin.loading" };
  }
  // Before any state is read: with no answer there is no state, and guessing
  // one from its absence is how a denial became setup advice.
  if (withheld) {
    return { value: "record.notShown" };
  }
  if (failed) {
    return { value: "co.strip.fin.error", detail: "co.strip.fin.errorWhy" };
  }
  if (state === "connected") {
    // A live, mapped source that produced no figure: nothing is broken and
    // nothing to set up, because we have never billed them. The account's own
    // stage under the word keeps it apart from one that never bought. It is
    // read rather than assumed, since a former customer comes down here too.
    return {
      value: "co.strip.fin.neverInvoiced",
      detail: labelFor(LIFECYCLE_LABELS, lifecycle),
    };
  }
  return { value: "co.strip.fin.noFigure", detail: noFigureReason(state) };
}

// Why the source produced no figure. Naming the wrong state sends the reader
// to set up a connection they already have.
function noFigureReason(
  state?: components["schemas"]["FinanceSummaryState"],
): MessageKey {
  switch (state) {
    case "unmapped":
      return "co.strip.fin.unmapped";
    case "syncing":
      return "co.strip.fin.syncing";
    case "stale":
      return "co.strip.fin.staleFigure";
    case "error":
      return "co.strip.fin.errorFigure";
    default:
      // no_connection, and the read that never answered: both mean there is no
      // source, the one case the setup advice fits.
      return "co.strip.fin.noConnection";
  }
}

type StripLifecycle = NonNullable<
  Company360["state_strip"]
>["account"]["status"];

// The stages whose page leads with a money figure are every account we bill
// and a former customer. The trailing year is a fact about invoices.
// This is narrower than `hasFinance` (companyfinance.tsx), a different rule.
// That one asks whether an account could ever have been billed. It says yes
// for an unknown or disqualified stage, so the Finance tab hides no money.
const INVOICEABLE: ReadonlySet<StripLifecycle> = new Set<StripLifecycle>([
  "onboarding",
  "live",
  "customer",
  "former_customer",
]);

/** The finance summary read as the money signal takes it. */
export type FinanceRead = Readonly<{
  data?: FinanceSummary;
  isPending: boolean;
  isError: boolean;
  error: unknown;
}>;

/**
 * The money signal: what this account has been invoiced over the trailing
 * year, with what it owes past due under it. The Finance tab holds the
 * detail; open balance and the payment-habit median are not here.
 *
 * One label on every branch, because a slot whose label moves is read twice.
 * "Not invoiced" under a twelve-month label is still true: nothing was
 * invoiced in any window.
 */
export function moneySignal(
  { data, isPending, isError, error }: FinanceRead,
  overdue: OverdueReading | null,
  lifecycle: StripLifecycle,
  { t, locale }: Readonly<{ t: Translator; locale: Locale }>,
): FocusSignal {
  const base = { key: "revenue", label: t("co.strip.netInvoiced") };
  // Never invoiced is a fact about the account, and it outranks every state of
  // the finance connection. A prospect on an install with no accounting must
  // not be told to connect one.
  if (!INVOICEABLE.has(lifecycle)) {
    return {
      ...base,
      value: t("co.strip.fin.neverInvoiced"),
      absent: true,
      detail: t(labelFor(LIFECYCLE_LABELS, lifecycle)),
    };
  }
  // A refusal is not a failure. The account itself was read, so a not-found
  // on its money is this reader's row scope. The server answers it as a 404
  // so that nobody learns what lies beyond it.
  const code = isError ? problemCodeOf(error) : undefined;
  const withheld = code === "permission_denied" || code === "not_found";
  const owed = overduePhrase(overdue, { t, locale });
  const amount = data?.net_invoiced;
  // No figure is not €0, and the reasons there is none are not one reason.
  if (!amount || amount.amount_minor == null || !amount.currency) {
    const absence = financeAbsence({
      pending: isPending,
      withheld,
      failed: isError && !withheld,
      state: data?.state,
      lifecycle,
    });
    return {
      ...base,
      value: t(absence.value),
      absent: true,
      detail: owed ?? (absence.detail ? t(absence.detail) : undefined),
      tone: owed ? "danger" : undefined,
    };
  }
  return {
    ...base,
    value: formatMoneyCompact(amount.amount_minor, amount.currency, locale),
    // What is owed past due first, then what qualifies the figure itself.
    detail: owed ?? figureDetail(data, { t, locale }),
    tone: owed ? "danger" : undefined,
  };
}

// What overdue money the account holds, as the line under the year's figure.
function overduePhrase(
  overdue: OverdueReading | null,
  { t, locale }: Readonly<{ t: Translator; locale: Locale }>,
): string | undefined {
  return overdue
    ? t("co.overdue.amountOnly", {
        amount: formatMoneyCompact(
          overdue.amountMinor,
          overdue.currency,
          locale,
        ),
      })
    : undefined;
}

// The line under a real figure, in the order a reader needs it. First the
// caveat on a figure that is not current, then the lifetime total, then the provider.
function figureDetail(
  data: FinanceSummary | undefined,
  { t, locale }: Readonly<{ t: Translator; locale: Locale }>,
): string | undefined {
  const caveat = staleDetailKey(data?.state);
  if (caveat) {
    return t(caveat);
  }
  return (
    moneyPhrase(
      "co.strip.lifetimeOf",
      data?.net_invoiced_lifetime,
      locale,
      t,
    ) ||
    data?.provider ||
    undefined
  );
}

// One money figure as a phrase for the detail line, or nothing. Both halves
// are required and neither absence has a substitute. A figure with no currency
// cannot be rendered. A zero the server did not send would say the account
// owes us nothing, when in fact nobody has told us.
function moneyPhrase(
  key: "co.strip.lifetimeOf",
  amount:
    | { amount_minor?: number | null; currency?: string | null }
    | undefined,
  locale: Locale,
  t: Translator,
): string | undefined {
  return amount?.amount_minor != null && amount.currency
    ? t(key, {
        amount: formatMoneyCompact(
          amount.amount_minor,
          amount.currency,
          locale,
        ),
      })
    : undefined;
}
