/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { BADGE_TONES, Button } from "./atoms";
import { ProviderMark } from "./provider-mark";
import {
  PROVIDER_ROW_TONES,
  ProviderList,
  ProviderListNote,
  ProviderRow,
  ProviderRowFolds,
} from "./providerrow";

afterEach(cleanup);

describe("ProviderRow", () => {
  it("draws the mark, the name and the status as a toned badge", () => {
    const { container } = render(
      <ProviderRow
        mark={<ProviderMark providerKey="google" />}
        name="Google"
        status={{ tone: "warning", label: "Needs attention" }}
      />,
    );

    expect(container.querySelector(".provider-row-mark svg")).not.toBeNull();
    expect(screen.getByText("Google")).toBeTruthy();
    const badge = screen.getByText("Needs attention").closest(".badge");
    expect(badge?.classList.contains("badge-warning")).toBe(true);
  });

  it("leaves out every slot it was not given, with no empty wrapper", () => {
    const { container } = render(
      <ProviderRow
        mark={<ProviderMark providerKey="google" />}
        name="Google"
      />,
    );

    for (const part of [
      ".badge",
      ".provider-row-account",
      ".provider-row-facts",
      ".provider-row-reason",
      ".provider-row-actions",
      ".provider-row-body",
    ]) {
      expect(container.querySelector(part), part).toBeNull();
    }
  });

  it("draws no actions box when the verbs were withheld as false", () => {
    const { container } = render(
      <ProviderRow mark={null} name="Read only" action={false} menu={false} />,
    );

    expect(container.querySelector(".provider-row-actions")).toBeNull();
  });

  it("puts the one verb before the overflow menu, and children after the row's text", () => {
    const { container } = render(
      <ProviderRow
        mark={<ProviderMark providerKey="microsoft" />}
        name="Microsoft 365"
        account="admin@demo.test"
        facts="Synced 4 minutes ago"
        action={<Button>Reconnect</Button>}
        menu={<Button>More</Button>}
      >
        <p>Importing past email</p>
      </ProviderRow>,
    );

    const actions = container.querySelector(".provider-row-actions");
    expect(actions).not.toBeNull();
    const verbs = within(actions as HTMLElement)
      .getAllByRole("button")
      .map((button) => button.textContent);
    expect(verbs).toEqual(["Reconnect", "More"]);
    expect(screen.getByText("admin@demo.test")).toBeTruthy();
    expect(screen.getByText("Synced 4 minutes ago")).toBeTruthy();

    const text = container.querySelector(".provider-row-text");
    const body = screen.getByText("Importing past email");
    expect(body.closest(".provider-row-body")).not.toBeNull();
    // DOCUMENT_POSITION_FOLLOWING: the body comes after the row's text.
    expect(
      (text as Node).compareDocumentPosition(body) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("makes the name a heading only when asked", () => {
    const { rerender } = render(
      <ProviderRow mark={null} name="Google" headingLevel="h3" />,
    );
    expect(
      screen.getByRole("heading", { level: 3, name: "Google" }),
    ).toBeTruthy();

    rerender(<ProviderRow mark={null} name="Google" />);
    expect(screen.queryByRole("heading")).toBeNull();
  });

  it("draws the reason as one caption line after the facts", () => {
    const { container } = render(
      <ProviderRow
        mark={null}
        name="Microsoft 365"
        status={{ tone: "warning", label: "Needs attention" }}
        facts="Mail"
        reason="Microsoft stopped accepting the sign-in."
        action={<Button variant="primary">Reconnect</Button>}
      />,
    );

    const reason = screen.getByText("Microsoft stopped accepting the sign-in.");
    expect(reason.classList.contains("t-caption")).toBe(true);
    const facts = container.querySelector(".provider-row-facts") as Node;
    expect(
      facts.compareDocumentPosition(reason) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("makes every name in a list an h3 unless the list or the row says otherwise", () => {
    render(
      <>
        <ProviderList>
          <ProviderRow mark={null} name="Google" />
          <ProviderRow mark={null} name="Microsoft 365" headingLevel="h4" />
        </ProviderList>
        <ProviderList headingLevel="h4">
          <ProviderRow mark={null} name="Mail" />
        </ProviderList>
      </>,
    );

    expect(
      screen.getByRole("heading", { level: 3, name: "Google" }),
    ).toBeTruthy();
    expect(
      screen.getByRole("heading", { level: 4, name: "Microsoft 365" }),
    ).toBeTruthy();
    expect(
      screen.getByRole("heading", { level: 4, name: "Mail" }),
    ).toBeTruthy();
  });

  it("keeps a lone menu beside the name, and a row with a verb drops its verbs together", () => {
    render(
      <ProviderList>
        <ProviderRow
          mark={null}
          name="Menu only"
          menu={<Button>More</Button>}
        />
        <ProviderRow
          mark={null}
          name="With a verb"
          action={<Button>Reconnect</Button>}
          menu={<Button>More</Button>}
        />
      </ProviderList>,
    );
    const actionsOf = (name: string) =>
      screen
        .getByRole("heading", { name })
        .closest(".provider-row")
        ?.querySelector(".provider-row-actions");
    expect(actionsOf("Menu only")).toHaveClass("provider-row-actions-menu");
    expect(actionsOf("With a verb")).not.toHaveClass(
      "provider-row-actions-menu",
    );
  });

  it("keeps the verbs at the right edge on a phone only for a list that asks", () => {
    const { container } = render(
      <>
        <ProviderList>
          <ProviderRow mark={null} name="Google" />
        </ProviderList>
        <ProviderList verbsAtEnd>
          <ProviderRow mark={null} name="Zalo" />
        </ProviderList>
      </>,
    );
    const asked = container.querySelectorAll(".provider-list-verbs-end");
    expect(asked).toHaveLength(1);
    expect(asked[0]).toHaveTextContent("Zalo");
  });

  it("heads a row at h5 in a list under a group head", () => {
    render(
      <ProviderList headingLevel="h5">
        <ProviderRow mark={null} name="Account" />
      </ProviderList>,
    );
    expect(
      screen.getByRole("heading", { level: 5, name: "Account" }),
    ).toBeTruthy();
  });

  it("draws rows inside one list", () => {
    const { container } = render(
      <ProviderList>
        <ProviderRow mark={null} name="Google" />
        <ProviderRow mark={null} name="Microsoft 365" />
      </ProviderList>,
    );
    expect(
      container.querySelectorAll(".provider-list > .provider-row"),
    ).toHaveLength(2);
  });

  it("sets a note among the rows apart by the list's own hairline", () => {
    const { container } = render(
      <ProviderList>
        <ProviderRow mark={null} name="Google" />
        <ProviderListNote id="why">You may not change these.</ProviderListNote>
      </ProviderList>,
    );
    const note = screen.getByText("You may not change these.");
    expect(note.id).toBe("why");
    expect(note.classList.contains("t-caption")).toBe(true);
    expect(
      container.querySelector(".provider-list > p.provider-list-note"),
    ).toBe(note);
  });
});

describe("PROVIDER_ROW_TONES", () => {
  // A tone Badge does not know falls back to the neutral edge, so a failed
  // connection would read like one nobody has set up.
  it("is a subset of the Badge tones", () => {
    const badgeTones: readonly string[] = BADGE_TONES;
    for (const tone of PROVIDER_ROW_TONES) {
      expect(badgeTones, tone).toContain(tone);
    }
  });
});

describe("ProviderRowFolds", () => {
  const label = (name: string, open: boolean) =>
    `${open ? "Hide" : "Show"} details for ${name}`;

  function rows(round: number, open: boolean) {
    return (
      <ProviderRowFolds round={round} open={open} label={label}>
        <ProviderList>
          <ProviderRow
            mark={<ProviderMark providerKey="telegram" />}
            name="Company bot"
            status={{ tone: "success", label: "Capturing" }}
            facts={<span>Last message today</span>}
            action={<Button>Pause</Button>}
            menu={<Button>More for the bot</Button>}
          />
          <ProviderRow
            mark={<ProviderMark providerKey="whatsapp" />}
            name="WhatsApp"
            status={{ tone: "warning", label: "Needs attention" }}
            reason="Reconnect to capture again."
            menu={<Button>More for WhatsApp</Button>}
          />
          <ProviderRow
            mark={<ProviderMark providerKey="dispact" />}
            name="Dispact"
            facts={<span>Not set up</span>}
            action={<Button>Set up</Button>}
          />
        </ProviderList>
      </ProviderRowFolds>
    );
  }

  it("folds a connected account's facts and keeps its verbs on the line", () => {
    render(rows(0, false));

    const chevron = screen.getByRole("button", {
      name: "Show details for Company bot",
    });
    expect(chevron.getAttribute("aria-expanded")).toBe("false");
    const fold = document.getElementById(
      chevron.getAttribute("aria-controls") ?? "",
    );
    expect(fold?.hidden).toBe(true);
    expect(fold?.textContent).toContain("Last message today");
    expect(screen.getByRole("button", { name: "Pause" })).toBeVisible();
    expect(
      screen.getByRole("button", { name: "More for the bot" }),
    ).toBeVisible();

    fireEvent.click(chevron);
    expect(fold?.hidden).toBe(false);
    expect(
      screen.getByRole("button", { name: "Hide details for Company bot" }),
    ).toBeTruthy();
  });

  it("opens a row whose status needs someone, and leaves a row still to set up flat", () => {
    render(rows(0, false));

    expect(
      screen.getByRole("button", { name: "Hide details for WhatsApp" }),
    ).toBeTruthy();
    expect(screen.getByText("Reconnect to capture again.")).toBeVisible();
    expect(screen.queryByRole("button", { name: /details for Dispact/ })).toBe(
      null,
    );
    expect(screen.getByText("Not set up")).toBeVisible();
  });

  it("opens and closes every row on a new round, then hears the reader again", () => {
    const { rerender } = render(rows(0, false));

    rerender(rows(1, true));
    expect(
      screen.getByRole("button", { name: "Hide details for Company bot" }),
    ).toBeTruthy();

    fireEvent.click(
      screen.getByRole("button", { name: "Hide details for Company bot" }),
    );
    expect(
      screen.getByRole("button", { name: "Show details for Company bot" }),
    ).toBeTruthy();

    rerender(rows(2, false));
    expect(
      screen.getByRole("button", { name: "Show details for WhatsApp" }),
    ).toBeTruthy();
  });

  it("opens a row on a press that lands on no control in it", () => {
    render(rows(0, false));

    fireEvent.click(screen.getByText("Company bot"));
    expect(
      screen.getByRole("button", { name: "Hide details for Company bot" }),
    ).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: "Pause" }));
    expect(
      screen.getByRole("button", { name: "Hide details for Company bot" }),
    ).toBeTruthy();
  });

  it("opens a green row that needs someone, and keeps its notice on the line", () => {
    render(
      <ProviderRowFolds round={0} open={false} label={label}>
        <ProviderList>
          <ProviderRow
            mark={<ProviderMark providerKey="zalo" />}
            name="Zalo"
            status={{ tone: "success", label: "Receiving" }}
            reason="2 files could not be filed."
            attention
            menu={<Button>More for Zalo</Button>}
          />
          <ProviderRow
            mark={<ProviderMark providerKey="whatsapp" />}
            name="Sales line"
            status={{ tone: "success", label: "Receiving" }}
            facts={<span>Read by Sales</span>}
            notice={<p role="status">3 events sent again.</p>}
            menu={<Button>More for the sales line</Button>}
          />
        </ProviderList>
      </ProviderRowFolds>,
    );

    expect(screen.getByText("2 files could not be filed.")).toBeVisible();
    expect(
      screen.getByRole("button", { name: "Show details for Sales line" }),
    ).toBeTruthy();
    expect(screen.getByText("Read by Sales")).not.toBeVisible();
    expect(screen.getByRole("status")).toHaveTextContent(
      "3 events sent again.",
    );
    expect(screen.getByRole("status")).toBeVisible();
  });

  it("hands focus to the chevron when a row closes on its own", () => {
    function zalo(tone: "warning" | "success") {
      return (
        <ProviderRowFolds round={0} open={false} label={label}>
          <ProviderRow
            mark={<ProviderMark providerKey="zalo" />}
            name="Zalo"
            status={{ tone, label: "Status" }}
            menu={<Button>More for Zalo</Button>}
          >
            <Button>Check again</Button>
          </ProviderRow>
        </ProviderRowFolds>
      );
    }
    const { rerender } = render(zalo("warning"));
    screen.getByRole("button", { name: "Check again" }).focus();

    rerender(zalo("success"));

    expect(document.activeElement).toBe(
      screen.getByRole("button", { name: "Show details for Zalo" }),
    );
  });
});
