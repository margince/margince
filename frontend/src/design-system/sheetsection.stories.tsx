// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { SheetSection } from "./sheetsection";
import { SheetStory } from "./sheetstory";

// A front page's section: a small-caps head over a thin rule, its stories under
// it, and no box. A table of figures, such as Payments, is parted by rules too.
const meta: Meta<typeof SheetSection> = {
  title: "Components/Layout and structure/Sheet section",
  component: SheetSection,
};
export default meta;

type Story = StoryObj<typeof SheetSection>;

const tasks = (
  <>
    <SheetStory
      size="brief"
      mark="act_now"
      kicker="Act now · Kessler AG"
      headline={<button type="button">Send the signed NDA</button>}
      dateline="Due today, 14:00"
    />
    <SheetStory
      size="brief"
      mark="scheduled"
      kicker="Scheduled · Brandt Logistik GmbH"
      headline={<button type="button">Call Mira about the pilot</button>}
      dateline="Tomorrow, 10:30"
    />
  </>
);

export const Default: Story = {
  args: {
    title: "Your tasks",
    action: (
      <button type="button" className="quiet-link">
        All tasks
      </button>
    ),
    children: tasks,
  },
};

export const Figures: Story = {
  args: {
    title: "Payments",
    children: (
      <table className="table">
        <thead>
          <tr>
            <th scope="col">Invoice</th>
            <th scope="col">Due</th>
            <th scope="col" className="t-num">
              Amount
            </th>
          </tr>
        </thead>
        <tbody>
          <tr>
            <td>Kessler AG</td>
            <td>Overdue 4 days</td>
            <td className="t-num">€12,400</td>
          </tr>
          <tr>
            <td>Hofmann &amp; Söhne</td>
            <td>Fri, 18 Dec</td>
            <td className="t-num">€3,950</td>
          </tr>
        </tbody>
      </table>
    ),
  },
};

export const Phone: Story = {
  ...Default,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

export const Dark: Story = { ...Default, globals: { theme: "dark" } };
