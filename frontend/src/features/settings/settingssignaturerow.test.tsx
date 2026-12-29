// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { onlineManager, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  render as renderBare,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { useToast } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { resetToSignedOut } from "../../lib/session";
import { NO_SIGNATURE } from "../../testing/emailsignature.fixtures";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { steppedClock } from "../../testing/steppedclock";
import { SignatureSettingRow } from "./settingssignaturerow";

function Row() {
  return <SignatureSettingRow toast={useToast()} />;
}

const editButton = () =>
  screen.findByRole<HTMLButtonElement>("button", {
    name: englishCopy["settings.signatureEdit"],
  });

async function loadedEdit() {
  const edit = await editButton();
  await waitFor(() => expect(edit.disabled).toBe(false));
  return edit;
}

async function openEditor(user: ReturnType<typeof steppedClock>) {
  await user.click(await loadedEdit());
  return screen.findByRole("dialog");
}

afterEach(() => {
  cleanup();
  onlineManager.setOnline(true);
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it.each([true, false])(
  "shows server-sanitized personal markup and clears it in Plain text mode (template %s)",
  async (template) => {
    const user = steppedClock();
    const raw = '<p onclick="bad()">Personal<script>bad()</script></p>';
    let saved: components["schemas"]["EmailSignature"] = {
      body: "Saved plain",
      html: raw,
      title: "Sales",
      phone: "",
      template_active: template,
    };
    const writes: components["schemas"]["SaveEmailSignatureRequest"][] = [];
    const previews: components["schemas"]["EmailSignOffRequest"][] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        if (!(input instanceof Request))
          throw new Error("Expected a generated-client request");
        const path = new URL(input.url).pathname;
        if (path.endsWith("/me")) return jsonResponse(meFixture({}));
        if (path.endsWith("/me/email-signature")) {
          if (input.method === "PUT") {
            const value: components["schemas"]["SaveEmailSignatureRequest"] =
              await input.clone().json();
            writes.push(value);
            saved = { ...saved, ...value, html: value.html ?? saved.html };
          }
          return jsonResponse(saved);
        }
        if (path.endsWith("/emails:sign-off")) {
          const value: components["schemas"]["EmailSignOffRequest"] =
            await input.clone().json();
          previews.push(value);
          return jsonResponse(
            value.draft?.html
              ? {
                  kind: "signature",
                  text: "Server sanitized",
                  html: "<p><b>Server sanitized</b></p>",
                }
              : template
                ? { kind: "template", text: "Company", html: "<p>Company</p>" }
                : { kind: "signature", text: "Saved plain" },
          );
        }
        throw new Error(`Unexpected request ${path}`);
      }),
    );
    render(<Row />);
    await screen.findByText(englishCopy["settings.signatureOwnHtml"]);
    const dialog = await openEditor(user);
    const box = within(dialog).getByRole<HTMLTextAreaElement>("textbox", {
      name: englishCopy["settings.signatureHtmlLabel"],
    });
    expect(box.value).toBe(raw);
    const frame = await within(dialog).findByTitle(
      englishCopy["settings.signaturePreview"],
    );
    expect(frame.getAttribute("srcdoc")).toContain("<b>Server sanitized</b>");
    expect(frame.getAttribute("srcdoc")).not.toContain("onclick");
    expect(frame.getAttribute("srcdoc")).not.toContain("<script>");
    await user.click(
      within(dialog).getByRole("button", { name: "Plain text" }),
    );
    await waitFor(() =>
      expect(previews.some((value) => value.draft?.html === "")).toBe(true),
    );
    await user.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(writes).toEqual([{ body: "Saved plain", html: "" }]),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  },
);

