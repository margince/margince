/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../i18n/en";
import type { MetaAppCheck } from "../lib/oauth-app";
import { StoryProviders } from "../testing/story-utils";
import { MetaAppCheckLines } from "./meta-app-check";

afterEach(cleanup);

function show(check: MetaAppCheck) {
  render(
    <StoryProviders>
      <MetaAppCheckLines check={check} />
    </StoryProviders>,
  );
  return within(
    screen.getByRole("list", { name: en["oauthApp.metaCheck.label"] }),
  );
}

function lineOf(list: ReturnType<typeof show>, title: string) {
  const line = list.getByText(title).closest("li");
  if (line === null) throw new Error(`no line titled ${title}`);
  return line;
}

const AT_SIGNUP = {
  check: "signup_configuration",
  result: "at_first_signup",
} as const;

describe("the Meta app check lines", () => {
  it("ticks each passed line and names the app with the pair", () => {
    const list = show({
      appName: "Front desk messaging",
      lines: [
        { check: "app_secret", result: "passed" },
        { check: "webhook_messages", result: "passed" },
        { check: "webhook_smb_message_echoes", result: "passed" },
        AT_SIGNUP,
      ],
    });
    const pair = lineOf(list, en["oauthApp.metaCheck.pairPassed"]);
    expect(pair).toHaveClass("checklist-step-done");
    expect(pair).toHaveTextContent("App name: “Front desk messaging”");
    expect(lineOf(list, en["oauthApp.metaCheck.messages"])).toHaveClass(
      "checklist-step-done",
    );
    expect(lineOf(list, en["oauthApp.metaCheck.echoes"])).toHaveClass(
      "checklist-step-done",
    );
    const signup = lineOf(list, en["oauthApp.metaCheck.signup"]);
    expect(signup).toHaveClass("checklist-step-waiting");
    expect(signup).toHaveTextContent(en["oauthApp.metaCheck.atSignup"]);
    expect(signup).toHaveTextContent(en["oauthApp.metaCheck.signupHelp"]);
  });

  it("says the secret does not belong to the app id and leaves the rest not run", () => {
    const list = show({
      lines: [
        { check: "app_secret", result: "failed" },
        { check: "webhook_messages", result: "not_run" },
        { check: "webhook_smb_message_echoes", result: "not_run" },
        AT_SIGNUP,
      ],
    });
    const pair = lineOf(list, en["oauthApp.metaCheck.pairFailed"]);
    expect(pair).toHaveClass("checklist-step-open");
    expect(pair).toHaveTextContent(en["oauthApp.metaCheck.failed"]);
    expect(pair).toHaveTextContent(en["oauthApp.metaCheck.pairFailedHelp"]);
    const messages = lineOf(list, en["oauthApp.metaCheck.messages"]);
    expect(messages).toHaveClass("checklist-step-waiting");
    expect(messages).toHaveTextContent(en["oauthApp.metaCheck.notRun"]);
    expect(screen.queryByText(en["oauthApp.metaCheck.notRunHelp"])).toBeNull();
  });

  it("fails a missing messages field and only warns for a missing echoes field", () => {
    const list = show({
      appName: "Front desk messaging",
      lines: [
        { check: "app_secret", result: "passed" },
        { check: "webhook_messages", result: "failed" },
        { check: "webhook_smb_message_echoes", result: "warning" },
        AT_SIGNUP,
      ],
    });
    const messages = lineOf(list, en["oauthApp.metaCheck.messagesFailed"]);
    expect(messages).toHaveTextContent(en["oauthApp.metaCheck.failed"]);
    expect(messages).toHaveTextContent(
      en["oauthApp.metaCheck.messagesFailedHelp"],
    );
    const echoes = lineOf(list, en["oauthApp.metaCheck.echoesWarning"]);
    expect(echoes).toHaveTextContent(en["oauthApp.metaCheck.warning"]);
    expect(echoes).toHaveTextContent(
      en["oauthApp.metaCheck.echoesWarningHelp"],
    );
  });

  it("says Meta did not answer when nothing ran, and claims nothing", () => {
    const list = show({
      lines: [
        { check: "app_secret", result: "not_run" },
        { check: "webhook_messages", result: "not_run" },
        { check: "webhook_smb_message_echoes", result: "not_run" },
        AT_SIGNUP,
      ],
    });
    const pair = lineOf(list, en["oauthApp.metaCheck.pairUnchecked"]);
    expect(pair).toHaveClass("checklist-step-waiting");
    expect(pair).toHaveTextContent(en["oauthApp.metaCheck.notRun"]);
    expect(list.queryByText(en["oauthApp.metaCheck.pairPassed"])).toBeNull();
    expect(screen.getByText(en["oauthApp.metaCheck.notRunHelp"])).toBeVisible();
  });

  it("says Meta did not answer when it stopped after the secret passed", () => {
    const list = show({
      appName: "Front desk messaging",
      lines: [
        { check: "app_secret", result: "passed" },
        { check: "webhook_messages", result: "not_run" },
        { check: "webhook_smb_message_echoes", result: "not_run" },
        AT_SIGNUP,
      ],
    });
    const messages = lineOf(list, en["oauthApp.metaCheck.messages"]);
    expect(messages).toHaveTextContent(en["oauthApp.metaCheck.notRun"]);
    expect(screen.getByText(en["oauthApp.metaCheck.notRunHelp"])).toBeVisible();
  });

  // The counter draws a number only in an empty mark, and a line's place in
  // the list says nothing, so every result fills its mark.
  it("marks every line with a glyph, never its place in the list", () => {
    const list = show({
      lines: [
        { check: "app_secret", result: "passed" },
        { check: "webhook_messages", result: "failed" },
        { check: "webhook_smb_message_echoes", result: "warning" },
        AT_SIGNUP,
      ],
    });
    const lines = list.getAllByRole("listitem");
    cleanup();
    lines.push(
      ...show({
        lines: [{ check: "webhook_messages", result: "not_run" }],
      }).getAllByRole("listitem"),
    );
    expect(lines).toHaveLength(5);
    for (const line of lines) {
      expect(line.querySelector(".checklist-mark svg")).not.toBeNull();
    }
  });

  it("leaves out a check this client has no words for", () => {
    // Parsed, as a newer server's answer reaches this client.
    const newer: MetaAppCheck = JSON.parse(
      '{"lines":[{"check":"app_secret","result":"passed"},{"check":"a_later_check","result":"passed"}]}',
    );
    const list = show(newer);
    expect(list.getAllByRole("listitem")).toHaveLength(1);
  });
});
