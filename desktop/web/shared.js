'use strict';
const $ = (id) => document.getElementById(id);
const clamp = (v, l, h) => Math.min(h, Math.max(l, v));
const modes = {
  text: [
    '文字输入',
    '打字与语音听写',
    '#61bbff',
    'M5 10H43Q47 10 47 15V33Q47 38 42 38H6Q1 38 1 33V15Q1 10 5 10ZM9 18h1m6 0h1m6 0h1m6 0h1m6 0h1M9 24h1m6 0h1m6 0h1m6 0h1m6 0h1M15 31h18',
  ],
  touch: [
    '触控板',
    '移动、滚动与拖拽',
    '#57e3dc',
    'M9 4H39Q43 4 43 9V39Q43 44 38 44H10Q5 44 5 39V9Q5 4 9 4ZM5 33H43M24 33V44M24 13v12M18 19h12',
  ],
  pad: [
    '体感手柄',
    '摇杆与动作按键',
    '#a58bff',
    'M14 10C6 10 3 22 2 34C2 42 10 42 15 34L18 30H30L34 35C39 42 46 41 46 34C45 22 42 10 34 10Q24 13 14 10ZM10 21H20M15 16V26M31 23h.6M36 18h.6',
  ],
  wheel: [
    '赛车方向盘',
    '体感转向与油门',
    '#ff9973',
    'M45 24A21 21 0 1 1 3 24A21 21 0 1 1 45 24ZM4 18Q24 13 44 18M4 24Q20 24 20 44M44 24Q28 24 28 44M28 23A4 4 0 1 1 20 23A4 4 0 1 1 28 23M24 3V8',
  ],
  field: [
    '物理场探测',
    '运动与磁场数据',
    '#4ce4aa',
    'M4 24A20 20 0 1 0 24 4V24L39 9M12 24A12 12 0 1 0 24 12M10 12H10.8M32 30h1M13 30h.5',
  ],
  audio: [
    '立体扬声器',
    '多机分配左右声道',
    '#f38aca',
    'M3 21V27M10 14V34M17 5V43M24 17V31M31 10V38M38 16V32M45 21V27',
  ],
  camera: [
    '无线摄像头',
    '实时画面与视频流',
    '#869fff',
    'M8 11H13L17 6H30L35 11H40Q45 11 45 16V36Q45 41 40 41H8Q3 41 3 36V16Q3 11 8 11ZM33 25A9 9 0 1 1 15 25A9 9 0 1 1 33 25M38 17h.2',
  ],
  buzz: [
    '振动反馈',
    '触感测试与节奏联动',
    '#ffc765',
    'M18 6H30Q33 6 33 10V38Q33 42 30 42H18Q15 42 15 38V10Q15 6 18 6ZM9 15Q5 24 9 33M39 15Q43 24 39 33M3 10Q-2 24 3 38M45 10Q50 24 45 38M22 36H26',
  ],
};
const symbols = {
  close: 'M6 6L18 18M6 18L18 6',
  power: 'M12 2V12M6 5.5A9 9 0 1 0 18 5.5',
  wifi: 'M2 8Q12 -1 22 8M5 12Q12 5.5 19 12M8.5 15.5Q12 12 15.5 15.5M12 19h.1',
  settings:
    'M3 6H7M11 6H21M3 18H13M17 18H21M11 6A2 2 0 1 1 7 6A2 2 0 1 1 11 6M17 18A2 2 0 1 1 13 18A2 2 0 1 1 17 18',
  refresh: 'M20 11A8 8 0 1 0 18 18M20 5V11H14',
  arrow: 'M6 18L18 6M7 6H18V17',
  back: 'M14 5L7 12L14 19',
  scan: 'M3 9V4H9M15 4H21V9M21 15V20H15M9 20H3V15M4 12H20',
  lock: 'M5 10H19V21H5ZM8 10V7A4 4 0 1 1 16 7V10M12 14V17',
  pause: 'M8 5V19M16 5V19',
  play: 'M6 4L20 12L6 20Z',
  spark: 'M10 4Q11 13 19 13Q11 14 10 22Q9 14 2 13Q9 12 10 4ZM18 2v6M15 5h6',
  monitor: 'M3 4H21V17H3ZM12 17V21M8 21H16',
  phone: 'M7 2H17Q19 2 19 4V20Q19 22 17 22H7Q5 22 5 20V4Q5 2 7 2ZM11 18H13',
};
function icon(name, size = 20) {
  const mode = modes[name];
  return (
    '<svg width="' +
    size +
    '" height="' +
    size +
    '" viewBox="0 0 ' +
    (mode ? '48 48' : '24 24') +
    '" fill="none" stroke="currentColor" stroke-width="' +
    (mode ? 2.7 : 1.8) +
    '" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="' +
    (mode ? mode[3] : symbols[name]) +
    '"/></svg>'
  );
}
function brand() {
  return '<div class="brand"><img src="mark.svg" alt="">星触<span>MobileInput</span></div>';
}
function cards(phone) {
  return Object.entries(modes)
    .map(
      ([key, [label, sub, color]]) =>
        '<button class="tile" data-mode="' +
        key +
        '" style="--ink:' +
        color +
        '"><div class="glyph">' +
        icon(key, 34) +
        '</div><div class="tileText"><b>' +
        label +
        '</b><small>' +
        sub +
        '</small></div><span class="arrow">' +
        icon('arrow', 16) +
        '</span><span class="activeCount"></span></button>',
    )
    .join('');
}
let toastTimer;
function toast(msg) {
  const el = $('toast');
  el.textContent = msg;
  el.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => (el.hidden = true), 3100);
}
function magnitude(data, i) {
  return Math.hypot(...data.slice(i, i + 3));
}
function sensorRows(values, bits, hall) {
  const list = [
    ['加速度', 'm/s²'],
    ['角速度', 'rad/s'],
    ['磁感应强度', 'μT'],
    ['霍尔', '原始值'],
  ];
  return list
    .map(([name, unit], i) => {
      let s = '未收到读数';
      if (bits & (1 << i))
        s = i === 3 ? String(Number(hall)) + ' · ' + unit : magnitude(values, i * 3).toFixed(2) + ' ' + unit;
      return '<div class="reading"><span>' + name + '</span><b>' + s + '</b></div>';
    })
    .join('');
}
function graph(canvas, series, color) {
  const ratio = Math.min(2, devicePixelRatio);
  const w = (canvas.width = canvas.clientWidth * ratio),
    h = (canvas.height = canvas.clientHeight * ratio);
  if (!w || !series.length) return;
  const ctx = canvas.getContext('2d'),
    lo = Math.min(...series),
    range = Math.max(0.1, Math.max(...series) - lo);
  ctx.beginPath();
  ctx.lineWidth = ratio * 2;
  ctx.strokeStyle = color;
  ctx.shadowBlur = 6;
  ctx.shadowColor = color;
  series.forEach((v, i) =>
    ctx.lineTo((w * i) / Math.max(65, series.length - 1), h * 0.84 - (h * 0.68 * (v - lo)) / range),
  );
  ctx.stroke();
}

