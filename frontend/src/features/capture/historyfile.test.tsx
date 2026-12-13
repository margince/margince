/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { BackfillPanel, resumeErrorOf } from "./backfill";
import { HistoryFileImport } from "./historyfile";

type Preview = components["schemas"]["HistoryFilePreview"];

const PREVIEW: Preview = {
  file_ref: "ref-1",
  file_name: "archive.pst",
  size_bytes: 2_000_000,
  total_messages: 30,
  selected_messages: 20,
  folders: [
    { id: "11", path: "Inbox", messages: 20, selected: true },
    { id: "12", path: "Deleted Items", messages: 10, selected: false },
    { id: "13", path: "Drafts", messages: 0, selected: false },
  ],
};

// One upload per test: the stub records the request and answers when told.
class FakeUpload {
  static last: FakeUpload;
  upload: { onprogress?: (e: ProgressEvent) => void } = {};
  onload?: () => void;
  onerror?: () => void;
  status = 0;
  responseText = "";
  sent?: FormData;
  withCredentials = false;
  url = "";
  constructor() {
    FakeUpload.last = this;
  }
  open(_method: string, url: string) {
    this.url = url;
  }
  send(body: FormData) {
    this.sent = body;
  }
  answer(status: number, body: unknown) {
    this.status = status;
    this.responseText = JSON.stringify(body);
    this.onload?.();
  }
}

const calls: Request[] = [];

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function render(ui: ReactNode) {
  return rtlRender(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  calls.length = 0;
  vi.stubGlobal("XMLHttpRequest", FakeUpload);
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      calls.push(request);
      const path = new URL(request.url).pathname;
      if (path.endsWith("/backfill/file/start")) {
        return jsonResponse({ state: "queued", file_name: "archive.pst" }, 202);
      }
      return jsonResponse({ state: "none" });
    }),
  );
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const mailbox = { provider: "graph", id: "conn-1" } as const;

async function pickFile(user: ReturnType<typeof userEvent.setup>) {
  const input = screen.getByLabelText(en["backfill.pstFileLabel"]);
  await user.upload(input, new File(["x"], "archive.pst"));
}

