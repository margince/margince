// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type RefObject, useLayoutEffect, useRef } from "react";
import { useT } from "../i18n";
import { PendingBody } from "./atoms";
import { motionAllowed, useBonesShown, useRecordKey } from "./focuscard.motion";
import { Panel } from "./panel";
import { StatStrip } from "./statstrip";
import "./focuscard.css";
import "./standingtimeline.css";
import "./focuscard.skeleton.css";

// Which line a bone stands in for: it takes that line's type token, so it is
// one line box tall wherever it sits.
type BoneType = "body" | "small" | "step" | "figure" | "control" | "toggle";

function Bone({
  type,
  width,
  narrow,
}: Readonly<{
  type: BoneType;
  width: string;
  // Drawn only on a narrow card, where the real line wraps to a second one.
  narrow?: boolean;
}>) {
  return (
    <span
      className="focus-bone"
      data-type={type}
      data-narrow={narrow ? "" : undefined}
      style={{ inlineSize: width }}
    />
  );
}

/**
 * The skeleton's one sheen: a gradient that crosses `root`, masked to its
 * bones. The mask is drawn from where the bones stand and redrawn when the
 * root resizes, so the sheen moves by transform alone.
 */
export function useBonesSheen(
  root: RefObject<HTMLElement | null>,
  sheenRef: RefObject<HTMLElement | null>,
  active = true,
): void {
  useLayoutEffect(() => {
    const host = root.current;
    const layer = sheenRef.current;
    if (
      !active ||
      !host ||
      !layer ||
      !motionAllowed() ||
      typeof ResizeObserver === "undefined"
    ) {
      return;
    }
    const draw = () => {
      const box = host.getBoundingClientRect();
      const bones = [...host.querySelectorAll<HTMLElement>(".focus-bone")];
      const rects = bones.map((bone) => {
        const at = bone.getBoundingClientRect();
        const corner = Number.parseFloat(
          getComputedStyle(bone).borderTopLeftRadius,
        );
        const round = Math.min(corner || 0, at.height / 2);
        const x = at.left - box.left;
        const y = at.top - box.top;
        return `<rect x="${x}" y="${y}" width="${at.width}" height="${at.height}" rx="${round}"/>`;
      });
      const size = `width="${box.width}" height="${box.height}"`;
      const svg = `<svg xmlns="http://www.w3.org/2000/svg" ${size}>${rects.join("")}</svg>`;
      layer.style.maskImage = `url("data:image/svg+xml,${encodeURIComponent(svg)}")`;
    };
    draw();
    const observer = new ResizeObserver(draw);
    observer.observe(host);
    return () => observer.disconnect();
  }, [root, sheenRef, active]);
}

/** The timeline's key and zoom while its rows are read, in their own places. */
export function TimelineHeadBones() {
  return (
    <>
      <span className="standing-timeline-key">
        <Bone type="small" width="5rem" />
        <Bone type="small" width="6.5rem" />
      </span>
      <span className="standing-timeline-range">
        <Bone type="body" width="13.5rem" />
      </span>
    </>
  );
}

// Where the stage's chips and foot words stand, as shares of its width.
const STAGE_DOTS = ["34%", "58%", "71%"];
const STAGE_FOOT = ["1%", "29%", "57%", "82%"];

/** The axis, its month names and Today while the rows are read. */
export function TimelineStageBones() {
  return (
    <span className="focus-bones-stage" aria-hidden="true">
      <span className="focus-bone" data-type="axis" />
      {STAGE_DOTS.map((left) => (
        <span
          key={left}
          className="focus-bone"
          data-type="dot"
          style={{ insetInlineStart: left }}
        />
      ))}
      {STAGE_FOOT.map((left) => (
        <span
          key={left}
          className="focus-bone"
          data-type="foot"
          style={{ insetInlineStart: left }}
        />
      ))}
    </span>
  );
}

// The four signal tiles, keyed for React.
const SIGNAL_BONES = ["first", "second", "third", "fourth"];

// The card's blocks with a bone in every line, laid out by the card's own
// rules, so each bone sits where its words will land.
function FocusCardBones() {
  return (
    <>
      <div className="focus-card-head">
        <span className="focus-card-line">
          <Bone type="body" width="45%" />
          <Bone type="body" width="70%" narrow />
        </span>
        <Bone type="toggle" width="5.5rem" />
      </div>
      <div className="focus-card-step">
        <div className="focus-card-move-body">
          <div className="focus-card-move-text">
            <p className="focus-card-move">
              <span className="focus-bones-lines">
                <Bone type="step" width="92%" />
                <Bone type="step" width="58%" />
              </span>
            </p>
            <span className="focus-card-sub">
              <Bone type="body" width="64%" />
            </span>
          </div>
          <div className="focus-card-verbs">
            <Bone type="control" width="8rem" />
            <Bone type="control" width="6rem" />
          </div>
        </div>
      </div>
      <div className="focus-card-evidence" data-quoted="">
        <p className="focus-card-evidence-head">
          <Bone type="small" width="38%" />
        </p>
        <span className="focus-card-quote">
          <Bone type="body" width="82%" />
        </span>
      </div>
      <StatStrip density="plate">
        {SIGNAL_BONES.map((key) => (
          <div key={key} className="focus-card-signal">
            <span className="stat-card">
              <span className="stat-card-label">
                <Bone type="body" width="55%" />
              </span>
              <span className="stat-card-value">
                <Bone type="figure" width="48%" />
              </span>
              <span className="stat-card-detail">
                <Bone type="small" width="72%" />
              </span>
            </span>
          </div>
        ))}
      </StatStrip>
      <div className="focus-card-timeline">
        <div className="standing-timeline">
          <div className="standing-timeline-head">
            <TimelineHeadBones />
          </div>
          <div className="standing-timeline-frame">
            <div className="standing-timeline-stage">
              <TimelineStageBones />
            </div>
          </div>
        </div>
      </div>
    </>
  );
}

/**
 * The Focus card while its record is read: the card's own pane and blocks,
 * a bone in every line, under one slow sheen. It has no light, since the state
 * is not known yet. Its bones wait a moment before they show, so a fast read
 * never flashes them.
 */
/** `prose` holds the place of readings set as a paragraph: lines, not a card. */
export function FocusCardSkeleton({
  prose = false,
}: Readonly<{ prose?: boolean }>) {
  const t = useT();
  const root = useRef<HTMLDivElement>(null);
  const sheen = useRef<HTMLSpanElement>(null);
  useBonesShown(useRecordKey());
  useBonesSheen(root, sheen);
  if (prose) return <PendingBody label={t("common.loading")} lines={2} />;
  return (
    <div
      ref={root}
      className="focus-card focus-card-skeleton"
      data-light="neutral"
    >
      <PendingBody label={t("common.loading")} lines={0} />
      <Panel className="focus-card-pane">
        <FocusCardBones />
      </Panel>
      <span ref={sheen} className="focus-bones-sheen" aria-hidden="true" />
    </div>
  );
}

/** The skeleton's bones over the card as it arrives, fading out under it. */
export function FocusCardGhost() {
  return (
    <div className="focus-card-pane focus-card-ghost" aria-hidden="true">
      <FocusCardBones />
    </div>
  );
}
