// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The words a screen reader takes from the field's label; a required mark is
// `aria-hidden`, so it stays out.
export function spokenLabel(box: HTMLInputElement): string {
  const label = box.labels?.[0];
  return label ? spokenText(label).trim() : "";
}

function spokenText(node: Node): string {
  if (node instanceof Element && node.getAttribute("aria-hidden") === "true") {
    return "";
  }
  if (node.nodeType === Node.TEXT_NODE) {
    return node.textContent ?? "";
  }
  return Array.from(node.childNodes, spokenText).join("");
}
