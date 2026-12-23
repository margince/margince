/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { ChangePasswordCard } from "./passwordcard";

// What this card must not do is let someone press submit into a request the
// server will refuse, and what it must not do afterwards is throw away the
// session the server just handed back. Both are cheaper to hold here than to
// discover in the product.
//
// The three fields live in a dialog the row's verb opens, so every case here
// opens it first — and the two buttons are named for what each one does, the
// row's for opening the form and the dialog's for saving what was typed into
// it, which is what keeps them tellable apart while both are mounted.

function renderCard(
  client = new QueryClient({
    defaultOptions: { mutations: { retry: false }, queries: { retry: false } },
  }),
  onChanged?: () => void,
) {
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ChangePasswordCard onChanged={onChanged} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const submitButton = () =>
  screen.getByRole("button", { name: /^save new password$/i });

// The dialog, opened. Every case needs it, and `userEvent.setup()` is called
// once per test by the caller rather than here: one instance carries the shared
// input-device state, and a second one forgets which keys the first left held.
async function openForm(
  user: ReturnType<typeof userEvent.setup>,
  client?: QueryClient,
  onChanged?: () => void,
) {
  renderCard(client, onChanged);
  await user.click(screen.getByRole("button", { name: /^change password$/i }));
  return screen.getByRole("dialog");
}

// The three fields, filled with a change the server would accept, and saved.
async function submitChange(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByLabelText(/current password/i), "old password!");
  await user.type(
    screen.getByLabelText(/^new password/i),
    "a fine new password",
  );
  await user.type(
    screen.getByLabelText(/confirm new password/i),
    "a fine new password",
  );
  await user.click(submitButton());
}

const refusal = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/problem+json" },
  });

