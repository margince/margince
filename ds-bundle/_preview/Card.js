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
      function jsxs2(t, p, k) {
        return R.createElement.apply(R, [t, np(p, k)].concat(p.children));
      }
      module.exports = R;
      module.exports.jsx = jsx3;
      module.exports.jsxs = jsxs2;
      module.exports.jsxDEV = function(t, p, k, s) {
        return (s ? jsxs2 : jsx3)(t, p, k);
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

  // .design-sync/.cache/previews/Card.tsx
  var Card_exports = {};
  __export(Card_exports, {
    Inset: () => Inset2,
    Standing: () => Standing2,
    WithAHeader: () => WithAHeader2
  });
  init_define_import_meta_env();
  var React = __toESM(require_react_shim());

  // frontend/.storybook-design-sync/stories/card.stories.tsx
  var card_stories_exports = {};
  __export(card_stories_exports, {
    Inset: () => Inset,
    Standing: () => Standing,
    WithAHeader: () => WithAHeader,
    default: () => card_stories_default
  });
  init_define_import_meta_env();

  // frontend/src/design-system/atoms.tsx
  init_define_import_meta_env();
  var import_react = __toESM(require_react_shim());
  var import_react_dom = __toESM(require_react_dom_shim());

  // frontend/src/design-system/atoms.css
  init_define_import_meta_env();

  // frontend/src/design-system/atoms.tsx
  var import_jsx_runtime = __toESM(require_react_shim());
  function Button({
    variant = "ghost",
    small,
    className,
    ...rest
  }) {
    const classes = [
      "btn",
      `btn-${variant}`,
      small ? "btn-sm" : "",
      className ?? ""
    ].filter(Boolean).join(" ");
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)("button", { type: "button", className: classes, ...rest });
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

  // frontend/.storybook-design-sync/stories/card.stories.tsx
  var import_jsx_runtime2 = __toESM(require_react_shim());
  var meta = {
    title: "Design System/Card",
    component: Card,
    parameters: { layout: "padded" }
  };
  var card_stories_default = meta;
  var Standing = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Card, { children: /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("p", { className: "t-small", children: "The standing surface: a card carries a section of a record." }) })
  };
  var Inset = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Card, { inset: true, children: /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("p", { className: "t-small", children: "The inset variant sits inside another surface, so it recedes instead of stacking a second raised edge on the first." }) })
  };
  var WithAHeader = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(
      Card,
      {
        title: "Passports",
        sub: "Credentials you minted for an agent. Every call re-authenticates, so a revoked passport stops working mid-session.",
        actions: /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Button, { small: true, children: "Mint" }),
        children: /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("p", { className: "t-small", children: "The header comes from props: title over description across the full width, actions beside the pair." })
      }
    )
  };

  // .design-sync/.cache/previews/Card.tsx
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
  var Standing2 = (
    /* Standing */
    compose(card_stories_exports, "Standing")
  );
  var Inset2 = (
    /* Inset */
    compose(card_stories_exports, "Inset")
  );
  var WithAHeader2 = (
    /* With A Header */
    compose(card_stories_exports, "WithAHeader")
  );
  return __toCommonJS(Card_exports);
})();
