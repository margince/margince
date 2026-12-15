// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Checklist, ChecklistStep } from "../design-system/checklist";
import { NewTabMark, OffsiteLink } from "../design-system/offsitelink";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { VENDOR_CONSOLE, type Vendor } from "../lib/oauth-app";

type ConsoleStep = Readonly<{
  title: MessageKey;
  body: MessageKey;
  link?: Readonly<{ href: string; label: MessageKey }>;
}>;

/** Where in the vendor's console the redirect URIs go, for every screen that
 * lists them. */
export const REDIRECTS_HOW_TO = {
  slack: "oauthApp.drawer.slack.redirects",
  google: "oauthApp.drawer.google.step2Body",
  microsoft: "oauthApp.drawer.microsoft.step2Body",
  meta: "oauthApp.drawer.meta.redirects",
} as const satisfies Record<Vendor, MessageKey>;

// Meta's own guide to the Tech Provider onboarding a shared app's business
// must finish before any other business can sign up through it.
const META_TECH_PROVIDER_GUIDE =
  "https://developers.facebook.com/documentation/business-messaging/whatsapp/solution-providers/get-started-for-tech-providers";

// The vendor's console work in the order the console asks for it. The redirect
// step sits where each vendor's screens put it, and pasting the pair is last.
const VENDOR_STEPS: Readonly<
  Record<
    Vendor,
    Readonly<{
      before: readonly ConsoleStep[];
      redirects: MessageKey;
      /** The redirect step's title, when the vendor's screen does more there. */
      redirectsTitle?: MessageKey;
      after: readonly ConsoleStep[];
      paste: Readonly<{ title: MessageKey; body: MessageKey }>;
    }>
  >
> = {
  slack: {
    before: [
      {
        title: "oauthApp.drawer.slack.step1Title",
        body: "oauthApp.drawer.slack.step1Body",
        link: {
          href: VENDOR_CONSOLE.slack,
          label: "oauthApp.drawer.slack.step1Link",
        },
      },
    ],
    redirects: REDIRECTS_HOW_TO.slack,
    after: [
      {
        title: "oauthApp.drawer.slack.scopesTitle",
        body: "oauthApp.drawer.slack.scopesBody",
      },
    ],
    paste: {
      title: "oauthApp.drawer.step3Title",
      body: "oauthApp.drawer.slack.pasteBody",
    },
  },
  google: {
    before: [
      {
        title: "oauthApp.drawer.google.step1Title",
        body: "oauthApp.drawer.google.step1Body",
        link: {
          href: VENDOR_CONSOLE.google,
          label: "oauthApp.drawer.google.step1Link",
        },
      },
      {
        title: "oauthApp.steps.google.apisTitle",
        body: "oauthApp.steps.google.apisBody",
        link: {
          href: "https://console.cloud.google.com/apis/library",
          label: "oauthApp.steps.google.apisLink",
        },
      },
    ],
    redirects: REDIRECTS_HOW_TO.google,
    after: [],
    paste: {
      title: "oauthApp.drawer.step3Title",
      body: "oauthApp.steps.google.pasteBody",
    },
  },
  microsoft: {
    before: [
      {
        title: "oauthApp.drawer.microsoft.step1Title",
        body: "oauthApp.drawer.microsoft.step1Body",
        link: {
          href: VENDOR_CONSOLE.microsoft,
          label: "oauthApp.drawer.microsoft.step1Link",
        },
      },
    ],
    redirects: REDIRECTS_HOW_TO.microsoft,
    after: [
      {
        title: "oauthApp.steps.microsoft.permissionsTitle",
        body: "oauthApp.steps.microsoft.permissionsBody",
      },
      {
        title: "oauthApp.steps.microsoft.secretTitle",
        body: "oauthApp.steps.microsoft.secretBody",
      },
    ],
    paste: {
      title: "oauthApp.steps.microsoft.pasteTitle",
      body: "oauthApp.steps.microsoft.pasteBody",
    },
  },
  meta: {
    before: [
      {
        title: "oauthApp.drawer.meta.beforeTitle",
        body: "oauthApp.drawer.meta.beforeBody",
        link: {
          href: META_TECH_PROVIDER_GUIDE,
          label: "oauthApp.drawer.meta.beforeLink",
        },
      },
      {
        title: "oauthApp.drawer.meta.step1Title",
        body: "oauthApp.drawer.meta.step1Body",
        link: {
          href: VENDOR_CONSOLE.meta,
          label: "oauthApp.drawer.meta.step1Link",
        },
      },
    ],
    redirects: REDIRECTS_HOW_TO.meta,
    redirectsTitle: "oauthApp.drawer.meta.loginTitle",
    after: [
      {
        title: "oauthApp.drawer.meta.signupTitle",
        body: "oauthApp.drawer.meta.signupBody",
      },
      {
        title: "oauthApp.drawer.meta.webhookTitle",
        body: "oauthApp.drawer.meta.webhookBody",
      },
    ],
    paste: {
      title: "oauthApp.drawer.meta.pasteTitle",
      body: "oauthApp.drawer.meta.pasteBody",
    },
  },
};

function ConsoleSteps({ steps }: Readonly<{ steps: readonly ConsoleStep[] }>) {
  const t = useT();
  return steps.map((step) => (
    <ChecklistStep
      key={step.title}
      state="open"
      title={t(step.title)}
      caption={t(step.body)}
    >
      {step.link && (
        <OffsiteLink href={step.link.href}>
          {t(step.link.label)}
          <NewTabMark size={14} />
        </OffsiteLink>
      )}
    </ChecklistStep>
  ));
}

/**
 * What an admin does in the vendor's console to make the company's app. The
 * step after the console work takes the client ID and secret. Settings
 * and first run both show it, so the two cannot tell an admin different steps.
 * Every console step stays open: the product cannot see the vendor's console.
 */
export function OAuthAppSteps({
  provider,
  redirects,
  children,
  after,
}: Readonly<{
  provider: Vendor;
  /** The redirect URI table, loaded the way the host loads the app. */
  redirects: ReactNode;
  /** The fields that take the pair, as rows of the paste step's stack. */
  children: ReactNode;
  /** Steps the host adds once the pair is pasted, such as a check. */
  after?: ReactNode;
}>) {
  const t = useT();
  const steps = VENDOR_STEPS[provider];
  return (
    <Checklist>
      <ConsoleSteps steps={steps.before} />
      <ChecklistStep
        state="open"
        title={t(steps.redirectsTitle ?? "oauthApp.drawer.step2Title")}
        caption={t(steps.redirects)}
      >
        {redirects}
      </ChecklistStep>
      <ConsoleSteps steps={steps.after} />
      {/* The caption is the stack's first row, so the fields under it keep
          the stack's gap rather than a caption's. */}
      <ChecklistStep state="open" title={t(steps.paste.title)}>
        <div className="form-stack">
          <p className="t-caption">{t(steps.paste.body)}</p>
          {children}
        </div>
      </ChecklistStep>
      {after}
    </Checklist>
  );
}