describe("importing an Outlook data file", () => {
  it("uploads the file, previews its folders and starts with the ticked ones", async () => {
    const user = userEvent.setup();
    const onStarted = vi.fn();
    render(
      <HistoryFileImport
        mailbox={mailbox}
        onBack={() => undefined}
        onStarted={onStarted}
      />,
    );
    await pickFile(user);
    expect(FakeUpload.last.url).toBe(
      "/v1/connectors/graph/backfill/file?connection_id=conn-1",
    );
    expect(FakeUpload.last.sent?.get("file")).toBeInstanceOf(File);
    FakeUpload.last.upload.onprogress?.({
      lengthComputable: true,
      loaded: 1,
      total: 2,
    } as ProgressEvent);
    const bar = await screen.findByRole("progressbar", {
      name: en["backfill.pstUploadProgress"],
    });
    expect(bar.getAttribute("aria-valuenow")).toBe("50");
    FakeUpload.last.answer(200, PREVIEW);

    // The dropzone also shows the chosen name, so wait for the preview itself.
    expect(await screen.findByText(/30 emails in the file/)).toBeTruthy();
    expect(screen.getAllByText("archive.pst").length).toBeGreaterThan(0);
    const inbox = screen.getByRole("checkbox", { name: /Inbox \(20\)/ });
    expect((inbox as HTMLInputElement).checked).toBe(true);
    const deleted = screen.getByRole("checkbox", { name: /Deleted Items/ });
    expect((deleted as HTMLInputElement).checked).toBe(false);
    expect(screen.getByText(/20 emails in the ticked/)).toBeTruthy();

    await user.click(deleted);
    await user.click(screen.getByRole("checkbox", { name: /Inbox/ }));
    await user.click(
      screen.getByRole("button", { name: en["backfill.pstStartCta"] }),
    );
    await waitFor(() => expect(onStarted).toHaveBeenCalled());
    const start = calls.find((r) =>
      new URL(r.url).pathname.endsWith("/backfill/file/start"),
    );
    expect(await start?.json()).toEqual({
      file_ref: "ref-1",
      folder_ids: ["12"],
    });
  });

  it("says a folder is needed when none is ticked and does not start", async () => {
    const user = userEvent.setup();
    const onStarted = vi.fn();
    render(
      <HistoryFileImport
        mailbox={mailbox}
        onBack={() => undefined}
        onStarted={onStarted}
      />,
    );
    await pickFile(user);
    FakeUpload.last.answer(200, PREVIEW);
    await user.click(await screen.findByRole("checkbox", { name: /Inbox/ }));
    const start = screen.getByRole("button", {
      name: en["backfill.pstStartCta"],
    });
    expect((start as HTMLButtonElement).disabled).toBe(false);
    await user.click(start);
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(onStarted).not.toHaveBeenCalled();
  });

  it("does not let a folder without messages be ticked", async () => {
    const user = userEvent.setup();
    render(
      <HistoryFileImport
        mailbox={mailbox}
        onBack={() => undefined}
        onStarted={() => undefined}
      />,
    );
    await pickFile(user);
    FakeUpload.last.answer(200, PREVIEW);
    const drafts = await screen.findByRole("checkbox", { name: /Drafts/ });
    expect((drafts as HTMLInputElement).disabled).toBe(true);
  });

  it("drops the folder refusal once the ticks change", async () => {
    const user = userEvent.setup();
    render(
      <HistoryFileImport
        mailbox={mailbox}
        onBack={() => undefined}
        onStarted={() => undefined}
      />,
    );
    await pickFile(user);
    FakeUpload.last.answer(200, PREVIEW);
    const inbox = await screen.findByRole("checkbox", { name: /Inbox/ });
    await user.click(inbox);
    await user.click(
      screen.getByRole("button", { name: en["backfill.pstStartCta"] }),
    );
    expect(await screen.findByRole("alert")).toBeTruthy();
    await user.click(inbox);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("still finishes a start that was accepted after the dialog was left", async () => {
    let accept: (response: Response) => void = () => undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        calls.push(request);
        if (new URL(request.url).pathname.endsWith("/backfill/file/start")) {
          return new Promise<Response>((resolve) => {
            accept = resolve;
          });
        }
        return jsonResponse({ state: "none" });
      }),
    );
    const user = userEvent.setup();
    const onStarted = vi.fn();
    render(
      <HistoryFileImport
        mailbox={mailbox}
        onBack={() => undefined}
        onStarted={onStarted}
      />,
    );
    await pickFile(user);
    FakeUpload.last.answer(200, PREVIEW);
    await user.click(
      await screen.findByRole("button", { name: en["backfill.pstStartCta"] }),
    );
    await waitFor(() =>
      expect(
        calls.some((r) =>
          new URL(r.url).pathname.endsWith("/backfill/file/start"),
        ),
      ).toBe(true),
    );
    cleanup();
    accept(jsonResponse({ state: "queued", file_name: "archive.pst" }, 202));
    await waitFor(() => expect(onStarted).toHaveBeenCalled());
  });

  it.each([
    [422, "pst_ansi", "backfill.pstError.ansi"],
    [422, "pst_four_k_pages", "backfill.pstError.fourK"],
    [422, "pst_encrypted", "backfill.pstError.encrypted"],
    [422, "pst_not_a_pst", "backfill.pstError.notPst"],
    [422, "pst_damaged", "backfill.pstError.damaged"],
    [422, "pst_too_many_items", "backfill.pstError.tooMany"],
    [422, "connector_unsupported", "backfill.pstError.unsupported"],
    [409, "backfill_running", "backfill.pstError.running"],
    [413, "body_too_large", "backfill.pstError.tooLarge"],
  ] as const)("says what to do for %i %s", async (status, code, key) => {
    const user = userEvent.setup();
    render(
      <HistoryFileImport
        mailbox={mailbox}
        onBack={() => undefined}
        onStarted={() => undefined}
      />,
    );
    await pickFile(user);
    FakeUpload.last.answer(status, { status, code, detail: "server words" });
    expect(await screen.findByText(en[key])).toBeTruthy();
    // The picker stays, so the next file can be tried.
    const input = screen.getByLabelText(en["backfill.pstFileLabel"]);
    expect((input as HTMLInputElement).disabled).toBe(false);
  });
});