// The 422 shape httperr.Validation writes for a refused new password.
const validation = (code: string) => ({
  code: "validation_error",
  detail: "english",
  details: { errors: [{ field: "new_password", code, message: "english" }] },
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("ChangePasswordCard", () => {
  it("keeps the reader signed in after the change and re-asks who they are", async () => {
    // The server answers a successful change with the cookie of a session it
    // minted for this caller, so the app must NOT land on the login screen —
    // that is what resetToSignedOut does, by dropping every cached query and
    // resetting the identity probe. What the card owes instead is a re-probe:
    // the identity's answer can change with the password (a forced rotation
    // is lifted by this call), and the caller that sent the reader here is
    // told so it can move on.
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(null, { status: 204 }),
    );
    const client = new QueryClient({
      defaultOptions: {
        mutations: { retry: false },
        queries: { retry: false },
      },
    });
    client.setQueryData(["me"], { email: "a@b.test" });
    client.setQueryData(["contacts"], []);
    const onChanged = vi.fn();
    await openForm(user, client, onChanged);

    await submitChange(user);
    await screen.findByRole("status");

    await waitFor(() => expect(onChanged).toHaveBeenCalledOnce());
    const me = client.getQueryCache().find({ queryKey: ["me"] });
    expect(me).toBeDefined();
    expect(me?.state.data).toEqual({ email: "a@b.test" });
    expect(me?.state.isInvalidated).toBe(true);
    // Nothing else cached belonged to a session that ended: this one did not.
    expect(client.getQueryData(["contacts"])).toEqual([]);
  });

  // The change revokes every grant and passport issued for the reader, not
  // only their other sessions, so the form says so before anything is typed.
  it("warns what else stops before the fields", async () => {
    const user = userEvent.setup();
    const dialog = await openForm(user);
    const warning = within(dialog).getByText(
      englishCopy["account.passwordWarnTitle"],
    );
    const firstField = within(dialog).getByLabelText(/current password/i);
    expect(
      warning.compareDocumentPosition(firstField) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(within(dialog).getByText(/agents acting for you/)).toBeTruthy();
  });

  it("opens the form at once on a forced change, still warning about other sessions", async () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="en">
          <ChangePasswordCard forced />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByLabelText(
        new RegExp(englishCopy["password.current"]),
      ),
    ).toBeTruthy();
    // An operator can force a change on an account already in use, and the
    // change still ends its other sessions, grants and passports.
    expect(
      within(dialog).getByText(englishCopy["account.passwordWarnTitle"]),
    ).toBeTruthy();
  });

  it("says each empty field is required on Change, focuses the first, and sends nothing", async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    await openForm(user);

    await user.click(submitButton());

    expect(screen.getByText("Current password is required.")).toBeVisible();
    expect(screen.getByLabelText(/current password/i)).toHaveFocus();
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("will not submit until the confirmation matches", async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    await openForm(user);

    await user.type(
      screen.getByLabelText(/current password/i),
      "old password!",
    );
    await user.type(
      screen.getByLabelText(/^new password/i),
      "a fine new password",
    );
    await user.type(
      screen.getByLabelText(/confirm new password/i),
      "a fine new passwrod",
    );

    await user.click(submitButton());
    expect(screen.getByText(/passwords do not match/i)).toBeInTheDocument();
    expect(screen.getByLabelText(/confirm new password/i)).toHaveFocus();
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("will not submit a new password below the server's floor", async () => {
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    await openForm(user);

    await user.type(
      screen.getByLabelText(/current password/i),
      "old password!",
    );
    await user.type(screen.getByLabelText(/^new password/i), "short");
    await user.type(screen.getByLabelText(/confirm new password/i), "short");

    await user.click(submitButton());
    expect(screen.getByLabelText(/^new password/i)).toHaveFocus();
    // The refusal is announced and reads in the danger tone — not in the same
    // meta-grey as the neutral hint it replaces, and not in the same grey as
    // the success line this card shows in the very same slot.
    const refusal = screen.getByRole("alert");
    expect(refusal).toHaveTextContent(/at least 12 characters/i);
    expect(refusal).toHaveClass("field-error");
    expect(screen.getByLabelText(/^new password/i)).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(fetchSpy).not.toHaveBeenCalled();
  });

  it("counts the floor in characters, not bytes", async () => {
    // ELEVEN emoji is the boundary that separates the two implementations:
    // eleven characters, but twenty-two UTF-16 code units. A `.length` check
    // sees 22 and enables the button on a password the server will reject with
    // a 422; a code-point count sees 11 and refuses it here. A shorter sample
    // proves nothing — four emoji is eight units, below the floor either way.
    const user = userEvent.setup();
    const fetchSpy = vi.spyOn(globalThis, "fetch");
    await openForm(user);

    await user.type(
      screen.getByLabelText(/current password/i),
      "old password!",
    );
    await user.type(screen.getByLabelText(/^new password/i), "🔑".repeat(11));
    await user.type(
      screen.getByLabelText(/confirm new password/i),
      "🔑".repeat(11),
    );
    await user.click(submitButton());
    expect(fetchSpy).not.toHaveBeenCalled();

    // And exactly twelve characters clears it.
    await user.clear(screen.getByLabelText(/^new password/i));
    await user.clear(screen.getByLabelText(/confirm new password/i));
    const twelve = "🔑🗝".repeat(6);
    await user.type(screen.getByLabelText(/^new password/i), twelve);
    await user.type(screen.getByLabelText(/confirm new password/i), twelve);
    expect(screen.getByLabelText(/^new password/i)).not.toHaveAttribute(
      "aria-invalid",
      "true",
    );

    // One character repeated is refused with the reason, however long.
    await user.clear(screen.getByLabelText(/^new password/i));
    await user.type(screen.getByLabelText(/^new password/i), "🔑".repeat(12));
    expect(screen.getByText(/one character repeated/i)).toBeInTheDocument();
  });

  it("sends both passwords under the keys the server reads", async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(null, { status: 204 }),
    );
    await openForm(user);

    await submitChange(user);

    await waitFor(() => expect(globalThis.fetch).toHaveBeenCalledOnce());
    // The generated client hands its transport one Request rather than a URL
    // and an init pair, so the wire claim is read off the request itself.
    const [sent] = vi.mocked(globalThis.fetch).mock.calls[0];
    if (!(sent instanceof Request)) {
      throw new Error(`expected a Request on the wire, got ${typeof sent}`);
    }
    expect(sent.url).toContain("/v1/auth/change-password");
    expect(sent.method).toBe("POST");
    const body = JSON.parse(await sent.text());
    expect(body.current_password).toBe("old password!");
    expect(body.new_password).toBe("a fine new password");
    // The confirmation is a client-side check and has no business on the wire.
    expect(body).not.toHaveProperty("confirm");
  });

  it("stops claiming success once a later attempt fails", async () => {
    // Otherwise the page states both that the password changed and that it did
    // not, and the reader has no way to tell which is current.
    const user = userEvent.setup();
    const fetchSpy = vi
      .spyOn(globalThis, "fetch")
      .mockResolvedValueOnce(new Response(null, { status: 204 }))
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ detail: "nope" }), {
          status: 401,
          headers: { "Content-Type": "application/problem+json" },
        }),
      );
    await openForm(user);

    // Reopened for the second attempt, because the first one succeeded and a
    // successful change closes the dialog. That is the shape of the real
    // sequence this case is about: a reader who changed their password, came
    // back, and got refused.
    const fill = async (next: string) => {
      await user.type(
        screen.getByLabelText(/current password/i),
        "old password!",
      );
      await user.type(screen.getByLabelText(/^new password/i), next);
      await user.type(screen.getByLabelText(/confirm new password/i), next);
      await user.click(submitButton());
    };
    await fill("a fine new password");
    await screen.findByRole("status");

    await user.click(
      screen.getByRole("button", { name: /^change password$/i }),
    );
    await fill("another fine password");
    await screen.findByRole("alert");
    expect(screen.queryByRole("status")).toBeNull();
    expect(fetchSpy).toHaveBeenCalledTimes(2);
  });

  it("says which field the server refused rather than a generic failure", async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      refusal(401, {
        code: "current_password_invalid",
        detail: "the current password does not match",
      }),
    );
    await openForm(user);

    await submitChange(user);

    // Which of the two fields was wrong is the whole value of the message;
    // a generic "couldn't be changed" would send someone re-typing both.
    expect(await screen.findByRole("alert")).toHaveTextContent(
      englishCopy["password.currentWrong"],
    );
  });

  describe("in the reader's own language", () => {
    async function submitInGerman(body: unknown, status: number) {
      const user = userEvent.setup();
      vi.spyOn(globalThis, "fetch").mockResolvedValue(refusal(status, body));
      render(
        <QueryClientProvider client={new QueryClient()}>
          <LocaleProvider initial="de">
            <ChangePasswordCard />
          </LocaleProvider>
        </QueryClientProvider>,
      );
      await user.click(screen.getByRole("button", { name: "Passwort ändern" }));
      await user.type(screen.getByLabelText(/aktuelles passwort/i), "x");
      await user.type(
        screen.getAllByLabelText(/^neues passwort/i)[0],
        "a fine new password",
      );
      await user.type(
        screen.getByLabelText(/neues passwort bestätigen/i),
        "a fine new password",
      );
      await user.click(
        screen.getByRole("button", { name: "Neues Passwort speichern" }),
      );
      return screen.findByRole("alert");
    }

    it.each([
      [
        "a wrong current password",
        401,
        { code: "current_password_invalid", detail: "english" },
        "Das aktuelle Passwort stimmt nicht. Prüfe es und gib es erneut ein.",
      ],
      [
        "a locked account",
        401,
        { code: "account_locked", detail: "english" },
        "Das Konto ist nach zu vielen falschen Passwörtern gesperrt. Warte 15 Minuten und versuche es dann erneut.",
      ],
      [
        "a new password equal to the current one",
        422,
        validation("unchanged"),
        "Das neue Passwort ist dasselbe wie das aktuelle. Wähle ein anderes Passwort.",
      ],
      [
        "a new password outside the length rule",
        422,
        validation("length"),
        "Verwende ein neues Passwort mit 12 bis 256 Zeichen.",
      ],
      [
        "a new password equal to the account's address",
        422,
        validation("email"),
        "Das neue Passwort ist deine E-Mail-Adresse. Wähle ein anderes Passwort.",
      ],
    ])("names %s", async (_case, status, body, sentence) => {
      expect(await submitInGerman(body, status)).toHaveTextContent(sentence);
    });
  });

  // The fields stay editable while the change is in flight, so `ready` — the
  // precondition that decides whether the change may START — can go false in
  // the middle of a request that has already left. Read as a refusal at that
  // point it would natively disable the button, and a natively disabled button
  // drops the focus the reader is standing on and stops exposing the busy
  // state, mid-change.
  it("stays busy when a field is cleared after the change is already going", async () => {
    const user = userEvent.setup();
    // Never settles: the in-flight state is a state to look at rather than a
    // window this test has to race.
    vi.spyOn(globalThis, "fetch").mockReturnValue(new Promise(() => {}));
    await openForm(user);
    await user.type(
      screen.getByLabelText(/current password/i),
      "old-password-1",
    );
    await user.type(
      screen.getByLabelText(/^new password/i),
      "new-password-long",
    );
    await user.type(
      screen.getByLabelText(/confirm new password/i),
      "new-password-long",
    );
    await user.click(submitButton());

    await waitFor(() =>
      expect(submitButton()).toHaveAttribute("aria-busy", "true"),
    );
    await user.clear(screen.getByLabelText(/current password/i));

    // Still going, still focusable, still saying so.
    expect(submitButton()).toHaveAttribute("aria-busy", "true");
    expect(submitButton()).toBeEnabled();
  });

  it("closes the dialog on success so the typed password does not linger on screen", async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(null, { status: 204 }),
    );
    await openForm(user);

    await submitChange(user);

    expect(await screen.findByRole("status")).toHaveTextContent(
      /password changed/i,
    );
    // Gone, not blank: the outcome is a sentence on the row, and a reader who
    // has just changed their password has nothing left to type here.
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByLabelText(/current password/i)).toBeNull();
  });
});
