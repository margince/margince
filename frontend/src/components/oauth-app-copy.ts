// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Vendor } from "../lib/oauth-app";

// The drawer's per-vendor wording, as literal keys for the reason vendorCopy
// spells its own that way.
export const drawerCopy = {
  slack: {
    title: "oauthApp.drawer.slack.title",
    idLabel: "oauthApp.clientId",
    secretLabel: "oauthApp.clientSecret",
    intro: "oauthApp.drawer.slack.intro",
    value: "oauthApp.drawer.slack.value",
    unlockMail: "oauthApp.unlock.slack",
    save: "oauthApp.slack.save",
    removeTitle: "oauthApp.slack.removeConfirmTitle",
    removeSecret: "oauthApp.slack.removeSecret",
    removeUsedBy: "oauthApp.slack.removeUsedBy",
    removeOthers: "oauthApp.slack.removeOthers",
    removeSignIn: "oauthApp.slack.removeOthers",
  },
  google: {
    title: "oauthApp.drawer.google.title",
    idLabel: "oauthApp.clientId",
    secretLabel: "oauthApp.clientSecret",
    intro: "oauthApp.drawer.google.intro",
    value: "oauthApp.drawer.google.value",
    unlockMail: "oauthApp.unlock.gmail",
    save: "oauthApp.google.save",
    removeTitle: "oauthApp.google.removeConfirmTitle",
    removeSecret: "oauthApp.google.removeSecret",
    removeUsedBy: "oauthApp.google.removeUsedBy",
    removeOthers: "oauthApp.google.removeOthers",
    removeSignIn: "oauthApp.google.removeSignIn",
  },
  microsoft: {
    title: "oauthApp.drawer.microsoft.title",
    idLabel: "oauthApp.clientId",
    secretLabel: "oauthApp.clientSecret",
    intro: "oauthApp.drawer.microsoft.intro",
    value: "oauthApp.drawer.microsoft.value",
    unlockMail: "oauthApp.unlock.outlook",
    save: "oauthApp.microsoft.save",
    removeTitle: "oauthApp.microsoft.removeConfirmTitle",
    removeSecret: "oauthApp.microsoft.removeSecret",
    removeUsedBy: "oauthApp.microsoft.removeUsedBy",
    removeOthers: "oauthApp.microsoft.removeOthers",
    removeSignIn: "oauthApp.microsoft.removeSignIn",
  },
  meta: {
    title: "oauthApp.drawer.meta.title",
    // Meta's own words, as its App Dashboard shows them.
    idLabel: "oauthApp.appId",
    secretLabel: "oauthApp.appSecret",
    intro: "oauthApp.drawer.meta.intro",
    value: "oauthApp.drawer.meta.value",
    unlockMail: "oauthApp.unlock.whatsapp",
    save: "oauthApp.meta.save",
    removeTitle: "oauthApp.meta.removeConfirmTitle",
    removeSecret: "oauthApp.meta.removeSecret",
    removeUsedBy: "oauthApp.meta.removeUsedBy",
    removeOthers: "oauthApp.meta.removeOthers",
    removeSignIn: "oauthApp.meta.removeOthers",
  },
} as const;

// Slack and Meta apps serve messaging only: no calendar and no sign-in.
export const messagingOnly = (provider: Vendor) =>
  provider === "slack" || provider === "meta";
