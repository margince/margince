import{r as c,j as e}from"./iframe-DVXQIm1g.js";import{u as S,L as W}from"./index-CJk6KhXM.js";import{P as B}from"./trust-BzEdl8ih.js";import"./preload-helper-Dp1pzeXC.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";let i=null;function L({value:a,source:n,onOpenHistory:v,historyLabel:P}){const d=S(),[r,s]=c.useState(!1),g=c.useId(),u=c.useRef(null),h=c.useRef(null);return c.useEffect(()=>{if(!r)return;const t=()=>s(!1);return i==null||i(),i=t,()=>{i===t&&(i=null)}},[r]),c.useEffect(()=>{if(!r)return;const t=f=>{var o;f.key==="Escape"&&(s(!1),(o=u.current)==null||o.focus())},x=f=>{var b,k;const o=f.target;if(!(o instanceof Node)){s(!1);return}!((b=h.current)!=null&&b.contains(o))&&!((k=u.current)!=null&&k.contains(o))&&s(!1)};return globalThis.addEventListener("keydown",t),globalThis.addEventListener("mousedown",x),()=>{globalThis.removeEventListener("keydown",t),globalThis.removeEventListener("mousedown",x)}},[r]),n?e.jsxs("span",{className:"evmark",children:[e.jsx("button",{ref:u,type:"button",className:"evmark-trigger","aria-expanded":r,"aria-controls":r?g:void 0,"aria-label":d("evidence.explain",{value:a}),onClick:()=>s(t=>!t),children:a}),r&&e.jsxs("section",{ref:h,id:g,className:"evmark-panel","aria-label":d("evidence.explain",{value:a}),children:[e.jsxs("p",{className:"evmark-row",children:[e.jsx(B,{provenance:n.provenance}),n.confidence&&e.jsx("span",{className:"evmark-confidence",children:d(`confidence.${n.confidence}`)})]}),n.snippet&&e.jsx("blockquote",{className:"evmark-snippet",children:n.snippet}),n.sourceUrl&&e.jsx("p",{className:"evmark-source t-mono",children:n.sourceUrl}),n.at&&e.jsx("p",{className:"evmark-at",children:n.at}),v&&e.jsx("button",{type:"button",className:"btn btn-ghost btn-sm",onClick:()=>{s(!1),v()},children:P??d("evidence.fullHistory")})]})]}):e.jsx("span",{children:a})}L.__docgenInfo={description:"",methods:[],displayName:"EvidenceMark"};const H={title:"Design System/EvidenceMark",component:L,parameters:{layout:"padded"},decorators:[a=>e.jsx(W,{initial:"en",children:e.jsx("div",{style:{maxWidth:420,display:"grid",gap:"var(--space-4)"},children:e.jsx(a,{})})})]},l={args:{value:"Fleet retrofits without downtime",source:{provenance:{kind:"agent",agent:"capture"},confidence:"high",snippet:"We retrofit fleets without downtime",sourceUrl:"https://brandt.example",at:"1 Jul 2026"}}},m={args:{value:"dana@brandt.example",source:{provenance:{kind:"connector",connector:"gmail"},confidence:"med",at:"10 Jul 2026"}}},p={args:{value:"Brandt Automotive GmbH",source:void 0}};var j,y,w;l.parameters={...l.parameters,docs:{...(j=l.parameters)==null?void 0:j.docs,source:{originalSource:`{
  args: {
    value: "Fleet retrofits without downtime",
    source: {
      provenance: {
        kind: "agent",
        agent: "capture"
      },
      confidence: "high",
      snippet: "We retrofit fleets without downtime",
      sourceUrl: "https://brandt.example",
      at: "1 Jul 2026"
    }
  }
}`,...(w=(y=l.parameters)==null?void 0:y.docs)==null?void 0:w.source}}};var E,N,T;m.parameters={...m.parameters,docs:{...(E=m.parameters)==null?void 0:E.docs,source:{originalSource:`{
  args: {
    value: "dana@brandt.example",
    source: {
      provenance: {
        kind: "connector",
        connector: "gmail"
      },
      confidence: "med",
      at: "10 Jul 2026"
    }
  }
}`,...(T=(N=m.parameters)==null?void 0:N.docs)==null?void 0:T.source}}};var R,A,F;p.parameters={...p.parameters,docs:{...(R=p.parameters)==null?void 0:R.docs,source:{originalSource:`{
  args: {
    value: "Brandt Automotive GmbH",
    source: undefined
  }
}`,...(F=(A=p.parameters)==null?void 0:A.docs)==null?void 0:F.source}}};const M=["ReadFromTheWeb","FromAConnector","TypedByAPerson"];export{m as FromAConnector,l as ReadFromTheWeb,p as TypedByAPerson,M as __namedExportsOrder,H as default};
