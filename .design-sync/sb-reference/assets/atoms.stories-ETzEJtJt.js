import{j as e,r as n}from"./iframe-DVXQIm1g.js";import{A as B,a as D,B as l,b as r,C as d,i as m,h as p,E as ye,S as o,d as A,D as fe,c as R,R as E,M as Se,F as T,T as Ce,e as ke,O as Ne,g as M,K as u}from"./atoms-Cp2L2jMD.js";import{S as Be}from"./select-CNJt7t5f.js";import"./preload-helper-Dp1pzeXC.js";import"./index-D5luVhy-.js";import"./index-CxXewidS.js";import"./createLucideIcon-su3FvNNW.js";import"./chevron-right-fakIW2HT.js";import"./motion-CQ-xwcaW.js";import"./check-CWZ3LWZM.js";const Ve={title:"Design System/Atoms",parameters:{layout:"padded"}},be={display:"flex",gap:"0.75rem",alignItems:"center",flexWrap:"wrap"},i={display:"flex",flexDirection:"column",gap:"1rem"},h={render:()=>e.jsxs("div",{style:{display:"flex",gap:"0.75rem",alignItems:"center"},children:[e.jsx(r,{variant:"primary",children:"Save"}),e.jsx(r,{variant:"ghost",children:"Cancel"}),e.jsx(r,{variant:"danger",children:"Delete"}),e.jsx(r,{variant:"primary",small:!0,children:"Small"})]})},g={render:()=>e.jsxs("div",{style:{display:"flex",gap:"0.75rem",alignItems:"center"},children:[e.jsx(l,{tone:"success",children:"Active"}),e.jsx(l,{tone:"warn",children:"Pending"}),e.jsx(l,{tone:"danger",children:"Overdue"}),e.jsx(l,{tone:"ai",children:"AI"}),e.jsx(l,{tone:"accent",children:"Rep"})]})},x={render:()=>e.jsxs("div",{style:{display:"flex",gap:"0.75rem",alignItems:"center"},children:[e.jsx(D,{name:"Alice Müller"}),e.jsx(D,{name:"Bob Schmidt"}),e.jsx(D,{name:"Carol Wagner"})]})},j={render:()=>e.jsx(De,{})};function De(){const[a,t]=n.useState("proposal");return e.jsxs("div",{className:"form-stack",style:{maxWidth:"22rem"},children:[e.jsx(T,{label:"Deal name",children:s=>e.jsx(Ce,{...s,defaultValue:"Globex renewal"})}),e.jsx(T,{label:"Stage",required:!0,children:s=>e.jsx(Be,{...s,options:[{value:"qualify",label:"Qualify"},{value:"proposal",label:"Proposal"},{value:"won",label:"Won"}],value:a,onChange:t})}),e.jsx(T,{label:"Note",hint:"Only the deal's followers will see this.",children:s=>e.jsx(ke,{...s,rows:3,defaultValue:"Renewal terms agreed on the call."})})]})}const v={render:()=>e.jsxs("div",{className:"form-stack",style:{maxWidth:"22rem"},children:[e.jsx(R,{label:"Replace the existing link",defaultChecked:!0}),e.jsx(R,{label:"Include archived records"}),e.jsx(R,{label:"Notify the deal owner",disabled:!0}),e.jsxs("fieldset",{className:"field-multiselect",children:[e.jsx("legend",{className:"t-label",children:"Target"}),e.jsx(E,{name:"quota-side",label:"Owner",defaultChecked:!0}),e.jsx(E,{name:"quota-side",label:"Team"})]})]})},y={render:()=>e.jsxs("div",{style:i,children:[e.jsx(d,{children:e.jsx("p",{className:"t-small",children:"The standing surface: a card carries a section of a record."})}),e.jsx(d,{inset:!0,children:e.jsx("p",{className:"t-small",children:"The inset variant sits inside another surface, so it recedes instead of stacking a second raised edge on the first."})}),e.jsx(d,{title:"Passports",sub:"Credentials you minted for an agent. Every call re-authenticates, so a revoked passport stops working mid-session.",actions:e.jsx(r,{small:!0,children:"Mint"}),children:e.jsx("p",{className:"t-small",children:"The header comes from props: title over description across the full width, actions beside the pair."})}),e.jsxs("div",{style:{display:"grid",gridTemplateColumns:"repeat(auto-fit, minmax(13rem, 1fr))",gap:"0.75rem"},children:[e.jsx(m,{label:"Account",value:"Customer",detail:"Renewal · Reseller"}),e.jsx(m,{label:"Engagement",value:"Cooling",tone:"warn",detail:"Last inbound 12 Jun · last outbound 3 Jul"}),e.jsx(m,{label:"Commercial",value:"4 open deals",tone:"danger",detail:"2 stalled for over 30 days"}),e.jsx(m,{label:"Owner",value:"Carol Wagner"})]})]})},f={render:()=>e.jsxs("div",{style:i,children:[e.jsx(d,{children:e.jsxs("div",{style:{display:"flex",flexDirection:"column",gap:"0.6rem"},children:[e.jsx(p,{width:"40%",height:18}),e.jsx(p,{width:"100%"}),e.jsx(p,{width:"86%"}),e.jsx(p,{width:140,height:10})]})}),e.jsx(ye,{children:"No deals match these filters yet."})]})},b={render:()=>e.jsxs("div",{style:i,children:[e.jsx(o,{title:"Pipeline"}),e.jsx(o,{title:"Pipeline",sub:"Six open deals · 1.2M weighted"}),e.jsx(o,{title:"Reporting currency",sub:"Every aggregate on this installation converts to it at the day's rate, and the rate that was used stays on the figure.",actions:e.jsx(r,{small:!0,children:"Change"})}),e.jsxs(d,{children:[e.jsx(o,{title:"Contacts",sub:"Three people at this company"}),e.jsx("p",{className:"t-small",children:"Carol Wagner · Bob Schmidt · Alice Müller"})]}),e.jsx(A,{summary:"Matching rules",children:e.jsx("p",{className:"t-small",children:"Closed by default: the reader pays one line for a surface they rarely open."})}),e.jsx(A,{summary:"Import log",open:!0,children:e.jsx("p",{className:"t-small",children:"Forced open for a state the reader must not miss — a run in progress, or a result that just arrived."})})]})},Re=["month","quarter","year"],Te={month:"Month",quarter:"Quarter",year:"Year"},Ae=["owner","team"],Ee={owner:"Owner",team:"Team"};function Me(){const[a,t]=n.useState("quarter"),[s,c]=n.useState("owner");return e.jsxs("div",{style:i,children:[e.jsxs("div",{style:{...be,justifyContent:"space-between"},children:[e.jsx(M,{options:Re,value:a,onChange:t,labels:Te,label:"Reporting range"}),e.jsxs("span",{className:"t-caption",children:["Press ",e.jsx(u,{children:"/"})," to search, ",e.jsx(u,{children:"Ctrl"})," ",e.jsx(u,{children:"K"})," for the command bar, ",e.jsx(u,{children:"Esc"})," to close."]})]}),e.jsx(M,{options:Ae,value:s,onChange:c,labels:Ee,label:"Quota target"})]})}const w={render:()=>e.jsx(Me,{})},Oe=[{id:"dl_1",name:"Globex renewal",stage:"Proposal",weighted:"48,000 EUR"},{id:"dl_2",name:"Initech platform",stage:"Qualify",weighted:"12,500 EUR"},{id:"dl_3",name:"Umbrella expansion",stage:"Negotiation",weighted:"156,000 EUR"}],we=[{key:"name",header:"Deal",render:a=>a.name},{key:"stage",header:"Stage",render:a=>e.jsx(l,{tone:"accent",children:a.stage})},{key:"weighted",header:"Weighted",render:a=>e.jsx("span",{className:"t-mono",children:a.weighted})}];function Ie(){const[a,t]=n.useState(null);return e.jsxs("div",{style:i,children:[e.jsx(fe,{columns:we,rows:Oe,rowKey:s=>s.id,onRowClick:t}),e.jsx("span",{className:"t-caption",children:a?`Row opened: ${a.name}`:"Click a row — onRowClick is what makes it a link."})]})}const S={render:()=>e.jsxs("div",{style:i,children:[e.jsx(Ie,{}),e.jsx(o,{title:"No rows",sub:"The same table with rows={[]}"}),e.jsx(fe,{columns:we,rows:[],rowKey:a=>a.id}),e.jsx(ye,{children:"No deals in this pipeline yet."})]})},C={render:()=>e.jsxs("div",{style:be,children:[e.jsx(B,{pct:113,band:"met",caption:"attained"}),e.jsx(B,{pct:72,band:"accent",caption:"attained"}),e.jsx(B,{pct:41,band:"behind",caption:"attained"})]})};function Pe(){const[a,t]=n.useState(!0),s=n.useId();return e.jsxs(e.Fragment,{children:[e.jsx(r,{variant:"primary",onClick:()=>t(!0),children:"Open the dialog"}),e.jsxs(Se,{open:a,onClose:()=>t(!1),labelledBy:s,children:[e.jsx("h2",{id:s,className:"t-h2",style:{marginBottom:"var(--space-3)"},children:"Merge these companies?"}),e.jsx("p",{className:"t-small",children:"Globex GmbH keeps its record; the duplicate's activities, deals and people move onto it. This cannot be undone."}),e.jsxs("div",{className:"actions",children:[e.jsx(r,{onClick:()=>t(!1),children:"Cancel"}),e.jsx(r,{variant:"danger",onClick:()=>t(!1),children:"Merge"})]})]})]})}const k={render:()=>e.jsx(Pe,{})};function We(){const a=n.useRef(null),t=n.useRef(!1);return n.useEffect(()=>{var s,c;t.current||(t.current=!0,(c=(s=a.current)==null?void 0:s.querySelector(".overflow-menu-trigger"))==null||c.click())},[]),e.jsx("div",{ref:a,style:{display:"flex",justifyContent:"flex-end",alignItems:"flex-start",minHeight:"14rem"},children:e.jsxs(Ne,{label:"More actions",children:[e.jsx(r,{children:"Merge with…"}),e.jsx(r,{children:"Export"}),e.jsx(r,{variant:"danger",children:"Archive"})]})})}const N={render:()=>e.jsx(We,{})};var O,I,P;h.parameters={...h.parameters,docs:{...(O=h.parameters)==null?void 0:O.docs,source:{originalSource:`{
  render: () => <div style={{
    display: "flex",
    gap: "0.75rem",
    alignItems: "center"
  }}>
      <Button variant="primary">Save</Button>
      <Button variant="ghost">Cancel</Button>
      <Button variant="danger">Delete</Button>
      <Button variant="primary" small>
        Small
      </Button>
    </div>
}`,...(P=(I=h.parameters)==null?void 0:I.docs)==null?void 0:P.source}}};var W,q,L;g.parameters={...g.parameters,docs:{...(W=g.parameters)==null?void 0:W.docs,source:{originalSource:`{
  render: () => <div style={{
    display: "flex",
    gap: "0.75rem",
    alignItems: "center"
  }}>
      <Badge tone="success">Active</Badge>
      <Badge tone="warn">Pending</Badge>
      <Badge tone="danger">Overdue</Badge>
      <Badge tone="ai">AI</Badge>
      <Badge tone="accent">Rep</Badge>
    </div>
}`,...(L=(q=g.parameters)==null?void 0:q.docs)==null?void 0:L.source}}};var _,F,H;x.parameters={...x.parameters,docs:{...(_=x.parameters)==null?void 0:_.docs,source:{originalSource:`{
  render: () => <div style={{
    display: "flex",
    gap: "0.75rem",
    alignItems: "center"
  }}>
      <Avatar name="Alice Müller" />
      <Avatar name="Bob Schmidt" />
      <Avatar name="Carol Wagner" />
    </div>
}`,...(H=(F=x.parameters)==null?void 0:F.docs)==null?void 0:H.source}}};var G,K,U;j.parameters={...j.parameters,docs:{...(G=j.parameters)==null?void 0:G.docs,source:{originalSource:`{
  render: () => <FieldsRow />
}`,...(U=(K=j.parameters)==null?void 0:K.docs)==null?void 0:U.source}}};var J,Q,V;v.parameters={...v.parameters,docs:{...(J=v.parameters)==null?void 0:J.docs,source:{originalSource:`{
  render: () => <div className="form-stack" style={{
    maxWidth: "22rem"
  }}>
      <Checkbox label="Replace the existing link" defaultChecked />
      <Checkbox label="Include archived records" />
      <Checkbox label="Notify the deal owner" disabled />
      <fieldset className="field-multiselect">
        <legend className="t-label">Target</legend>
        <Radio name="quota-side" label="Owner" defaultChecked />
        <Radio name="quota-side" label="Team" />
      </fieldset>
    </div>
}`,...(V=(Q=v.parameters)==null?void 0:Q.docs)==null?void 0:V.source}}};var Y,$,z;y.parameters={...y.parameters,docs:{...(Y=y.parameters)==null?void 0:Y.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <Card>
        <p className="t-small">
          The standing surface: a card carries a section of a record.
        </p>
      </Card>
      <Card inset>
        <p className="t-small">
          The inset variant sits inside another surface, so it recedes instead
          of stacking a second raised edge on the first.
        </p>
      </Card>
      <Card title="Passports" sub="Credentials you minted for an agent. Every call re-authenticates, so a revoked passport stops working mid-session." actions={<Button small>Mint</Button>}>
        <p className="t-small">
          The header comes from props: title over description across the full
          width, actions beside the pair.
        </p>
      </Card>
      <div style={{
      display: "grid",
      gridTemplateColumns: "repeat(auto-fit, minmax(13rem, 1fr))",
      gap: "0.75rem"
    }}>
        <StatCard label="Account" value="Customer" detail="Renewal · Reseller" />
        <StatCard label="Engagement" value="Cooling" tone="warn" detail="Last inbound 12 Jun · last outbound 3 Jul" />
        <StatCard label="Commercial" value="4 open deals" tone="danger" detail="2 stalled for over 30 days" />
        <StatCard label="Owner" value="Carol Wagner" />
      </div>
    </div>
}`,...(z=($=y.parameters)==null?void 0:$.docs)==null?void 0:z.source}}};var X,Z,ee;f.parameters={...f.parameters,docs:{...(X=f.parameters)==null?void 0:X.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <Card>
        <div style={{
        display: "flex",
        flexDirection: "column",
        gap: "0.6rem"
      }}>
          <Skeleton width="40%" height={18} />
          <Skeleton width="100%" />
          <Skeleton width="86%" />
          <Skeleton width={140} height={10} />
        </div>
      </Card>
      <EmptyState>No deals match these filters yet.</EmptyState>
    </div>
}`,...(ee=(Z=f.parameters)==null?void 0:Z.docs)==null?void 0:ee.source}}};var ae,se,te;b.parameters={...b.parameters,docs:{...(ae=b.parameters)==null?void 0:ae.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <SectionHeader title="Pipeline" />
      <SectionHeader title="Pipeline" sub="Six open deals · 1.2M weighted" />
      {/* The description is a line of its own, so length is a reading matter
          rather than a layout one — beside the title this sentence used to push
          the heading around and then run out of room. */}
      <SectionHeader title="Reporting currency" sub="Every aggregate on this installation converts to it at the day's rate, and the rate that was used stays on the figure." actions={<Button small>Change</Button>} />
      <Card>
        {/* As the card's first child, which is the pairing atoms.css styles.
            Equivalent to passing title/sub to Card — that is what it renders. */}
        <SectionHeader title="Contacts" sub="Three people at this company" />
        <p className="t-small">Carol Wagner · Bob Schmidt · Alice Müller</p>
      </Card>
      <Disclosure summary="Matching rules">
        <p className="t-small">
          Closed by default: the reader pays one line for a surface they rarely
          open.
        </p>
      </Disclosure>
      <Disclosure summary="Import log" open>
        <p className="t-small">
          Forced open for a state the reader must not miss — a run in progress,
          or a result that just arrived.
        </p>
      </Disclosure>
    </div>
}`,...(te=(se=b.parameters)==null?void 0:se.docs)==null?void 0:te.source}}};var re,ne,le;w.parameters={...w.parameters,docs:{...(re=w.parameters)==null?void 0:re.docs,source:{originalSource:`{
  render: () => <ToolbarDemo />
}`,...(le=(ne=w.parameters)==null?void 0:ne.docs)==null?void 0:le.source}}};var ie,oe,de;S.parameters={...S.parameters,docs:{...(ie=S.parameters)==null?void 0:ie.docs,source:{originalSource:`{
  render: () => <div style={stack}>
      <DealTableDemo />
      <SectionHeader title="No rows" sub="The same table with rows={[]}" />
      <DataTable columns={DEAL_COLUMNS} rows={[]} rowKey={deal => deal.id} />
      <EmptyState>No deals in this pipeline yet.</EmptyState>
    </div>
}`,...(de=(oe=S.parameters)==null?void 0:oe.docs)==null?void 0:de.source}}};var ce,me,pe;C.parameters={...C.parameters,docs:{...(ce=C.parameters)==null?void 0:ce.docs,source:{originalSource:`{
  render: () => <div style={row}>
      <AttainmentRing pct={113} band="met" caption="attained" />
      <AttainmentRing pct={72} band="accent" caption="attained" />
      <AttainmentRing pct={41} band="behind" caption="attained" />
    </div>
}`,...(pe=(me=C.parameters)==null?void 0:me.docs)==null?void 0:pe.source}}};var ue,he,ge;k.parameters={...k.parameters,docs:{...(ue=k.parameters)==null?void 0:ue.docs,source:{originalSource:`{
  render: () => <ModalDemo />
}`,...(ge=(he=k.parameters)==null?void 0:he.docs)==null?void 0:ge.source}}};var xe,je,ve;N.parameters={...N.parameters,docs:{...(xe=N.parameters)==null?void 0:xe.docs,source:{originalSource:`{
  render: () => <OverflowMenuDemo />
}`,...(ve=(je=N.parameters)==null?void 0:je.docs)==null?void 0:ve.source}}};const Ye=["Buttons","Badges","Avatars","Fields","Toggles","Cards","Placeholders","Sections","Toolbar","Tables","Attainment","Dialog","Overflow"];export{C as Attainment,x as Avatars,g as Badges,h as Buttons,y as Cards,k as Dialog,j as Fields,N as Overflow,f as Placeholders,b as Sections,S as Tables,v as Toggles,w as Toolbar,Ye as __namedExportsOrder,Ve as default};
