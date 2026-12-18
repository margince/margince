import{j as e}from"./iframe-DVXQIm1g.js";import{L as g}from"./index-CJk6KhXM.js";import{C as a,M as n,S as o}from"./readings-E_rdOBoH.js";import{G as f,L as j,M as b,B as y,U as w}from"./users-0Gn2_ZCb.js";import"./preload-helper-Dp1pzeXC.js";import"./createLucideIcon-su3FvNNW.js";const P={title:"Design System/Readings",parameters:{layout:"padded"},decorators:[v=>e.jsx(g,{initial:"en",children:e.jsx("div",{style:{maxWidth:480,display:"grid",gap:"var(--space-5)"},children:e.jsx(v,{})})})]},s={render:()=>e.jsxs(e.Fragment,{children:[e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"7 of 9 inputs present"}),e.jsx(n,{value:7,max:9,label:"Dossier completeness"})]}),e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"Payment behaviour — low is the bad end"}),e.jsx(n,{value:3,max:10,label:"Payment behaviour",tone:"warn"})]}),e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"Nothing measured yet"}),e.jsx(n,{value:0,max:0,label:"Coverage"})]}),e.jsxs("div",{children:[e.jsx("p",{className:"t-caption",children:"A reading with no low-is-bad end"}),e.jsx(n,{value:6,max:8,label:"Growth fit",flat:!0})]})]})},r={render:()=>e.jsxs(e.Fragment,{children:[e.jsx(o,{points:[12,9,14,11,18,7,12],label:"Days paid after due, last six months"}),e.jsx(o,{points:[8,8,8,8],label:"Unchanged over four months"})]})},i={render:()=>e.jsxs("div",{style:{display:"flex",flexWrap:"wrap",gap:"var(--space-2)"},children:[e.jsx(a,{icon:f,href:"https://glazedfrog.example",children:"glazedfrog.example"}),e.jsx(a,{icon:j,href:"https://www.linkedin.com/company/example",children:"LinkedIn"}),e.jsx(a,{icon:b,children:"London, UK"}),e.jsx(a,{icon:y,children:"Building products"}),e.jsx(a,{icon:w,children:"51–200 employees"})]})};var t,l,p;s.parameters={...s.parameters,docs:{...(t=s.parameters)==null?void 0:t.docs,source:{originalSource:`{
  render: () => <>
      <div>
        <p className="t-caption">7 of 9 inputs present</p>
        <Meter value={7} max={9} label="Dossier completeness" />
      </div>
      <div>
        <p className="t-caption">Payment behaviour — low is the bad end</p>
        <Meter value={3} max={10} label="Payment behaviour" tone="warn" />
      </div>
      <div>
        <p className="t-caption">Nothing measured yet</p>
        <Meter value={0} max={0} label="Coverage" />
      </div>
      <div>
        <p className="t-caption">A reading with no low-is-bad end</p>
        <Meter value={6} max={8} label="Growth fit" flat />
      </div>
    </>
}`,...(p=(l=s.parameters)==null?void 0:l.docs)==null?void 0:p.source}}};var d,c,m;r.parameters={...r.parameters,docs:{...(d=r.parameters)==null?void 0:d.docs,source:{originalSource:`{
  render: () => <>
      <Sparkline points={[12, 9, 14, 11, 18, 7, 12]} label="Days paid after due, last six months" />
      <Sparkline points={[8, 8, 8, 8]} label="Unchanged over four months" />
    </>
}`,...(m=(c=r.parameters)==null?void 0:c.docs)==null?void 0:m.source}}};var h,x,u;i.parameters={...i.parameters,docs:{...(h=i.parameters)==null?void 0:h.docs,source:{originalSource:`{
  render: () => <div style={{
    display: "flex",
    flexWrap: "wrap",
    gap: "var(--space-2)"
  }}>
      <Chip icon={Globe} href="https://glazedfrog.example">
        glazedfrog.example
      </Chip>
      <Chip icon={Link2} href="https://www.linkedin.com/company/example">
        LinkedIn
      </Chip>
      <Chip icon={MapPin}>London, UK</Chip>
      <Chip icon={Building2}>Building products</Chip>
      <Chip icon={Users}>51–200 employees</Chip>
    </div>
}`,...(u=(x=i.parameters)==null?void 0:x.docs)==null?void 0:u.source}}};const U=["Meters","Sparklines","Chips"];export{i as Chips,s as Meters,r as Sparklines,U as __namedExportsOrder,P as default};
