import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { StoryProviders } from "../testing/story-utils";
import { ConfinedAccountScreen } from "./confinement";

const meta: Meta<typeof ConfinedAccountScreen> = {
  title: "Signed out/Account confinement",
  component: ConfinedAccountScreen,
  parameters: { layout: "fullscreen" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: { kind: "must-enrol-mfa", onResolved: () => undefined },
};
export default meta;
type Story = StoryObj<typeof ConfinedAccountScreen>;
async function ready({ canvasElement }: { canvasElement: HTMLElement }) {
  // browser: css-visibility, the button shows once the page's intro has run
  const button = await within(canvasElement).findByRole("button", {
    name: "Set up",
  });
  // Waited for on the intro's own clock, which a loaded browser runs seconds
  // behind the wall clock. A cancelled intro renders its end state.
  await Promise.allSettled(introOf(button).map((intro) => intro.finished));
  await expect(button).toBeVisible();
}

/** The finite animations on the button or around it: the ones that bring it in. */
function introOf(button: Element): Animation[] {
  return document.getAnimations().filter((animation) => {
    const effect = animation.effect;
    return (
      effect instanceof KeyframeEffect &&
      effect.target?.contains(button) === true &&
      effect.getComputedTiming().endTime !== Infinity
    );
  });
}
export const MfaRequired: Story = { play: ready };
export const MfaRequiredDark: Story = {
  globals: { theme: "dark" },
  play: ready,
};

export const PasswordRequired: Story = {
  args: { kind: "must-change-password" },
};
export const PasswordRequiredDark: Story = {
  args: { kind: "must-change-password" },
  globals: { theme: "dark" },
};
