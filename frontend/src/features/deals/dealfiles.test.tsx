/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  companyDocumentsKey,
  contactFilesKey,
  roomDocumentsKey,
} from "../../lib/attachmentkeys";
import { CompanyZoneProvider } from "../../lib/companyzone";
import { DealFiles, dealDocumentsKey } from "./dealfiles";

// The deal's Files area as a rep meets it: a captured file says which message
// it came with and offers Hide, an upload offers Delete, and a hide lands on
// the deal's own hide route at once, with an Undo, rather than touching the file.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Deal = components["schemas"]["Deal"];
type DealDocument = components["schemas"]["DealDocument"];

// The deal the files hang off, as the server sends it to a caller who owns
// it: `writable` is what every write here is gated on, so the fixture states
// it rather than leaving the panel to fail closed on an absent flag.
function dealOf(overrides: Partial<Deal> = {}): Deal {
  return {
    id: "deal-1",
    name: "Fleet retrofit",
    pipeline_id: "pl",
    stage_id: "s1",
    status: "open",
    source: "manual",
    captured_by: "human:u1",
    writable: true,
    version: 1,
    created_at: "2026-08-01T00:00:00Z",
    updated_at: "2026-08-01T00:00:00Z",
    ...overrides,
  } as Deal;
}

const render = (
  ui: ReactNode,
  client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  }),
) => {
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        {/* The region is the shell's in the running app (`main.tsx`), so a
            suite whose subject includes what a hide SAYS mounts it the same
            way — the Undo this screen offers lives inside it. */}
        <ToastProvider>
          {ui}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
};

function upload(): DealDocument {
  return {
    hidden: false,
    attachment: {
      id: "att-up",
      entity_type: "deal",
      entity_id: "deal-1",
      filename: "pricing.pdf",
      category: "offer",
      source: "upload",
      captured_by: "human:u1",
      created_at: "2026-08-20T09:00:00Z",
    },
  } as DealDocument;
}

// A received mail's file by default. `sender` names who the mail is from; on
// a sent mail that is the rep, while the counterparty is still the buyer.
function captured(
  hidden = false,
  sender = "laura@buyer.example",
): DealDocument {
  return {
    hidden,
    attachment: {
      id: "att-mail",
      entity_type: "activity",
      entity_id: "act-1",
      filename: "MSA-redline.docx",
      category: "email_attachment",
      source: "gmail",
      captured_by: "human:u1",
      created_at: "2026-08-21T09:00:00Z",
      origin: {
        activity_id: "act-1",
        kind: "email",
        subject: "Re: MSA",
        occurred_at: "2026-08-21T08:55:00Z",
        occurred_precision: "instant",
        sender: { address: sender },
      },
    },
    origin: {
      activity_id: "act-1",
      kind: "email",
      subject: "Re: MSA",
      occurred_at: "2026-08-21T08:55:00Z",
      counterparty_email: "laura@buyer.example",
    },
  } as DealDocument;
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function me(mayEditMessages: boolean) {
  return {
    user: { id: "u1" },
    authorization: {
      seat_type: "full",
      objects: {
        deal: { create: true, read: true, update: true, delete: true },
        activity: { read: true, update: mayEditMessages },
      },
    },
  };
}

/**
 * The backend: it records every write and keeps the hide and delete state, so a
 * row leaves the default read. `refuse` answers a write with a problem document.
 */
function stubApi(
  docs: DealDocument[],
  refuse?: (request: Request) => boolean,
  mayEditMessages = true,
): { calls: Request[] } {
  const calls: Request[] = [];
  const hidden = new Set(
    docs.filter((doc) => doc.hidden).map((doc) => doc.attachment.id),
  );
  const deleted = new Set<string>();
  vi.stubGlobal("fetch", (input: Request) => {
    const url = new URL(input.url);
    if (input.method !== "GET") {
      calls.push(input.clone());
      if (refuse?.(input)) {
        return Promise.resolve(
          jsonResponse({ detail: "the message was deleted" }, 409),
        );
      }
      const hideOf = /\/documents\/([^/]+)\/hide$/.exec(url.pathname);
      if (hideOf && input.method === "PUT") {
        hidden.add(hideOf[1]);
      } else if (hideOf) {
        hidden.delete(hideOf[1]);
      }
      const deleteOf = /^\/v1\/attachments\/([^/]+)$/.exec(url.pathname);
      if (deleteOf) {
        deleted.add(deleteOf[1]);
      }
      return Promise.resolve(new Response(null, { status: 204 }));
    }
    if (url.pathname.endsWith("/me")) {
      return Promise.resolve(jsonResponse(me(mayEditMessages)));
    }
    const withHidden = url.searchParams.get("include_hidden") === "true";
    const data = docs
      .filter((doc) => !deleted.has(doc.attachment.id))
      .map((doc) => ({ ...doc, hidden: hidden.has(doc.attachment.id) }))
      .filter((doc) => withHidden || !doc.hidden);
    return Promise.resolve(jsonResponse({ data, page: {} }));
  });
  return { calls };
}

async function hideFromMenu(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: /Actions for MSA-redline/ }),
  );
  await user.click(screen.getByRole("button", { name: en["files.hide"] }));
}

