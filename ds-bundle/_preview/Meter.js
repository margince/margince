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
      function jsx4(t, p, k) {
        var c = p && p.children;
        return c === void 0 ? R.createElement(t, np(p, k)) : R.createElement(t, np(p, k), c);
      }
      function jsxs3(t, p, k) {
        return R.createElement.apply(R, [t, np(p, k)].concat(p.children));
      }
      module.exports = R;
      module.exports.jsx = jsx4;
      module.exports.jsxs = jsxs3;
      module.exports.jsxDEV = function(t, p, k, s) {
        return (s ? jsxs3 : jsx4)(t, p, k);
      };
      module.exports.Fragment = R.Fragment;
    }
  });

  // .design-sync/.cache/previews/Meter.tsx
  var Meter_exports = {};
  __export(Meter_exports, {
    EdgeCases: () => EdgeCases2,
    Readings: () => Readings2
  });
  init_define_import_meta_env();
  var React = __toESM(require_react_shim());

  // frontend/.storybook-design-sync/stories/meter.stories.tsx
  var meter_stories_exports = {};
  __export(meter_stories_exports, {
    EdgeCases: () => EdgeCases,
    Readings: () => Readings,
    default: () => meter_stories_default
  });
  init_define_import_meta_env();

  // frontend/src/i18n/index.tsx
  init_define_import_meta_env();

  // frontend/src/composition/extlocales.gen.ts
  init_define_import_meta_env();

  // frontend/src/i18n/index.tsx
  var import_react = __toESM(require_react_shim());

  // frontend/src/i18n/de.ts
  init_define_import_meta_env();

  // frontend/src/i18n/en.ts
  init_define_import_meta_env();

  // frontend/src/i18n/vi.ts
  init_define_import_meta_env();

  // frontend/src/i18n/index.tsx
  var import_jsx_runtime = __toESM(require_react_shim());
  var LOCALES = ["en", "de", "vi"];
  var DEFAULT_LOCALE = "en";
  function isLocale(value) {
    return LOCALES.some((locale) => locale === value);
  }
  function detectLocale(languages = globalThis.navigator?.languages ?? (globalThis.navigator?.language ? [globalThis.navigator.language] : [])) {
    for (const tag of languages) {
      const base = tag.toLowerCase().split("-")[0];
      if (isLocale(base)) {
        return base;
      }
    }
    return DEFAULT_LOCALE;
  }
  var LocaleContext = (0, import_react.createContext)({
    locale: DEFAULT_LOCALE,
    setLocale: () => {
    }
  });
  function LocaleProvider({
    initial,
    children
  }) {
    const [locale, setLocale] = (0, import_react.useState)(() => initial ?? detectLocale());
    (0, import_react.useEffect)(() => {
      document.documentElement.lang = locale;
    }, [locale]);
    const value = (0, import_react.useMemo)(() => ({ locale, setLocale }), [locale]);
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)(LocaleContext.Provider, { value, children });
  }

  // frontend/src/design-system/readings.tsx
  init_define_import_meta_env();

  // frontend/src/design-system/readings.css
  init_define_import_meta_env();

  // frontend/src/design-system/readings.tsx
  var import_jsx_runtime2 = __toESM(require_react_shim());
  function Meter({
    value,
    max,
    label,
    tone,
    flat
  }) {
    const filled = max > 0 ? Math.min(100, Math.max(0, value / max * 100)) : 0;
    return (
      // biome-ignore lint/a11y/useSemanticElements: <meter> discards the token-drawn fill and draws its own untokenised bar
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(
        "div",
        {
          className: tone ? `meterbar meterbar-${tone}` : flat ? "meterbar meterbar-flat" : "meterbar",
          role: "meter",
          "aria-label": label,
          "aria-valuenow": value,
          "aria-valuemin": 0,
          "aria-valuemax": max,
          children: /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("span", { style: { width: `${filled}%` } })
        }
      )
    );
  }

  // frontend/.storybook-design-sync/stories/meter.stories.tsx
  var import_jsx_runtime3 = __toESM(require_react_shim());
  var meta = {
    title: "Design System/Meter",
    component: Meter,
    parameters: { layout: "padded" },
    decorators: [
      (Story) => /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(LocaleProvider, { initial: "en", children: /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("div", { style: { maxWidth: 480, display: "grid", gap: "var(--space-5)" }, children: /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Story, {}) }) })
    ]
  };
  var meter_stories_default = meta;
  var Readings = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)(import_jsx_runtime3.Fragment, { children: [
      /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)("div", { children: [
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("p", { className: "t-caption", children: "7 of 9 inputs present" }),
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Meter, { value: 7, max: 9, label: "Dossier completeness" })
      ] }),
      /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)("div", { children: [
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("p", { className: "t-caption", children: "Payment behaviour — low is the bad end" }),
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Meter, { value: 3, max: 10, label: "Payment behaviour", tone: "warn" })
      ] })
    ] })
  };
  var EdgeCases = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)(import_jsx_runtime3.Fragment, { children: [
      /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)("div", { children: [
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("p", { className: "t-caption", children: "Nothing measured yet" }),
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Meter, { value: 0, max: 0, label: "Coverage" })
      ] }),
      /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)("div", { children: [
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("p", { className: "t-caption", children: "A reading with no low-is-bad end" }),
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Meter, { value: 6, max: 8, label: "Growth fit", flat: true })
      ] })
    ] })
  };

  // .design-sync/.cache/previews/Meter.tsx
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
  var Readings2 = (
    /* Readings */
    compose(meter_stories_exports, "Readings")
  );
  var EdgeCases2 = (
    /* Edge Cases */
    compose(meter_stories_exports, "EdgeCases")
  );
  return __toCommonJS(Meter_exports);
})();
