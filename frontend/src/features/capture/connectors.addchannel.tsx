// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { ActionRow } from "../../design-system/actionrow";
import { Button, Modal } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { type Choice, ChoiceList } from "../../design-system/choicelist";
import { DialogCancel } from "../../design-system/dialogcancel";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Plus } from "../../design-system/icons";
import { usePanelFocusAfterWrite } from "../../design-system/panel";
import { ProviderMark } from "../../design-system/provider-mark";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { AccountFlow } from "./connectors.addchannel.account";
import {
  type FlowOpener,
  type FlowPlace,
  type FlowStepAt,
  useFlowAddress,
} from "./connectors.addchannel.address";
import { ZaloFlow } from "./connectors.addchannel.business";
import {
  ACCOUNT_STEP,
  CHANNEL_STEPS,
  CUSTOMER_CHANNELS,
  type CustomerChannel,
  needsAccount,
  STEP_TITLES,
  type StepId,
  skippedSteps,
  stepAfterConnect,
} from "./connectors.addchannel.model";
import type { StepNav } from "./connectors.addchannel.parts";
import { BotFlow } from "./connectors.addchannel.telegram";
import { WhatsAppFlow } from "./connectors.addchannel.whatsapp";
import { useBusinessAccounts } from "./connectors.businessapi";
import { useChannelConnections } from "./connectors.telegram";

// Each card says where customers write, who reads it and where staff reply,
// so the choice is made on what changes for the team.
const CHANNEL_COPY: Readonly<
  Record<
    CustomerChannel,
    Readonly<{
      name: MessageKey;
      choice: MessageKey;
      off: MessageKey;
      mark: string;
    }>
  >
> = {
  bot: {
    name: "connectors.telegramTitle",
    choice: "addChannel.bot.choice",
    off: "addChannel.telegramOff",
    mark: "telegram",
  },
  account: {
    name: "addChannel.account.name",
    choice: "addChannel.account.choice",
    off: "addChannel.telegramOff",
    mark: "telegram",
  },
  whatsapp: {
    name: "connectors.business.whatsapp",
    choice: "addChannel.whatsapp.choice",
    off: "addChannel.whatsappOff",
    mark: "whatsapp",
  },
  zalo: {
    name: "connectors.business.zalo",
    choice: "addChannel.zalo.choice",
    off: "addChannel.zaloOff",
    mark: "zalo",
  },
};

const FLOWS: Readonly<
  Record<
    CustomerChannel,
    (
      props: Readonly<{ step: number; place: FlowPlace; nav: StepNav }>,
    ) => ReactNode
  >
> = {
  bot: BotFlow,
  account: AccountFlow,
  whatsapp: WhatsAppFlow,
  zalo: ZaloFlow,
};

/** The one way into adding a customer channel: it asks which, then walks
 *  that channel's own connect dialogs and checks in the order that works.
 *  Only a reader who may connect and check accounts is offered it. */
export function AddCustomerChannel() {
  const t = useT();
  const canCreate = useCanWrite("channel_connection", "create");
  const canCheck = useCanWrite("channel_connection", "update");
  const flow = useFlowAddress();
  const bots = useChannelConnections();
  const whatsapp = useBusinessAccounts("whatsapp", { enabled: canCheck });
  const zalo = useBusinessAccounts("zalo-oa", { enabled: canCheck });
  if (!canCreate || !canCheck || bots.data?.notConfigured) return null;
  // The page's one filled button while no customer channel exists yet; once
  // one does, the cards' own rows carry the next step.
  const first =
    bots.isSuccess &&
    whatsapp.isSuccess &&
    zalo.isSuccess &&
    !bots.data.data.some((bot) => bot.provider === "telegram") &&
    whatsapp.data.data.length === 0 &&
    zalo.data.data.length === 0;
  return (
    <>
      <Button
        variant={first ? "primary" : undefined}
        aria-haspopup="dialog"
        onClick={() => flow.open("button")}
      >
        <Plus aria-hidden /> {t("addChannel.open")}
      </Button>
      {flow.place?.from === "button" && <AddChannelDialog />}
    </>
  );
}