it("keeps the current edit open while its save is pending", async () => {
  const user = steppedClock();
  let finish: ((response: Response) => void) | undefined;
  const receipt = new Promise<Response>((resolve) => {
    finish = resolve;
  });
  const saved: components["schemas"]["EmailSignature"] = {
    body: "Saved plain",
    html: "<p>Personal</p>",
    title: "",
    phone: "",
    template_active: false,
  };
  let writing = false;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      if (!(input instanceof Request))
        throw new Error("Expected a generated-client request");
      const path = new URL(input.url).pathname;
      if (path.endsWith("/me")) return jsonResponse(meFixture({}));
      if (path.endsWith("/me/email-signature")) {
        if (input.method === "PUT") {
          writing = true;
          return receipt;
        }
        return jsonResponse(saved);
      }
      if (path.endsWith("/emails:sign-off"))
        return jsonResponse({
          kind: "signature",
          text: "Personal",
          html: "<p>Personal</p>",
        });
      throw new Error(`Unexpected request ${path}`);
    }),
  );
  render(<Row />);
  await screen.findByText(englishCopy["settings.signatureOwnHtml"]);
  const dialog = await openEditor(user);
  const box = within(dialog).getByRole("textbox", {
    name: englishCopy["settings.signatureHtmlLabel"],
  });
  await user.type(box, " Updated");
  await user.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() => expect(writing).toBe(true));
  expect(
    within(dialog).getByRole<HTMLButtonElement>("button", { name: "Cancel" })
      .disabled,
  ).toBe(true);
  expect(
    screen.getByRole<HTMLButtonElement>("button", {
      name: englishCopy["settings.signatureEdit"],
    }).disabled,
  ).toBe(true);
  await user.keyboard("{Escape}");
  expect(screen.getByRole("dialog")).toBe(dialog);
  if (finish === undefined)
    throw new Error("The save response has no resolver");
  finish(jsonResponse(saved));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("keeps Save disabled when changing format would submit the same empty HTML", async () => {
  const user = steppedClock();
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      if (!(input instanceof Request))
        throw new Error("Expected a generated-client request");
      const path = new URL(input.url).pathname;
      if (path.endsWith("/me")) return jsonResponse(meFixture({}));
      if (path.endsWith("/me/email-signature") && input.method === "GET")
        return jsonResponse({
          body: "Saved plain",
          html: "",
          title: "",
          phone: "",
          template_active: false,
        });
      if (path.endsWith("/emails:sign-off"))
        return jsonResponse({ kind: "signature", text: "Saved plain" });
      throw new Error(`Unexpected request ${path}`);
    }),
  );
  render(<Row />);
  await screen.findByText("Saved plain");
  const dialog = await openEditor(user);
  await user.click(within(dialog).getByRole("button", { name: "HTML" }));
  expect(
    within(dialog).getByRole<HTMLButtonElement>("button", { name: "Save" })
      .disabled,
  ).toBe(true);
});

function gmailBackend(
  answer: components["schemas"]["GmailSignatureImport"],
  writes: components["schemas"]["SaveEmailSignatureRequest"][],
) {
  const saved: components["schemas"]["EmailSignature"] = {
    body: "",
    html: "",
    title: "",
    phone: "",
    template_active: false,
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      if (!(input instanceof Request))
        throw new Error("Expected a generated-client request");
      const path = new URL(input.url).pathname;
      if (path.endsWith("/me")) return jsonResponse(meFixture({}));
      if (path.endsWith("/me/email-signature/gmail"))
        return jsonResponse(answer);
      if (path.endsWith("/me/email-signature")) {
        if (input.method === "PUT") {
          const value: components["schemas"]["SaveEmailSignatureRequest"] =
            await input.clone().json();
          writes.push(value);
          return jsonResponse({ ...saved, ...value });
        }
        return jsonResponse(saved);
      }
      if (path.endsWith("/emails:sign-off")) {
        return jsonResponse({ kind: "signature", text: "", html: "" });
      }
      throw new Error(`Unexpected request ${path}`);
    }),
  );
}

