#!/usr/bin/env python3
"""Reconstruct UI11 locally from a verified user-owned E1 executable.
No original firmware, resource dumps, or reconstructed executables are shipped.
"""
from pathlib import Path
import argparse, hashlib, json, struct, zlib, os
def sha(b): return hashlib.sha256(b).hexdigest()
tables=[(0x785500-0x400000,0xea91b,0x86fe20-0x400000,0x2f0a,0x872d30-0x400000,0x17fa),
        (0x874530-0x400000,0x548ed,0x8c8e20-0x400000,0x27e2,0x8cb610-0x400000,0x1616)]
def resources(b):
    out={}
    for data,size,names,nsize,tree,tsize in tables:
        seen=set()
        def walk(i,parent):
            assert i not in seen and 22*i<tsize
            seen.add(i)
            addr=tree+22*i
            no,flags=struct.unpack_from('>IH',b,addr)
            if i==0: path=''
            else:
                assert no<nsize
                n=struct.unpack_from('>H',b,names+no)[0]
                name=b[names+no+6:names+no+6+2*n].decode('utf-16-be')
                path=parent+'/'+name
            if flags&2:
                count,start=struct.unpack_from('>II',b,addr+6)
                for k in range(start,start+count):walk(k,path)
            else:
                lang,country,offset=struct.unpack_from('>HHI',b,addr+6)
                pos=data+offset
                n=struct.unpack_from('>I',b,pos)[0]
                assert offset+4+n<=size
                x=b[pos+4:pos+4+n]
                if flags&1:
                    length=struct.unpack_from('>I',x)[0]
                    x=zlib.decompress(x[4:])
                    assert len(x)==length
                assert flags in (0,1)
                key=(path,lang,country)
                assert key not in out, key
                out[key]=(pos,n,flags,x)
        walk(0,'')
        assert len(seen)==tsize//22
    return out

def checked(condition, message):
    if not condition:
        raise ValueError(message)

def apply_delta(source, recipe):
    checked(sha(source) == recipe['source_sha256'], 'Original QML mismatch')
    text = source.decode('utf-8')
    pieces = []
    for op in recipe['ops']:
        if 'copy' in op:
            start, length = op['copy']
            checked(0 <= start and 0 < length and start+length <= len(text), 'Invalid copy')
            pieces.append(text[start:start+length])
        else:
            pieces.append(op['insert'])
    result = ''.join(pieces).encode('utf-8')
    checked(sha(result)==recipe['qml_sha256'], 'QML delta reconstruction failed')
    return result

def build(oem, patch_dir, output):
    manifest = json.loads((patch_dir/'manifest.json').read_text(encoding='utf-8'))
    orig = oem.read_bytes()
    checked(sha(orig)==manifest['original'], 'Unsupported OEM executable; refusing')
    old=resources(orig)
    patched=bytearray(orig)
    changed=set()
    for name in manifest['patches']:
        recipe=json.loads((patch_dir/name).read_text(encoding='utf-8'))
        full='/sogou/qmls/'+recipe['file']
        matches=[(k,v) for k,v in old.items() if k[0]==full]
        checked(len(matches)==1, 'Ambiguous QML resource')
        k,(off,n,flags,src)=matches[0]
        checked(off==recipe['offset'] and n+4==recipe['slot_bytes'], 'OEM slot mismatch')
        new=apply_delta(src,recipe)
        payload=struct.pack('>I',len(new))+zlib.compress(new,9) if flags&1 else new
        checked(len(payload)<=n,'Resource exceeds original slot')
        block=struct.pack('>I',len(payload))+payload+bytes(n-len(payload))
        checked(sha(block)==recipe['sha256'], 'Compressed slot hash mismatch; use matching zlib (runtime: '+zlib.ZLIB_RUNTIME_VERSION+')')
        patched[off:off+len(block)]=block
        changed.add(k)
    checked(sha(patched)==manifest['patched'],'Final UI hash mismatch')
    reconstructed=resources(patched)
    checked(old.keys()==reconstructed.keys(),'Resource tree changed')
    checked(all(old[k]==reconstructed[k] for k in old if k not in changed),'Unrelated resource changed')
    checked(len(old)==manifest['resource_count'] and len(old)-len(changed)==manifest['unchanged_resources'],'Unexpected resource counts')
    checked(oem.resolve()!=output.resolve(),'Refusing to overwrite OEM input')
    # Never overwrite existing files. Explicit output outside source tree recommended.
    with output.open('xb') as f:
        # On Windows the installer creates the containing private ACL directory.
        # POSIX executable permission is applied later on the E1, not the PC.
        if os.name != 'nt':
            os.fchmod(f.fileno(),0o700)
        f.write(patched)
    print('PASS:',len(changed),'resources reconstructed;',sha(patched))
    return patched

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--oem',type=Path,required=True)
    p.add_argument('--output',type=Path,required=True)
    a=p.parse_args()
    build(a.oem,Path(__file__).resolve().parent/'patches',a.output)
