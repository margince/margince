// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import {
  MESSENGER_PROVIDERS,
  type MessengerProvider,
} from "../../components/messenger/messenger.queries";
import {
  messengerServiceInUse,
  useMessengerService,
} from "../../components/messenger/messenger.service";
import { Button } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { ErrorLine } from "../../design-system/errorline";
import { OverflowMenu } from "../../design-system/overflowmenu";
import {
  Panel,
  PanelBody,
  PanelIntro,
  usePanelTitle,
} from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { problemMessageOf, unwrap } from "../../lib/problem";

type Distribution =
  components["schemas"]["SlackHistoryProfile"]["distribution"];
type Selection = Readonly<{
  provider: MessengerProvider;
  distribution?: Distribution;
  disconnect: boolean;
}>;

const PROVIDER_OPTIONS = MESSENGER_PROVIDERS.map((item) => ({
  ...item,
  adornment: <ProviderMark providerKey={item.value} />,
}));

function providerLabel(provider: MessengerProvider): string {
  return (
    MESSENGER_PROVIDERS.find((item) => item.value === provider)?.label ??
    provider
  );
}

function providerOf(value: string): MessengerProvider | undefined {
  return MESSENGER_PROVIDERS.find((item) => item.value === value)?.value;
}

/** The company's team messaging service. With none chosen, a row picks one;
 *  once chosen, it is a row of its own whose menu changes or disconnects it.
 *  `children` are rows for the same list: the Dispact bot, which the capture
 *  feature owns. */
export function MessagingServiceSwitch({
  children,
}: Readonly<{ children?: ReactNode }>) {
  const t = useT();
  const service = useMessengerService();
  const canSwitch = useCanWrite("channel_connection", "delete");
  const client = useQueryClient();
  const [intent, Intent] = useState<"select" | "disconnect" | null>(null);
  const [choice, Choose] = useState<MessengerProvider | null>(null);
  const [plan, Plan] = useState<Distribution | null>(null);
  const [target, Target] = useState<MessengerProvider | null>(null);
  const active = messengerServiceInUse(service.data);
  const selected = choice ?? active ?? "dispact";
  const distribution = plan ?? service.data?.history_profile?.distribution;
  const change = useMutation({
    mutationFn: async (input: Selection) =>
      input.disconnect
        ? unwrap(
            await api.DELETE("/messenger/service/{provider}", {
              params: { path: { provider: input.provider } },
            }),
          )
        : unwrap(
            await api.PUT("/messenger/service", {
              body: {
                provider: input.provider,
                slack_distribution: input.distribution,
              },
            }),
          ),
    onSuccess: () => {
      Intent(null);
      Choose(null);
      Plan(null);
    },
    onSettled: async () => {
      await client.cancelQueries({
        predicate: (query) =>
          typeof query.queryKey[0] === "string" &&
          query.queryKey[0].startsWith("messenger-"),
      });
      client.removeQueries({
        predicate: (query) =>
          typeof query.queryKey[0] === "string" &&
          query.queryKey[0].startsWith("messenger-"),
      });
      await client.invalidateQueries();
    },
  });
  const providers = service.data?.providers ?? [];
  const unchanged =
    active === selected &&
    providers.length === 1 &&
    (selected !== "slack" ||
      distribution === service.data?.history_profile?.distribution);
  const open = (
    next: "select" | "disconnect",
    provider?: MessengerProvider,
  ) => {
    change.reset();
    Target(provider ?? null);
    // From a row's menu the dialog starts on that row's service: the one to
    // keep, when several remain and none is chosen.
    if (provider && next === "select") {
      Choose(provider);
      Plan(null);
    }
    Intent(next);
  };
  return (
    <Panel title={t("messenger.serviceChoice")}>
      <PanelBody>
        <PanelIntro>{t("messenger.oneService")}</PanelIntro>
        <QueryStates
          query={service}
          pendingLabel={t("messenger.serviceChoice")}
          keep
        >
          {providers.length > 1 && (
            <ErrorLine standing>{t("messenger.serviceConflict")}</ErrorLine>
          )}
          {!active && (
            <SettingList>
              <SettingRow
                label={t("messenger.serviceLabel")}
                description={t(
                  canSwitch
                    ? "messenger.serviceLabelHelp"
                    : "messenger.chooseService",
                )}
                control={(props) => (
                  <div className="card-actions">
                    <Select
                      {...props}
                      value={selected}
                      options={PROVIDER_OPTIONS}
                      disabled={!canSwitch}
                      onChange={(value) => Choose(providerOf(value) ?? null)}
                    />
                    <Button
                      aria-haspopup="dialog"
                      reason={
                        canSwitch
                          ? undefined
                          : t("channelInstall.adminRequired")
                      }
                      onClick={() => open("select")}
                    >
                      {t("messenger.useService")}
                    </Button>
                  </div>
                )}
              />
            </SettingList>
          )}
        </QueryStates>
        {/* Outside the read of the service: the Dispact bot rows hold their own
            dialogs, and a bot must stay removable whatever that read says. */}
        <ProviderList headingLevel="h4">
          {providers.map((provider) => (
            <ProviderRow
              key={provider}
              mark={<ProviderMark providerKey={provider} />}
              name={providerLabel(provider)}
              status={{ tone: "success", label: t("messenger.inUse") }}
              facts={t("messenger.inUseFact")}
              menu={
                canSwitch && (
                  <OverflowMenu
                    label={t("table.rowActions", {
                      name: providerLabel(provider),
                    })}
                  >
                    <Button
                      aria-haspopup="dialog"
                      onClick={() => open("select", provider)}
                    >
                      {t("messenger.switchService")}
                    </Button>
                    <Button
                      variant="danger"
                      aria-haspopup="dialog"
                      onClick={() => open("disconnect", provider)}
                    >
                      {t("messenger.disconnectService")}
                    </Button>
                  </OverflowMenu>
                )
              }
            />
          ))}
          {children}
        </ProviderList>
      </PanelBody>
      <ServiceConfirmation
        intent={intent}
        provider={selected}
        changing={providers.length > 0}
        target={target ?? active}
        distribution={distribution}
        unchanged={unchanged}
        pending={change.isPending}
        error={change.error}
        onChoose={Choose}
        onPlan={Plan}
        onClose={() => Intent(null)}
        onConfirm={change.mutate}
      />
    </Panel>
  );
}

