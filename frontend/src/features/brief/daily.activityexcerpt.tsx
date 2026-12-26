// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useRef, useState } from "react";
import { markdownLines } from "../../design-system/markdown-text";
import { emailSummaryText } from "../../format/emailtext";
import { useT } from "../../i18n";
import { useActivity } from "../../lib/activityread";
import { graphemes } from "../../lib/charactercount";
import { displayedBody, displayedSubject } from "../../lib/systemdisplay";

// Opening the full reader can request a translation. Cards need only the saved words.
export function ActivityExcerpt({
  id,
  title,
  fallback,
  className,
}: Readonly<{
  id: string;
  title?: string;
  /** What stands here until the words are read, or when there are none to show. */
  fallback?: ReactNode;
  className?: string;
}>) {
  const t = useT();
  const { data } = useActivity(id);
  if (!data || data.content_state === "withheld") return fallback ?? null;
  const body = data.web_form?.message?.trim() || displayedBody(data) || "";
  const subject = displayedSubject(data)?.trim();
  const excerpt =
    data.kind === "task"
      ? markdownLines(body).join(" ")
      : emailSummaryText(body, subject);
  const text = excerpt || subject;
  if (!text || text === title) return fallback ?? null;
  const limit = 320;
  const points = graphemes(text);
  return (
    <span className={className}>
      {title && <strong>{t("home.source.task")} · </strong>}
      {points.length > limit ? `${points.slice(0, limit - 1).join("")}…` : text}
    </span>
  );
}

// A long Leads page must not fetch every message when it opens.
export function VisibleExcerpt({
  id,
  fallback,
}: {
  id: string;
  fallback: ReactNode;
}) {
  const anchor = useRef<HTMLSpanElement>(null);
  const [shown, setShown] = useState(
    typeof IntersectionObserver === "undefined",
  );
  useEffect(() => {
    if (shown || !anchor.current) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) setShown(true);
      },
      { rootMargin: "240px" },
    );
    observer.observe(anchor.current);
    return () => observer.disconnect();
  }, [shown]);
  return shown ? (
    <ActivityExcerpt id={id} fallback={fallback} />
  ) : (
    <span ref={anchor}>{fallback}</span>
  );
}
