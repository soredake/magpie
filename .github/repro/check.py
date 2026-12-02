import json, sys, tarfile, io, hashlib

def load(path):
    t = tarfile.open(path)
    def blob(d):
        return t.extractfile('blobs/sha256/' + d.split(':')[1]).read()
    idx = json.loads(t.extractfile('index.json').read())
    m = idx['manifests'][0]
    man = json.loads(blob(m['digest']))
    if 'manifests' in man:
        m = [x for x in man['manifests'] if x.get('platform', {}).get('os') != 'unknown'][0]
        man = json.loads(blob(m['digest']))
    cfg = json.loads(blob(man['config']['digest']))
    hist = [h for h in cfg.get('history', []) if not h.get('empty_layer')]
    layers = []
    for i, l in enumerate(man['layers']):
        h = hist[i]['created_by'] if i < len(hist) else '?'
        layers.append((l['digest'], l['size'], h, blob(l['digest'])))
    return cfg, layers

def entries(raw):
    out = []
    with tarfile.open(fileobj=io.BytesIO(raw), mode='r:gz') as lt:
        for e in lt:
            out.append(e)
    return out

def short(s, n=70):
    s = s.replace('\n', ' ')
    return s if len(s) <= n else s[:n] + '…'

def table(name, layers):
    print(f'== {name}')
    for d, size, h, _ in layers:
        print(f'  {d[7:19]} {size/1048576:6.1f}MB  {short(h)}')

def fsmap(layers):
    fs = {}
    for _, _, _, raw in layers:
        for e in entries(raw):
            p = '/' + e.name.lstrip('./').rstrip('/')
            base = p.rsplit('/', 1)[-1]
            if base.startswith('.wh.'):
                tgt = p.rsplit('/', 1)[0] + '/' + base[4:]
                for k in [k for k in fs if k == tgt or k.startswith(tgt + '/')]:
                    del fs[k]
                continue
            data = None
            fs[p] = (e.type, oct(e.mode), e.uid, e.gid, e.linkname, e.size)
    return fs

pairs = sys.argv[1:]
loaded = {}
for p in pairs:
    loaded[p] = load(p)
    table(p, loaded[p][1])
    print('  created:', loaded[p][0].get('created'))

def same(a, b):
    la, lb = loaded[a][1], loaded[b][1]
    diff = [i for i in range(max(len(la), len(lb))) if i >= len(la) or i >= len(lb) or la[i][0] != lb[i][0]]
    print(f'== {a} vs {b}: {len(la)} layers, differing layer indexes: {diff or "none"}')
    for i in diff:
        if i < len(la):
            print(f'   [{i}] {la[i][0][7:19]} -> {lb[i][0][7:19] if i < len(lb) else "-"}  {short(la[i][2])}')

same('new1.tar', 'new2.tar')
same('old1.tar', 'old2.tar')

# What a COPY --link layer holds: its folders and its first files
for d, size, h, raw in loaded['new1.tar'][1]:
    if 'node' in h or 'uv' in h or '/magpie' in h or '/config' in h:
        es = entries(raw)
        print(f'== new1 layer {d[7:19]} {short(h, 50)}: {len(es)} entries, max mtime {max(e.mtime for e in es)}')
        for e in es[:6]:
            print(f'   {e.type!r} {oct(e.mode)} {e.uid}:{e.gid} mtime={e.mtime} {e.name}' + (f' -> {e.linkname}' if e.linkname else ''))

# The image's files: type, mode, owner, link target and size, old against new
fo, fn = fsmap(loaded['old1.tar'][1]), fsmap(loaded['new1.tar'][1])
only_o = sorted(set(fo) - set(fn)); only_n = sorted(set(fn) - set(fo))
changed = sorted(k for k in set(fo) & set(fn) if fo[k] != fn[k])
print(f'== final filesystem, old vs new: {len(fo)} vs {len(fn)} paths; only old {len(only_o)}, only new {len(only_n)}, metadata differs {len(changed)}')
for k in only_o[:20]: print('   only old', k, fo[k])
for k in only_n[:20]: print('   only new', k, fn[k])
for k in changed[:40]: print('   differs', k, fo[k], '->', fn[k])
for k in ['/usr', '/usr/local', '/usr/local/bin', '/usr/local/lib', '/usr/local/lib/node_modules', '/usr/local/bin/node', '/usr/local/bin/npm', '/usr/local/bin/npx', '/usr/local/bin/uv', '/usr/local/bin/uvx', '/usr/local/bin/python3', '/usr/local/bin/python', '/usr/local/bin/magpie', '/magpie', '/config', '/config/home']:
    print(f'   {k}: old {fo.get(k)} new {fn.get(k)}')
