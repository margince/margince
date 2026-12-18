import{j as e,r as n}from"./iframe-DVXQIm1g.js";import{u as W,L as z}from"./index-CJk6KhXM.js";import{T as J}from"./atoms-Cp2L2jMD.js";import{C as U,S as X}from"./select-CNJt7t5f.js";import"./preload-helper-Dp1pzeXC.js";import"./index-D5luVhy-.js";import"./index-CxXewidS.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";import"./motion-CQ-xwcaW.js";import"./check-CWZ3LWZM.js";function C({children:i}){return e.jsx("div",{className:"fieldgrid",children:i})}function r({label:i,children:l}){return e.jsxs(e.Fragment,{children:[e.jsx("span",{className:"fieldgrid-label",children:i}),e.jsx("span",{className:"fieldgrid-value",children:l})]})}C.__docgenInfo={description:"",methods:[],displayName:"FieldGrid"};r.__docgenInfo={description:"",methods:[],displayName:"FieldRow"};function M({label:i,hideLabel:l,value:u,options:N,canEdit:g,readOnlyReason:E,render:F,onSave:b}){const j=W(),[o,m]=n.useState(!1),[x,p]=n.useState(null),[v,f]=n.useState(!1),[d,t]=n.useState(null),w=n.useRef(null),y=n.useRef(null),c=n.useRef(!1),s=n.useId(),h=n.useId(),D=()=>{m(!1),p(null),t(null)},G=()=>{c.current=!0,D()};if(n.useEffect(()=>{var a;!o&&c.current&&(c.current=!1,(a=y.current)==null||a.focus())},[o]),!g||!o)return e.jsxs("span",{children:[!l&&e.jsxs(e.Fragment,{children:[i,": "]}),g?e.jsxs("button",{ref:y,type:"button",className:"inline-editable inline-editable-choice","aria-label":j("inlineChoice.change",{field:i}),title:j("inlineChoice.change",{field:i}),onClick:()=>{p(u),t(null),m(!0)},children:[F(u),e.jsx(U,{className:"inline-editable-caret",size:12,"aria-hidden":"true"})]}):e.jsx("span",{title:E,children:F(u)})]});const P=x??u,Q=async a=>{if(a===u){c.current=!0,m(!1);return}f(!0),t(null);try{await b(a),c.current=!0,m(!1)}catch(A){t(A instanceof Error?A.message:String(A))}finally{f(!1)}};return e.jsxs("span",{ref:w,onKeyDown:a=>{a.key==="Escape"&&G()},children:[e.jsxs("label",{className:l?"sr-only":void 0,htmlFor:s,children:[i,!l&&": "]}),e.jsx(X,{id:s,value:P,options:N,disabled:v,"aria-invalid":d?!0:void 0,"aria-describedby":d?h:void 0,openOnMount:!0,onCancel:G,onLeave:D,onChange:a=>{p(a),Q(a)}}),d&&e.jsx("span",{id:h,role:"alert",className:"form-error",children:d})]})}function H({label:i,value:l,placeholder:u,maxLength:N,canEdit:g,readOnlyReason:E,onSave:F}){const b=W(),[j,o]=n.useState(!1),[m,x]=n.useState(l),[p,v]=n.useState(!1),[f,d]=n.useState(null),t=n.useRef(!1),w=n.useId(),y=n.useId();if(!g||!j){const s=l||u;return g?e.jsx("button",{type:"button",className:"inline-editable","data-empty":l?void 0:"true","aria-label":b("inlineChoice.change",{field:i}),title:b("inlineChoice.change",{field:i}),onClick:()=>{x(l),d(null),t.current=!1,o(!0)},children:s}):e.jsx("span",{className:"inlinetext",title:E,children:l||b("field.unset")})}const c=async()=>{if(p)return;const s=m.trim();if(s===l){o(!1);return}v(!0),d(null);try{await F(s),o(!1)}catch(h){d(h instanceof Error?h.message:String(h))}finally{v(!1)}};return e.jsxs("span",{className:"inlinetext-edit",children:[e.jsx("label",{className:"sr-only",htmlFor:w,children:i}),e.jsx(J,{id:w,value:m,maxLength:N,disabled:p,"aria-invalid":f?!0:void 0,"aria-describedby":f?y:void 0,onChange:s=>x(s.target.value),onKeyDown:s=>{s.key==="Enter"&&(s.preventDefault(),c()),s.key==="Escape"&&(t.current=!0,x(l),o(!1))},onBlur:()=>{if(t.current){t.current=!1;return}c()}}),f&&e.jsx("span",{id:y,role:"alert",className:"form-error",children:f})]})}M.__docgenInfo={description:"",methods:[],displayName:"InlineChoice"};H.__docgenInfo={description:"",methods:[],displayName:"InlineText"};const oe={title:"Design System/FieldGrid",parameters:{layout:"padded"},decorators:[i=>e.jsx(z,{initial:"en",children:e.jsx("div",{style:{maxWidth:360},children:e.jsx(i,{})})})]},R={render:()=>e.jsxs(C,{children:[e.jsx(r,{label:"Segment",children:"Diagnostics"}),e.jsx(r,{label:"Region",children:"Benelux"}),e.jsx(r,{label:"Description",children:e.jsx(H,{label:"Description",value:"A short note on the account.",placeholder:"Add a description",canEdit:!0,onSave:async()=>{}})}),e.jsx(r,{label:"Stage",children:e.jsx(M,{label:"Stage",hideLabel:!0,value:"qualified",options:[{value:"qualified",label:"Qualified"},{value:"negotiating",label:"Negotiating"},{value:"closed",label:"Closed"}],canEdit:!0,render:i=>i,onSave:async()=>{}})})]})},S={render:()=>e.jsxs(C,{children:[e.jsx(r,{label:"Legal name",children:"Brandt Automotive GmbH"}),e.jsx(r,{label:"Account lifecycle",children:"Customer"}),e.jsx(r,{label:"Owner",children:"Mira Voss"}),e.jsx(r,{label:"Domain",children:"brandt.example"})]})},I={render:()=>e.jsxs(C,{children:[e.jsx(r,{label:"Address",children:"Building 4, Industriestraße 118, 51063 Köln, Germany"}),e.jsx(r,{label:"Industry",children:"Automotive"})]})};var _,O,L;R.parameters={...R.parameters,docs:{...(_=R.parameters)==null?void 0:_.docs,source:{originalSource:`{
  render: () => <FieldGrid>
      <FieldRow label="Segment">Diagnostics</FieldRow>
      <FieldRow label="Region">Benelux</FieldRow>
      {/* InlineText draws no visible label of its own (its \`label\` prop is
          screen-reader- and aria-only), so FieldRow's label is the only one
          on screen here. */}
      <FieldRow label="Description">
        <InlineText label="Description" value="A short note on the account." placeholder="Add a description" canEdit onSave={async () => {}} />
      </FieldRow>
      {/* InlineChoice draws its OWN "label: value" inline, closed or open —
          \`hideLabel\` suppresses that visible half so FieldRow's own label is
          the only one on screen, and the value still sits in the grid's
          shared value column rather than escaping it. */}
      <FieldRow label="Stage">
        <InlineChoice label="Stage" hideLabel value="qualified" options={[{
        value: "qualified",
        label: "Qualified"
      }, {
        value: "negotiating",
        label: "Negotiating"
      }, {
        value: "closed",
        label: "Closed"
      }]} canEdit render={value => value} onSave={async () => {}} />
      </FieldRow>
    </FieldGrid>
}`,...(L=(O=R.parameters)==null?void 0:O.docs)==null?void 0:L.source}}};var B,T,k;S.parameters={...S.parameters,docs:{...(B=S.parameters)==null?void 0:B.docs,source:{originalSource:`{
  render: () => <FieldGrid>
      <FieldRow label="Legal name">Brandt Automotive GmbH</FieldRow>
      <FieldRow label="Account lifecycle">Customer</FieldRow>
      <FieldRow label="Owner">Mira Voss</FieldRow>
      <FieldRow label="Domain">brandt.example</FieldRow>
    </FieldGrid>
}`,...(k=(T=S.parameters)==null?void 0:T.docs)==null?void 0:k.source}}};var q,K,V;I.parameters={...I.parameters,docs:{...(q=I.parameters)==null?void 0:q.docs,source:{originalSource:`{
  render: () => <FieldGrid>
      <FieldRow label="Address">
        Building 4, Industriestraße 118, 51063 Köln, Germany
      </FieldRow>
      <FieldRow label="Industry">Automotive</FieldRow>
    </FieldGrid>
}`,...(V=(K=I.parameters)==null?void 0:K.docs)==null?void 0:V.source}}};const de=["ReadOnlyAndEditable","ReadOnly","LongValueWraps"];export{I as LongValueWraps,S as ReadOnly,R as ReadOnlyAndEditable,de as __namedExportsOrder,oe as default};
