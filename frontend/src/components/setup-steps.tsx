// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useRef, useState } from "react";
import { Button } from "../design-system/atoms";
import { Checklist, ChecklistStep } from "../design-system/checklist";
import { Heading } from "../design-system/heading";
import { Modal } from "../design-system/modal";
import { StatusBadge } from "../design-system/statusbadge";
import { accountNameOf } from "../format/connectorprovider";
import { formatNumber } from "../format/format";
import { type Locale, type Translator, useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { deferralDetail } from "../lib/deferral-detail";
import { navigate } from "../lib/router";
import { settingsHref } from "../lib/settingsrouting";
import {
  type ConnectPart,
  type SetupStep,
  type SetupStepId,
  stepDials,
} from "../lib/setup-checklist";
import {
  VOICE_FOCUS_PARAM,
  type VoiceSetupState,
  voiceFocusFor,
} from "../lib/voice-setup";

type Copy = MessageKey | Readonly<Record<ConnectPart, MessageKey>>;

const TITLE: Readonly<Record<SetupStepId, MessageKey>> = {
  model: "setup.step.model",
  connect: "setup.step.connect",
  region: "setup.step.region",
  ai: "setup.step.ai",
  voice: "setup.step.writingVoice",
  booking: "setup.step.booking",
};

const ACTION: Readonly<Record<SetupStepId, Copy>> = {
  model: "setup.action.model",
  connect: { mail: "setup.action.mail", calendar: "setup.action.calendar" },
  region: "setup.action.region",
  ai: "setup.action.ai",
  voice: "setup.action.voice",
  booking: "setup.action.booking",
};

const DONE: Partial<Record<SetupStepId, MessageKey>> = {
  region: "setup.step.regionDone",
  model: "setup.step.modelDone",
  voice: "setup.step.voiceDone",
};

// The region step has no caption: its fields state their own consequences.
const WHY: Readonly<Partial<Record<SetupStepId, Copy>>> = {
  model: "setup.caption.model",
  connect: { mail: "setup.caption.mail", calendar: "setup.caption.calendar" },
  ai: "setup.caption.ai",
  voice: "setup.caption.voiceSamples",
  booking: "setup.caption.booking",
};

const RECONNECT: Readonly<Record<ConnectPart, MessageKey>> = {
  mail: "setup.caption.mailReconnect",
  calendar: "setup.caption.calendarReconnect",
};

// The connect step's copy follows whichever half is still open.
function copyFor(copy: Copy, step: SetupStep): MessageKey {
  return typeof copy === "string" ? copy : copy[step.connect?.part ?? "mail"];
}

// A mailbox without a calendar to ask for is only a mail step.
function titleKey(step: SetupStep): MessageKey {
  return step.id === "connect" && step.connect?.withCalendar === false
    ? "setup.step.mail"
    : TITLE[step.id];
}

const REASON: Readonly<
  Record<Exclude<SetupStep["reason"], "needsReconnect" | null>, MessageKey>
> = {
  skipped: "setup.caption.calendarSkipped",
  needsVendor: "setup.caption.calendarNeedsVendor",
  waitsAdmin: "setup.caption.waitsAdmin",
  registerApp: "setup.caption.registerApp",
  needsCalendar: "setup.caption.bookingNeedsCalendar",
};

// The unfinished voice step's caption and verb for each state. An unknown
// state (the read failed) sends the reader to look rather than to add samples.
const VOICE_COPY: Readonly<
  Record<
    Exclude<VoiceSetupState, "active"> | "unknown",
    Readonly<{ caption: MessageKey; action: MessageKey }>
  >
> = {
  review: {
    caption: "setup.caption.voiceReview",
    action: "setup.action.voiceReview",
  },
  building: {
    caption: "setup.caption.voiceBuilding",
    action: "setup.action.voiceProgress",
  },
  deferred: {
    caption: "setup.caption.voiceDeferred",
    action: "setup.action.voiceProgress",
  },
  failed: {
    caption: "setup.caption.voiceFailed",
    action: "setup.action.voiceRetry",
  },
  ready: {
    caption: "setup.caption.voiceReady",
    action: "setup.action.voiceBuild",
  },
  needsSamples: {
    caption: "setup.caption.voiceSamples",
    action: "setup.action.voice",
  },
  unknown: {
    caption: "setup.caption.voiceUnknown",
    action: "setup.action.voiceOpen",
  },
};

function voiceCopy(step: SetupStep) {
  const state = step.voice?.state;
  return VOICE_COPY[
    state === undefined || state === "active" ? "unknown" : state
  ];
}

// A failed or deferred build quotes what the server recorded about it, and a
// thin corpus quotes the server's count of words still missing.
function voiceCaption(t: Translator, locale: Locale, step: SetupStep): string {
  const build = step.voice?.build;
  const recorded =
    build &&
    (step.voice?.state === "failed" || step.voice?.state === "deferred")
      ? deferralDetail(t, build)
      : null;
  const remaining = step.voice?.wordsRemaining;
  if (step.voice?.state === "needsSamples" && remaining) {
    return t("setup.caption.voice", { n: formatNumber(remaining, locale) });
  }
  const caption = t(voiceCopy(step).caption);
  return recorded ? `${caption} ${recorded}` : caption;
}

function reasonKey(step: SetupStep): MessageKey | undefined {
  if (step.reason === "needsReconnect") {
    return RECONNECT[step.connect?.part ?? "mail"];
  }
  if (step.reason) return REASON[step.reason];
  const why = WHY[step.id];
  return why === undefined ? undefined : copyFor(why, step);
}

function doneCaption(t: Translator, step: SetupStep): string {
  if (step.account) {
    const provider = t(accountNameOf(step.account.provider));
    return step.account.label
      ? t("setup.step.connectedAs", { address: step.account.label, provider })
      : provider;
  }
  if (step.id === "ai") {
    const name = step.agent?.name;
    return name
      ? t("setup.step.aiDone", { name })
      : t("setup.step.aiDoneUnnamed");
  }
  return t(DONE[step.id] ?? "setup.step.bookingDone");
}

function useCaption(): (step: SetupStep) => string | undefined {
  const t = useT();
  const { locale } = useLocale();
  return (step) => {
    if (step.state === "done") {
      return doneCaption(t, step);
    }
    if (step.id === "voice") return voiceCaption(t, locale, step);
    const key = reasonKey(step);
    return key === undefined ? undefined : t(key);
  };
}

/** The steps as the reminder and the settings home both draw them. */
export function SetupSteps({
  steps,
  count,
}: Readonly<{
  steps: readonly SetupStep[];
  count?: Readonly<{ done: number; total: number }>;
}>) {
  const t = useT();
  const caption = useCaption();
  return (
    <Checklist count={count}>
      {steps.map((step) => {
        const title = t(titleKey(step));
        // A blocked step waits on somebody else: the caption names who.
        if (
          step.state === "waiting" ||
          (step.blocked && step.state !== "done")
        ) {
          return (
            <ChecklistStep
              key={step.id}
              state="waiting"
              title={title}
              caption={caption(step)}
            />
          );
        }
        return (
          <ChecklistStep
            key={step.id}
            state={step.state}
            title={title}
            caption={caption(step)}
            action={<StepAction step={step} />}
          />
        );
      })}
    </Checklist>
  );
}

function StepAction({ step }: Readonly<{ step: SetupStep }>) {
  const t = useT();
  // Kept mounted once done, so the dialog can close and hand focus back.
  if (step.state === "done") {
    // The step title already carries the state as a word for a screen reader.
    return (
      <span aria-hidden="true">
        <StatusBadge kind="done" label={t("checklist.stepDone")} />
      </span>
    );
  }
  if (step.id === "voice") {
    // The page moves focus to the part the dial names. That holds even when
    // the reader is already on it.
    const focus = voiceFocusFor(step.voice?.state ?? null);
    return (
      <Button
        variant={step.state === "current" ? "primary" : undefined}
        onClick={() =>
          navigate(
            settingsHref(step.page),
            new Map([[VOICE_FOCUS_PARAM, focus]]),
          )
        }
      >
        {t(voiceCopy(step).action)}
      </Button>
    );
  }
  if (step.reason === "registerApp") {
    return (
      <Button
        variant={step.state === "current" ? "primary" : undefined}
        onClick={() => navigate(settingsHref(step.page, "apps"))}
      >
        {t("setup.action.registerApp")}
      </Button>
    );
  }
  return (
    <Button
      variant={step.state === "current" ? "primary" : undefined}
      onClick={() => navigate(settingsHref(step.page), stepDials(step.id))}
    >
      {t(
        step.reason === "needsReconnect"
          ? "connectors.reconnect"
          : copyFor(ACTION[step.id], step),
      )}
    </Button>
  );
}

/** What Margince reads and writes, said in a dialog over the checklist. */
export function PermissionsLink() {
  const t = useT();
  const titleId = useId();
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <>
      <Button
        ref={trigger}
        variant="link"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
      >
        {t("setup.permissions.title")}
      </Button>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        labelledBy={titleId}
        intent="confirm"
        returnFocusTo={() => trigger.current}
      >
        <Heading size="large" className="t-h2 modal-title">
          <span id={titleId}>{t("setup.permissions.title")}</span>
        </Heading>
        <ul className="form-stack">
          <li>{t("setup.permissions.reads")}</li>
          <li>{t("setup.permissions.writes")}</li>
          <li>{t("setup.permissions.undo")}</li>
        </ul>
        <div className="actions">
          <Button variant="primary" onClick={() => setOpen(false)}>
            {t("setup.permissions.confirm")}
          </Button>
        </div>
      </Modal>
    </>
  );
}
