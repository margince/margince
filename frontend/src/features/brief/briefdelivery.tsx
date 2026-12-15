// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the product may send this reader about their day and their week.
//
// The brief and the weekly show on Home either way. These rows switch off only
// the email that points to them, so they sit with the reader's own notifications.

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { describedByIds } from "../../design-system/describedby";
import { Checkbox } from "../../design-system/field";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { PanelNotices } from "../../design-system/panelnotices";
import { QueryStates } from "../../design-system/querystates";
import { useSaveDraft } from "../../design-system/savepage";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { useT } from "../../i18n";
import { unwrap } from "../../lib/problem";
import {
  answerOf,
  QuietDayRow,
  RoutineDeliveryRows,
  WeekdayRow,
} from "./routinedelivery";

type BriefDelivery = components["schemas"]["BriefDelivery"];
type Sent = "morning_brief_delivery" | "weekly_delivery";

/**
 * The summaries panel. `mailSends` is whether the installation sends mail at
 * all, and undefined while the page is still asking.
 */
export function BriefDeliveryPanel({
  mailSends,
}: Readonly<{ mailSends: boolean | undefined }>) {
  const t = useT();
  return (
    <Panel title={t("delivery.panelTitle")}>
      <BriefDeliveryRows mailSends={mailSends} />
    </Panel>
  );
}

/**
 * The delivery settings, as rows in the summaries panel.
 *
 * A member who never chose sees each row on its default, not on a blank. The
 * server tells "never chose" from "chose none", and the row shows what happens
 * today. Saving a pick turns that default into a decision.
 */
function BriefDeliveryRows({
  mailSends,
}: Readonly<{ mailSends: boolean | undefined }>) {
  const t = useT();
  const queryClient = useQueryClient();
  const refusalId = useId();
  const settings = useQuery({
    queryKey: ["me", "brief-delivery"],
    queryFn: async () => {
      const data = unwrap(await api.GET("/me/brief-delivery"));
      return data ?? {};
    },
  });
  // Only the picked keys: the endpoint is a patch, and a key left at its
  // default must stay "never chose" rather than become a decision.
  const [draft, setDraft] = useState<BriefDelivery>({});
  const save = useMutation({
    mutationFn: async (patch: BriefDelivery) => {
      unwrap(await api.PUT("/me/brief-delivery", { body: patch }));
    },
    onSuccess: async () => {
      // Awaited before the draft drops, so the rows never flash the old choice.
      await queryClient.invalidateQueries({
        queryKey: ["me", "brief-delivery"],
      });
      setDraft({});
    },
  });

  const stored = settings.data ?? {};
  const shown: BriefDelivery = { ...stored, ...draft };
  const changed = Object.fromEntries(
    Object.entries(draft).filter(
      ([key, value]) => value !== stored[key as keyof BriefDelivery],
    ),
  );
  useSaveDraft({
    dirty: Object.keys(changed).length > 0,
    save: () => save.mutateAsync(changed),
    discard: () => {
      save.reset();
      setDraft({});
    },
  });

  // The refused write's keys name themselves. The bar holds the one summary, and
  // each control that was in the write points at the notice under the list.
  const refusedBy = (setting: keyof BriefDelivery) =>
    save.isError && save.variables?.[setting] !== undefined
      ? refusalId
      : undefined;
  const readOnly = mailSends === false;
  const rowProps = {
    settings: shown,
    save: (patch: BriefDelivery) => setDraft((held) => ({ ...held, ...patch })),
    readOnly,
    refusalFor: refusedBy,
  };
  const sends = (key: Sent) => (shown[key] ?? "email") === "email";
  const sentRow = (key: Sent, label: string) =>
    answerOf(
      readOnly,
      t(sends(key) ? "delivery.byEmail" : "delivery.none"),
      (control) => (
        <Checkbox
          id={control.id}
          label={label}
          labelHidden
          aria-describedby={describedByIds(
            control["aria-describedby"],
            refusedBy(key),
          )}
          checked={sends(key)}
          onChange={(event) =>
            setDraft((held) => ({
              ...held,
              [key]: event.target.checked ? "email" : "none",
            }))
          }
        />
      ),
    );

  return (
    <QueryStates
      query={{
        isPending: settings.isPending || mailSends === undefined,
        isError: settings.isError,
        error: settings.error,
        data: settings.data,
        refetch: settings.refetch,
      }}
      pendingLabel={t("delivery.panelTitle")}
      pendingLines={6}
      failedLabel={t("delivery.loadFailed")}
    >
      {readOnly && (
        <PanelBody>
          <PanelIntro>{t("delivery.mailOff")}</PanelIntro>
        </PanelBody>
      )}
      <SettingList bleed="settings" measure="even">
        <SettingRow
          label={t("delivery.morningLabel")}
          testId="delivery-morning"
          {...sentRow("morning_brief_delivery", t("delivery.morningLabel"))}
        />
        {sends("morning_brief_delivery") && <QuietDayRow {...rowProps} />}
        <SettingRow
          label={t("delivery.weeklyLabel")}
          description={t("delivery.weeklyHelp")}
          testId="delivery-weekly"
          {...sentRow("weekly_delivery", t("delivery.weeklyLabel"))}
        />
        {sends("weekly_delivery") && <WeekdayRow {...rowProps} />}
        <RoutineDeliveryRows {...rowProps} />
      </SettingList>
      <PanelNotices
        refused={
          save.isError
            ? {
                title: t("settings.saveFailed"),
                error: save.error,
                id: refusalId,
              }
            : undefined
        }
      />
    </QueryStates>
  );
}
