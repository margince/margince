// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Heading } from "../../design-system/heading";
import { Voice } from "../../design-system/voice";
import { VoiceBlock } from "../../design-system/voiceblock";
import { useNow } from "../../format/now";
import { useLocale, useT } from "../../i18n";
import { colleagueNotes, dealStateWord } from "../../lib/homedealrow";
import { useViewerZone } from "../../lib/viewerzone";
import type { LiveEntry, Pinned } from "./home.pinned";
import { leadSentence } from "./homeleadrow";

/**
 * The buyer of a call or a draft whose row was settled elsewhere meanwhile. It
 * keeps the name and the request the seller started on, and says what the row
 * reads now.
 */
export function HomePinnedFocus({
  pinned,
  live,
}: Readonly<{ pinned: Pinned; live: LiveEntry }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const now = useNow(60_000);
  const reads =
    live?.kind === "deal"
      ? live.deal.sentence.text || dealStateWord(live.deal, t)
      : live && leadSentence(live.lead, t);
  const notes =
    live?.kind === "deal"
      ? colleagueNotes(live.deal, { t, locale, zone, now })
      : [];
  return (
    <>
      <div className="home-focus-meta">
        <span className="home-focus-who">{pinned.contact}</span>
      </div>
      <VoiceBlock
        label={
          <Heading size="large" as="h2" tabIndex={-1}>
            {pinned.target.name}
          </Heading>
        }
      >
        <Voice kind="insight">{pinned.said}</Voice>
      </VoiceBlock>
      <div className="home-focus-go" role="status">
        <p className="home-row-held">
          {reads
            ? t("home.pinned.changed", { now: reads })
            : t("home.pinned.gone")}
        </p>
        {notes.map((note) => (
          <p key={note.text} className="t-caption">
            {note.text}
          </p>
        ))}
      </div>
    </>
  );
}
