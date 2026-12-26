import type { Meta, StoryObj } from "@storybook/react-vite";
import { type ComponentProps, useEffect } from "react";
import { userEvent, within } from "storybook/test";
import { en } from "../i18n/en";
import { reauthenticate } from "../lib/reauthentication";
import { StoryProviders } from "../testing/story-utils";
import { ReauthenticationPrompt } from "./reauthprompt";

// The dialog opens only when a refused act asks for it. The prompt's own effect
// registers first, so this one can ask at once.
function Asked({
  providers,
}: Readonly<ComponentProps<typeof ReauthenticationPrompt>>) {
  useEffect(() => {
    void reauthenticate();
  }, []);
  return <ReauthenticationPrompt providers={providers} />;
}

const meta = {
  title: "Shell/Confirm it is you",
  component: ReauthenticationPrompt,
  render: (args) => (
    <StoryProviders>
      <Asked {...args} />
    </StoryProviders>
  ),
} satisfies Meta<typeof ReauthenticationPrompt>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Password: Story = {};

export const Code: Story = {
  play: async () => {
    // state: the code form appears only from a press, which no arg holds
    const page = within(document.body);
    await userEvent.click(
      await page.findByRole("button", { name: en["reauth.useCode"] }),
    );
    await page.findByRole("textbox", { name: en["mfa.code"] });
  },
};

/** A session that Google opened: the provider takes the password's place. */
export const Provider: Story = {
  args: { providers: [{ key: "google", label: "Continue with Google" }] },
};

export const ProviderDark: Story = {
  ...Provider,
  globals: { theme: "dark" },
};

export const Dark: Story = { globals: { theme: "dark" } };
