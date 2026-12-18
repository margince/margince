import{j as e,r as u}from"./iframe-DVXQIm1g.js";import{L as x}from"./index-CJk6KhXM.js";import{E as s}from"./trust-BzEdl8ih.js";import"./preload-helper-Dp1pzeXC.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";const I={title:"Design System/EvidenceChip",component:s,parameters:{layout:"padded"},decorators:[r=>e.jsx(x,{initial:"en",children:e.jsx(r,{})})]},m={snippet:"Series B led by Atlas Ventures, closed 14 May.",source:"https://www.example.com/press/2026/series-b-funding-announcement"},o={snippet:"We are moving the renewal to October.",source:"email 12 Jun"},v={display:"flex",flexDirection:"column",gap:"1rem"};function f(){const[r,E]=u.useState(null);return e.jsxs("div",{style:v,children:[e.jsx(s,{evidence:m}),e.jsx(s,{evidence:o,onOpen:()=>E(o.source)}),r&&e.jsxs("span",{className:"t-caption",children:["Opened source: ",r]})]})}const n={render:()=>e.jsx(f,{})},a={render:()=>e.jsxs("div",{style:{display:"flex",gap:"1rem",alignItems:"center",flexWrap:"wrap"},children:[e.jsx(s,{evidence:m,collapsed:!0}),e.jsx(s,{evidence:o,collapsed:!0})]})};var t,c,d;n.parameters={...n.parameters,docs:{...(t=n.parameters)==null?void 0:t.docs,source:{originalSource:`{
  render: () => <EvidenceDemo />
}`,...(d=(c=n.parameters)==null?void 0:c.docs)==null?void 0:d.source}}};var i,p,l;a.parameters={...a.parameters,docs:{...(i=a.parameters)==null?void 0:i.docs,source:{originalSource:`{
  render: () => <div style={{
    display: "flex",
    gap: "1rem",
    alignItems: "center",
    flexWrap: "wrap"
  }}>
      <EvidenceChip evidence={WEB_EVIDENCE} collapsed />
      <EvidenceChip evidence={INBOX_EVIDENCE} collapsed />
    </div>
}`,...(l=(p=a.parameters)==null?void 0:p.docs)==null?void 0:l.source}}};const N=["Expanded","Collapsed"];export{a as Collapsed,n as Expanded,N as __namedExportsOrder,I as default};