it("takes the Gmail signature into the draft and saves it only on Save", async () => {
  const user = steppedClock();
  const writes: components["schemas"]["SaveEmailSignatureRequest"][] = [];
  gmailBackend(
    {
      state: "ready",
      address: "rep@demo.test",
      html: "<div><b>Rep</b><br>Demo GmbH</div>",
      text: "Rep\nDemo GmbH",
    },
    writes,
  );
  render(<Row />);
  const dialog = await openEditor(user);
  await user.click(
    within(dialog).getByRole("button", {
      name: englishCopy["settings.signatureUseGmail"],
    }),
  );
  const box = await within(dialog).findByRole<HTMLTextAreaElement>("textbox", {
    name: englishCopy["settings.signatureHtmlLabel"],
  });
  expect(box.value).toBe("<div><b>Rep</b><br>Demo GmbH</div>");
  expect(within(dialog).getByText(/rep@demo\.test/)).toBeTruthy();
  expect(writes).toEqual([]);
  await user.click(within(dialog).getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(writes).toEqual([
      {
        body: "Rep\nDemo GmbH",
        html: "<div><b>Rep</b><br>Demo GmbH</div>",
      },
    ]),
  );
});

it("says to reconnect when the grant cannot read Gmail's settings", async () => {
  const user = steppedClock();
  const writes: components["schemas"]["SaveEmailSignatureRequest"][] = [];
  gmailBackend({ state: "needs_reconnect" }, writes);
  render(<Row />);
  const dialog = await openEditor(user);
  await user.click(
    within(dialog).getByRole("button", {
      name: englishCopy["settings.signatureUseGmail"],
    }),
  );
  expect(await within(dialog).findByText(/Press Reconnect/)).toBeTruthy();
  expect(
    within(dialog).queryByRole("textbox", {
      name: englishCopy["settings.signatureHtmlLabel"],
    }),
  ).toBeNull();
  expect(writes).toEqual([]);
});

type EmailSignature = components["schemas"]["EmailSignature"];
type SignOff = components["schemas"]["EmailSignOff"];
type SignatureWrite = components["schemas"]["SaveEmailSignatureRequest"];
type SignOffAsk = components["schemas"]["EmailSignOffRequest"];

const OWN_TEXT: EmailSignature = {
  body: "Ada Lovelace\nAnalytical Engines",
  html: "",
  title: "Head of Sales",
  phone: "+49 30 1234",
  template_active: false,
};
const CLOSING: SignOff = {
  kind: "closing",
  text: "Best regards,\nAda Lovelace\n",
};

function signatureBackend({
  read,
  signOff = () => jsonResponse(CLOSING),
  saved = (value) => jsonResponse({ ...NO_SIGNATURE, ...value }),
  me = () => meFixture({}),
}: Readonly<{
  read: () => Response | Promise<Response>;
  me?: () => ReturnType<typeof meFixture>;
  saved?: (value: SignatureWrite) => Response | Promise<Response>;
  signOff?: () => Response | Promise<Response>;
}>) {
  const writes: SignatureWrite[] = [];
  const previews: SignOffAsk[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      if (!(input instanceof Request))
        throw new Error("Expected a generated-client request");
      const path = new URL(input.url).pathname;
      if (path.endsWith("/me")) return jsonResponse(me());
      if (path.endsWith("/emails:sign-off")) {
        previews.push(await input.clone().json());
        return signOff();
      }
      if (path.endsWith("/me/email-signature") && input.method === "PUT") {
        const value: SignatureWrite = await input.clone().json();
        writes.push(value);
        return saved(value);
      }
      if (path.endsWith("/me/email-signature")) return read();
      throw new Error(`Unexpected request ${path}`);
    }),
  );
  return { writes, previews };
}

const refused = () => jsonResponse({ code: "internal", title: "No" }, 500);

it("cannot be edited before the stored signature has loaded", async () => {
  signatureBackend({ read: () => new Promise<Response>(() => undefined) });
  render(<Row />);
  expect((await editButton()).disabled).toBe(true);
});

