// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { activityTimeline } from "../design-system/activitytimeline";
import { ErrorLine } from "../design-system/errorline";
import { TimelineBody } from "../design-system/timelinetext";
import { useLocale, useT } from "../i18n";
import { useActivity } from "../lib/activityread";
import { useMe } from "../lib/session";

export function InquiryText({ id }: Readonly<{ id: string }>) {
  const query = useActivity(id);
  const me = useMe().data;
  const { locale } = useLocale();
  const t = useT();
  if (query.isError) return <ErrorLine error={query.error} />;
  if (query.isPending) return <p>{t("common.loading")}</p>;
  const activity = query.data;
  if (!activity || activity.content_state === "withheld")
    return <p>{t("activity.detail.withheldReason")}</p>;
  const [entry] = activityTimeline([activity], me?.user.id, undefined, {
    t,
    locale,
  });
  if (!entry) return <p>{t("activity.detail.withheldReason")}</p>;
  return (
    <>
      {entry.subject && <strong>{entry.subject}</strong>}
      <TimelineBody entry={entry} body={entry.body ?? ""} />
    </>
  );
}
