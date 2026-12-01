import { describe, expect, it } from "vitest";
import { parseSource } from "../../scripts/lib/source-tree";
import {
  catalogAssertionValues,
  literalCatalogAssertions,
} from "./catalog-assertions.census";

const values = catalogAssertionValues(
  parseSource(
    "en.ts",
    'export const en={"session.signOut":"Sign out of Margince","record.empty":"Nothing here","duplicate":"Nothing here"};',
  ),
);
function found(text: string) {
  return literalCatalogAssertions(
    parseSource("planted.test.tsx", text),
    values,
  ).map(({ node }) => node.text);
}

describe("rendered assertions follow the catalog", () => {
  it("reads positive, absent, role-name and matcher assertions", () => {
    expect(
      found(
        'screen.getByText("Sign out of Margince"); screen.queryByText("Nothing here"); screen.findByRole("button",{name:"Nothing here"}); expect(element).not.toHaveTextContent("Nothing here");',
      ),
    ).toEqual([
      "Sign out of Margince",
      "Nothing here",
      "Nothing here",
      "Nothing here",
    ]);
  });
  it("keeps duplicate catalog values in scope", () => {
    expect(values.get("Nothing here")).toEqual(["record.empty", "duplicate"]);
  });
  it("keeps fixture data, comments and catalog reads", () => {
    expect(
      found(
        'const fixture={name:"Nothing here"}; // Nothing here\nscreen.getByText(en["record.empty"]); expect(element).not.toHaveTextContent(en["record.empty"]);',
      ),
    ).toEqual([]);
  });
  it("keeps assertions on data passed into the same render", () => {
    expect(
      found(
        'it("fixture", () => { const fixture = {name:"Nothing here"}; render(<Demo fixture={fixture} label="Sign out of Margince"/>); screen.getByText("Nothing here"); screen.getByText("Sign out of Margince"); });',
      ),
    ).toEqual([]);
  });
  it("follows a shared setup render and a render inside act", () => {
    expect(
      found(
        'describe("fixture", () => { beforeEach(() => render(<Demo label="Nothing here"/>)); it("renders", () => { act(() => render(<Demo label="Sign out of Margince"/>)); screen.getByText("Nothing here"); screen.getByText("Sign out of Margince"); }); });',
      ),
    ).toEqual([]);
  });
  it("follows a shared setup render declared after its test", () => {
    expect(
      found(
        'describe("fixture", () => { it("renders", () => { screen.getByText("Nothing here"); }); beforeEach(() => render(<Demo label="Nothing here"/>)); });',
      ),
    ).toEqual([]);
  });
  it("reports assertions when a matching fixture is unused or belongs to another test", () => {
    expect(
      found(
        'it("fixture", () => { render(<Demo label="Sign out of Margince"/>); }); it("copy", () => { const unused = {name:"Nothing here"}; render(<Demo/>); screen.getByText("Sign out of Margince"); screen.getByText("Nothing here"); });',
      ),
    ).toEqual(["Sign out of Margince", "Nothing here"]);
  });
  it("follows fixture text through a JSX expression and a scalar reference", () => {
    expect(
      found(
        'it("a", () => { render(<Demo label={"Nothing here"}/>); screen.getByText("Nothing here"); }); it("b", () => { const label = "Nothing here"; render(<Demo label={label}/>); screen.getByText("Nothing here"); });',
      ),
    ).toEqual([]);
  });
  it("keeps an unrelated unused literal reportable next to a scalar fixture", () => {
    expect(
      found(
        'it("a", () => { const label = "Nothing here"; const other = "Sign out of Margince"; render(<Demo label={label}/>); screen.getByText("Sign out of Margince"); });',
      ),
    ).toEqual(["Sign out of Margince"]);
  });
  it("stops at a destructured binding that shadows the outer fixture", () => {
    expect(
      found(
        'const fixture = {name:"Nothing here"}; it("a", () => { const {fixture} = load(); render(<Demo item={fixture}/>); screen.getByText("Nothing here"); });',
      ),
    ).toEqual(["Nothing here"]);
  });
  it("catches regex matchers and presence and absence queries", () => {
    expect(
      found(
        'screen.getByText(/^Sign out of Margince$/); screen.queryByRole("button", {name: /sign out of margince/i}); expect(element).toMatch(/Sign out of Margince/);',
      ),
    ).toEqual([
      "/^Sign out of Margince$/",
      "/sign out of margince/i",
      "/Sign out of Margince/",
    ]);
  });
  it("hears a changed catalog value and rejects its new literal", () => {
    const changed = catalogAssertionValues(
      parseSource("en.ts", 'const en={"record.empty":"No records captured"};'),
    );
    expect(
      literalCatalogAssertions(
        parseSource("x.test.tsx", 'screen.queryByText("No records captured")'),
        changed,
      ),
    ).toHaveLength(1);
  });
});