it("tells a captured file from an upload and says where it came from", async () => {
  stubApi([upload(), captured()]);
  render(<DealFiles deal={dealOf()} />);

  expect(await screen.findByText("MSA-redline.docx")).toBeInTheDocument();
  expect(
    screen.getByText("From laura@buyer.example · Re: MSA"),
  ).toBeInTheDocument();
  expect(screen.getByText(en["dealfiles.origin.upload"])).toBeInTheDocument();
});

// A Docs or Drive link a mail mentioned is a row with no bytes. Its name opens
// the address in a new tab. An address that is not web falls back to the
// download route, so no scheme such as javascript: becomes an href.
it("opens a document link in a new tab instead of downloading it", async () => {
  const link = (id: string, filename: string, url: string): DealDocument => {
    const doc = captured();
    doc.attachment = {
      ...doc.attachment,
      id,
      filename,
      category: "link",
      url,
      bytes_withheld: true,
    };
    return doc;
  };
  stubApi([
    link("l-1", "Q4 plan", "https://docs.google.com/presentation/d/abc/edit"),
    link("l-2", "tricky", "javascript:alert(1)"),
  ]);
  render(<DealFiles deal={dealOf()} />);

  const plan = await screen.findByRole("link", { name: "Q4 plan" });
  expect(plan).toHaveAttribute(
    "href",
    "https://docs.google.com/presentation/d/abc/edit",
  );
  expect(plan).toHaveAttribute("target", "_blank");
  expect(plan).toHaveAttribute("rel", "noopener noreferrer");
  expect(plan).not.toHaveAttribute("download");
  expect(screen.getByRole("link", { name: "tricky" })).toHaveAttribute(
    "href",
    "/v1/attachments/l-2",
  );
});

it("dates a file from a mail logged by its day on that day, in any record zone", async () => {
  const mail = captured();
  if (mail.attachment.origin) {
    mail.attachment.origin.occurred_at = "2026-08-21T12:00:00Z";
    mail.attachment.origin.occurred_precision = "day";
  }
  stubApi([mail]);
  render(
    <CompanyZoneProvider zone="Pacific/Kiritimati">
      <DealFiles deal={dealOf()} />
    </CompanyZoneProvider>,
  );

  expect((await screen.findAllByText(/21 Aug 2026/)).length).toBeGreaterThan(0);
  expect(screen.queryByText(/22 Aug 2026/)).toBeNull();
});

it("names the rep, not the buyer, as the sender of a sent mail's file", async () => {
  stubApi([captured(false, "rep@seller.example")]);
  const onOpenEmail = vi.fn();
  render(<DealFiles deal={dealOf()} onOpenEmail={onOpenEmail} />);

  const origin = await screen.findByRole("button", {
    name: "From rep@seller.example · Re: MSA",
  });
  expect(screen.queryByText(/laura@buyer\.example/)).toBeNull();
  await userEvent.setup().click(origin);
  expect(onOpenEmail).toHaveBeenCalledWith("act-1");
});

