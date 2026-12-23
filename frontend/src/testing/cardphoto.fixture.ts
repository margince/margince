// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Two business cards on a desk, drawn so a story's thumbnail shows a picture
// without a binary asset in the tree. Named .jpg, as a phone's camera names it.
const DESK = `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="480">
<rect width="640" height="480" fill="gray"/>
<g transform="rotate(-6 200 220)"><rect x="60" y="130" width="300" height="175" rx="6" fill="ivory"/>
<rect x="85" y="165" width="150" height="14" fill="darkslategray"/><rect x="85" y="190" width="110" height="9" fill="dimgray"/>
<rect x="85" y="255" width="170" height="8" fill="dimgray"/><rect x="85" y="272" width="130" height="8" fill="dimgray"/></g>
<g transform="rotate(5 470 280)"><rect x="320" y="200" width="290" height="170" rx="6" fill="linen"/>
<rect x="345" y="232" width="140" height="14" fill="midnightblue"/><rect x="345" y="257" width="100" height="9" fill="dimgray"/>
<rect x="345" y="320" width="160" height="8" fill="dimgray"/></g></svg>`;

export function cardPhotoFile(name = "desk.jpg"): File {
  return new File([DESK], name, { type: "image/svg+xml" });
}

// The wire shape of a refusal on the upload's `file` part.
export function photoFault(code: string) {
  return {
    status: 422,
    code: "validation_error",
    detail: "the server's own words",
    details: {
      errors: [{ field: "file", code, message: "the server's own words" }],
    },
  };
}
