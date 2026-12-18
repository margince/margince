import{j as e,r as te}from"./iframe-DVXQIm1g.js";import{F as ne}from"./atoms-Cp2L2jMD.js";import{S as ie}from"./select-CNJt7t5f.js";import"./preload-helper-Dp1pzeXC.js";import"./index-D5luVhy-.js";import"./index-CxXewidS.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";import"./motion-CQ-xwcaW.js";import"./check-CWZ3LWZM.js";const ye={title:"Design System/Select",parameters:{layout:"padded",docs:{description:{component:`The select, which is a button and a portalled listbox rather than a native
\`<select>\` — the one control a browser draws for itself, in the platform's own
idiom, on a screen built entirely from ours.

What these stories are for, in order of what they actually catch: the closed
face has to sit on the same baseline as a \`TextInput\` beside it (the Fields
story), the popup has to stay unclipped when the control lives in a toolbar
inside a scroller (In A Scroller), and it has to flip above the trigger near
the bottom of the window (Near The Bottom). Flip the Theme toolbar to see the
dark rendering — every value here is a token, so all of it re-resolves.`}}}},s=[{value:"qualify",label:"Qualify"},{value:"proposal",label:"Proposal"},{value:"negotiation",label:"Negotiation"},{value:"won",label:"Won"},{value:"lost",label:"Lost"}],h=["Europe/Berlin","Europe/Brussels","Europe/Bucharest","Europe/Budapest","Europe/Copenhagen","Europe/Dublin","Europe/Helsinki","Europe/Lisbon","Europe/London","Europe/Madrid","Europe/Oslo","Europe/Paris","Europe/Prague","Europe/Riga","Europe/Rome","Europe/Sofia","Europe/Stockholm","Europe/Tallinn","Europe/Vienna","Europe/Vilnius","Europe/Warsaw","Europe/Zurich"].map(d=>({value:d,label:d})),r={display:"flex",flexDirection:"column",gap:"var(--space-4)",maxWidth:"22rem"};function o({options:d,start:K="",label:U,placeholder:X,disabled:$,required:ee,hint:oe}){const[re,se]=te.useState(K);return e.jsx(ne,{label:U,hint:oe,required:ee,children:ae=>e.jsx(ie,{...ae,options:d,value:re,onChange:se,placeholder:X,disabled:$})})}const c={render:()=>e.jsx("div",{style:r,children:e.jsx(o,{label:"Stage",options:s,start:"proposal"})})},a={render:()=>e.jsx("div",{style:r,children:e.jsx(o,{label:"Stage",options:s,placeholder:"Pick a stage",required:!0,hint:"A deal has to sit somewhere in the pipeline."})})},t={render:()=>e.jsx("div",{style:r,children:e.jsx(o,{label:"Time zone",options:h,start:"Europe/Berlin"})})},u={render:()=>e.jsxs("div",{style:r,children:[e.jsx(o,{label:"Stage",options:s,start:"won",disabled:!0}),e.jsx(o,{label:"Stage",options:s,placeholder:"Pick a stage",disabled:!0})]})},n={render:()=>e.jsx("div",{style:r,children:e.jsx(o,{label:"Stage",start:"qualify",options:[{value:"qualify",label:"Qualify"},{value:"proposal",label:"Proposal"},{value:"won",label:"Won — needs an approval",disabled:!0}]})})},i={render:()=>e.jsx("div",{style:{height:"180px",overflowY:"auto",border:"1px solid var(--borderSubtle)",borderRadius:"var(--r-sm)",padding:"var(--space-3)",position:"relative"},children:e.jsxs("div",{style:{...r,paddingBottom:"var(--space-6)"},children:[e.jsx(o,{label:"Stage",options:s,start:"proposal"}),e.jsx("p",{className:"t-caption",children:"Scroll this frame with the list open — the popup follows its trigger and is never clipped by this box."}),e.jsx("div",{style:{height:"320px"}})]})})},l={parameters:{layout:"fullscreen"},render:()=>e.jsx("div",{style:{minHeight:"100vh",display:"flex",alignItems:"flex-end",padding:"var(--space-4)"},children:e.jsx("div",{style:r,children:e.jsx(o,{label:"Time zone",options:h,start:"Europe/Vienna"})})})},p={globals:{theme:"dark"},render:()=>e.jsxs("div",{style:r,children:[e.jsx(o,{label:"Stage",options:s,start:"proposal"}),e.jsx(o,{label:"Time zone",options:h,placeholder:"Pick a zone"})]})};var m,b,v;c.parameters={...c.parameters,docs:{...(m=c.parameters)==null?void 0:m.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <Demo label="Stage" options={STAGES} start="proposal" />
    </div>
}`,...(v=(b=c.parameters)==null?void 0:b.docs)==null?void 0:v.source}}};var g,y,S,f,x;a.parameters={...a.parameters,docs:{...(g=a.parameters)==null?void 0:g.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <Demo label="Stage" options={STAGES} placeholder="Pick a stage" required hint="A deal has to sit somewhere in the pipeline." />
    </div>
}`,...(S=(y=a.parameters)==null?void 0:y.docs)==null?void 0:S.source},description:{story:"Nothing chosen yet: the face is the placeholder, and it does not read as a value.",...(x=(f=a.parameters)==null?void 0:f.docs)==null?void 0:x.description}}};var E,w,j,D,T;t.parameters={...t.parameters,docs:{...(E=t.parameters)==null?void 0:E.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <Demo label="Time zone" options={ZONES} start="Europe/Berlin" />
    </div>
}`,...(j=(w=t.parameters)==null?void 0:w.docs)==null?void 0:j.source},description:{story:"A list past the popup's height cap, which then scrolls inside its own box.",...(T=(D=t.parameters)==null?void 0:D.docs)==null?void 0:T.description}}};var k,A,P;u.parameters={...u.parameters,docs:{...(k=u.parameters)==null?void 0:k.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <Demo label="Stage" options={STAGES} start="won" disabled />
      <Demo label="Stage" options={STAGES} placeholder="Pick a stage" disabled />
    </div>
}`,...(P=(A=u.parameters)==null?void 0:A.docs)==null?void 0:P.source}}};var N,B,O,L,W;n.parameters={...n.parameters,docs:{...(N=n.parameters)==null?void 0:N.docs,source:{originalSource:`{
  render: () => <div style={column}>
      <Demo label="Stage" start="qualify" options={[{
      value: "qualify",
      label: "Qualify"
    }, {
      value: "proposal",
      label: "Proposal"
    }, {
      value: "won",
      label: "Won — needs an approval",
      disabled: true
    }]} />
    </div>
}`,...(O=(B=n.parameters)==null?void 0:B.docs)==null?void 0:O.source},description:{story:`A choice this workspace cannot make right now stays LISTED and stays readable —
that it exists is information — but it takes no hover highlight, the keyboard
steps over it, and a click on it does nothing.`,...(W=(L=n.parameters)==null?void 0:L.docs)==null?void 0:W.description}}};var q,z,G,I,R;i.parameters={...i.parameters,docs:{...(q=i.parameters)==null?void 0:q.docs,source:{originalSource:`{
  render: () => <div style={{
    height: "180px",
    overflowY: "auto",
    border: "1px solid var(--borderSubtle)",
    borderRadius: "var(--r-sm)",
    padding: "var(--space-3)",
    position: "relative"
  }}>
      <div style={{
      ...column,
      paddingBottom: "var(--space-6)"
    }}>
        <Demo label="Stage" options={STAGES} start="proposal" />
        <p className="t-caption">
          Scroll this frame with the list open — the popup follows its trigger
          and is never clipped by this box.
        </p>
        <div style={{
        height: "320px"
      }} />
      </div>
    </div>
}`,...(G=(z=i.parameters)==null?void 0:z.docs)==null?void 0:G.source},description:{story:"The case the whole positioning design exists for. `.scroll` in app/shell.css is\n`overflow-y: auto; position: relative`, and most of these controls sit in a\ntoolbar inside it — an absolutely positioned popup is clipped by that box and\nscrolls away from its own trigger. Open the select, then scroll the frame: the\npopup stays on the trigger and closes once the trigger is gone.",...(R=(I=i.parameters)==null?void 0:I.docs)==null?void 0:R.description}}};var V,Z,F,H,Q;l.parameters={...l.parameters,docs:{...(V=l.parameters)==null?void 0:V.docs,source:{originalSource:`{
  parameters: {
    layout: "fullscreen"
  },
  render: () => <div style={{
    minHeight: "100vh",
    display: "flex",
    alignItems: "flex-end",
    padding: "var(--space-4)"
  }}>
      <div style={column}>
        <Demo label="Time zone" options={ZONES} start="Europe/Vienna" />
      </div>
    </div>
}`,...(F=(Z=l.parameters)==null?void 0:Z.docs)==null?void 0:F.source},description:{story:"No room below, so the popup opens upwards instead of off the window.",...(Q=(H=l.parameters)==null?void 0:H.docs)==null?void 0:Q.description}}};var C,Y,_,M,J;p.parameters={...p.parameters,docs:{...(C=p.parameters)==null?void 0:C.docs,source:{originalSource:`{
  globals: {
    theme: "dark"
  },
  render: () => <div style={column}>
      <Demo label="Stage" options={STAGES} start="proposal" />
      <Demo label="Time zone" options={ZONES} placeholder="Pick a zone" />
    </div>
}`,...(_=(Y=p.parameters)==null?void 0:Y.docs)==null?void 0:_.source},description:{story:"The dark rendering, pinned as its own story rather than left to the toolbar.",...(J=(M=p.parameters)==null?void 0:M.docs)==null?void 0:J.description}}};const Se=["Default","WithPlaceholder","LongList","Disabled","DisabledOption","InAScroller","NearTheBottom","Dark"];export{p as Dark,c as Default,u as Disabled,n as DisabledOption,i as InAScroller,t as LongList,l as NearTheBottom,a as WithPlaceholder,Se as __namedExportsOrder,ye as default};