describe("the dialog around the file path", () => {
  it("offers the file path for an Outlook mailbox only", async () => {
    render(
      <BackfillPanel
        provider="gmail"
        initial={{ state: "none" }}
        onClose={() => undefined}
      />,
    );
    await screen.findByRole("button", { name: en["backfill.skip"] });
    const body = document.querySelector(".panel-body.form-stack");
    expect(body?.firstElementChild?.tagName).not.toBe("P");
    expect(screen.queryByText(en["backfill.pstCta"])).toBeNull();
    cleanup();
    render(
      <BackfillPanel
        provider="graph"
        initial={{ state: "none" }}
        onClose={() => undefined}
      />,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByText(en["backfill.pstCta"]));
    expect(screen.getByLabelText(en["backfill.pstFileLabel"])).toBeTruthy();
  });

  it("shows a file run with its file name and no Continue", async () => {
    render(
      <BackfillPanel
        provider="graph"
        initial={{
          state: "error",
          file_name: "archive.pst",
          resumable: true,
          counts: { captured: 5, messages_scanned: 9 },
        }}
        onClose={() => undefined}
      />,
    );
    expect(await screen.findByText("From file archive.pst.")).toBeTruthy();
    expect(screen.queryByText(en["backfill.resumeCta"])).toBeNull();
    expect(screen.getByText(en["backfill.restart"])).toBeTruthy();
  });

  it("continues a failed file run with its stored file and folders", async () => {
    render(
      <BackfillPanel
        provider="graph"
        connectionId="conn-1"
        initial={{
          state: "error",
          file_name: "archive.pst",
          file_ref: "ref-1",
          folder_ids: ["11"],
          resumable: true,
          counts: { captured: 5, messages_scanned: 9 },
        }}
        onClose={() => undefined}
      />,
    );
    await userEvent
      .setup()
      .click(await screen.findByText(en["backfill.resumeCta"]));
    await waitFor(() => expect(calls.length).toBeGreaterThan(0));
    const start = calls.find((c) =>
      c.url.endsWith("file/start?connection_id=conn-1"),
    );
    expect(await start?.json()).toEqual({
      file_ref: "ref-1",
      folder_ids: ["11"],
    });
  });

  it("shows why a continue was refused", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse(
          {
            title: "x",
            status: 409,
            code: "backfill_running",
            detail: "Gone.",
          },
          409,
        ),
      ),
    );
    render(
      <BackfillPanel
        provider="graph"
        initial={{
          state: "error",
          file_name: "a.pst",
          file_ref: "r",
          resumable: true,
        }}
        onClose={() => undefined}
      />,
    );
    await userEvent
      .setup()
      .click(await screen.findByText(en["backfill.resumeCta"]));
    expect(await screen.findByText(/Gone\./)).toBeTruthy();
  });

  it("opens straight on the file step when asked", async () => {
    render(
      <BackfillPanel
        provider="graph"
        fileFirst
        initial={{ state: "done" }}
        onClose={() => undefined}
      />,
    );
    expect(
      await screen.findByLabelText(en["backfill.pstFileLabel"]),
    ).toBeTruthy();
  });

  it("shows a refused continuation only for the file it named", () => {
    const t = (key: string) => key;
    const none = { error: null, isError: false };
    const refused = {
      error: new Error("x"),
      isError: true,
      variables: { fileRef: "old" },
    };
    expect(resumeErrorOf(none, refused, "old", t as never)).not.toBeNull();
    expect(resumeErrorOf(none, refused, "new", t as never)).toBeNull();
  });

  it("hides a refused window start on a file run", () => {
    const t = (key: string) => key;
    const refusedStart = { error: new Error("x"), isError: true };
    const none = { error: null, isError: false };
    expect(resumeErrorOf(refusedStart, none, "ref", t as never)).toBeNull();
    expect(resumeErrorOf(refusedStart, none, null, t as never)).not.toBeNull();
  });
});
