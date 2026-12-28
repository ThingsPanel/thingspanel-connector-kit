#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
# Do not run on a workstation. This job uses a disposable GitHub-hosted runner.
[[ "${GITHUB_ACTIONS:-}" == true && "${RUNNER_OS:-}" == Linux && "${RUNNER_ARCH:-}" == X64 ]]
[[ "$(id -u)" == 0 ]]
[[ "$TP819_PROJECT" =~ ^tp819-ci-[0-9]+-[0-9]+$ ]]
[[ "$TP819_LAB_DIR" == "$RUNNER_TEMP/$TP819_PROJECT/stack" && "$TP819_EVIDENCE" == "$RUNNER_TEMP/$TP819_PROJECT/evidence" ]]
REPO=$(pwd -P)
CI="$REPO/ci/tp819-templates"
BASE=$(dirname "$TP819_LAB_DIR")
mkdir -m 700 -p "$TP819_LAB_DIR" "$TP819_EVIDENCE" "$BASE/private"
# Only fixed stage statements and validated identifiers reach the uploaded artifact.
E="$TP819_EVIDENCE/acceptance.txt"
: > "$E"
STAGE=initialization
note(){ printf '%s\n' "$*" | tee -a "$E"; }
step(){ STAGE="$1"; shift; note "START $STAGE"; "$@" > "$BASE/private/$STAGE.log" 2>&1; note "PASS $STAGE"; }
finish(){
  rc=$?; set +e
  if ((rc)); then note "FAIL $STAGE exit=$rc (private logs withheld; no later acceptance gates claimed)"; fi
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    if [[ "$STAGE" == start-official-stack ]]; then
      (cd "$TP819_LAB_DIR" && python3 - <<'PYDIAG'
import subprocess,re
# Classify only fixed error categories. Do not echo log lines or payloads.
for service in ('broker-owner','notification-core','notification-smtp','notification-gateway','encore-api','backend','mosquitto','thingsvis-studio'):
 p=subprocess.run(['docker','compose','logs','--no-color','--tail','100',service],stdout=subprocess.PIPE,stderr=subprocess.DEVNULL,text=True,timeout=12)
 for category,pattern in [('file-permission-denied',r'permission denied|operation not permitted'),('file-missing',r'no such file or directory'),('db-auth-failure',r'password authentication failed'),('connection-refused',r'connection refused'),('tls-error',r'x509:|tls:')]:
  if re.search(pattern,p.stdout,re.I): print(f'DIAG {service} {category}')
PYDIAG
      ) 2>/dev/null >> "$E" || true
    fi
    (cd "$TP819_LAB_DIR" && docker compose ps --format '{{.Service}} {{.State}} {{.Health}}') 2>/dev/null >> "$E"
  fi
  # Runner is ephemeral; stopping only this uniquely named disposable stack.
  (cd "$TP819_LAB_DIR" && python3 tools/scope_sync.py stop --state-dir "$PWD/.tp-agent") > /dev/null 2>&1 || true
  docker rm -f "$TP819_PROJECT-simulator" > /dev/null 2>&1 || true
  docker rm -f "tp-agent-$TP819_PROJECT" > /dev/null 2>&1 || true
  if [[ -f "$TP819_LAB_DIR/docker-compose.yml" && -f "$TP819_LAB_DIR/.env" ]]; then
    (cd "$TP819_LAB_DIR" && docker compose down --volumes --remove-orphans) > /dev/null 2>&1 || true
  fi
  rm -rf -- "$BASE/private" "$TP819_LAB_DIR"
  exit "$rc"
}
trap finish EXIT
note "TP819 Modbus template platform acceptance: Linux x86_64 GitHub-hosted Docker Engine, no registry/market publication, synthetic fixtures only"
note "source $(git rev-parse HEAD)"
note "installer v1.4.10 commit a2c8b50b8caea78b704056494ee2a0445151c03b (frontend 1.4.10; backend/encore/broker 1.4.9)"
# codeload gzip bytes can differ across regions; verify the actual immutable Git
# object and release tag, then archive just the verified tree.
STAGE=release-source
git init -q "$BASE/private/installer-source"
git -C "$BASE/private/installer-source" remote add origin https://github.com/ThingsPanel/thingspanel-installer.git
step fetch-official-release git -C "$BASE/private/installer-source" fetch --depth=1 origin refs/tags/v1.4.10
STAGE=release-commit
actual=$(git -C "$BASE/private/installer-source" rev-parse 'FETCH_HEAD^{commit}')
[[ "$actual" == 'a2c8b50b8caea78b704056494ee2a0445151c03b' ]]
git -C "$BASE/private/installer-source" archive --format=tar "$actual" | tar -xf - -C "$TP819_LAB_DIR"
note "PASS pinned release tag/commit $actual"
cd "$TP819_LAB_DIR"
step prepare-isolated-stack python3 "$CI/prepare_stack.py" "$PWD"
step native-prepare python3 config/native/prepare.py
# Rendered Compose includes credentials, never write it into evidence.
STAGE=compose-isolation
python3 - <<'PY' > "$BASE/private/compose-isolation.log" 2>&1
import json,subprocess
x=json.loads(subprocess.check_output(['docker','compose','config','--format','json']))
assert not x['services']['postgres'].get('ports') and not x['services']['redis'].get('ports')
for service in x['services'].values():
 for p in service.get('ports',[]): assert p.get('host_ip')=='127.0.0.1'
