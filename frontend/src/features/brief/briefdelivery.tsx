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
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { PanelNotices } from "../../design-system/panelnotices";
import { QueryStates } from "../../design-system/querystates";
import { useSaveDraft } from "../../design-system/savepage";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { Switch } from "../../design-system/switch";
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

type MailAnswer = Readonly<{
  /** Whether the installation sends mail, undefined while the page asks. */
  mailSends: boolean | undefined;
  /** The page's read failed, and its own Retry sits above this panel. */
  mailFailed?: boolean;
}>;

/** The summaries panel, drawn once the page knows whether mail sends. */
export function BriefDeliveryPanel({ mailSends, mailFailed }: MailAnswer) {
  const t = useT();
  return (
    <Panel title={t("delivery.panelTitle")}>
      <BriefDeliveryRows mailSends={mailSends} mailFailed={mailFailed} />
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
function BriefDeliveryRows({ mailSends, mailFailed }: MailAnswer) {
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
  const flip = useMutation({
    mutationFn: async (patch: BriefDelivery) => {
      unwrap(await api.PUT("/me/brief-delivery", { body: patch }));
    },
    // Awaited, so the switch holds its new place until the read confirms it.
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["me", "brief-delivery"] }),
  });
  const writing = flip.isPending ? flip.variables : undefined;

  const stored = settings.data ?? {};
  const shown: BriefDelivery = { ...stored, ...draft, ...writing };
  const changed = Object.fromEntries(
    Object.entries(draft).filter(
      ([key, value]) => value !== stored[key as keyof BriefDelivery],
    ),
  );
  useSaveDraft({
    dirty: Object.keys(changed).length > 0,
    save: () => {
      flip.reset();
      return save.mutateAsync(changed);
    },
    discard: () => {
      save.reset();
      setDraft({});
    },
  });

  // The refused write's keys name themselves: each control that was in it
  // points at the one notice under the list.
  const refused = flip.isError ? flip : save.isError ? save : undefined;
  const refusedBy = (setting: keyof BriefDelivery) =>
    refused?.variables?.[setting] === undefined ? undefined : refusalId;
  const readOnly = mailSends === false;
  const rowProps = {
    settings: shown,
    save: (patch: BriefDelivery) => setDraft((held) => ({ ...held, ...patch })),
    write: (patch: BriefDelivery) => flip.mutate(patch),
    writing,
    readOnly,
    refusalFor: refusedBy,
  };
  const sends = (key: Sent) => (shown[key] ?? "email") === "email";
  const sentRow = (key: Sent, label: string) =>
    answerOf(
      readOnly,
      t(sends(key) ? "delivery.byEmail" : "delivery.none"),
      (control) => (
        <Switch
          label={label}
          labelHidden
          describedBy={describedByIds(
            control["aria-describedby"],
            refusedBy(key),
          )}
          checked={sends(key)}
          pending={writing?.[key] !== undefined}
          onChange={(next) => flip.mutate({ [key]: next ? "email" : "none" })}
        />
      ),
    );

  if (mailFailed) {
    return (
      <PanelBody>
        <PanelIntro>{t("delivery.waitingOnSettings")}</PanelIntro>
      </PanelBody>
    );
  }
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
          description={t("delivery.morningHelp")}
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
          refused === undefined
            ? undefined
            : {
                title: t("settings.saveFailed"),
                error: refused.error,
                id: refusalId,
              }
        }
      />
    </QueryStates>
  );
}
