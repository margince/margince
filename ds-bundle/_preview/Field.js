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
      function jsxs4(t, p, k) {
        return R.createElement.apply(R, [t, np(p, k)].concat(p.children));
      }
      module.exports = R;
      module.exports.jsx = jsx4;
      module.exports.jsxs = jsxs4;
      module.exports.jsxDEV = function(t, p, k, s) {
        return (s ? jsxs4 : jsx4)(t, p, k);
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

  // .design-sync/.cache/previews/Field.tsx
  var Field_exports = {};
  __export(Field_exports, {
    AForm: () => AForm2,
    Required: () => Required2
  });
  init_define_import_meta_env();
  var React = __toESM(require_react_shim());

  // frontend/.storybook-design-sync/stories/field.stories.tsx
  var field_stories_exports = {};
  __export(field_stories_exports, {
    AForm: () => AForm,
    Required: () => Required,
    default: () => field_stories_default
  });
  init_define_import_meta_env();
  var import_react7 = __toESM(require_react_shim());

  // frontend/src/design-system/atoms.tsx
  init_define_import_meta_env();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/lucide-react.mjs
  init_define_import_meta_env();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/createLucideIcon.mjs
  init_define_import_meta_env();
  var import_react3 = __toESM(require_react_shim(), 1);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/mergeClasses.mjs
  init_define_import_meta_env();
  var mergeClasses = (...classes) => classes.filter((className, index, array) => {
    return Boolean(className) && className.trim() !== "" && array.indexOf(className) === index;
  }).join(" ").trim();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toKebabCase.mjs
  init_define_import_meta_env();
  var toKebabCase = (string) => string.replace(/([a-z0-9])([A-Z])/g, "$1-$2").toLowerCase();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toPascalCase.mjs
  init_define_import_meta_env();

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toCamelCase.mjs
  init_define_import_meta_env();
  var toCamelCase = (string) => string.replace(
    /^([A-Z])|[\s-_]+(\w)/g,
    (match, p1, p2) => p2 ? p2.toUpperCase() : p1.toLowerCase()
  );

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/toPascalCase.mjs
  var toPascalCase = (string) => {
    const camelCase = toCamelCase(string);
    return camelCase.charAt(0).toUpperCase() + camelCase.slice(1);
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/Icon.mjs
  init_define_import_meta_env();
  var import_react2 = __toESM(require_react_shim(), 1);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/defaultAttributes.mjs
  init_define_import_meta_env();
  var defaultAttributes = {
    xmlns: "http://www.w3.org/2000/svg",
    width: 24,
    height: 24,
    viewBox: "0 0 24 24",
    fill: "none",
    stroke: "currentColor",
    strokeWidth: 2,
    strokeLinecap: "round",
    strokeLinejoin: "round"
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/shared/src/utils/hasA11yProp.mjs
  init_define_import_meta_env();
  var hasA11yProp = (props) => {
    for (const prop in props) {
      if (prop.startsWith("aria-") || prop === "role" || prop === "title") {
        return true;
      }
    }
    return false;
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/context.mjs
  init_define_import_meta_env();
  var import_react = __toESM(require_react_shim(), 1);
  var LucideContext = (0, import_react.createContext)({});
  var useLucideContext = () => (0, import_react.useContext)(LucideContext);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/Icon.mjs
  var Icon = (0, import_react2.forwardRef)(
    ({ color, size, strokeWidth, absoluteStrokeWidth, className = "", children, iconNode, ...rest }, ref) => {
      const {
        size: contextSize = 24,
        strokeWidth: contextStrokeWidth = 2,
        absoluteStrokeWidth: contextAbsoluteStrokeWidth = false,
        color: contextColor = "currentColor",
        className: contextClass = ""
      } = useLucideContext() ?? {};
      const calculatedStrokeWidth = absoluteStrokeWidth ?? contextAbsoluteStrokeWidth ? Number(strokeWidth ?? contextStrokeWidth) * 24 / Number(size ?? contextSize) : strokeWidth ?? contextStrokeWidth;
      return (0, import_react2.createElement)(
        "svg",
        {
          ref,
          ...defaultAttributes,
          width: size ?? contextSize ?? defaultAttributes.width,
          height: size ?? contextSize ?? defaultAttributes.height,
          stroke: color ?? contextColor,
          strokeWidth: calculatedStrokeWidth,
          className: mergeClasses("lucide", contextClass, className),
          ...!children && !hasA11yProp(rest) && { "aria-hidden": "true" },
          ...rest
        },
        [
          ...iconNode.map(([tag, attrs]) => (0, import_react2.createElement)(tag, attrs)),
          ...Array.isArray(children) ? children : [children]
        ]
      );
    }
  );

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/createLucideIcon.mjs
  var createLucideIcon = (iconName, iconNode) => {
    const Component = (0, import_react3.forwardRef)(
      ({ className, ...props }, ref) => (0, import_react3.createElement)(Icon, {
        ref,
        iconNode,
        className: mergeClasses(
          `lucide-${toKebabCase(toPascalCase(iconName))}`,
          `lucide-${iconName}`,
          className
        ),
        ...props
      })
    );
    Component.displayName = toPascalCase(iconName);
    return Component;
  };

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/check.mjs
  init_define_import_meta_env();
  var __iconNode = [["path", { d: "M20 6 9 17l-5-5", key: "1gmf2c" }]];
  var Check = createLucideIcon("check", __iconNode);

  // frontend/node_modules/.pnpm/lucide-react@1.28.0_react@19.2.8/node_modules/lucide-react/dist/esm/icons/chevron-down.mjs
  init_define_import_meta_env();
  var __iconNode2 = [["path", { d: "m6 9 6 6 6-6", key: "qrunsl" }]];
  var ChevronDown = createLucideIcon("chevron-down", __iconNode2);

  // frontend/src/design-system/atoms.tsx
  var import_react4 = __toESM(require_react_shim());
  var import_react_dom = __toESM(require_react_dom_shim());

  // frontend/src/design-system/atoms.css
  init_define_import_meta_env();

  // frontend/src/design-system/atoms.tsx
  var import_jsx_runtime = __toESM(require_react_shim());
  function TextInput(props) {
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)("input", { ...props, className: `input ${props.className ?? ""}`.trim() });
  }
  function Textarea(props) {
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)(
      "textarea",
      {
        ...props,
        className: `textarea ${props.className ?? ""}`.trim()
      }
    );
  }
  function Field({
    label,
    hint,
    required,
    className,
    children
  }) {
    const id = (0, import_react4.useId)();
    const hintId = hint ? `${id}-hint` : void 0;
    return /* @__PURE__ */ (0, import_jsx_runtime.jsxs)("div", { className: ["field", className ?? ""].filter(Boolean).join(" "), children: [
      /* @__PURE__ */ (0, import_jsx_runtime.jsxs)("label", { className: "t-label", htmlFor: id, children: [
        label,
        required && /* @__PURE__ */ (0, import_jsx_runtime.jsx)("span", { "aria-hidden": true, children: " *" })
      ] }),
      children({ id, required, "aria-describedby": hintId }),
      hint && /* @__PURE__ */ (0, import_jsx_runtime.jsx)("p", { className: "t-caption", id: hintId, children: hint })
    ] });
  }

  // frontend/src/design-system/select.tsx
  init_define_import_meta_env();
  var import_react6 = __toESM(require_react_shim());
  var import_react_dom2 = __toESM(require_react_dom_shim());

  // frontend/src/design-system/motion.ts
  init_define_import_meta_env();
  var import_react5 = __toESM(require_react_shim());
  function usePrefersReducedMotion() {
    const [reduced, setReduced] = (0, import_react5.useState)(() => matches());
    (0, import_react5.useEffect)(() => {
      const query = globalThis.matchMedia?.("(prefers-reduced-motion: reduce)");
      if (!query) {
        return;
      }
      const listen = () => setReduced(query.matches);
      query.addEventListener("change", listen);
      return () => query.removeEventListener("change", listen);
    }, []);
    return reduced;
  }
  function matches() {
    return globalThis.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
  }

  // frontend/src/design-system/select.css
  init_define_import_meta_env();

  // frontend/src/design-system/select.tsx
  var import_jsx_runtime2 = __toESM(require_react_shim());
  var ANCHOR_GAP = 4;
  var VIEWPORT_MARGIN = 8;
  var MIN_ROOM = 96;
  var TYPEAHEAD_RESET_MS = 500;
  function frameFor(rect, view) {
    const roomBelow = view.height - rect.bottom - ANCHOR_GAP - VIEWPORT_MARGIN;
    const roomAbove = rect.top - ANCHOR_GAP - VIEWPORT_MARGIN;
    const flip = roomBelow < MIN_ROOM && roomAbove > roomBelow;
    const rightEdge = view.width - rect.width - VIEWPORT_MARGIN;
    const frame = {
      left: Math.max(VIEWPORT_MARGIN, Math.min(rect.left, rightEdge)),
      width: rect.width,
      // The room on the side it opens on is a CEILING, never a floor. On a short
      // viewport — or at browser zoom, which shrinks the viewport in CSS pixels —
      // both sides can be under MIN_ROOM, and a popup allowed 96px in 40px of room
      // runs off the screen with its last options unreachable. It takes the room
      // there is and scrolls inside it. Zero is the floor because a negative
      // max-height is not a length.
      maxHeight: Math.max(flip ? roomAbove : roomBelow, 0)
    };
    return flip ? { ...frame, bottom: view.height - rect.top + ANCHOR_GAP, above: true } : { ...frame, top: rect.bottom + ANCHOR_GAP, above: false };
  }
  function outOfView(rect, viewHeight) {
    const laidOut = rect.width > 0 || rect.height > 0;
    return laidOut && (rect.bottom <= 0 || rect.top >= viewHeight);
  }
  function useAnchoredPopup(anchor, popup, open, onLost) {
    const [frame, setFrame] = (0, import_react6.useState)(null);
    (0, import_react6.useLayoutEffect)(() => {
      if (!open) {
        setFrame(null);
        return;
      }
      const place = (event) => {
        const scrolled = event?.target;
        if (scrolled instanceof Node && popup.current?.contains(scrolled)) {
          return;
        }
        const element = anchor.current;
        if (!element) {
          return;
        }
        const rect = element.getBoundingClientRect();
        const view = {
          width: globalThis.innerWidth,
          height: globalThis.innerHeight
        };
        if (outOfView(rect, view.height)) {
          onLost();
          return;
        }
        setFrame(frameFor(rect, view));
      };
      place();
      globalThis.addEventListener("scroll", place, true);
      globalThis.addEventListener("resize", place);
      return () => {
        globalThis.removeEventListener("scroll", place, true);
        globalThis.removeEventListener("resize", place);
      };
    }, [open, anchor, popup, onLost]);
    return frame;
  }
  function useDismissOnOutsidePress(open, dismiss, trigger, popup) {
    (0, import_react6.useEffect)(() => {
      if (!open) {
        return;
      }
      const onPointerDown = (event) => {
        const target = event.target;
        if (!(target instanceof Node)) {
          return;
        }
        if (trigger.current?.contains(target) || popup.current?.contains(target)) {
          return;
        }
        dismiss();
      };
      globalThis.addEventListener("pointerdown", onPointerDown, true);
      return () => globalThis.removeEventListener("pointerdown", onPointerDown, true);
    }, [open, dismiss, trigger, popup]);
  }
  function stepEnabled(options, from, step) {
    for (let index = from; index >= 0 && index < options.length; index += step) {
      if (!options[index]?.disabled) {
        return index;
      }
    }
    return -1;
  }
  function intentFor(key, open) {
    if (!open) {
      if (key === "ArrowUp") {
        return { act: "open", step: -1 };
      }
      const opens = key === "ArrowDown" || key === "Enter" || key === " ";
      return opens ? { act: "open", step: 1 } : null;
    }
    switch (key) {
      case "ArrowDown":
        return { act: "move", step: 1 };
      case "ArrowUp":
        return { act: "move", step: -1 };
      case "Home":
        return { act: "edge", step: 1 };
      case "End":
        return { act: "edge", step: -1 };
      case "Enter":
      case " ":
        return { act: "commit" };
      case "Escape":
        return { act: "cancel" };
      case "Tab":
        return { act: "leave" };
      default:
        return key.length === 1 ? { act: "search", char: key } : null;
    }
  }
  function keyDownHandler(open, actions) {
    return (event) => {
      if (event.altKey || event.ctrlKey || event.metaKey) {
        return;
      }
      const intent = intentFor(event.key, open);
      if (!intent) {
        return;
      }
      if (intent.act !== "leave") {
        event.preventDefault();
        event.stopPropagation();
      }
      switch (intent.act) {
        case "open":
          return actions.openFrom(intent.step);
        case "move":
          return actions.moveBy(intent.step);
        case "edge":
          return actions.toEdge(intent.step);
        case "commit":
          return actions.commitActive();
        case "cancel":
          return actions.cancel();
        case "leave":
          return actions.leave();
        case "search":
          return actions.search(intent.char);
      }
    };
  }
  function typeaheadMatch(options, buffer, char, now) {
    const carried = now - buffer.at < TYPEAHEAD_RESET_MS;
    const query = (carried ? buffer.query : "") + char.toLowerCase();
    const hit = options.findIndex(
      (option) => !option.disabled && option.label.toLowerCase().startsWith(query)
    );
    return { query, at: now, hit };
  }
  function startingActive(options, selectedIndex, step) {
    if (selectedIndex !== -1 && !options[selectedIndex]?.disabled) {
      return selectedIndex;
    }
    return stepEnabled(options, step === 1 ? 0 : options.length - 1, step);
  }
  function useSelectListbox(options, value, onChange, openOnMount, onCancel, onLeave) {
    const selectedIndex = options.findIndex((option) => option.value === value);
    const edge = (step) => stepEnabled(options, step === 1 ? 0 : options.length - 1, step);
    const [open, setOpen] = (0, import_react6.useState)(openOnMount);
    const [active, setActive] = (0, import_react6.useState)(
      () => openOnMount ? startingActive(options, selectedIndex, 1) : -1
    );
    const trigger = (0, import_react6.useRef)(null);
    const popup = (0, import_react6.useRef)(null);
    const typed = (0, import_react6.useRef)({ query: "", at: 0 });
    const listboxId = (0, import_react6.useId)();
    (0, import_react6.useEffect)(() => {
      if (openOnMount) {
        trigger.current?.focus();
      }
    }, []);
    const abandon = (0, import_react6.useCallback)(() => {
      setOpen(false);
      onCancel?.();
    }, [onCancel]);
    const frame = useAnchoredPopup(trigger, popup, open, abandon);
    useDismissOnOutsidePress(open, abandon, trigger, popup);
    useActiveOptionVisible(open, active, listboxId);
    const openFrom = (step) => {
      setActive(startingActive(options, selectedIndex, step));
      setOpen(true);
    };
    const commit = (index) => {
      const option = options[index];
      if (!option || option.disabled) {
        return;
      }
      onChange(option.value);
      setOpen(false);
      trigger.current?.focus();
    };
    const search = (char) => {
      const match = typeaheadMatch(options, typed.current, char, Date.now());
      typed.current = { query: match.query, at: match.at };
      if (match.hit !== -1) {
        setActive(match.hit);
      }
    };
    const actions = {
      openFrom,
      moveBy: (step) => {
        const from = active === -1 ? edge(step) : active + step;
        const next = stepEnabled(options, from, step);
        if (next !== -1) {
          setActive(next);
        }
      },
      toEdge: (step) => setActive(edge(step)),
      commitActive: () => commit(active),
      cancel: () => {
        trigger.current?.focus();
        abandon();
      },
      // Tab already moved focus forward — that is the browser's own default,
      // which the keydown handler above deliberately leaves unclaimed. Closing
      // through `abandon` would fire `onCancel`, and a caller that restores
      // focus on cancel (InlineChoice) would then yank it straight back to the
      // trigger the reader just left. `onLeave` tells that caller apart from a
      // real cancel so it knows not to.
      leave: () => {
        setOpen(false);
        onLeave?.();
      },
      search
    };
    return {
      open,
      active,
      frame,
      trigger,
      popup,
      listboxId,
      optionDomId: (index) => `${listboxId}-option-${index}`,
      onKeyDown: keyDownHandler(open, actions),
      // Pressing the trigger a second time closes on nothing chosen, which is
      // the same answer as Escape and as a press outside, so it leaves through
      // `abandon` like they do. Closed with `setOpen` alone it would be the one
      // dismissal a caller is never told about, and InlineChoice would sit in
      // its editing view with no list beneath it.
      onTriggerClick: () => open ? abandon() : openFrom(1),
      pick: commit,
      hover: setActive
    };
  }
  function useActiveOptionVisible(open, active, listboxId) {
    (0, import_react6.useEffect)(() => {
      if (!open || active === -1) {
        return;
      }
      const element = document.getElementById(`${listboxId}-option-${active}`);
      element?.scrollIntoView?.({ block: "nearest" });
    }, [open, active, listboxId]);
  }
  function Select(props) {
    const {
      options,
      value,
      onChange,
      name,
      disabled,
      openOnMount,
      onCancel,
      onLeave
    } = props;
    const listbox = useSelectListbox(
      options,
      value,
      onChange,
      openOnMount ?? false,
      onCancel,
      onLeave
    );
    const reduced = usePrefersReducedMotion();
    return /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)(import_jsx_runtime2.Fragment, { children: [
      /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(SelectTrigger, { field: props, listbox, animate: !reduced }),
      name !== void 0 && /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("input", { type: "hidden", name, value, disabled }),
      listbox.open && listbox.frame ? (0, import_react_dom2.createPortal)(
        /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(
          SelectPopup,
          {
            options,
            value,
            frame: listbox.frame,
            listbox,
            animate: !reduced
          }
        ),
        document.body
      ) : null
    ] });
  }
  function SelectTrigger({
    field,
    listbox,
    animate
  }) {
    const { open, active } = listbox;
    const selected = field.options.find((option) => option.value === field.value);
    const face = selected?.label ?? field.placeholder ?? " ";
    return /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)(
      "button",
      {
        type: "button",
        ref: listbox.trigger,
        id: field.id,
        className: ["input", "select-control", field.className ?? ""].filter(Boolean).join(" "),
        "data-motion": animate ? "in" : "none",
        role: "combobox",
        "aria-expanded": open,
        "aria-haspopup": "listbox",
        "aria-controls": open ? listbox.listboxId : void 0,
        "aria-activedescendant": open && active !== -1 ? listbox.optionDomId(active) : void 0,
        "aria-label": field["aria-label"],
        "aria-labelledby": field["aria-labelledby"],
        "aria-describedby": field["aria-describedby"],
        "aria-invalid": field["aria-invalid"],
        "aria-required": field.required,
        disabled: field.disabled,
        onClick: listbox.onTriggerClick,
        onKeyDown: listbox.onKeyDown,
        children: [
          /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(
            "span",
            {
              className: selected ? "select-face" : "select-face select-face-placeholder",
              children: face
            }
          ),
          /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(ChevronDown, { className: "select-chevron", size: 16, "aria-hidden": "true" })
        ]
      }
    );
  }
  function SelectPopup({
    options,
    value,
    frame,
    listbox,
    animate
  }) {
    return /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(
      "div",
      {
        ref: listbox.popup,
        className: "select-popup",
        "data-motion": animate ? "in" : "none",
        "data-above": frame.above ? "true" : void 0,
        style: {
          left: frame.left,
          top: frame.top,
          bottom: frame.bottom,
          width: frame.width,
          maxHeight: frame.maxHeight
        },
        children: /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("div", { className: "select-list", id: listbox.listboxId, role: "listbox", children: options.map((option, index) => (
          // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard path is the combobox trigger's own keydown handling
          // biome-ignore lint/a11y/useFocusableInteractive: an option in an aria-activedescendant listbox must NOT be focusable — focus stays on the combobox, which is what makes typeahead and Escape work
          /* @__PURE__ */ (0, import_jsx_runtime2.jsxs)(
            "div",
            {
              id: listbox.optionDomId(index),
              role: "option",
              "aria-selected": option.value === value,
              "aria-disabled": option.disabled,
              className: [
                "select-option",
                index === listbox.active ? "is-active" : "",
                option.disabled ? "is-disabled" : ""
              ].filter(Boolean).join(" "),
              onClick: option.disabled ? void 0 : () => listbox.pick(index),
              onMouseEnter: option.disabled ? void 0 : () => listbox.hover(index),
              children: [
                /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("span", { className: "select-option-label", children: option.label }),
                option.value === value && /* @__PURE__ */ (0, import_jsx_runtime2.jsx)(Check, { className: "select-option-check", size: 14, "aria-hidden": true })
              ]
            },
            option.value
          )
        )) })
      }
    );
  }

  // frontend/.storybook-design-sync/stories/field.stories.tsx
  var import_jsx_runtime3 = __toESM(require_react_shim());
  var meta = {
    title: "Design System/Field",
    component: Field,
    parameters: { layout: "padded" }
  };
  var field_stories_default = meta;
  function FieldsRow() {
    const [stage, setStage] = (0, import_react7.useState)("proposal");
    return /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)("div", { className: "form-stack", style: { maxWidth: "22rem" }, children: [
      /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Field, { label: "Deal name", children: (control) => /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(TextInput, { ...control, defaultValue: "Globex renewal" }) }),
      /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Field, { label: "Stage", required: true, children: (control) => /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(
        Select,
        {
          ...control,
          options: [
            { value: "qualify", label: "Qualify" },
            { value: "proposal", label: "Proposal" },
            { value: "won", label: "Won" }
          ],
          value: stage,
          onChange: setStage
        }
      ) }),
      /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Field, { label: "Note", hint: "Only the deal's followers will see this.", children: (control) => /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(
        Textarea,
        {
          ...control,
          rows: 3,
          defaultValue: "Renewal terms agreed on the call."
        }
      ) })
    ] });
  }
  var AForm = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(FieldsRow, {})
  };
  var Required = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("div", { className: "form-stack", style: { maxWidth: "22rem" }, children: /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(Field, { label: "Deal name", required: true, children: (control) => /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(TextInput, { ...control }) }) })
  };

  // .design-sync/.cache/previews/Field.tsx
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
  var AForm2 = (
    /* A Form */
    compose(field_stories_exports, "AForm")
  );
  var Required2 = (
    /* Required */
    compose(field_stories_exports, "Required")
  );
  return __toCommonJS(Field_exports);
})();
/*! Bundled license information:

lucide-react/dist/esm/shared/src/utils/mergeClasses.mjs:
lucide-react/dist/esm/shared/src/utils/toKebabCase.mjs:
lucide-react/dist/esm/shared/src/utils/toCamelCase.mjs:
lucide-react/dist/esm/shared/src/utils/toPascalCase.mjs:
lucide-react/dist/esm/defaultAttributes.mjs:
lucide-react/dist/esm/shared/src/utils/hasA11yProp.mjs:
lucide-react/dist/esm/context.mjs:
lucide-react/dist/esm/Icon.mjs:
lucide-react/dist/esm/createLucideIcon.mjs:
lucide-react/dist/esm/icons/check.mjs:
lucide-react/dist/esm/icons/chevron-down.mjs:
lucide-react/dist/esm/lucide-react.mjs:
  (**
   * @license lucide-react v1.28.0 - ISC
   *
   * This source code is licensed under the ISC license.
   * See the LICENSE file in the root directory of this source tree.
   *)
*/
