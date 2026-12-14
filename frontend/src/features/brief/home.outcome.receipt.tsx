// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { WriteRefused } from "../../design-system/querystates";
import { useToast } from "../../design-system/toast";
import { formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { dealHref, whenText } from "../../lib/homedealrow";
import { labelFor } from "../../lib/labelfor";
import { useViewerZone } from "../../lib/viewerzone";
import { useUndoCallOutcome } from "./home.outcome.hooks";
import { OUTCOME_WORD } from "./home.outcome.words";
import { type LoggedOutcome, useLoggedOutcomes } from "./home.outcomelog";
import { leadHref } from "./homeleadrow";

/** The proposal to close a deal as lost, which nothing writes until it is confirmed. */
export function CloseAsk({
  name,
  reason,
  pending,
  error,
  onClose,
  onKeep,
}: Readonly<{
  name: string;
  reason: string;
  pending: boolean;
  error: unknown;
  onClose: () => void;
  onKeep: () => void;
}>) {
  const t = useT();
  return (
    <div className="home-outcome-form">
      <p>{t("home.outcome.closeAsk", { name, reason })}</p>
      {error ? (
        <WriteRefused titleKey="home.outcome.failed" error={error} />
      ) : null}
      <div className="home-outcome-actions">
        <Button variant="danger" pending={pending} onClick={onClose}>
          {t("home.outcome.close")}
        </Button>
        <Button variant="ghost" disabled={pending} onClick={onKeep}>
          {t("home.outcome.keep")}
        </Button>
      </div>
    </div>
  );
}

/**
 * Today's recorded outcomes: the newest with what happened next, the rest
 * behind one control. Each call has Undo, which takes that one back.
 */
export function HomeOutcomeLog() {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const entries = useLoggedOutcomes();
  const [open, setOpen] = useState(false);
  const [newest, ...earlier] = entries;
  if (!newest) return null;
  return (
    <section className="home-outcome-log" aria-label={t("home.outcome.logged")}>
      <OutcomeReceipt entry={newest} full />
      {earlier.length > 0 && (
        <button
          type="button"
          className="home-outcome-more link-button t-caption"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {plural("home.outcome.earlier", earlier.length, {
            count: formatNumber(earlier.length, locale),
          })}
        </button>
      )}
      {open && (
        <ul className="home-outcome-earlier">
          {earlier.map((entry) => (
            <li key={entry.call_id}>
              <OutcomeReceipt entry={entry} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

/** One recorded outcome with its Undo. `full` adds what the answer said about the next try. */
export function OutcomeReceipt({
  entry,
  full,
}: Readonly<{ entry: LoggedOutcome; full?: boolean }>) {
  const t = useT();
  const toast = useToast();
  const undo = useUndoCallOutcome();
  const outcome = t(labelFor(OUTCOME_WORD, entry.outcome));
  const name = entry.item_name;
  return (
    <div className="home-outcome-receipt">
      <p>
        {t("home.outcome.loggedLine", { outcome, name })}
        {full && <Extras entry={entry} />}
      </p>
      {entry.opened_deal_id ? (
        <AppLink
          className="home-outcome-tap"
          href={dealHref({ id: entry.opened_deal_id })}
        >
          {t("home.outcome.openedDeal")}
        </AppLink>
      ) : entry.outcome === "sent" ? null : (
        <Button
          variant="link"
          className="home-outcome-tap"
          pending={undo.isPending}
          aria-label={t("home.outcome.undoFor", { outcome, name })}
          onClick={() =>
            undo.mutate(entry.call_id, {
              onError: () =>
                toast.show(t("home.outcome.undoFailed"), { tone: "danger" }),
            })
          }
        >
          {t("home.outcome.undo")}
        </Button>
      )}
    </div>
  );
}

/** What the answer said about the next try of an unreached call. */
function Extras({ entry }: Readonly<{ entry: LoggedOutcome }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  if (entry.attempts === undefined) return null;
  const when = entry.next_at
    ? whenText(entry.next_at, entry.next_has_time ?? true, {
        t,
        locale,
        zone,
        now,
      })
    : undefined;
  return (
    <>
      {" "}
      {plural("home.outcome.tries", entry.attempts, {
        count: formatNumber(entry.attempts, locale),
      })}
      {entry.window_missed
        ? ` ${t("home.outcome.windowMissed")}`
        : when
          ? ` ${t("home.outcome.next", { when })}`
          : ""}
      {entry.propose_email && (
        <>
          {" "}
          {t("home.outcome.proposeEmail")}{" "}
          <AppLink
            className="home-outcome-tap"
            href={
              entry.item_kind === "lead"
                ? leadHref({ id: entry.item_id })
                : dealHref({ id: entry.item_id })
            }
          >
            {t("home.outcome.writeEmail")}
          </AppLink>
        </>
      )}
    </>
  );
}