assert x['networks']['thingspanel_network']['ipam']['config'][0]['subnet']=='172.31.219.0/24'
PY
note 'PASS Compose isolation (loopback only; private DB/Redis/network)'
STAGE=native-private-file-ownership
python3 - <<'PYOWN' > "$BASE/private/native-private-file-ownership.log" 2>&1
import pathlib, stat
root=pathlib.Path('config/native')
b=root/'broker'
s=b.stat()
assert s.st_uid==0 and s.st_gid==1883 and stat.S_IMODE(s.st_mode)==0o750
for name in ('owner.pem','plugin-token','services.json','owner-tokens.json'):
 s=(b/name).stat()
 assert (s.st_uid,s.st_gid,stat.S_IMODE(s.st_mode))==(1883,1883,0o440), name
for p in [*root.glob('notification-*.pem'),root/'internal.key']:
 s=p.stat()
 assert s.st_uid==0 and stat.S_IMODE(s.st_mode)==0o600,p.name
PYOWN
note 'PASS native Linux private file ownership (broker 1883:1883; root-only notification identities)'
step pull-official-images docker compose pull
step native-bootstrap python3 config/native/prepare.py --bootstrap
step start-official-stack docker compose up -d --pull never --wait --wait-timeout 360
step verify-official-platform python3 config/native/prepare.py --verify
STAGE=platform-version
python3 - <<'PY' > "$BASE/private/platform-version.log" 2>&1
import json,urllib.request
p='http://127.0.0.1:58140'
op=urllib.request.build_opener(urllib.request.ProxyHandler({}))
with op.open(p+'/api/v1/sys_version',timeout=15) as r: v=json.load(r)
assert v.get('data',v).get('version')=='v1.4.9'
with op.open(p+'/automation-core/v1/health',timeout=15) as r: h=json.load(r)
assert h['status']=='ok' and h['database']=='ok'
PY
note 'PASS actual platform Web/native APIs, scheduler, notification authentication, backend API v1.4.9'
# Validate the exact official AMD64 Agent binary against the signed release catalog, not a patched candidate.
mkdir -m 700 "$BASE/private/trust" "$BASE/private/catalog"
STAGE=official-agent-verification
python3 - <<'PY' > "$BASE/private/trust-material.log" 2>&1
import pathlib,sys
sys.path.insert(0,str(pathlib.Path('config/native').resolve()))
import update
p=pathlib.Path('../private/trust/official.pem').resolve(); p.write_bytes(update.PLUGIN_TRUST_PEM)
PY
OFFICIAL_CATALOG="$PWD/plugins/connectors/catalog-linux-amd64.json"
step official-signed-catalog python3 tools/plugin_catalog.py verify --trust-root "$BASE/private/trust/official.pem" --catalog "$OFFICIAL_CATALOG"
STAGE=official-catalog-pin
python3 - "$OFFICIAL_CATALOG" <<'PY' > "$BASE/private/catalog-pin.log" 2>&1
import json,sys
c=json.load(open(sys.argv[1])); assert c['release_tag']=='plugin-connectors-v1.0.2' and c['target_platform']=='linux/amd64'
assert c['agent_sha256']=='baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656'
PY
step official-agent-download curl --proto '=https' --tlsv1.2 -fLsS --retry 3 --max-time 180 'https://github.com/ThingsPanel/thingspanel-installer/releases/download/plugin-connectors-v1.0.2/tp-agent-linux-amd64' -o "$BASE/private/tp-agent-linux-amd64"
STAGE=official-agent-checksum
printf '%s  %s\n' 'baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656' "$BASE/private/tp-agent-linux-amd64" | sha256sum -c --status
chmod 700 "$BASE/private/tp-agent-linux-amd64"
note 'PASS official unmodified linux/amd64 Agent SHA256 baf9c6f92c012e97fe4797d029ffd16b3484ccbbcb097ff580699ccd08473656 (release plugin-connectors-v1.0.2; architecture-specific binary, no embedded VCS revision)'

