// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { fn, userEvent, within } from "storybook/test";
import { type Locale, translate } from "../../i18n";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import type { EmailSignature } from "./settingssignature";
import { SignatureDialog } from "./settingssignaturedialog";

const stored: EmailSignature = {
  body: "Mira Voss\nNorthwind Energy",
  html: "",
  title: "Head of Sales",
  phone: "+49 711 555 0100",
  template_active: false,
};
const ownHtml = "<p><b>Mira Voss</b><br>Head of Sales</p>";

const meta = {
  title: "Settings/You/Account/Signature dialog",
  component: SignatureDialog,
  args: {
    opened: { signature: stored, nth: 0 },
    onClose: fn(),
    save: { mutate: fn(), isPending: false, error: null },
  },
} satisfies Meta<typeof SignatureDialog>;
export default meta;
type Story = StoryObj<typeof meta>;

function dialogStory(
  signature: Partial<EmailSignature> = {},
  locale: Locale = "en",
): Story {
  return {
    args: { opened: { signature: { ...stored, ...signature }, nth: 0 } },
    render: (args) => {
      installFetchStub({
        "GET /me": meRoute({}),
        "POST /emails:sign-off": () =>
          jsonResponse({ text: "Mira Voss", html: ownHtml, kind: "signature" }),
      });
      return (
        <StoryProviders locale={locale}>
          <SignatureDialog {...args} />
        </StoryProviders>
      );
    },
  };
}

export const PlainText: Story = dialogStory();
export const Template: Story = dialogStory({ template_active: true });
export const OwnHtml: Story = dialogStory({ html: ownHtml });
export const Saving: Story = {
  ...PlainText,
  args: {
    ...PlainText.args,
    save: { mutate: fn(), isPending: true, error: null },
  },
};

function droppingHtml(
  signature: Partial<EmailSignature> = {},
  locale: Locale = "en",
): Story {
  return {
    ...dialogStory({ html: ownHtml, ...signature }, locale),
    play: async ({ canvasElement }) => {
      // state: the warning shows only once the reader picks plain text.
      const dialog = within(canvasElement.ownerDocument.body);
      await userEvent.click(
        await dialog.findByRole("button", {
          name: translate(locale, "settings.signatureFormatText"),
        }),
      );
      await dialog.findByText(
        translate(locale, "settings.signatureHtmlDropped"),
      );
    },
  };
}
export const HtmlDropped: Story = droppingHtml();
export const HtmlDroppedDark: Story = {
  ...HtmlDropped,
  globals: { theme: "dark" },
};
export const HtmlDroppedTemplate: Story = droppingHtml({
  template_active: true,
});
export const HtmlDroppedGerman: Story = droppingHtml({}, "de");
