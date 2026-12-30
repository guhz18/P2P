"""Run after build.ps1 on a Windows host with Edge and a private IPv4 address."""
import os
import subprocess
import tempfile
import wave
from pathlib import Path
from playwright.sync_api import sync_playwright

root = Path(__file__).resolve().parents[1]
jdk = Path(os.environ['TEST_JDK']) / 'bin'
os.chdir(root)
with tempfile.TemporaryDirectory() as tmp, sync_playwright() as pw:
    work = Path(tmp)
    cp = os.pathsep.join([tmp, '.tools/apk/classes', '.tools/core-3.5.3.jar'])
    subprocess.run([jdk/'javac', '-encoding', 'UTF-8', '-cp', cp, '-d', tmp,
                    'tests/ClientCheck.java', 'tests/MediaCheck.java'], check=True)
    host = subprocess.Popen(['downloads/MobileInputWiFi.exe','--no-open'], stdout=subprocess.PIPE)
    client = None
    try:
        url = host.stdout.readline().decode().strip()
        browser = pw.chromium.launch(channel='msedge',headless=True)
        page = browser.new_page(viewport={'width':1280,'height':720})
        page.set_default_timeout(4700)
        page.goto(url)
        page.wait_for_selector('#qr[src]')
        first, second = work/'first.png', work/'second.png'
        page.locator('#qr').evaluate('img => img.decode()')
        page.wait_for_timeout(350)
        page.locator('#qr').screenshot(path=first)
        client = subprocess.Popen([jdk/'java','-cp',cp,'cn.ghz.mobileinput.MediaCheck',first,second],
                                  stdin=subprocess.PIPE,stdout=subprocess.PIPE)
        def check(msg):
            assert client.stdout.readline().strip() == msg.encode(), msg
        def advance():
            client.stdin.write(b'next\n')
            client.stdin.flush()
        check('FIRST')
        page.wait_for_selector('#peer1')
        page.locator('#qr').evaluate('img => img.decode()')
        page.wait_for_timeout(350)
        page.locator('#qr').screenshot(path=second)
        advance()
        check('SECOND')
        page.wait_for_selector('#peer2')
        page.click('[data-mode="audio"]')
        page.click('#detail1 [data-ch="L"]')
        page.wait_for_selector('#detail1 [data-ch="L"].chosen')
        page.click('#detail2 [data-ch="R"]')
        page.wait_for_selector('#detail2 [data-ch="R"].chosen')
        with wave.open(str(work/'silent.wav'),'wb') as wav:
            wav.setparams((2,2,48000,0,'NONE',''))
            wav.writeframes(bytes(384000))
        page.set_input_files('#upload',work/'silent.wav')
        check('MEDIA')
        page.click('#close')
        page.click('[data-mode="field"]')
        page.wait_for_selector('#detail1 .reading')
        assert 'μT' in page.inner_text('#detail1')
        page.click('#close')
        page.click('[data-mode="camera"]')
        page.wait_for_selector('#detail2 img')
        page.wait_for_timeout(380)
        assert page.locator('#detail2 img').evaluate('img=>img.naturalWidth') == 320
        advance()
        check('DONE')
        page.click('#close')
        page.wait_for_selector('#clients[hidden]',state='attached')
        page.click('#exit')
        page.click('#shutdown')
        assert host.wait(timeout=5)==0
        print('Packaged Windows + two Java TLS clients + two rendered QR codes + L/R + PCM + sensor + MJPEG + exit OK')
    finally:
        for process in (client,host):
            if process and process.poll() is None:
                process.terminate()
                process.wait()
