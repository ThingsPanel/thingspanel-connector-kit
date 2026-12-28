"""CI-only transform of exact approved original fixture harnesses. No runtime/Agent modification."""
import hashlib,json,pathlib,subprocess,sys
task,source,helper,out=sys.argv[1:];source=pathlib.Path(source);out=pathlib.Path(out)
plan=json.loads((pathlib.Path(__file__).parent/'plan.json').read_text())[task]
assert subprocess.check_output(['git','-C',str(source),'rev-parse','HEAD'],text=True).strip()==plan['source']
raw=(source/'ci/v1410/run.sh').read_bytes(); assert hashlib.sha256(raw).hexdigest()==plan['harness_sha256']
s=raw.decode();start=s.index('# Validate the exact official AMD64 Agent binary')
end=s.index('# Simulator has no exposed port',start)
s=s[:start]+f'''# Authoritative default stock Pages signed catalog and clean on-demand path.
note 'official signed smoke mode pages, release plugin-connectors-v1.0.4, catalog 1.6.0'
IMAGE='{plan["image"]}'
step exact-clean-image-absent python3 "$TP819_OFFICIAL_SMOKE_HELPER" "$TP819_TEST_TASK" clean
'''+s[end:]
a=s.index('step start-official-agent ');z=s.index('\nSTAGE=actual-install',a)
if task=='P014':
 # The actual public image must not trust the simulator private CA; do not create
 # a derivative or fixture, and stop at exact public install and health/archive.
 a=s.index('# Simulator has no exposed port')
s=s[:a]+f'''step start-official-agent python3 "$TP819_OFFICIAL_SMOKE_HELPER" "$TP819_TEST_TASK" activate "$BASE/private"
note 'PASS official unmodified linux/amd64 Agent SHA256 baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656'
note 'PASS official default Pages signed v1.0.4 and pending-to-active, clean on-demand {task} image absent before install, {plan["image"]}'
step actual-stock-catalog-baseline python3 "$TP819_OFFICIAL_SMOKE_HELPER" "$TP819_TEST_TASK" catalog "$CI"
note 'PASS actual stock Agent catalog API preserves http-adapter 1.2.1 alongside http-poll 1.0.1 and target {plan["id"]} 1.0.1'
'''+s[z:]
# Keep original install + security verification; archive byte proof independent of downloaded image.
gate_start=s.index("note 'PASS actual activated container") if task!='P017' else s.index("note 'PASS actual Agent activated exact stock")
gate_end=s.index('\n',gate_start)
s=s[:gate_start]+f'''note 'PASS actual activated container exact public image, UID/GID 65534:65534, read-only rootfs, all caps dropped, no new privileges, explicit fixture CIDR'
step exact-release-archive-byte-check python3 "$TP819_OFFICIAL_SMOKE_HELPER" "$TP819_TEST_TASK" archive
note 'PASS actual public release {plan["archive_name"]} SHA256 {plan["archive"]} size {plan["archive_size"]}' '''+s[gate_end:]
if task=='P014':
 end=s.index('STAGE=actual-tenant-discovery-bind')
 s=s[:end]+'''step exact-public-health python3 "$TP819_OFFICIAL_SMOKE_HELPER" "$TP819_TEST_TASK" health
note 'PASS OFFICIAL SIGNED P014 PAGES INSTALL ACTIVATION HEALTH ONLY; exact public image no test CA, full TLS data path NOT tested here'
note 'Physical hardware and real external services not tested'
'''
else:
 old="note 'PASS PLATFORM ACCEPTANCE (synthetic-device test); physical hardware and formal release NOT tested'"
 assert s.count(old)==1
 s=s.replace(old,f"note 'PASS OFFICIAL SIGNED {task} PAGES INSTALL; synthetic fixture only; physical hardware and real external services not tested'")
assert all(x not in s for x in ('lab-only-key','lab-signing-key','build-local-image','pull-exact-candidate','pull-exact-stock-candidate','fixture-ca','docker pull','docker tag'))
out.write_text(s)
