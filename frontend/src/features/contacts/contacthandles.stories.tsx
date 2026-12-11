import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import type { components } from "../../api/schema";
import { RecordDetails } from "../../design-system/recorddetails";
import { view } from "../../testing/contactpage.testkit";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { useContactAboutSections } from "./contactdetails";

type Email = components["schemas"]["ContactEmail"];

const meta: Meta = { title: "Records/Contact 360/About addresses" };
export default meta;
type Story = StoryObj;

const LONG =
  "procurement.department.vendor.onboarding@brandt-automotive-holdings.example";

const address = (id: string, value: string, position: number): Email => ({
  source: "manual",
  captured_by: "human:u-1",
  id,
  email: value,
  email_type: "work",
  is_primary: position === 0,
  position,
});

function About() {
  return (
    <RecordDetails
      sections={
        useContactAboutSections({
          ...view,
          contact: {
            ...view.contact,
            emails: [
              address("pe-1", LONG, 0),
              address("pe-2", "dana@brandt.example", 1),
            ],
            phones: [],
            primary_email: LONG,
          },
        }).sections
      }
    />
  );
}

// An address wider than the column keeps one line, cut with an ellipsis; its
// tip holds the whole address, and nothing runs past the column.
export const LongAddressCutsToOneLine: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ contact: ["read"] }, { seat: "full" }),
    });
    return (
      <StoryProviders>
        <div style={{ maxWidth: 320 }}>
          <About />
        </div>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // browser: layout, a long address keeps one line and is cut inside the column
    await document.fonts.ready;
    const link = await within(canvasElement).findByRole("link", { name: LONG });
    const line = document.createRange();
    line.selectNodeContents(link);
    // A cut line yields a box per fragment (kept text, ellipsis, span), so
    // count the distinct line tops instead of the boxes.
    const tops = new Set(
      [...line.getClientRects()].map((box) => Math.round(box.top)),
    );
    await expect(tops.size).toBe(1);
    await expect(link.scrollWidth).toBeGreaterThan(link.clientWidth);
    await expect(link.querySelector(`[title="${LONG}"]`)).not.toBeNull();
    await expect(canvasElement.scrollWidth).toBeLessThanOrEqual(
      canvasElement.clientWidth,
    );
  },
};

export const LongAddressCutsToOneLinePhone: Story = {
  ...LongAddressCutsToOneLine,
  tags: ["uat-phone"],
};
