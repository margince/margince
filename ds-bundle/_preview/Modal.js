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

  // .design-sync/.cache/previews/Modal.tsx
  var Modal_exports = {};
  __export(Modal_exports, {
    Open: () => Open2
  });
  init_define_import_meta_env();
  var React = __toESM(require_react_shim());

  // frontend/.storybook-design-sync/stories/modal.stories.tsx
  var modal_stories_exports = {};
  __export(modal_stories_exports, {
    Open: () => Open,
    default: () => modal_stories_default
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
  function Modal({
    open,
    onClose,
    labelledBy,
    size = "default",
    placement = "center",
    children
  }) {
    const dialog = (0, import_react.useRef)(null);
    (0, import_react.useEffect)(() => {
      if (!open) {
        return;
      }
      const onKey = (event) => {
        if (event.key === "Escape") {
          onClose();
          return;
        }
        if (event.key === "Tab" && dialog.current) {
          keepTabInside(event, dialog.current);
        }
      };
      globalThis.addEventListener("keydown", onKey);
      return () => globalThis.removeEventListener("keydown", onKey);
    }, [open, onClose]);
    (0, import_react.useEffect)(() => {
      if (!open) {
        return;
      }
      const opener = document.activeElement;
      const stops = dialog.current ? focusableWithin(dialog.current) : [];
      (stops[0] ?? dialog.current)?.focus();
      return () => {
        if (opener instanceof HTMLElement) {
          opener.focus();
        }
      };
    }, [open]);
    if (!open) {
      return null;
    }
    return (0, import_react_dom.createPortal)(
      // NOSONAR: backdrop dismiss only; keyboard path (Esc) handled by the effect above
      // biome-ignore lint/a11y/noStaticElementInteractions: backdrop dismiss is a convention; Esc is the keyboard path
      // biome-ignore lint/a11y/useKeyWithClickEvents: Esc handles the keyboard path above
      /* @__PURE__ */ (0, import_jsx_runtime.jsx)(
        "div",
        {
          className: placement === "right" ? "overlay overlay-right" : "overlay",
          onClick: (event) => {
            if (event.target === event.currentTarget) {
              onClose();
            }
          },
          children: /* @__PURE__ */ (0, import_jsx_runtime.jsx)(
            "div",
            {
              role: "dialog",
              "aria-modal": "true",
              "aria-labelledby": labelledBy,
              className: modalClass(size, placement),
              ref: dialog,
              tabIndex: -1,
              children
            }
          )
        }
      ),
      document.body
    );
  }
  function modalClass(size, placement) {
    if (placement === "right") {
      return size === "wide" ? "modal modal-drawer modal-drawer-wide" : "modal modal-drawer";
    }
    return size === "wide" ? "modal modal-wide" : "modal";
  }
  function keepTabInside(event, dialog) {
    const stops = focusableWithin(dialog);
    if (stops.length === 0) {
      event.preventDefault();
      return;
    }
    const first = stops[0];
    const last = stops[stops.length - 1];
    const active = document.activeElement;
    const outside = !dialog.contains(active);
    const leavingBackwards = event.shiftKey && (active === first || outside);
    const leavingForwards = !event.shiftKey && (active === last || outside);
    if (!leavingBackwards && !leavingForwards) {
      return;
    }
    event.preventDefault();
    (leavingBackwards ? last : first).focus();
  }
  var FOCUSABLE = 'a[href], button, input, select, textarea, summary, [tabindex]:not([tabindex="-1"])';
  function focusableWithin(root) {
    return Array.from(root.querySelectorAll(FOCUSABLE)).filter(
      (element) => !element.hasAttribute("disabled") && element.tabIndex !== -1
    );
  }

  // frontend/.storybook-design-sync/stories/modal.stories.tsx
  var import_jsx_runtime2 = __toESM(require_react_shim());
  var meta = {
    title: "Design System/Modal",
    component: Modal,
    parameters: { layout: "padded" }
  };
  var modal_stories_default = meta;
  function ModalDemo() {
    const [open, setOpen] = (0, import_react2.useState)(true);
    const titleId = (0, import_react2.useId)();
    return /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)(import_jsx_runtime2.Fragment, { children: [
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Button, { variant: "primary", onClick: () => setOpen(true), children: "Open the dialog" }),
      /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)(Modal, { open, onClose: () => setOpen(false), labelledBy: titleId, children: [
        /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("h2", { id: titleId, className: "t-h2", style: { marginBottom: "var(--space-3)" }, children: "Merge these companies?" }),
        /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("p", { className: "t-small", children: "Globex GmbH keeps its record; the duplicate's activities, deals and people move onto it. This cannot be undone." }),
        /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)("div", { className: "actions", children: [
          /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Button, { onClick: () => setOpen(false), children: "Cancel" }),
          /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Button, { variant: "danger", onClick: () => setOpen(false), children: "Merge" })
        ] })
      ] })
    ] });
  }
  var Open = { render: () => /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(ModalDemo, {}) };

  // .design-sync/.cache/previews/Modal.tsx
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
  var Open2 = (
    /* Open */
    compose(modal_stories_exports, "Open")
  );
  return __toCommonJS(Modal_exports);
})();
