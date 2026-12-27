#!/usr/bin/env python3
"""Compare every selected Modbus register and type with the pinned upstream YAML source.
Usage: python3 verify_sources.py /path/to/read-only-downloaded-sources
Expected files: task-key.yaml for meter sources and curtailer-*.yaml for limit sources.
"""
import hashlib,json,pathlib,re,sys
here=pathlib.Path(__file__).parent.resolve()
up=pathlib.Path(sys.argv[1]).resolve()
out={}
for f in sorted(here.glob('T*.json')):
    data=json.loads(f.read_text())
    i=data['task_id']; meter=data['source_items'][0]
    src=up/(data['task_key'].split('/')[-1]+'.yaml')
    lines=src.read_text().splitlines()
    assert not any(re.match(r'^\s*(?:sponsor|sponsorship):\s*true',s,re.I) for s in lines)
    evidence={'sources':[{'file':src.name,'sha256':hashlib.sha256(src.read_bytes()).hexdigest(),'url':meter['link']}], 'registers':[]}
    for entry in data['source_items'][1:]:
        ctrl=up/('curtailer-'+entry['source'].split('/')[-1]+'.yaml')
        assert ctrl.stat().st_size>0, ctrl
        evidence['sources'].append({'file':ctrl.name,'sha256':hashlib.sha256(ctrl.read_bytes()).hexdigest(),'url':entry['link'],'scope':'Review only; no control implementation.'})
    if i in ('T001','T007'):
        checks=['/getOutputData','.data.p1+.data.p2','.data.te1+.data.te2'] if i=='T001' else ['/api/monitorjson','.Data[2]','.Data[3]','.Data[4]','.Datas[']
        for marker in checks:
            hit=[n+1 for n,l in enumerate(lines) if marker in l]
            assert hit,(i,marker)
            evidence['registers'].append({'source_marker':marker,'line_numbers':hit})
    else:
        fields={(x['register'],x['source_encoding'],x['function_code']) for p in data['profiles'] for x in p['fields']}
        for addr,enc,fc in sorted(fields):
            candidates=[]
            for n,l in enumerate(lines):
                if not re.match(r'\s*address:',l):continue
                # Hex or decimal; conditional template registers appear inline or in nearby lines.
                value=l.split('#',1)[0]
                nums=[int(v,16) if v.lower().startswith('0x') else int(v) for v in re.findall(r'\b(?:0x[\da-fA-F]+|\d+)\b',value)]
                if addr not in nums:continue
                context='\n'.join(lines[max(0,n-2):n+8])
                if re.search(r'\bdecode:\s*'+re.escape(enc)+r'\b',context) and re.search(r'\btype:\s*'+('holding' if fc==3 else 'input')+r'\b',context):candidates.append(n+1)
            assert candidates,(i,addr,enc,fc)
            evidence['registers'].append({'address':addr,'encoding':enc,'function_code':fc,'line_numbers':candidates})
    out[i]=evidence
(here/'source-evidence.json').write_text(json.dumps(out,ensure_ascii=False,indent=2)+'\n')
print(f'{len(out)} templates, {sum(len(v["registers"]) for v in out.values())} unique source markers matched')
