#!/usr/bin/env python3
"""Select D3D11 for ONE Unity program in ONE Bottles bottle (Linux Wine).

Only --direct3d11, --restore, --check are provided. Setting D3D11 is independent
of DXVK. No Wine prefix executable or DLL is changed; --direct3d11 writes a
program-level launch argument. Use only on user-owned Windows game builds.
"""
import argparse, copy, hashlib, json, os, re, shlex, sys
from pathlib import Path
try:
    import yaml
except ImportError:
    print('需要 PyYAML。Bottles 用户请在系统 Python 安装（发行版 python3-yaml，或 pip install --user pyyaml）。', file=sys.stderr)
    raise SystemExit(1)
FLAG = '-force-d3d11'
LINE = 'Unity launching via Bottles'

def die(msg, n=2):
    print(msg, file=sys.stderr); raise SystemExit(n)

def norm(s):
    return str(s).replace('\\','/').rstrip('/').casefold()

def same_win_file(got, wanted, wine):
    """Match explicit Wine path, including its drive letter; no filename-only guess."""
    g=norm(got); w=norm(wanted)
    if g==w: return True
    # Wine stores a drive_c game as C:\, while user may type its host directory.
    try:
        wrel=Path(wanted).resolve().relative_to((wine/'drive_c').resolve())
    except (ValueError,OSError):
        return False
    return g=='c:/'+wrel.as_posix().casefold()

def force_set(text):
    return text + ('' if FLAG in shlex.split(text) else ' ' + FLAG)

def force_clear(text):
    return ' '.join(x for x in shlex.split(text) if x != FLAG)

def data_roots():
    h=Path(os.environ.get('HOME',str(Path.home())))
    values=[]
    if os.environ.get('BOTTLES_DATA_DIR'): values.append(Path(os.environ['BOTTLES_DATA_DIR']).expanduser())
    if os.environ.get('FLATPAK_ID') or (h/'.var/app/com.usebottles.bottles').is_dir(): values.append(h/'.var/app/com.usebottles.bottles/data/bottles')
    values += [h/'.local/share/bottles', h/'.bottles']
    return list(dict.fromkeys(values))

def list_bottles(root=None):
    candidates=[]
    for d in ([Path(root).expanduser()] if root else data_roots()):
        if not d.is_dir(): continue
        # bottle storage is <data>/bottles/<Bottle>/bottle.yml
        paths=sorted(set(d.glob('bottles/*/bottle.yml'))|set(d.glob('*/bottle.yml')))
        for f in paths:
            try: cfg=yaml.safe_load(f.read_text('utf-8'))
            except (OSError,yaml.YAMLError,UnicodeError): continue
            if not isinstance(cfg,dict) or not isinstance(cfg.get('External_Programs'),dict): continue
            name=cfg.get('Name') or f.parent.name
            stored=cfg.get('Path') or ''
            # Normal non-Steam bottle defaults Path just to its name below the bottles root.
            wd=f.parent
            if stored and not re.match(r'^[A-Za-z]:[\\/]', str(stored)):
                wp=Path(str(stored)).expanduser()
                if wp.is_absolute() and (wp/'drive_c').is_dir(): wd=wp
                elif not wp.is_absolute():
                    alt=next((base/wp for base in (d/'bottles',d) if (base/wp/'drive_c').is_dir()), None)
                    if alt is not None: wd=alt
            candidates.append(dict(name=name,file=f,cfg=cfg,wine=wd))
    return candidates

def candidate_programs(cfg,wine,target):
    return [(k, p) for k,p in cfg.get('External_Programs',{}).items()
            if isinstance(p,dict) and same_win_file(p.get('path',''),target,wine)]

