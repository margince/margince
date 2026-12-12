import {
  createContext,
  type ReactNode,
  type RefObject,
  useCallback,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { Button } from "../design-system/atoms";
import { ConfirmModal } from "../design-system/confirmmodal";
import { useT } from "../i18n";
import { entryDepth } from "../lib/historydepth";
import { navigate, type Route, useLiveHash } from "../lib/router";
import {
  type Saver,
  UnsavedContext,
  type UnsavedRegistry,
  useHasUnsavedChanges,
  useUnsavedGuard,
  useUnsavedRegistry,
} from "../lib/unsavedclaims";
import type { UrlParams } from "../lib/urlstate";

/**
 * Unsaved edits, and what happens when the reader leaves without saving them.
 *
 * A draft that is discarded without a word — a rewritten signature, a retyped
 * installation name, a voice profile somebody spent ten minutes on — is one
 * sidebar click away on every form in the product. Silently is the part that
 * matters: a form that warns you is annoying, a form that loses your work
 * without asking teaches you not to trust it with anything long.
 *
 * Two mechanisms, because there are two ways to leave and only one of them is
 * ours to intercept.
 *
 * A RELOAD or a closed tab is the browser's to ask about, through
 * `beforeunload`, and the browser's own dialog is the only thing allowed to
 * appear there — a page cannot render its own confirm at that point, and every
 * attempt to reads as a page fighting the window.
 *
 * A move WITHIN the app is ours, and it is asked with this product's own
 * `ConfirmModal`. `UnsavedGuard` is rendered ABOVE the routed screen (App.tsx),
 * because a guard can only hold the moves it is still mounted for: inside a
 * screen it caught that screen's own tabs and lost everything the instant the
 * reader left for another page. What it holds is CONTENT, never the URL. A guard
 * wired into `hashchange` would also intercept Back and Forward, where undoing
 * the browser's own history gesture means rewriting entries underneath the
 * reader — and the failure mode of getting that wrong is broken navigation for
 * everybody, far worse than the loss it prevents. So the subtree waits, the URL
 * is allowed to move, and the browser's gestures are left alone.
 */

export { type Saver, useHasUnsavedChanges, useUnsavedGuard };

/**
 * Guard `dirty` like `useUnsavedGuard`, and return the one way to leave
 * without being asked: after a save, or after a question the page already put.
 *
 * The guard learns of a release through a state update, and a navigation sent
 * beside it races that update to the guard. So leaving disarms this claim and
 * moves only once the guard reads it clear. Its own scope, so a draft held
 * elsewhere on the page still asks rather than holding the move forever.
 * Outside a provider nothing is held, and it moves on the next effect.
 */
export function useGuardedLeave(
  dirty: boolean,
): (route: Route, dials?: UrlParams) => void {
  const [leaving, setLeaving] = useState<Leaving | null>(null);
  const scope = useId();
  useUnsavedGuard(dirty && leaving === null, scope);
  const held = useHasUnsavedChanges(scope);
  // Reads the bar, not the address the page was drawn for. The page may still be
  // held while this waits for the move it sent.
  const hash = useLiveHash();

  // Another draft's question can be answered Keep. That puts the address back
  // with this page still mounted, so its own draft is unsaved again.
  if (leaving?.sentTo !== undefined) {
    if (!leaving.arrived && hash === leaving.sentTo) {
      setLeaving({ ...leaving, arrived: true });
    } else if (leaving.arrived && hash !== leaving.sentTo) {
      setLeaving(null);
    }
  }

  useEffect(() => {
    if (leaving && leaving.sentTo === undefined && !held) {
      navigate(leaving.route, leaving.dials);
      setLeaving({ ...leaving, sentTo: globalThis.location.hash });
    }
  }, [leaving, held]);

  return useCallback(
    (route: Route, dials?: UrlParams) => setLeaving({ route, dials }),
    [],
  );
}

type Leaving = Readonly<{
  route: Route;
  dials?: UrlParams;
  /** The address the move wrote, once it has. */
  sentTo?: string;
  /** Whether that address has been read back since. */
  arrived?: boolean;
}>;

/**
 * The window's own question, asked only while something is actually unsaved.
 *
 * Registered and unregistered with the flag rather than installed once and
 * consulted, because a listener that is merely present is enough to make some
 * browsers treat the page as unload-blocking, which costs it the back/forward
 * cache. The text is the browser's — every engine has ignored a custom string
 * for a decade — so `preventDefault` is the whole of the API worth using.
 */
export function useBeforeUnload(dirty: boolean): void {
  useEffect(() => {
    if (!dirty) {
      return;
    }
    const ask = (event: BeforeUnloadEvent) => event.preventDefault();
    globalThis.addEventListener("beforeunload", ask);
    return () => globalThis.removeEventListener("beforeunload", ask);
  }, [dirty]);
}

type AskThen = (exit: () => void) => void;

// The guard's way to ask, for controls outside it: the account menu sits beside
// the routed screen, not inside it. Refs, so a claim re-renders no shell.
type Exits = Readonly<{
  ask: RefObject<AskThen | null>;
  /** Makes `asking` the page guard's way to ask, and returns its release. */
  holdAsk: (asking: AskThen) => () => void;
  /** Whether a draft beside the page, such as the docked composer, is unkept. */
  beside: RefObject<boolean>;
  askBeside: AskThen;
}>;
const ExitContext = createContext<Exits | null>(null);
const BesideContext = createContext<UnsavedRegistry | null>(null);

/** Wraps the `UnsavedGuard` and the controls beside it that `useExitAsking` serves. */
export function UnsavedExits({ children }: Readonly<{ children: ReactNode }>) {
  const ask = useRef<AskThen | null>(null);
  const beside = useRef(false);
  const claims = useUnsavedRegistry(null);
  useLayoutEffect(() => {
    beside.current = claims.dirty;
  }, [claims.dirty]);
  // Asked here only while no page guard is mounted, such as between screens.
  const [pending, setPending] = useState<(() => void) | null>(null);
  const exits = useMemo<Exits>(
    () => ({
      ask,
      beside,
      holdAsk: (asking) => {
        ask.current = asking;
        return () => {
          if (ask.current === asking) ask.current = null;
        };
      },
      askBeside: (then) => setPending(() => then),
    }),
    [],
  );
  return (
    <ExitContext.Provider value={exits}>
      <BesideContext.Provider value={claims}>{children}</BesideContext.Provider>
      <LeaveQuestion
        open={pending !== null}
        savers={[]}
        onStay={() => setPending(null)}
        onLeave={() => {
          setPending(null);
          pending?.();
        }}
      />
    </ExitContext.Provider>
  );
}

/**
 * Claims made below it hold Sign out but no move between pages. The docked
 * composer sits here, because its message outlives the page that opened it.
 */
export function BesidePage({ children }: Readonly<{ children: ReactNode }>) {
  const claims = useContext(BesideContext);
  return claims ? (
    <UnsavedContext.Provider value={claims}>{children}</UnsavedContext.Provider>
  ) : (
    children
  );
}

/**
 * Runs an exit that does not move the address, such as Sign out, once the
 * drafts are settled: the page's and those beside it. It runs at once when
 * nothing is unsaved, and otherwise after the question a move off the page asks.
 */
export function useExitAsking(): AskThen {
  const exits = useContext(ExitContext);
  return useCallback(
    (exit: () => void) => {
      const guard = exits?.ask.current;
      if (guard) guard(exit);
      else if (exits?.beside.current) exits.askBeside(exit);
      else exit();
    },
    [exits],
  );
}

/**
 * Holds `children` on their address while a draft is unsaved, and asks before
 * leaving. Stay hands `onKeep` the depth stamp of the entry that address was on.
 * `children` learns whether the question is open, so the frame can tell a held
 * page from one still loading.
 */
export function UnsavedGuard<Address extends string>({
  address,
  onKeep,
  samePlace = Object.is,
  children,
}: Readonly<{
  address: Address;
  onKeep: (address: Address, depth: number | undefined) => void;
  samePlace?: (one: Address, other: Address) => boolean;
  children: (address: Address, asking: boolean) => ReactNode;
}>) {
  const registry = useUnsavedRegistry(null);
  // The address whose content is on screen. It follows `address` freely until a
  // draft is at stake, and then stops until the question is answered.
  const [shown, setShown] = useState(() => ({ address, depth: entryDepth() }));

  const dirty = registry.dirty;
  useBeforeUnload(dirty);

  // Not in an effect: there catching up is an urgent update. A page whose code
  // is still loading would then drop to the loading body instead of waiting.
  if (
    address !== shown.address &&
    (!dirty || samePlace(address, shown.address))
  ) {
    setShown({ address, depth: entryDepth() });
  }

  const asking = address !== shown.address && dirty;

  const exits = useContext(ExitContext);
  const [exit, setExit] = useState<{ run: () => void } | null>(null);
  useLayoutEffect(() => {
    if (!exits) return;
    const ask: AskThen = (then) => {
      if (dirty || exits.beside.current) setExit({ run: then });
      else then();
    };
    return exits.holdAsk(ask);
  }, [exits, dirty]);

  return (
    <UnsavedContext.Provider value={registry}>
      {children(shown.address, asking)}
      <LeaveQuestion
        open={asking || exit !== null}
        savers={registry.savers}
        exitsBeside={exit !== null}
        onStay={
          exit ? () => setExit(null) : () => onKeep(shown.address, shown.depth)
        }
        onLeave={
          exit
            ? () => {
                setExit(null);
                exit.run();
              }
            : () => setShown({ address, depth: entryDepth() })
        }
      />
    </UnsavedContext.Provider>
  );
}

/**
 * The question asked on the way out of a draft. Closing it is the safe answer,
 * so Escape and the backdrop both keep the edit. A dialog whose dismissal
 * destroys work punishes the reader for not reading it. With `savers` it
 * offers Save, and leaves only once every one of them has written.
 */
function LeaveQuestion({
  open,
  savers,
  exitsBeside = false,
  onStay,
  onLeave,
}: Readonly<{
  open: boolean;
  savers: readonly Saver[];
  /** Sign out and other exits that also end the drafts beside the page. Save
   *  writes only the page, so it is offered only while those are kept, and one
   *  that arrives as Save writes holds the exit. */
  exitsBeside?: boolean;
  onStay: () => void;
  onLeave: () => void;
}>) {
  const t = useT();
  const [saving, setSaving] = useState(false);
  const [refused, setRefused] = useState(false);
  const saveButton = useRef<HTMLButtonElement>(null);
  const exits = useContext(ExitContext);
  const besideHeld = useContext(BesideContext)?.dirty ?? false;
  // Each close of the question ends a round. A Save still writing after the
  // reader stayed then cannot carry out the exit it was pressed for.
  const round = useRef(0);
  useEffect(() => {
    if (!open) round.current += 1;
  }, [open]);
  if (savers.length === 0 || (exitsBeside && besideHeld)) {
    return (
      <ConfirmModal
        open={open}
        title={t("unsaved.title")}
        confirmLabel={t("unsaved.discard")}
        cancelLabel={t("unsaved.keepEditing")}
        confirmVariant="danger"
        onClose={onStay}
        onConfirm={onLeave}
      >
        <p>{t("unsaved.body")}</p>
      </ConfirmModal>
    );
  }
  // A refusal belongs to this asking; the next one starts clean.
  const answer = (then: () => void) => () => {
    setRefused(false);
    then();
  };
  const save = async () => {
    const pressed = round.current;
    setSaving(true);
    setRefused(false);
    const saved = await Promise.all(savers.map((saver) => saver()));
    setSaving(false);
    if (round.current !== pressed) return;
    if (!saved.every(Boolean)) setRefused(true);
    else if (!(exitsBeside && exits?.beside.current)) onLeave();
  };
  return (
    <ConfirmModal
      open={open}
      title={t("unsaved.saveTitle")}
      confirmLabel={t("saveBar.save")}
      cancelLabel={t("unsaved.stay")}
      pending={saving}
      error={refused ? t("unsaved.saveRefused") : null}
      // Discard comes first in the row, and Enter on it would lose the work
      // this question exists to keep.
      confirmRef={saveButton}
      initialFocusTo={() => saveButton.current}
      actionsLead={
        <Button variant="ghost" disabled={saving} onClick={answer(onLeave)}>
          {t("saveBar.discard")}
        </Button>
      }
      onClose={answer(onStay)}
      onConfirm={() => {
        void save();
      }}
    >
      <p>{t("unsaved.saveBody")}</p>
    </ConfirmModal>
  );
}
