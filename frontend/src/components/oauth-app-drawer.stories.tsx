// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { LocaleProvider } from "../i18n";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import {
  OAuthAppDrawer,
  RedirectAddressesDialog,
  RemoveOAuthAppDialog,
} from "./oauth-app-drawer";

// The setup drawer and the two dialogs a stored app's menu opens. Google and
// Microsoft are both drawn because they differ in what the drawer asks: only
// Microsoft has a directory to pin.

const meta: Meta<typeof OAuthAppDrawer> = {
  title: "Settings/Company/Sign-in and security/Connector app setup",
  component: OAuthAppDrawer,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof OAuthAppDrawer>;

const CLIENT_ID = "111-abc.apps.googleusercontent.com";
const URIS = [
  {
    purpose: "sign_in",
    url: "https://api.brandt.example/v1/auth/oidc/google/callback",
  },
  {
    purpose: "mailbox_connect",
    url: "https://api.brandt.example/v1/connectors/gmail/callback",
  },
  {
    purpose: "calendar_connect",
    url: "https://api.brandt.example/v1/connectors/gcal/callback",
  },
];

function Served({
  app,
  children,
}: Readonly<{ app: unknown; children: ReactNode }>) {
  installFetchStub({
    // The resolved path, not the template: installFetchStub matches a route key
    // against the request's pathname by exact string. api.GET has already
    // substituted the provider, so a key still carrying `{provider}` matches
    // nothing and every story renders the fallback.
    "GET /installation/oauth-apps/google": () => jsonResponse(app),
    "GET /installation/oauth-apps/microsoft": () => jsonResponse(app),
    "GET /me": () =>
      jsonResponse({
        user: { email: "admin@brandt.example" },
        workspace_name: "Brandt Automotive GmbH",
        authorization: { capture_settings: ["read", "update"] },
      }),
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
}

const ENTRA_ID = "11111111-2222-3333-4444-555555555555";
const GRAPH_URIS = [
  {
    purpose: "sign_in",
    url: "https://api.brandt.example/v1/auth/oidc/microsoft/callback",
  },
  {
    purpose: "mailbox_connect",
    url: "https://api.brandt.example/v1/connectors/graph/callback",
  },
  {
    purpose: "calendar_connect",
    url: "https://api.brandt.example/v1/connectors/graphcal/callback",
  },
];

const noop = () => undefined;

/** The setup drawer on an installation with no Google app: three steps, the
 * redirect table, and Save waiting for both halves of the pair. */
export const SetupDrawerGoogle: Story = {
  render: () => (
    <Served
      app={{
        configured: false,
        client_id: "",
        source: "none",
        redirect_uris: URIS,
      }}
    >
      <OAuthAppDrawer provider="google" open onClose={noop} />
    </Served>
  ),
};

export const SetupDrawerGoogleDark: Story = {
  ...SetupDrawerGoogle,
  globals: { theme: "dark" },
};

/** Replacing a stored Microsoft app: the same drawer, opened with the client
 * id and directory in place, so a secret rotation is one field. */
export const ReplaceDrawerMicrosoft: Story = {
  render: () => (
    <Served
      app={{
        configured: true,
        client_id: ENTRA_ID,
        tenant: "99999999-8888-7777-6666-555555555555",
        source: "stored",
        redirect_uris: GRAPH_URIS,
      }}
    >
      <OAuthAppDrawer provider="microsoft" open onClose={noop} />
    </Served>
  ),
};

export const ReplaceDrawerMicrosoftDark: Story = {
  ...ReplaceDrawerMicrosoft,
  globals: { theme: "dark" },
};

const STORED_GOOGLE = {
  configured: true,
  client_id: CLIENT_ID,
  source: "stored",
  redirect_uris: URIS,
};

/** Removing a stored app: the impact list, then the typed phrase that unlocks
 * Remove app. */
export const RemoveGoogle: Story = {
  render: () => (
    <Served app={STORED_GOOGLE}>
      <RemoveOAuthAppDialog provider="google" open onClose={noop} />
    </Served>
  ),
};

export const RemoveGoogleDark: Story = {
  ...RemoveGoogle,
  globals: { theme: "dark" },
};

/** A stored app's redirect addresses on their own, from its menu. */
export const RedirectAddressesGoogle: Story = {
  render: () => (
    <Served app={STORED_GOOGLE}>
      <RedirectAddressesDialog provider="google" open onClose={noop} />
    </Served>
  ),
};

export const RedirectAddressesGoogleDark: Story = {
  ...RedirectAddressesGoogle,
  globals: { theme: "dark" },
};

const META_RETURN = {
  purpose: "channel_connect",
  url: "https://api.brandt.example/v1/channel-connections/whatsapp/signup/callback",
};

const NO_META_APP = {
  provider: "meta",
  configured: false,
  client_id: "",
  source: "none",
  locks: [],
  redirect_uris: [META_RETURN],
};

const STORED_META_APP = {
  ...NO_META_APP,
  configured: true,
  client_id: "4444333322221111",
  config_id: "1234567890",
  source: "stored",
};

const signupLine = { check: "signup_configuration", result: "at_first_signup" };

/** The Meta drawer over an app and the answer its check gives. */
function metaDrawer(app: unknown, check: unknown) {
  return () => {
    installFetchStub({
      "GET /installation/oauth-apps/meta": () => jsonResponse(app),
      "POST /installation/oauth-apps/meta/check": () => jsonResponse(check),
      "GET /me": meRoute({ capture_settings: ["read", "update"] }),
    });
    return (
      <StoryProviders>
        <OAuthAppDrawer provider="meta" open onClose={noop} />
      </StoryProviders>
    );
  };
}

/** No Meta app yet. It shows Before you start, the console steps in Meta's
 * order, the fields in Meta's words, and the check that runs after a save. */
export const MetaEmpty: Story = { render: metaDrawer(NO_META_APP, null) };

export const MetaEmptyDark: Story = {
  ...MetaEmpty,
  globals: { theme: "dark" },
};

/** A saved app while Meta does not answer: the save stands and every line
 * waits as not run. */
export const MetaSaved: Story = {
  render: metaDrawer(STORED_META_APP, {
    lines: [
      { check: "app_secret", result: "not_run" },
      { check: "webhook_messages", result: "not_run" },
      { check: "webhook_smb_message_echoes", result: "not_run" },
      signupLine,
    ],
  }),
};

/** Meta confirmed the pair, named the app and found both webhook fields. */
export const MetaCheckPassed: Story = {
  render: metaDrawer(STORED_META_APP, {
    appName: "Brandt front desk",
    lines: [
      { check: "app_secret", result: "passed" },
      { check: "webhook_messages", result: "passed" },
      { check: "webhook_smb_message_echoes", result: "passed" },
      signupLine,
    ],
  }),
};

export const MetaCheckPassedDark: Story = {
  ...MetaCheckPassed,
  globals: { theme: "dark" },
};

/** A secret of another app: the pair fails and nothing after it can run. */
export const MetaCheckFailed: Story = {
  render: metaDrawer(STORED_META_APP, {
    lines: [
      { check: "app_secret", result: "failed" },
      { check: "webhook_messages", result: "not_run" },
      { check: "webhook_smb_message_echoes", result: "not_run" },
      signupLine,
    ],
  }),
};

/** The pair holds, `messages` is missing and the echoes field only warns. */
export const MetaCheckWebhookFields: Story = {
  render: metaDrawer(STORED_META_APP, {
    appName: "Brandt front desk",
    lines: [
      { check: "app_secret", result: "passed" },
      { check: "webhook_messages", result: "failed" },
      { check: "webhook_smb_message_echoes", result: "warning" },
      signupLine,
    ],
  }),
};
