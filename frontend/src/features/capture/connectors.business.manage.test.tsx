/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { en } from "../../i18n/en";
import { mount, team } from "./connectors.business.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("puts Replace credentials first on a number whose deliveries are refused", async () => {
  mount("whatsapp", {
    accounts: [
      {
        id: "wa-demo",
        displayPhoneNumber: "+49 30 2",
        wabaId: "demo-waba",
        phoneNumberId: "demo-number",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "shared",
        refusedDeliveries: 12,
        refusedSince: "2026-11-02T09:00:00Z",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  expect(
    await screen.findByText(en["connectors.business.refused"]),
  ).toBeInTheDocument();
  expect(
    screen.getByText(/12 deliveries naming this number were refused/),
  ).toBeVisible();
  await user.click(
    screen.getByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    }),
  );
  const dialog = within(screen.getByRole("dialog"));
  expect(
    dialog.getByLabelText(en["connectors.business.appSecret"], {
      exact: false,
    }),
  ).toHaveAccessibleDescription(en["connectors.business.metaAppSecretHint"]);
  expect(
    dialog.getByText(en["connectors.business.replaceHelpWhatsApp"]),
  ).toBeVisible();
});

it("keeps Change readers in the menu of a number whose deliveries are refused", async () => {
  mount("whatsapp", {
    accounts: [
      {
        id: "wa-demo",
        displayPhoneNumber: "+49 30 2",
        wabaId: "demo-waba",
        phoneNumberId: "demo-number",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "shared",
        refusedDeliveries: 3,
        refusedSince: "2026-11-02T09:00:00Z",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  await screen.findByText(en["connectors.business.refused"]);
  await user.click(
    screen.getByRole("button", {
      name: /Actions.*\+49 30 2|\+49 30 2.*actions/i,
    }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.tgbiz.changeReaders"] }),
  );
  expect(screen.getByRole("dialog")).toBeInTheDocument();
  expect(
    screen.getAllByRole("button", {
      name: en["connectors.business.replaceCredentials"],
    }),
  ).toHaveLength(1);
});

it("sends a newly chosen reader team without changing the account's visibility", async () => {
  const nextTeam = {
    id: "018f3a1b-0000-7000-8000-0000000000e2",
    name: "Customer care",
  };
  const writes = mount("whatsapp", {
    teams: [team, nextTeam],
    accounts: [
      {
        id: "wa-demo",
        displayPhoneNumber: "+49 170 1234567",
        status: "connected",
        readerTeamId: team.id,
        mailVisibility: "held",
      },
    ],
  });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for +49 170 1234567" }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.tgbiz.changeReaders"] }),
  );
  await pickOption(
    user,
    screen.getByRole("combobox", {
      name: new RegExp(en["sharedMailboxes.readerTeam"]),
    }),
    nextTeam.name,
  );
  await user.click(
    screen.getByRole("button", {
      name: en["connectors.tgbiz.visibilityConfirm"],
    }),
  );
  await waitFor(() => expect(writes).toHaveLength(1));
  expect(writes[0]).toEqual({
    mail_visibility: "held",
    confirm: true,
    readerTeamId: nextTeam.id,
  });
  expect(
    await screen.findByText(new RegExp(`Read by ${nextTeam.name}`)),
  ).toBeVisible();
});

const liveNumber = {
  id: "wa-demo",
  displayPhoneNumber: "+49 170 1234567",
  status: "connected",
  readerTeamId: team.id,
  mailVisibility: "held",
};

it("opens a number's conversation handling from its menu", async () => {
  mount("whatsapp", { accounts: [liveNumber] });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for +49 170 1234567" }),
  );
  await user.click(screen.getByRole("button", { name: en["chatplan.menu"] }));
  const dialog = await screen.findByRole("dialog", {
    name: en["chatplan.menu"],
  });
  expect(
    await within(dialog).findByRole("textbox", { name: en["auto.name"] }),
  ).toBeVisible();
});

const handlingOf = (
  status: string,
  mode: string,
  owners: string[],
  readers: string[] = [...owners, "c-1"],
) => ({
  reader_ids: readers,
  automation: {
    id: "plan-1",
    name: "Handling",
    status,
    version: 1,
    params: { mode, routing: { owners }, coordinator_id: "c-1" },
  },
});

