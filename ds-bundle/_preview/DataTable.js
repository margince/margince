var __dsPreview = (() => {
  var __create = Object.create;
  var __defProp = Object.defineProperty;
  var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
  var __getOwnPropNames = Object.getOwnPropertyNames;
  var __getProtoOf = Object.getPrototypeOf;
  var __hasOwnProp = Object.prototype.hasOwnProperty;
  var __esm = (fn, res, err) => function __init() {
    if (err) throw err[0];
    try {
      return fn && (res = (0, fn[__getOwnPropNames(fn)[0]])(fn = 0)), res;
    } catch (e) {
      throw err = [e], e;
    }
  };
  var __commonJS = (cb, mod) => function __require() {
    try {
      return mod || (0, cb[__getOwnPropNames(cb)[0]])((mod = { exports: {} }).exports, mod), mod.exports;
    } catch (e) {
      throw mod = 0, e;
    }
  };
  var __export = (target, all) => {
    for (var name in all)
      __defProp(target, name, { get: all[name], enumerable: true });
  };
  var __copyProps = (to, from, except, desc) => {
    if (from && typeof from === "object" || typeof from === "function") {
      for (let key of __getOwnPropNames(from))
        if (!__hasOwnProp.call(to, key) && key !== except)
          __defProp(to, key, { get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
    }
    return to;
  };
  var __toESM = (mod, isNodeMode, target) => (target = mod != null ? __create(__getProtoOf(mod)) : {}, __copyProps(
    // If the importer is in node compatibility mode or this is not an ESM
    // file that has been converted to a CommonJS file using a Babel-
    // compatible transform (i.e. "__esModule" has not been set), then set
    // "default" to the CommonJS "module.exports" for node compatibility.
    isNodeMode || !mod || !mod.__esModule ? __defProp(target, "default", { value: mod, enumerable: true }) : target,
    mod
  ));
  var __toCommonJS = (mod) => __copyProps(__defProp({}, "__esModule", { value: true }), mod);

  // <define:import.meta.env>
  var init_define_import_meta_env = __esm({
    "<define:import.meta.env>"() {
    }
  });

  // shim:react-shim
  var require_react_shim = __commonJS({
    "shim:react-shim"(exports, module) {
      init_define_import_meta_env();
      var R = window.React;
      function np(p, k) {
        var o = {};
        for (var x in p) if (x !== "children") o[x] = p[x];
        if (k !== void 0) o.key = k;
        return o;
      }
      function jsx3(t, p, k) {
        var c = p && p.children;
        return c === void 0 ? R.createElement(t, np(p, k)) : R.createElement(t, np(p, k), c);
      }
      function jsxs3(t, p, k) {
        return R.createElement.apply(R, [t, np(p, k)].concat(p.children));
      }
      module.exports = R;
      module.exports.jsx = jsx3;
      module.exports.jsxs = jsxs3;
      module.exports.jsxDEV = function(t, p, k, s) {
        return (s ? jsxs3 : jsx3)(t, p, k);
      };
      module.exports.Fragment = R.Fragment;
    }
  });

  // shim:react-dom-shim
  var require_react_dom_shim = __commonJS({
    "shim:react-dom-shim"(exports, module) {
      init_define_import_meta_env();
      var D = window.ReactDOM;
      var n = function() {
      };
      module.exports = Object.assign({ preload: n, preinit: n, preconnect: n, prefetchDNS: n, preloadModule: n, preinitModule: n }, D);
    }
  });

  // .design-sync/.cache/previews/DataTable.tsx
  var DataTable_exports = {};
  __export(DataTable_exports, {
    NoRows: () => NoRows2,
    WithRows: () => WithRows2
  });
  init_define_import_meta_env();
  var React = __toESM(require_react_shim());

  // frontend/.storybook-design-sync/stories/datatable.stories.tsx
  var datatable_stories_exports = {};
  __export(datatable_stories_exports, {
    NoRows: () => NoRows,
    WithRows: () => WithRows,
    default: () => datatable_stories_default
  });
  init_define_import_meta_env();
  var import_react2 = __toESM(require_react_shim());

  // frontend/src/design-system/atoms.tsx
  init_define_import_meta_env();
  var import_react = __toESM(require_react_shim());
  var import_react_dom = __toESM(require_react_dom_shim());

  // frontend/src/design-system/atoms.css
  init_define_import_meta_env();

  // frontend/src/design-system/atoms.tsx
  var import_jsx_runtime = __toESM(require_react_shim());
  function Badge({
    tone,
    children
  }) {
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)("span", { className: tone ? `badge badge-${tone}` : "badge", children });
  }
  function Card({
    as = "section",
    inset,
    title,
    sub,
    actions,
    children,
    className,
    style,
    id,
    ariaLabel,
    role,
    testId,
    onSubmit
  }) {
    const Tag = as;
    return /* @__PURE__ */ (0, import_jsx_runtime.jsxs)(
      Tag,
      {
        className: ["card", inset ? "card-inset" : "", className ?? ""].filter(Boolean).join(" "),
        style,
        id,
        "aria-label": ariaLabel,
        role,
        "data-testid": testId,
        onSubmit,
        children: [
          title !== void 0 && /* @__PURE__ */ (0, import_jsx_runtime.jsx)(SectionHeader, { title, sub, actions }),
          children
        ]
      }
    );
  }
  function EmptyState({ children }) {
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)(Card, { as: "div", inset: true, className: "empty", children });
  }
  function SectionHeader({
    title,
    sub,
    actions,
    level = 2
  }) {
    return /* @__PURE__ */ (0, import_jsx_runtime.jsxs)("div", { className: "section-header", children: [
      /* @__PURE__ */ (0, import_jsx_runtime.jsxs)("div", { className: "section-header-text", children: [
        level === 1 ? /* @__PURE__ */ (0, import_jsx_runtime.jsx)("h1", { children: title }) : /* @__PURE__ */ (0, import_jsx_runtime.jsx)("h2", { children: title }),
        sub && /* @__PURE__ */ (0, import_jsx_runtime.jsx)("span", { className: "sub", children: sub })
      ] }),
      actions && /* @__PURE__ */ (0, import_jsx_runtime.jsx)("div", { className: "section-header-actions", children: actions })
    ] });
  }
  function DataTable({
    columns,
    rows,
    rowKey,
    onRowClick
  }) {
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)("div", { className: "table-scroll", children: /* @__PURE__ */ (0, import_jsx_runtime.jsxs)("table", { className: "table", children: [
      /* @__PURE__ */ (0, import_jsx_runtime.jsx)("thead", { children: /* @__PURE__ */ (0, import_jsx_runtime.jsx)("tr", { children: columns.map((column) => /* @__PURE__ */ (0, import_jsx_runtime.jsx)("th", { children: column.header }, column.key)) }) }),
      /* @__PURE__ */ (0, import_jsx_runtime.jsx)("tbody", { children: rows.map((row) => /* @__PURE__ */ (0, import_jsx_runtime.jsx)(
        "tr",
        {
          className: onRowClick ? "rowlink" : void 0,
          onClick: onRowClick ? () => onRowClick(row) : void 0,
          children: columns.map((column) => /* @__PURE__ */ (0, import_jsx_runtime.jsx)("td", { children: column.render(row) }, column.key))
        },
        rowKey(row)
      )) })
    ] }) });
  }

  // frontend/.storybook-design-sync/stories/datatable.stories.tsx
  var import_jsx_runtime2 = __toESM(require_react_shim());
  var meta = {
    title: "Design System/DataTable",
    component: DataTable,
    parameters: { layout: "padded" }
  };
  var datatable_stories_default = meta;
  var DEMO_DEALS = [
    {
      id: "dl_1",
      name: "Globex renewal",
      stage: "Proposal",
      weighted: "48,000 EUR"
    },
    {
      id: "dl_2",
      name: "Initech platform",
      stage: "Qualify",
      weighted: "12,500 EUR"
    },
    {
      id: "dl_3",
      name: "Umbrella expansion",
      stage: "Negotiation",
      weighted: "156,000 EUR"
    }
  ];
  var DEAL_COLUMNS = [
    { key: "name", header: "Deal", render: (deal) => deal.name },
    {
      key: "stage",
      header: "Stage",
      render: (deal) => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Badge, { tone: "accent", children: deal.stage })
    },
    {
      key: "weighted",
      header: "Weighted",
      render: (deal) => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("span", { className: "t-mono", children: deal.weighted })
    }
  ];
  function DealTableDemo() {
    const [opened, setOpened] = (0, import_react2.useState)(null);
    return /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)("div", { style: { display: "flex", flexDirection: "column", gap: "1rem" }, children: [
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(
        DataTable,
        {
          columns: DEAL_COLUMNS,
          rows: DEMO_DEALS,
          rowKey: (deal) => deal.id,
          onRowClick: setOpened
        }
      ),
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("span", { className: "t-caption", children: opened ? `Row opened: ${opened.name}` : "Click a row — onRowClick is what makes it a link." })
    ] });
  }
  var WithRows = { render: () => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(DealTableDemo, {}) };
  var NoRows = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)("div", { style: { display: "flex", flexDirection: "column", gap: "1rem" }, children: [
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(SectionHeader, { title: "No rows", sub: "The same table with rows={[]}" }),
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(DataTable, { columns: DEAL_COLUMNS, rows: [], rowKey: (deal) => deal.id }),
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(EmptyState, { children: "No deals in this pipeline yet." })
    ] })
  };

  // .design-sync/.cache/previews/DataTable.tsx
  function compose(S, key) {
    const meta2 = S.default ?? {};
    const st = S[key];
    const args = { ...meta2.args ?? {}, ...st && st.args ? st.args : {} };
    const at = { ...meta2.argTypes ?? {}, ...st && st.argTypes ? st.argTypes : {} };
    for (const k of Object.keys(args)) {
      const m = at[k] && at[k].mapping;
      if (m && typeof m === "object" && args[k] in m) args[k] = m[args[k]];
    }
    const title = typeof meta2.title === "string" ? meta2.title : "";
    const ctx = {
      args,
      name: key,
      title,
      kind: title,
      id: "",
      componentId: "",
      globals: {},
      viewMode: "story",
      parameters: (st && st.parameters) ?? meta2.parameters ?? {}
    };
    let render = null;
    if (st && typeof st.render === "function") render = () => st.render(args, ctx);
    else if (typeof st === "function") render = () => st(args, ctx);
    else if (typeof meta2.render === "function") render = () => meta2.render(args, ctx);
    else {
      const C = st && st.component || meta2.component;
      if (C) render = () => React.createElement(C, args);
    }
    if (!render) return () => null;
    const decorators = [].concat((st && st.decorators) ?? []).concat(meta2.decorators ?? []);
    return decorators.reduce((inner, dec) => () => {
      const out = dec(inner, ctx);
      return out === void 0 ? inner() : out;
    }, render);
  }
  var WithRows2 = (
    /* With Rows */
    compose(datatable_stories_exports, "WithRows")
  );
  var NoRows2 = (
    /* No Rows */
    compose(datatable_stories_exports, "NoRows")
  );
  return __toCommonJS(DataTable_exports);
})();
