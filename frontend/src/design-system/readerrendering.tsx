// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClientContext } from "@tanstack/react-query";
import { Sparkles } from "lucide-react";
import {
  type FocusEvent,
  type ReactNode,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { type Locale, useLocale, useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { useCachedHealthScope } from "../lib/healthscope";
import { problemCodeOf, unwrap } from "../lib/problem";
import { ErrorLine } from "./errorline";
import { useTooltip } from "./tooltip";
import "./readerrendering.css";

export type ActivityReaderRendering =
  components["schemas"]["ActivityReaderRendering"];
export type MessageLanguage = "de" | "en" | "vi";

type Press =
  | { state: "idle" }
  | { state: "pending"; scope?: string }
  | {
      state: "answered";
      rendering: ActivityReaderRendering;
      scope?: string;
      version?: number;
    }
  | { state: "failed"; error: unknown; scope?: string };

/**
 * The press and where it stands. `press` takes what it asks for as arguments,
 * so a click can never send the language of a render before it.
 */
export function useReaderRendering() {
  const client = useContext(QueryClientContext);
  const scope = useCachedHealthScope();
  const [press, setPress] = useState<Press>({ state: "idle" });
  const generation = useRef(0);
  const pending = useRef<
    { controller: AbortController; scope?: string } | undefined
  >(undefined);
  useEffect(() => {
    if (pending.current && pending.current.scope !== scope) {
      generation.current++;
      pending.current.controller.abort();
      pending.current = undefined;
    }
  }, [scope]);
  useEffect(
    () => () => {
      generation.current++;
      pending.current?.controller.abort();
    },
    [],
  );
  const ask = async (activityId: string, locale: Locale, version?: number) => {
    const request = ++generation.current;
    pending.current?.controller.abort();
    const controller = new AbortController();
    pending.current = { controller, scope };
    setPress({ state: "pending", scope });
    try {
      const rendering = unwrap(
        await api.POST("/activities/{id}/reader-rendering", {
          params: { path: { id: activityId } },
          signal: controller.signal,
          body: {
            locale,
            ...(version === undefined ||
            client?.getQueryData<components["schemas"]["MeResponse"]>(["me"])
              ?.reader_rendering_available === undefined
              ? {}
              : { expected_source_version: version }),
          },
        }),
      );
      if (request === generation.current)
        setPress({ state: "answered", rendering, scope, version });
    } catch (error) {
      if (request === generation.current)
        setPress({ state: "failed", error, scope });
    }
  };
  return {
    press:
      press.state !== "idle" && press.scope !== scope
        ? ({ state: "idle" } satisfies Press)
        : press,
    ask,
  };
}

/**
 * Whether a message offers the press: one in another language than the
 * reader's, or one whose language is not known. A message known to be in the
 * reader's language has nothing to show.
 */
export function offersReaderRendering(
  language: MessageLanguage | null | undefined,
  locale: Locale,
): boolean {
  return language !== locale;
}

/** The refusals a reader gets its own sentence for; the rest are generic. */
const REFUSAL_COPY: Readonly<Record<string, MessageKey>> = {
  ai_not_configured: "readerRendering.noModel",
  too_long: "readerRendering.tooLong",
};

/** The sentence for a refused press, or null for the generic failure line. */
export function readerRenderingRefusal(error: unknown): MessageKey | null {
  const code = problemCodeOf(error);
  return (code && REFUSAL_COPY[code]) || null;
}

/** Where a text's Translate press stands, for the surface that places it. */
export type TranslatePress = Readonly<{
  state: "offered" | "pending" | "shown";
  onPress: () => void;
}>;

/**
 * What the surface draws: the rendering's words while they are shown, else the
 * original, and the press it places after the last word it draws.
 */
export type ReaderView = Readonly<{
  body?: string;
  subject?: string;
  press: TranslatePress | null;
}>;

const ORIGINAL_ONLY: ReaderView = { press: null };

/** The answer to draw, when it is for this text, its version and this reader. */
function renderingFor(
  press: Press,
  activityId: string,
  locale: Locale,
  sourceVersion: number | undefined,
): ActivityReaderRendering | undefined {
  if (press.state !== "answered") return undefined;
  const answer = press.rendering;
  const sameVersion =
    sourceVersion === undefined ||
    (press.version === sourceVersion &&
      (answer.source_version === undefined ||
        answer.source_version === sourceVersion));
  return answer.activity_id === activityId &&
    sameVersion &&
    !answer.unchanged &&
    answer.target_language === locale
    ? answer
    : undefined;
}

/**
 * The press and its result for one message. The surface draws the words, the
 * original or the rendering, so both read in the surface's own type.
 */
export function ReaderRendering({
  activityId,
  language,
  sourceVersion,
  children,
}: Readonly<{
  activityId: string;
  language: MessageLanguage | null | undefined;
  sourceVersion?: number;
  children: (view: ReaderView) => ReactNode;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const { press, ask } = useReaderRendering();
  const [shown, setShown] = useState(false);
  if (!offersReaderRendering(language, locale)) {
    return <>{children(ORIGINAL_ONLY)}</>;
  }
  const answer = press.state === "answered" ? press.rendering : undefined;
  const showing = shown
    ? renderingFor(press, activityId, locale, sourceVersion)
    : undefined;
  const view: ReaderView = showing
    ? {
        body: showing.body ?? undefined,
        subject: showing.subject ?? undefined,
        press: { state: "shown", onPress: () => setShown(false) },
      }
    : {
        // Text already in the reader's language has nothing more to offer.
        press: answer?.unchanged
          ? null
          : {
              state: press.state === "pending" ? "pending" : "offered",
              onPress: () => {
                setShown(true);
                void ask(activityId, locale, sourceVersion);
              },
            },
      };
  return (
    <div className="readerrendering">
      {/* The mark and its tip reach a pointer; this tells a screen reader, when
          the rendering arrives and wherever it reads the text from. Mounted at
          the press, so it is in place before the words it announces. */}
      {press.state !== "idle" && (
        <span className="sr-only" role="status">
          {showing ? t("readerRendering.disclaimer") : null}
        </span>
      )}
      {children(view)}
      {!showing && answer?.unchanged && (
        <p className="readerrendering__note t-caption">
          {t("readerRendering.alreadyYours")}
        </p>
      )}
      <RenderingFailure error={press.state === "failed" ? press.error : null} />
    </div>
  );
}

/**
 * Translate, then See original, set after a text's last word like one more word
 * of it. A no-break space ties it to that word, so it never starts a line alone.
 * `placement="line"` drops the tie for a press that joins a line of controls.
 */
export function TranslateToggle({
  state,
  onPress,
  placement = "inline",
  className,
}: TranslatePress &
  Readonly<{ placement?: "inline" | "line"; className?: string }>) {
  const t = useT();
  const disclaimer = useTooltip<HTMLButtonElement>(
    t("readerRendering.disclaimer"),
  );
  const shown = state === "shown";
  const pending = state === "pending";
  return (
    <span className="readerrendering__toggle">
      {placement === "inline" && "\u00a0"}
      {shown && (
        <Sparkles className="readerrendering__mark" aria-hidden="true" />
      )}
      <button
        type="button"
        className={className}
        ref={shown ? disclaimer.ref : undefined}
        {...(shown ? disclaimer.trigger : {})}
        aria-disabled={pending || undefined}
        onClick={pending ? undefined : onPress}
      >
        {t(
          shown
            ? "readerRendering.showOriginal"
            : pending
              ? "readerRendering.pending"
              : "readerRendering.show",
        )}
      </button>
      {shown && disclaimer.tip}
    </span>
  );
}

const PRESS = ".readerrendering__toggle > button";

/**
 * Keeps keyboard focus on a text's press when its surface redraws the press
 * somewhere else. An answer that ends in another paragraph does that, and so
 * does a fold that moves it to another line. Spread on the surface's outer
 * element.
 */
export function usePressFocus() {
  const root = useRef<HTMLElement | null>(null);
  const held = useRef(false);
  useLayoutEffect(() => {
    const box = root.current;
    if (!held.current || !box) {
      return;
    }
    const active = document.activeElement;
    const lost =
      !active ||
      active === document.body ||
      (box.contains(active) && active.closest("[inert]") !== null);
    if (lost) {
      [...box.querySelectorAll<HTMLElement>(PRESS)]
        .find((press) => !press.closest("[inert]"))
        ?.focus();
    }
  });
  const ref = useCallback((element: HTMLElement | null) => {
    root.current = element;
  }, []);
  return {
    ref,
    onFocus: (event: FocusEvent<HTMLElement>) => {
      held.current =
        event.target instanceof Element && event.target.matches(PRESS);
    },
    onBlur: (event: FocusEvent<HTMLElement>) => {
      // A press the redraw took away or made inert still holds the place.
      const left = event.target;
      if (
        left instanceof Element &&
        left.isConnected &&
        !left.closest("[inert]")
      ) {
        held.current = false;
      }
    },
  };
}

function RenderingFailure({ error }: Readonly<{ error: unknown }>) {
  const t = useT();
  if (!error) {
    return null;
  }
  const refusal = readerRenderingRefusal(error);
  return refusal ? (
    <ErrorLine>{t(refusal)}</ErrorLine>
  ) : (
    <ErrorLine error={error} />
  );
}
