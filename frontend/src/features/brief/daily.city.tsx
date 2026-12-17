// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";

const ink = { fill: "var(--artInk)" };
const deep = { fill: "var(--artDeep)" };
const paper = { fill: "var(--artPaper)" };
const line = (stroke: string, width = 1) => ({
  fill: "none",
  stroke: `var(--art${stroke})`,
  strokeWidth: width,
});

/**
 * The clear day's engraving: a town under the morning sun, and the paper on
 * the table beside a cup. It is a picture and says nothing a reader needs.
 */
export function DailyCity() {
  const id = useId().replace(/:/g, "");
  const named = (name: string) => `daily-city-${name}-${id}`;
  const hatch = named("hatch");
  const wash = named("wash");
  const dots = named("dots");
  const house = named("house");
  const tree = named("tree");
  const bird = named("bird");
  const url = (name: string) => ({ fill: `url(#${name})` });
  return (
    <svg className="daily-city" viewBox="0 0 540 274" aria-hidden="true">
      <defs>
        <pattern
          id={hatch}
          width="4"
          height="4"
          patternUnits="userSpaceOnUse"
          patternTransform="rotate(26)"
        >
          <path d="M0 0V4" style={line("Ink", 1.6)} />
        </pattern>
        <pattern id={wash} width="5" height="5" patternUnits="userSpaceOnUse">
          <path d="M0 0H5" style={line("Deep")} />
        </pattern>
        <pattern
          id={dots}
          width="4.2"
          height="4.2"
          patternUnits="userSpaceOnUse"
        >
          <circle r=".95" cx="2" cy="2" style={{ fill: "var(--artLight)" }} />
        </pattern>
        <g id={house}>
          <path style={paper} d="M0 0H40V63H0Z" />
          <path
            style={deep}
            d="M-2 0 7-14H32L42 0ZM6 8h4v8H6zm11 0h4v8h-4zm11 0h4v8h-4zM6 26h4v8H6zm11 0h4v8h-4zm11 0h4v8h-4z"
          />
          <path d="M0 21H40M9-10H32M6-6H35" style={line("Mint")} />
          <path style={url(hatch)} d="M34 1h6V60h-6Z" />
        </g>
        <g id={tree}>
          <path d="M0 0Q-1-13 0-40" style={line("Ink", 2)} />
          <path d="M0-3Q-15-10-2-51Q0-59 2-51Q15-10 0-3" style={ink} />
          <path d="M-2-11Q-6-21-1-42" style={line("Mint")} />
        </g>
        <path id={bird} d="M-11-5Q-3-5 0 1Q3-6 12-7" style={line("Ink", 2)} />
      </defs>
      <g className="daily-city-sun">
        <circle cx="306" cy="133" r="87" style={{ fill: "var(--artSun)" }} />
        <circle cx="306" cy="133" r="87" style={url(dots)} />
      </g>
      <path
        style={{ ...line("Gold", 1.2), opacity: 0.8 }}
        d="M306 37V18m-21 22-4-16m-21 25-9-16m-9 30-16-15m1 32-17-10m10 31-27-8m133-54 4-18m15 24 8-18m6 27 10-15m9 30 14-13m-2 32 16-8"
      />
      <path
        style={{ ...line("Mint"), fill: "var(--artPaper)" }}
        d="M96 115h156m-134 0q6-9 19-8 10-20 31-7 11-5 23 4 23-2 31 11M177 121h103M345 98h139m-126 0q10-11 22-7 18-21 36-6 15-2 25 13m-21 6h76M127 135h41m-76-6h64m298-13h24"
      />
      <g className="daily-city-flock">
        <use href={`#${bird}`} transform="translate(181 61) scale(.86)" />
        <use href={`#${bird}`} transform="translate(159 78) scale(.55)" />
        <use href={`#${bird}`} transform="translate(211 83) scale(.62)" />
        <use href={`#${bird}`} transform="translate(462 56) scale(.82)" />
      </g>
      <path
        style={{ fill: "var(--artMint)" }}
        d="M45 194Q152 123 257 153Q342 177 398 146Q473 117 539 158V237H45Z"
      />
      <path
        style={url(wash)}
        d="M36 203Q157 116 286 178Q416 129 535 151V231H36Z"
      />
      <path
        style={{ ...line("Mint"), fill: "var(--artMintPale)" }}
        d="M136 196V169h16v-18h7v18h15v-6h15v-11l9-12 9 12v24h12v-8h13v15h10v-23h11v-11h9v21h18v-14h13v10h12v-19h9v11h10v-25h10v36h25v-25h45v18h8v-30l6-5 6 5v21h19v-11h23v63H136Z"
      />
      <g transform="translate(347 0)" style={line("Ink", 1.4)}>
        <path
          d="M26 69V8m0 4q9-4 22 4l-22 5"
          style={{ fill: "var(--artGold)" }}
        />
        <path style={ink} d="m3 87 13-29 10-34 10 34 12 29Z" />
        <path
          style={{ fill: "var(--artMint)" }}
          d="M26 27 23 63 12 86H6L17 57Z"
        />
        <path style={paper} d="M5 87h42v119H5Z" />
        <path style={url(hatch)} d="M34 88h13v113H34Z" />
        <path
          style={ink}
          d="M1 86h50v5H1zm1 41h47v4H2zM13 164v-22q4-11 8 0v22zm13 0v-22q4-11 8 0v22z"
        />
        <circle
          cx="24"
          cy="109"
          r="13"
          style={{ ...paper, strokeWidth: 2.6 }}
        />
        <path d="M24 100v9l7 3" style={line("Ink", 2)} />
      </g>
      {[
        [220, 178, 0.9],
        [256, 172, 1.1],
        [300, 186, 1.04],
        [340, 196, 1.42],
        [397, 177, 1.3],
        [450, 192, 0.9],
      ].map(([x, y, scale]) => (
        <use
          key={`${x}`}
          href={`#${house}`}
          transform={`translate(${x} ${y}) scale(${scale})`}
        />
      ))}
      {[
        [326, 219, 1.35],
        [311, 220, 0.88],
        [452, 222, 1.25],
        [478, 226, 1.92],
        [499, 223, 1.46],
        [516, 225, 1.08],
      ].map(([x, y, scale]) => (
        <use
          key={`${x}`}
          href={`#${tree}`}
          transform={`translate(${x} ${y}) scale(${scale})`}
        />
      ))}
      <path style={ink} d="M36 224h487v7H36Z" />
      <path style={url(hatch)} d="M30 232h489l-59 16H13z" />
      <path
        style={line("Ink", 1.3)}
        d="M6 250h464M102 256h287m27 0h36m-303 6h123M11 239h42"
      />
      <g transform="translate(0 -3)" style={line("Ink", 2)}>
        <path style={ink} d="m37 237 46-55 201 2 40 58-133 16z" />
        <path style={paper} d="m39 233 48-58 187 3 49 59-127 17z" />
        <path style={paper} d="m41 228 45-59 183 4 51 60-126 17z" />
        <g transform="matrix(1 .05 -.57 .82 88 174)" style={line("Ink", 1.3)}>
          <path d="M4 1h94M4 23h99M4 27h100" />
          <path d="M4 12h70" style={line("Ink", 5)} />
          <path d="M6 32h36v26H6z" style={url(hatch)} />
          <path d="M49 32h49m-49 5h51m-51 5h53m-53 5h55m-55 5h57m-57 5h59M6 64h103" />
        </g>
        <path style={url(wash)} d="m191 180 73 1 41 47-106 12z" />
        <ellipse cx="240" cy="218" rx="74" ry="15" style={ink} />
        <ellipse cx="241" cy="213" rx="72" ry="14" style={paper} />
        <ellipse cx="242" cy="213" rx="50" ry="9" style={url(hatch)} />
        <path
          d="M274 168q40-11 26 17-9 16-36 15l4-7q22 0 26-15 2-10-18-2Z"
          style={paper}
        />
        <path d="M197 163q3 53 43 53 37 0 41-53" style={paper} />
        <path
          style={{ ...url(hatch), stroke: "none" }}
          d="M255 171q-2 35-32 41 47 13 57-46Z"
        />
        <ellipse cx="239" cy="163" rx="42" ry="10" style={paper} />
        <ellipse cx="239" cy="165" rx="36" ry="6.5" style={ink} />
        <path d="M212 164q15-6 42-2" style={line("Gold")} />
        <path
          className="daily-city-steam"
          style={{ ...line("Mid", 2), strokeLinecap: "round" }}
          d="M227 146c-13-15 15-17 0-33m13 29c-16-17 16-20-1-44m13 49c-10-14 12-17 2-29"
        />
      </g>
    </svg>
  );
}
