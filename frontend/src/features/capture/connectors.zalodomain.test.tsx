/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ZaloDomainFileStep } from "./connectors.zalodomain";

type ZaloDomainFile = components["schemas"]["ZaloDomainVerification"];

const CODE = "VzQC6wkaBK1jshzBv_ibOnRbZKpwcbmMDpG";
const SERVED: ZaloDomainFile = {
  fileName: `zalo_verifier${CODE}.html`,
  fileUrl: `https://crm.example/zalo_verifier${CODE}.html`,
  locks: [],
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

/** The api's answers: the file it serves, and what a save sends back. */
function mount(
  file: ZaloDomainFile,
  save: (value: string) => Response | Promise<Response> = () => json(SERVED),
) {
  const sent: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      if (request.method === "GET") return json(file);
      const body: { value: string } = await request.json();
      sent.push(body.value);
      return save(body.value);
    }),
  );
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ZaloDomainFileStep />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { user: userEvent.setup(), sent };
}

describe("Zalo's verification file", () => {
  it("sends the text Zalo shows as pasted and shows the address Zalo checks", async () => {
    const { user, sent } = mount({ locks: [] });
    await user.click(
      await screen.findByRole("button", {
        name: en["addChannel.zalo.verifierEnter"],
      }),
    );
    const tag = `<meta property="zalo-platform-site-verification" content="${CODE}" />`;
    await user.click(
      screen.getByRole("textbox", {
        name: en["addChannel.zalo.verifierLabel"],
      }),
    );
    await user.paste(tag);
    await user.click(
      screen.getByRole("button", { name: en["addChannel.zalo.verifierSave"] }),
    );
    expect(
      await screen.findByRole("textbox", {
        name: en["addChannel.zalo.verifierFile"],
      }),
    ).toHaveTextContent(SERVED.fileUrl ?? "");
    expect(sent).toEqual([tag]);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(
      screen.getByRole("button", {
        name: en["addChannel.zalo.verifierChange"],
      }),
    ).toBeVisible();
  });

  it("puts a refusal of the pasted text on its field and keeps the dialog", async () => {
    const { user } = mount({ locks: [] }, () =>
      json(
        {
          status: 422,
          code: "validation_error",
          title: "Unprocessable",
          detail: "Paste the name of the HTML file.",
          details: {
            errors: [
              {
                field: "value",
                code: "zalo_verifier_unreadable",
                message: "Paste the name of the HTML file.",
              },
            ],
          },
        },
        422,
      ),
    );
    await user.click(
      await screen.findByRole("button", {
        name: en["addChannel.zalo.verifierEnter"],
      }),
    );
    await user.type(
      screen.getByRole("textbox", {
        name: en["addChannel.zalo.verifierLabel"],
      }),
      "zalo",
    );
    await user.click(
      screen.getByRole("button", { name: en["addChannel.zalo.verifierSave"] }),
    );
    expect(
      await screen.findByText(en["addChannel.zalo.verifierUnreadable"]),
    ).toBeVisible();
    expect(screen.getByRole("dialog")).toBeVisible();
  });

  it("opens a change on the file served now and will not save an empty field", async () => {
    const { user, sent } = mount(SERVED);
    await user.click(
      await screen.findByRole("button", {
        name: en["addChannel.zalo.verifierChange"],
      }),
    );
    const field = screen.getByRole("textbox", {
      name: en["addChannel.zalo.verifierLabel"],
    });
    expect(field).toHaveValue(SERVED.fileName);
    await user.clear(field);
    const save = screen.getByRole("button", {
      name: en["addChannel.zalo.verifierSave"],
    });
    expect(save).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByText(en["addChannel.zalo.verifierNeeded"]),
    ).toBeVisible();
    await user.type(field, "{Enter}");
    expect(sent).toEqual([]);
  });

  it("warns on a change that the new file replaces the one served now", async () => {
    const { user } = mount(SERVED);
    await user.click(
      await screen.findByRole("button", {
        name: en["addChannel.zalo.verifierChange"],
      }),
    );
    expect(
      screen.getByText(
        en["addChannel.zalo.verifierReplaces"].replaceAll(
          "{file}",
          SERVED.fileName ?? "",
        ),
        { exact: false },
      ),
    ).toBeVisible();
  });

  it("holds the field while a save is on its way", async () => {
    const { user, sent } = mount(
      { locks: [] },
      () => new Promise<Response>(() => {}),
    );
    await user.click(
      await screen.findByRole("button", {
        name: en["addChannel.zalo.verifierEnter"],
      }),
    );
    const field = screen.getByRole("textbox", {
      name: en["addChannel.zalo.verifierLabel"],
    });
    expect(screen.queryByText(/Margince serves one file\./)).toBeNull();
    await user.type(field, `zalo_verifier${CODE}.html`);
    await user.click(
      screen.getByRole("button", { name: en["addChannel.zalo.verifierSave"] }),
    );
    await vi.waitFor(() => expect(field).toHaveAttribute("readonly"));
    await user.type(field, "x");
    expect(field).toHaveValue(`zalo_verifier${CODE}.html`);
    expect(sent).toEqual([`zalo_verifier${CODE}.html`]);
  });

  it("asks before it stops serving the file, and stops only on the confirm", async () => {
    const { user, sent } = mount(SERVED, () => json({ locks: [] }));
    const stop = await screen.findByRole("button", {
      name: en["addChannel.zalo.verifierStop"],
    });
    await user.click(stop);
    expect(
      screen.getByText(
        en["addChannel.zalo.verifierStopBody"].replace(
          "{file}",
          SERVED.fileName ?? "",
        ),
      ),
    ).toBeVisible();
    await user.click(
      screen.getByRole("button", { name: en["addChannel.zalo.verifierKeep"] }),
    );
    expect(sent).toEqual([]);

    await user.click(stop);
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: en["addChannel.zalo.verifierStop"],
      }),
    );
    expect(
      await screen.findByRole("button", {
        name: en["addChannel.zalo.verifierEnter"],
      }),
    ).toBeVisible();
    expect(sent).toEqual([""]);
    expect(
      screen.queryByRole("textbox", {
        name: en["addChannel.zalo.verifierFile"],
      }),
    ).not.toBeInTheDocument();
  });

  it("shows a file the server configuration sets, and says why it cannot change here", async () => {
    mount({
      ...SERVED,
      locks: [
        {
          key: "capture.zalo_domain_verifier",
          origin: {
            source: "env",
            name: "MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER",
          },
        },
      ],
    });
    const change = await screen.findByRole("button", {
      name: en["addChannel.zalo.verifierChange"],
    });
    expect(change).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getByRole("button", { name: en["addChannel.zalo.verifierStop"] }),
    ).toHaveAttribute("aria-disabled", "true");
    expect(
      screen.getAllByText(/MARGINCE_CAPTURE_ZALO_DOMAIN_VERIFIER/)[0],
    ).toBeVisible();
    expect(
      screen.getByRole("textbox", { name: en["addChannel.zalo.verifierFile"] }),
    ).toHaveTextContent(SERVED.fileUrl ?? "");
  });

  it("names the file alone while the api has no public address", async () => {
    mount({ fileName: SERVED.fileName, locks: [] });
    expect(
      await screen.findByRole("textbox", {
        name: en["addChannel.zalo.verifierFile"],
      }),
    ).toHaveTextContent(SERVED.fileName ?? "");
  });

  it("says a failed read instead of offering a file to enter", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        json(
          { status: 403, code: "permission_denied", title: "Forbidden" },
          403,
        ),
      ),
    );
    render(
      <QueryClientProvider
        client={
          new QueryClient({ defaultOptions: { queries: { retry: false } } })
        }
      >
        <LocaleProvider initial="en">
          <ZaloDomainFileStep />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    expect(
      await screen.findByText(en["common.permissionDenied"]),
    ).toBeVisible();
    expect(
      screen.queryByRole("button", {
        name: en["addChannel.zalo.verifierEnter"],
      }),
    ).not.toBeInTheDocument();
  });
});
