// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../../api/schema";
import { Panel } from "../../design-system/panel";
import { SettingList } from "../../design-system/settingrow";
import { useToast } from "../../design-system/toast";
import { type Locale, translate } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { SignatureSettingRow } from "./settingssignaturerow";

function SignatureRow() {
  const toast = useToast();
  return (
    <Panel>
      <SettingList bleed="settings">
        <SignatureSettingRow toast={toast} />
      </SettingList>
    </Panel>
  );
}
function signatureStory(html = "", locale: Locale = "en") {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /me/email-signature": () =>
        jsonResponse({
          body: "Mira Voss",
          html,
          title: "Head of Sales",
          phone: "+49 711 555 0100",
          template_active: true,
        }),
      "POST /emails:sign-off": () =>
        jsonResponse({
          text: "Mira Voss",
          html:
            html ||
            "<p><b>Mira Voss</b><br>Head of Sales<br>+49 711 555 0100</p>",
          kind: html ? "signature" : "template",
        }),
    });
    return (
      <StoryProviders locale={locale}>
        <SignatureRow />
      </StoryProviders>
    );
  };
}
const render = signatureStory();
const meta = {
  title: "Settings/You/Account/Signature row",
  component: SignatureRow,
  parameters: { layout: "padded" },
} satisfies Meta<typeof SignatureRow>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Saved: Story = { render };

type Read = () => Response | Promise<Response>;
const noSignature: components["schemas"]["EmailSignature"] = {
  body: "",
  html: "",
  title: "",
  phone: "",
  template_active: false,
};
function rowStory(read: Read, locale: Locale = "en"): Story {
  return {
    render: () => {
      installFetchStub({
        "GET /me": meRoute({}),
        "GET /me/email-signature": read,
        "POST /emails:sign-off": () =>
          jsonResponse({ text: "Best regards,\nMira Voss", kind: "closing" }),
      });
      return (
        <StoryProviders locale={locale}>
          <SignatureRow />
        </StoryProviders>
      );
    },
  };
}
export const Pending: Story = rowStory(() => new Promise<Response>(() => {}));
export const LoadFailed: Story = rowStory(() =>
  jsonResponse({ status: 500 }, 500),
);
export const LoadFailedGerman: Story = rowStory(
  () => jsonResponse({ status: 500 }, 500),
  "de",
);
export const Closing: Story = rowStory(() => jsonResponse(noSignature));
export const ClosingPhone: Story = {
  ...Closing,
  globals: { viewport: { value: "phone" } },
};
export const OwnText: Story = rowStory(() =>
  jsonResponse({ ...noSignature, body: "Mira Voss\nNorthwind Energy" }),
);
export const OwnHtml: Story = rowStory(() =>
  jsonResponse({ ...noSignature, html: "<p><b>Mira Voss</b></p>" }),
);

export const TemplateEditor: Story = {
  render,
  play: async ({ canvasElement }) => {
    // state: the editor dialog opens only on the Edit click.
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["settings.signatureEdit"],
      }),
    );
    await within(canvasElement.ownerDocument.body).findByRole("dialog");
  },
};

export const TemplateEditorDark: Story = {
  ...TemplateEditor,
  globals: { theme: "dark" },
};

function ownHtmlEditor(locale: Locale): Story {
  return {
    render: signatureStory("<p><b>Mira Voss</b><br>Head of Sales</p>", locale),
    play: async ({ canvasElement }) => {
      // state: the editor dialog opens only on the Edit click.
      await userEvent.click(
        await within(canvasElement).findByRole("button", {
          name: translate(locale, "settings.signatureEdit"),
        }),
      );
      await within(document.body).findByTitle(
        translate(locale, "settings.signaturePreview"),
      );
    },
  };
}
export const PersonalHtml: Story = ownHtmlEditor("en");
export const PersonalHtmlDark: Story = {
  ...PersonalHtml,
  globals: { theme: "dark" },
};
export const PersonalHtmlGerman: Story = ownHtmlEditor("de");
export const PersonalHtmlGermanDark: Story = {
  ...PersonalHtmlGerman,
  globals: { theme: "dark" },
};
export const PersonalHtmlVietnamese: Story = ownHtmlEditor("vi");
export const PersonalHtmlVietnameseDark: Story = {
  ...PersonalHtmlVietnamese,
  globals: { theme: "dark" },
};
