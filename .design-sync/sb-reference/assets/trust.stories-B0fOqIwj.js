import{j as e,r as h}from"./iframe-DVXQIm1g.js";import{L as U}from"./index-CJk6KhXM.js";import{F as i,P as a,b as F,a as j,C as v,E as o,c as y,S as W,A as B}from"./trust-BzEdl8ih.js";import"./preload-helper-Dp1pzeXC.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";const re={title:"Design System/Trust",parameters:{layout:"padded"},decorators:[n=>e.jsx(U,{initial:"en",children:e.jsx(n,{})})]},t={display:"flex",flexDirection:"column",gap:"1rem"},r={display:"flex",gap:"1rem",alignItems:"center",flexWrap:"wrap"};function w({caption:n,children:s}){return e.jsxs("div",{style:{display:"flex",alignItems:"center",gap:"0.5rem"},children:[s,e.jsx("span",{className:"t-caption",children:n})]})}const c={render:()=>e.jsxs("div",{style:t,children:[e.jsxs("div",{style:r,children:[e.jsx(w,{caption:"auto — executes without asking",children:e.jsx(j,{tier:"auto"})}),e.jsx(w,{caption:"confirm — stages for approval",children:e.jsx(j,{tier:"confirm"})})]}),e.jsxs("div",{style:r,children:[e.jsx(v,{level:"high"}),e.jsx(v,{level:"med"}),e.jsx(v,{level:"low"})]})]})},Q={usr_7f2:"Carol Wagner"},d={render:()=>e.jsxs("div",{style:t,children:[e.jsxs("div",{style:r,children:[e.jsx(a,{provenance:{kind:"agent",agent:"capture"}}),e.jsx(F,{id:"psp_7Q3fa91"})]}),e.jsx("div",{style:r,children:e.jsx(a,{provenance:{kind:"connector",connector:"gmail"}})}),e.jsxs("div",{style:r,children:[e.jsx(a,{provenance:{kind:"human",self:!0}}),e.jsx(a,{provenance:{kind:"human",self:!1,userId:"usr_7f2"},renderUser:n=>e.jsx("strong",{children:Q[n]??n})}),e.jsx(a,{provenance:{kind:"human",self:!1,userId:"usr_7f2"}})]}),e.jsx("div",{style:r,children:e.jsx(a,{provenance:{kind:"unknown"}})})]})},x={snippet:"Series B led by Atlas Ventures, closed 14 May.",source:"https://www.example.com/press/2026/series-b-funding-announcement"},g={snippet:"We are moving the renewal to October.",source:"email 12 Jun"};function q(){const[n,s]=h.useState(null);return e.jsxs("div",{style:t,children:[e.jsx(o,{evidence:x}),e.jsx(o,{evidence:g,onOpen:()=>s(g.source)}),n&&e.jsxs("span",{className:"t-caption",children:["Opened source: ",n]}),e.jsxs("div",{style:r,children:[e.jsx(o,{evidence:x,collapsed:!0}),e.jsx(o,{evidence:g,collapsed:!0})]})]})}const l={render:()=>e.jsx(q,{})},H="Renewal terms agreed on the call: 36 months, 8 percent uplift at each anniversary, payment 30 days net, and a mutual notice period of 90 days before the end of the term. Legal review pending.",p={render:()=>e.jsxs("div",{style:t,children:[e.jsx(i,{oldValue:"Globex Renewal",newValue:"Globex Renewal (updated)"}),e.jsx(i,{oldValue:null,newValue:"Carol Wagner"}),e.jsx(i,{oldValue:"draft",newValue:null}),e.jsx(i,{oldValue:H,newValue:"Signed"})]})},f={accept:"Accepted — the value keeps its agent provenance.",edit:"Edited — the value is human-typed, the evidence stays attached.",dismiss:"Dismissed — nothing was written."};function J(){const[n,s]=h.useState(null);return e.jsxs(W,{children:[e.jsxs("div",{style:r,children:[e.jsx(a,{provenance:{kind:"agent",agent:"enrich"}}),e.jsx(v,{level:"med"})]}),e.jsxs("p",{style:{marginTop:"var(--space-2)"},children:["Headquarters: ",e.jsx("span",{className:"staged-value",children:"Munich, Germany"})]}),e.jsx(o,{evidence:x}),e.jsx(B,{onAccept:()=>s(f.accept),onEdit:()=>s(f.edit),onDismiss:()=>s(f.dismiss)}),n&&e.jsx("p",{className:"t-caption",children:n})]})}const u={render:()=>e.jsx(J,{})},X={description:"Employee count",value:"1,200",agent:"enrich",confidence:"high",evidence:x},$={description:"Industry",value:"Logistics",agent:"capture",confidence:"low"};function z(){const[n,s]=h.useState(null);return e.jsxs("div",{style:t,children:[e.jsx(y,{proposal:X,onResolve:s}),n&&e.jsxs("span",{className:"t-caption",children:["onResolve fired: ",n.outcome,n.outcome==="dismissed"?"":` (${n.value})`]}),e.jsx(y,{proposal:$})]})}const m={render:()=>e.jsx(z,{})};var S,E,D;c.parameters={...c.parameters,docs:{...(S=c.parameters)==null?void 0:S.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <div style={row}>
        <Specimen caption="auto — executes without asking">
          <AutonomyDot tier="auto" />
        </Specimen>
        <Specimen caption="confirm — stages for approval">
          <AutonomyDot tier="confirm" />
        </Specimen>
      </div>
      <div style={row}>
        <ConfidenceMeter level="high" />
        <ConfidenceMeter level="med" />
        <ConfidenceMeter level="low" />
      </div>
    </div>
}`,...(D=(E=c.parameters)==null?void 0:E.docs)==null?void 0:D.source}}};var k,P,V;d.parameters={...d.parameters,docs:{...(k=d.parameters)==null?void 0:k.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <div style={row}>
        <ProvenanceTag provenance={{
        kind: "agent",
        agent: "capture"
      }} />
        <PassportChip id="psp_7Q3fa91" />
      </div>
      <div style={row}>
        <ProvenanceTag provenance={{
        kind: "connector",
        connector: "gmail"
      }} />
      </div>
      <div style={row}>
        <ProvenanceTag provenance={{
        kind: "human",
        self: true
      }} />
        <ProvenanceTag provenance={{
        kind: "human",
        self: false,
        userId: "usr_7f2"
      }} renderUser={userId => <strong>{DEMO_USERS[userId] ?? userId}</strong>} />
        {/* No renderUser: the design system has no record lookups, so the tag
            says a person entered it without claiming which one. */}
        <ProvenanceTag provenance={{
        kind: "human",
        self: false,
        userId: "usr_7f2"
      }} />
      </div>
      <div style={row}>
        <ProvenanceTag provenance={{
        kind: "unknown"
      }} />
      </div>
    </div>
}`,...(V=(P=d.parameters)==null?void 0:P.docs)==null?void 0:V.source}}};var _,O,C;l.parameters={...l.parameters,docs:{...(_=l.parameters)==null?void 0:_.docs,source:{originalSource:`{
  render: () => <EvidenceDemo />
}`,...(C=(O=l.parameters)==null?void 0:O.docs)==null?void 0:C.source}}};var R,A,I;p.parameters={...p.parameters,docs:{...(R=p.parameters)==null?void 0:R.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <FieldDiff oldValue="Globex Renewal" newValue="Globex Renewal (updated)" />
      <FieldDiff oldValue={null} newValue="Carol Wagner" />
      <FieldDiff oldValue="draft" newValue={null} />
      <FieldDiff oldValue={LONG_VALUE} newValue="Signed" />
    </div>
}`,...(I=(A=p.parameters)==null?void 0:A.docs)==null?void 0:I.source}}};var N,T,L;u.parameters={...u.parameters,docs:{...(N=u.parameters)==null?void 0:N.docs,source:{originalSource:`{
  render: () => <StagingDemo />
}`,...(L=(T=u.parameters)==null?void 0:T.docs)==null?void 0:L.source}}};var b,M,G;m.parameters={...m.parameters,docs:{...(b=m.parameters)==null?void 0:b.docs,source:{originalSource:`{
  render: () => <ProposalDemo />
}`,...(G=(M=m.parameters)==null?void 0:M.docs)==null?void 0:G.source}}};const ae=["Signals","Provenance","Evidence","Diffs","Staging","Proposals"];export{p as Diffs,l as Evidence,m as Proposals,d as Provenance,c as Signals,u as Staging,ae as __namedExportsOrder,re as default};
