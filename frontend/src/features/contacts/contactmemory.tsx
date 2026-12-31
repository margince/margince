import { useMemo } from "react";
import type { components } from "../../api/schema";
import { useInteractionLabel } from "../../components/interactionchrome";
import { Button } from "../../design-system/atoms";
import { CallAction } from "../../design-system/callaction";
import { MessagesSquare } from "../../design-system/icons";
import {
  OverviewCard,
  OverviewList,
  OverviewRow,
} from "../../design-system/overviewcard";
import { useLocale, useT } from "../../i18n";
import {
  useActivityUnavailable,
  useReadableActivityList,
} from "../../lib/activityread";
import { omitted } from "../../lib/contact360";
import { useSourceOpener } from "../../lib/opensource";
import { useViewerZone } from "../../lib/viewerzone";
import { CardLink, rowPill } from "./contactcards";
import {
  callBackNumber,
  type MemoryRow,
  memoryRows,
} from "./contactmemory.rows";
import "./contact360.css";

// What was said: conversations as entities, condensed. The History tab stays
// the whole ledger, with its filters, faces and Reply. A summary never
// replaces the original, and a withheld activity never leaks through one.

export type Contact360 = components["schemas"]["Contact360"];

export type Activity = components["schemas"]["Activity"];

// The card is a glance read beside Commitments, so it draws the latest two
// and leaves the rest to Full history.
const GLANCE = 2;

export function ContactMemory({
  view,
  onOpenEmail,
  onFullHistory,
}: Readonly<{
  view: Contact360;
  onOpenEmail: (activityId: string) => void;
  onFullHistory: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const readable = useMemo(
    () =>
      (view.as_of ? (view.activities?.data ?? []) : [])
        .filter((row) => row.content_state === "available")
        .map((row) => row.id),
    [view.activities?.data, view.as_of],
  );
  useReadableActivityList(readable);
  // When a conversation happened is a fact about the record, so it reads in
  // the record's zone and two colleagues name the same day.
  const readerZone = useViewerZone();
  const interactionLabel = useInteractionLabel();
  const withheld =
    omitted(view, "activities") && omitted(view, "conversation_memory");
  const rows = withheld
    ? []
    : memoryRows(view, t, interactionLabel, locale, readerZone).slice(
        0,
        GLANCE,
      );
  return (
    <OverviewCard
      title={t("contact.card.said")}
      action={
        <CardLink onPress={onFullHistory}>
          {t("contact.card.fullHistory")}
        </CardLink>
      }
      glyph={MessagesSquare}
      empty={withheld ? t("state.withheld") : t("contact.card.saidEmpty")}
    >
      {rows.length > 0 && (
        <OverviewList>
          {rows.map((row) => (
            <MemoryEntry
              key={row.key}
              row={row}
              contact={view.contact}
              onOpenEmail={onOpenEmail}
            />
          ))}
        </OverviewList>
      )}
    </OverviewCard>
  );
}

function MemoryEntry({
  row,
  contact,
  onOpenEmail,
}: Readonly<{
  row: MemoryRow;
  contact: Contact360["contact"];
  onOpenEmail: (id: string) => void;
}>) {
  const t = useT();
  const openerFor = useSourceOpener(onOpenEmail);
  const unavailable = useActivityUnavailable(row.source?.id ?? undefined);
  if (unavailable) return null;
  const open = row.source ? openerFor(row.source) : undefined;
  // A message opens from its title, as every email row does. Any
  // other entry gets a View beside it, named for the row it opens.
  const email = row.kind === "email";
  const number = callBackNumber(row.kind, contact);
  const pill = rowPill(row);
  const verbs = [
    open && !email && (
      <Button
        key="view"
        variant="link"
        aria-haspopup="dialog"
        aria-label={t("contact.memory.viewEntry", {
          title: row.title,
        })}
        onClick={open}
      >
        {t("contact.memory.view")}
      </Button>
    ),
    number && (
      <CallAction
        key="call"
        appearance="button"
        label={t("record.verb.call")}
        number={number}
        record={{
          entityType: "contact",
          entityId: contact.id,
        }}
      />
    ),
  ].filter(Boolean);
  return (
    <OverviewRow
      key={row.key}
      title={
        open && email ? (
          <Button
            variant="link"
            align="start"
            className="pe-card-open"
            onClick={open}
          >
            {row.title}
          </Button>
        ) : (
          row.title
        )
      }
      sub={
        <>
          {row.sub}
          {row.context && (
            <>
              <br />
              <span>{row.context}</span>
            </>
          )}
        </>
      }
      right={
        verbs.length > 0 ? (
          <>
            {pill}
            {verbs}
          </>
        ) : (
          pill
        )
      }
    />
  );
}
