import{j as e,r as h}from"./iframe-DVXQIm1g.js";import"./preload-helper-Dp1pzeXC.js";const I={title:"Design System/Interaction Colours",parameters:{layout:"centered",docs:{description:{component:`The interaction colours the BROWSER owns, catalogued because they are the one
part of the palette no component declares.

The text cursor, the tick in a checkbox, the scrollbar thumb and the selection
highlight are all painted by the engine, and left alone they are the platform's
blue — the last place a themed product shows someone else's brand. They are set
once at the document root in \`app.css\`, and every one of those properties
inherits, which is why there is nothing per-component to show here and why this
file renders bare elements rather than atoms.

Flip the theme in the toolbar: each value is a token, so all of it re-resolves.
The selection pair was checked for contrast rather than eyeballed — --bgPage on
--accent is 5.21:1 in light and 5.37:1 in dark.`}}}},O=Array.from({length:20},(t,l)=>`Line ${l+1} — scroll this box.`),i={display:"flex",flexDirection:"column",gap:"var(--space-4)",minWidth:"320px"},d={fontSize:"11px",letterSpacing:"0.08em",textTransform:"uppercase",color:"var(--textMeta)"},c={padding:"var(--space-2)",border:"1px solid var(--borderControl)",borderRadius:"var(--r-sm)",background:"var(--bgElevated)",color:"var(--textPrimary)",font:"inherit"},r={render:()=>e.jsxs("div",{style:i,children:[e.jsx("span",{style:d,children:"caret-color + caret-shape"}),e.jsx("input",{style:c,defaultValue:"Click here and move the cursor"}),e.jsx("textarea",{style:c,rows:3,defaultValue:`Two lines,
same caret.`})]})},a={render:()=>e.jsxs("div",{style:i,children:[e.jsx("span",{style:d,children:"accent-color"}),e.jsxs("label",{style:{display:"flex",gap:"var(--space-2)"},children:[e.jsx("input",{type:"checkbox",defaultChecked:!0})," Checked"]}),e.jsxs("label",{style:{display:"flex",gap:"var(--space-2)"},children:[e.jsx("input",{type:"radio",defaultChecked:!0})," Selected"]}),e.jsx("input",{type:"range",defaultValue:62}),e.jsx("progress",{value:.62})]})},s={render:()=>e.jsxs("div",{style:i,children:[e.jsx("span",{style:d,children:"scrollbar-width + scrollbar-color"}),e.jsx("div",{style:{...c,height:"160px",overflow:"auto",padding:"var(--space-3)"},children:O.map(t=>e.jsx("p",{style:{margin:0},children:t},t))})]})},o={render:()=>{const t=h.useRef(null);return h.useEffect(()=>{const l=t.current;if(!l)return;const p=document.createRange();p.selectNodeContents(l);const n=window.getSelection();n==null||n.removeAllRanges(),n==null||n.addRange(p)},[]),e.jsxs("div",{style:i,children:[e.jsx("span",{style:d,children:"::selection"}),e.jsx("p",{ref:t,style:{margin:0,color:"var(--textContent)"},children:"Selected text is the accent holding it."}),e.jsx("input",{style:c,defaultValue:"Select inside a field too"})]})}};var u,m,y,g,f;r.parameters={...r.parameters,docs:{...(u=r.parameters)==null?void 0:u.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <span style={label}>caret-color + caret-shape</span>
      <input style={field} defaultValue="Click here and move the cursor" />
      <textarea style={field} rows={3} defaultValue={"Two lines,\\nsame caret."} />
    </div>
}`,...(y=(m=r.parameters)==null?void 0:m.docs)==null?void 0:y.source},description:{story:`The caret. Focus either field to see it: brand accent, and a BLOCK rather than a
bar — which is worth looking at directly, because a block caret is opaque and
covers the glyph at the insertion point while it is on. Chromium only for now;
other engines keep the bar and the colour.`,...(f=(g=r.parameters)==null?void 0:g.docs)==null?void 0:f.description}}};var x,b,v,w,S;a.parameters={...a.parameters,docs:{...(x=a.parameters)==null?void 0:x.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <span style={label}>accent-color</span>
      <label style={{
      display: "flex",
      gap: "var(--space-2)"
    }}>
        <input type="checkbox" defaultChecked /> Checked
      </label>
      <label style={{
      display: "flex",
      gap: "var(--space-2)"
    }}>
        <input type="radio" defaultChecked /> Selected
      </label>
      <input type="range" defaultValue={62} />
      <progress value={0.62} />
    </div>
}`,...(v=(b=a.parameters)==null?void 0:b.docs)==null?void 0:v.source},description:{story:`\`accent-color\`, which is the only way to theme a native control's own paint.
These four used to carry the declaration locally in three screens; the root
rule made those redundant, and this story is where that claim is visible —
nothing below sets a colour of its own.`,...(S=(w=a.parameters)==null?void 0:w.docs)==null?void 0:S.description}}};var k,j,C,R,T;s.parameters={...s.parameters,docs:{...(k=s.parameters)==null?void 0:k.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <span style={label}>scrollbar-width + scrollbar-color</span>
      <div style={{
      ...field,
      height: "160px",
      overflow: "auto",
      padding: "var(--space-3)"
    }}>
        {SCROLL_LINES.map(line => <p key={line} style={{
        margin: 0
      }}>
            {line}
          </p>)}
      </div>
    </div>
}`,...(C=(j=s.parameters)==null?void 0:j.docs)==null?void 0:C.source},description:{story:`The scrollbar: thin, accent thumb, and a TRANSPARENT track. The track colour is
the interesting decision — a scroller is not always on the page surface (the
rail is a dark green field in both themes, a code block has its own fill), so
naming a colour would be wrong for every scroller that sits somewhere else.`,...(T=(R=s.parameters)==null?void 0:R.docs)==null?void 0:T.description}}};var E,L,N,V,A;o.parameters={...o.parameters,docs:{...(E=o.parameters)==null?void 0:E.docs,source:{originalSource:`{
  render: () => {
    const paragraph = useRef<HTMLParagraphElement>(null);
    useEffect(() => {
      const node = paragraph.current;
      if (!node) {
        return;
      }
      const range = document.createRange();
      range.selectNodeContents(node);
      const selection = window.getSelection();
      selection?.removeAllRanges();
      selection?.addRange(range);
    }, []);
    return <div style={column}>
        <span style={label}>::selection</span>
        <p ref={paragraph} style={{
        margin: 0,
        color: "var(--textContent)"
      }}>
          Selected text is the accent holding it.
        </p>
        <input style={field} defaultValue="Select inside a field too" />
      </div>;
  }
}`,...(N=(L=o.parameters)==null?void 0:L.docs)==null?void 0:N.source},description:{story:`Selection, pre-selected on mount so the story shows the state rather than
asking to be dragged. Rendered twice on purpose: body copy and a form control,
because a selection inside an input is the same selection and some engines do
not inherit the pseudo-element into one.`,...(A=(V=o.parameters)==null?void 0:V.docs)==null?void 0:A.description}}};const B=["TextCursor","NativeControls","Scrollbars","Selection"];export{a as NativeControls,s as Scrollbars,o as Selection,r as TextCursor,B as __namedExportsOrder,I as default};