it("hides a captured file at once through the deal's own hide route, never the file", async () => {
  const { calls } = stubApi([captured()]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await hideFromMenu(user);

  await waitFor(() => expect(calls).toHaveLength(1));
  expect(calls[0].method).toBe("PUT");
  expect(new URL(calls[0].url).pathname).toBe(
    "/v1/deals/deal-1/documents/att-mail/hide",
  );
  expect(screen.queryByRole("dialog")).toBeNull();
});

it("hands focus to the list the hidden row left, not to the page", async () => {
  stubApi([captured()]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await hideFromMenu(user);

  await waitFor(() => {
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement).toBeInstanceOf(HTMLDivElement);
    expect(
      screen.getByRole("region", { name: en["files.title"] }),
    ).toContainElement(document.activeElement as HTMLElement);
  });
});

it("offers Delete on an upload and no Hide", async () => {
  stubApi([upload()]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await user.click(
    await screen.findByRole("button", { name: /Actions for pricing/ }),
  );
  expect(screen.getByRole("button", { name: "Delete" })).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: en["files.hide"] }),
  ).not.toBeInTheDocument();
});

it("edits an upload from the shared menu and offers Edit on no captured file", async () => {
  const { calls } = stubApi([upload(), captured()]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await user.click(
    await screen.findByRole("button", { name: /Actions for MSA-redline/ }),
  );
  expect(
    screen.queryByRole("button", { name: en["files.edit"] }),
  ).not.toBeInTheDocument();
  await user.keyboard("{Escape}");

  await user.click(
    await screen.findByRole("button", { name: /Actions for pricing/ }),
  );
  await user.click(screen.getByRole("button", { name: en["files.edit"] }));
  const dialog = await screen.findByRole("dialog");
  await user.type(within(dialog).getByRole("textbox"), "Price list");
  await user.click(
    within(dialog).getByRole("button", { name: en["files.save"] }),
  );

  await waitFor(() => expect(calls).toHaveLength(1));
  expect(calls[0].method).toBe("PATCH");
  expect(new URL(calls[0].url).pathname).toBe(
    "/v1/attachments/att-up/metadata",
  );
  expect(await calls[0].json()).toEqual({ title: "Price list" });
});

it("lets a reader change only the category of an emailed file and refreshes the deal's card", async () => {
  const { calls } = stubApi([captured()]);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["deal-status", "deal-1"], {});
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />, client);

  await user.click(
    await screen.findByRole("button", { name: /Actions for MSA-redline/ }),
  );
  expect(
    screen.getByRole("button", { name: en["files.changeCategory"] }),
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: en["files.delete"] }),
  ).not.toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: en["files.edit"] }),
  ).not.toBeInTheDocument();

  await user.click(
    screen.getByRole("button", { name: en["files.changeCategory"] }),
  );
  const dialog = await screen.findByRole("dialog");
  expect(within(dialog).queryByRole("textbox")).not.toBeInTheDocument();
  await user.click(within(dialog).getByRole("combobox"));
  await user.click(
    await screen.findByRole("option", { name: en["docs.category.offer"] }),
  );
  await user.click(
    within(dialog).getByRole("button", { name: en["files.save"] }),
  );

  await waitFor(() => expect(calls).toHaveLength(1));
  expect(calls[0].method).toBe("PATCH");
  expect(new URL(calls[0].url).pathname).toBe(
    "/v1/attachments/att-mail/metadata",
  );
  expect(await calls[0].json()).toEqual({ category: "offer" });
  await waitFor(() =>
    expect(client.getQueryState(["deal-status", "deal-1"])?.isInvalidated).toBe(
      true,
    ),
  );
});