it("offers a retry and no editor when the signature did not load", async () => {
  const user = steppedClock();
  let reachable = false;
  signatureBackend({
    read: () => (reachable ? jsonResponse(OWN_TEXT) : refused()),
  });
  render(<Row />);
  expect((await screen.findByRole("alert")).textContent).toBe(
    englishCopy["settings.signatureLoadFailed"],
  );
  expect(
    screen.queryByRole("button", {
      name: englishCopy["settings.signatureEdit"],
    }),
  ).toBeNull();
  reachable = true;
  await user.click(
    screen.getByRole("button", { name: englishCopy["common.retry"] }),
  );
  const edit = await loadedEdit();
  expect(screen.queryByRole("alert")).toBeNull();
  expect(document.activeElement).toBe(edit);
  await user.click(edit);
  const text = await screen.findByRole<HTMLTextAreaElement>("textbox", {
    name: englishCopy["settings.signatureLabel"],
  });
  expect(text.value).toBe(OWN_TEXT.body);
});

it("saves against the signature it opened with, whatever a refetch brings", async () => {
  const user = steppedClock();
  let stored = OWN_TEXT;
  const { writes } = signatureBackend({ read: () => jsonResponse(stored) });
  const { client } = render(<Row />);
  await screen.findByText("Ada Lovelace");
  await openEditor(user);
  const text = await screen.findByRole<HTMLTextAreaElement>("textbox", {
    name: englishCopy["settings.signatureLabel"],
  });
  stored = NO_SIGNATURE;
  await client.refetchQueries({ queryKey: ["me-email-signature"] });
  await screen.findByText(/^Closes with/);
  await user.type(text, "!");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(writes).toEqual([{ body: `${OWN_TEXT.body}!` }]));
});

it("keeps the editor when a refetch fails", async () => {
  let reachable = true;
  signatureBackend({
    read: () => (reachable ? jsonResponse(OWN_TEXT) : refused()),
  });
  const { client } = render(<Row />);
  await screen.findByText("Ada Lovelace");
  reachable = false;
  await client.refetchQueries({ queryKey: ["me-email-signature"] });
  expect((await editButton()).disabled).toBe(false);
  expect(screen.getByText("Ada Lovelace")).toBeTruthy();
});

it("shows the new text once a save lands", async () => {
  const user = steppedClock();
  let stored = OWN_TEXT;
  signatureBackend({
    read: () => jsonResponse(stored),
    saved: (value) => {
      stored = { ...stored, ...value };
      return jsonResponse(stored);
    },
  });
  render(<Row />);
  await screen.findByText("Ada Lovelace");
  await openEditor(user);
  const text = await screen.findByRole("textbox", {
    name: englishCopy["settings.signatureLabel"],
  });
  await user.clear(text);
  await user.type(text, "Grace Hopper");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(await screen.findByText("Grace Hopper")).toBeTruthy();
  expect(screen.queryByText("Ada Lovelace")).toBeNull();
});

it("shows the saved text when the read after the save fails", async () => {
  const user = steppedClock();
  let reachable = true;
  signatureBackend({
    read: () => (reachable ? jsonResponse(OWN_TEXT) : refused()),
    saved: (value) => {
      reachable = false;
      return jsonResponse({ ...OWN_TEXT, ...value });
    },
  });
  const { client } = render(<Row />);
  await openEditor(user);
  const text = await screen.findByRole("textbox", {
    name: englishCopy["settings.signatureLabel"],
  });
  await user.clear(text);
  await user.type(text, "Grace Hopper");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(client.getQueryState(["me-email-signature"])?.status).toBe("error"),
  );
  expect(await screen.findByText("Grace Hopper")).toBeTruthy();
  expect(screen.queryByText("Ada Lovelace")).toBeNull();
});

