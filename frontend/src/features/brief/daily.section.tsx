// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Heading } from "../../design-system/heading";
import { ArrowRight, ChevronDown, ChevronUp } from "../../design-system/icons";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { DailyPlate } from "./daily.art";
import { type SectionPage, useOpenSection } from "./daily.pages";
import type { Scene } from "./daily.scenes";

/** A section's head: its serif title on the rule, one quiet figure, the way to all of it. */
export function SectionHead({
  id,
  title,
  note,
  more,
  column = false,
  as = "h2",
}: Readonly<{
  /** `h3` for a list under a page's own opening. */
  as?: "h2" | "h3";
  id: string;
  title: string;
  /** A figure about the section, before the way on. */
  note?: ReactNode;
  more?: ReactNode;
  /** One of several columns in a row, whose title is a step smaller. */
  column?: boolean;
}>) {
  return (
    <div className="daily-section-head" data-column={column || undefined}>
      <Heading
        size="large"
        as={as}
        id={id}
        className="daily-section-title"
        tabIndex={-1}
      >
        {title}
      </Heading>
      {note && <span className="daily-section-note t-num">{note}</span>}
      {more}
    </div>
  );
}

/** A front-page section's way on to its own page of the paper. */
export function SeeSection({
  page,
  label,
}: Readonly<{ page: SectionPage; label: string }>) {
  const openSection = useOpenSection();
  return (
    <button
      type="button"
      className="link-button daily-arrow-link"
      onClick={() => openSection(page)}
    >
      {label}
      <ArrowRight aria-hidden="true" />
    </button>
  );
}

/** "Show N more" under a list cut short, and "Show less" once it is whole. */
export function ShowMore({
  hidden,
  open,
  controls,
  onToggle,
}: Readonly<{
  /** How many rows wait behind it; none draws nothing. */
  hidden: number;
  open: boolean;
  controls?: string;
  onToggle: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  if (hidden <= 0) return null;
  return (
    <button
      type="button"
      className="link-button daily-arrow-link daily-show-more"
      aria-expanded={open}
      aria-controls={controls}
      onClick={onToggle}
    >
      {open
        ? t("daily.upNext.less")
        : plural("daily.upNext.more", hidden, {
            count: formatNumber(hidden, locale),
          })}
      {open ? (
        <ChevronUp aria-hidden="true" />
      ) : (
        <ChevronDown aria-hidden="true" />
      )}
    </button>
  );
}

/** A section page's opening: where things stand in one sentence, and an engraving. */
export function PageOpening({
  id,
  title,
  note,
  scene,
}: Readonly<{
  id: string;
  title: string;
  note?: string;
  scene: Scene;
}>) {
  return (
    <div className="daily-opening">
      <DailyPlate scene={scene} />
      <Heading
        size="large"
        as="h2"
        id={id}
        className="daily-lead-title"
        tabIndex={-1}
      >
        {title}
      </Heading>
      {note && <p className="daily-opening-note">{note}</p>}
    </div>
  );
}