it("offers no category change on a chat file", async () => {
  const chat = captured();
  chat.attachment.category = "message_attachment";
  chat.attachment.origin = {
    ...chat.attachment.origin,
    kind: "message",
  } as never;
  stubApi([chat]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await user.click(
    await screen.findByRole("button", { name: /Actions for MSA-redline/ }),
  );
  expect(screen.getByRole("button", { name: en["files.hide"] })).toBeVisible();
  expect(
    screen.queryByRole("button", { name: en["files.changeCategory"] }),
  ).not.toBeInTheDocument();
});

it("offers no category change to a role that cannot edit messages", async () => {
  stubApi([captured()], undefined, false);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await user.click(
    await screen.findByRole("button", { name: /Actions for MSA-redline/ }),
  );
  expect(screen.getByRole("button", { name: en["files.hide"] })).toBeVisible();
  expect(
    screen.queryByRole("button", { name: en["files.changeCategory"] }),
  ).not.toBeInTheDocument();
});

it("names a titled file by the title its tile shows, in its menu and its delete", async () => {
  const titled = upload();
  stubApi([
    {
      ...titled,
      attachment: {
        ...titled.attachment,
        filename: "image.png",
        title: "Site photo",
      },
    },
  ]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await user.click(
    await screen.findByRole("button", { name: "Actions for Site photo" }),
  );
  await user.click(screen.getByRole("button", { name: en["files.delete"] }));
  expect(
    await screen.findByRole("dialog", { name: "Delete Site photo?" }),
  ).toBeInTheDocument();
});

it("hands focus to the list a deleted row left, not to the page", async () => {
  stubApi([upload()]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await user.click(
    await screen.findByRole("button", { name: /Actions for pricing/ }),
  );
  await user.click(screen.getByRole("button", { name: en["files.delete"] }));
  await user.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: en["files.delete"],
    }),
  );

  await waitFor(() => {
    expect(document.activeElement).not.toBe(document.body);
    expect(document.activeElement).toBeInstanceOf(HTMLDivElement);
    expect(
      screen.getByRole("region", { name: en["files.title"] }),
    ).toContainElement(document.activeElement as HTMLElement);
  });
});

it.each([
  {
    how: "Cancel",
    leave: (user: ReturnType<typeof userEvent.setup>) =>
      user.click(screen.getByRole("button", { name: en["create.cancel"] })),
  },
  {
    how: "Escape",
    leave: (user: ReturnType<typeof userEvent.setup>) =>
      user.keyboard("{Escape}"),
  },
])(
  "gives focus back to the file's menu when $how leaves the dialog",
  async ({ leave }) => {
    const { calls } = stubApi([upload()]);
    const user = userEvent.setup();
    render(<DealFiles deal={dealOf()} />);

    const menu = await screen.findByRole("button", {
      name: /Actions for pricing/,
    });
    await user.click(menu);
    await user.click(screen.getByRole("button", { name: en["files.delete"] }));
    await screen.findByRole("dialog");
    await leave(user);

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(document.activeElement).toBe(menu);
    expect(calls).toHaveLength(0);
  },
);

// The toast's Undo puts the row back, and says so when the server refuses it.
it("puts a hidden file back through the Undo the confirmation carries", async () => {
  const { calls } = stubApi([captured()]);
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await hideFromMenu(user);

  const said = await screen.findByRole("status");
  expect(said).toHaveTextContent(en["dealfiles.hidden"]);
  await waitFor(() =>
    expect(screen.queryByText("MSA-redline.docx")).toBeNull(),
  );
  await user.click(
    within(said).getByRole("button", { name: en["common.undo"] }),
  );

  await waitFor(() => expect(calls).toHaveLength(2));
  expect(calls[1].method).toBe("DELETE");
  expect(new URL(calls[1].url).pathname).toBe(
    "/v1/deals/deal-1/documents/att-mail/hide",
  );
  expect(await screen.findByRole("status")).toHaveTextContent(
    en["dealfiles.unhidden"],
  );
  expect(await screen.findByText("MSA-redline.docx")).toBeInTheDocument();
});

