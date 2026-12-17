import json,glob,re,sys,collections
def reply(x):
    t=x['response_payload']
    if isinstance(t,str):
        try: d=json.loads(t)
        except Exception: d=None
        if isinstance(d,dict):
            for k in('Text','text'):
                if isinstance(d.get(k),str): t=d[k]; break
    else:
        t=t.get('Text') or t.get('text') or json.dumps(t)
    m=re.search(r'\{.*\}',t,re.S)
    try: return json.loads(m[0]),t
    except Exception: return {},t
def user(x):
    q=x['request_payload']; return json.loads(q) if isinstance(q,str) else q