// Additive ribbons sampled in perspective. All geometry comes from the frame clock.
let fx = true,
  energy = 0,
  accent = '#75b4ff';
function particles(canvas, hero) {
  const ctx = canvas.getContext('2d'),
    sparks = [];
  let seed = 2123;
  function rand() {
    seed = (Math.imul(1664525, seed) + 1013904223) >>> 0;
    return seed / 4294967296;
  }
  const points = Array.from({ length: hero ? 1750 : 130 }, () => [rand(), rand(), rand(), rand()]);
  const colors = ['#44efff', '#48bbff', '#637dff', '#956bff', '#c66cff', '#ff72de'];
  let last = -1000,
    staticFrame = false;
  function burst(x, y, n = 18) {
    if (!fx) return;
    while (n--) {
      const a = rand() * 6.283,
        v = rand() * 4 + 1;
      sparks.push({ x, y, vx: v * Math.cos(a), vy: v * Math.sin(a), life: 1, c: colors[Math.floor(rand() * 6)] });
    }
    if (sparks.length > 180) sparks.splice(0, sparks.length - 180);
  }
  document.addEventListener(
    'pointerdown',
    (e) => {
      let r = canvas.getBoundingClientRect();
      burst(e.clientX - r.left, e.clientY - r.top);
    },
    { passive: true },
  );
  function loop(ms) {
    if (canvas.isConnected === false) return;
    requestAnimationFrame(loop);
    if (document.hidden || !canvas.clientWidth || ms - last < 32) return;
    const w = canvas.clientWidth,
      h = canvas.clientHeight,
      d = Math.min(2, devicePixelRatio);
    if (canvas.width !== Math.round(w * d) || canvas.height !== Math.round(h * d)) {
      canvas.width = Math.round(w * d);
      canvas.height = Math.round(h * d);
      staticFrame = false;
    }
    if (!fx && staticFrame) return;
    staticFrame = !fx;
    last = ms;
    ctx.setTransform(d, 0, 0, d, 0, 0);
    ctx.clearRect(0, 0, w, h);
    ctx.globalCompositeOperation = 'lighter';
    const t = fx ? ms * 0.001 : 1.2;
    if (hero) {
      const cx = w * 0.54,
        cy = h * 0.5;
      ctx.save();
      ctx.translate(cx, cy);
      ctx.scale(Math.min(1, w / 740), Math.min(1, h / 255));
      const curve = (u, j) =>
        Math.sin(u * 6.5 - 0.6 + t * 0.43 + j * 0.09) * 26 +
        Math.cos(4 * u - t * 0.37 + j * 0.1) * 20 +
        (j - 12) * 3.1 * Math.cos(u * 4 + t * 0.31) -
        u * 60 +
        20;
      for (let j = 0; j < 24; j++) {
        ctx.beginPath();
        for (let i = 0; i <= 150; i++) {
          const u = i / 150,
            x = (u - 0.5) * 750;
          ctx.lineTo(x, curve(u, j));
        }
        const g = ctx.createLinearGradient(-375, 0, 375, 0);
        g.addColorStop(0, '#00baff00');
        g.addColorStop(0.28, '#159cff');
        g.addColorStop(0.54, '#4166ff');
        g.addColorStop(0.74, '#ce3aff');
        g.addColorStop(1, '#ff49aa00');
        ctx.strokeStyle = g;
        ctx.globalAlpha = 0.13 + 0.2 * (j % 3 === 0);
        ctx.lineWidth = 0.75;
        ctx.stroke();
      }
      for (const [a, b, c, z] of points) {
        const u = (a + t * (0.017 + z * 0.019)) % 1,
          x = (u - 0.5) * 770;
        const y = curve(u, b * 24) + (c - 0.5) * (z > 0.78 ? 245 : 55 * z);
        const size = 0.4 + z * z * 1.65;
        ctx.fillStyle = colors[Math.min(5, Math.floor(u * 6))];
        ctx.globalAlpha =
          Math.sin(u * Math.PI) * (0.61 + 0.36 * Math.sin(t * 1.7 + 30 * c)) * (z > 0.78 ? 0.66 : 1);
        ctx.fillRect(x, y, size, size);
      }
      ctx.rotate(-0.24);
      for (let i = 0; i < 3; i++) {
        const rx = 140 + i * 39,
          ry = 57 + i * 13;
        ctx.beginPath();
        ctx.ellipse(0, 0, rx, ry, 0, 0, Math.PI * 2);
        ctx.strokeStyle = ['#80dcff', '#8f95ff', '#e594ff'][i];
        ctx.globalAlpha = 0.19 - i * 0.042;
        ctx.lineWidth = 1;
        ctx.setLineDash(i === 1 ? [2, 6] : []);
        ctx.stroke();
        ctx.setLineDash([]);
        const a = t * (0.45 + 0.14 * i) + i * 2;
        ctx.fillStyle = ctx.strokeStyle;
        ctx.shadowColor = ctx.fillStyle;
        ctx.shadowBlur = 13;
        ctx.beginPath();
        ctx.arc(rx * Math.cos(a), ry * Math.sin(a), 2.4, 0, Math.PI * 2);
        ctx.globalAlpha = 1;
        ctx.fill();
        ctx.shadowBlur = 0;
      }
      ctx.restore();
    } else {
      ctx.fillStyle = accent;
      for (const [a, b, c, z] of points) {
        ctx.globalAlpha = (0.08 + 0.3 * c) * (0.6 + 0.4 * Math.sin(t * z + c * 8));
        ctx.fillRect(
          a * w + Math.sin(t * 0.6 + 10 * c) * 12,
          ((((b - t * 0.014 * (1 + z)) % 1) + 1) % 1) * h,
          1 + c * 1.2,
          1 + c * 1.2,
        );
      }
    }
    for (let i = sparks.length - 1; i >= 0; i--) {
      const p = sparks[i];
      p.x += p.vx;
      p.y += p.vy;
      p.vx *= 0.95;
      p.vy *= 0.95;
      p.life -= 0.046;
      if (p.life <= 0) {
        sparks.splice(i, 1);
        continue;
      }
      ctx.fillStyle = p.c;
      ctx.globalAlpha = p.life;
      ctx.fillRect(p.x, p.y, p.life * 3, p.life * 3);
    }
    ctx.globalAlpha = 1;
  }
  requestAnimationFrame(loop);
  return burst;
}