it("keeps a refused hide on screen as a danger toast, since no dialog is open to hold it", async () => {
  stubApi([captured()], (request) => request.method === "PUT");
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await hideFromMenu(user);

  const said = await screen.findByRole("status");
  await waitFor(() =>
    expect(said).toHaveTextContent("the message was deleted"),
  );
  expect(said.querySelector(".toast-dot-danger")).not.toBeNull();
  // With no action on it, a Close button means the toast stays until dismissed.
  expect(
    within(said).getByRole("button", { name: en["common.close"] }),
  ).toBeInTheDocument();
  expect(screen.getByText("MSA-redline.docx")).toBeInTheDocument();
});

it("says so when the Undo is refused, rather than letting it fail quietly", async () => {
  // The message the Undo was offered from is consumed by the press, so a
  // silent refusal leaves the reader watching a confirmation disappear and
  // believing the file came back.
  stubApi([captured()], (request) => request.method === "DELETE");
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />);

  await hideFromMenu(user);
  await user.click(
    within(await screen.findByRole("status")).getByRole("button", {
      name: en["common.undo"],
    }),
  );

  expect(
    await screen.findByText("the message was deleted"),
  ).toBeInTheDocument();
});

// `writable` is the server's per-row answer, and it is what the upload and
// every row verb are gated on: a rep holding deal.update on the OBJECT was
// offered Add file on a colleague's deal and refused once the bytes were
// chosen.
it("withholds the upload and the row verbs on a deal this caller may not write", async () => {
  stubApi([upload(), captured()]);
  render(<DealFiles deal={dealOf({ owner_id: "u-other", writable: false })} />);

  expect(await screen.findByText("MSA-redline.docx")).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: en["docs.add.action"] }),
  ).toBeNull();
  expect(
    screen.queryByRole("button", { name: en["chatCapture.action"] }),
  ).toBeNull();
  expect(
    screen.queryByRole("button", { name: /Actions for MSA-redline/ }),
  ).toBeNull();
});

it("opens Capture a chat on a deal this caller may write", async () => {
  stubApi([upload(), captured()]);
  render(<DealFiles deal={dealOf({})} />);

  await userEvent
    .setup()
    .click(
      await screen.findByRole("button", { name: en["chatCapture.action"] }),
    );
  expect(await screen.findByLabelText("Screenshot")).toBeInTheDocument();
});

it("takes a deleted upload out of every list that showed it, and no other", async () => {
  const doc = upload();
  const stamped = {
    ...doc,
    attachment: { ...doc.attachment, company_id: "co-1" },
  };
  stubApi([stamped]);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const showing = [
    dealDocumentsKey("deal-1", true),
    companyDocumentsKey("co-1"),
    roomDocumentsKey("room-1"),
  ];
  const elsewhere = [
    companyDocumentsKey("co-2"),
    contactFilesKey("c-1"),
    dealDocumentsKey("deal-2", false),
  ];
  for (const queryKey of [...showing, ...elsewhere]) {
    client.setQueryData(queryKey, { data: [], page: { has_more: false } });
  }
  const user = userEvent.setup();
  render(<DealFiles deal={dealOf()} />, client);

  await user.click(
    await screen.findByRole("button", { name: /Actions for pricing/ }),
  );
  await user.click(screen.getByRole("button", { name: en["files.delete"] }));
  await user.click(
    within(await screen.findByRole("dialog")).getByRole("button", {
      name: en["files.delete"],
    }),
  );

  // The area's own default read refetches at once; the rest are marked stale.
  await waitFor(() =>
    expect(
      screen.queryByRole("button", { name: /Actions for pricing/ }),
    ).toBeNull(),
  );
  const stale = (keys: readonly (readonly unknown[])[]) =>
    keys.map((queryKey) => client.getQueryState(queryKey)?.isInvalidated);
  expect(stale(showing)).toEqual([true, true, true]);
  expect(stale(elsewhere)).toEqual([false, false, false]);
});