def select(args):
    if not args.game: die('用法：python3 unity_bottles.py <游戏目录或exe> [--direct3d11|--restore|--check] [--bottle 名称] [--program 程序名]')
    spec=Path(args.game).expanduser()
    if not spec.exists(): die('路径不存在：'+str(spec),3)
    if spec.is_file():
        if spec.suffix.lower()!='.exe': die('请给 Windows Unity .exe 或目录。原生 Linux Unity 不用 D3D11。',3)
        exe=spec.resolve(); root=exe.parent
    else:
        root=spec.resolve(); opts=[]
        for x in sorted(root.glob('*.exe')):
            d=root/(x.stem+'_Data')
            if all((d/q).is_file() for q in ('globalgamemanagers','ScriptingAssemblies.json','boot.config')) and (root/'UnityPlayer.dll').is_file() and list((d/'Managed').glob('UnityEngine*.dll')):
                if 'unitycrashhandler' not in x.name.lower(): opts.append(x)
        if len(opts)!=1: die(f'找到 {len(opts)} 个 Unity 候选；请指定正确 exe。',3)
        exe=opts[0]
    with open(exe,'rb') as f:
        if f.read(2)!=b'MZ': die('不是 Windows PE；原生 Linux 的 Unity 不存在该系统 D3D11 路径。',3)
        f.seek(60); n=int.from_bytes(f.read(4),'little'); f.seek(n+4); ac=f.read(2)
    if ac not in (bytes.fromhex('6486'),bytes.fromhex('4c01')): die('不是 x86/x64 Windows PE，未修改。',3)
    print('Unity:',exe,flush=True)
    bottles=[b for b in list_bottles(args.data_dir) if not args.bottle or b['name']==args.bottle]
    if not bottles:
        die('没有读到 Bottles 的 bottle.yml（或 --bottle 名称不对）。Flatpak 在 ~/.var/app/com.usebottles.bottles/data/bottles/bottles/，用 --data-dir 指定实际数据目录。未修改。',5)
    rows=[]
    for b in bottles:
        hits=candidate_programs(b['cfg'],b['wine'],exe)
        if args.program: hits=[h for h in hits if args.program in (h[0],h[1].get('name'),h[1].get('id'))]
        if len(hits)>1 or (len(hits)==1 and not args.bottle and len(bottles)>1 and False): pass
        for key,p in hits: rows.append((b,key,p))
    if not rows:
        die('没在所选 Bottle 的 Programs 找到这个 exe 的路径。先在 Bottles 添加/运行该游戏，或用 --bottle 指定、--program 明确程序项。未修改。',5)
    if len(rows)!=1:
        print('找到多个匹配项：',file=sys.stderr)
        for b,key,p in rows: print(' ',b['name'],'/',key, p.get('name'),p.get('path'),file=sys.stderr)
        die('请用 --bottle 或 --program 唯一确定一个程序项；未修改。',5)
    b,key,p=rows[0]; cfg=b['cfg']; f=b['file']; ident=key; print('Bottle:',b['name'],'| Program:',p.get('name'),'|',key)
    print('配置:',f)
    journal=f.with_name(f.name+'.unity-renderer.json')
    h=hashlib.sha256(str(f).encode('utf8')).hexdigest()[:16]
    journal=f.with_name(f.name+'.unity-renderer-'+h+'.json')
    if args.direct3d11 or not args.restore:
        assert isinstance(cfg['External_Programs'][ident],dict)
        if not( args.direct3d11 or ((p.get('arguments') or ''))) and False: pass
    else: pass
    if not args.direct3d11 and not args.restore:
        mode=args.check
    else: mode='add' if args.direct3d11 else 'restore'
    saved=json.loads(journal.read_text('utf8')) if journal.exists() else {}
    old=saved.get(ident) if isinstance(saved,dict) else None
    if mode=='check':
        print('args_enabled=',p.get('arguments_enabled','(Bottles 默认启用)'),'args=',p.get('arguments'),'dxvk=',p.get('dxvk','(Bottle 默认)'),'vkd3d=',p.get('vkd3d','(Bottle 默认)'))
        return
    if mode=='restore':
        if not old: die('对此程序项没有记录过本工具的修改。',5)
        for k in ('arguments','arguments_enabled','dxvk','vkd3d','arguments_original'):
            if k in old: p[k]=old[k]
            else: p.pop(k,None)
        del saved[ident]
    else:
        if not old:
            saved[ident]={k:p[k] for k in ('arguments','arguments_enabled','dxvk','vkd3d') if k in p}
        # New parameter -force-d3d11. Don't override dxvk or global DXVK or VKD3D.
        p['arguments_enabled']=True
        p['arguments']=force_set(str(p.get('arguments') or ''))
        if isinstance(p.get('arguments'),str) and not p['arguments'].endswith(FLAG): die('程序参数异常，未保存。')
        assert set(saved[ident]).issubset({'arguments','arguments_enabled','dxvk','vkd3d'})
    # Write atomically. Running Bottles can cache the bottle in memory: close it before changing.
    tmp=f.with_name(f.name+'.unity-renderer.tmp')
    tmp.write_text(yaml.safe_dump(cfg,allow_unicode=True,sort_keys=False,width=1000),'utf8')
    os.replace(tmp,f)
    if saved: journal.write_text(json.dumps(saved,ensure_ascii=False,indent=2),'utf8')
    else:
        try: journal.unlink()
        except FileNotFoundError: pass
    print('已更新此程序的启动参数（DXVK 设置未改）。退出并重启 Bottles；从 Programs 中这个游戏启动。')
    print('若改错了：bash UnityRenderer.sh',shlex.quote(str(root)),'--restore --bottle',shlex.quote(b['name']))

def main():
    ap=argparse.ArgumentParser(description=__doc__)
    ap.add_argument('game',nargs='?')
    g=ap.add_mutually_exclusive_group()
    g.add_argument('--direct3d11','--dxvk',action='store_true',dest='direct3d11',help='强制这个游戏的 D3D11；若 Bottle 的 DXVK 开着，仍经 DXVK→Vulkan')
    g.add_argument('--restore',action='store_true',help='恢复本工具记录过的程序参数')
    g.add_argument('--check',action='store_true')
    ap.add_argument('--bottle');ap.add_argument('--program');ap.add_argument('--data-dir')
    args=ap.parse_args(); select(args)
if __name__=='__main__': main()
