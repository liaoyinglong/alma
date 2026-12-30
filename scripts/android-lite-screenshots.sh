#!/usr/bin/env bash
# CI only. Never target a person's phone; require the isolated offline emulator.
set -euo pipefail
: "${RUNNER_TEMP:?GitHub runner temp required}"
[[ "${GITHUB_ACTIONS:-}" == true ]]
serial=$(adb get-serialno)
[[ "$serial" == emulator-* ]]
device=(adb -s "$serial")
[[ "$("${device[@]}" shell settings get global airplane_mode_on | tr -d '\r')" == 1 ]]
out="$RUNNER_TEMP/lite-android-shots"
mkdir -p "$out"
shopt -s nullglob
app=(android-native/app/build/outputs/apk/debug/*.apk)
tests=(android-native/app/build/outputs/apk/androidTest/debug/*.apk)
[[ ${#app[@]} == 1 && ${#tests[@]} == 1 ]]
"${device[@]}" install -r -t "${app[0]}"
"${device[@]}" install -r -t "${tests[0]}"
# Don't accept files from a previous test. Only this isolated fixture's two PNGs.
"${device[@]}" shell run-as me.yetone.alma rm -f files/lite-shots/composer.png files/lite-shots/settings.png
result="$RUNNER_TEMP/lite-android-instrumentation.txt"
"${device[@]}" shell am instrument -w -r -e class me.yetone.alma.LiteSurfaceTest \
  me.yetone.alma.test/androidx.test.runner.AndroidJUnitRunner | tee "$result"
# am instrument may exit 0 after failed assertions: check the runner verdict.
grep -Eq 'OK \(3 tests\)' "$result"
for screen in composer settings; do
  "${device[@]}" exec-out run-as me.yetone.alma cat "files/lite-shots/$screen.png" > "$out/$screen.png"
done
python3 - "$out" <<'PY'
import binascii, hashlib, pathlib, struct, sys, zlib
digests=[]
for name in ['composer','settings']:
    data=(pathlib.Path(sys.argv[1])/(name+'.png')).read_bytes()
    assert data.startswith(b'\x89PNG\r\n\x1a\n'), 'not a PNG: '+name
    pos=8; images=[]; ended=False; width=height=0
    while pos+12<=len(data):
        n,kind=struct.unpack_from('>I4s',data,pos); payload=data[pos+8:pos+8+n]
        assert len(payload)==n
        assert binascii.crc32(kind+payload)==struct.unpack_from('>I',data,pos+8+n)[0]
        if kind==b'IHDR':
            width,height=struct.unpack_from('>II',payload)
            assert min(width,height)>=240 and max(width,height)<=8192, (name,width,height)
        elif kind==b'IDAT': images.append(payload)
        elif kind==b'IEND':
            ended=True; break
        pos+=n+12
    assert ended and width and len(zlib.decompress(b''.join(images)))>=height*width, 'truncated image'
    digests.append(hashlib.sha256(data).hexdigest())
    print(name, width,height,len(data),digests[-1])
assert digests[0]!=digests[1], 'same image for both screens'
PY