/** Whether the open flow is drawn by `opener`, and the way to open it there. */
export function useFlowHeldBy(opener: FlowOpener) {
  const flow = useFlowAddress();
  return {
    held: flow.place?.from === opener,
    open: (channel: CustomerChannel, at?: FlowStepAt) =>
      flow.open(opener, channel, at),
  };
}

/** Focus for this dialog opened from a card's Set up row. The dialog reads the
 *  card's own lists, so a channel it connects has removed that row by the close;
 *  focus then goes to the card's title. Call it inside the card's `Panel`. */
export function useSetUpFocus() {
  const focus = usePanelFocusAfterWrite();
  const opener = useRef<Element | null>(null);
  return {
    opened: () => {
      opener.current = document.activeElement;
      focus.opened();
    },
    closed: () => {
      if (!opener.current?.isConnected) focus.landed();
    },
    // A finished setup lands on the card: its Set up row goes on the next read.
    done: () => focus.landed(),
    target: focus.target,
  };
}

/** The flow over the page address: its channel, step and account are the
 *  address's dials, and closing it clears them through the address too. The
 *  opener's own `onClose` follows, for its focus and its lists. */
export function AddChannelDialog({
  onClose,
  onDone,
  returnFocusTo,
}: Readonly<{
  onClose?: () => void;
  /** Runs before onClose when the steps finish with the channel connected. */
  onDone?: () => void;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const toast = useToast();
  const titleId = useId();
  const flow = useFlowAddress();
  const place = flow.place;
  const channel = place?.channel;
  const [picked, setPicked] = useState<CustomerChannel | "">(channel ?? "");
  const steps = channel ? CHANNEL_STEPS[channel] : [];
  const step = place?.step ? steps.indexOf(place.step) : 0;
  // A new step, or a Meta number pick that closes, replaces the pressed control.
  // Focus then goes to the title, as in the mail connect flow.
  const headingRef = useRef<HTMLHeadingElement>(null);
  const view = `${channel}:${step}:${place?.signup ?? ""}`;
  const seen = useRef(view);
  useEffect(() => {
    if (seen.current !== view) headingRef.current?.focus();
    seen.current = view;
  }, [view]);
  if (!place) return null;
  const close = () => {
    flow.close();
    onClose?.();
  };
  const skipped = channel ? skippedSteps(channel, place.via) : [];
  const walk = (by: 1 | -1): StepId | undefined => {
    let at = step + by;
    while (steps[at] && skipped.includes(steps[at] as StepId)) at += by;
    return steps[at];
  };
  const nav: StepNav = {
    back: () => {
      const previous = walk(-1);
      flow.move(previous ? { step: previous } : { choose: null });
    },
    next: (account) => {
      const following = walk(1);
      if (following) flow.move({ step: following, account });
    },
    connected: (account, via) => {
      if (!channel) return;
      // A connect made where a later step waited goes on, as one via Meta does.
      const here = place.step ?? ACCOUNT_STEP[channel];
      const onward = via !== undefined || needsAccount(channel, here);
      const at = onward
        ? stepAfterConnect(channel, via)
        : ACCOUNT_STEP[channel];
      flow.move({ step: at, account, via });
    },
    lost: (to) => {
      if (channel) {
        flow.move({ step: to ?? ACCOUNT_STEP[channel], account: null });
      }
    },
    done: (proved) => {
      if (channel && proved) {
        toast.show(
          t("addChannel.live", { channel: t(CHANNEL_COPY[channel].name) }),
        );
      }
      flow.finish();
      onDone?.();
      onClose?.();
    },
    last: step === steps.length - 1,
  };
  const Flow = channel && FLOWS[channel];
  return (
    <Modal
      open
      onClose={close}
      labelledBy={titleId}
      intent="form"
      returnFocusTo={returnFocusTo}
    >
      <Heading
        size="large"
        id={titleId}
        ref={headingRef}
        tabIndex={-1}
        className="t-h2 modal-title"
      >
        {channel ? t(CHANNEL_COPY[channel].name) : t("addChannel.title")}
      </Heading>
      <div className="form-stack">
        {Flow ? (
          <>
            <StepTrail steps={steps} step={step} />
            <Flow step={step} place={place} nav={nav} />
          </>
        ) : (
          <ChannelChoice
            value={picked}
            onChange={setPicked}
            onCancel={close}
            onNext={(chosen) => flow.move({ choose: chosen })}
          />
        )}
      </div>
    </Modal>
  );
}

/** Where the reader is. A trail, not a control: Back and Next walk it. A
 *  step the account had no need of is done once the flow is past it. */
function StepTrail({
  steps,
  step,
}: Readonly<{ steps: readonly StepId[]; step: number }>) {
  const t = useT();
  return (
    <Checklist variant="inline" label={t("addChannel.progress")}>
      {steps.map((id, index) => {
        let state: "done" | "current" | "open" = "open";
        if (index < step) state = "done";
        else if (index === step) state = "current";
        return (
          <ChecklistStep key={id} state={state} title={t(STEP_TITLES[id])} />
        );
      })}
    </Checklist>
  );
}

/** Whether this installation can connect a channel: `undefined` until the
 *  list answers and after its latest read failed, with that read's error. */
type Availability = Readonly<{
  available: boolean | undefined;
  error: unknown;
}>;

function availability(
  query: Readonly<{
    data?: Readonly<{ notConfigured: boolean }>;
    error: unknown;
    isError: boolean;
  }>,
): Availability {
  const answer = query.isError ? undefined : query.data;
  return {
    available: answer ? !answer.notConfigured : undefined,
    error: query.error,
  };
}

function useChannelAvailability(): Record<CustomerChannel, Availability> {
  const chat = availability(useChannelConnections());
  const whatsapp = useBusinessAccounts("whatsapp");
  const zalo = useBusinessAccounts("zalo-oa");
  return {
    bot: chat,
    account: chat,
    whatsapp: availability(whatsapp),
    zalo: availability(zalo),
  };
}

function ChannelChoice({
  value,
  onChange,
  onCancel,
  onNext,
}: Readonly<{
  value: CustomerChannel | "";
  onChange: (next: CustomerChannel) => void;
  onCancel: () => void;
  onNext: (chosen: CustomerChannel) => void;
}>) {
  const t = useT();
  const available = useChannelAvailability();
  // The company has one bot; a second token would replace it.
  const bots = useChannelConnections().data;
  const hasBot =
    bots?.notConfigured === false &&
    bots.data.some((bot) => bot.provider === "telegram");
  const choices: Choice<CustomerChannel>[] = CUSTOMER_CHANNELS.map(
    (channel) => {
      const { name, choice, off, mark } = CHANNEL_COPY[channel];
      const refused = available[channel].available === false;
      const taken = channel === "bot" && hasBot;
      let description = t(choice);
      if (refused) description = t(off);
      else if (taken) description = t("addChannel.botExists");
      return {
        value: channel,
        label: t(name),
        description,
        disabled: refused || taken,
        mark: <ProviderMark providerKey={mark} />,
      };
    },
  );
  const picked = value === "" ? undefined : available[value];
  let reason: string | undefined;
  if (!picked) reason = t("addChannel.pick");
  else if (picked.available !== true) reason = t("addChannel.checkingChannel");
  return (
    <>
      <ChoiceList
        legend={t("addChannel.title")}
        hideLegend
        layout="cards"
        choices={choices}
        value={value}
        onChange={onChange}
      />
      <ErrorLine error={picked?.error} />
      <ActionRow
        primary={
          <Button
            variant="primary"
            reason={reason}
            onClick={() => {
              if (value !== "") onNext(value);
            }}
          >
            {t("addChannel.next")}
          </Button>
        }
      >
        <DialogCancel onClose={onCancel}>{t("create.cancel")}</DialogCancel>
      </ActionRow>
    </>
  );
}
