import{j as i,r as k}from"./iframe-DVXQIm1g.js";import{u as Je}from"./motion-CQ-xwcaW.js";import"./preload-helper-Dp1pzeXC.js";const Ze=[{a:18,d:.852,t:4.6,dl:0,s:5,o:.9},{a:74,d:.73,t:5.4,dl:.9,s:3,o:.55},{a:129,d:.826,t:4.2,dl:2.1,s:4,o:.8},{a:163,d:.687,t:6.1,dl:1.2,s:3,o:.5},{a:207,d:.817,t:4.9,dl:3.4,s:5,o:.85},{a:242,d:.765,t:5.8,dl:.4,s:4,o:.7},{a:286,d:.843,t:4.4,dl:2.7,s:3,o:.55},{a:318,d:.713,t:6.4,dl:1.8,s:5,o:.8},{a:341,d:.887,t:5.1,dl:3.9,s:4,o:.75},{a:52,d:.861,t:5.6,dl:2.4,s:3,o:.5},{a:98,d:.791,t:4.8,dl:4.3,s:4,o:.7},{a:265,d:.748,t:6.7,dl:.6,s:3,o:.45}];function Pe({endAt:e=.32}){return i.jsx("div",{className:"core-feed",children:Ze.map(t=>{const s={"--a":`${t.a}deg`,"--d":`calc(var(--coreSize) * var(--coreFeedReach) * ${t.d})`,"--t":`${t.t}s`,"--dl":`${t.dl}s`,"--s":`${t.s}px`,"--o":t.o,"--e":`calc(var(--coreSize) * ${e})`};return i.jsx("i",{style:s},`${t.a}-${t.dl}`)})})}Pe.__docgenInfo={description:"",methods:[],displayName:"CoreFeed",props:{endAt:{required:!1,tsType:{name:"number"},description:"",defaultValue:{value:"0.32",computed:!1}}}};const P="data-window-blurred";let b=null;const D=new Set;let O=0;function Ue(){return D.size+O>0}function _(){const e=document.documentElement;b===!1?e.setAttribute(P,""):e.removeAttribute(P)}function Ge(e){if(b!==e){b=e,_();for(const t of D)t(e)}}const Ve=()=>Ge(!0),He=()=>Ge(!1);function $e(){Ue()||(b=document.hasFocus(),_(),window.addEventListener("focus",Ve),window.addEventListener("blur",He))}function Ye(){Ue()||(window.removeEventListener("focus",Ve),window.removeEventListener("blur",He),b=null,_())}function et(){return $e(),O+=1,()=>{O-=1,Ye()}}function tt(e){return $e(),D.add(e),e(Ke()),()=>{D.delete(e),Ye()}}function Ke(){return b??document.hasFocus()}const at=`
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
}`,st="attribute vec2 a;void main(){gl_Position=vec4(a,0.,1.);}",nt=1e3/24,rt=96,U=160;function G(e){if(!Number.isFinite(e)||e<=0)return U;const t=Math.round(e),s=Math.min(rt,t);return Math.min(U,Math.max(s,Math.round(e*.9)))}function ot(e){if(typeof ResizeObserver>"u")return null;try{return new ResizeObserver(t=>{var r;const s=(r=t[0])==null?void 0:r.contentRect.width;s!==void 0&&e(s)})}catch{return null}}function it(e,t){if(typeof IntersectionObserver>"u")return null;try{const s=new IntersectionObserver(r=>{const h=r[r.length-1];h&&t(h.isIntersecting)});return s.observe(e),s}catch{return null}}const ht={idle:1,listening:1.35,working:2.1,success:.8,attention:1.5,error:1.2,quiet:.35,unavailable:0};function dt(e){const t=document.createElement("span");t.style.color="var(--coreTint)",t.style.position="absolute",t.style.pointerEvents="none",e.appendChild(t);const s=getComputedStyle(t).color;t.remove();const r=s.match(/[\d.]+/g);return!r||r.length<3?null:[Number(r[0])/255,Number(r[1])/255,Number(r[2])/255]}function ct(e){const t=(d,a)=>{const n=e.createShader(d);return n?(e.shaderSource(n,a),e.compileShader(n),e.getShaderParameter(n,e.COMPILE_STATUS)?n:(e.deleteShader(n),null)):null},s=e.createProgram(),r=t(e.VERTEX_SHADER,st),h=t(e.FRAGMENT_SHADER,at),c=()=>{r&&e.deleteShader(r),h&&e.deleteShader(h)};if(!s||!r||!h)return c(),s&&e.deleteProgram(s),null;e.attachShader(s,r),e.attachShader(s,h),e.linkProgram(s);const o=e.getProgramParameter(s,e.LINK_STATUS);return c(),o?s:(e.deleteProgram(s),null)}function lt({gl:e,canvas:t,uRes:s,uT:r,speed:h,reduced:c,bufferSize:o}){let d=42.7,a=performance.now(),n=0,g=0,y=!1,C=!0,x=Ke();const B=c||h===0;let T=0;const I=l=>{const Qe=Math.min((l-a)/1e3,.08);a=l,c||(d+=Qe*h);const p=o();T!==p&&(T=p,t.width=p,t.height=p,e.viewport(0,0,p,p),e.uniform2f(s,p,p)),e.uniform1f(r,d),e.drawArrays(e.TRIANGLES,0,3),y=!0},w=()=>C&&!document.hidden&&x,v=l=>{n=0,!e.isContextLost()&&(y&&!w()||(I(l),!B&&(g=window.setTimeout(()=>{g=0,n=requestAnimationFrame(v)},nt))))},u=()=>{n||g||!w()||(a=performance.now(),n=requestAnimationFrame(v))};document.addEventListener("visibilitychange",u);const m=tt(l=>{l!==x&&(x=l,u())}),f=it(t,l=>{C=l,u()});return n=requestAnimationFrame(v),{wake:u,stop:()=>{cancelAnimationFrame(n),window.clearTimeout(g),document.removeEventListener("visibilitychange",u),m(),f==null||f.disconnect()}}}function Xe({state:e="idle",className:t=""}){const s=k.useRef(null),r=Je(),[h,c]=k.useState(0);return k.useEffect(()=>{const o=s.current;if(!o)return;const d=n=>{n.preventDefault(),o.classList.add("off")},a=()=>c(n=>n+1);return o.addEventListener("webglcontextlost",d),o.addEventListener("webglcontextrestored",a),()=>{o.removeEventListener("webglcontextlost",d),o.removeEventListener("webglcontextrestored",a)}},[]),k.useEffect(et,[]),k.useEffect(()=>{const o=s.current;if(!o)return;const d=()=>o.classList.add("off"),a=o.getContext("webgl",{alpha:!0,powerPreference:"low-power",antialias:!1,premultipliedAlpha:!0});if(!a){d();return}const n=ct(a);if(!n){d();return}a.useProgram(n),o.classList.remove("off");const g=a.createBuffer();a.bindBuffer(a.ARRAY_BUFFER,g),a.bufferData(a.ARRAY_BUFFER,new Float32Array([-1,-1,3,-1,-1,3]),a.STATIC_DRAW);const y=a.getAttribLocation(n,"a");a.enableVertexAttribArray(y),a.vertexAttribPointer(y,2,a.FLOAT,!1,0,0);const C=a.getUniformLocation(n,"uRes"),x=a.getUniformLocation(n,"uT"),B=a.getUniformLocation(n,"uTint"),T=a.getUniformLocation(n,"uTintMix"),I=o.parentElement??o,w=dt(I);if(w){a.uniform3f(B,w[0],w[1],w[2]);const f=Number.parseFloat(getComputedStyle(I).getPropertyValue("--coreTintMix"));a.uniform1f(T,Number.isFinite(f)?f:.22)}else a.uniform1f(T,0);let v=G(o.clientWidth);const u=lt({gl:a,canvas:o,uRes:C,uT:x,speed:ht[e],reduced:r,bufferSize:()=>v}),m=ot(f=>{v=G(f),u.wake()});return m==null||m.observe(o),()=>{u.stop(),m==null||m.disconnect(),a.deleteProgram(n),a.deleteBuffer(g)}},[r,e,h]),i.jsx("canvas",{ref:s,className:`core-fluid ${t}`.trim()})}Xe.__docgenInfo={description:"",methods:[],displayName:"CoreLiquid",props:{state:{required:!1,tsType:{name:"union",raw:`| "idle"
| "listening"
| "working"
| "success"
| "attention"
| "error"
| "quiet"
| "unavailable"`,elements:[{name:"literal",value:'"idle"'},{name:"literal",value:'"listening"'},{name:"literal",value:'"working"'},{name:"literal",value:'"success"'},{name:"literal",value:'"attention"'},{name:"literal",value:'"error"'},{name:"literal",value:'"quiet"'},{name:"literal",value:'"unavailable"'}]},description:"",defaultValue:{value:'"idle"',computed:!1}},className:{required:!1,tsType:{name:"string"},description:"",defaultValue:{value:'""',computed:!1}}}};function W({state:e="idle",progress:t,size:s="hero",feed:r=!0,className:h=""}){const c=["core",s==="md"?"core-md":"",h].filter(Boolean).join(" ");return i.jsxs("div",{className:c,"data-core-state":e,"aria-hidden":"true",children:[i.jsx("span",{className:"core-glow"}),i.jsx("span",{className:"core-caustic"}),i.jsx("div",{className:"core-tilt",children:i.jsx("div",{className:"core-glass",children:i.jsx("span",{className:"core-liquid",children:i.jsx(Xe,{state:e})})})}),t===void 0?null:i.jsxs("svg",{className:"core-progress",viewBox:"0 0 100 100","aria-hidden":"true",children:[i.jsx("circle",{cx:"50",cy:"50",r:"48.5",pathLength:"100"}),i.jsx("circle",{className:"core-progress-value",cx:"50",cy:"50",r:"48.5",pathLength:"100",strokeDasharray:`${Math.max(0,Math.min(1,t))*100} 100`})]}),r?i.jsx(Pe,{}):null]})}W.__docgenInfo={description:"",methods:[],displayName:"MarginceCoreScene",props:{state:{defaultValue:{value:'"idle"',computed:!1},required:!1},size:{defaultValue:{value:'"hero"',computed:!1},required:!1},feed:{defaultValue:{value:"true",computed:!1},required:!1},className:{defaultValue:{value:'""',computed:!1},required:!1}}};const pt={title:"Design System/Margince Core",component:W,parameters:{layout:"centered",docs:{description:{component:`WDS-CORE-2 says the state vocabulary is closed. A catalog showing four of the
eight is how a closed vocabulary quietly becomes an open one, so every state
gets a story — including the two nobody demos: \`quiet\` and \`unavailable\`, the
states a reviewer never asks to see and a user meets on a bad day.

**No state changes the hue.** The Core is always the brand green, and state
lives in the breathing rhythm alone (\`--coreBeat\`): a sphere that turned amber
or red read as the brand changing character, and a grey one read as switched
off. Two consequences worth knowing before reading the eight state stories:

 - In a still frame they look identical, and that is the design rather than a
   broken story — the difference is cadence, so a state story has to be
   WATCHED. The state-to-rhythm mapping is pinned in \`margince-core.test.ts\`,
   where a rhythm can actually be asserted instead of eyeballed.
 - The condition a user acts on is never the sphere. Every surface that shows
   a Core also states its condition in words beside it and marks it on a small
   status dot, which IS allowed to carry the danger and success hues.

What the catalog CANNOT show: Storybook runs in a browser with WebGL, so these
are the GPU rendering. The required non-GPU rendering (WDS-CORE-3) is what the
vitest suite exercises, because jsdom has no context — the two halves of the
ladder are covered in different places on purpose.`}}}},z={args:{state:"idle"}},S={args:{state:"listening"}},E={args:{state:"working"}},A={args:{state:"working",progress:.58}},R={args:{state:"success"}},L={args:{state:"attention"}},j={args:{state:"error"}},q={args:{state:"quiet"}},M={args:{state:"unavailable"}},N={render:()=>i.jsxs("div",{style:{display:"flex",alignItems:"center",gap:"var(--space-6)"},children:[i.jsx(W,{state:"working"}),i.jsx(W,{state:"working",size:"md"})]})},F={args:{state:"idle",feed:!1}};var V,H,$;z.parameters={...z.parameters,docs:{...(V=z.parameters)==null?void 0:V.docs,source:{originalSource:`{
  args: {
    state: "idle"
  }
}`,...($=(H=z.parameters)==null?void 0:H.docs)==null?void 0:$.source}}};var Y,K,X,Q,J;S.parameters={...S.parameters,docs:{...(Y=S.parameters)==null?void 0:Y.docs,source:{originalSource:`{
  args: {
    state: "listening"
  }
}`,...(X=(K=S.parameters)==null?void 0:K.docs)==null?void 0:X.source},description:{story:"Waiting on the user: quicker than rest, and nothing claimed yet.",...(J=(Q=S.parameters)==null?void 0:Q.docs)==null?void 0:J.description}}};var Z,ee,te,ae,se;E.parameters={...E.parameters,docs:{...(Z=E.parameters)==null?void 0:Z.docs,source:{originalSource:`{
  args: {
    state: "working"
  }
}`,...(te=(ee=E.parameters)==null?void 0:ee.docs)==null?void 0:te.source},description:{story:"The fastest breath in the set, and the only claim the sphere makes.",...(se=(ae=E.parameters)==null?void 0:ae.docs)==null?void 0:se.description}}};var ne,re,oe,ie,he;A.parameters={...A.parameters,docs:{...(ne=A.parameters)==null?void 0:ne.docs,source:{originalSource:`{
  args: {
    state: "working",
    progress: 0.58
  }
}`,...(oe=(re=A.parameters)==null?void 0:re.docs)==null?void 0:oe.source},description:{story:`The ring is the optional half of WDS-CORE-2, and a ring rather than a bar
because the Core is already the thing being waited on.

\`progress\` is genuinely optional rather than defaulted to 0: omit it and no
ring renders at all, which is why every other story here has none. A 0% ring
and no ring say different things — one is a job that has not moved, the other
is a job with no measurable length.`,...(he=(ie=A.parameters)==null?void 0:ie.docs)==null?void 0:he.description}}};var de,ce,le,ue,me;R.parameters={...R.parameters,docs:{...(de=R.parameters)==null?void 0:de.docs,source:{originalSource:`{
  args: {
    state: "success"
  }
}`,...(le=(ce=R.parameters)==null?void 0:ce.docs)==null?void 0:le.source},description:{story:"Settled: the slowest breath but one. Rest, not celebration.",...(me=(ue=R.parameters)==null?void 0:ue.docs)==null?void 0:me.description}}};var fe,pe,ge,we,ve;L.parameters={...L.parameters,docs:{...(fe=L.parameters)==null?void 0:fe.docs,source:{originalSource:`{
  args: {
    state: "attention"
  }
}`,...(ge=(pe=L.parameters)==null?void 0:pe.docs)==null?void 0:ge.source},description:{story:"Needs a human — and the sphere does not say so in amber. `attention` is the\nsame green at an unsettled pace; what NAMES the condition is the surface's own\nnotice and its status dot.",...(ve=(we=L.parameters)==null?void 0:we.docs)==null?void 0:ve.description}}};var be,ye,xe;j.parameters={...j.parameters,docs:{...(be=j.parameters)==null?void 0:be.docs,source:{originalSource:`{
  args: {
    state: "error"
  }
}`,...(xe=(ye=j.parameters)==null?void 0:ye.docs)==null?void 0:xe.source}}};var Te,ke,Se,Ee,Ae;q.parameters={...q.parameters,docs:{...(Te=q.parameters)==null?void 0:Te.docs,source:{originalSource:`{
  args: {
    state: "quiet"
  }
}`,...(Se=(ke=q.parameters)==null?void 0:ke.docs)==null?void 0:Se.source},description:{story:`Present, not working: the slowest breath in the vocabulary, nearly still, and
fully saturated — desaturating it would read as a disabled control, which is
the one thing this state is not.`,...(Ae=(Ee=q.parameters)==null?void 0:Ee.docs)==null?void 0:Ae.description}}};var Re,Le,qe,Me,Ne;M.parameters={...M.parameters,docs:{...(Re=M.parameters)==null?void 0:Re.docs,source:{originalSource:`{
  args: {
    state: "unavailable"
  }
}`,...(qe=(Le=M.parameters)==null?void 0:Le.docs)==null?void 0:qe.source},description:{story:`The one state that does not breathe: a server we cannot reach must not look
busy, and a frozen frame says that better than any colour.

The feed stops with it, which is the same argument twice — motes arriving at a
Core that cannot be reached would be drawing a connection that is not there.`,...(Ne=(Me=M.parameters)==null?void 0:Me.docs)==null?void 0:Ne.description}}};var Fe,Ce,Ie,ze,je;N.parameters={...N.parameters,docs:{...(Fe=N.parameters)==null?void 0:Fe.docs,source:{originalSource:`{
  render: () => <div style={{
    display: "flex",
    alignItems: "center",
    gap: "var(--space-6)"
  }}>
      <MarginceCoreScene state="working" />
      <MarginceCoreScene state="working" size="md" />
    </div>
}`,...(Ie=(Ce=N.parameters)==null?void 0:Ce.docs)==null?void 0:Ie.source},description:{story:`Both size presets at once, because the difference is not only 230px against
150px.

\`coreBufferSize\` derives the shader's internal buffer from the DISPLAYED width
and clamps it to 96..160, so the hero renders its liquid into 155px and the md
into 113px: a caller sizing a Core down buys fewer fragments rather than
upscaling the same ones, which is what lets one shader serve both without
either paying for the other. Watch the filaments — the threads hold together
at both, which is what the 96 floor exists for.

Review this one at a desktop width: below 900px the stylesheet takes the hero
down to the md geometry, and then the two are the same sphere twice.`,...(je=(ze=N.parameters)==null?void 0:ze.docs)==null?void 0:je.description}}};var De,We,Be,Oe,_e;F.parameters={...F.parameters,docs:{...(De=F.parameters)==null?void 0:De.docs,source:{originalSource:`{
  args: {
    state: "idle",
    feed: false
  }
}`,...(Be=(We=F.parameters)==null?void 0:We.docs)==null?void 0:Be.source},description:{story:`The feed off, which is the honest setting wherever nothing is arriving: the
motes are context reaching the Core, so a Core that is merely present must not
draw them.

It is also what a Core sitting next to copy needs. The workbench header runs
\`feed={false}\` for exactly that reason — a mote crossing a paragraph is not
atmosphere, it is a bug that moves. Where the layout wants motes but a shorter
throw, \`--coreFeedReach\` pulls the field in instead of switching it off.`,...(_e=(Oe=F.parameters)==null?void 0:Oe.docs)==null?void 0:_e.description}}};const gt=["Idle","Listening","Working","WorkingWithProgress","Success","Attention","Errored","Quiet","Unavailable","Sizes","WithoutFeed"];export{L as Attention,j as Errored,z as Idle,S as Listening,q as Quiet,N as Sizes,R as Success,M as Unavailable,F as WithoutFeed,E as Working,A as WorkingWithProgress,gt as __namedExportsOrder,pt as default};
