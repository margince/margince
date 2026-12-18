import{j as e}from"./iframe-DVXQIm1g.js";import{b as v,B as S}from"./atoms-Cp2L2jMD.js";import"./preload-helper-Dp1pzeXC.js";import"./index-D5luVhy-.js";import"./index-CxXewidS.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";function f({title:n,titleAction:a,footer:d,children:R,className:A}){return e.jsxs("section",{className:["panel",A??""].filter(Boolean).join(" "),children:[n&&e.jsxs("header",{className:"panel-head",children:[e.jsx("h2",{children:n}),a]}),R,d&&e.jsx("footer",{className:"panel-foot",children:d})]})}function i({children:n,className:a}){return e.jsx("div",{className:["panel-body",a??""].filter(Boolean).join(" "),children:n})}function o({children:n,className:a}){return e.jsx("div",{className:["panel-row",a??""].filter(Boolean).join(" "),children:n})}f.__docgenInfo={description:"",methods:[],displayName:"Panel"};i.__docgenInfo={description:"",methods:[],displayName:"PanelBody"};o.__docgenInfo={description:"",methods:[],displayName:"PanelRow"};const I={title:"Design System/Panel",component:f,parameters:{layout:"padded"},decorators:[n=>e.jsx("div",{style:{maxWidth:420},children:e.jsx(n,{})})]},r={args:{title:"Overview",children:e.jsx(i,{children:e.jsx("p",{children:"A short paragraph of read-only prose, padded to the panel edge."})})}},t={args:{title:"Open items",titleAction:e.jsx(S,{tone:"accent",children:"3"}),children:e.jsxs(e.Fragment,{children:[e.jsx(o,{children:"First row"}),e.jsx(o,{children:"Second row"}),e.jsx(o,{children:"Third row"})]})}},s={args:{title:"Recent activity",children:e.jsxs(e.Fragment,{children:[e.jsx(o,{children:"Alpha note logged"}),e.jsx(o,{children:"Beta call completed"})]}),footer:e.jsxs(e.Fragment,{children:[e.jsx("span",{children:"Two of six shown"}),e.jsx(v,{small:!0,children:"See all"})]})}},l={args:{children:e.jsx(i,{children:e.jsx("p",{children:"A panel with no header at all — the body alone."})})}};var c,p,h;r.parameters={...r.parameters,docs:{...(c=r.parameters)==null?void 0:c.docs,source:{originalSource:`{
  args: {
    title: "Overview",
    children: <PanelBody>
        <p>A short paragraph of read-only prose, padded to the panel edge.</p>
      </PanelBody>
  }
}`,...(h=(p=r.parameters)==null?void 0:p.docs)==null?void 0:h.source}}};var m,g,x;t.parameters={...t.parameters,docs:{...(m=t.parameters)==null?void 0:m.docs,source:{originalSource:`{
  args: {
    title: "Open items",
    titleAction: <Badge tone="accent">3</Badge>,
    children: <>
        <PanelRow>First row</PanelRow>
        <PanelRow>Second row</PanelRow>
        <PanelRow>Third row</PanelRow>
      </>
  }
}`,...(x=(g=t.parameters)==null?void 0:g.docs)==null?void 0:x.source}}};var j,w,u;s.parameters={...s.parameters,docs:{...(j=s.parameters)==null?void 0:j.docs,source:{originalSource:`{
  args: {
    title: "Recent activity",
    children: <>
        <PanelRow>Alpha note logged</PanelRow>
        <PanelRow>Beta call completed</PanelRow>
      </>,
    footer: <>
        <span>Two of six shown</span>
        <Button small>See all</Button>
      </>
  }
}`,...(u=(w=s.parameters)==null?void 0:w.docs)==null?void 0:u.source}}};var y,P,B;l.parameters={...l.parameters,docs:{...(y=l.parameters)==null?void 0:y.docs,source:{originalSource:`{
  args: {
    children: <PanelBody>
        <p>A panel with no header at all — the body alone.</p>
      </PanelBody>
  }
}`,...(B=(P=l.parameters)==null?void 0:P.docs)==null?void 0:B.source}}};const E=["WithBody","WithTitleAction","WithFooter","Untitled"];export{l as Untitled,r as WithBody,s as WithFooter,t as WithTitleAction,E as __namedExportsOrder,I as default};