// The reason line breaks between its sentences, so a line is found inside it.
const reasonLine = (line: string) => (_: string, element: Element | null) =>
  element?.classList.contains("provider-row-reason") === true &&
  (element.textContent ?? "").includes(line);

describe("the row's conversation handling line", () => {
  it("says nobody is assigned on a number that has none", async () => {
    mount("whatsapp", { accounts: [liveNumber] });
    expect(
      await screen.findByText(reasonLine(en["chatplan.gapNone"])),
    ).toBeVisible();
  });

  it("says nobody is assigned while a handling is paused", async () => {
    mount("zalo-oa", {
      accounts: [{ ...liveNumber, name: "Demo OA" }],
      handling: handlingOf("paused", "one_colleague", ["u-1"]),
    });
    expect(
      await screen.findByText(reasonLine(en["chatplan.gapPaused"])),
    ).toBeVisible();
  });

  it("says how many colleagues a handling that is on rotates between", async () => {
    mount("whatsapp", {
      accounts: [liveNumber],
      handling: handlingOf("enabled", "rotate", ["u-1", "u-2"]),
      members: [
        { id: "u-1", display_name: "Rita Reader" },
        { id: "u-2", display_name: "Max Muster" },
      ],
    });
    expect(
      await screen.findByText(/or else rotate between 2 colleagues/),
    ).toBeVisible();
  });

  it("warns when the handling names a colleague who left", async () => {
    mount("whatsapp", {
      accounts: [liveNumber],
      handling: handlingOf("enabled", "rotate", ["u-1", "u-gone"]),
      members: [{ id: "u-1", display_name: "Rita Reader" }],
    });
    expect(
      await screen.findByText(new RegExp(en["chatplan.factUnavailable"])),
    ).toBeVisible();
  });

  it("warns when the handling names a colleague who left the reader team", async () => {
    mount("whatsapp", {
      accounts: [liveNumber],
      handling: handlingOf("enabled", "one_colleague", ["u-1"], ["u-2"]),
      members: [{ id: "u-1", display_name: "Rita Reader" }],
    });
    expect(
      await screen.findByText(new RegExp(en["chatplan.factUnavailable"])),
    ).toBeVisible();
  });

  it("names the coordinator who reviews new conversations first", async () => {
    mount("whatsapp", {
      accounts: [liveNumber],
      handling: handlingOf("enabled", "coordinator", ["u-1"]),
      members: [{ id: "c-1", display_name: "Rita Reader" }],
    });
    expect(
      await screen.findByText(/or else Rita Reader reviews them first/),
    ).toBeVisible();
  });

  it("is not read for an account whose handling cannot be opened", async () => {
    mount("whatsapp", {
      accounts: [{ ...liveNumber, status: "disconnected" }],
    });
    expect(await screen.findByText(/Read by/)).toBeVisible();
    const reads = vi
      .mocked(fetch)
      .mock.calls.map(([request]) =>
        request instanceof Request ? request.url : String(request),
      );
    expect(reads.some((url) => url.includes("conversation-handling"))).toBe(
      false,
    );
  });
});

it("offers no conversation handling for a number without a reader team", async () => {
  mount("whatsapp", { accounts: [{ ...liveNumber, readerTeamId: null }] });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for +49 170 1234567" }),
  );
  expect(
    screen.queryByRole("button", { name: en["chatplan.menu"] }),
  ).not.toBeInTheDocument();
});

it("retries a number's failed events from its menu", async () => {
  const writes = mount("whatsapp", {
    retryCount: 2,
    accounts: [
      { ...liveNumber, lastErrorClass: "retained_events", failedEvents: true },
    ],
  });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for +49 170 1234567" }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.business.retryEvents"] }),
  );
  expect(
    await screen.findByText(/^Queued 2 retained events for another attempt\./),
  ).toBeVisible();
  expect([...writes]).toEqual([
    {
      method: "POST",
      path: "/v1/channel-connections/wa-demo/retry",
    },
  ]);
});

