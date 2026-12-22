// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Whose mailbox holds a withheld email, and the one button that asks them to
// share it. The email drawer draws this under its access line, and every
// surface that opens that drawer gets it from there.
//
// The server decides every state. This file only words them, and never says
// why a mailbox holds the email.

import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useToast } from "../../design-system/toast";
import { formatDate } from "../../format/format.dates";
import { listFormat } from "../../format/formatters";
import { useLocale, useT } from "../../i18n";
import { problemMessageOf } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { type EmailHolder, useMailShareRequest } from "./mailshareapi";

function HolderLine({ holder }: Readonly<{ holder: EmailHolder }>) {
  const t = useT();
  const name = holder.name ?? "";
  if (holder.kind === "shared_mailbox") {
    return <>{t("email.withheld.holderShared", { name })}</>;
  }
  if (!holder.name) {
    return (
      <>
        {t(
          holder.left
            ? "email.withheld.holderUnnamedLeft"
            : "email.withheld.holderUnnamed",
        )}
      </>
    );
  }
  return (
    <>
      {t(holder.left ? "email.withheld.holderLeft" : "email.withheld.holder", {
        name,
      })}
    </>
  );
}

function Remark({ holder }: Readonly<{ holder: EmailHolder }>) {
  const t = useT();
  if (holder.kind === "shared_mailbox") {
    return <span>{t("email.withheld.sharedMailboxNoAsk")}</span>;
  }
  if (holder.request === "declined") {
    return (
      <span>
        {t("email.withheld.declined", {
          name: holder.name ?? t("email.withheld.aColleague"),
        })}
      </span>
    );
  }
  if (holder.ask_goes_to === "nobody" && holder.left) {
    return <span>{t("email.withheld.nobodyTookOver")}</span>;
  }
  if (holder.ask_goes_to === "stand_in" && holder.request === "none") {
    return <span>{t("email.withheld.standIn")}</span>;
  }
  return null;
}

/**
 * The holder lines of a withheld email and the ask under them. One press asks
 * every holder who can be asked; one withdraw takes the caller's name off all
 * of their open asks.
 */
export function WithheldHolders({
  activityId,
  holders,
}: Readonly<{ activityId: string; holders: readonly EmailHolder[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const toast = useToast();
  const { ask, withdraw } = useMailShareRequest();
  if (holders.length === 0) {
    return null;
  }
  const variables = { activityId };
  const askable = holders.filter((holder) => holder.can_ask);
  const asked = holders.filter((holder) => holder.request === "asked");
  const askedAt = asked.find((holder) => holder.asked_at)?.asked_at;
  const direct = askable
    .filter((holder) => holder.ask_goes_to === "holder")
    .map((holder) => holder.name ?? t("email.withheld.aColleague"));
  const failure = ask.error ?? withdraw.error;
  return (
    <div className="emailaccess__holders">
      {holders.map((holder) => (
        <p
          key={`${holder.kind}:${holder.name ?? "unnamed"}:${holder.left}`}
          className="t-caption emailaccess__holder"
        >
          <HolderLine holder={holder} /> <Remark holder={holder} />
        </p>
      ))}
      {askable.length > 0 && (
        <Button
          variant="link"
          pending={ask.isPending}
          onClick={() =>
            ask.mutate(variables, {
              onSuccess: () => toast.show(t("email.withheld.sent")),
            })
          }
        >
          {direct.length > 0
            ? t("email.withheld.ask", {
                names: listFormat(locale, { type: "conjunction" }).format(
                  direct,
                ),
              })
            : t("email.withheld.askStandIn")}
        </Button>
      )}
      {asked.length > 0 && (
        <span className="emailaccess__asked">
          {askedAt && (
            <span className="t-caption">
              {t("email.withheld.asked", {
                date: formatDate(askedAt, locale, zone),
              })}
            </span>
          )}
          <Button
            variant="link"
            pending={withdraw.isPending}
            onClick={() =>
              withdraw.mutate(variables, {
                onSuccess: () => toast.show(t("email.withheld.withdrawn")),
              })
            }
          >
            {t("email.withheld.withdraw")}
          </Button>
        </span>
      )}
      {failure && <ErrorLine inline>{problemMessageOf(failure, t)}</ErrorLine>}
    </div>
  );
}
