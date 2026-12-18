import{j as e,r as x}from"./iframe-DVXQIm1g.js";import{F as a,T as p,e as h}from"./atoms-Cp2L2jMD.js";import{S as f}from"./select-CNJt7t5f.js";import"./preload-helper-Dp1pzeXC.js";import"./index-D5luVhy-.js";import"./index-CxXewidS.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";import"./motion-CQ-xwcaW.js";import"./check-CWZ3LWZM.js";const N={title:"Design System/Field",component:a,parameters:{layout:"padded"}};function j(){const[l,u]=x.useState("proposal");return e.jsxs("div",{className:"form-stack",style:{maxWidth:"22rem"},children:[e.jsx(a,{label:"Deal name",children:r=>e.jsx(p,{...r,defaultValue:"Globex renewal"})}),e.jsx(a,{label:"Stage",required:!0,children:r=>e.jsx(f,{...r,options:[{value:"qualify",label:"Qualify"},{value:"proposal",label:"Proposal"},{value:"won",label:"Won"}],value:l,onChange:u})}),e.jsx(a,{label:"Note",hint:"Only the deal's followers will see this.",children:r=>e.jsx(h,{...r,rows:3,defaultValue:"Renewal terms agreed on the call."})})]})}const s={render:()=>e.jsx(j,{})},t={render:()=>e.jsx("div",{className:"form-stack",style:{maxWidth:"22rem"},children:e.jsx(a,{label:"Deal name",required:!0,children:l=>e.jsx(p,{...l})})})};var o,n,i;s.parameters={...s.parameters,docs:{...(o=s.parameters)==null?void 0:o.docs,source:{originalSource:`{
  render: () => <FieldsRow />
}`,...(i=(n=s.parameters)==null?void 0:n.docs)==null?void 0:i.source}}};var m,d,c;t.parameters={...t.parameters,docs:{...(m=t.parameters)==null?void 0:m.docs,source:{originalSource:`{
  render: () => <div className="form-stack" style={{
    maxWidth: "22rem"
  }}>
      <Field label="Deal name" required>
        {control => <TextInput {...control} />}
      </Field>
    </div>
}`,...(c=(d=t.parameters)==null?void 0:d.docs)==null?void 0:c.source}}};const T=["AForm","Required"];export{s as AForm,t as Required,T as __namedExportsOrder,N as default};
