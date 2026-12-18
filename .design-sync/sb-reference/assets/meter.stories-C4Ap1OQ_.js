import{j as e}from"./iframe-DVXQIm1g.js";import{L as m}from"./index-CJk6KhXM.js";import{M as a}from"./readings-E_rdOBoH.js";import"./preload-helper-Dp1pzeXC.js";const h={title:"Design System/Meter",component:a,parameters:{layout:"padded"},decorators:[c=>e.jsx(m,{initial:"en",children:e.jsx("div",{style:{maxWidth:480,display:"grid",gap:"var(--space-5)"},children:e.jsx(c,{})})})]},s={render:()=>e.jsxs(e.Fragment,{children:[e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"7 of 9 inputs present"}),e.jsx(a,{value:7,max:9,label:"Dossier completeness"})]}),e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"Payment behaviour — low is the bad end"}),e.jsx(a,{value:3,max:10,label:"Payment behaviour",tone:"warn"})]})]})},r={render:()=>e.jsxs(e.Fragment,{children:[e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"Nothing measured yet"}),e.jsx(a,{value:0,max:0,label:"Coverage"})]}),e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"A reading with no low-is-bad end"}),e.jsx(a,{value:6,max:8,label:"Growth fit",flat:!0})]})]})};var n,t,i;s.parameters={...s.parameters,docs:{...(n=s.parameters)==null?void 0:n.docs,source:{originalSource:`{
  render: () => <>
      <div>
        <p className="t-caption">7 of 9 inputs present</p>
        <Meter value={7} max={9} label="Dossier completeness" />
      </div>
      <div>
        <p className="t-caption">Payment behaviour — low is the bad end</p>
        <Meter value={3} max={10} label="Payment behaviour" tone="warn" />
      </div>
    </>
}`,...(i=(t=s.parameters)==null?void 0:t.docs)==null?void 0:i.source}}};var o,d,l;r.parameters={...r.parameters,docs:{...(o=r.parameters)==null?void 0:o.docs,source:{originalSource:`{
  render: () => <>
      <div>
        <p className="t-caption">Nothing measured yet</p>
        <Meter value={0} max={0} label="Coverage" />
      </div>
      <div>
        <p className="t-caption">A reading with no low-is-bad end</p>
        <Meter value={6} max={8} label="Growth fit" flat />
      </div>
    </>
}`,...(l=(d=r.parameters)==null?void 0:d.docs)==null?void 0:l.source}}};const j=["Readings","EdgeCases"];export{r as EdgeCases,s as Readings,j as __namedExportsOrder,h as default};
