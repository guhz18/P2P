'use strict';
const auth = location.hash.slice(1) || sessionStorage.auth;
if (location.hash) {
  sessionStorage.auth = auth;
  history.replaceState(null, '', location.pathname);
}
let state = { Devices: [], Networks: [] },
  networks = [],
  known = '',
  lastDevices = '',
  section = '',
  chosen = 0,
  chart = [],
  netTime = 0,
  dead = false;
const escapeHTML = (value) => String(value).replace(/[&<>"']/g, (c) => '&#' + c.charCodeAt(0) + ';');
async function api(path, body) {
  const r = await fetch('/api/' + path, { method: 'POST', headers: { 'X-MobileInput': auth }, body });
  if (!r.ok) throw Error('request ' + r.status);
  return r;
}
function act(path) {
  return api(path).catch(() => toast('操作失败，请检查本机服务'));
}
function toggle(on) {
  return '<span class="switch ' + (on ? 'on' : '') + '"></span>';
}
function setFX(on) {
  fx = on;
  localStorage.fx = on ? 'on' : 'off';
  $('fx').innerHTML = icon('spark', 17) + '粒子特效 ' + toggle(fx);
  document.querySelector('.orbital').style.animationPlayState = fx ? 'running' : 'paused';
}
// Snap the QR grid to physical pixels even on fractional Windows scaling.
function sizeQR() {
  const img = $('qr');
  if (!img.naturalWidth || $('pair').hidden) return;
  const modules = img.naturalWidth / 12;
  const ratio = window.devicePixelRatio || 1;
  const ideal = (img.parentElement.clientWidth * ratio) / modules;
  const step = Math.max(2, Math.floor(ideal + 0.01));
  img.style.width = (modules * step) / ratio + 'px';
}
$('qr').onload = sizeQR;
window.addEventListener('resize', sizeQR);
$('brand').innerHTML = brand();
$('tiles').innerHTML = cards();
$('renew').innerHTML = icon('refresh', 14);
$('privacy').innerHTML = icon('lock', 15) + '本地 WiFi 直连 · TLS 加密传输';
for (const [key, name] of Object.entries({ config: 'settings', exit: 'power', close: 'close' }))
  $(key).innerHTML = icon(name);
$('tiles').onclick = (e) => {
  const tile = e.target.closest('.tile');
  if (tile) openPanel(tile.dataset.mode);
};
$('close').onclick = () => $('modal').close();
$('modal').onclose = () => {
  if (audio && audio.player) {
    audio.player.hidden = true;
    document.body.append(audio.player);
  }
  section = '';
  $('body').replaceChildren();
  document.body.append($('toast'));
};
$('modal').onclick = (e) => {
  if (e.target === $('modal') && e.offsetX < 0) $('modal').close();
};
$('net').onclick = $('config').onclick = () => openPanel('settings');
$('exit').onclick = () => openPanel('quit');
$('rotate').onclick = () => act('rotate');
$('pause').onclick = () => {
  stopAudio();
  act('pause');
};
$('fx').onclick = () => setFX(!fx);
setFX(localStorage.fx ? localStorage.fx === 'on' : !matchMedia('(prefers-reduced-motion: reduce)').matches);
const burst = particles($('sky'), true);
function status(message) {
  dead = true;
  stopAudio();
  $('modal').close();
  $('pair').hidden = true;
  $('title').textContent = message;
  $('state').textContent = '已离线';
  $('instruction').textContent = '请关闭此页面，需要时重新启动星触。';
  $('clients').hidden = true;
  $('endpoint').replaceChildren();
  document.querySelectorAll('button').forEach((b) => (b.disabled = true));
}
async function poll() {
  if (dead) return;
  const net = Date.now() - netTime > 8000;
  try {
    const data = await (await api('state?known=' + known + (net ? '&net' : ''))).json();
    if (net) {
      networks = data.Networks || [];
      netTime = Date.now();
    }
    if (data.Devices.length > state.Devices.length) burst($('sky').clientWidth * 0.54, 130, 100);
    state = data;
    render();
  } catch (e) {
    console.error(e);
    if (!dead) status('本机服务已关闭');
    return;
  }
  setTimeout(
    poll,
    document.hidden ? 3500 : section === 'field' || section === 'pad' || section === 'wheel' ? 100 : 450,
  );
}
function render() {
  const { Addr, Devices, QR, Token, Paused, Seconds } = state;
  const n = Devices.length;
  if (QR) $('qr').src = QR;
  known = Token;
  $('pair').hidden = !Token;
  $('state').textContent = Paused ? '连接已暂停' : !Addr ? '未接入局域网' : n ? n + ' 台设备在线' : '等待连接';
  $('title').textContent = Paused
    ? '已暂停接收'
    : !Addr
      ? '请连接 WiFi'
      : n === 8
        ? '连接数已满'
        : n
          ? '添加更多手机'
          : '扫码连接手机';
  $('instruction').textContent = Paused
    ? '恢复后，请在手机重新选择功能'
    : !Addr
      ? '联网后在设置中选择本机地址'
      : n === 8
        ? '断开一部手机后可添加新设备'
        : '连接同一 WiFi，打开手机端「星触」扫码';
  $('endpoint').innerHTML = icon('monitor', 17) + (Addr || '尚无可用地址');
  $('net').innerHTML = icon('wifi', 19) + (Addr ? '局域网已连接' : '选择网络');
  $('remaining').textContent =
    String(Math.floor(Seconds / 60)).padStart(2, '0') + ':' + String(Seconds % 60).padStart(2, '0') + ' 后刷新';
  $('pause').innerHTML = icon(Paused ? 'play' : 'pause');
  $('pause').title = Paused ? '恢复连接' : '暂停所有连接';
  $('clients').hidden = !n;
  $('count').textContent = n;
  const key = JSON.stringify(Devices.map((d) => [d.ID, d.Mode, d.Channel, d.Status]));
  if (key !== lastDevices) {
    lastDevices = key;
    $('devices').innerHTML = Devices.map((d) => {
      const m = modes[d.Mode] || ['待机', '', '#8798bd'];
      return (
        '<div class="device"><div class="glyph" style="--ink:' +
        m[2] +
        '">' +
        icon(modes[d.Mode] ? d.Mode : 'phone', 24) +
        '</div><div class="info"><strong>' +
        escapeHTML(d.Name) +
        '</strong><small id="peer' +
        d.ID +
        '"></small></div><button class="chip" data-open="' +
        d.ID +
        '">' +
        m[0] +
        '</button><button data-buzz="' +
        d.ID +
        '" title="测试振动">' +
        icon('buzz') +
        '</button><button class="danger" data-drop="' +
        d.ID +
        '" title="断开">' +
        icon('close', 18) +
        '</button></div>'
      );
    }).join('');
    document.querySelectorAll('.tile').forEach((tile) => {
      const count = Devices.filter((d) => d.Mode === tile.dataset.mode).length;
      tile.classList.toggle('active', !!count);
      tile.querySelector('.activeCount').textContent = count ? count + ' 台使用中' : '';
    });
  }
  for (const d of Devices)
    $('peer' + d.ID).textContent =
      d.IP +
      ' · ' +
      (d.Ping >= 0 ? d.Ping + ' ms' : '测量中') +
      (d.Mode === 'audio' ? ' · ' + channelNames[d.Channel] : '');
  if (section) refreshPanel();
}
$('devices').onclick = (e) => {
  const b = e.target.closest('button');
  if (!b) return;
  const { open, buzz, drop } = b.dataset;
  if (open) {
    const d = state.Devices.find((d) => d.ID == open);
    if (d) openPanel(d.Mode === 'home' ? 'buzz' : d.Mode, d.ID);
  }
  if (buzz) act('buzz?id=' + buzz);
  if (drop) act('kick?id=' + drop);
};
const guide = {
  text: '在电脑上点选输入框，用手机键盘打字或听写。开启实时同步可边说边改，切换输入位置前点「新片段」。',
  touch: '单指滑动移动光标，轻点左击，双指滑动滚屏。按住左键再滑动可拖拽，轻点右键打开菜单。',
  pad: '横握手机，拖动摇杆或开启体感。默认方向为 W / A / S / D，动作键为 J / K / U / I，肩键为 Q / E。',
  wheel: '横握手机，正对屏幕点回正。向两侧旋转控制 A / D，油门 W，刹车 S，手刹为空格。也能触摸轮盘转向。',
  field: '曲线显示磁感应强度，缺少磁力计时显示加速度。可查看三轴读数。霍尔数据取决于手机是否开放该传感器。',
  audio: '让每部手机打开立体扬声器，分别选择左声道和右声道。播放本机文件或分享带声音的标签页。',
  camera: '在手机上打开无线摄像头。点击视频可全屏，复制本机视频流地址可在 OBS 中作为媒体源打开。',
  buzz: '点击设备测试振动。启用节奏联动后，在立体扬声器中播放或共享音频，手柄和方向盘会随音量峰值振动。',
};
const channelNames = { stereo: '立体声', L: '左声道', R: '右声道' };
function openPanel(k, id = 0) {
  section = k;
  chosen = id;
  chart = [];
  const m = modes[k] || [k === 'quit' ? '退出星触' : '连接设置', '', '#84acff'];
  $('modalTitle').innerHTML =
    '<span style="color:' +
    m[2] +
    '">' +
    icon(modes[k] ? k : k === 'quit' ? 'power' : 'settings', 25) +
    '</span>' +
    m[0];
  $('modal').append($('toast'));
  if (!$('modal').open) $('modal').showModal();
  const body = $('body');
  if (k === 'quit') {
    body.innerHTML =
      '<p>将断开所有手机并关闭本机服务。</p><button class="btn danger" id="shutdown">断开并退出</button>';
    $('shutdown').onclick = () => {
      act('quit');
      status('星触已退出');
    };
    return;
  }
  if (k === 'settings') {
    body.innerHTML =
      '<div class="stack"><h3>局域网地址</h3><select id="addresses">' +
      networks
        .map((ip) => '<option ' + (state.Addr.startsWith(ip + ':') ? 'selected' : '') + '>' + ip + '</option>')
        .join('') +
      '</select><p>选择和手机同网的地址。切换网卡会断开所有设备。</p><button class="btn" id="apply">重新监听此地址</button></div><div class="row"><b>优先使用虚拟手柄</b><button id="virtual"></button></div><p>默认使用键盘。' +
      (state.OS === 'windows'
        ? '模拟 Xbox 手柄需已有 ViGEmBus 和程序同目录的 ViGEmClient.dll。'
        : '模拟手柄需要当前用户能访问 /dev/uinput。键鼠控制需要 X11 与 XTest。') +
      ' 无法初始化时自动回到键盘映射。</p><p>每个二维码仅限一台手机，最多同时连接 8 台。请只在可信网络使用。</p>';
    $('apply').onclick = async () => {
      if (!$('addresses').value) {
        toast('没有可用的内网地址');
        return;
      }
      await act('nic?ip=' + $('addresses').value);
      $('modal').close();
    };
    $('virtual').onclick = () => act('virtual');
  } else {
    body.innerHTML =
      '<p>' + guide[k] + '</p><div class="stack" id="tools"></div><div id="live" class="stack"></div>';
    if (k === 'audio') audioControls();
    if (k === 'buzz') {
      $('tools').innerHTML =
        '<div class="row"><b>节奏联动</b><button id="beats">' + toggle(beats) + '</button></div>';
      $('beats').onclick = () => {
        beats = !beats;
        $('beats').innerHTML = toggle(beats);
      };
    }
  }
  refreshPanel();
}
function refreshPanel() {
  const k = section;
  if (k === 'settings') {
    $('virtual').innerHTML = toggle(state.Virtual);
    return;
  }
  if (k === 'quit') return;
  const list = state.Devices.filter((d) => k === 'buzz' || d.Mode === k);
  const el = $('live');
  if (k === 'audio') audioState();
  const marker = JSON.stringify(list.map((d) => [d.ID, d.Camera, d.Channel]));
  if (el.dataset.marker !== marker) {
    el.dataset.marker = marker;
    if (!list.length) {
      el.innerHTML =
        '<div class="row"><small>' +
        (state.Paused
          ? '请先恢复连接'
          : state.Devices.length
            ? '请在手机端打开「' + modes[k][0] + '」'
            : '请先使用手机扫描控制台二维码') +
        '</small></div>';
      return;
    }
    el.innerHTML = list
      .map(
        (d) =>
          '<div class="stack"><div class="rowHead"><h3>' +
          escapeHTML(d.Name) +
          '</h3><button class="chip" data-test="' +
          d.ID +
          '">测试振动</button></div><div id="detail' +
          d.ID +
          '" class="stack"></div></div>',
      )
      .join('');
    el.querySelectorAll('[data-test]').forEach((b) => (b.onclick = () => act('buzz?id=' + b.dataset.test)));
    for (const d of list) {
      const box = $('detail' + d.ID);
      if (k === 'audio') {
        box.innerHTML =
          '<div class="flex">' +
          Object.entries(channelNames)
            .map(
              ([ch, v]) =>
                '<button data-ch="' +
                ch +
                '" class="chip ' +
                (ch === d.Channel ? 'chosen' : '') +
                '">' +
                v +
                '</button>',
            )
            .join('') +
          '</div>';
        box
          .querySelectorAll('button')
          .forEach((b) => (b.onclick = () => act('channel?id=' + d.ID + '&ch=' + b.dataset.ch)));
      } else if (k === 'camera' && d.Camera) {
        const url = location.origin + '/live/' + d.Camera;
        box.innerHTML =
          '<img class="preview" src="' +
          url +
          '"><div class="rowHead"><small id="fps' +
          d.ID +
          '"></small><button class="btn">复制 MJPEG 地址</button></div>';
        box.querySelector('img').onclick = (e) => e.target.requestFullscreen();
        box.querySelector('button').onclick = () =>
          navigator.clipboard
            .writeText(url)
            .then(() => toast('本机视频流地址已复制'))
            .catch(() => prompt('复制地址', url));
      } else if (k === 'field')
        box.innerHTML = '<div class="stack"></div><canvas class="plot"></canvas><small></small>';
    }
    if (chosen && $('detail' + chosen)) $('detail' + chosen).scrollIntoView({ block: 'nearest' });
  }
  for (const d of list) {
    const box = $('detail' + d.ID);
    if (k === 'camera' && d.Camera) $('fps' + d.ID).textContent = d.FPS + ' FPS · ' + d.Frames + ' 帧';
    else if (k === 'field') {
      const values = d.Data || Array(9).fill(0),
        i = d.Caps & 4 ? 6 : 0;
      box.firstChild.innerHTML = sensorRows(values, d.Caps, d.Hall);
      const a = chart[d.ID] || (chart[d.ID] = []);
      if (d.Caps & (i ? 4 : 1)) a.push(magnitude(values, i));
      if (a.length > 90) a.shift();
      graph(box.querySelector('canvas'), a, modes.field[2]);
      box.lastChild.textContent =
        (i ? '磁场 μT' : '加速度 m/s²') +
        ' · ' +
        ['X', 'Y', 'Z'].map((label, j) => label + ' ' + values[i + j].toFixed(2)).join('  ');
    } else if (k !== 'audio') {
      const key = 'WSADJKUIQE'
        .split('')
        .concat(['空格', '左键', '右键'])
        .filter((v, i) => d.Mask & (1 << i));
      box.textContent =
        k === 'camera'
          ? '等待视频帧'
          : k === 'buzz'
            ? d.IP
            : k === 'text'
              ? '已处理 ' + d.Events + ' 次 · ' + (d.Status || '等待文字')
              : (d.Status || '触控板') + '　X ' + d.X + '　Y ' + d.Y + '　' + key.join(' ');
    }
  }
}
window.addEventListener('pagehide', () => {
  if (!dead)
    fetch('/api/detach', { method: 'POST', headers: { 'X-MobileInput': auth }, keepalive: true }).catch(() => {});
});
window.addEventListener('DOMContentLoaded', poll);
