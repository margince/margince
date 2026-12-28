import { expect, test } from "@playwright/test";
import type { components } from "../src/api/schema";
import { en } from "../src/i18n/en";
import { callDeals, mockCallHome } from "./homeoutcomes";

test.use({ locale: "en-US" });
test.skip(
  Boolean(process.env.BASE_URL),
  "The overnight proposal comes from a demo fixture.",
);
const task = "00000000-0000-4000-8000-000000000012";
const mail = "00000000-0000-4000-8000-000000000013";
const at = "2026-12-10T09:12:00Z";
const move: components["schemas"]["WorklistMove"] = {
  action: "draft_reply",
  intent: "follow_up",
  work_id: "task:" + task,
  task_id: task,
  task_version: 2,
  activity_id: mail,
  direction: "outbound",
  basis: {
    kind: "email",
    scope: "deal",
    source_activity_id: mail,
    source_version: 3,
    source_at: at,
    source_precision: "instant",
    evaluated_at: at,
    policy_version: "1",
  },
};
const title = "Follow up on the offer";
for (const state of ["absent", "current", "stale"])
  test(`the dock keeps the proposal and the guard when the review is ${state}`, async ({
    page,
  }) => {
    const stale = state === "stale";
    await page.clock.setFixedTime(new Date("2026-12-11T09:12:00Z"));
    const deal = {
      ...callDeals[0],
      action: {
        kind: "open_task" as const,
        task_id: task,
        task_subject: title,
        label: { verb: "Open task" },
        follow_up_move: move,
      },
    };
    const obligation = "activity:" + task;
    await mockCallHome(page, {
      deals: [deal],
      review:
        state === "absent"
          ? undefined
          : {
              coverage: "complete",
              first: obligation,
              decisions: [
                {
                  obligation,
                  action: "act",
                  why: "The buyer is waiting for prices.",
                },
              ],
            },
    });
    const writes: string[] = [];
    const drafts: unknown[] = [];
    page.on("request", (r) => {
      if (r.method() === "POST") writes.push(new URL(r.url()).pathname);
    });
    await page.route("**/activities/" + task, (r) =>
      r.fulfill({
        json: {
          id: task,
          kind: "task",
          task_type: "review",
          is_done: false,
          version: stale ? 3 : 2,
          source_activity_id: mail,
          subject: title,
          follow_up_move: move,
        },
      }),
    );
    await page.route("**/activities/" + mail, (r) =>
      r.fulfill({
        json: {
          id: mail,
          kind: "email",
          direction: "outbound",
          subject: "Proposal",
          body: "Here is our offer.",
          occurred_at: at,
          occurred_precision: "instant",
          version: 3,
          content_state: "available",
        },
      }),
    );
    await page.route("**/activities/" + mail + "/reply-recipient", (r) =>
      r.fulfill({
        json: { full_name: "Mira Vogel", address: "mira@buyer.example" },
      }),
    );
    await page.route("**/mail-drafts?*", (r) => r.fulfill({ status: 204 }));
    await page.route("**/activities/" + mail + "/draft-email", async (r) => {
      drafts.push(r.request().postDataJSON());
      await r.fulfill({
        json: {
          ai_generated: true,
          subject: "Re: Proposal",
          body: "Would you like to discuss the offer?",
          to: ["mira@buyer.example"],
          reasoning: [],
          voice_degraded: false,
        },
      });
    });
    await page.goto("/");
    const button = page
      .getByRole("button", {
        name: en["worklist.verb.draft_follow_up_now"],
        exact: true,
      })
      .first();
    await button.click();
    if (stale) {
      await expect(
        page.getByText(en["worklist.ask.task_unchecked"]).first(),
      ).toBeVisible();
      expect(drafts).toEqual([]);
    } else {
      await expect(
        page.getByText("Would you like to discuss the offer?").first(),
      ).toBeVisible();
      expect(drafts).toMatchObject([
        {
          follow_up_guard: {
            task_id: task,
            task_version: 2,
            source_version: 3,
          },
          intent: expect.stringContaining(title),
        },
      ]);
    }
    expect(
      writes.filter((w) => w.includes("send-email") || w.includes("complete")),
    ).toEqual([]);
  });
