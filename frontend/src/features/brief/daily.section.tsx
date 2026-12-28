// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Heading } from "../../design-system/heading";
import { ArrowRight, ChevronDown, ChevronUp } from "../../design-system/icons";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { type SectionPage, useOpenSection } from "./daily.pages";
/** A section's head: its serif title on the double rule, and the way to all of it. */
export function SectionHead({
  id,
  title,
  more,
}: Readonly<{ id: string; title: string; more?: ReactNode }>) {
  return (
    <div className="daily-section-head">
      <Heading
        size="large"
        as="h2"
        id={id}
        className="daily-section-title t-editorial"
        tabIndex={-1}
      >
        {title}
      </Heading>
      {more}
    </div>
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
      className="link-button daily-arrow-link"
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
