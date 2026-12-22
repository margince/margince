// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useEffect, useId, useRef, useState } from "react";
import { Button, Modal } from "../../design-system/atoms";
import { Heading } from "../../design-system/heading";
import { usePrefersReducedMotion } from "../../design-system/motion";
import { calendarDay } from "../../format/calendarday";
import { formatDayLong, formatNumber } from "../../format/format";
import { useNow } from "../../format/now";
import { useLocale, usePlural, useT } from "../../i18n";
import { useHoldsOperatorSeat } from "../../lib/capability";
import { useCompanyZone } from "../../lib/companyzone";
import type { HomeDeals } from "../../lib/homedeals";
import { useMe } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { dailyFront } from "./daily.model";
import { type PressEdition, pressEdition } from "./daily.press.edition";
import { feedMs, paperFeed } from "./daily.press.feed";
import { pdfOf } from "./daily.press.pdf";
import { pressLook } from "./daily.press.pen";
import { usePressReads } from "./daily.press.reads";
import { drawEdition } from "./daily.press.sheet";
import { joined, type PressWords } from "./daily.press.words";
import { buildQueue } from "./home.queue";

type Press =
  | Readonly<{ phase: "printing" }>
  | Readonly<{ phase: "printed"; url: string; pages: number }>
  | Readonly<{ phase: "failed" }>;

/** The faces the sheet is set in, loaded before the first letter is drawn. */
async function facesReady(serif: string, sans: string) {
  await Promise.all([
    document.fonts.load(`400 30px ${serif}`),
    document.fonts.load(`400 10px ${sans}`),
    document.fonts.load(`600 10px ${sans}`),
  ]);
}

/** Runs the feed from its start to its end, or straight to its end when asked. */
function runFeed(
  draw: (ms: number) => void,
  length: number,
  jump: () => boolean,
  live: () => boolean,
  onFrame: (frame: number) => void,
): Promise<void> {
  const started = performance.now();
  return new Promise((done) => {
    const tick = (now: number) => {
      if (!live()) return done();
      const ms = jump() ? length : Math.min(length, now - started);
      draw(ms);
      if (ms >= length) return done();
      onFrame(requestAnimationFrame(tick));
    };
    tick(started);
  });
}

/**
 * Prints the edition: draws its pages, makes the PDF, and runs every page out
 * of the press on `canvas`. It waits while there is no edition yet. `skip`
 * jumps the animation to its end. A new edition prints afresh; the PDF's
 * address is released when the next print or the dialog's close replaces it.
 */
function usePress(
  canvas: RefObject<HTMLCanvasElement | null>,
  edition: PressEdition | undefined,
  skip: RefObject<boolean>,
  calm: boolean,
): Press {
  const [press, setPress] = useState<Press>({ phase: "printing" });
  useEffect(() => {
    if (!edition) return;
    let live = true;
    let frame = 0;
    let url = "";
    const stage = canvas.current;
    const print = async () => {
      const { inks, faces } = pressLook(document.documentElement);
      await facesReady(faces.serif, faces.sans);
      const sheets = drawEdition(edition, inks, faces);
      const pdf = pdfOf(sheets, `${edition.name} · ${edition.date}`);
      if (stage)
        await runFeed(
          paperFeed(stage, inks, sheets),
          feedMs(sheets.length),
          () => calm || skip.current,
          () => live,
          (next) => {
            frame = next;
          },
        );
      const blob = await pdf;
      if (!live) return;
      url = URL.createObjectURL(blob);
      setPress({ phase: "printed", url, pages: sheets.length });
    };
    print().catch(() => {
      if (live) setPress({ phase: "failed" });
    });
    return () => {
      live = false;
      cancelAnimationFrame(frame);
      if (url) URL.revokeObjectURL(url);
    };
  }, [canvas, edition, skip, calm]);
  return press;
}

type Job = Readonly<{ day: string; edition: PressEdition }>;

