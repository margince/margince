// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Heading } from "../../design-system/heading";
import { ArrowRight } from "../../design-system/icons";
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
        className="daily-section-title"
        tabIndex={-1}
      >
        {title}
      </Heading>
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
