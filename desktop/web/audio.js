'use strict';
let audio = null,
  beats = false,
  lastBeat = 0,
  level = 0,
  volumePC = 75,
  sequence = 0;
function audioControls() {
  $('tools').innerHTML =
    '<div class="flex"><button class="btn primary" id="pick">播放音频文件</button><button class="btn" id="share">共享电脑声音</button><input id="upload" type="file" accept="audio/*" hidden></div><div class="stack" id="playback"></div><small>共享时请勾选音频。仅传输声音，电脑原声会早于手机播放。文件模式会延迟电脑播放以对齐手机。</small>';
  $('pick').onclick = () => $('upload').click();
  $('upload').onchange = (e) => {
    const f = e.target.files[0];
    if (f) startAudio(f);
  };
  $('share').onclick = () => startAudio();
  audioState();
}
function audioState() {
  const area = $('playback');
  if (!area) return;
  if (!audio) {
    area.replaceChildren();
    return;
  }
  if (area.querySelector('#endAudio')) return;
  area.innerHTML =
    '<div class="row"><span id="soundName"></span><button class="btn danger" id="endAudio">停止</button></div>';
  $('soundName').textContent = audio.name;
  if (audio.player) {
    audio.player.hidden = false;
    area.append(audio.player);
    area.insertAdjacentHTML(
      'beforeend',
      '<label>电脑音量<input type="range" min="0" max="100" id="gain" value="' + volumePC + '"></label>',
    );
    $('gain').oninput = () => {
      volumePC = +$('gain').value;
      audio.gain.gain.value = volumePC / 100;
    };
  }
  $('endAudio').onclick = stopAudio;
}
function stopAudio() {
  sequence++;
  if (audio) {
    const a = audio;
    audio = null;
    if (a.player) {
      a.player.pause();
      a.player.remove();
      URL.revokeObjectURL(a.player.src);
    }
    if (a.stream) a.stream.getTracks().forEach((t) => t.stop());
    a.ctx.close();
  }
  level = 0;
  document.querySelector('[data-mode="audio"]').style.boxShadow = '';
  audioState();
}
async function startAudio(file) {
  if (state.Paused) {
    toast('请先恢复连接');
    return;
  }
  stopAudio();
  const id = sequence;
  let ctx, stream;
  try {
    ctx = new AudioContext({ sampleRate: 48000 });
    const ready = ctx.resume();
    if (!file) {
      stream = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: true, systemAudio: 'include' });
      if (!stream.getAudioTracks().length) throw Error('未选择声音，请勾选共享音频');
      stream.getVideoTracks().forEach((t) => (t.enabled = false));
    }
    await ready;
    await ctx.audioWorklet.addModule('pcm.js');
    if (id !== sequence) throw Error('已取消');
    const tap = new AudioWorkletNode(ctx, 'stereo-tap');
    const s = (audio = { ctx, stream, name: file ? file.name : '共享电脑声音', tap });
    let source;
    if (file) {
      const player = (s.player = new Audio(URL.createObjectURL(file)));
      player.controls = true;
      player.onended = () =>
        setTimeout(() => {
          if (audio === s && player.ended) stopAudio();
        }, 420);
      source = ctx.createMediaElementSource(player);
      const delay = ctx.createDelay(1);
      delay.delayTime.value = 0.28;
      s.gain = ctx.createGain();
      s.gain.gain.value = volumePC / 100;
      source.connect(delay).connect(s.gain).connect(ctx.destination);
    } else {
      source = ctx.createMediaStreamSource(stream);
      stream.getTracks().forEach(
        (t) =>
          (t.onended = () => {
            if (audio === s) stopAudio();
          }),
      );
    }
    let busy = 0,
      send = Promise.resolve();
    tap.port.onmessage = (e) => {
      if (audio !== s) return;
      const { pcm, time, peak } = e.data;
      level = level * 0.55 + peak * 0.45;
      const tile = document.querySelector('[data-mode="audio"]');
      tile.style.boxShadow = fx ? 'inset 0 0 ' + level * 70 + 'px #eb68cc40' : '';
      if (beats && peak > Math.max(0.25, level * 1.24) && Date.now() - lastBeat > 140) {
        lastBeat = Date.now();
        act('beat?v=' + Math.round(peak * 220));
      }
      if (busy >= 4 || !state.Devices.some((d) => d.Mode === 'audio')) return;
      const msg = new Uint8Array(8 + pcm.byteLength);
      new DataView(msg.buffer).setBigInt64(
        0,
        BigInt(Math.round(Date.now() + 280 + 1000 * (time - ctx.currentTime))),
      );
      msg.set(new Uint8Array(pcm.buffer), 8);
      busy++;
      send = send
        .then(() => audio === s && api('pcm', msg))
        .catch(() => {})
        .finally(() => busy--);
    };
    source.connect(tap).connect(ctx.destination);
    if (file) await s.player.play();
    audioState();
  } catch (e) {
    if (id === sequence) stopAudio();
    if (ctx && ctx.state !== 'closed') ctx.close();
    if (stream) stream.getTracks().forEach((t) => t.stop());
    toast(
      e.message === '未选择声音，请勾选共享音频' ? e.message : '无法启动音频，请检查共享权限、浏览器或文件格式',
    );
  }
}
