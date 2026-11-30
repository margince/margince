import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { expect, screen, userEvent, waitFor } from "storybook/test";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { SaveReportingDialog } from "./reporting.save";
import {
  reportingStoryEvaluation,
  reportingStoryRoutes,
} from "./reporting.story-fixtures";

const meta: Meta = { title: "Records/Reports/Analytics/Save report" };
export default meta;
type Story = StoryObj;
function Preview() {
  const [open, setOpen] = useState(true);
  return open ? (
    <SaveReportingDialog
      selection={reportingStoryEvaluation.selection}
      onClose={() => setOpen(false)}
      onSaved={() => setOpen(false)}
    />
  ) : (
    <p>Dialog closed</p>
  );
}
export const Default: Story = {
  render: () => {
    installFetchStub(reportingStoryRoutes());
    return (
      <StoryProviders>
        <Preview />
      </StoryProviders>
    );
  },
};

/** Customise open overflows the dialog at a desktop height: the field stack
 *  scrolls and every row keeps its own height, the toggle included. */
export const Customize: Story = {
  ...Default,
  play: async () => {
    // browser: layout, the field stack scrolls and the toggle keeps its own height
    const dialog = await screen.findByRole("dialog");
    const toggle = await screen.findByRole("button", {
      name: englishCopy["reporting.customize"],
    });
    await userEvent.click(toggle);
    await screen.findByRole("group", { name: "Metrics" });
    const stack = dialog.querySelector<HTMLElement>(":scope > .form-stack");
    if (!stack) throw new Error("The dialog drew no field stack.");
    await waitFor(() =>
      expect(stack.scrollHeight).toBeGreaterThan(stack.clientHeight),
    );
    await expect(toggle.offsetHeight).toBeGreaterThanOrEqual(
      toggle.scrollHeight,
    );
  },
};

/** Charts and order open: each card carries a handle to drag it or move it
 *  with the arrow keys, and each section its own move buttons. */
export const ChartsAndOrder: Story = {
  ...Default,
  play: async () => {
    // state: the move buttons exist only once Customize and its Charts and order are opened
    await userEvent.click(
      await screen.findByRole("button", {
        name: englishCopy["reporting.customize"],
      }),
    );
    await userEvent.click(
      screen.getByText(englishCopy["reporting.blocks"], {
        selector: ".disclosure-label",
      }),
    );
    await screen.findAllByRole("button", { name: /^Move .*, 1 of / });
  },
};
