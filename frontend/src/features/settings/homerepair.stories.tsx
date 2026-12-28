// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { SettingList } from "../../design-system/settingrow";
import { en as englishCopy } from "../../i18n/en";
import { suggestion } from "../../testing/dealsuggestion.fixture";
import { ReviewActionsProvider } from "../../testing/reviewactions";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HomeRepairControls } from "./homerepair";
import { RepairDeal } from "./homerepair.deal";
import {
  classificationRepairReview,
  dealRepairReview,
  proposalRepairReview,
  provenanceRepairReview,
  repairReview,
  resultRepairReview,
  suggestionRepairReview,
} from "./homerepair.fixtures";
import { MailSinceField } from "./homerepair.mail";

function example(
  canActivate: boolean,
  refused = false,
  preview = repairReview,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({
        data_task: ["read", "update"],
        activity: ["read", "update", "delete"],
        deal: ["read", "create"],
      }),
      ...Object.fromEntries(
        preview.tasks.map((task) => [
          `GET /${task.source === "suggestion" ? "deal-suggestions" : task.source === "approval" ? "approvals" : task.source === "deal" ? "deals" : "activities"}/${task.id}`,
          () =>
            jsonResponse(
              task.source === "suggestion"
                ? suggestion
                : {
                    id: task.id,
                    subject: "Prepare the account review",
                    summary: "Prepare the account review",
                  },
            ),
        ]),
      ),
      "POST /admin/home-repair/preview": () => jsonResponse(preview),
      "POST /admin/home-repair/activate": () =>
        refused
          ? jsonResponse({ code: "conflict", message: "Review changed." }, 409)
          : new Response(null, { status: 204 }),
    });
    return (
      <StoryProviders>
        <ReviewActionsProvider>
          <HomeRepairControls version={7} canActivate={canActivate} />
        </ReviewActionsProvider>
      </StoryProviders>
    );
  };
}
const meta = {
  title: "Settings/System/System health/Review automatic work",
  component: HomeRepairControls,
  args: { version: 7, canActivate: true },
} satisfies Meta<typeof HomeRepairControls>;
export default meta;
type Story = StoryObj<typeof meta>;

export const DealSuggestions: Story = {
  render: example(true, false, suggestionRepairReview),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after Preview is pressed; no arg opens it
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", {
        name: englishCopy["homeRepair.suggestions"],
      }),
    );
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await canvas.findByRole("button", { name: "Apply 1 reviewed change" });
  },
};

export const Review: Story = {
  render: example(true),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after Preview is pressed; no arg opens it
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await canvas.findByRole("button", { name: "Apply 1 reviewed change" });
  },
};
export const ReadOnly: Story = {
  render: example(false),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after Preview is pressed; no arg opens it
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await canvas.findByText(englishCopy["homeRepair.keepReview"]);
  },
};
export const ChangedSinceReview: Story = {
  render: example(true, true),
  play: async ({ canvasElement }) => {
    // state: the refusal follows only a pressed Preview and Apply; no arg reaches it
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await userEvent.click(
      await canvas.findByRole("button", {
        name: "Apply 1 reviewed change",
      }),
    );
    await canvas.findByRole("alert");
  },
};

export const DuplicateProposal: Story = {
  render: example(true, false, proposalRepairReview),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after Preview is pressed; no arg opens it
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("button", { name: "Proposals" }));
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await canvas.findByRole("button", { name: "Apply 1 reviewed change" });
  },
};

export const MessageClassification: Story = {
  render: example(true, false, classificationRepairReview),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after Preview is pressed; no arg opens it
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", {
        name: englishCopy["homeRepair.classifications"],
      }),
    );
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await canvas.findByText("Prepare the account review");
  },
};

export const SourceAndGeneratedDate: Story = {
  render: example(true, false, provenanceRepairReview),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after Preview is pressed; no arg opens it
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await canvas.findByRole("button", { name: "Apply 1 reviewed change" });
  },
};
export const SourceAndGeneratedDateDark: Story = {
  ...SourceAndGeneratedDate,
  globals: { theme: "dark" },
};

export const DealCorrections: Story = {
  render: example(true, false, dealRepairReview),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after a day is chosen and Preview is pressed
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.deals"] }),
    );
    await userEvent.type(
      canvas.getByLabelText(englishCopy["homeRepair.mailSince"]),
      "2026-05-01{Enter}",
    );
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await canvas.findByText(englishCopy["homeRepair.correction.closeDate"]);
  },
};

async function reviewSince(canvasElement: HTMLElement, pill: string) {
  const canvas = within(canvasElement);
  await userEvent.click(canvas.getByRole("button", { name: pill }));
  await userEvent.type(
    canvas.getByLabelText(englishCopy["homeRepair.mailSince"]),
    "2026-05-01{Enter}",
  );
  await userEvent.click(
    canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
}

export const ReplyResults: Story = {
  render: example(
    true,
    false,
    resultRepairReview("reply", "negative", "positive"),
  ),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after a day is chosen and Preview is pressed
    await reviewSince(canvasElement, englishCopy["homeRepair.replies"]);
    await within(canvasElement).findByText(
      "Current: Negative. Proposed: Positive.",
    );
  },
};

export const AttentionLabels: Story = {
  render: example(true, false, resultRepairReview("label", "other", "meeting")),
  play: async ({ canvasElement }) => {
    // state: the review list appears only after a day is chosen and Preview is pressed
    await reviewSince(canvasElement, englishCopy["homeRepair.labels"]);
    await within(canvasElement).findByText(
      "Current: Other. Proposed: Meeting.",
    );
  },
};

export const LabelsWithoutADay: Story = {
  render: example(true),
  play: async ({ canvasElement }) => {
    // state: the source is chosen by a press, so no arg reaches it
    const canvas = within(canvasElement);
    await userEvent.click(
      canvas.getByRole("button", { name: englishCopy["homeRepair.labels"] }),
    );
    await expect(
      canvas.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    ).toBeDisabled();
  },
};

export const DealSince: Story = {
  render: () => (
    <StoryProviders>
      <MailSinceField
        source="deal"
        value="2026-05-01"
        onChange={() => undefined}
      />
    </StoryProviders>
  ),
  play: async ({ canvasElement }) => {
    // state: the field is drawn with a day already chosen; no arg changes it
    const canvas = within(canvasElement);
    await canvas.findByLabelText(englishCopy["homeRepair.mailSince"]);
  },
};

// One correction the review writes, and one it only shows to the owner.
export const DealRow: Story = {
  render: () => {
    installFetchStub(
      Object.fromEntries(
        dealRepairReview.tasks.map(({ id }) => [
          `GET /deals/${id}`,
          () => jsonResponse({ id, name: "Support rollout" }),
        ]),
      ),
    );
    return (
      <StoryProviders>
        <SettingList>
          {dealRepairReview.tasks.map((task) => (
            <RepairDeal
              key={task.id}
              task={{
                ...task,
                corrections: task.corrections?.filter(({ correction }) =>
                  ["deal_close_date", "deal_amount"].includes(correction),
                ),
              }}
              reason={englishCopy["homeRepair.reason.dealCorrectionsReady"]}
              action={englishCopy["homeRepair.correctDeal"]}
            />
          ))}
        </SettingList>
      </StoryProviders>
    );
  },
};
