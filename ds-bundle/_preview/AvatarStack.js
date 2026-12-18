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

  // .design-sync/.cache/previews/AvatarStack.tsx
  var AvatarStack_exports = {};
  __export(AvatarStack_exports, {
    FewPeople: () => FewPeople2,
    OverTheMax: () => OverTheMax2
  });
  init_define_import_meta_env();
  var React = __toESM(require_react_shim());

  // frontend/src/design-system/avatarstack.stories.tsx
  var avatarstack_stories_exports = {};
  __export(avatarstack_stories_exports, {
    FewPeople: () => FewPeople,
    OverTheMax: () => OverTheMax,
    default: () => avatarstack_stories_default
  });
  init_define_import_meta_env();

  // frontend/src/design-system/avatarstack.tsx
  init_define_import_meta_env();

  // frontend/src/design-system/atoms.tsx
  init_define_import_meta_env();
  var import_react = __toESM(require_react_shim());
  var import_react_dom = __toESM(require_react_dom_shim());

  // frontend/src/design-system/atoms.css
  init_define_import_meta_env();

  // frontend/src/design-system/atoms.tsx
  var import_jsx_runtime = __toESM(require_react_shim());
  var AVATAR_TONES = 6;
  function Avatar({
    name,
    tinted,
    src,
    size
  }) {
    const [brokenSrc, setBrokenSrc] = (0, import_react.useState)(null);
    const broken = Boolean(src) && brokenSrc === src;
    const setBroken = () => setBrokenSrc(src ?? null);
    const [paintedSrc, setPaintedSrc] = (0, import_react.useState)(null);
    const painted = Boolean(src) && paintedSrc === src && !broken;
    const initials = name.split(/\s+/).filter(Boolean).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("");
    let tone = 0;
    if (tinted) {
      let hash = 0;
      for (const char of name) {
        hash = (hash + (char.codePointAt(0) ?? 0)) % AVATAR_TONES;
      }
      tone = hash;
    }
    const classes = ["avatar"];
    if (tinted) classes.push(`avatar-t${tone}`);
    if (size === "lg") classes.push("avatar-lg");
    if (src && !broken) classes.push("avatar-has-logo");
    if (painted) classes.push("avatar-painted");
    return /* @__PURE__ */ (0, import_jsx_runtime.jsxs)("span", { className: classes.join(" "), children: [
      src && !broken ? (
        // The monogram stays underneath: it is what the chip shows until the
        // image paints, and what is left if the image never does.
        /* @__PURE__ */ (0, import_jsx_runtime.jsx)(
          "img",
          {
            className: "avatar-img",
            src,
            alt: "",
            loading: "lazy",
            onError: setBroken,
            onLoad: () => setPaintedSrc(src ?? null)
          }
        )
      ) : null,
      !painted && initials
    ] });
  }

  // frontend/src/design-system/avatarstack.css
  init_define_import_meta_env();

  // frontend/src/design-system/avatarstack.tsx
  var import_jsx_runtime2 = __toESM(require_react_shim());
  function AvatarStack({
    people,
    max = 5
  }) {
    const shown = people.slice(0, max);
    const rest = people.length - shown.length;
    return /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)("span", { className: "avatar-stack", children: [
      shown.map((person) => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("span", { className: "avatar-stack-item", children: /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Avatar, { name: person.name, tinted: true }) }, person.name)),
      rest > 0 && /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)("span", { className: "avatar-stack-more", children: [
        "+",
        rest
      ] })
    ] });
  }

  // frontend/src/design-system/avatarstack.stories.tsx
  var meta = {
    title: "Design System/AvatarStack",
    component: AvatarStack,
    parameters: { layout: "padded" }
  };
  var avatarstack_stories_default = meta;
  var FewPeople = {
    args: {
      people: [{ name: "Alex Rivera" }, { name: "Sam Okafor" }]
    }
  };
  var OverTheMax = {
    args: {
      people: [
        { name: "Alex Rivera" },
        { name: "Sam Okafor" },
        { name: "Priya Nair" },
        { name: "Jordan Blake" },
        { name: "Casey Lund" },
        { name: "Mira Vance" },
        { name: "Theo Marsh" }
      ],
      max: 5
    }
  };

  // .design-sync/.cache/previews/AvatarStack.tsx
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
  var FewPeople2 = (
    /* Few People */
    compose(avatarstack_stories_exports, "FewPeople")
  );
  var OverTheMax2 = (
    /* Over The Max */
    compose(avatarstack_stories_exports, "OverTheMax")
  );
  return __toCommonJS(AvatarStack_exports);
})();
