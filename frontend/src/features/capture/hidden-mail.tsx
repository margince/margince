// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Button, EmptyState } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { LoadMoreButton, QueryStates } from "../../design-system/querystates";
import { useToast } from "../../design-system/toast";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import {
  type HiddenThread,
  useHiddenMail,
  useHideThread,
} from "../../lib/hiddenmail";

// The threads hidden as not relevant, each with the press that brings it back.
// A reader sees the threads they hid; an operator sees every one.

export function HiddenMail() {
  const t = useT();
  const query = useHiddenMail();
  const toast = useToast();
  const restore = useHideThread();
  const mayRestore = useCanWrite("activity", "update");
  const threads = query.data?.pages.flatMap((page) => page.threads) ?? [];
  return (
    <QueryStates
      query={query}
      pendingLabel={t("hiddenMail.title")}
      pendingLines={3}
    >
      {threads.length === 0 ? (
        <EmptyState>{t("hiddenMail.empty")}</EmptyState>
      ) : (
        <SettingList testId="hidden-mail">
          {threads.map((thread) => (
            <HiddenRow
              key={thread.thread_key}
              thread={thread}
              mayRestore={mayRestore}
              pending={
                restore.isPending &&
                restore.variables?.threadKey === thread.thread_key
              }
              onRestore={() =>
                restore.mutate(
                  { threadKey: thread.thread_key, restore: true },
                  { onSuccess: () => toast.show(t("hiddenMail.restored")) },
                )
              }
            />
          ))}
        </SettingList>
      )}
      <ErrorLine error={restore.error} />
      <LoadMoreButton query={query} />
    </QueryStates>
  );
}

function HiddenRow({
  thread,
  mayRestore,
  pending,
  onRestore,
}: Readonly<{
  thread: HiddenThread;
  mayRestore: boolean;
  pending: boolean;
  onRestore: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const name = thread.subject ?? t("email.noSubject");
  return (
    <SettingRow
      label={name}
      description={plural("hiddenMail.messages", thread.messages, {
        count: formatNumber(thread.messages, locale),
      })}
      control={
        mayRestore ? (
          <Button
            pending={pending}
            aria-label={t("hiddenMail.restoreNamed", { subject: name })}
            onClick={onRestore}
          >
            {t("hiddenMail.restore")}
          </Button>
        ) : null
      }
    />
  );
}
