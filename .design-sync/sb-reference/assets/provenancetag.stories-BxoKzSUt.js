import{j as n}from"./iframe-DVXQIm1g.js";import{L as d}from"./index-CJk6KhXM.js";import{P as e}from"./trust-BzEdl8ih.js";import"./preload-helper-Dp1pzeXC.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";const x={title:"Design System/ProvenanceTag",component:e,parameters:{layout:"padded"},decorators:[r=>n.jsx(d,{initial:"en",children:n.jsx(r,{})})]},c={usr_7f2:"Carol Wagner"},l={display:"flex",flexDirection:"column",gap:"1rem"},s={display:"flex",gap:"1rem",alignItems:"center",flexWrap:"wrap"},a={render:()=>n.jsxs("div",{style:l,children:[n.jsx("div",{style:s,children:n.jsx(e,{provenance:{kind:"agent",agent:"capture"}})}),n.jsx("div",{style:s,children:n.jsx(e,{provenance:{kind:"connector",connector:"gmail"}})}),n.jsxs("div",{style:s,children:[n.jsx(e,{provenance:{kind:"human",self:!0}}),n.jsx(e,{provenance:{kind:"human",self:!1,userId:"usr_7f2"},renderUser:r=>n.jsx("strong",{children:c[r]??r})}),n.jsx(e,{provenance:{kind:"human",self:!1,userId:"usr_7f2"}})]}),n.jsx("div",{style:s,children:n.jsx(e,{provenance:{kind:"unknown"}})})]})};var o,t,i;a.parameters={...a.parameters,docs:{...(o=a.parameters)==null?void 0:o.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <div style={row}>
        <ProvenanceTag provenance={{
        kind: "agent",
        agent: "capture"
      }} />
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
}`,...(i=(t=a.parameters)==null?void 0:t.docs)==null?void 0:i.source}}};const h=["EveryKind"];export{a as EveryKind,h as __namedExportsOrder,x as default};