it("resumes a number whose capture is off from its row, and offers no retry", async () => {
  const writes = mount("whatsapp", {
    accounts: [{ ...liveNumber, captureEnabled: false }],
  });
  const user = userEvent.setup({ delay: null });
  expect(
    await screen.findByText(en["connectors.business.captureOff"]),
  ).toBeVisible();
  await user.click(
    screen.getByRole("button", { name: "Actions for +49 170 1234567" }),
  );
  for (const verb of [
    "connectors.capture.pause",
    "connectors.business.retryEvents",
  ] as const)
    expect(
      screen.queryByRole("button", { name: en[verb] }),
    ).not.toBeInTheDocument();
  await user.click(
    screen.getByRole("button", { name: en["connectors.capture.resume"] }),
  );
  expect(
    await screen.findByText(en["connectors.capture.resumed"]),
  ).toBeVisible();
  expect([...writes]).toEqual([{ enabled: true }]);
});

it("pauses a capturing number from its menu", async () => {
  const writes = mount("whatsapp", {
    accounts: [{ ...liveNumber, captureEnabled: true }],
  });
  const user = userEvent.setup({ delay: null });
  await user.click(
    await screen.findByRole("button", { name: "Actions for +49 170 1234567" }),
  );
  await user.click(
    screen.getByRole("button", { name: en["connectors.capture.pause"] }),
  );
  expect(
    await screen.findByText(en["connectors.capture.paused"]),
  ).toBeVisible();
  expect([...writes]).toEqual([{ enabled: false }]);
});

describe("checking a connected WhatsApp number", () => {
  const live = {
    id: "wa-live",
    wabaId: "w1",
    phoneNumberId: "p1",
    displayPhoneNumber: "+49 30 1",
    status: "connected",
    readerTeamId: team.id,
    mailVisibility: "held",
  };
  async function openCheck(user: ReturnType<typeof userEvent.setup>) {
    await user.click(
      await screen.findByRole("button", { name: "Actions for +49 30 1" }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.whatsapp.checkSetup"],
      }),
    );
  }

  it("shows what Meta confirmed, without writing to the connection", async () => {
    const writes = mount("whatsapp", { accounts: [live] });
    const user = userEvent.setup({ delay: null });
    await openCheck(user);
    expect(
      await screen.findByText(en["connectors.whatsapp.subscribedAlready"]),
    ).toBeVisible();
    expect(writes).toHaveLength(0);
  });

  it("shows Meta's refusal and offers the check again", async () => {
    mount("whatsapp", { accounts: [live], setupRefused: true });
    const user = userEvent.setup({ delay: null });
    await openCheck(user);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      en["connectors.business.refused.tokenRejected"],
    );
    expect(
      screen.getByRole("button", {
        name: en["connectors.check.again"],
      }),
    ).toBeEnabled();
  });
});

