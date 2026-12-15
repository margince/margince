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
/** The fields of a refused write, and whether it was the drafted save. */
type Refusal = { fields: string[]; error: unknown; drafted: boolean };

async function putDelivery(patch: BriefDelivery) {
  unwrap(await api.PUT("/me/brief-delivery", { body: patch }));
}

/** Held fields less the ones a settled write sent, unless changed since. */
function withoutSettled(held: BriefDelivery, settled: BriefDelivery) {
  const settledValues = new Map<string, unknown>(Object.entries(settled));
  return Object.fromEntries(
    Object.entries(held).filter(
      ([key, value]) =>
        !settledValues.has(key) || settledValues.get(key) !== value,
    ),
  );
}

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
  // Per field, because two switches can be in flight at once and each keeps
  // its own place and its own refusal.
  const [pending, setPending] = useState<BriefDelivery>({});
  const [refusal, setRefusal] = useState<Refusal | null>(null);
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: ["me", "brief-delivery"] });
  const save = useMutation({
    mutationFn: putDelivery,
    onMutate: () => setRefusal(null),
    onSuccess: async (_data, patch) => {
      // Awaited before the draft drops, so the rows never flash the old choice.
      // Only what was sent leaves it: a hidden pick, or one made since, stays.
      await refresh();
      setDraft((held) => withoutSettled(held, patch));
    },
    onError: (error, patch) =>
      setRefusal({ fields: Object.keys(patch), error, drafted: true }),
  });
  const flip = useMutation({
    mutationFn: putDelivery,
    onMutate: () => setRefusal(null),
    // Awaited, so the switch holds its new place until the read confirms it.
    onSuccess: refresh,
    onError: (error, patch) =>
      setRefusal({ fields: Object.keys(patch), error, drafted: false }),
    onSettled: (_data, _error, patch) =>
      setPending((held) => withoutSettled(held, patch)),
  });
  const write = (patch: BriefDelivery) => {
    setPending((held) => ({ ...held, ...patch }));
    flip.mutate(patch);
  };

  const stored = settings.data ?? {};
  const shown: BriefDelivery = { ...stored, ...draft, ...pending };
  const sends = (key: Sent) => (shown[key] ?? "email") === "email";
  const storedValues = new Map<string, unknown>(Object.entries(stored));
  // A pick on a row its parent switch hid is not a change anyone can see.
  const changed = Object.fromEntries(
    Object.entries(draft).filter(
      ([key, value]) =>
        value !== storedValues.get(key) &&
        !(key === "weekly_delivery_day" && !sends("weekly_delivery")),
    ),
  );
  useSaveDraft({
    dirty: Object.keys(changed).length > 0,
    save: () => save.mutateAsync(changed),
    discard: () => {
      setRefusal((held) => (held?.drafted ? null : held));
      setDraft({});
    },
  });

  // Each control that was in the refused write points at the one notice.
  const refusedBy = (setting: keyof BriefDelivery) =>
    refusal?.fields.includes(setting) ? refusalId : undefined;
  const readOnly = mailSends === false;
  const rowProps = {
    settings: shown,
    save: (patch: BriefDelivery) => setDraft((held) => ({ ...held, ...patch })),
    write,
    writing: pending,
    readOnly,
    refusalFor: refusedBy,
  };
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
          pending={pending[key] !== undefined}
          onChange={(next) => write({ [key]: next ? "email" : "none" })}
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
          refusal === null
            ? undefined
            : {
                title: t("settings.saveFailed"),
                error: refusal.error,
                id: refusalId,
              }
        }
      />
    </QueryStates>
  );
}
