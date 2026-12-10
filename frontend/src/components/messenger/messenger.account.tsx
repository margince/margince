// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { useT } from "../../i18n";
import { useCanMutate } from "../../lib/capability";
import { useSeatRefusal } from "../../lib/writerefusal";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";
import { DispactParticipantConnect } from "./messenger.dispact";
import {
  type MessengerProvider,
  type MessengerScope,
  useMessengerConnect,
} from "./messenger.queries";

function useDisconnectMessenger() {
  const client = useQueryClient();
  return useMutation({
    mutationFn: async ({
      provider,
    }: Readonly<{ provider: MessengerProvider }>) =>
      unwrap(
        await api.DELETE("/messenger/{provider}/identity", {
          params: { path: { provider } },
        }),
      ),
    onSuccess: async () => {
      for (const key of [
        "messenger-context",
        "messenger-messages",
        "messenger-channels",
        "messenger-members",
        "messenger-team",
      ]) {
        await client.cancelQueries({ queryKey: [key] });
        client.removeQueries({ queryKey: [key] });
      }
      await client.invalidateQueries({ queryKey: ["messenger-identity"] });
    },
  });
}

type MessengerIdentityState =
  | components["schemas"]["MessengerIdentity"]["state"]
  | undefined;

/** Whether MessengerAccountActions renders the Dispact connect form, which
 *  states a missing app setup itself. */
export function showsDispactConnect(
  provider: MessengerProvider,
  state: MessengerIdentityState,
): boolean {
  return provider === "dispact" && state !== "connected" && state !== undefined;
}

export function MessengerAccountActions({
  state,
  provider,
  showSettings = true,
  returnRecord,
}: Readonly<{
  state: MessengerIdentityState;
  provider: MessengerProvider;
  showSettings?: boolean;
  returnRecord?: Pick<MessengerScope, "record_type" | "id">;
}>) {
  if (state === "connected")
    return <DisconnectMessengerAccount provider={provider} />;
  if (showsDispactConnect(provider, state))
    return (
      <div className="messenger-compose">
        <DispactParticipantConnect />
        {showSettings && <MessengerSettingsAction />}
      </div>
    );
  if (state === undefined) return null;
  return (
    <ConnectMessengerAccount
      provider={provider}
      state={state}
      showSettings={showSettings}
      returnRecord={returnRecord}
    />
  );
}

function DisconnectMessengerAccount({
  provider,
}: Readonly<{ provider: MessengerProvider }>) {
  const t = useT();
  const canMutate = useCanMutate();
  const disconnect = useDisconnectMessenger();
  const [confirm, Confirm] = useState(false);
  return (
    <>
      <Button disabled={!canMutate} onClick={() => Confirm(true)}>
        {t("messenger.disconnect")}
      </Button>
      <ConfirmModal
        open={confirm}
        onClose={() => Confirm(false)}
        title={t("messenger.disconnectTitle")}
        confirmLabel={t("messenger.disconnect")}
        pending={disconnect.isPending}
        error={disconnect.error ? problemMessageOf(disconnect.error, t) : null}
        onConfirm={() =>
          disconnect.mutate({ provider }, { onSuccess: () => Confirm(false) })
        }
      >
        <p>{t("messenger.disconnectBody")}</p>
      </ConfirmModal>
    </>
  );
}

function ConnectMessengerAccount({
  provider,
  state,
  showSettings,
  returnRecord,
}: Readonly<{
  provider: MessengerProvider;
  state: "needs_consent" | "unavailable";
  showSettings: boolean;
  returnRecord?: Pick<MessengerScope, "record_type" | "id">;
}>) {
  const t = useT();
  const canMutate = useCanMutate();
  const connect = useMessengerConnect();
  const refusal = useSeatRefusal();
  return (
    <div className="messenger-compose">
      <p>
        {t(
          state === "needs_consent"
            ? "messenger.needsConsent"
            : "messenger.unavailable",
        )}
      </p>
      {refusal && <p>{refusal}</p>}
      {state === "needs_consent" && (
        <Button
          variant="primary"
          pending={connect.isPending}
          disabled={!canMutate}
          onClick={() =>
            connect.mutate(
              { provider, returnRecord },
              {
                onSuccess: (result) =>
                  globalThis.location.assign(result.authorize_url),
              },
            )
          }
        >
          {t("messenger.connect")}
        </Button>
      )}
      {showSettings && <MessengerSettingsAction />}
      {connect.error && (
        <Callout tone="warning" title={t("messenger.connectProblem")}>
          {problemMessageOf(connect.error, t)}
        </Callout>
      )}
    </div>
  );
}

function MessengerSettingsAction() {
  const t = useT();
  return (
    <Button onClick={() => navigate(settingsHref("connections", "messenger"))}>
      {t("messenger.settings")}
    </Button>
  );
}
