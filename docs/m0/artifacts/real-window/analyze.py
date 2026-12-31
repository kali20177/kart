import re, statistics, sys

def parse_lines(path):
    out=[]
    for ln in open(path, errors='replace'):
        d={'raw':ln.strip()}
        if ' frame ' in ln:
            d['kind']='frame'
            for k in ['paint','publish','present','present-interval','input-to-present','input-age']:
                m=re.search(rf' {k}=([0-9.]+)ms', ln)
                if m: d[k]=float(m.group(1))
            m=re.search(r'reason=(\S+)', ln); d['reason']=m.group(1) if m else ''
            m=re.search(r' frame (\d+) ', ln); d['n']=int(m.group(1))
            m=re.search(r'passes=(\d+)', ln); d['passes']=int(m.group(1))
            m=re.search(r'changed=(\S+)', ln); d['changed']=m.group(1)
            m=re.search(r'instances=(\d+)', ln); d['instances']=int(m.group(1))
        elif ' event ' in ln:
            d['kind']='event'
        else:
            d['kind']='other'
        out.append(d)
    return out

def st(v):
    s=sorted(v); n=len(s)
    if n==0: return 'n/a'
    p95=s[min(n-1,max(0,int(round(0.95*n))-1))]
    return f"n={n} p50={statistics.median(s):.3f} p95={p95:.3f} max={max(s):.3f} mean={statistics.mean(s):.3f}"

def phase(lines, a, b, pred):
    sel=[d for d in lines[a-1:b] if d.get('kind')=='frame' and pred(d)]
    return sel

def report(name, sel, show_iv=True):
    print(f'## {name}')
    print(f'   frames={len(sel)}')
    for k in ['paint','publish','present','input-to-present']:
        print(f'   {k}: {st([d[k] for d in sel if k in d])}')
    if show_iv:
        iv=[d['present-interval'] for d in sel if 'present-interval' in d and d['present-interval']<100]
        print(f'   present-interval(<100ms): {st(iv)}')
        big=[round(d['present-interval'],1) for d in sel if d.get('present-interval',0)>=100]
        print(f'   present-interval>=100ms excluded: {big}')
    print()

print('=========== TILING (VIVA_TRACE, window 960x640, default Metal) ===========')
tl=parse_lines('build/realwin/tiling-trace.log')
phases=[('drag root +120px',10,109),('drag root -260px',110,234),('drag vertical divider +90px',235,320),
        ('drag root to left clamp',321,398),('drag root to right clamp',399,492)]
allsel=[]
for name,a,b in phases:
    sel=phase(tl,a,b,lambda d:'pointer' in d.get('reason','') )
    chg=[d for d in sel if d.get('changed') not in ('0',None)]
    print(f'{name}: pointer frames={len(sel)} changed frames={len(chg)}')
    allsel += chg
report('tiling drag frames with visible change (5 drags)', allsel)

print('=========== TERMINAL (VIVA_TRACE, window 900x640) ===========')
tml=parse_lines('build/realwin/terminal-trace.log')
scroll=[d for d in tml if d.get('kind')=='frame' and 'scroll' in d.get('reason','')]
report('terminal wheel scroll (180 events: 60+120 at ~16ms)', scroll)
load=[d for d in tml if d.get('kind')=='frame' and d.get('n',0) in range(37,51)]
report('terminal 5040 colored/wide lines render (frames 37-50)', load)
tex=[d for d in tml if d.get('kind')=='frame' and 'text' in d.get('reason','')]
report('terminal key/text input frames', tex)
allf=[d for d in tml if d.get('kind')=='frame' and d['n']>1]
report('terminal all frames after open', allf)

print('=========== WAVEFORM (VIVA_TRACE, window 960x640) ===========')
wv=parse_lines('build/realwin/waveform-trace.log')
f=[d for d in wv if d.get('kind')=='frame']
report('waveform load-demo first big frame (frame 7)', [d for d in f if d['n']==7])
report('waveform 60Hz pointer motion over 200k chart (frames 9-246)', [d for d in f if 9<=d['n']<=246 and 'pointer' in d.get('reason','')])
report('waveform wheel zoom-in 20 events (frames 250-268)', [d for d in f if 250<=d['n']<=268 and 'scroll' in d.get('reason','')])
report('waveform paused pan drag right (frames 338-396)', [d for d in f if 338<=d['n']<=396])
