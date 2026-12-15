import { vi } from "vitest";

/** speak makes the host browser prefer these languages, most wanted first. */
export function speak(...languages: string[]): void {
  vi.spyOn(navigator, "languages", "get").mockReturnValue(languages);
  vi.spyOn(navigator, "language", "get").mockReturnValue(languages[0] ?? "");
}
