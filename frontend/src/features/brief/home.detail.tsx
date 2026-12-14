// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { AppLink } from "../../design-system/applink";
import { Modal } from "../../design-system/atoms";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { formatDateTime } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import {
  colleagueNotes,
  dueText,
  sourceText,
  stateWord,
} from "../../lib/homedealrow";
import type { HomeDealRow } from "../../lib/homedeals";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import { notRightNote } from "./home.notright";

/**
 * A waiting or scheduled deal, read only. It shows why the deal waits and the
 * source behind that. It holds no button that changes the deal, so nothing on
 * it can be acted on by mistake.
 */
export function HomeDealDetail({
  row,
  onClose,
}: Readonly<{ row: HomeDealRow; onClose: () => void }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(0);
  const titleId = useId();
  const words = { t, locale, zone, now };
  const source = sourceText(row, words);
  const due = dueText(row, words);
  const notes = colleagueNotes(row, words);
  const refused = notRightNote(row, t);
  const cited = row.source.ref
    ? subjectHref({ subject: row.source.ref })
    : undefined;
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="drawer" fit>
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2">
          {row.name}
        </Heading>
        <p className="t-caption">
          {[row.company?.name, stateWord(row.state, t)]
            .filter(Boolean)
            .join(" · ")}
        </p>
      </DrawerHead>
      <DrawerBody className="home-detail">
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
              <dd>
                {cited ? <AppLink href={cited}>{source}</AppLink> : source}
              </dd>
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
          <dt>{t("home.detail.madeBy")}</dt>
          <dd>
            {t(
              row.sentence.made_by === "model"
                ? "home.detail.madeByModel"
                : "home.detail.madeByRule",
              { when: formatDateTime(row.sentence.made_at, locale, zone) },
            )}
          </dd>
        </dl>
      </DrawerBody>
    </Modal>
  );
}
