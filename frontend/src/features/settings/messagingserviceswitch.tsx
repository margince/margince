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
import { Callout } from "../../design-system/callout";
import { ConfirmModal } from "../../design-system/confirmmodal";
import { Field } from "../../design-system/field";
import { MessagesSquare } from "../../design-system/icons";
import { MenuGroup, OverflowMenu } from "../../design-system/overflowmenu";
import {
  Panel,
  PanelBody,
  usePanelFocusAfterWrite,
  usePanelTitle,
} from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderList, ProviderRow } from "../../design-system/providerrow";
import { QueryStates } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { accessRefused, problemMessageOf, unwrap } from "../../lib/problem";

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

/** The company's team messaging service, as rows: one Not set up row until a
 *  service is chosen, then a row per service in use. Every choice is made in
 *  one dialog, where Slack asks its app type. `children` are rows for the same
 *  list: the Dispact bot, which the capture feature owns. */
export function MessagingServiceSwitch({
  children,
}: Readonly<{ children?: ReactNode }>) {
  const t = useT();
  return (
    <Panel title={t("messenger.serviceChoice")}>
      <ServiceRows>{children}</ServiceRows>
    </Panel>
  );
}

// Drawn inside the Panel, so a choice that removes the row it was made from
// can hand focus to the panel's title.
// The control that opened the service dialog. A refresh while it is open can
// take that control away. Another admin may remove a row or settle the conflict.
type DialogOpener = "setUp" | "keep" | "menu";

function openerShown(
  from: DialogOpener,
  target: MessengerProvider | null,
  rows: Readonly<{
    providers: readonly MessengerProvider[] | undefined;
    setUp: boolean;
    keep: boolean;
    menu: (provider: MessengerProvider) => boolean;
  }>,
) {
  if (rows.providers === undefined) return false;
  if (from === "setUp") return rows.setUp && rows.providers.length === 0;
  if (target === null || !rows.providers.includes(target)) return false;
  return from === "keep" ? rows.keep : rows.menu(target);
}

