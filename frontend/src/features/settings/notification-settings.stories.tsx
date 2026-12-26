// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { SettingList } from "../../design-system/settingrow";
import { en } from "../../i18n/en";
import type { BrowserNotificationPermission } from "../../lib/notificationpermission";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  BrowserNotificationsRow,
  NotificationSettingsCard,
} from "./notification-settings";

// Where each class of notice reaches this seat. There is no permission story
// here: both endpoints read and write the reader's own rows, so no seat can be
// shown the dropdowns refused — which is why the fixtures below vary the
// CHOICES instead.

type Preference = { class: string; delivery: string; chosen: boolean };

function preference(
  notificationClass: string,
  delivery: string,
  chosen: boolean,
): Preference {
  return { class: notificationClass, delivery, chosen };
}

// The whole set, as the server always answers it, with the compiled defaults
// standing: approvals by email and everything else in the app.
function standingDefaults(): Preference[] {
  return [
    preference("approval_pending", "email", false),
    preference("website_lead", "email", false),
    preference("customer_chat", "in_app", false),
    preference("meeting_booking", "email", false),
    preference("automation", "in_app", false),
    preference("lead_sla", "email", false),
    preference("overnight", "email", false),
    preference("project_health", "in_app", false),
    preference("capture", "in_app", false),
    preference("system", "in_app", false),
    preference("coach", "in_app", false),
  ];
}

function story(items: Preference[], refuseWrites = false, mailSends = true) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /me/notification-preferences": () =>
        jsonResponse({ items, email_delivery_available: mailSends }),
      ...(refuseWrites && {
        "PUT /me/notification-preferences": () =>
          jsonResponse(
            {
              status: 422,
              code: "validation_error",
              detail: "That delivery is not offered for this kind.",
            },
            422,
          ),
      }),
    });
    return <Page />;
  };
}

function Page() {
  return (
    <StoryProviders>
      {/* A pick waits on the page's one save bar, as on Settings. */}
      <SavePageProvider>
        <div className="settings-stack">
          <NotificationSettingsCard />
        </div>
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>
  );
}

const meta: Meta<typeof NotificationSettingsCard> = {
  title: "Settings/You/Notifications/What reaches you",
  component: NotificationSettingsCard,
};
export default meta;
type Story = StoryObj<typeof NotificationSettingsCard>;

// First visit: nothing decided, every row sitting on the standing default.
export const StandingDefaults: Story = {
  render: story(standingDefaults()),
};

// No email on this installation. The page says so once, and a row says a mailed
// choice it holds is not sent. Nudges keep one choice and show it as words.
export const NoEmailOnThisInstallation: Story = {
  render: story(standingDefaults(), false, false),
};

export const NoEmailOnThisInstallationPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(standingDefaults(), false, false),
};

// With no mail, nudges keep one choice and show it as words. A stored
// once-a-day email stays on its dropdown and says it is not sent.
export const OneChoiceLeft: Story = {
  render: story(
    [
      preference("coach", "in_app", false),
      preference("automation", "digest", true),
    ],
    false,
    false,
  ),
};

// The read failed: one sentence, the request reference and Retry.
export const LoadFailed: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /me/notification-preferences": () =>
        jsonResponse({ status: 503, code: "service_unavailable" }, 503),
    });
    return <Page />;
  },
};

// Decisions the seat has made, beside classes still following the default. The
// two are drawn the same on purpose — what the row shows is what happens today,
// and a decided row is not a louder fact than an undecided one.
//
// Every pair here is one the server would actually answer with: `email` is the
// approval class's alone, so the batch is what a lead-SLA row reaches a mailbox
// by. A fixture holding a combination the product refuses would draw a control
// sitting on a value it does not offer, which is a face no reader can ever get
// to and the wrong thing to review a screen against.
export const DecidedBesideDefaults: Story = {
  render: story([
    preference("approval_pending", "in_app", true),
    preference("automation", "off", true),
    preference("lead_sla", "digest", true),
    preference("capture", "in_app", false),
    preference("system", "in_app", false),
    preference("coach", "digest", true),
  ]),
};

// A seat that has muted everything it may mute. Coaching is the exception and
// stays on a delivery, because the server refuses `off` for it — the row that
// cannot be switched off reads as an ordinary row with one fewer option.
export const AsQuietAsItGets: Story = {
  render: story([
    preference("approval_pending", "off", true),
    preference("automation", "off", true),
    preference("lead_sla", "off", true),
    preference("capture", "off", true),
    preference("system", "off", true),
    preference("coach", "in_app", false),
  ]),
};

// Ten dropdown faces down one column, in dark. The closed face is this card's
// only ink beside the labels, so a wrong control token shows here first.
export const StandingDefaultsDark: Story = {
  globals: { theme: "dark" },
  render: story(standingDefaults()),
};

export const StandingDefaultsPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story(standingDefaults()),
};

export const SaveRefused: Story = {
  render: story(standingDefaults(), true),
  play: async ({ canvasElement }) => {
    // state: a refusal answers only a saved pick, and no arg drafts or saves one
    const canvas = within(canvasElement);
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await canvas.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
    );
    await userEvent.click(await body.findByRole("option", { name: "Off" }));
    // The page writes through the save bar, so the choice alone drafts and
    // refuses nothing. The notice answers the write.
    await userEvent.click(await canvas.findByRole("button", { name: "Save" }));
    await canvas.findAllByRole("alert");
  },
};

// The browser notifications row in each answer a browser gives. Only the
// undecided browser offers Allow; the others say where the switch is.
function browserRow(permission: BrowserNotificationPermission) {
  return () => (
    <StoryProviders>
      <SettingList bleed="settings">
        <BrowserNotificationsRow permission={permission} onAllow={() => {}} />
      </SettingList>
    </StoryProviders>
  );
}

export const BrowserNotificationsUndecided: Story = {
  render: browserRow("default"),
};

export const BrowserNotificationsAllowed: Story = {
  render: browserRow("granted"),
};

export const BrowserNotificationsBlocked: Story = {
  render: browserRow("denied"),
};
