// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { markdownLines } from "../../design-system/markdown-text";
import { emailSummaryText } from "../../format/emailtext";
import { useT } from "../../i18n";
import { useActivity } from "../../lib/activityread";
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
  fallback?: string;
  className?: string;
}>) {
  const t = useT();
  const { data, isError, isFetching } = useActivity(id);
  if (!data || isError || isFetching || data.content_state === "withheld")
    return fallback ?? null;
  const body = displayedBody(data) ?? "";
  const subject = displayedSubject(data)?.trim();
  const excerpt =
    data.kind === "task"
      ? markdownLines(body).join(" ")
      : emailSummaryText(body, subject);
  const text = excerpt || subject;
  if (!text || text === title) return fallback ?? null;
  return (
    <span className={className}>
      {title && <strong>{t("home.source.task")} · </strong>}
      {text.length > 320 ? `${text.slice(0, 319)}…` : text}
    </span>
  );
}
