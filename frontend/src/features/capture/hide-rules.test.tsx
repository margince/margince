// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { takesPress } from "../../design-system/pressable";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { HIDE_RULE_MAX, type HideRule } from "../../lib/hiderules";
import {
  jsonResponse,
  type Routes,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import { HideRules } from "./hide-rules";

afterEach(cleanup);

function rule(id: string, scope: HideRule["scope"], value: string): HideRule {
  return { id, scope, value, created_at: "2026-09-01T09:15:00Z" };
}

const SENDER = rule("r1", "sender", "news@example.com");
const DOMAIN = rule("r2", "domain", "example.org");
const FULL = Array.from({ length: HIDE_RULE_MAX }, (_, i) =>
  rule(`f${i}`, "sender", `sender${i}@example.com`),
);

const removeName = ({ value }: HideRule) =>
  en["hideRules.remove"].replace("{value}", value);
const fullSentence = en["hideRules.full"].replace("{max}", "200");

const refused = (message: string) =>
  jsonResponse(
    {
      title: "Unprocessable",
      status: 422,
      code: "validation_error",
      detail: message,
      details: {
        errors: [{ field: "value", code: "invalid_hide_rule", message }],
      },
    },
    422,
  );

// The seat's rules as the server keeps them, so a write shows in the next read.
function openRules(
  initial: HideRule[],
  {
    routes = {},
    mayWrite = true,
  }: { routes?: Routes; mayWrite?: boolean } = {},
) {
  let rules = initial;
  const calls = stubApi({
    "GET /me": () =>
      jsonResponse(
        meFixture({ allow: { activity: mayWrite ? ["update"] : ["read"] } }),
      ),
    "GET /capture/hide-rules": () => jsonResponse({ data: rules }),
    "POST /capture/hide-rules": (body) => {
      const asked = body as Pick<HideRule, "scope" | "value">;
      const known = rules.find(
        (each) => each.scope === asked.scope && each.value === asked.value,
      );
      const made = known ?? rule("new", asked.scope, asked.value);
      if (!known) rules = [...rules, made];
      return jsonResponse(made);
    },
    "DELETE /capture/hide-rules/r1": () => {
      rules = rules.filter(({ id }) => id !== "r1");
      return new Response(null, { status: 204 });
    },
    ...routes,
  });
  render(
    <ToastProvider>
      <HideRules />
      <ToastRegion />
    </ToastProvider>,
  );
  return calls;
}

const user = () => userEvent.setup();

// The verb is refused until the session says what the reader may do.
async function readyVerb(name: string) {
  const verb = await screen.findByRole("button", { name });
  await waitFor(() => expect(takesPress(verb)).toBe(true));
  return verb;
}

async function addRule(
  who: ReturnType<typeof user>,
  value: string,
  scope?: string,
) {
  await who.click(await readyVerb(en["hideRules.add"]));
  const dialog = within(await screen.findByRole("dialog"));
  if (scope) await who.click(dialog.getByText(scope));
  if (value) await who.type(dialog.getByRole("textbox"), value);
  await who.click(dialog.getByRole("button", { name: en["hideRules.add"] }));
  return dialog;
}

describe("the standing hide rules", () => {
  it("lists each rule with what it matches, and says what a rule does not reach", async () => {
    openRules([SENDER, DOMAIN]);

    expect(await screen.findByText(SENDER.value)).toBeVisible();
    expect(screen.getByText(DOMAIN.value)).toBeVisible();
    expect(screen.getByText(en["hideRules.scope.sender"])).toBeVisible();
    expect(screen.getByText(en["hideRules.scope.domain"])).toBeVisible();
    expect(screen.getByText(en["hideRules.reach"])).toBeVisible();
    expect(screen.getByText(en["hideRules.spared"])).toBeVisible();
    expect(screen.getByText(en["hideRules.kept"])).toBeVisible();
  });

  it("says so when there is no rule yet", async () => {
    openRules([]);

    expect(await screen.findByText(en["hideRules.empty"])).toBeVisible();
  });

  it("offers a retry when the rules could not be read", async () => {
    let failing = true;
    openRules([], {
      routes: {
        "GET /capture/hide-rules": () =>
          failing
            ? jsonResponse({ title: "Internal Server Error" }, 500)
            : jsonResponse({ data: [SENDER] }),
      },
    });
    const retry = await screen.findByRole("button", {
      name: en["common.retry"],
    });
    expect(screen.queryByText(en["hideRules.empty"])).toBeNull();

    failing = false;
    await user().click(retry);
    expect(await screen.findByText(SENDER.value)).toBeVisible();
  });

  it("adds a rule from a sender", async () => {
    const calls = openRules([]);
    await addRule(user(), "  news@example.com ");

    expect(
      await screen.findByText("Rule in place for “news@example.com”"),
    ).toBeVisible();
    expect(await screen.findByText("news@example.com")).toBeVisible();
    expect(calls.find(({ method }) => method === "POST")?.body).toEqual({
      scope: "sender",
      value: "news@example.com",
    });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("adds a rule from a domain", async () => {
    const calls = openRules([]);
    await addRule(user(), "example.org", en["hideRules.scope.domain"]);

    expect(await screen.findByText("example.org")).toBeVisible();
    expect(calls.find(({ method }) => method === "POST")?.body).toEqual({
      scope: "domain",
      value: "example.org",
    });
  });

  it("keeps one rule when the reader asks for it twice", async () => {
    openRules([SENDER]);
    await screen.findByText(SENDER.value);
    await addRule(user(), SENDER.value);

    expect(
      await screen.findByText("Rule in place for “news@example.com”"),
    ).toBeVisible();
    expect(screen.getAllByText(SENDER.value)).toHaveLength(1);
  });

  it("holds the dialog open until the server has answered", async () => {
    let answer = (_: Response) => {};
    openRules([], {
      routes: {
        "POST /capture/hide-rules": () =>
          new Promise<Response>((resolve) => {
            answer = resolve;
          }),
      },
    });
    const who = user();
    const dialog = await addRule(who, SENDER.value);
    const cancel = dialog.getByRole("button", { name: en["create.cancel"] });
    await who.click(cancel);
    await who.keyboard("{Escape}");
    expect(cancel).toBeInTheDocument();

    answer(refused("give one email address"));
    expect(
      await dialog.findByText(en["captureValue.refusedAddress"]),
    ).toBeVisible();
  });

  it("asks for a value before it sends anything", async () => {
    const calls = openRules([]);
    const dialog = await addRule(user(), "");

    expect(dialog.getByRole("textbox")).toBeInvalid();
    expect(calls.some(({ method }) => method === "POST")).toBe(false);
  });

  it.each([
    {
      name: "a value that is no address",
      scope: en["hideRules.scope.sender"],
      reason: "give one email address",
      says: en["captureValue.refusedAddress"],
    },
    {
      name: "a value that is no domain",
      scope: en["hideRules.scope.domain"],
      reason: "give one mail domain such as example.com",
      says: en["captureValue.refusedDomain"],
    },
    {
      name: "a list that filled up elsewhere",
      scope: en["hideRules.scope.sender"],
      reason: "a seat keeps at most 200 rules; lift one first",
      says: fullSentence,
    },
  ])(
    "keeps the dialog open and says why for $name",
    async ({ scope, reason, says }) => {
      openRules([], {
        routes: { "POST /capture/hide-rules": () => refused(reason) },
      });
      const dialog = await addRule(user(), "nope", scope);

      expect(await dialog.findByText(says)).toBeVisible();
      expect(dialog.getByRole("textbox")).toHaveValue("nope");
    },
  );

  it("removes a rule, says its threads stay hidden, and undoes it", async () => {
    const calls = openRules([SENDER]);
    const who = user();
    await who.click(await readyVerb(removeName(SENDER)));

    expect(await screen.findByText(en["hideRules.removed"])).toBeVisible();
    await waitFor(() => expect(screen.queryByText(SENDER.value)).toBeNull());

    await who.click(screen.getByRole("button", { name: en["common.undo"] }));
    expect(await screen.findByText(en["hideRules.restored"])).toBeVisible();
    expect(await screen.findByText(SENDER.value)).toBeVisible();
    expect(calls.find(({ method }) => method === "POST")?.body).toEqual({
      scope: "sender",
      value: SENDER.value,
    });
  });

  it("keeps each removal pending on its own row", async () => {
    openRules([SENDER, DOMAIN], {
      routes: {
        "DELETE /capture/hide-rules/r1": () => new Promise<Response>(() => {}),
        "DELETE /capture/hide-rules/r2": () => new Promise<Response>(() => {}),
      },
    });
    const who = user();
    const first = await readyVerb(removeName(SENDER));
    const second = await readyVerb(removeName(DOMAIN));
    await who.click(first);
    await who.click(second);

    await waitFor(() => expect(second).toHaveAttribute("aria-busy", "true"));
    expect(first).toHaveAttribute("aria-busy", "true");
  });

  it("moves focus to a rule when the add fills the list", async () => {
    openRules(FULL.slice(1));
    await addRule(user(), SENDER.value);

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: removeName(FULL[1]) }),
      ).toHaveFocus(),
    );
  });

  it("reads the list again when a rule was already gone", async () => {
    let gone = false;
    openRules([SENDER], {
      routes: {
        "GET /capture/hide-rules": () =>
          jsonResponse({ data: gone ? [] : [SENDER] }),
        "DELETE /capture/hide-rules/r1": () => {
          gone = true;
          return jsonResponse(
            { title: "Not Found", status: 404, code: "not_found" },
            404,
          );
        },
      },
    });
    await user().click(await readyVerb(removeName(SENDER)));

    expect(await screen.findByText(en["hideRules.empty"])).toBeVisible();
    expect(screen.queryByText(en["hideRules.removed"])).toBeNull();
  });

  it("refuses another rule at the cap and still lets one go", async () => {
    openRules(FULL);

    const add = await screen.findByRole("button", {
      name: en["hideRules.add"],
    });
    await waitFor(() => expect(add).toHaveAccessibleDescription(fullSentence));
    expect(add).toHaveAttribute("aria-disabled", "true");
    expect(await readyVerb(removeName(FULL[0]))).toBeEnabled();
  });

  it("shows a reader who may not change mail the rules, no verb, and why once", async () => {
    openRules([SENDER], { mayWrite: false });
    expect(await screen.findByText(SENDER.value)).toBeVisible();
    expect(await screen.findAllByText(en["hideRules.readOnly"])).toHaveLength(
      1,
    );
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByText(en["hideRules.addLabel"])).toBeNull();
  });

  it("draws no empty list for that reader while there is no rule", async () => {
    openRules([], { mayWrite: false });
    expect(await screen.findByText(en["hideRules.empty"])).toBeVisible();
    expect(await screen.findByText(en["hideRules.readOnly"])).toBeVisible();
    expect(screen.queryByTestId("hide-rules")).toBeNull();
  });
});
