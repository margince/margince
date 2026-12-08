// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArrowRight } from "lucide-react";
import { type ReactNode, useId, useState } from "react";
import { useT } from "../i18n";
import { Badge } from "./atoms";
import type { FocusEvidence } from "./focuscard.steps";
import { useLineClamped } from "./lineclamp";
import { useTooltip } from "./tooltip";
import "./focuscard.css";

// One quoted message: who and when as its byline, then its words. The byline
// is the way in, so the block has one door and no link of its own.
export function EvidenceLine({ evidence }: Readonly<{ evidence: FocusEvidence }>) {
  const t = useT();
  return (
    <div
      className="focus-card-evidence"
      data-quoted={evidence.quote ? "" : undefined}
    >
      <p className="focus-card-evidence-head">
        {evidence.byMargince && (
          <Badge job="category" tone="ai">
            {t("agentJob.margince")}
          </Badge>
        )}
        {evidence.onOpen ? (
          <EvidenceOpen
            onOpen={evidence.onOpen}
            label={evidence.openLabel ?? t("standing.latest.open")}
          >
            {evidence.head}
          </EvidenceOpen>
        ) : (
          evidence.head
        )}
      </p>
      {evidence.quote ? (
        <ClampedText text={evidence.quote} className="focus-card-quote" />
      ) : null}
    </div>
  );
}

// The byline as a button, its verb said on hover and focus.
function EvidenceOpen({
  onOpen,
  label,
  children,
}: Readonly<{ onOpen: () => void; label: string; children?: ReactNode }>) {
  const { ref, trigger, tip } = useTooltip<HTMLButtonElement>(label);
  return (
    <button
      ref={ref}
      type="button"
      className="focus-card-evidence-open"
      onClick={onOpen}
      {...trigger}
    >
      {children ?? label}
      <ArrowRight aria-hidden="true" />
      {tip}
    </button>
  );
}

/**
 * Text held to two lines until asked. The whole text stays in the page: the
 * clamp only shortens it, and Show more shows only when the clamp hides
 * something.
 */
export function ClampedText({
  text,
  className,
}: Readonly<{ text: string; className: string }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const [setBox, clipped] = useLineClamped(open, text);
  const textId = useId();
  const toggle = (clipped || open) && (
    <button
      type="button"
      className="link-button clamped-text-toggle"
      aria-expanded={open}
      aria-controls={textId}
      onClick={() => setOpen(!open)}
    >
      {t(open ? "standing.noteLess" : "standing.noteMore")}
    </button>
  );
  return (
    <>
      <p
        ref={setBox}
        id={textId}
        className={`clamped-text ${className}`}
        data-clamped={open ? undefined : ""}
      >
        {text}
      </p>
      {toggle}
    </>
  );
}

