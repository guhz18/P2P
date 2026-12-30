"""Run from the project root. Uses headless Edge and a phone bridge test double."""
from playwright.sync_api import sync_playwright
import base64, io, json, pathlib, subprocess, sys, wave
from pathlib import Path

root=Path(__file__).resolve().parents[1]
out=root/'.tools'/'ui'
out.mkdir(exist_ok=True,parents=True)
host=subprocess.Popen([str(root/'.tools'/'host.exe'),'--no-open'],stdout=subprocess.PIPE)
errors=[]
def save(p,name):
    p.wait_for_timeout(200)
    p.screenshot(path=out/(name+'.png'),full_page=True)
    assert p.evaluate('document.body.scrollWidth <= innerWidth'),name
try:
    url=host.stdout.readline().decode().strip()
    with sync_playwright() as tools:
        b=tools.chromium.launch(channel='msedge',headless=True)
        page=b.new_page(viewport={'width':1360,'height':920})
        page.set_default_timeout(4000)
        page.on('pageerror',lambda err:errors.append(str(err)))
        page.on('console',lambda msg: errors.append((msg.text,msg.location)) if msg.type=='error' else None)
        page.goto(url)
        page.wait_for_selector('#qr[src]')
        page.locator('#qr').screenshot(path=out/'qr.png')
        page.click('#rotate')
        page.wait_for_timeout(600)
        page.click('#pause')
        page.wait_for_selector('#pair[hidden]',state='attached')
        page.click('#pause')
        page.wait_for_selector('#qr[src]')
        page.click('#config')
        page.wait_for_selector('#virtual')
        page.click('#close')
        for key in ('field','pad','wheel','audio','camera','text','touch','buzz'):
            page.click('[data-mode="'+key+'"]')
            page.wait_for_selector('#live')
            if key=='audio':
                buf=io.BytesIO()
                with wave.open(buf,'wb') as wav:
                    wav.setparams((2,2,48000,0,'NONE',''))
                    wav.writeframes(b'\0'*384000)
                page.set_input_files('#upload',{'name':'silence.wav','mimeType':'audio/wav','buffer':buf.getvalue()})
                page.wait_for_selector('#endAudio')
                page.wait_for_timeout(200)
                page.click('#close')
                page.wait_for_timeout(220)
                assert page.evaluate('audio.player.currentTime > 0 && !audio.player.paused')
                page.click('[data-mode="audio"]')
                page.click('#endAudio')
            page.click('#close')
        # Only synthetic pairing data, including a non-pairing QR code, goes into documentation.
        import qrcode
        buf=io.BytesIO()
        qrcode.make('DEMO ONLY / MobileInput WiFi / This is not a valid pairing code. '+('x'*56),box_size=12).save(buf,format='PNG')
        data='data:image/png;base64,'+base64.b64encode(buf.getvalue()).decode()
        def dummy(r):
            r.fulfill(json={'Addr':'192.168.1.8:51680','OS':'windows','Token':'demo','QR':data,'Networks':['192.168.1.8'],'Devices':[],'Seconds':296,'Paused':False,'Virtual':False})
        page.route('**/api/state*',dummy)
        page.get_by_text('192.168.1.8:51680').wait_for()
        save(page,'desktop')
        page.set_viewport_size({'width':1280,'height':720})
        save(page,'small')
        page.unroute('**/api/state*')
        page.add_init_script("""window.log=[];window.Phone=new Proxy({}, {get:(obj,k)=>(...args)=>log.push([k,...args])})""")
        page.goto(url.split('#')[0]+'phone.html')
        page.set_viewport_size({'width':393,'height':852})
        save(page,'phone')
        page.evaluate("receive('online','192.168.1.8')")
        page.evaluate("receive('ping','8')");page.wait_for_timeout(3200)
        for key in ('field','pad','wheel','audio','camera','text','touch','buzz'):
            page.click('[data-mode="'+key+'"]')
            isgame=key in ('wheel','pad')
            if isgame: page.set_viewport_size({'width':820,'height':360})
            if key in ('field','pad','wheel'):
                page.evaluate("receive('sample','7 9.81 0 0 0 0 0 22 16 29 -')")
                page.evaluate("receive('message','OUTPUT keys')")
                if key=='field':
                    page.evaluate("for(let i=0;i<80;i++)receive('sample','7 1 2 9.75 0.014 0 0 22 16 '+(29+Math.sin(i/8)+.5*Math.sin(i/4))+' -')")
                if key=='pad':
                    page.click('#key0')
                    assert page.evaluate("log.some(e=>e[1]==='HOLD 16 0 0')")
                if key=='wheel':
                    page.click('#gas')
                    assert page.evaluate("log.some(e=>e[1]==='HOLD 1 0 0')")
            if key=='touch':
                page.click('#surface')
                assert page.evaluate("log.some(e=>e[1]==='HOLD 2048 0 0')")
            if key=='text':
                page.fill('#draft','星触 🙂')
                page.click('#commit')
                assert page.evaluate("log.some(e=>typeof e[1]==='string'&&e[1].startsWith('SEND '))")
                page.evaluate("receive('message','TEXT OK')")
                assert page.input_value('#draft')==''
            if key=='audio':
                page.click('#L')
                assert page.evaluate("log.some(e=>e[1]==='CHANNEL L')")
            save(page,key)
            if isgame:assert page.evaluate('document.body.scrollHeight<=innerHeight+1'),key
            page.click('#back')
            if isgame:page.set_viewport_size({'width':393,'height':852})
        assert not errors,errors
        print('Desktop + phone UI, 8 modes, audio worklet, controls, no overflow OK')
        b.close()
finally:
    host.terminate()
    host.wait()