# Use exact existing official Modbus image from the signed catalog, no rebuilt driver.
step download-official-modbus curl --proto '=https' --tlsv1.2 -fLsS --retry 3 --max-time 180 'https://github.com/ThingsPanel/thingspanel-installer/releases/download/plugin-connectors-v1.0.2/modbus-image-linux-amd64.tar' -o "$BASE/private/modbus.tar"
STAGE=official-modbus-image-checksum
printf '%s  %s\n' '11384f0fefee9d3d82536d56774dd90d37001c04bc02c1109a2975734c00c947' "$BASE/private/modbus.tar" | sha256sum -c --status
step load-official-modbus docker image load -i "$BASE/private/modbus.tar"
STAGE=official-modbus-image-pin
[[ "$(docker image inspect sha256:ed1c187c532c038d4e21dba6d388f7628fca1bc2c0346cbb6e9d03c7f4e4fb52 --format '{{.Os}}/{{.Architecture}}')" == linux/amd64 ]]
note 'PASS exact official Modbus image and signed catalog'
# Reuse official Agent/catalog; the isolated run permits only selected Modbus install.
step start-official-agent python3 tools/agent_host.py up --stack-dir "$PWD" --agent-dir "$PWD/.tp-agent" --agent-bin "$BASE/private/tp-agent-linux-amd64" --catalog "$OFFICIAL_CATALOG" --trust-root "$BASE/private/trust/official.pem" --agent-image 'registry.cn-hangzhou.aliyuncs.com/thingspanel/thingspanel-go@sha256:eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281' --network "${TP819_PROJECT}_thingspanel_network" --defer-scope-watcher
# Managed Modbus must authenticate its broker client before health starts.
# The official scope watcher provisions principals for live installations.
# scope_sync.py ensure exits zero even when returning "busy"; require its
# documented started/running result before proceeding, with bounded retry.
start_scope_watcher(){
  local status
  for _ in {1..12}; do
    status=$(python3 tools/scope_sync.py ensure --stack-dir "$PWD" --state-dir "$PWD/.tp-agent" --interval 5)
    case "$status" in started|running) return 0;; busy) sleep 5;; *) return 1;; esac
  done
  return 1
}
step start-official-scope-watcher start_scope_watcher
STAGE=install-official-modbus
set +e
python3 "$CI/matrix.py" install > "$BASE/private/install-official-modbus.log" 2>&1
install_rc=$?
set -e
grep -E '^GATE_MODBUS (catalog|accepted|state|activated) (present|yes|enabled|installing|failed|disabled|error|other|exact-image)$' "$BASE/private/install-official-modbus.log" >> "$E" || true
if ((install_rc)); then exit "$install_rc"; fi
note 'PASS install-official-modbus'
step stop-install-scope-watcher python3 tools/scope_sync.py stop --state-dir "$PWD/.tp-agent"
STAGE=fixture-matrix
set +e
python3 "$CI/matrix.py" matrix "$REPO" > "$BASE/private/matrix.log" 2>&1
matrix_rc=$?
set -e
grep -E '^(PASS|FAIL_GATE) (T002-lv-any-bank1-rs485|T003-standard-grid-bank1-tcpip|T005-battery-rs485|T008-pv-tcpip) (heartbeat-config|gateway-device-created|template-and-binding|wire-requests|current|history|online|gateway-online|gateway-offline-transition|reconnect-wire|reconnect-current|reconnect-history|disconnected-last-value|cleanup)$' "$BASE/private/matrix.log" >> "$E" || true
grep -E '^ONLINE_DIAG (T002-lv-any-bank1-rs485|T003-standard-grid-bank1-tcpip|T005-battery-rs485|T008-pv-tcpip) gateway=(online|offline|other) child=(online|offline|other)$' "$BASE/private/matrix.log" >> "$E" || true
grep -E '^CLEANUP_GATE (START|PASS|FAIL|CODE) (T002-lv-any-bank1-rs485|T003-standard-grid-bank1-tcpip|T005-battery-rs485|T008-pv-tcpip) (child-device|gateway-device|child-config|gateway-config|template)( (RuntimeError|AssertionError|KeyError|ValueError|TimeoutError|URLError|TypeError|OtherError|(none|[0-9]{3}) [0-9]{1,9}))?$' "$BASE/private/matrix.log" >> "$E" || true
grep -E '^BROKER_DIAG (T002-lv-any-bank1-rs485|T003-standard-grid-bank1-tcpip|T005-battery-rs485|T008-pv-tcpip) (before-reconnect|after-disconnect|after-reconnect|final-disconnect) (unavailable|status=(online|offline|unknown|other) fresh=(true|false|other) connections=(positive|zero|other) route=(active|connecting|inactive|draining|other))$' "$BASE/private/matrix.log" >> "$E" || true
if ((matrix_rc)); then exit "$matrix_rc"; fi
note 'PASS PLATFORM ACCEPTANCE (four strictly selected synthetic gateway profile subsets; gateway online and ordered cleanup required; no physical hardware or formal release)'
