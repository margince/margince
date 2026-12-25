// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  QueryClientContext,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { type ReactNode, useContext, useEffect, useRef, useState } from "react";
import type { components } from "../api/schema";
import { useLocale, useT } from "../i18n";
import {
  boundRenderingCache,
  renderingOptions,
} from "../lib/reader-rendering-query";
import { useMe } from "../lib/session";
import { ProvenanceTag } from "./provenance";
import {
  readerRenderingRefusal,
  type TranslatePress,
  TranslateToggle,
} from "./readerrendering";
import { VoiceWords } from "./voiceend";

type Display = components["schemas"]["SystemDisplay"];

export function GeneratedText({
  activityId,
  display,
  part = "subject",
  inline = false,
  children,
  renderText,
}: Readonly<{
  activityId: string;
  display?: Display;
  part?: "subject" | "body";
  inline?: boolean;
  children: ReactNode;
  renderText?: (text: string) => ReactNode;
}>) {
  const client = useContext(QueryClientContext);
  if (
    !client ||
    !display?.source_version ||
    !display.generated_parts?.includes(part)
  )
    return <VoiceWords>{children}</VoiceWords>;
  return (
    <GeneratedPart
      key={`${activityId}:${display.source_version}:${part}`}
      activityId={activityId}
      version={display.source_version}
      part={part}
      inline={inline}
      renderText={renderText}
    >
      {children}
    </GeneratedPart>
  );
}

function GeneratedPart({
  activityId,
  version,
  part,
  inline,
  children,
  renderText,
}: Readonly<{
  activityId: string;
  version: number;
  part: "subject" | "body";
  inline: boolean;
  children: ReactNode;
  renderText?: (text: string) => ReactNode;
}>) {
  const { locale } = useLocale();
  const client = useQueryClient();
  const session = useMe();
  const t = useT();
  const element = useRef<HTMLElement | null>(null);
  const [visible, setVisible] = useState(false);
  useEffect(() => {
    if (!element.current || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver((entries) => {
      setVisible(entries.some((entry) => entry.isIntersecting));
    });
    observer.observe(element.current);
    return () => observer.disconnect();
  }, []);
  const options = renderingOptions(client, activityId, version, locale, part);
  const result = useQuery({ ...options, enabled: options.enabled && visible });
  const [original, setOriginal] = useState(false);
  useEffect(() => {
    if (result.data) boundRenderingCache(client);
  }, [client, result.data]);
  const rendering = result.data?.rendering;
  const translated = rendering?.[part];
  const showing =
    session.data?.reader_rendering_available === true &&
    !original &&
    !result.isFetching &&
    !result.isError &&
    rendering?.target_language === locale &&
    rendering.source_version === version &&
    translated;
  const Block = renderText && !inline ? "div" : "span";
  // A title has no room for a press; its rendering carries the AI tag instead.
  const press = inline
    ? null
    : generatedPress(result, original, () => setOriginal(!original));
  return (
    <Block
      ref={(node) => {
        element.current = node;
      }}
      className={press && Block === "div" ? "readerrendering__flow" : undefined}
      title={inline && typeof children === "string" ? children : undefined}
    >
      {showing ? (
        generatedContent(translated, renderText)
      ) : (
        <VoiceWords>{children}</VoiceWords>
      )}
      {inline && showing && !rendering?.unchanged && (
        <>
          {" "}
          <ProvenanceTag provenance={{ kind: "agent" }} />
        </>
      )}
      {inline && result.isFetching && (
        <span className="t-caption"> {t("readerRendering.pending")}</span>
      )}
      {press && <TranslateToggle {...press} />}
      {!inline && <PressCaption error={result.isError ? result.error : null} />}
    </Block>
  );
}

type RenderingQuery = Readonly<{
  isFetching: boolean;
  isError: boolean;
  data?: Readonly<{ rendering?: Readonly<{ unchanged?: boolean }> }>;
  refetch: () => unknown;
}>;

function generatedPress(
  result: RenderingQuery,
  original: boolean,
  toggle: () => void,
): TranslatePress | null {
  if (result.isFetching) return { state: "pending", onPress: () => undefined };
  if (result.isError)
    return { state: "offered", onPress: () => result.refetch() };
  if (!result.data || result.data.rendering?.unchanged) return null;
  return { state: original ? "offered" : "shown", onPress: toggle };
}

/** Why a press gave no rendering, as one quiet line under the text. */
function PressCaption({ error }: Readonly<{ error: unknown }>) {
  const t = useT();
  const session = useMe();
  const noModel =
    session.data !== undefined &&
    session.data.reader_rendering_available !== true;
  const refusal = error ? readerRenderingRefusal(error) : null;
  const sentence = noModel ? "readerRendering.noModel" : refusal;
  return sentence ? (
    <span className="t-caption readerrendering__caption">{t(sentence)}</span>
  ) : null;
}

function generatedContent(
  text: string,
  renderText?: (text: string) => ReactNode,
): ReactNode {
  return renderText ? renderText(text) : <VoiceWords>{text}</VoiceWords>;
}
