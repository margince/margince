import sys,json,collections; sys.path.insert(0,'<work>/')
from look import *
by=collections.OrderedDict()
for f in sys.argv[2:]:
    for l in open(f):
        x=json.loads(l)
        if x['role']!='candidate' or not x['scenario']: continue
        by.setdefault((x['model_id'].split('/')[-1],x['scenario'],str(x['run'])),[]).append((x['attempt'],x['call'],reply(x)[1] if isinstance(reply(x)[1],str) else json.dumps(reply(x)[1]),x['tokens_out']))
json.dump([dict(Model=k[0],Scenario=k[1],Run=k[2],Replies=[dict(Text=t,Out=o) for _,_,t,o in sorted(v)]) for k,v in by.items()],open(sys.argv[1],'w')); print(len(by),'runs')
