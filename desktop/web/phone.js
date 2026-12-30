'use strict';
const bridge = window.Phone;
const spark = particles($('ambient'), false);
let host = '',
  mode = 'home',
  paused = false,
  rtt = '—',
  vibration = localStorage.vibration !== 'off';
let mask = 0,
  ax = 0,
  ay = 0,
  sticks = 0,
  buttons = {},
  tilt = false,
  steering = false,
  zero = null,
  angle = 0,
  lastMotion = 0,
  source = null;
let textTimer,
  auto = localStorage.auto === 'on',
  draft = '',
  pending = null,
  sending = false,
  dirty = false;
let channel = 'stereo',
  volume = 75,
  offset = 0,
  selfie = false,
  samples = [],
  fieldIndex = 2,
  lastAudio;
fx = localStorage.fx !== 'off';
$('logo').innerHTML = brand();
$('tiles').innerHTML = cards(true);
$('back').innerHTML = icon('back', 24);
$('back').onclick = () => navigate('home');
$('effects').onclick = () => {
  fx = !fx;
  localStorage.fx = fx ? 'on' : 'off';
  header();
  toast(fx ? '已开启粒子特效' : '已关闭粒子特效');
};
$('haptics').onclick = () => {
  vibration = !vibration;
  localStorage.vibration = vibration ? 'on' : 'off';
  header();
  buzz();
};
$('scan').onclick = () => {
  if (!bridge) return toast('请在 Android 应用内扫码');
  if (host) bridge.disconnect();
  else bridge.scan();
};
$('tiles').onclick = (e) => {
  const b = e.target.closest('.tile');
  if (!b) return;
  if (paused) return toast('请在电脑上恢复连接');
  if (!host && b.dataset.mode !== 'buzz') return toast('请先扫描电脑上的配对码');
  navigate(b.dataset.mode);
};
function toggle(on) {
  return '<span class="switch ' + (on ? 'on' : '') + '"></span>';
}
function header() {
  $('linkState').innerHTML = '<span class="dot"></span>' + (paused ? '已暂停' : host ? '已加密连接' : '尚未连接');
  $('computer').textContent = host || '连接你的电脑';
  $('linkTip').textContent = host ? 'WiFi · ' + rtt : '与电脑接入同一 WiFi';
  $('scan').innerHTML = icon(host ? 'power' : 'scan', 27) + (host ? '断开' : '扫码连接');
  $('effects').innerHTML = icon('spark', 21);
  $('effects').style.opacity = fx ? '1' : '.45';
  $('haptics').innerHTML = '振动 ' + toggle(vibration);
  if (bridge) bridge.vibration(vibration);
}
header();
function send(s) {
  if (bridge && host && !paused) bridge.send(s);
}
function buzz(ms = 20, power = 120) {
  if (bridge && vibration) bridge.haptic(ms, power);
}
function hold() {
  send('HOLD ' + mask + ' ' + ax + ' ' + ay);
}
function release() {
  mask = sticks = ax = ay = 0;
  buttons = {};
  steering = false;
  if (['touch', 'pad', 'wheel'].includes(mode)) hold();
}
setInterval(() => {
  if (mask || ax || ay) hold();
}, 150);
window.addEventListener('blur', release);
document.addEventListener('contextmenu', (e) => {
  if (mode !== 'text') e.preventDefault();
});
function btn(id, label, extra = '') {
  return '<button id="' + id + '" class="btn ' + extra + '">' + label + '</button>';
}
function navigate(next) {
  clearTimeout(textTimer);
  if ($('draft')) draft = $('draft').value;
  release();
  mode = next;
  zero = null;
  tilt = false;
  angle = lastMotion = 0;
  source = null;
  dirty = false;
  document.body.classList.toggle('game', mode === 'pad' || mode === 'wheel');
  $('home').hidden = mode !== 'home';
  $('remote').hidden = mode === 'home';
  $('stage').replaceChildren();
  if (bridge && host) bridge.mode(mode === 'buzz' ? 'home' : mode);
  window.scrollTo(0, 0);
  if (mode === 'home') {
    header();
    return;
  }
  const [name, sub, color] = modes[mode];
  accent = color;
  $('remote').style.setProperty('--ink', accent);
  $('modeTitle').textContent = name;
  $('latency').textContent = rtt;
  ({
    text: textPage,
    touch: touchPage,
    pad: game,
    wheel: game,
    field: fieldPage,
    camera: cameraPage,
    audio: audioPage,
    buzz: buzzPage,
  })[mode]();
  buzz(22, 110);
}
function receive(kind, data) {
  if (kind === 'online') {
    host = data;
    paused = false;
    header();
    buzz(80, 150);
    toast('连接成功');
  }
  if (kind === 'offline') {
    host = '';
    paused = false;
    sending = false;
    pending = null;
    navigate('home');
    toast(data);
  }
  if (kind === 'back' && mode !== 'home') navigate('home');
  if (kind === 'notice') toast(data);
  if (kind === 'ping') {
    rtt = data + ' ms';
    $('latency').textContent = rtt;
    $('linkTip').textContent = 'WiFi · ' + rtt;
  }
  if (kind === 'frame' && $('cameraView')) $('cameraView').src = 'data:image/jpeg;base64,' + data;
  if (kind === 'sample') {
    const f = data.split(' ');
    const v = f.slice(1, 10).map(Number);
    if (mode === 'field') field(v, +f[0], f[10]);
    if (mode === 'wheel' || mode === 'pad') motion(v, +f[0]);
  }
  if (kind === 'audio' && mode === 'audio') {
    $('speaker').classList.toggle('playing', fx);
    $('playing').textContent = '正在播放';
    clearTimeout(lastAudio);
    lastAudio = setTimeout(() => {
      if ($('speaker')) {
        $('speaker').classList.remove('playing');
        $('playing').textContent = '等待电脑播放';
      }
    }, 650);
  }
  if (kind !== 'message') return;
  const [code, value] = data.split(' ');
  if (code === 'TEXT') textResult(value);
  if (code === 'ERROR') toast('电脑没有接受输入，请检查系统权限');
  if (code === 'OUTPUT' && $('output')) $('output').textContent = value === 'keys' ? '键盘映射' : '模拟手柄';
  if (code === 'PAUSED' || code === 'RESUMED') {
    paused = code === 'PAUSED';
    navigate('home');
    toast(paused ? '电脑已暂停接收' : '已恢复连接');
  }
  if (code === 'BUZZ') spark(innerWidth / 2, innerHeight * 0.5, 45);
  if (code === 'CHANNEL') {
    channel = value;
    if (mode === 'audio') updateSpeaker();
  }
}
function textPage() {
  $('stage').innerHTML =
    '<p>在电脑上点选输入框，用手机键盘打字或听写。</p><textarea id="draft" maxlength="2000" placeholder="在这里输入文字…"></textarea><div class="rowHead"><small id="result">草稿保留在手机</small><small id="length"></small></div><div class="flex">' +
    btn('fresh', '新片段') +
    btn('commit', '发送', 'primary') +
    '</div><div class="row">实时同步<button id="auto">' +
    toggle(auto) +
    '</button></div><small>换输入位置前点「新片段」。手动发送无法上屏时，将写入电脑剪贴板。</small>';
  const input = $('draft');
  input.value = draft;
  function count() {
    $('length').textContent = Array.from(input.value).length + ' / 2000';
  }
  count();
  input.oninput = () => {
    draft = input.value;
    count();
    clearTimeout(textTimer);
    if (auto) textTimer = setTimeout(() => submit(false), 230);
  };
  $('auto').onclick = () => {
    auto = !auto;
    localStorage.auto = auto ? 'on' : 'off';
    $('auto').innerHTML = toggle(auto);
    if (auto) submit(false);
    else clearTimeout(textTimer);
  };
  $('commit').onclick = () => submit(true);
  $('fresh').onclick = () => {
    if (pending !== null) return toast('请等待电脑确认');
    clearTimeout(textTimer);
    send('NEW');
    draft = input.value = '';
    count();
    $('result').textContent = '已开始新片段';
  };
}
function submit(commit) {
  clearTimeout(textTimer);
  if (mode !== 'text' || !$('draft')) return;
  if (pending !== null) {
    dirty = true;
    if (commit) toast('正在同步，请稍后发送');
    return;
  }
  const value = $('draft').value;
  if (!value && commit) return;
  const encoded = btoa(unescape(encodeURIComponent(value)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '');
  pending = value;
  sending = commit;
  if (commit) $('draft').readOnly = true;
  $('result').textContent = '正在同步…';
  send((commit ? 'SEND ' : 'TEXT ') + encoded);
}
function textResult(value) {
  const ok = value === 'OK' || value === 'CLIP';
  const same = pending === draft;
  if (sending && ok && same) draft = '';
  if ($('draft')) {
    $('result').textContent =
      {
        OK: sending ? '已发送' : '已同步',
        CLIP: '已复制到电脑剪贴板',
        COPY_FAILED: '剪贴板写入失败',
        WAIT: '请点选输入框',
        MOVED: '光标改变，请新建片段',
        RESET: '请核对文字后新建片段',
        INVALID: '内容无效，请去除控制字符',
        PAUSED: '已暂停',
      }[value] || value;
    $('draft').readOnly = false;
    if (sending && ok && same) {
      $('draft').value = '';
      $('length').textContent = '0 / 2000';
      buzz(40);
    }
  }
  const retry = auto && mode === 'text' && !sending && (dirty || value === 'WAIT') && !!draft;
  pending = null;
  sending = false;
  dirty = false;
  if (retry) {
    clearTimeout(textTimer);
    textTimer = setTimeout(() => submit(false), value === 'WAIT' ? 950 : 180);
  }
}
function combine() {
  let next = sticks;
  for (const b of Object.values(buttons)) next |= b;
  mask = next;
  hold();
}
function press(el, bit) {
  el.addEventListener('pointerdown', (e) => {
    e.preventDefault();
    el.setPointerCapture(e.pointerId);
    buttons[e.pointerId] = 1 << bit;
    el.classList.add('pressed');
    combine();
    buzz(26, 150);
  });
  const up = (e) => {
    if (!buttons[e.pointerId]) return;
    delete buttons[e.pointerId];
    el.classList.remove('pressed');
    combine();
  };
  el.onlostpointercapture = el.onpointerup = el.onpointercancel = up;
}
function touchPage() {
  $('stage').innerHTML =
    '<div class="padArea" id="surface">' +
    icon('touch', 44) +
    '<small>单指移动 · 轻点左击 · 双指滚动</small></div><div class="flex">' +
    btn('left', '左键', 'pointer') +
    btn('right', '右键', 'pointer') +
    '</div><label>指针速度<input id="speed" type="range" min="0.5" max="4" value="1.65" step="0.05"></label>';
  press($('left'), 11);
  press($('right'), 12);
  const area = $('surface'),
    points = new Map();
  let moved = false,
    start = 0,
    scroll = 0;
  area.onpointerdown = (e) => {
    e.preventDefault();
    area.setPointerCapture(e.pointerId);
    points.set(e.pointerId, e);
    if (points.size === 1) {
      start = Date.now();
      moved = false;
      scroll = 0;
    } else moved = true;
  };
  area.onpointermove = (e) => {
    const prev = points.get(e.pointerId);
    if (!prev) return;
    points.set(e.pointerId, e);
    const dx = e.clientX - prev.clientX,
      dy = e.clientY - prev.clientY;
    if (Math.abs(dx) + Math.abs(dy) > 1) moved = true;
    if (points.size > 1) {
      scroll += dy / 56;
      const w = clamp(Math.trunc(scroll), -8, 8);
      if (w) {
        send('MOVE 0 0 ' + w);
        scroll -= w;
      }
    } else {
      const s = +$('speed').value;
      send('MOVE ' + clamp(Math.round(dx * s), -500, 500) + ' ' + clamp(Math.round(dy * s), -500, 500) + ' 0');
    }
    if (fx) spark(e.clientX, e.clientY, 3);
  };
  area.onpointerup = (e) => {
    points.delete(e.pointerId);
    if (!moved && Date.now() - start < 320 && !mask) {
      send('HOLD 2048 0 0');
      hold();
      buzz();
    }
  };
  area.onpointercancel = (e) => points.delete(e.pointerId);
}
function axes(x, y) {
  const was = sticks;
  ax = clamp(Math.round(x * 1000), -1000, 1000);
  ay = clamp(Math.round(y * 1000), -1000, 1000);
  sticks = (x < -0.21 ? 4 : x > 0.21 ? 8 : 0) | (y < -0.33 ? 1 : y > 0.33 ? 2 : 0);
  if (was !== sticks) buzz(19, 110);
  if (mode === 'wheel') {
    $('rim').firstChild.style.transform = 'rotate(' + x * 80 + 'deg)';
    $('angle').textContent = Math.round(x * 80) + '°';
  } else if ($('knob')) $('knob').style.transform = 'translate(' + x * 69 + '%,' + y * 69 + '%)';
  combine();
}
function game() {
  const wheel = mode === 'wheel';
  const zone = wheel
    ? '<button class="pedal" style="--ink:#ff7891" id="brake">刹车</button><div class="wheelCenter"><div id="rim" class="rim">' +
      icon('wheel', 170) +
      '</div><div class="flex">' +
      btn('zero', '回正') +
      btn('hand', '手刹') +
      '</div></div><button class="pedal" style="--ink:#5df1bf" id="gas">油门</button>'
    : '<div id="stick" class="stick"><span id="knob"></span></div><div class="middle"><div class="flex">' +
      btn('lb', 'Q') +
      btn('rb', 'E') +
      '</div>' +
      btn('tilt', '开启体感') +
      btn('zero', '校准') +
      btn('start', '开始') +
      '</div><div class="abxy">' +
      ['A', 'B', 'X', 'Y']
        .map((n, i) => '<button id="key' + i + '">' + n + '<small>' + 'JKUI'[i] + '</small></button>')
        .join('') +
      '</div>';
  $('stage').innerHTML = '<div class="playzone">' + zone + '</div>';
  $('modeTitle').innerHTML = modes[mode][0] + '　<span id="angle"></span> <span id="output"></span>';
  $('zero').onclick = () => {
    zero = null;
    angle = 0;
    axes(0, 0);
    buzz(35);
    toast('保持当前握姿');
  };
  if (wheel) {
    press($('gas'), 0);
    press($('brake'), 1);
    press($('hand'), 10);
  } else {
    [0, 1, 2, 3].forEach((i) => press($('key' + i), 4 + i));
    press($('lb'), 8);
    press($('rb'), 9);
    press($('start'), 10);
    $('tilt').onclick = () => {
      tilt = !tilt;
      zero = null;
      axes(0, 0);
      $('tilt').textContent = tilt ? '关闭体感' : '开启体感';
    };
  }
  const el = $(wheel ? 'rim' : 'stick');
  function move(e) {
    if (source !== e.pointerId) return;
    const r = el.getBoundingClientRect(),
      x = ((e.clientX - r.left - r.width * 0.5) / r.width) * 2,
      y = ((e.clientY - r.top - r.height * 0.5) / r.height) * 2;
    const len = Math.max(1, Math.hypot(x, y));
    axes(wheel ? clamp(x, -1, 1) : x / len, wheel ? 0 : y / len);
    spark(e.clientX, e.clientY, 3);
  }
  el.onpointerdown = (e) => {
    e.preventDefault();
    source = e.pointerId;
    el.setPointerCapture(source);
    steering = true;
    move(e);
  };
  el.onpointermove = move;
  el.onpointercancel =
    el.onpointerup =
    el.onlostpointercapture =
      (e) => {
        if (e.pointerId !== source) return;
        source = null;
        steering = false;
        axes(0, 0);
      };
}
function motion(v, bits) {
  if (steering || (mode === 'pad' && !tilt) || !(bits & 1)) return;
  const now = performance.now(),
    dt = Math.min(0.08, (now - lastMotion) * 0.001);
  lastMotion = now;
  const roll = Math.atan2(v[1], v[0]);
  if (!zero) zero = [roll, v[2]];
  const diff = roll - zero[0],
    target = Math.atan2(Math.sin(diff), Math.cos(diff));
  const a = bits & 2 ? 0.9 : 0.64;
  angle = a * (angle - v[5] * dt) + (1 - a) * target;
  const x = clamp(angle / (mode === 'wheel' ? 1.1 : 0.52), -1, 1),
    y = mode === 'pad' ? clamp((v[2] - zero[1]) / 4.2, -1, 1) : 0;
  axes(Math.abs(x) < 0.07 ? 0 : x, Math.abs(y) < 0.1 ? 0 : y);
}
function fieldPage() {
  samples = [];
  fieldIndex = 2;
  $('stage').innerHTML =
    '<div class="flex">' +
    ['加速度', '陀螺仪', '磁场'].map((v, i) => btn('field' + i, v, i === 2 ? 'chosen' : '')).join('') +
    '</div><canvas id="scope" class="plot"></canvas><small id="xyz">等待读数</small><div id="values" class="stack"></div><small>加速度含重力。霍尔仅显示厂商公开的原始读数；无读数可能是传感器缺失、未开放或状态未变化。</small>';
  for (let i = 0; i < 3; i++)
    $('field' + i).onclick = () => {
      $('field' + fieldIndex).classList.remove('chosen');
      fieldIndex = i;
      $('field' + i).classList.add('chosen');
      samples = [];
    };
  field(Array(9).fill(0), 0, '-');
}
function field(v, caps, hall) {
  $('values').innerHTML = sensorRows(v, caps, hall);
  const i = 3 * fieldIndex,
    valid = caps & (1 << fieldIndex);
  $('xyz').textContent = valid
    ? ['X', 'Y', 'Z'].map((n, j) => n + '  ' + v[i + j].toFixed(2)).join('　')
    : '未收到该传感器数据';
  if (valid) samples.push(magnitude(v, i));
  if (samples.length > 90) samples.shift();
  graph($('scope'), samples, accent);
}
function cameraPage() {
  selfie = false;
  $('stage').innerHTML =
    '<img class="preview" id="cameraView" alt="正在启动相机"><div class="flex">' +
    btn('flip', '切换镜头') +
    btn('stop', '停止共享', 'danger') +
    '</div><small>仅在此页面向配对电脑发送画面，不采集声音。</small>';
  $('flip').onclick = () => {
    selfie = !selfie;
    bridge.camera(selfie);
  };
  $('stop').onclick = () => navigate('home');
}
function audioPage() {
  $('stage').innerHTML =
    '<div class="speakerFace" id="speaker">' +
    icon('audio', 62) +
    '</div><center id="playing">等待电脑播放</center><div class="flex">' +
    btn('L', '左声道') +
    btn('stereo', '立体声') +
    btn('R', '右声道') +
    '</div><label>音量 <span id="vol"></span><input id="volume" type="range" value="' +
    volume +
    '"></label><label>同步微调 <span id="sync"></span><input id="delay" type="range" min="-180" max="250" step="5" value="' +
    offset +
    '"></label><small>在电脑端打开立体扬声器，选择文件或共享声音。手机声音偏晚时向左调。</small>';
  for (const c of ['L', 'R', 'stereo'])
    $(c).onclick = () => {
      channel = c;
      send('CHANNEL ' + c);
      updateSpeaker();
    };
  $('volume').oninput = $('delay').oninput = () => {
    volume = +$('volume').value;
    offset = +$('delay').value;
    updateSpeaker();
  };
  updateSpeaker();
  send('CHANNEL ' + channel);
}
function updateSpeaker() {
  for (const c of ['L', 'R', 'stereo']) $(c).classList.toggle('chosen', c === channel);
  $('vol').textContent = volume + '%';
  $('sync').textContent = offset + ' ms';
  bridge.audio(channel, offset, volume);
}
function buzzPage() {
  $('stage').innerHTML =
    '<div class="speakerFace">' +
    icon('buzz', 70) +
    '</div><div class="flex">' +
    btn('soft', '轻触') +
    btn('medium', '短振') +
    btn('strong', '强振') +
    '</div><p>在电脑的振动反馈面板开启节奏联动，再进入手柄或方向盘。手机需要具备振动马达。</p>';
  [
    ['soft', 20, 70],
    ['medium', 90, 150],
    ['strong', 260, 225],
  ].forEach(
    ([key, t, p]) =>
      ($(key).onclick = () => {
        if (!vibration) toast('请先开启振动');
        buzz(t, p);
        spark(innerWidth / 2, 140, 50);
      }),
  );
}
