import{j as a,r as h}from"./iframe-DVXQIm1g.js";import{D as r,S as x,E as u,B as g}from"./atoms-Cp2L2jMD.js";import"./preload-helper-Dp1pzeXC.js";import"./index-D5luVhy-.js";import"./index-CxXewidS.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";const k={title:"Design System/DataTable",component:r,parameters:{layout:"padded"}},y=[{id:"dl_1",name:"Globex renewal",stage:"Proposal",weighted:"48,000 EUR"},{id:"dl_2",name:"Initech platform",stage:"Qualify",weighted:"12,500 EUR"},{id:"dl_3",name:"Umbrella expansion",stage:"Negotiation",weighted:"156,000 EUR"}],c=[{key:"name",header:"Deal",render:e=>e.name},{key:"stage",header:"Stage",render:e=>a.jsx(g,{tone:"accent",children:e.stage})},{key:"weighted",header:"Weighted",render:e=>a.jsx("span",{className:"t-mono",children:e.weighted})}];function D(){const[e,p]=h.useState(null);return a.jsxs("div",{style:{display:"flex",flexDirection:"column",gap:"1rem"},children:[a.jsx(r,{columns:c,rows:y,rowKey:w=>w.id,onRowClick:p}),a.jsx("span",{className:"t-caption",children:e?`Row opened: ${e.name}`:"Click a row — onRowClick is what makes it a link."})]})}const t={render:()=>a.jsx(D,{})},s={render:()=>a.jsxs("div",{style:{display:"flex",flexDirection:"column",gap:"1rem"},children:[a.jsx(x,{title:"No rows",sub:"The same table with rows={[]}"}),a.jsx(r,{columns:c,rows:[],rowKey:e=>e.id}),a.jsx(u,{children:"No deals in this pipeline yet."})]})};var o,n,i;t.parameters={...t.parameters,docs:{...(o=t.parameters)==null?void 0:o.docs,source:{originalSource:`{
  render: () => <DealTableDemo />
}`,...(i=(n=t.parameters)==null?void 0:n.docs)==null?void 0:i.source}}};var l,d,m;s.parameters={...s.parameters,docs:{...(l=s.parameters)==null?void 0:l.docs,source:{originalSource:`{
  render: () => <div style={{
    display: "flex",
    flexDirection: "column",
    gap: "1rem"
  }}>
      <SectionHeader title="No rows" sub="The same table with rows={[]}" />
      <DataTable columns={DEAL_COLUMNS} rows={[]} rowKey={deal => deal.id} />
      <EmptyState>No deals in this pipeline yet.</EmptyState>
    </div>
}`,...(m=(d=s.parameters)==null?void 0:d.docs)==null?void 0:m.source}}};const _=["WithRows","NoRows"];export{s as NoRows,t as WithRows,_ as __namedExportsOrder,k as default};
