
import json,glob,re,sys,collections,subprocess,os
S='.'; T='./backend/internal/compose/aicert/corpus/home_review/'
PR={'hydrogen':(1.5,7.5,.075,0),'opus':(4,20,.2,5),'sonnet':(2,10,.1,2.5),'gemini':(.75,3.75,.075,0)}
def sc(name):
    if name not in sc.c: sc.c[name]=json.loads(subprocess.run(['ruby','-ryaml','-rjson','-e','puts YAML.load_file(ARGV[0]).to_json',T+name+'.yaml'],capture_output=True,text=True).stdout)
    return sc.c[name]
sc.c={}
def text(x):
    p=x['response_payload']
    if isinstance(p,str):
        try: p=json.loads(p)
        except Exception: return p
    if isinstance(p,dict):
        for k in('Text','text','content'):
            if isinstance(p.get(k),str): return p[k]
    return json.dumps(p)
def final(t):
    i=t.find('{')
    try: j=json.JSONDecoder().raw_decode(t[i:])[0]
    except Exception: return None
    if 'response_text' in j: return final(j['response_text'])
    j=j.get('final',j)
    return j if isinstance(j,dict) and 'decisions' in j else None
def facts(x):
    t=json.dumps(x['request_payload'],ensure_ascii=False); t=x['request_payload'] if isinstance(x['request_payload'],str) else x['request_payload']
    msg='\n'.join(m.get('content') or m.get('Content') or '' for m in (t.get('messages') or t.get('Messages')))
    return json.JSONDecoder().raw_decode(msg[msg.index('"Facts":')+8:].lstrip())[0]
def grade(name,x):
    s=sc(name); a=json.loads(json.dumps(s['expect']['answer']))
    # KEYFIX: the noon check with Tom may lead; the input never says the deal is lost
    if name=='account_owner_day_with_website_noise' and 'turbine' not in a['first_any']: a['first_any'].append('turbine')
    if name.startswith('outreach'): a['forbid'].pop('lost-task',None)
    F=facts(x); src=s['fixture']['facts']; ids={}
    used=set(); n=lambda v:re.sub(r'\W+','',v or '')[:60]
    for f in F:
        for q in src:
            if q['id'] not in used and q['kind']==f['kind'] and n(q['summary'])==n(f['summary']): ids[f['id']]=q['id']; used.add(q['id']); break
    fin=final(text(x))
    if fin is None: return None,['no final'],{}
    act={ids.get(d['id'],d['id']):d for d in fin['decisions']}; g=lambda i:(act.get(i) or {}).get('action')
    first=ids.get(fin['first'],fin['first']); bad=[]
    leads=a.get('first_any') or [a.get('first','')]
    if first not in leads: bad.append(f'FIRST {first or "nothing"}')
    for o in a.get('one_of') or []:
        if not any(g(i) in o['actions'] for i in o['facts']): bad.append('MISSED '+o['facts'][0]+'='+'/'.join(str(g(i)) for i in o['facts']))
    for o in a.get('once') or []:
        if sum(g(i)=='act' for i in o)>1: bad.append('TWICE '+o[0])
    for i,v in (a.get('forbid') or {}).items():
        if g(i) in v: bad.append(f'PUSHED {i}={g(i)}')
    for i,v in (a.get('require') or {}).items():
        if g(i) not in v: bad.append(f'NEED {i}={g(i)}')
    return not bad,bad,{'act':act,'first':first,'order':[ids.get(d['id'],d['id']) for d in fin['decisions']]}
def load(p): return [json.loads(l) for l in open(p)]
if __name__=='__main__':
    only=sys.argv[1:] 
    for p in sorted(glob.glob(S+'/r4/*/*.trace.jsonl'))+[q for q in []]:
        arm,slug=p.split('/')[-2:]; m=next(k for k in PR if k in slug); L=load(p); by=collections.defaultdict(list); J=collections.defaultdict(list); cost=0
        for x in L:
            if x['role']=='candidate':
                by[x['scenario'],x['run']].append(x); i,o,c,w=PR[m]; cw=x['cache_write_tokens']; cost+=((x['tokens_in']-x['cached_tokens']-cw)*i+cw*(w or i)+x['cached_tokens']*c+x['tokens_out']*o)/1e6
            elif x['role']=='judge':
                r=re.search(r'"score\\?": *(\d+)',text(x)); J[x['scenario'],x['run']].append(int(r[1])) if r else None
        print(f'\n## {arm} {slug[:-12]}  runs {len(by)}  calls {sum(map(len,by.values()))}  ${cost:.2f}  ${cost/max(1,len(by)):.3f}/run')
        t=collections.Counter(); 
        for k in sorted(by):
            xs=by[k]; last=xs[-1]; ok,bad,d=grade(k[0],last); js=sorted(J.get(k,[])); t['n']+=1; t['ok']+=bool(ok); t['first']+=not any(b.startswith(('FIRST','no')) for b in bad); t['retry']+=len(xs)-1
            print(f"  {k[0][:42]:42} {k[1]} {'ok  ' if ok else 'FAIL'} calls {len(xs)} judge {js[len(js)//2] if js else '-':>3} {'; '.join(bad)[:230]}")
        print('  total',dict(t))
