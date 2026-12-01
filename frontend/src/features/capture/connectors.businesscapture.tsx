// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { api } from "../../api/client";
import { ErrorLine } from "../../design-system/errorline";
import { Switch } from "../../design-system/switch";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { unwrap } from "../../lib/problem";

export function BusinessCaptureSwitch({
  id,
  enabled,
  queryKey,
}: Readonly<{ id: string; enabled: boolean; queryKey: QueryKey }>) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useToast();
  const change = useMutation({
    mutationFn: async ({ id, enabled }: { id: string; enabled: boolean }) =>
      unwrap(
        await api.PATCH("/channel-connections/{id}/capture", {
          params: { path: { id } },
          body: { enabled },
        }),
      ),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey });
      toast.show(t("settings.saved"));
    },
  });
  return (
    <>
      <Switch
        label={t("connectors.business.capture")}
        checked={enabled}
        pending={change.isPending}
        onChange={(enabled) => change.mutate({ id, enabled })}
      />
      <ErrorLine error={change.error} />
    </>
  );
}
