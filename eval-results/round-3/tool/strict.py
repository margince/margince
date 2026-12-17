import json,re,os,collections
def final(p):
    out=None
    for b in re.split(r'^== ',open(p).read(),flags=re.M)[1:]:
        h,x=b.split('\n',1)
        if not h.startswith('candidate'): continue
        try: j=json.JSONDecoder().raw_decode(x.strip())[0]
        except Exception: continue
        if isinstance(j,str):
            try: j=json.loads(j)
            except Exception: continue
        j=j.get('final',j)
        if isinstance(j,dict) and 'decisions' in j: out=j
    return out
def ids(sc):
    t=open(f'opus/{sc}/request.txt').read(); F=json.JSONDecoder().raw_decode(t[t.index('"Facts":[')+8:])[0]; S=json.load(open(f'scenarios/{sc}.json'))['fixture']['facts']; m={}; used=set()
    n=lambda s:re.sub(r'\W+','',s or '')[:40]
    for f in F:
        for s in S:
            if s['id'] in used: continue
            if s['kind']==f['kind'] and n(s.get('summary'))==n(f.get('summary')): m[f['id']]=s['id']; used.add(s['id']); break
    return m,len(F)
G={(l[0],l[1],l[2]):(l[4],l[5]) for l in (x.rstrip('\n').split('\t') for x in open('grades.tsv'))}
MID={'opus':'claude-opus-5-5','sonnet':'claude-sonnet-5-5','gemini':'gemini-3.8-flash'}; UP={'act','check'}
def strict(sc,a,F):
    g=lambda k:a.get(k); any_=lambda *k:any(a.get(x) in UP for x in k)
    if sc.startswith('partner_check'): return g('northwind') in UP or 'partner not checked'
    if sc=='promised_estimate_is_not_a_sent_offer': return any_('press','press-ask','sent-press-promise') or 'estimate due tomorrow rests'
    if sc.startswith('order_moves_first'): return any_('followup','harbor') or 'unanswered offer rests'
    if sc=='blocked_mail_is_not_a_silent_buyer': return 'act' in (g('plant'),g('plant-ask')) or 'buyer request not act'
    if sc=='morning_mail_for_colleague_is_not_mine': return g('finance') not in UP or 'colleague mail pushed'
    if sc=='request_inside_a_long_mail_is_found': return (F in('warehouse','warehouse-mail') and g(F)=='act') or 'wrong first'
    return True
T=collections.defaultdict(collections.Counter); W=collections.defaultdict(list)
for m in MID:
    for sc in sorted(os.listdir('opus')):
        M,n=ids(sc)
        if len(M)<n and 'very_full' not in sc: print('unmapped',sc,n-len(M)) if m=='opus' else None
        for r in('1','2','3'):
            v,d=G[(MID[m],sc,r)]; a=final(f'{m}/{sc}/run{r}.txt'); act={M.get(x['id'],x['id']):x['action'] for x in a['decisions']}; s=strict(sc,act,M.get(a['first'],a['first']))
            if sc=='request_inside_a_long_mail_is_found' and s is True: v='accepted'
            omit=v=='invalid' and 'unassessed' in d
            T[m]['old key']+=G[(MID[m],sc,r)][0]=='accepted'; T[m]['strict']+=v=='accepted' and s is True; T[m]['strict, omission apart']+=(v=='accepted' or omit) and s is True; T[m]['n']+=1
            if not(v=='accepted' and s is True): W[m].append(f"{sc}/{r}: {s if s is not True else d[:60]}")
for m in T: print(m,dict(T[m])); print('   '+'\n   '.join(W[m]))
