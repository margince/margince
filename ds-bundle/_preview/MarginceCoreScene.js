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
      function jsx5(t, p, k) {
        var c = p && p.children;
        return c === void 0 ? R.createElement(t, np(p, k)) : R.createElement(t, np(p, k), c);
      }
      function jsxs3(t, p, k) {
        return R.createElement.apply(R, [t, np(p, k)].concat(p.children));
      }
      module.exports = R;
      module.exports.jsx = jsx5;
      module.exports.jsxs = jsxs3;
      module.exports.jsxDEV = function(t, p, k, s) {
        return (s ? jsxs3 : jsx5)(t, p, k);
      };
      module.exports.Fragment = R.Fragment;
    }
  });

  // .design-sync/.cache/previews/MarginceCoreScene.tsx
  var MarginceCoreScene_exports = {};
  __export(MarginceCoreScene_exports, {
    Attention: () => Attention2,
    Errored: () => Errored2,
    Idle: () => Idle2,
    Listening: () => Listening2,
    Quiet: () => Quiet2,
    Sizes: () => Sizes2,
    Success: () => Success2,
    Unavailable: () => Unavailable2,
    WithoutFeed: () => WithoutFeed2,
    Working: () => Working2,
    WorkingWithProgress: () => WorkingWithProgress2
  });
  init_define_import_meta_env();
  var React = __toESM(require_react_shim());

  // frontend/src/design-system/margince-core.stories.tsx
  var margince_core_stories_exports = {};
  __export(margince_core_stories_exports, {
    Attention: () => Attention,
    Errored: () => Errored,
    Idle: () => Idle,
    Listening: () => Listening,
    Quiet: () => Quiet,
    Sizes: () => Sizes,
    Success: () => Success,
    Unavailable: () => Unavailable,
    WithoutFeed: () => WithoutFeed,
    Working: () => Working,
    WorkingWithProgress: () => WorkingWithProgress,
    default: () => margince_core_stories_default
  });
  init_define_import_meta_env();

  // frontend/src/design-system/margince-core.tsx
  init_define_import_meta_env();

  // frontend/src/design-system/margince-core-feed.tsx
  init_define_import_meta_env();
  var import_jsx_runtime = __toESM(require_react_shim());
  var MOTES = [
    { a: 18, d: 0.852, t: 4.6, dl: 0, s: 5, o: 0.9 },
    { a: 74, d: 0.73, t: 5.4, dl: 0.9, s: 3, o: 0.55 },
    { a: 129, d: 0.826, t: 4.2, dl: 2.1, s: 4, o: 0.8 },
    { a: 163, d: 0.687, t: 6.1, dl: 1.2, s: 3, o: 0.5 },
    { a: 207, d: 0.817, t: 4.9, dl: 3.4, s: 5, o: 0.85 },
    { a: 242, d: 0.765, t: 5.8, dl: 0.4, s: 4, o: 0.7 },
    { a: 286, d: 0.843, t: 4.4, dl: 2.7, s: 3, o: 0.55 },
    { a: 318, d: 0.713, t: 6.4, dl: 1.8, s: 5, o: 0.8 },
    { a: 341, d: 0.887, t: 5.1, dl: 3.9, s: 4, o: 0.75 },
    { a: 52, d: 0.861, t: 5.6, dl: 2.4, s: 3, o: 0.5 },
    { a: 98, d: 0.791, t: 4.8, dl: 4.3, s: 4, o: 0.7 },
    { a: 265, d: 0.748, t: 6.7, dl: 0.6, s: 3, o: 0.45 }
  ];
  function CoreFeed({ endAt = 0.32 }) {
    return /* @__PURE__ */ (0, import_jsx_runtime.jsx)("div", { className: "core-feed", children: MOTES.map((mote) => {
      const vars = {
        "--a": `${mote.a}deg`,
        "--d": `calc(var(--coreSize) * var(--coreFeedReach) * ${mote.d})`,
        "--t": `${mote.t}s`,
        "--dl": `${mote.dl}s`,
        "--s": `${mote.s}px`,
        "--o": mote.o,
        // Smaller than the orb's radius, so it vanishes inside the glass
        // rather than on its edge.
        "--e": `calc(var(--coreSize) * ${endAt})`
      };
      return /* @__PURE__ */ (0, import_jsx_runtime.jsx)("i", { style: vars }, `${mote.a}-${mote.dl}`);
    }) });
  }

  // frontend/src/design-system/margince-core-liquid.tsx
  init_define_import_meta_env();
  var import_react2 = __toESM(require_react_shim());

  // frontend/src/design-system/motion.ts
  init_define_import_meta_env();
  var import_react = __toESM(require_react_shim());
  function usePrefersReducedMotion() {
    const [reduced, setReduced] = (0, import_react.useState)(() => matches());
    (0, import_react.useEffect)(() => {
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

  // frontend/src/design-system/window-focus.ts
  init_define_import_meta_env();
  var WINDOW_BLURRED_ATTRIBUTE = "data-window-blurred";
  var focused = null;
  var listeners = /* @__PURE__ */ new Set();
  var holders = 0;
  function held() {
    return listeners.size + holders > 0;
  }
  function reflect() {
    const root = document.documentElement;
    if (focused === false) {
      root.setAttribute(WINDOW_BLURRED_ATTRIBUTE, "");
    } else {
      root.removeAttribute(WINDOW_BLURRED_ATTRIBUTE);
    }
  }
  function announce(next) {
    if (focused === next) {
      return;
    }
    focused = next;
    reflect();
    for (const listener of listeners) {
      listener(next);
    }
  }
  var onWindowFocus = () => announce(true);
  var onWindowBlur = () => announce(false);
  function attachIfFirst() {
    if (held()) {
      return;
    }
    focused = document.hasFocus();
    reflect();
    window.addEventListener("focus", onWindowFocus);
    window.addEventListener("blur", onWindowBlur);
  }
  function detachIfLast() {
    if (held()) {
      return;
    }
    window.removeEventListener("focus", onWindowFocus);
    window.removeEventListener("blur", onWindowBlur);
    focused = null;
    reflect();
  }
  function retainWindowFocusSignal() {
    attachIfFirst();
    holders += 1;
    return () => {
      holders -= 1;
      detachIfLast();
    };
  }
  function subscribeToWindowFocus(onChange) {
    attachIfFirst();
    listeners.add(onChange);
    onChange(isWindowFocused());
    return () => {
      listeners.delete(onChange);
      detachIfLast();
    };
  }
  function isWindowFocused() {
    return focused ?? document.hasFocus();
  }

  // frontend/src/design-system/margince-core-liquid.tsx
  var import_jsx_runtime2 = __toESM(require_react_shim());
  var FRAGMENT_SHADER = `
precision highp float;
uniform vec2 uRes; uniform float uT;
uniform vec3 uTint; uniform float uTintMix;
float hash(vec3 p){ p=fract(p*0.3183099+vec3(.1,.2,.3)); p*=17.0; return fract(p.x*p.y*p.z*(p.x+p.y+p.z)); }
float noise(vec3 x){
  vec3 i=floor(x), f=fract(x); f=f*f*(3.-2.*f);
  return mix(
    mix(mix(hash(i),hash(i+vec3(1.,0.,0.)),f.x), mix(hash(i+vec3(0.,1.,0.)),hash(i+vec3(1.,1.,0.)),f.x), f.y),
    mix(mix(hash(i+vec3(0.,0.,1.)),hash(i+vec3(1.,0.,1.)),f.x), mix(hash(i+vec3(0.,1.,1.)),hash(i+vec3(1.,1.,1.)),f.x), f.y), f.z);
}
float fbm(vec3 p){ float v=0., a=.5; for(int i=0;i<3;i++){ v+=a*noise(p); p=p*2.03+vec3(11.7,7.3,5.1); a*=.5; } return v; }
void main(){
  vec2 p=(gl_FragCoord.xy*2.-uRes)/min(uRes.x,uRes.y);
  float r=length(p);
  if(r>1.){ gl_FragColor=vec4(0.); return; }
  float z=sqrt(max(0.,1.-r*r));
  // spherical lens: the field compresses toward the rim like thick glass
  vec2 q=p*(1.15-.35*z);
  // heavier than smoke: the masses slide rather than jitter, so the fast
  // harmonics are gone and the drift runs at about half speed
  float t=uT*.15;
  // breathing: the whole liquid swells and settles on ONE rhythm. A second
  // harmonic at .68 used to ride on top, and a fast beat over a slow swell reads
  // as the liquid trembling — the drift and the advection already carry the
  // interior's life.
  float br=.5+.45*sin(uT*.26);
  q*=1.12-.18*br;
  // three masses on sum-of-sines paths — every direction, no gravity
  vec2 c1=.45*vec2(sin(t*1.6+.5)+.34*sin(t*2.5),      cos(t*1.3)+.34*sin(t*2.1+1.2));
  vec2 c2=.50*vec2(sin(t*1.0+2.8)+.34*cos(t*2.7),     sin(t*2.2+4.1)+.34*cos(t*1.7));
  vec2 c3=.40*vec2(cos(t*1.9+1.9)+.34*sin(t*1.5+3.3), sin(t*1.4+5.6)+.34*cos(t*2.3));
  float t2=uT*.13;
  // vortex flow around the drifting cores — the smoke swirls like real fluid
  vec2 v1=q-c1, v2=q-c2, v3=q-c3;
  vec2 flow= vec2(-v1.y,v1.x)/(dot(v1,v1)+.22)
           - vec2(-v2.y,v2.x)/(dot(v2,v2)+.30)
           + vec2(-v3.y,v3.x)/(dot(v3,v3)+.26);
  // flowmap advection: two phase-shifted samples crossfaded, so features drift
  // and stretch ALONG the flow. Long cycles and a weak noise-time term keep the
  // motion in the advection — that is the difference between flowing and boiling.
  float ph=fract(t2*.34), phB=fract(t2*.34+.5);
  float n1=fbm(vec3((q-flow*.40*ph )*2.2, t2*.06));
  float n2=fbm(vec3((q-flow*.40*phB)*2.2, t2*.06+11.3));
  float w=abs(ph*2.-1.);
  float n=mix(n1,n2,w);
  float d=exp(-dot(q-c1,q-c1)/.30)
        + .85*exp(-dot(q-c2,q-c2)/.36)
        + .75*exp(-dot(q-c3,q-c3)/.24);
  d*=.7+.9*n;       // smoke texture carves the drifting masses
  // Ambient haze. HALF of what it was: at .5 it filled the space between the
  // masses and the sphere read as green mist in a ball. Jade is depth first and
  // light second, and the voids have to stay dark or nothing reads as deep.
  d+=n*.26;
  d*=.75+.5*br;     // density breathes with the swell
  d*=.15+.85*smoothstep(1.,.72,r); // thins toward the rim so the shell reads
  float dd=clamp(d,0.,1.6);
  // silky ridge veins where the noise folds back on itself
  float vein=pow(1.-abs(2.*n-1.),3.);
  /*
   * The filaments — threads of light caught in the moving liquid. Three things
   * make them read as strands rather than as decoration, and each is load-bearing:
   *
   *  - **Stretched into the flow.** pow(1-|2f-1|,k) traces the field's 0.5 level
   *    set, and the level set of an isotropic field is a CLOSED CONTOUR: on its
   *    own this term draws loops, and no exponent turns a loop into a strand.
   *    Rotating the sample into the flow's frame and compressing one axis is what
   *    elongates those contours along the current.
   *  - **Advected on the same two-phase crossfade as the masses**, so they travel
   *    with the liquid instead of boiling in place.
   *  - **Gated on the flow's own speed.** Ungated they sit at one brightness
   *    across the whole sphere, which reads as cracks in the glass rather than as
   *    structure being carried. Bright in the fast water, faint in the slack.
   *
   * One noise per phase, not a whole fbm: a second octave was visibly busier
   * without being better, and it cost a third again as much.
   */
  vec2 fd=normalize(flow+vec2(1e-4,1e-4));
  mat2 fr=mat2(fd.x,fd.y,-fd.y,fd.x);
  vec2 sa=fr*(q-flow*.40*ph ); sa.x*=.30;
  vec2 sb=fr*(q-flow*.40*phB); sb.x*=.30;
  float f=mix(noise(vec3(sa*6.4, t2*.10)), noise(vec3(sb*6.4, t2*.10+4.2)), w);
  // The density gate opens EARLIER than the emission's does, and that gap is
  // deliberate: with the ambient stop dark, gating both at the same density put
  // every visible thing in one lit patch and left the rest of the sphere an empty
  // dark field. The threads reach into the shade, where they are structure without
  // being light.
  float fil=pow(1.-abs(2.*f-1.), 8.+7.*n)
          * smoothstep(.20,.88,dd)
          * clamp(length(flow)*.42, .18, 1.);
  // Subsurface: light that entered the stone, scattered, and left again. The
  // depth z was already in hand for the lens, so this costs nothing new.
  float sss=pow(z,1.7);
  float fres=pow(1.-z,3.6);   // the polished edge
  // The three constants are the FALLBACK ramp, used only when the token could
  // not be resolved (uTintMix = 0). With a tint in hand the same ramp is rebuilt
  // around it, so the shading relationships survive a hue swing to amber or red.
  // The AMBIENT stop — the liquid where nothing is happening — and it is the
  // sphere's floor, not its middle. Measured at its old value it sat at luminance
  // .455, so the darkest pixel anywhere in the Core was a mid tone and there was
  // nothing for the fire to be bright against. The dense masses are lit by the
  // emitters below; this is the dark they are lit against.
  vec3 cMid =mix(vec3(.045,.30,.20), uTint*.62,                 uTintMix);
  // The dark end, and it is DARK: the shade a light has to be seen against. At
  // its old value the deepest liquid still sat above mid grey, so the sphere had
  // a glow with nothing to glow out of. Same hue as the rest of the ramp, a third
  // of the luminance.
  vec3 cDeep=mix(vec3(.01,.16,.105), uTint*.26,                 uTintMix);
  // Its white target is a GREEN-white, not a neutral one. Pulling a green toward
  // pure white raises blue fastest — the highlight went cyan against the body and
  // put a fringe on everything it touched.
  vec3 cMint=mix(vec3(.62,.97,.72), mix(uTint,vec3(.95,1.,.90),.62), uTintMix);
  // The emission colour, and the reason it is its own stop: cMint is the mint the
  // glass REFLECTS, so it is mixed most of the way to white and desaturates as it
  // brightens. A source does the opposite — it gets more saturated the hotter it
  // is. This one keeps its chroma at full brightness, which is the difference
  // between a pale sphere and a lit one.
  // The emitter is the tint SCALED, not the tint mixed toward some brighter
  // colour, and that is the whole point: multiplying a triple by a scalar leaves
  // its channel ratios alone, so the emission is the brand's exact hue at a
  // higher luminance. Mixing toward a hand-picked bright green instead put the
  // glow at 122° against the brand's 159° — a spring green lit next to a jade
  // one, which is visible as a clash long before anyone measures it. The fallback
  // is the fallback ramp's own mid scaled the same way, so both branches agree.
  vec3 cGlow=mix(vec3(.15,1.,.68), uTint*1.9, uTintMix);
  vec3 c=mix(cMid,cDeep,smoothstep(.55,1.45,dd));
  // The broad vein system, pulled back from .55. It and the filaments are two
  // ridge systems over the same field: at full strength they overlay into a
  // scribble and neither is legible.
  c=mix(c,cMint,vein*.34*smoothstep(.15,.7,dd));
  // Pulled back from .85. cMint is near-white, so this term was lifting the whole
  // mid-range toward it — a broad wash that flattened exactly the range the depth
  // has to live in.
  c=mix(c,cMint,pow(clamp(n-.5,0.,1.),2.)*.58*smoothstep(.2,.8,dd));
  /*
   * DEPTH, applied to the base ONLY — before a single emitter runs.
   *
   * This ordering is the whole trick. Deepening at the end would drag the glow
   * down with the shade and the sphere would just get darker; deepening the base
   * first means the darks fall away and the light added afterwards stands out
   * against them. Bright parts glow because the dark parts got darker.
   *
   * Hue-preserving: a gamma on the LUMINANCE, with all three channels scaled by
   * the same factor. Gamma-ing the channels independently would pull the ratios
   * apart and slide the hue toward whichever channel is largest, which for this
   * ramp is a slide toward green.
   */
  float L=dot(c,vec3(.2126,.7152,.0722));
  c*= L>1e-4 ? pow(L,1.42)/L : 1.;
  // The strands mix toward the EMISSIVE stop, not the reflective one. cMint is
  // mixed most of the way to white and so carries blue: against the green body it
  // put a cyan fringe on every thread, which read as chromatic aberration rather
  // than as light. .46, not higher — past that the threads stop being in the
  // liquid and start being drawn on it.
  c=mix(c,cGlow,fil*.46);
  /*
   * EMISSION — the inner light, and the thing the sphere had none of. Everything
   * above only ever MIXED between ramp stops, which can lighten a colour but can
   * never make it brighter than the brightest stop: a liquid lit entirely by
   * being paler. Adding light instead of interpolating toward it is what lets the
   * dense masses read as the source.
   *
   * Three emitters, deliberately not one flat centre glow — a uniform hot middle
   * reads as a torch pointed at the glass:
   *  - the MASSES, so the light lives in the moving liquid and travels with it
   *  - the FILAMENTS, hottest of all, so the threads are light rather than paint
   *  - the DEPTH, a soft bloom through the body of the stone
   *
   * The limb multiply below then cuts it back at the edge, so emission never
   * flattens the roundness the dark limb buys.
   */
  float emit = smoothstep(.42,1.30,dd)*.26
             + fil*.44
             + sss*.12;
  // Reinhard rolloff on the emission, not a clamp. The three terms can sum past
  // 1 where a hot filament crosses a dense mass, and a hard clip there drives
  // whichever channel saturates first — green — and the hue slides off the brand
  // exactly at the brightest, most-looked-at pixels. This compresses the highs
  // instead, so the hot spots keep their chroma.
  emit = emit/(1.+emit*.75);
  c += cGlow*emit*1.7;
  // The dark limb. A cabochon of jade is DARKEST just inside its edge, because
  // that is the longest path light takes through the stone. Without it a sphere
  // reads as a flat lit disc however good its interior is — this one line does
  // more for the roundness than everything above it.
  c*=1.-.20*pow(1.-z,2.2);
  // The rim, now the ONLY thing drawing the sphere's edge: the shell's 1.5px
  // hairline is gone, because an outline is what a lit body does not have. So it
  // is stronger than it was, and it is emissive rather than a mix — an edge made
  // of light reads as a boundary without reading as a drawn line.
  c += cGlow*fres*.30;
  /*
   * HUE-PRESERVING highlight rolloff, and the reason it exists is measured: with
   * the emission added, green railed at 1.0 across about 7% of the sphere. That
   * is not merely "too bright" — once one channel clips, the hue of the pixel is
   * decided by whatever the OTHER two happened to be, and since every stop in
   * this ramp is a blue-leaning green (jade is), the hottest and most-looked-at
   * pixels drifted cyan. Balancing the emitter's own channels did not fix it,
   * because the clipping was in the sum, not in one term.
   *
   * So: find the brightest channel, soft-knee THAT, and scale all three by the
   * same factor. The ratio between them is untouched, so a hot pixel becomes a
   * more saturated green and never a different colour. Nothing can exceed 1 after
   * this, which means the driver's own clamp never gets to pick a hue for us.
   */
  float mx=max(max(c.r,c.g),c.b);
  // Knee at .95, not .72. Below the knee nothing is touched, so the only thing
  // this compresses is genuine overflow — at .72 it was flattening the whole top
  // end, which is exactly the range the glow needs, and the sphere lost its
  // brights to a safety measure meant only to stop clipping.
  float rolled=mx/(1.+max(mx-.95,0.));
  c*= mx>1e-4 ? rolled/mx : 1.;
  /*
   * The liquid is a BODY, not a veil — and this is what makes the dark parts
   * dark. Alpha used to track density alone, which meant the voids deepened for
   * contrast were also the most transparent: on a light page the surface flooded
   * straight through them and the darkest pixel in the sphere came back as
   * luminance .54, lighter than mid grey. No colour change can fix that, because
   * a dark colour at low alpha over white is not dark. So the shade gets opacity
   * to be dark IN, and density now modulates the top .26 rather than the whole
   * range. The glass reads as glass from the shell's highlights and rim, which sit
   * above this and are unaffected.
   */
  float a=.74+.26*(1.-exp(-dd*2.6));
  // The rim stays present even where the liquid is thin, so the stone has an
  // edge instead of fading out into the glass.
  a=mix(a,1.,fres*.34);
  a*=smoothstep(1.,.985,r);
  gl_FragColor=vec4(c*a,a);
}`;
  var VERTEX_SHADER = "attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}";
  var FRAME_MS = 1e3 / 24;
  var MIN_BUFFER = 96;
  var MAX_BUFFER = 160;
  function coreBufferSize(cssPx) {
    if (!Number.isFinite(cssPx) || cssPx <= 0) {
      return MAX_BUFFER;
    }
    const displayed = Math.round(cssPx);
    const floor = Math.min(MIN_BUFFER, displayed);
    return Math.min(MAX_BUFFER, Math.max(floor, Math.round(cssPx * 0.9)));
  }
  function tryCreateResizeObserver(onWidth) {
    if (typeof ResizeObserver === "undefined") {
      return null;
    }
    try {
      return new ResizeObserver((entries) => {
        const width = entries[0]?.contentRect.width;
        if (width !== void 0) {
          onWidth(width);
        }
      });
    } catch {
      return null;
    }
  }
  function tryObserveOnScreen(canvas, onChange) {
    if (typeof IntersectionObserver === "undefined") {
      return null;
    }
    try {
      const observer = new IntersectionObserver((entries) => {
        const latest = entries[entries.length - 1];
        if (latest) {
          onChange(latest.isIntersecting);
        }
      });
      observer.observe(canvas);
      return observer;
    } catch {
      return null;
    }
  }
  var SPEED = {
    idle: 1,
    listening: 1.35,
    working: 2.1,
    success: 0.8,
    attention: 1.5,
    error: 1.2,
    quiet: 0.35,
    unavailable: 0
  };
  function resolveTint(host) {
    const probe = document.createElement("span");
    probe.style.color = "var(--coreTint)";
    probe.style.position = "absolute";
    probe.style.pointerEvents = "none";
    host.appendChild(probe);
    const computed = getComputedStyle(probe).color;
    probe.remove();
    const parts = computed.match(/[\d.]+/g);
    if (!parts || parts.length < 3) {
      return null;
    }
    return [
      Number(parts[0]) / 255,
      Number(parts[1]) / 255,
      Number(parts[2]) / 255
    ];
  }
  function buildProgram(gl) {
    const compile = (type, source) => {
      const shader = gl.createShader(type);
      if (!shader) {
        return null;
      }
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
        gl.deleteShader(shader);
        return null;
      }
      return shader;
    };
    const program = gl.createProgram();
    const vs = compile(gl.VERTEX_SHADER, VERTEX_SHADER);
    const fs = compile(gl.FRAGMENT_SHADER, FRAGMENT_SHADER);
    const release = () => {
      if (vs) {
        gl.deleteShader(vs);
      }
      if (fs) {
        gl.deleteShader(fs);
      }
    };
    if (!program || !vs || !fs) {
      release();
      if (program) {
        gl.deleteProgram(program);
      }
      return null;
    }
    gl.attachShader(program, vs);
    gl.attachShader(program, fs);
    gl.linkProgram(program);
    const linked = gl.getProgramParameter(program, gl.LINK_STATUS);
    release();
    if (!linked) {
      gl.deleteProgram(program);
      return null;
    }
    return program;
  }
  function runLiquidLoop({
    gl,
    canvas,
    uRes,
    uT,
    speed,
    reduced,
    bufferSize
  }) {
    let time = 42.7;
    let last = performance.now();
    let frame = 0;
    let timer = 0;
    let drawnOnce = false;
    let onScreen = true;
    let windowFocused = isWindowFocused();
    const still = reduced || speed === 0;
    let configured = 0;
    const draw = (now) => {
      const delta = Math.min((now - last) / 1e3, 0.08);
      last = now;
      if (!reduced) {
        time += delta * speed;
      }
      const size = bufferSize();
      if (configured !== size) {
        configured = size;
        canvas.width = size;
        canvas.height = size;
        gl.viewport(0, 0, size, size);
        gl.uniform2f(uRes, size, size);
      }
      gl.uniform1f(uT, time);
      gl.drawArrays(gl.TRIANGLES, 0, 3);
      drawnOnce = true;
    };
    const seen = () => onScreen && !document.hidden && windowFocused;
    const pump = (now) => {
      frame = 0;
      if (gl.isContextLost()) {
        return;
      }
      if (drawnOnce && !seen()) {
        return;
      }
      draw(now);
      if (still) {
        return;
      }
      timer = window.setTimeout(() => {
        timer = 0;
        frame = requestAnimationFrame(pump);
      }, FRAME_MS);
    };
    const wake = () => {
      if (frame || timer || !seen()) {
        return;
      }
      last = performance.now();
      frame = requestAnimationFrame(pump);
    };
    document.addEventListener("visibilitychange", wake);
    const releaseFocus = subscribeToWindowFocus((focused2) => {
      if (focused2 === windowFocused) {
        return;
      }
      windowFocused = focused2;
      wake();
    });
    const onScreenObserver = tryObserveOnScreen(canvas, (visible) => {
      onScreen = visible;
      wake();
    });
    frame = requestAnimationFrame(pump);
    return {
      wake,
      stop: () => {
        cancelAnimationFrame(frame);
        window.clearTimeout(timer);
        document.removeEventListener("visibilitychange", wake);
        releaseFocus();
        onScreenObserver?.disconnect();
      }
    };
  }
  function CoreLiquid({
    state = "idle",
    className = ""
  }) {
    const ref = (0, import_react2.useRef)(null);
    const reduced = usePrefersReducedMotion();
    const [contextEpoch, setContextEpoch] = (0, import_react2.useState)(0);
    (0, import_react2.useEffect)(() => {
      const canvas = ref.current;
      if (!canvas) {
        return;
      }
      const onLost = (event) => {
        event.preventDefault();
        canvas.classList.add("off");
      };
      const onRestored = () => setContextEpoch((epoch) => epoch + 1);
      canvas.addEventListener("webglcontextlost", onLost);
      canvas.addEventListener("webglcontextrestored", onRestored);
      return () => {
        canvas.removeEventListener("webglcontextlost", onLost);
        canvas.removeEventListener("webglcontextrestored", onRestored);
      };
    }, []);
    (0, import_react2.useEffect)(retainWindowFocusSignal, []);
    (0, import_react2.useEffect)(() => {
      const canvas = ref.current;
      if (!canvas) {
        return;
      }
      const fallBackToCSS = () => canvas.classList.add("off");
      const gl = canvas.getContext("webgl", {
        alpha: true,
        // A 25px sphere in the shell's rail must not be the reason a laptop switches
        // to its discrete GPU: that costs battery for the whole session, for a
        // subject whose entire frame is one triangle. The hint is advisory — a
        // machine with one GPU ignores it — which is why it is safe to state
        // unconditionally rather than per call site.
        powerPreference: "low-power",
        // Off, and not an oversight: the whole frame is ONE triangle covering the
        // clip volume, so there is no geometry edge for MSAA to smooth. It would
        // multiply the samples per pixel to antialias nothing.
        antialias: false,
        premultipliedAlpha: true
      });
      if (!gl) {
        fallBackToCSS();
        return;
      }
      const program = buildProgram(gl);
      if (!program) {
        fallBackToCSS();
        return;
      }
      gl.useProgram(program);
      canvas.classList.remove("off");
      const buffer = gl.createBuffer();
      gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
      gl.bufferData(
        gl.ARRAY_BUFFER,
        new Float32Array([-1, -1, 3, -1, -1, 3]),
        gl.STATIC_DRAW
      );
      const attr = gl.getAttribLocation(program, "a");
      gl.enableVertexAttribArray(attr);
      gl.vertexAttribPointer(attr, 2, gl.FLOAT, false, 0, 0);
      const uRes = gl.getUniformLocation(program, "uRes");
      const uT = gl.getUniformLocation(program, "uT");
      const uTint = gl.getUniformLocation(program, "uTint");
      const uTintMix = gl.getUniformLocation(program, "uTintMix");
      const host = canvas.parentElement ?? canvas;
      const tint = resolveTint(host);
      if (tint) {
        gl.uniform3f(uTint, tint[0], tint[1], tint[2]);
        const authored = Number.parseFloat(
          getComputedStyle(host).getPropertyValue("--coreTintMix")
        );
        gl.uniform1f(uTintMix, Number.isFinite(authored) ? authored : 0.22);
      } else {
        gl.uniform1f(uTintMix, 0);
      }
      let bufferSize = coreBufferSize(canvas.clientWidth);
      const loop = runLiquidLoop({
        gl,
        canvas,
        uRes,
        uT,
        speed: SPEED[state],
        reduced,
        bufferSize: () => bufferSize
      });
      const observer = tryCreateResizeObserver((width) => {
        bufferSize = coreBufferSize(width);
        loop.wake();
      });
      observer?.observe(canvas);
      return () => {
        loop.stop();
        observer?.disconnect();
        gl.deleteProgram(program);
        gl.deleteBuffer(buffer);
      };
    }, [reduced, state, contextEpoch]);
    return /* @__PURE__ */ (0, import_jsx_runtime2.jsx)("canvas", { ref, className: `core-fluid ${className}`.trim() });
  }

  // frontend/src/design-system/margince-core.css
  init_define_import_meta_env();

  // frontend/src/design-system/margince-core.tsx
  var import_jsx_runtime3 = __toESM(require_react_shim());
  function MarginceCoreScene({
    state = "idle",
    progress,
    size = "hero",
    feed = true,
    className = ""
  }) {
    const classes = ["core", size === "md" ? "core-md" : "", className].filter(Boolean).join(" ");
    return /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)("div", { className: classes, "data-core-state": state, "aria-hidden": "true", children: [
      /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("span", { className: "core-glow" }),
      /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("span", { className: "core-caustic" }),
      /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("div", { className: "core-tilt", children: /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("div", { className: "core-glass", children: /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("span", { className: "core-liquid", children: /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(CoreLiquid, { state }) }) }) }),
      progress === void 0 ? null : /* @__PURE__ */ (0, import_jsx_runtime3.jsxs)("svg", { className: "core-progress", viewBox: "0 0 100 100", "aria-hidden": "true", children: [
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)("circle", { cx: "50", cy: "50", r: "48.5", pathLength: "100" }),
        /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(
          "circle",
          {
            className: "core-progress-value",
            cx: "50",
            cy: "50",
            r: "48.5",
            pathLength: "100",
            strokeDasharray: `${Math.max(0, Math.min(1, progress)) * 100} 100`
          }
        )
      ] }),
      feed ? /* @__PURE__ */ (0, import_jsx_runtime3.jsx)(CoreFeed, {}) : null
    ] });
  }

  // frontend/src/design-system/margince-core.stories.tsx
  var import_jsx_runtime4 = __toESM(require_react_shim());
  var meta = {
    title: "Design System/Margince Core",
    component: MarginceCoreScene,
    parameters: { layout: "centered" }
  };
  var margince_core_stories_default = meta;
  var Idle = { args: { state: "idle" } };
  var Listening = { args: { state: "listening" } };
  var Working = { args: { state: "working" } };
  var WorkingWithProgress = {
    args: { state: "working", progress: 0.58 }
  };
  var Success = { args: { state: "success" } };
  var Attention = { args: { state: "attention" } };
  var Errored = { args: { state: "error" } };
  var Quiet = { args: { state: "quiet" } };
  var Unavailable = { args: { state: "unavailable" } };
  var Sizes = {
    render: () => /* @__PURE__ */ (0, import_jsx_runtime4.jsxs)(
      "div",
      {
        style: {
          display: "flex",
          alignItems: "center",
          gap: "var(--space-6)"
        },
        children: [
          /* @__PURE__ */ (0, import_jsx_runtime4.jsx)(MarginceCoreScene, { state: "working" }),
          /* @__PURE__ */ (0, import_jsx_runtime4.jsx)(MarginceCoreScene, { state: "working", size: "md" })
        ]
      }
    )
  };
  var WithoutFeed = {
    args: { state: "idle", feed: false }
  };

  // .design-sync/.cache/previews/MarginceCoreScene.tsx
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
  var Idle2 = (
    /* Idle */
    compose(margince_core_stories_exports, "Idle")
  );
  var Listening2 = (
    /* Listening */
    compose(margince_core_stories_exports, "Listening")
  );
  var Working2 = (
    /* Working */
    compose(margince_core_stories_exports, "Working")
  );
  var WorkingWithProgress2 = (
    /* Working With Progress */
    compose(margince_core_stories_exports, "WorkingWithProgress")
  );
  var Success2 = (
    /* Success */
    compose(margince_core_stories_exports, "Success")
  );
  var Attention2 = (
    /* Attention */
    compose(margince_core_stories_exports, "Attention")
  );
  var Errored2 = (
    /* Errored */
    compose(margince_core_stories_exports, "Errored")
  );
  var Quiet2 = (
    /* Quiet */
    compose(margince_core_stories_exports, "Quiet")
  );
  var Unavailable2 = (
    /* Unavailable */
    compose(margince_core_stories_exports, "Unavailable")
  );
  var Sizes2 = (
    /* Sizes */
    compose(margince_core_stories_exports, "Sizes")
  );
  var WithoutFeed2 = (
    /* Without Feed */
    compose(margince_core_stories_exports, "WithoutFeed")
  );
  return __toCommonJS(MarginceCoreScene_exports);
})();