// One dialog for the three ways the service changes. Choosing a first service
// or another one asks Slack's app type here, next to the confirmation it
// belongs to; a change also carries the provider picker the row has no room for.
function ServiceConfirmation({
  intent,
  provider,
  changing,
  target,
  distribution,
  unchanged,
  pending,
  error,
  onChoose,
  onPlan,
  onClose,
  onConfirm,
}: Readonly<{
  intent: "select" | "disconnect" | null;
  provider: MessengerProvider;
  /** A service is already in place, so the dialog picks among them. */
  changing: boolean;
  /** The service a disconnect removes: the row's own, of several in conflict. */
  target?: MessengerProvider;
  distribution?: Distribution;
  unchanged: boolean;
  pending: boolean;
  error: Error | null;
  onChoose: (provider: MessengerProvider) => void;
  onPlan: (plan: Distribution) => void;
  onClose: () => void;
  onConfirm: (selection: Selection) => void;
}>) {
  const t = useT();
  const panelTitle = usePanelTitle();
  const disconnecting = intent === "disconnect";
  const needsPlan = !disconnecting && provider === "slack" && !distribution;
  let title: MessageKey = "messenger.useService";
  if (disconnecting) title = "messenger.disconnectService";
  else if (changing) title = "messenger.switchService";
  return (
    <ConfirmModal
      open={intent !== null}
      onClose={onClose}
      // A confirmed change reloads every service row, the opener's too.
      returnFocusTo={panelTitle}
      title={t(title)}
      confirmLabel={t(
        disconnecting ? "messenger.disconnectService" : "messenger.useService",
      )}
      confirmVariant={disconnecting ? "danger" : undefined}
      confirmDisabled={!disconnecting && (unchanged || needsPlan)}
      pending={pending}
      error={error ? problemMessageOf(error, t) : null}
      onConfirm={() => {
        if (disconnecting) {
          if (target) onConfirm({ provider: target, disconnect: true });
          return;
        }
        onConfirm({
          provider,
          distribution: provider === "slack" ? distribution : undefined,
          disconnect: false,
        });
      }}
    >
      {changing && !disconnecting && (
        <Select
          aria-label={t("messenger.serviceLabel")}
          value={provider}
          options={PROVIDER_OPTIONS}
          onChange={(value) => {
            const next = providerOf(value);
            if (next) onChoose(next);
          }}
        />
      )}
      {!disconnecting && provider === "slack" && (
        <SlackDistributionChoice
          value={distribution}
          enabled
          onChange={onPlan}
        />
      )}
      <p>
        {disconnecting
          ? t("messenger.disconnectServiceBody")
          : t("messenger.switchServiceBody", { name: providerLabel(provider) })}
      </p>
    </ConfirmModal>
  );
}

function SlackDistributionChoice({
  value,
  enabled,
  onChange,
}: Readonly<{
  value?: Distribution;
  enabled: boolean;
  onChange: (value: Distribution) => void;
}>) {
  const t = useT();
  return (
    <>
      <p>{t("messenger.slackPlan")}</p>
      <Select
        aria-label={t("channelProfile.distribution")}
        value={value ?? ""}
        options={[
          {
            value: "",
            label: t("messenger.chooseSlackPlan"),
            disabled: true,
          },
          { value: "internal", label: t("channelProfile.internal") },
          {
            value: "marketplace",
            label: t("channelProfile.marketplace"),
          },
          {
            value: "non_marketplace",
            label: t("channelProfile.nonMarketplace"),
          },
        ]}
        disabled={!enabled}
        onChange={(value) => {
          if (
            value === "internal" ||
            value === "marketplace" ||
            value === "non_marketplace"
          )
            onChange(value);
        }}
      />
    </>
  );
}