describe("replacing the credentials of a Zalo Official Account", () => {
  const oa = {
    id: "oa-live",
    oaId: "2958193800373016066",
    appId: "app-1",
    displayName: "Shop",
    status: "connected",
    readerTeamId: team.id,
    mailVisibility: "held",
  };
  async function replace(
    user: ReturnType<typeof userEvent.setup>,
    actions: string,
    labels: Record<string, string>,
  ) {
    await user.click(await screen.findByRole("button", { name: actions }));
    await user.click(
      screen.getByRole("button", { name: labels.replaceCredentials }),
    );
    const dialog = screen.getByRole("dialog");
    for (const field of [
      labels.accessToken,
      labels.refreshToken,
      labels.appSecret,
      labels.oaSecretKey,
    ])
      await user.type(
        within(dialog).getByLabelText(field, { exact: false }),
        "pasted",
      );
    await user.click(
      within(dialog).getByRole("button", { name: labels.replaceCredentials }),
    );
  }

  it("names the secret each field takes and promises no verification token", async () => {
    mount("zalo-oa", { accounts: [oa] });
    const user = userEvent.setup({ delay: null });
    await user.click(
      await screen.findByRole("button", { name: "Actions for Shop" }),
    );
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.business.replaceCredentials"],
      }),
    );
    const dialog = within(screen.getByRole("dialog"));
    expect(
      dialog.getByText(en["connectors.business.replaceHelpZalo"]),
    ).toBeVisible();
    expect(dialog.queryByText(/verification token/)).toBeNull();
    for (const [label, hint] of [
      [
        "connectors.business.appSecret",
        "connectors.business.zaloAppSecretHint",
      ],
      [
        "connectors.business.oaSecretKey",
        "connectors.business.oaSecretKeyHint",
      ],
    ] as const) {
      expect(
        dialog.getByLabelText(en[label], { exact: false }),
      ).toHaveAccessibleDescription(en[hint]);
    }
  });

  it("says the tokens belong to another Official Account, in the reader's language", async () => {
    const { de } = await import("../../i18n/de");
    const writes = mount("zalo-oa", {
      accounts: [oa],
      credentialsRefused: "zalo_oa_mismatch",
      locale: "de",
    });
    const user = userEvent.setup({ delay: null });
    await replace(user, "Aktionen für Shop", {
      replaceCredentials: de["connectors.business.replaceCredentials"],
      accessToken: de["connectors.business.accessToken"],
      refreshToken: de["connectors.business.refreshToken"],
      appSecret: de["connectors.business.appSecret"],
      oaSecretKey: de["connectors.business.oaSecretKey"],
    });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      de["connectors.business.refused.zaloOAMismatch"],
    );
    expect(writes).toHaveLength(1);
    expect(screen.getByRole("dialog")).toBeVisible();
  });
});

describe("checking a connected Zalo Official Account", () => {
  const oa = {
    id: "oa-live",
    oaId: "9990001",
    appId: "1",
    displayName: "Shop OA",
    status: "connected",
    captureEnabled: true,
    readerTeamId: team.id,
    mailVisibility: "held",
  };
  const actions = "Actions for Shop OA";
  const checkSetup = { name: en["connectors.whatsapp.checkSetup"] };

  it("reports the renewal and the OA in a connected row's words", async () => {
    mount("zalo-oa", { accounts: [oa] });
    const user = userEvent.setup({ delay: null });
    await user.click(await screen.findByRole("button", { name: actions }));
    await user.click(screen.getByRole("button", checkSetup));
    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(en["connectors.zalo.check.renewed"]),
    ).toBeVisible();
    expect(within(dialog).getByText("Official Account: Shop OA")).toBeVisible();
    expect(
      within(dialog).getByText(en["connectors.zalo.check.accountHelp"]),
    ).toBeVisible();
    await user.keyboard("{Escape}");
    expect(await screen.findByText(/Token last renewed/)).toBeVisible();
  });

  it("says the account now needs new credentials when Zalo refuses", async () => {
    // The refused check parks the account, and the refresh that shows it
    // closes the dialog, so the refresh waits until the alert has been read.
    let refresh = () => {};
    const options = {
      accounts: [oa],
      setupRefused: true,
      listGate: undefined as Promise<void> | undefined,
    };
    mount("zalo-oa", options);
    const user = userEvent.setup({ delay: null });
    await user.click(await screen.findByRole("button", { name: actions }));
    options.listGate = new Promise<void>((resolve) => {
      refresh = resolve;
    });
    await user.click(screen.getByRole("button", checkSetup));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      en["connectors.business.refused.zaloCheckNeedsCredentials"],
    );
    refresh();
    await user.keyboard("{Escape}");
    expect(
      await screen.findByText(en["connectors.zalo.renewal.grantRefused"]),
    ).toBeVisible();
  });

  it("is not offered once the account needs new credentials", async () => {
    mount("zalo-oa", {
      accounts: [
        {
          ...oa,
          status: "reauth_required",
          tokenRenewalRefusal: "grant_refused",
        },
      ],
    });
    const user = userEvent.setup({ delay: null });
    expect(
      await screen.findByText(en["connectors.zalo.renewal.grantRefused"]),
    ).toBeVisible();
    await user.click(await screen.findByRole("button", { name: actions }));
    expect(screen.queryByRole("button", checkSetup)).not.toBeInTheDocument();
  });
});
