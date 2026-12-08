// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { InlineChoice } from "../../design-system/inlinechoice";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import {
  entityOptions,
  useEntityChoice,
} from "../../lib/legalentities.queries";
import { unwrap } from "../../lib/problem";

type ChannelConnection = components["schemas"]["ChannelConnection"];

/**
 * The legal entity a bot speaks for, under its row, once the installation
 * trades as more than one. The bot's messages are recorded for it, and a
 * reply through the bot goes out for it.
 */
export function BotEntity({
  connection,
  name,
}: Readonly<{ connection: ChannelConnection; name: string }>) {
  const t = useT();
  const toast = useToast();
  const qc = useQueryClient();
  const canEdit = useCanWrite("channel_connection", "update");
  const { entities, fallback } = useEntityChoice(true);
  const choose = useMutation({
    mutationFn: async (entityId: string) =>
      unwrap(
        await api.PUT("/channel-connections/{id}/legal-entity", {
          params: { path: { id: connection.id } },
          body: { legalEntityId: entityId },
        }),
      ),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: ["channel-connections"] }),
  });
  if (!fallback) return null;
  const options = entityOptions(t, entities);
  const labelOf = (value: string) =>
    options.find((option) => option.value === value)?.label ?? "";
  return (
    <InlineChoice
      label={t("connectors.botEntity", { name })}
      value={connection.legalEntityId ?? fallback.id}
      options={options}
      canEdit={canEdit}
      hint={t("connectors.botEntityHint")}
      render={labelOf}
      onSave={async (entityId) => {
        await choose.mutateAsync(entityId);
        toast.show(
          t("connectors.botEntitySaved", { name, entity: labelOf(entityId) }),
        );
      }}
    />
  );
}