it("never shows the next member a save the last one left in flight", async () => {
  const user = steppedClock();
  let answerSave: (() => void) | undefined;
  let answerRead: (() => void) | undefined;
  let signedInNext = false;
  const ada = meFixture({});
  const grace = { ...ada, user: { ...ada.user, id: "user-grace" } };
  signatureBackend({
    me: () => (signedInNext ? grace : ada),
    read: () =>
      signedInNext
        ? new Promise<Response>((resolve) => {
            answerRead = () =>
              resolve(jsonResponse({ ...OWN_TEXT, body: "Grace Hopper" }));
          })
        : jsonResponse(OWN_TEXT),
    saved: (value) =>
      new Promise<Response>((resolve) => {
        answerSave = () => resolve(jsonResponse({ ...OWN_TEXT, ...value }));
      }),
  });
  const { client, unmount } = render(<Row />);
  await openEditor(user);
  const text = await screen.findByRole("textbox", {
    name: englishCopy["settings.signatureLabel"],
  });
  await user.clear(text);
  await user.type(text, "Ada, just typed");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() => expect(answerSave).toBeDefined());
  signedInNext = true;
  await act(() => resetToSignedOut(client));
  unmount();
  renderBare(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <Row />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await waitFor(() => expect(answerRead).toBeDefined());
  answerSave?.();
  await waitFor(() => expect(client.isMutating()).toBe(0));
  expect(client.getQueryData(["me-email-signature"])).toBeUndefined();
  expect(screen.queryByText(/Ada/)).toBeNull();
  answerRead?.();
  expect(await screen.findByText("Grace Hopper")).toBeTruthy();
});

it("keeps the saved text when an older read answers after the page was left", async () => {
  const user = steppedClock();
  let answerSave: (() => void) | undefined;
  let answerOldRead: (() => void) | undefined;
  let reads = 0;
  signatureBackend({
    read: () => {
      reads += 1;
      if (reads <= 2) return jsonResponse(OWN_TEXT);
      return new Promise<Response>((resolve) => {
        answerOldRead ??= () => resolve(jsonResponse(OWN_TEXT));
      });
    },
    saved: (value) =>
      new Promise<Response>((resolve) => {
        answerSave = () => resolve(jsonResponse({ ...OWN_TEXT, ...value }));
      }),
  });
  const { client, unmount } = render(<Row />);
  const dialog = within(await openEditor(user));
  const text = dialog.getByRole("textbox", {
    name: englishCopy["settings.signatureLabel"],
  });
  await user.clear(text);
  await user.type(text, "Grace Hopper");
  await user.click(dialog.getByRole("button", { name: "Save" }));
  const queryKey = ["me-email-signature"];
  void client.refetchQueries({ queryKey });
  await waitFor(() =>
    expect([answerSave, answerOldRead]).not.toContain(undefined),
  );
  unmount();
  answerSave?.();
  await waitFor(() => expect(client.isMutating()).toBe(0));
  answerOldRead?.();
  await waitFor(() => expect(client.isFetching({ queryKey })).toBe(0));
  renderBare(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <Row />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  expect(await screen.findByText("Grace Hopper")).toBeTruthy();
});

const CHANGED_ELSEWHERE: EmailSignature = {
  body: "Ada, from another tab",
  html: "<p>Ada</p>",
  title: "CTO",
  phone: "+49 40 9876",
  template_active: false,
};

it("edits what the server holds now, not what the page loaded with", async () => {
  const user = steppedClock();
  let stored = NO_SIGNATURE;
  const { writes } = signatureBackend({ read: () => jsonResponse(stored) });
  render(<Row />);
  await screen.findByText(/^Closes with/);
  stored = CHANGED_ELSEWHERE;
  await openEditor(user);
  const html = await screen.findByRole<HTMLTextAreaElement>("textbox", {
    name: englishCopy["settings.signatureHtmlLabel"],
  });
  expect(html.value).toBe(CHANGED_ELSEWHERE.html);
  await user.type(html, "!");
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(writes).toEqual([
      { body: CHANGED_ELSEWHERE.body, html: `${CHANGED_ELSEWHERE.html}!` },
    ]),
  );
});

