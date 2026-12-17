import json,collections,sys,re; sys.path.insert(0,'<work>/')
from look import *
S='<work>/'; OLD={f.split('/')[-1][:-5] for f in glob.glob('margince-home-scen/backend/internal/compose/aicert/corpus/home_review/*.yaml')}
NEW={f.split('/')[-1][:-5] for f in glob.glob('margince-home-eval/eval-results/scenarios/worlds/*.yaml')}
P={'claude-opus-5-5':(4,20),'claude-sonnet-5-5':(2,10),'gemini-3.8-flash':(.75,3.75)}
def judged(d):
    j=collections.defaultdict(list)
    for f in glob.glob(S+f'paid/{d}/*.trace.jsonl'):
        L=[json.loads(l) for l in open(f)]; m=next((x['model_id'].split('/')[-1] for x in L if x['role']=='candidate' and x['scenario']),'?')
        for x in L:
            if x['role']=='candidate' or not x['scenario']: continue
            r,t=reply(x); s=r.get('score') if isinstance(r,dict) else None
            if s is not None: j[(m,x['scenario'],str(x['run']))].append(s)
    return j
def cost(d):
    c=collections.defaultdict(lambda:[0,0,0,set()])
    for f in glob.glob(S+f'paid/{d}/*.trace.jsonl'):
        for l in open(f):
            x=json.loads(l)
            if x['role']!='candidate' or not x['scenario']: continue
            m=x['model_id'].split('/')[-1]; k=(m,x['scenario'] in NEW,'full' in x['scenario']); p=P[m]; c[k][0]+=(x['tokens_in']*p[0]+x['tokens_out']*p[1])/1e6; c[k][1]+=x['tokens_in']; c[k][2]+=x['tokens_out']; c[k][3].add((x['scenario'],x['run']))
    return c
if __name__=='__main__':
    for d,t in (('fix','F'),('next','N'),('next','NF')):
        j=judged(d); R=collections.defaultdict(lambda: collections.Counter()); per=collections.defaultdict(lambda: collections.Counter())
        for l in open(S+f'regrade/{t}.tsv'):
            m,s,r,n,res,de=l.rstrip('\n').split('\t'); g='new12' if s in NEW else 'old11'; ok=res=='accepted'; sc=j.get((m,s,r)); R[(m,g)]['runs']+=1; R[(m,g)]['rules']+=ok; one=('unassessed' in de and ',' not in de.split('publish:')[-1]); R[(m,g)]['publish']+=ok or res=='wrong_answer' or one
            if sc: R[(m,g)]['judged']+=1; med=sorted(sc)[len(sc)//2]; R[(m,g)]['reason>=70']+=med>=70; R[(m,g)]['sum']+=med; R[(m,g)]['rules ok, reason bad']+=ok and med<70
            per[s][m[7:13]+' ok']+=ok; per[s][m[7:13]+' n']+=1
            if sc: per[s][m[7:13]+' j']+=med; per[s][m[7:13]+' jn']+=1
        print('=====',d,t)
        for k in sorted(R): c=R[k]; print(k,dict(c),'rules %.0f%%'%(100*c['rules']/c['runs']),'reason avg %.0f'%(c['sum']/max(1,c['judged'])))
        if len(sys.argv)>1:
            for s in sorted(per): c=per[s]; print(f'  {s[:44]:45}',*[f"{m} {c[m+' ok']}/{c[m+' n']} j{c[m+' j']//max(1,c[m+' jn'])}" for m in sorted({k.split()[0] for k in c})])
    for d in('fix','next'):
        for k,v in sorted(cost(d).items()): n=len(v[3]); print(d,k[0],'new' if k[1] else 'old','full-day' if k[2] else '',f'runs {n} $ a run {v[0]/n:.4f} in {v[1]//n} out {v[2]//n}')
