/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import type { WhatsAppSetup } from "./connectors.businessapi";
import { WhatsAppSetupFacts } from "./connectors.whatsappsetup";

afterEach(cleanup);

/** Renders the check's answer as it comes over the wire, where an older
 *  server sends no platform and a newer one may send one this client lacks. */
function facts(platform: string | undefined) {
  const setup: WhatsAppSetup = JSON.parse(
    JSON.stringify({
      subscribedNow: false,
      number: { id: "p1", displayPhoneNumber: "+49 30 1" },
      platform,
    }),
  );
  render(
    <LocaleProvider initial="en">
      <WhatsAppSetupFacts setup={setup} />
    </LocaleProvider>,
  );
}

function step(title: string) {
  const line = screen.getByText(title, { exact: false });
  const item = line.closest(".checklist-step");
  if (!(item instanceof HTMLElement))
    throw new Error("no step around the title");
  return item;
}

describe("the number's platform in Check setup", () => {
  it.each([
    ["cloud_api", "connectors.whatsapp.platformCloudApi"],
    ["coexistence", "connectors.whatsapp.platformCoexistence"],
  ] as const)("ticks %s as done", (platform, key) => {
    facts(platform);
    expect(step(en[key])).toHaveClass("checklist-step-done");
  });

  it("leaves a number on neither platform open, with what the admin does next", () => {
    facts("neither");
    const open = step(en["connectors.whatsapp.platformNeither"]);
    expect(open).toHaveClass("checklist-step-open");
    expect(open).toHaveTextContent(
      en["connectors.whatsapp.platformNeitherHelp"],
    );
  });

  it.each([
    ["no platform, from an older server", undefined],
    ["a platform this client does not know", "on_premise"],
  ])("shows no platform step for %s", (_, platform) => {
    facts(platform);
    expect(
      screen.queryByText(en["connectors.whatsapp.platformNeither"]),
    ).toBeNull();
    expect(
      screen.queryByText(en["connectors.whatsapp.platformCloudApi"]),
    ).toBeNull();
    expect(document.querySelectorAll(".checklist-step-open")).toHaveLength(0);
  });
});