it("sends a cleared field empty and leaves out one that did not change", async () => {
  const user = steppedClock();
  const { writes } = signatureBackend({
    read: () => jsonResponse({ ...OWN_TEXT, template_active: true }),
  });
  render(<Row />);
  await screen.findByText(englishCopy["settings.signatureFromTemplate"]);
  await openEditor(user);
  await user.clear(
    await screen.findByRole("textbox", {
      name: englishCopy["settings.signaturePhone"],
    }),
  );
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(writes).toEqual([{ body: OWN_TEXT.body, phone: "" }]),
  );
});

it("does not open when the read before editing fails, and opens on Retry", async () => {
  const user = steppedClock();
  let reachable = true;
  signatureBackend({
    read: () => (reachable ? jsonResponse(OWN_TEXT) : refused()),
  });
  render(<Row />);
  await screen.findByText("Ada Lovelace");
  reachable = false;
  await user.click(await loadedEdit());
  expect((await screen.findByRole("alert")).textContent).toBe(
    englishCopy["settings.signatureLoadFailed"],
  );
  expect(screen.queryByRole("dialog")).toBeNull();
  reachable = true;
  await user.click(
    screen.getByRole("button", { name: englishCopy["common.retry"] }),
  );
  expect(await screen.findByRole("dialog")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});

it("asks once for a double press and shows the button waiting", async () => {
  const user = steppedClock();
  let reads = 0;
  let answer: ((response: Response) => void) | undefined;
  signatureBackend({
    read: () => {
      reads += 1;
      return reads === 1
        ? jsonResponse(OWN_TEXT)
        : new Promise<Response>((resolve) => {
            answer = resolve;
          });
    },
  });
  render(<Row />);
  await screen.findByText("Ada Lovelace");
  const edit = await loadedEdit();
  await user.dblClick(edit);
  await waitFor(() => expect(edit.getAttribute("aria-busy")).toBe("true"));
  await user.click(edit);
  expect(reads).toBe(2);
  expect(screen.queryByRole("dialog")).toBeNull();
  answer?.(jsonResponse(OWN_TEXT));
  expect(await screen.findByRole("dialog")).toBeTruthy();
});

it.each([true, false])(
  "warns that saving as plain text deletes the stored HTML (template %s)",
  async (template) => {
    const user = steppedClock();
    signatureBackend({
      read: () =>
        jsonResponse({
          ...OWN_TEXT,
          html: "<p>Ada</p>",
          template_active: template,
        }),
    });
    render(<Row />);
    await screen.findByText(englishCopy["settings.signatureOwnHtml"]);
    const dialog = within(await openEditor(user));
    expect(dialog.queryByRole("status")).toBeNull();
    const plain = dialog.getByRole("button", { name: "Plain text" });
    await user.click(plain);
    const warning = dialog.getByRole("status");
    expect(warning.textContent).toBe(
      englishCopy["settings.signatureHtmlDropped"],
    );
    expect(plain.getAttribute("aria-describedby")).toBe(warning.id);
    await user.click(dialog.getByRole("button", { name: "HTML" }));
    expect(dialog.queryByRole("status")).toBeNull();
  },
);

it("does not warn about HTML when none is stored", async () => {
  const user = steppedClock();
  signatureBackend({ read: () => jsonResponse(OWN_TEXT) });
  render(<Row />);
  await screen.findByText("Ada Lovelace");
  const dialog = within(await openEditor(user));
  await user.click(dialog.getByRole("button", { name: "HTML" }));
  await user.click(dialog.getByRole("button", { name: "Plain text" }));
  expect(dialog.queryByRole("status")).toBeNull();
});

it("shows the closing a send adds, and describes Edit with it", async () => {
  const { previews } = signatureBackend({
    read: () => jsonResponse(NO_SIGNATURE),
  });
  render(<Row />);
  const value = await screen.findByText(
    "Closes with “Best regards, Ada Lovelace”",
  );
  const described = (await editButton())
    .getAttribute("aria-describedby")
    ?.split(" ")
    .map((id) => document.getElementById(id)?.textContent);
  expect(described).toEqual([
    englishCopy["settings.signatureSub"],
    value.textContent,
  ]);
  expect(previews).toEqual([{ body: "", subject: "" }]);
});

it.each<[string, () => Response]>([
  ["adds nothing", () => jsonResponse({ kind: "none", text: "" })],
  ["cannot be read", refused],
])("says there is no signature when the sign-off %s", async (_, signOff) => {
  signatureBackend({ read: () => jsonResponse(NO_SIGNATURE), signOff });
  render(<Row />);
  expect(
    await screen.findByText(englishCopy["settings.signatureNone"]),
  ).toBeTruthy();
});

it("claims nothing until the sign-off has answered", async () => {
  signatureBackend({
    read: () => jsonResponse(NO_SIGNATURE),
    signOff: () => new Promise<Response>(() => undefined),
  });
  render(<Row />);
  await loadedEdit();
  expect(screen.queryByText(englishCopy["settings.signatureNone"])).toBeNull();
});

it.each([
  ["", "settings.signatureLabel"],
  ["<p>Ada</p>", "settings.signatureHtmlLabel"],
] as const)(
  "starts in the signature it edits (html %j)",
  async (html, label) => {
    const user = steppedClock();
    signatureBackend({ read: () => jsonResponse({ ...OWN_TEXT, html }) });
    render(<Row />);
    await openEditor(user);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("textbox", { name: englishCopy[label] }),
      ),
    );
  },
);