/**
 * The dialog that prints the day. The reads Home makes beside its main answer
 * may still be out when it opens, so the edition is set once they have
 * answered, and stays as it was set until the reader prints again.
 */
export function DailyPress({
  data,
  firstName,
  stale,
  onClose,
}: Readonly<{
  data: HomeDeals;
  firstName: string | null;
  /** The last refresh failed, so the edition prints what it still holds as such. */
  stale: boolean;
  onClose: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyZone = useCompanyZone();
  const operator = useHoldsOperatorSeat();
  const viewer = useMe(false).data?.user;
  const now = useNow(60_000);
  const today = calendarDay(new Date(now), zone);
  const { settled, reads } = usePressReads(today, zone);
  const titleId = useId();
  const words: PressWords = {
    t,
    plural,
    locale,
    zone,
    companyZone,
    viewer,
    operator,
    now,
    date: formatDayLong(new Date(now).toISOString(), locale, zone),
    edition: firstName
      ? t("daily.edition", { name: firstName })
      : t("daily.editionYours"),
  };
  const print = (): Job => {
    const queue = buildQueue(data, now, locale, zone);
    const front = dailyFront(data, queue, stale);
    const state = { work: queue.length, stale };
    return {
      day: today,
      edition: pressEdition(data, front, reads, state, words),
    };
  };
  const [job, setJob] = useState<Job>();
  const [run, setRun] = useState(0);
  // Set while rendering, so the first edition prints in the same pass its reads settle.
  if (!job && settled) setJob(print());
  return (
    <Modal open onClose={onClose} labelledBy={titleId} intent="form">
      <PressRun
        key={run}
        titleId={titleId}
        edition={job?.edition}
        dateline={joined(words.edition, words.date)}
        file={`Margince-Daily-${job?.day ?? today}.pdf`}
        onAgain={() => {
          setJob(print());
          setRun(run + 1);
        }}
      />
    </Modal>
  );
}

/** One print of the edition: the press scene, what it is doing, and the file once it is out. */
function PressRun({
  titleId,
  edition,
  dateline,
  file,
  onAgain,
}: Readonly<{
  titleId: string;
  /** Undefined until the day's reads have answered. */
  edition: PressEdition | undefined;
  dateline: string;
  file: string;
  onAgain: () => void;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const calm = usePrefersReducedMotion();
  const canvas = useRef<HTMLCanvasElement>(null);
  const skip = useRef(false);
  const press = usePress(canvas, edition, skip, calm);
  const download = (url: string) => {
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = file;
    anchor.click();
  };
  const meta = {
    printing: dateline,
    printed:
      press.phase === "printed"
        ? joined(
            edition?.edition,
            plural("daily.press.pages", press.pages, {
              count: formatNumber(press.pages, locale),
            }),
          )
        : "",
    failed: t("daily.press.failedNote"),
  }[press.phase];
  const title = {
    printing: t("daily.press.printing"),
    printed: t("daily.press.done"),
    failed: t("daily.press.failed"),
  }[press.phase];
  return (
    <div className="daily-press" data-phase={press.phase}>
      <canvas className="daily-press-scene" ref={canvas} />
      <div className="daily-press-foot">
        <div className="daily-press-words">
          <Heading size="medium" as="h2" id={titleId} className="t-editorial">
            {title}
          </Heading>
          <p className="daily-press-meta" aria-live="polite">
            {meta}
          </p>
        </div>
        <div className="daily-press-tools">
          {press.phase === "printing" && !calm && (
            <button
              type="button"
              className="link-button"
              onClick={() => {
                skip.current = true;
              }}
            >
              {t("daily.press.skip")}
            </button>
          )}
          {press.phase !== "printing" && (
            <button type="button" className="link-button" onClick={onAgain}>
              {t("daily.press.again")}
            </button>
          )}
          {press.phase === "printed" && (
            <Button variant="primary" onClick={() => download(press.url)}>
              {t("daily.press.download")}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
