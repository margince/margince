// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { InlineChoice } from "../../design-system/inlinechoice";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { emailPresentationKey } from "../../lib/activitykeys";
import { unwrap } from "../../lib/problem";
import { worklistKey } from "../../lib/workkeys";

type Attention = components["schemas"]["MailAttention"];
type Choice = components["schemas"]["SetMailAttentionRequest"]["category"];
const choices: readonly Choice[] = [
  "work",
  "personal",
  "automation",
  "marketing",
  "spam",
  "noise",
  "clear",
];

const layerKeys = ["core", "workspace", "member"] as const;

// The layer list is an open set, so a name this client does not know shows as sent.
function layerName(name: string, t: (key: MessageKey) => string): string {
  const known = layerKeys.find((key) => key === name);
  return known ? t(`mailAttention.layer.${known}`) : name;
}

export function MailAttention({
  id,
  attention,
}: Readonly<{ id: string; attention: Attention }>) {
  const client = useQueryClient();
  const t = useT();
  const refresh = () =>
    client.invalidateQueries({ queryKey: emailPresentationKey(id) });
  const save = async (next: string) => {
    const category = choices.find((value) => value === next);
    if (!category) throw new Error(t("mailAttention.invalid"));
    try {
      unwrap(
        await api.PUT("/activities/{id}/mail-attention", {
          params: { path: { id } },
          body: {
            digest: attention.digest,
            version: attention.version,
            category,
          },
        }),
      );
    } finally {
      await Promise.all([
        refresh(),
        client.invalidateQueries({ queryKey: worklistKey }),
      ]);
    }
  };
  const reason = attention.fresh
    ? t(`mailAttention.${attention.reason}`)
    : t("mailAttention.stale");
  return (
    <div>
      <InlineChoice
        label={t("mailAttention.label")}
        value={attention.category}
        options={choices.map((value) => ({
          value,
          label: t(`mailAttention.${value}`),
        }))}
        canEdit={attention.can_correct}
        readOnlyReason={t("mailAttention.readOnly")}
        render={() => t(`mailAttention.${attention.category}`)}
        hint={t("mailAttention.hint")}
        onSave={save}
      />
      <div>{reason}</div>
      {attention.instructions_changed && (
        <div>{t("mailAttention.instructionsChanged")}</div>
      )}
      {attention.layers && attention.layers.length > 0 && (
        <div>
          {t("mailAttention.layers")}{" "}
          {attention.layers.map((name) => layerName(name, t)).join(", ")}
        </div>
      )}
      {attention.requests > 0 && <span> {t("mailAttention.request")}</span>}
      {attention.promises > 0 && <span> {t("mailAttention.promise")}</span>}
    </div>
  );
}
