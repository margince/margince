import { Fragment } from "react";
import { EntityRef } from "../../components/entityref";
import { Badge } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import { EmailReference } from "../../design-system/emailreference";
import { formatActivityWhen } from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useViewerZone } from "../../lib/viewerzone";
import type { HeldThread } from "./held-threads";
import "./held-threads.css";

// Why a thread is held, in the reader's words. A kind absent from the map is
// one the server learned to say and this screen has not.
export const kindLabel: Record<string, MessageKey> = {
  legal: "heldThreads.kind.legal",
  financial_corporate: "heldThreads.kind.financialCorporate",
  personnel: "heldThreads.kind.personnel",
  personal: "heldThreads.kind.personal",
  security_incident: "heldThreads.kind.securityIncident",
  explicitly_confidential: "heldThreads.kind.explicitlyConfidential",
};

/** When the thread's message arrived, in the reader's zone. */
export function ArrivedAt({ row }: Readonly<{ row: HeldThread }>) {
  const zone = useViewerZone();
  const { locale } = useLocale();
  if (!row.occurred_at) {
    return "—";
  }
  return formatActivityWhen(
    row.occurred_at,
    row.occurred_precision ?? "instant",
    locale,
    zone,
  );
}

// Why this thread is held: the classifier's conclusion, or the fact that it has
// not reached one yet.
//
// Pending is drawn as its own badge rather than as a missing kind. During an
// outage every new thread is pending. A column of blanks would read as a
// classifier that judged nothing, not one that has not answered.
export function WhyCell({ row }: Readonly<{ row: HeldThread }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const asked = plural("heldThreads.attempts", row.attempts, {
    count: formatNumber(row.attempts, locale),
  });
  if (row.pending) {
    return (
      <CellStack>
        {/* `info`: pending below the ceiling is ordinary latency, which the
            stalled-backlog callout above already refuses to cry wolf about. */}
        <Badge job="status" tone="info">
          {t("heldThreads.pending")}
        </Badge>
        <span className="t-caption">{asked}</span>
      </CellStack>
    );
  }
  if (row.status === "unsure") {
    return (
      <CellStack>
        <Badge job="status">{t("heldThreads.kind.unsure")}</Badge>
        <span className="t-caption">{asked}</span>
      </CellStack>
    );
  }
  const kindKey = row.kind ? kindLabel[row.kind] : undefined;
  return <Badge job="category">{t(kindKey ?? "heldThreads.kind.other")}</Badge>;
}

// A held thread's subject as a citation, with no date beside the Arrived column.
// `activity_id` is gated, so an existing message without one is withheld.
export function ThreadSubject({
  row,
  onOpen,
}: Readonly<{ row: HeldThread; onOpen: (activityId: string) => void }>) {
  const activityId = row.activity_id;
  return (
    <EmailReference
      subject={row.subject}
      withheld={!activityId}
      onOpen={activityId ? () => onOpen(activityId) : undefined}
    />
  );
}

// Who the thread is with, so a reader can tell one held thread from another.
// Beside the subject it is one line cut short; folded, a line of its own.
export function ThreadParticipants({
  row,
  beside = false,
}: Readonly<{ row: HeldThread; beside?: boolean }>) {
  const plural = usePlural();
  const { locale } = useLocale();
  const shown = row.participants ?? [];
  if (shown.length === 0) {
    return null;
  }
  const more = (row.participant_count ?? shown.length) - shown.length;
  return (
    <span
      className={
        beside ? "t-caption held-threads-parties" : "held-threads-parties-all"
      }
    >
      <span className="held-threads-parties-list">
        {shown.map((party, at) => (
          <Fragment key={party.address}>
            {at > 0 && " "}
            <span className="held-threads-party">
              {party.contact_id ? (
                <EntityRef
                  kind="contact"
                  id={party.contact_id}
                  name={party.address}
                />
              ) : (
                party.address
              )}
              {at < shown.length - 1 && ","}
            </span>
          </Fragment>
        ))}
      </span>
      {more > 0 && (
        <span className="held-threads-parties-more">
          {plural("heldThreads.moreParticipants", more, {
            count: formatNumber(more, locale),
          })}
        </span>
      )}
    </span>
  );
}
