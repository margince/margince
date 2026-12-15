// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { EmailReading, EmailText } from "./emailtext";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ACTIVITY = "01a05500-0000-7000-8000-0000000000a1";

function text(body: string, subject: string) {
  render(
    <LocaleProvider initial="en">
      <EmailText body={body} subject={subject} />
    </LocaleProvider>,
  );
}

describe("an email's text", () => {
  it("folds the quoted history behind a control that opens it", () => {
    text(
      "Tuesday works.\n\nOn Monday Ada wrote:\n> Can we meet on Tuesday?",
      "Re: Meeting",
    );
    const summary = screen
      .getByText(en["email.detail.showQuoted"])
      .closest("summary");
    expect(summary).toHaveAttribute("aria-expanded", "false");
    expect(summary?.lastElementChild).toHaveClass("expander-chevron");

    if (summary) fireEvent.click(summary);

    expect(summary).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByText(/Can we meet on Tuesday/)).toBeInTheDocument();
  });

  it("keeps an Outlook forward whole when only its subject says it forwards", () => {
    text(
      "FYI\n\nFrom: Ada\nSent: Monday\nTo: Sam\n\nCan we meet on Tuesday?",
      "FW: Meeting",
    );

    expect(screen.getByText(/Can we meet on Tuesday/)).toBeVisible();
    expect(screen.queryByText(en["email.detail.showQuoted"])).toBeNull();
  });

  it("keeps the keyboard on the press when the rendering ends in another paragraph", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              activity_id: ACTIVITY,
              source_language: "de",
              target_language: "en",
              body: "Tuesday works.",
              unchanged: false,
              model_used: "stub-model",
              generated_at: "2026-11-04T09:00:00Z",
            }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          ),
      ),
    );
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <EmailReading
            activityId={ACTIVITY}
            language="de"
            body={"Dienstag passt.\n\n--\nAnna Schmidt"}
            subject="Termin"
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const user = userEvent.setup();
    const press = screen.getByRole("button", {
      name: en["readerRendering.show"],
    });
    expect(press.closest(".emailtext__signoff")).not.toBeNull();
    press.focus();

    await user.keyboard("{Enter}");

    const back = await screen.findByRole("button", {
      name: en["readerRendering.showOriginal"],
    });
    expect(back.closest(".emailtext__main")).not.toBeNull();
    expect(back).toHaveFocus();
  });

  it("says there is no text for an empty body, and offers no rendering control", () => {
    render(
      <LocaleProvider initial="en">
        <EmailReading
          activityId="01a05500-0000-7000-8000-0000000000a1"
          language={null}
          body=""
          subject={null}
        />
      </LocaleProvider>,
    );

    expect(screen.getByText(en["email.thread.noText"])).toBeVisible();
    expect(
      screen.queryByRole("button", { name: en["readerRendering.show"] }),
    ).toBeNull();
  });
});
