// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  Briefcase,
  type LucideIcon,
  MessageCircle,
  MessagesSquare,
  Plus,
  Send,
} from "lucide-react";
import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { ActionRow } from "../../design-system/actionrow";
import { Button, Modal } from "../../design-system/atoms";
import { Checklist, ChecklistStep } from "../../design-system/checklist";
import { type Choice, ChoiceList } from "../../design-system/choicelist";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { usePanelFocusAfterWrite } from "../../design-system/panel";
import { useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { AccountFlow } from "./connectors.addchannel.account";
import { WhatsAppFlow, ZaloFlow } from "./connectors.addchannel.business";
import {
  CHANNEL_STEPS,
  CUSTOMER_CHANNELS,
  type CustomerChannel,
} from "./connectors.addchannel.model";
import type { StepNav } from "./connectors.addchannel.parts";
import { BotFlow } from "./connectors.addchannel.telegram";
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
      mark: LucideIcon;
    }>
  >
> = {
  bot: {
    name: "connectors.telegramTitle",
    choice: "addChannel.bot.choice",
    off: "addChannel.telegramOff",
    mark: Send,
  },
  account: {
    name: "addChannel.account.name",
    choice: "addChannel.account.choice",
    off: "addChannel.telegramOff",
    mark: Briefcase,
  },
  whatsapp: {
    name: "connectors.business.whatsapp",
    choice: "addChannel.whatsapp.choice",
    off: "addChannel.whatsappOff",
    mark: MessageCircle,
  },
  zalo: {
    name: "connectors.business.zalo",
    choice: "addChannel.zalo.choice",
    off: "addChannel.zaloOff",
    mark: MessagesSquare,
  },
};

const FLOWS: Readonly<
  Record<
    CustomerChannel,
    (props: Readonly<{ step: number; nav: StepNav }>) => ReactNode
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
  const [open, setOpen] = useState(false);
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
        onClick={() => setOpen(true)}
      >
        <Plus aria-hidden /> {t("addChannel.open")}
      </Button>
      {open && <AddChannelDialog onClose={() => setOpen(false)} />}
    </>
  );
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

export function AddChannelDialog({
  onClose,
  onDone,
  startWith,
  returnFocusTo,
}: Readonly<{
  onClose: () => void;
  /** Runs before onClose when the steps finish with the channel connected. */
  onDone?: () => void;
  /** Opens on that channel's first step, as a provider panel's Connect does. */
  startWith?: CustomerChannel;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const toast = useToast();
  const titleId = useId();
  const [picked, setPicked] = useState<CustomerChannel | "">(startWith ?? "");
  const [channel, setChannel] = useState<CustomerChannel | null>(
    startWith ?? null,
  );
  const [step, setStep] = useState(0);
  // Each step replaces the controls under the press that moved it, so focus
  // goes to the title, as in the mail connect flow.
  const headingRef = useRef<HTMLHeadingElement>(null);
  const seen = useRef(`${channel}:${step}`);
  useEffect(() => {
    const now = `${channel}:${step}`;
    if (seen.current !== now) headingRef.current?.focus();
    seen.current = now;
  }, [channel, step]);
  const Flow = channel && FLOWS[channel];
  const steps = channel ? CHANNEL_STEPS[channel] : [];
  const nav: StepNav = {
    back: () => {
      if (step === 0) setChannel(null);
      else setStep(step - 1);
    },
    next: () => setStep(step + 1),
    done: (proved) => {
      if (channel && proved) {
        toast.show(
          t("addChannel.live", { channel: t(CHANNEL_COPY[channel].name) }),
        );
      }
      onDone?.();
      onClose();
    },
    last: step === steps.length - 1,
  };
  return (
    <Modal
      open
      onClose={onClose}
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
            <Flow step={step} nav={nav} />
          </>
        ) : (
          <ChannelChoice
            value={picked}
            onChange={setPicked}
            onCancel={onClose}
            onNext={(chosen) => {
              setChannel(chosen);
              setStep(0);
            }}
          />
        )}
      </div>
    </Modal>
  );
}

/** Where the reader is. A trail, not a control: Back and Next walk it. */
function StepTrail({
  steps,
  step,
}: Readonly<{ steps: readonly MessageKey[]; step: number }>) {
  const t = useT();
  return (
    <Checklist variant="inline" label={t("addChannel.progress")}>
      {steps.map((key, index) => {
        let state: "done" | "current" | "open" = "open";
        if (index < step) state = "done";
        else if (index === step) state = "current";
        return <ChecklistStep key={key} state={state} title={t(key)} />;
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
      const { name, choice, off, mark: Mark } = CHANNEL_COPY[channel];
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
        mark: <Mark />,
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
        <Button onClick={onCancel}>{t("create.cancel")}</Button>
      </ActionRow>
    </>
  );
}