it("asks before a close drops the typed signature", async () => {
  const user = steppedClock();
  const { writes } = signatureBackend({ read: () => jsonResponse(OWN_TEXT) });
  render(<Row />);
  await screen.findByText("Ada Lovelace");
  await openEditor(user);
  await user.type(
    await screen.findByRole("textbox", {
      name: englishCopy["settings.signatureLabel"],
    }),
    "!",
  );
  await user.keyboard("{Escape}");
  const question = within(
    await screen.findByRole("dialog", { name: englishCopy["unsaved.title"] }),
  );
  await user.click(
    question.getByRole("button", { name: englishCopy["unsaved.discard"] }),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(writes).toEqual([]);
});

const OWN_HTML: EmailSignature = { ...OWN_TEXT, html: "<p>Ada</p>" };
const answerLost = () => Promise.reject(new TypeError("Failed to fetch"));

it("sends every field again once an answer was lost, however often", async () => {
  const user = steppedClock();
  const { writes } = signatureBackend({
    read: () => jsonResponse(OWN_HTML),
    saved: answerLost,
  });
  render(<Row />);
  await screen.findByText(englishCopy["settings.signatureOwnHtml"]);
  const dialog = within(await openEditor(user));
  const save = dialog.getByRole("button", { name: "Save" });
  await user.click(dialog.getByRole("button", { name: "Plain text" }));
  await user.click(save);
  await dialog.findByText(englishCopy["settings.saveFailed"]);
  await user.click(dialog.getByRole("button", { name: "HTML" }));
  await user.click(save);
  await waitFor(() => expect(writes).toHaveLength(2));
  await dialog.findByText(englishCopy["settings.saveFailed"]);
  await user.click(save);
  await waitFor(() => expect(writes).toHaveLength(3));
  const everything = {
    body: OWN_HTML.body,
    html: OWN_HTML.html,
    title: OWN_HTML.title,
    phone: OWN_HTML.phone,
  };
  expect(writes).toEqual([
    { body: OWN_HTML.body, html: "" },
    everything,
    everything,
  ]);
});

it("can put the opening's HTML back after an answer was lost", async () => {
  const user = steppedClock();
  let reachable = false;
  const { writes } = signatureBackend({
    read: () => jsonResponse(OWN_HTML),
    saved: (value) =>
      reachable ? jsonResponse({ ...OWN_HTML, ...value }) : answerLost(),
  });
  render(<Row />);
  await screen.findByText(englishCopy["settings.signatureOwnHtml"]);
  const dialog = within(await openEditor(user));
  const html = dialog.getByRole("textbox", {
    name: englishCopy["settings.signatureHtmlLabel"],
  });
  const save = dialog.getByRole<HTMLButtonElement>("button", { name: "Save" });
  await user.type(html, "!");
  await user.click(save);
  await dialog.findByText(englishCopy["settings.saveFailed"]);
  await user.type(html, "{Backspace}");
  expect(save.disabled).toBe(false);
  await user.keyboard("{Escape}");
  const question = within(
    await screen.findByRole("dialog", { name: englishCopy["unsaved.title"] }),
  );
  await user.click(
    question.getByRole("button", { name: englishCopy["unsaved.keepEditing"] }),
  );
  reachable = true;
  await user.click(save);
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(writes.at(-1)?.html).toBe(OWN_HTML.html);
});

it("says the signature did not load when Edit is pressed offline", async () => {
  const user = steppedClock();
  let reachable = true;
  signatureBackend({
    read: () => (reachable ? jsonResponse(OWN_TEXT) : answerLost()),
  });
  render(<Row />);
  await screen.findByText("Ada Lovelace");
  reachable = false;
  onlineManager.setOnline(false);
  await user.click(await loadedEdit());
  expect((await screen.findByRole("alert")).textContent).toBe(
    englishCopy["settings.signatureLoadFailed"],
  );
  expect(
    screen
      .getByRole("button", { name: englishCopy["common.retry"] })
      .getAttribute("aria-busy"),
  ).toBeNull();
});

it("reads the signature again on reconnect after it failed offline", async () => {
  let reachable = false;
  signatureBackend({
    read: () => (reachable ? jsonResponse(OWN_TEXT) : answerLost()),
  });
  onlineManager.setOnline(false);
  render(<Row />);
  await screen.findByRole("alert");

  reachable = true;
  onlineManager.setOnline(true);
  await screen.findByText("Ada Lovelace");
  expect(screen.queryByRole("alert")).toBeNull();
});

it.each([
  ["stays closed when focus moved to another field", "Display name", false],
  ["opens when the pressed button never took focus", undefined, true],
] as const)("%s", async (_, focusOn, opens) => {
  const user = steppedClock();
  let stored = OWN_TEXT;
  let answer: (() => void) | undefined;
  let reads = 0;
  signatureBackend({
    read: () => {
      reads += 1;
      return reads === 1
        ? jsonResponse(stored)
        : new Promise<Response>((resolve) => {
            answer = () => resolve(jsonResponse(stored));
          });
    },
  });
  render(
    <>
      <input aria-label="Display name" />
      <Row />
    </>,
  );
  await screen.findByText("Ada Lovelace");
  const edit = await loadedEdit();
  await user.click(edit);
  await waitFor(() => expect(answer).toBeDefined());
  edit.blur();
  if (focusOn) await user.click(screen.getByLabelText(focusOn));
  stored = { ...OWN_TEXT, body: "Grace Hopper" };
  answer?.();
  await screen.findByText("Grace Hopper", { selector: "span" });
  await waitFor(() => expect(edit.getAttribute("aria-busy")).toBeNull());
  expect(screen.queryByRole("dialog") !== null).toBe(opens);
  if (focusOn) {
    expect(document.activeElement).toBe(screen.getByLabelText(focusOn));
  }
});

it("keeps Edit when a background read fails after an earlier refusal", async () => {
  const user = steppedClock();
  let reachable = true;
  signatureBackend({
    read: () => (reachable ? jsonResponse(OWN_TEXT) : refused()),
  });
  const { client } = render(<Row />);
  const readInBackground = () =>
    client.refetchQueries({ queryKey: ["me-email-signature"] });
  await screen.findByText("Ada Lovelace");
  reachable = false;
  await user.click(await loadedEdit());
  await screen.findByRole("alert");
  reachable = true;
  await readInBackground();
  await screen.findByText("Ada Lovelace");
  reachable = false;
  await readInBackground();
  await waitFor(() =>
    expect(client.getQueryState(["me-email-signature"])?.status).toBe("error"),
  );
  expect((await editButton()).disabled).toBe(false);
  expect(screen.queryByRole("alert")).toBeNull();
});
