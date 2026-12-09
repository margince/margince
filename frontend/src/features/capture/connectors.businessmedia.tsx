// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { mostSpecificFirst, RecordLinks } from "../../components/recordlinks";
import { useT } from "../../i18n";
import { useActivity } from "../../lib/activityread";

/** Under an account's row: how many files its messages lost because their
 *  download failed, and where the latest such message is filed. */
export function FailedMediaNote({
  sentence,
  latest,
}: Readonly<{
  /** The count, as `mediaFailureReason` words it; null draws nothing. */
  sentence: string | null;
  /** The message that most recently lost a file. */
  latest?: string | null;
}>) {
  if (sentence === null) return null;
  return (
    <p className="t-caption">
      {sentence}
      {latest && <LatestMessageRecord activityId={latest} />}
    </p>
  );
}

/** The record the message is filed on, linked, so the admin opens its History
 *  and finds the message there. The message is read under the reader's own
 *  access, so one they may not read shows no link. */
function LatestMessageRecord({ activityId }: Readonly<{ activityId: string }>) {
  const t = useT();
  const message = useActivity(activityId);
  const record = mostSpecificFirst(message.data?.links ?? []).slice(0, 1);
  if (record.length === 0) return null;
  return (
    <>
      {" "}
      {t("connectors.business.mediaFailedLatest")}{" "}
      <RecordLinks links={record} />.
    </>
  );
}