function ServiceRows({ children }: Readonly<{ children?: ReactNode }>) {
  const t = useT();
  const service = useMessengerService();
  const canSwitch = useCanWrite("channel_connection", "delete");
  const client = useQueryClient();
  const focus = usePanelFocusAfterWrite();
  const panelTitle = usePanelTitle();
  const [intent, Intent] = useState<"select" | "disconnect" | null>(null);
  const [choice, Choose] = useState<MessengerProvider | null>(null);
  const [plan, Plan] = useState<Distribution | null>(null);
  const [target, Target] = useState<MessengerProvider | null>(null);
  const [opener, Opener] = useState<DialogOpener>("setUp");
  const active = messengerServiceInUse(service.data);
  const providers = service.data?.providers ?? [];
  const conflict = providers.length > 1;
  // A refused refresh takes the rows away, as QueryStates does for its own.
  // An open dialog keeps reading what it was opened on.
  const answered = accessRefused(service.error) ? undefined : service.data;
  const rowProviders = answered?.providers ?? [];
  // The server disconnects only the selected service while one is selected.
  const selected = answered?.active_provider;
  const disconnectable = (provider: MessengerProvider) =>
    !selected || provider === selected;
  // A first choice warns of nothing it disconnects, so it waits for a read
  // that confirms no service is in place.
  const chooseShown = canSwitch && !service.isError;
  const keepShown = conflict && canSwitch;
  const menuShown = (provider: MessengerProvider) =>
    canSwitch && (!conflict || disconnectable(provider));
  const close = () => {
    Intent(null);
    Choose(null);
    Plan(null);
    Target(null);
  };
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
      focus.landed();
      close();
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
  const open = (
    next: "select" | "disconnect",
    from: DialogOpener,
    provider?: MessengerProvider,
  ) => {
    change.reset();
    focus.opened();
    Opener(from);
    Target(provider ?? null);
    Choose(next === "select" ? (provider ?? null) : null);
    Plan(null);
    Intent(next);
  };
  const distribution = plan ?? service.data?.history_profile?.distribution;
  return (
    <>
      <PanelBody>
        <QueryStates
          query={service}
          pendingLabel={t("messenger.serviceChoice")}
          keep
        >
          {conflict && (
            <Callout tone="warning" title={t("messenger.serviceConflictTitle")}>
              {t("messenger.serviceConflict")}
            </Callout>
          )}
        </QueryStates>
        {/* Outside the read of the service: the Dispact bot rows hold their own
            dialogs, and a bot must stay removable whatever that read says. */}
        <ProviderList headingLevel="h4">
          {answered && rowProviders.length === 0 && (
            <ProviderRow
              mark={<MessagesSquare />}
              name={t("messenger.serviceLabel")}
              status={{ tone: "default", label: t("connectors.tile.notSetUp") }}
              facts={t(
                canSwitch
                  ? "messenger.serviceLabelHelp"
                  : "messenger.adminChoosesService",
              )}
              action={
                chooseShown && (
                  <Button
                    aria-haspopup="dialog"
                    onClick={() => open("select", "setUp")}
                  >
                    {t("messenger.chooseServiceCta")}
                  </Button>
                )
              }
            />
          )}
          {rowProviders.map((provider) => (
            <ProviderRow
              key={provider}
              mark={<ProviderMark providerKey={provider} />}
              name={providerLabel(provider)}
              status={{
                tone: conflict ? "warning" : "success",
                label: t("messenger.inUse"),
              }}
              facts={canSwitch ? undefined : t("messenger.adminChoosesService")}
              action={
                keepShown && (
                  <Button
                    aria-haspopup="dialog"
                    onClick={() => open("select", "keep", provider)}
                  >
                    {t("messenger.keepService", {
                      name: providerLabel(provider),
                    })}
                  </Button>
                )
              }
              menu={
                menuShown(provider) && (
                  <OverflowMenu
                    label={t("table.rowActions", {
                      name: providerLabel(provider),
                    })}
                    glyphs="action"
                  >
                    {!conflict && (
                      <MenuGroup>
                        <Button
                          action="changeSettings"
                          aria-haspopup="dialog"
                          onClick={() => open("select", "menu", provider)}
                        >
                          {t("messenger.switchService")}
                        </Button>
                      </MenuGroup>
                    )}
                    <MenuGroup>
                      <Button
                        action="disconnect"
                        variant="danger"
                        aria-haspopup="dialog"
                        onClick={() => open("disconnect", "menu", provider)}
                      >
                        {t("messenger.disconnectService")}
                      </Button>
                    </MenuGroup>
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
        provider={choice}
        changing={providers.length > 0}
        target={target ?? active}
        distribution={distribution}
        inUse={
          !conflict &&
          choice !== null &&
          choice === active &&
          (choice !== "slack" ||
            distribution === service.data?.history_profile?.distribution)
        }
        pending={change.isPending}
        error={change.error}
        returnFocusTo={() =>
          focus.target() ??
          (openerShown(opener, target, {
            providers: answered?.providers,
            setUp: chooseShown,
            keep: keepShown,
            menu: menuShown,
          })
            ? null
            : panelTitle())
        }
        onChoose={Choose}
        onPlan={Plan}
        onClose={close}
        onConfirm={change.mutate}
      />
    </>
  );
}

// One dialog for every way the service changes. It carries the picker and,
// for Slack, the app type, so the page itself holds no half-made choice.
function ServiceConfirmation({
  intent,
  provider,
  changing,
  target,
  distribution,
  inUse,
  pending,
  error,
  returnFocusTo,
  onChoose,
  onPlan,
  onClose,
  onConfirm,
}: Readonly<{
  intent: "select" | "disconnect" | null;
  provider: MessengerProvider | null;
  /** A service is already in place, so a choice disconnects the others. */
  changing: boolean;
  /** The service a disconnect removes: the row's own, of several in conflict. */
  target?: MessengerProvider;
  distribution?: Distribution;
  /** The chosen service and app type are what the company already uses. */
  inUse: boolean;
  pending: boolean;
  error: Error | null;
  returnFocusTo: () => HTMLElement | null;
  onChoose: (provider: MessengerProvider) => void;
  onPlan: (plan: Distribution) => void;
  onClose: () => void;
  onConfirm: (selection: Selection) => void;
}>) {
  const t = useT();
  const disconnecting = intent === "disconnect";
  const copy = disconnecting
    ? {
        title: t("messenger.disconnectService"),
        body: t("messenger.disconnectServiceBody"),
        reason: undefined,
      }
    : choiceCopy(t, provider, { changing, distribution, inUse });
  return (
    <ConfirmModal
      open={intent !== null}
      onClose={onClose}
      returnFocusTo={returnFocusTo}
      title={copy.title}
      confirmLabel={t(
        disconnecting ? "messenger.disconnectService" : "messenger.useService",
      )}
      confirmVariant={disconnecting || changing ? "danger" : undefined}
      confirmReason={copy.reason}
      pending={pending}
      error={error ? problemMessageOf(error, t) : null}
      onConfirm={() => {
        if (disconnecting) {
          if (target) onConfirm({ provider: target, disconnect: true });
          return;
        }
        if (!provider) return;
        onConfirm({
          provider,
          distribution: provider === "slack" ? distribution : undefined,
          disconnect: false,
        });
      }}
    >
      {!disconnecting && (
        <Field label={t("messenger.serviceLabel")}>
          {(control) => (
            <Select
              {...control}
              value={provider ?? ""}
              options={[
                {
                  value: "",
                  label: t("messenger.pickService"),
                  disabled: true,
                },
                ...PROVIDER_OPTIONS,
              ]}
              onChange={(value) => {
                const next = providerOf(value);
                if (next) onChoose(next);
              }}
            />
          )}
        </Field>
      )}
      {!disconnecting && provider === "slack" && (
        <SlackDistributionChoice value={distribution} onChange={onPlan} />
      )}
      {copy.body && <p>{copy.body}</p>}
    </ConfirmModal>
  );
}

// What the dialog says while a service is being chosen. Its confirm waits while
// nothing is picked, Slack lacks its app type, or nothing would change.
function choiceCopy(
  t: ReturnType<typeof useT>,
  provider: MessengerProvider | null,
  {
    changing,
    distribution,
    inUse,
  }: Readonly<{
    changing: boolean;
    distribution?: Distribution;
    inUse: boolean;
  }>,
): Readonly<{ title: string; body?: string; reason?: string }> {
  if (!provider)
    return {
      title: t("messenger.chooseServiceCta"),
      reason: t("messenger.pickService"),
    };
  const name = providerLabel(provider);
  let reason: string | undefined;
  if (provider === "slack" && !distribution)
    reason = t("messenger.chooseSlackPlan");
  else if (inUse) reason = t("messenger.alreadyInUse", { name });
  return {
    title: t("messenger.useServiceTitle", { name }),
    body: t(
      changing ? "messenger.switchServiceBody" : "messenger.firstServiceBody",
      { name },
    ),
    reason,
  };
}

function SlackDistributionChoice({
  value,
  onChange,
}: Readonly<{
  value?: Distribution;
  onChange: (value: Distribution) => void;
}>) {
  const t = useT();
  return (
    <>
      <p>{t("messenger.slackPlan")}</p>
      <Field label={t("channelProfile.distribution")}>
        {(control) => (
          <Select
            {...control}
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
            onChange={(value) => {
              if (
                value === "internal" ||
                value === "marketplace" ||
                value === "non_marketplace"
              )
                onChange(value);
            }}
          />
        )}
      </Field>
    </>
  );
}
