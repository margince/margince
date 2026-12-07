// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { RECORD_CHIP_ICONS } from "../../components/recordlinks";
import { RecordCard } from "../../design-system/recordcard";
import { StatusBadge } from "../../design-system/statusbadge";
import { useLocale, usePlural, useT } from "../../i18n";
import {
  describeHit,
  type HitClock,
  type HitDescription,
} from "../../lib/searchstanding";
import { useViewerZone } from "../../lib/viewerzone";

type SearchResult = components["schemas"]["SearchResult"];

/**
 * A deal, with the stage, amount and close date the hit's standing carries, in
 * the same words the palette gives them. `marks` are the hit's own badges.
 */
export function DealHit({
  hit,
  href,
  marks,
  clock,
}: Readonly<{
  hit: SearchResult;
  href: string;
  marks: ReactNode[];
  clock: HitClock;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const { subtitle, status } = describeHit(hit, hit.snippet ?? undefined, {
    t,
    plural,
    locale,
    zone,
    ...clock,
  });
  return (
    <li className="search-hit">
      <RecordCard
        kind="deal"
        icon={RECORD_CHIP_ICONS.deal}
        name={hit.title ?? hit.id}
        identity={hit.id}
        href={href}
        position={hitFacts(status, [subtitle], marks)}
      />
    </li>
  );
}

/**
 * The row under a hit's name: its status, its lines, then its own badges.
 * Undefined when it has none, so the card draws no empty row.
 */
export function hitFacts(
  status: HitDescription["status"],
  lines: readonly (string | undefined)[],
  marks: ReactNode[],
): ReactNode {
  const said = lines.filter((line): line is string => Boolean(line));
  if (!status && said.length === 0 && marks.length === 0) return undefined;
  return (
    <span className="search-hit-marks">
      {status && (
        <StatusBadge kind={status.kind} label={status.label} dot={status.dot} />
      )}
      {said.map((line) => (
        <span key={line}>{line}</span>
      ))}
      {marks}
    </span>
  );
}
