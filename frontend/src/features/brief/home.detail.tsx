// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { ActionGlyph } from "../../design-system/actionicons";
import { AppLink } from "../../design-system/applink";
import { Heading } from "../../design-system/heading";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { recordRoute } from "../../lib/entity";
import {
  colleagueNotes,
  dueText,
  sourceText,
  stateWord,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  type RecordFocusCardProps,
  useRecordFocusCard,
} from "../../lib/recordfocuscard";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { notRightNote } from "./home.notright";

/**
 * A waiting or scheduled deal, read only, in the drawer's panel. It shows why
 * the deal waits and the source behind that. It holds no button that changes
 * the deal, so nothing on it can be acted on by mistake.
 */
export function HomeDealDetail({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(0);
  const words = { t, locale, zone, now };
  const source = sourceText(row, words);
  const due = dueText(row, words);
  const notes = colleagueNotes(row, words);
  const refused = notRightNote(row, t);
  const cited = row.source.ref
    ? subjectHref({ subject: row.source.ref })
    : undefined;
  return (
    <div className="home-detail">
      <div className="home-detail-meta">
        <span className="home-focus-who">
          <span className="home-chip" data-mark={row.state}>
            {stateWord(row.state, t)}
          </span>
          {row.company?.name}
        </span>
      </div>
      <div className="home-focus-title">
        <Heading size="large" as="h2" tabIndex={-1}>
          {row.name}
        </Heading>
      </div>
      <p className="home-detail-say">{row.sentence.text}</p>
      {refused && <p className="home-held-note">{refused}</p>}
      <dl className="home-detail-facts">
        {due && (
          <>
            <dt>{t("home.detail.next")}</dt>
            <dd>{due}</dd>
          </>
        )}
        {source && (
          <>
            <dt>{t("home.detail.source")}</dt>
            <dd>{cited ? <AppLink href={cited}>{source}</AppLink> : source}</dd>
          </>
        )}
        {notes.length > 0 && (
          <>
            <dt>{t("home.detail.colleagues")}</dt>
            {notes.map((note) => (
              <dd key={note.text}>{note.text}</dd>
            ))}
          </>
        )}
        <SentenceMadeBy row={row} />
      </dl>
      <OpenRecordLink type="deal" id={row.id} />
      <RecordFocusSlot kind="deal" id={row.id} />
    </div>
  );
}

type RecordType = components["schemas"]["AttentionSubject"]["type"];
type WorklistItem = components["schemas"]["WorklistItem"];

/** The record's own Focus card under the pane's head, read once the pane opens. */
export function RecordFocusSlot(props: RecordFocusCardProps) {
  return useRecordFocusCard()?.(props) ?? null;
}

export function taskFocusOf(
  item: WorklistItem,
): RecordFocusCardProps | undefined {
  const { subject } = item;
  if (subject?.type === "deal") return { kind: "deal", id: subject.id };
  const contact =
    item.contact?.id ?? (subject?.type === "contact" ? subject.id : undefined);
  if (contact) return { kind: "contact", id: contact };
  return subject?.type === "lead"
    ? { kind: "lead", id: subject.id }
    : undefined;
}

const OPEN_WORD: Partial<Record<RecordType, MessageKey>> = {
  deal: "notifications.action.openDeal",
  lead: "notifications.action.openLead",
  contact: "notifications.action.openContact",
  company: "notifications.action.openCompany",
  project: "notifications.action.openProject",
};

export function OpenRecordLink({
  type,
  id,
}: Readonly<{ type: RecordType; id: string }>) {
  const t = useT();
  const word = OPEN_WORD[type];
  const route = recordRoute(type, id);
  if (!word || !route) return null;
  return (
    <AppLink className="link-button home-open-record" href={routeHash(route)}>
      {t(word)}
      <ActionGlyph action="open" />
    </AppLink>
  );
}

/** Who wrote the row's sentence and when, as the last fact of a detail list. */
export function SentenceMadeBy({ row }: Readonly<{ row: HomeDealRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return (
    <>
      <dt>{t("home.detail.madeBy")}</dt>
      <dd>
        {t(
          row.sentence.made_by === "model"
            ? "home.detail.madeByModel"
            : "home.detail.madeByRule",
          { when: formatDateTime(row.sentence.made_at, locale, zone) },
        )}
      </dd>
    </>
  );
}
