/* Steam 时长洞察 · Web 端
 * 零依赖：原生 ESM + 手绘 SVG 图表 + SSE 实时流。
 */

const SVGNS = 'http://www.w3.org/2000/svg';

const ICONS = {
  dashboard:
    '<rect x="3" y="3" width="7" height="9" rx="1"/><rect x="14" y="3" width="7" height="5" rx="1"/><rect x="14" y="12" width="7" height="9" rx="1"/><rect x="3" y="16" width="7" height="5" rx="1"/>',
  chart:
    '<path d="M3 3v18h18"/><path d="M7 15l4-5 3 3 5-7"/>',
  library:
    '<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  users:
    '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/>',
  settings:
    '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.6 1.65 1.65 0 0 0 10 3.09V3a2 2 0 1 1 4 0v.09A1.65 1.65 0 0 0 15 4.6a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9V9a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  moon: '<path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/>',
  refresh:
    '<path d="M3 12a9 9 0 0 1 15-6.7L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-15 6.7L3 16"/><path d="M3 21v-5h5"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/>',
  trash: '<path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6"/>',
  download: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="M7 10l5 5 5-5M12 15V3"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  x: '<path d="M18 6L6 18M6 6l12 12"/>',
  alert: '<circle cx="12" cy="12" r="9"/><path d="M12 8v5M12 16h.01"/>',
  check: '<path d="M20 6L9 17l-5-5"/>',
  play: '<path d="M5 3l14 9-14 9z"/>',
  cloud: '<path d="M17.5 19a4.5 4.5 0 1 0-1-8.9A6 6 0 1 0 5 15.9"/><path d="M12 12v8M9 15l3 3 3-3"/>',
  drive: '<path d="M22 12H2"/><path d="M5.5 5h13L22 12v7a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2v-7z"/><path d="M6 16h.01M10 16h.01"/>',
  activity: '<path d="M22 12h-4l-3 9L9 3l-3 9H2"/>',
  zap: '<path d="M13 2L3 14h9l-1 8 10-12h-9z"/>',
  flame: '<path d="M12 2s5 4 5 9a5 5 0 0 1-10 0c0-2 1-3 1-3s-1 2-1 3a5 5 0 0 0 10 0c0-5-5-9-5-9z"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 16v-5M12 8h.01"/>',
  link: '<path d="M10 13a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1"/><path d="M14 11a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1"/>',
  key: '<path d="M21 2l-2 2m-7 7l-3 3-4 4 3 3 4-4 3-3"/><circle cx="8" cy="15" r="2"/>',
};

const VIEWS = [
  { id: 'overview', label: '概览', icon: 'dashboard', title: '概览', sub: '本机会话与云端时长的总账' },
  { id: 'analytics', label: '分析', icon: 'chart', title: '时长分析', sub: '每日 / 时段 / 排行' },
  { id: 'library', label: '库', icon: 'library', title: '游戏库', sub: '三个来源的时长对账' },
  { id: 'sessions', label: '会话', icon: 'clock', title: '会话记录', sub: '每次玩多久' },
  { id: 'friends', label: '好友', icon: 'users', title: '好友动态', sub: '上线 / 下线 / 开始游戏' },
  { id: 'settings', label: '设置', icon: 'settings', title: '设置', sub: 'Steam 根 / Key / 推送' },
];

const state = {
  data: null,
  view: localStorage.getItem('gv.view') || 'overview',
  theme: localStorage.getItem('gv.theme') || 'dark',
  connected: false,
  filter: '',
  settings: null,
};

// ────────────────────────── 小工具 ──────────────────────────

function el(tag, attrs, ...children) {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (k === 'class') node.className = v;
    else if (k === 'text') node.textContent = v;
    else if (k.startsWith('on') && typeof v === 'function') node.addEventListener(k.slice(2), v);
    else if (v !== null && v !== undefined) node.setAttribute(k, v);
  }
  for (const c of children.flat()) {
    if (c === null || c === undefined || c === false) continue;
    node.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
  return node;
}

function icon(name, size = 16, cls = '') {
  const svg = document.createElementNS(SVGNS, 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('width', size);
  svg.setAttribute('height', size);
  svg.setAttribute('fill', 'none');
  svg.setAttribute('stroke', 'currentColor');
  svg.setAttribute('stroke-width', '1.8');
  svg.setAttribute('stroke-linecap', 'round');
  svg.setAttribute('stroke-linejoin', 'round');
  svg.innerHTML = ICONS[name] || '';
  if (cls) svg.setAttribute('class', cls);
  return svg;
}

function svgEl(tag, attrs) {
  const node = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs || {})) node.setAttribute(k, v);
  return node;
}

function minutesText(m) {
  if (m === null || m === undefined) return '未知';
  if (m < 60) return `${m} 分钟`;
  const h = m / 60;
  if (h >= 100) return `${Math.round(h)} 小时`;
  return `${h.toFixed(1)} 小时`;
}

function numText(n) {
  return new Intl.NumberFormat('zh-CN').format(n ?? 0);
}

function dateText(ms) {
  if (!ms) return '未知';
  return new Date(ms).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

function toast(text, kind = '') {
  const box = document.getElementById('toasts');
  const t = el('div', { class: `toast ${kind ? 'toast--' + kind : ''}`, text });
  box.append(t);
  setTimeout(() => {
    t.style.opacity = '0';
    t.style.transform = 'translateY(8px)';
    setTimeout(() => t.remove(), 400);
  }, 3600);
}

async function api(path, options) {
  const res = await fetch(path, {
    headers: { 'content-type': 'application/json' },
    ...options,
    body: options?.body ? JSON.stringify(options.body) : undefined,
  });
  const text = await res.text();
  const data = text ? JSON.parse(text) : {};
  if (!res.ok) throw new Error(data.detail || data.error || `HTTP ${res.status}`);
  return data;
}

// ────────────────────────── 图表 ──────────────────────────

/** 平滑折线（Catmull-Rom → 贝塞尔）。 */
function smoothPath(points) {
  if (points.length < 2) return '';
  let d = `M ${points[0].x} ${points[0].y}`;
  for (let i = 0; i < points.length - 1; i++) {
    const p0 = points[i - 1] || points[i];
    const p1 = points[i];
    const p2 = points[i + 1];
    const p3 = points[i + 2] || p2;
    const c1x = p1.x + (p2.x - p0.x) / 6;
    const c1y = p1.y + (p2.y - p0.y) / 6;
    const c2x = p2.x - (p3.x - p1.x) / 6;
    const c2y = p2.y - (p3.y - p1.y) / 6;
    d += ` C ${c1x} ${c1y} ${c2x} ${c2y} ${p2.x} ${p2.y}`;
  }
  return d;
}

/** 面积图（每日时长）。 */
function areaChart(values, labels, color = 'var(--chart-1)') {
  const W = 640;
  const H = 190;
  const pad = { l: 34, r: 10, t: 12, b: 22 };
  if (!values.length) return el('div', { class: 'chart-empty', text: '还没有数据' });

  const max = Math.max(1, ...values);
  const innerW = W - pad.l - pad.r;
  const innerH = H - pad.t - pad.b;
  const step = values.length > 1 ? innerW / (values.length - 1) : 0;
  const pts = values.map((v, i) => ({
    x: pad.l + i * step,
    y: pad.t + innerH - (v / max) * innerH,
    v,
  }));

  const svg = svgEl('svg', { class: 'chart', viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: 'none' });

  const defs = svgEl('defs');
  const grad = svgEl('linearGradient', { id: 'areaGrad', x1: '0', y1: '0', x2: '0', y2: '1' });
  grad.append(svgEl('stop', { offset: '0%', 'stop-color': color, 'stop-opacity': '0.42' }));
  grad.append(svgEl('stop', { offset: '100%', 'stop-color': color, 'stop-opacity': '0' }));
  defs.append(grad);
  svg.append(defs);

  // 网格线
  for (let i = 0; i <= 3; i++) {
    const y = pad.t + (innerH / 3) * i;
    svg.append(svgEl('line', { class: 'axis', x1: pad.l, y1: y, x2: W - pad.r, y2: y, opacity: 0.5 }));
    const t = svgEl('text', { x: pad.l - 6, y: y + 3, 'text-anchor': 'end' });
    t.textContent = minutesText(Math.round(max - (max / 3) * i));
    svg.append(t);
  }

  const line = smoothPath(pts);
  const area = `${line} L ${pts[pts.length - 1].x} ${pad.t + innerH} L ${pts[0].x} ${pad.t + innerH} Z`;
  svg.append(svgEl('path', { d: area, fill: 'url(#areaGrad)' }));
  svg.append(svgEl('path', { class: 'line', d: line, stroke: color }));

  for (const p of pts) {
    const dot = svgEl('circle', { class: 'dot', cx: p.x, cy: p.y, r: 3.2, fill: color });
    const title = svgEl('title');
    title.textContent = `${labels[pts.indexOf(p)] || ''} · ${minutesText(p.v)}`;
    dot.append(title);
    svg.append(dot);
  }

  // x 轴标签（首/中/尾）
  const idxs = [0, Math.floor(pts.length / 2), pts.length - 1];
  for (const i of new Set(idxs)) {
    if (i < 0 || !pts[i]) continue;
    const t = svgEl('text', { x: pts[i].x, y: H - 6, 'text-anchor': i === 0 ? 'start' : i === pts.length - 1 ? 'end' : 'middle' });
    t.textContent = labels[i] || '';
    svg.append(t);
  }
  return svg;
}

/** 24 小时极坐标直方图。 */
function radialChart(values) {
  const S = 240;
  const c = S / 2;
  const R = 92;
  if (!values.length) return el('div', { class: 'chart-empty', text: '还没有数据' });
  const max = Math.max(1, ...values);
  const svg = svgEl('svg', { class: 'chart', viewBox: `0 0 ${S} ${S}`, style: 'max-width:260px;margin:0 auto' });

  for (let i = 0; i < 24; i++) {
    const a = (i / 24) * Math.PI * 2 - Math.PI / 2;
    const h = (values[i] / max) * (R - 18);
    const r0 = R - 18;
    const x1 = c + Math.cos(a) * r0;
    const y1 = c + Math.sin(a) * r0;
    const x2 = c + Math.cos(a) * (r0 - h);
    const y2 = c + Math.sin(a) * (r0 - h);
    const bar = svgEl('line', {
      class: 'bar',
      x1, y1, x2, y2,
      stroke: 'var(--chart-3)',
      'stroke-width': 5,
      'stroke-linecap': 'round',
      opacity: values[i] > 0 ? 0.9 : 0.25,
    });
    const t = svgEl('title');
    t.textContent = `${i}:00 · ${minutesText(values[i])}`;
    bar.append(t);
    svg.append(bar);
  }
  for (const h of [0, 6, 12, 18]) {
    const a = (h / 24) * Math.PI * 2 - Math.PI / 2;
    const t = svgEl('text', {
      x: c + Math.cos(a) * (R + 10),
      y: c + Math.sin(a) * (R + 10) + 3,
      'text-anchor': 'middle',
    });
    t.textContent = `${h}时`;
    svg.append(t);
  }
  return svg;
}

/** 日历热力图（近 N 周）。 */
function heatmap(heat, weeks = 26) {
  const wrap = el('div', { class: 'heat' });
  const end = new Date();
  end.setHours(0, 0, 0, 0);
  const dow = (end.getDay() + 6) % 7;
  const monday = new Date(end.getTime() - dow * 86400000);
  const values = Object.values(heat);
  const max = Math.max(1, ...values);

  for (let w = weeks - 1; w >= 0; w--) {
    for (let d = 0; d < 7; d++) {
      const day = new Date(monday.getTime() - w * 7 * 86400000 + d * 86400000);
      const key = `${day.getFullYear()}-${String(day.getMonth() + 1).padStart(2, '0')}-${String(day.getDate()).padStart(2, '0')}`;
      const v = heat[key] || 0;
      const ratio = v / max;
      let bg = 'rgba(255,255,255,0.055)';
      if (v > 0) {
        const alpha = 0.18 + ratio * 0.82;
        bg = `color-mix(in srgb, var(--accent) ${Math.round(alpha * 100)}%, transparent)`;
      }
      const cell = el('div', { class: 'heat__cell', style: `background:${bg}` });
      cell.title = `${key} · ${minutesText(v)}`;
      wrap.append(cell);
    }
  }
  return wrap;
}

/** 横向排行条。 */
function rankBars(rows, max) {
  const box = el('div', { class: 'rows' });
  if (!rows.length) return el('div', { class: 'chart-empty', text: '还没有数据' });
  for (const r of rows) {
    const pct = max > 0 ? Math.round((r.minutes / max) * 100) : 0;
    box.append(
      el(
        'div',
        { class: 'row' },
        el(
          'div',
          { class: 'row__main' },
          el('div', { class: 'row__title', text: r.title }),
          el('div', {
            class: 'row__sub',
            text: r.sub || `${numText(r.sessions)} 次会话`,
          }),
          el('div', {
            style:
              'height:5px;border-radius:99px;background:rgba(255,255,255,0.07);margin-top:6px;overflow:hidden',
          }),
          el('div', {
            style: `height:100%;width:${pct}%;border-radius:99px;background:linear-gradient(90deg,var(--chart-1),var(--chart-2))`,
          }),
        ),
        el('div', { class: 'row__right' }, el('b', { text: minutesText(r.minutes) })),
      ),
    );
  }
  return box;
}

// ────────────────────────── 视图 ──────────────────────────

function kpi(label, value, sub, tint, iconName) {
  return el(
    'div',
    { class: 'kpi', style: `--tint:${tint}` },
    el('div', { class: 'kpi__label' }, icon(iconName, 14), label),
    el('div', { class: 'kpi__value', text: value }),
    el('div', { class: 'kpi__sub', text: sub }),
  );
}

function card(title, sub, ...children) {
  const head = el('div', { class: 'card__head' }, el('h2', { text: title }));
  if (sub) head.append(el('span', { text: sub }));
  return el('div', { class: 'card' }, head, ...children);
}

function viewOverview(d) {
  const s = d.summary || {};
  const grid = el('div', { class: 'grid' });

  grid.append(
    el(
      'div',
      { class: 'kpis' },
      kpi(
        '云端累计时长',
        s.cloudGames ? minutesText(s.cloudMinutes) : '未知',
        s.cloudGames ? `${s.cloudGames} 款游戏` : '未接入 Steam Web API',
        'var(--chart-1)',
        'cloud',
      ),
      kpi(
        '本机客户端累计',
        s.libraryGames ? minutesText(s.libraryMinutes) : '未知',
        s.libraryGames ? `${s.libraryGames} 款游戏` : '本机没有时长记录',
        'var(--chart-4)',
        'drive',
      ),
      kpi(
        '本机会话时长',
        s.localSessions ? minutesText(s.localMinutes) : '未知',
        s.localSessions ? `${s.localSessions} 次会话` : '还没有记录到会话',
        'var(--chart-2)',
        'clock',
      ),
      kpi(
        '正在玩',
        Object.keys(d.current || {}).length ? '游戏中' : '未在玩',
        Object.keys(d.current || {}).length
          ? `${Object.keys(d.current).length} 个游戏在运行`
          : '进程扫描没发现运行中的游戏',
        'var(--chart-3)',
        'play',
      ),
      kpi(
        '云端滞后',
        numText(s.diverged || 0),
        s.diverged ? '这些游戏的云端时长落后于本机' : '本机累计没有超过云端',
        'var(--chart-5)',
        'alert',
      ),
    ),
  );

  // 近 30 天
  const daily = d.daily || [];
  const days = [];
  for (let i = 29; i >= 0; i--) {
    const dt = new Date(Date.now() - i * 86400000);
    const key = `${dt.getFullYear()}-${String(dt.getMonth() + 1).padStart(2, '0')}-${String(dt.getDate()).padStart(2, '0')}`;
    const hit = daily.find((x) => x.date === key);
    days.push({ key, minutes: hit ? hit.minutes : 0 });
  }
  grid.append(
    card(
      '近 30 天 · 每日时长',
      '没记录的日期按 0 画',
      areaChart(
        days.map((x) => x.minutes),
        days.map((x) => x.key.slice(5)),
      ),
    ),
  );

  // 正在玩
  const current = d.current || {};
  const names = new Map((d.merged || []).map((m) => [m.appId, m.name]));
  const playing = Object.entries(current);
  grid.append(
    card(
      '正在玩',
      null,
      playing.length
        ? el(
            'div',
            { class: 'rows' },
            ...playing.map(([appId, path]) =>
              el(
                'div',
                { class: 'row' },
                el('div', { class: 'row__main' }, el('div', { class: 'row__title', text: names.get(Number(appId)) || `AppID ${appId}` })),
                el('div', { class: 'row__sub', text: path }),
              ),
            ),
          )
        : el('div', { class: 'empty' }, el('b', { text: '现在没有游戏在跑' }), el('span', { text: '应用每隔几秒扫一次本机进程。' })),
    ),
  );

  // 排行
  const rank = (d.rank || []).slice(0, 6);
  const max = rank.length ? rank[0].minutes : 0;
  grid.append(
    card(
      '本机会话时长 Top',
      null,
      rankBars(
        rank.map((r) => ({
          title: names.get(r.appId) || `AppID ${r.appId}`,
          minutes: r.minutes,
          sessions: r.sessions,
          sub: `${numText(r.sessions)} 次会话 · 最后 ${r.lastPlayed ? dateText(r.lastPlayed) : '未知'}`,
        })),
        max,
      ),
    ),
  );

  // 好友动态摘要
  const events = (d.events || []).slice(0, 8);
  grid.append(
    card(
      '好友动态',
      events.length ? `最近 ${events.length} 条` : null,
      events.length
        ? el(
            'div',
            { class: 'rows' },
            ...events.map((e) =>
              el(
                'div',
                { class: 'row' },
                el('div', { class: 'row__main' }, el('div', { class: 'row__title', text: eventText(e) })),
                el('div', { class: 'row__sub', text: dateText(e.at) }),
              ),
            ),
          )
        : el('div', { class: 'empty' }, el('b', { text: '还没有好友动态' }), el('span', { text: '到「好友」页添加监控对象并打开好友监控。' })),
    ),
  );

  return grid;
}

function eventText(e) {
  const who = e.personaName || e.steamId64;
  switch (e.kind) {
    case 'online':
      return `${who} 上线了`;
    case 'offline':
      return `${who} 下线了`;
    case 'game_start':
      return `${who} 开始玩 ${e.gameName || `AppID ${e.appId}`}`;
    case 'game_stop':
      return `${who} 结束 ${e.gameName || `AppID ${e.appId}`}${e.minutes ? `（${minutesText(e.minutes)}）` : ''}`;
    default:
      return `${who} 有动态`;
  }
}

function viewAnalytics(d) {
  const grid = el('div', { class: 'grid' });
  const daily = d.daily || [];

  grid.append(
    card(
      '近 26 周 · 每日热力图',
      null,
      heatmap(d.heat || {}, 26),
      el(
        'div',
        { class: 'legend', style: 'margin-top:10px' },
        '少',
        ...[0, 0.25, 0.5, 0.75, 1].map((r) =>
          el('i', {
            style: `background:${
              r === 0
                ? 'rgba(255,255,255,0.055)'
                : `color-mix(in srgb, var(--accent) ${Math.round((0.18 + r * 0.82) * 100)}%, transparent)`
            }`,
          }),
        ),
        '多',
      ),
    ),
  );

  grid.append(card('时段分布 · 一天里什么时候在玩', null, radialChart(d.hours || [])));

  const months = (d.monthly || []).slice(-6);
  grid.append(
    card(
      '近 6 个月',
      null,
      months.length
        ? el(
            'div',
            { class: 'rows' },
            ...months.map((m) =>
              el(
                'div',
                { class: 'row' },
                el('div', { class: 'row__main' }, el('div', { class: 'row__title', text: m.label })),
                el('div', { class: 'row__sub', text: `${numText(m.sessions)} 次会话` }),
                el('div', { class: 'row__right' }, el('b', { text: minutesText(m.minutes) })),
              ),
            ),
          )
        : el('div', { class: 'chart-empty', text: '还没有数据' }),
    ),
  );

  const weeks = (d.weekly || []).slice(-8);
  grid.append(
    card(
      '近 8 周',
      null,
      weeks.length
        ? el(
            'div',
            { class: 'rows' },
            ...weeks.map((w) =>
              el(
                'div',
                { class: 'row' },
                el('div', { class: 'row__main' }, el('div', { class: 'row__title', text: w.label })),
                el('div', { class: 'row__sub', text: `${numText(w.sessions)} 次会话` }),
                el('div', { class: 'row__right' }, el('b', { text: minutesText(w.minutes) })),
              ),
            ),
          )
        : el('div', { class: 'chart-empty', text: '还没有数据' }),
    ),
  );

  // 三源对账
  const diverged = (d.merged || []).filter((m) => m.status === 'diverged');
  grid.append(
    card(
      '云端 ↔ 本机 对账',
      diverged.length ? `${diverged.length} 款对不上` : null,
      diverged.length
        ? el(
            'div',
            { class: 'rows' },
            ...diverged.map((m) =>
              el(
                'div',
                { class: 'row' },
                el('div', { class: 'row__main' }, el('div', { class: 'row__title', text: m.name || `AppID ${m.appId}` })),
                el('div', { class: 'row__sub', text: `本机 ${minutesText(m.libraryMinutes)} · 云端 ${minutesText(m.cloudMinutes)}` }),
                el('div', { class: 'row__right' }, el('span', { class: 'badge badge--warn', text: `+${m.delta} 分钟` })),
              ),
            ),
          )
        : el('div', { class: 'empty' }, el('b', { text: '没有对不上的游戏' }), el('span', { text: '本机累计没有超过 Steam 云端累计。' })),
    ),
  );

  return grid;
}

function viewLibrary(d) {
  const grid = el('div', { class: 'grid' });
  const names = new Map((d.merged || []).map((m) => [m.appId, m.name]));
  const q = state.filter.trim().toLowerCase();
  let merged = d.merged || [];
  if (q) merged = merged.filter((m) => (m.name || '').toLowerCase().includes(q) || String(m.appId).includes(q));

  const search = el('input', {
    type: 'text',
    placeholder: '按名字或 AppID 搜索…',
    value: state.filter,
    oninput: (e) => {
      state.filter = e.target.value;
      render();
    },
  });

  grid.append(
    card(
      '游戏库',
      `共 ${(d.merged || []).length} 款`,
      el('div', { class: 'field' }, search),
      merged.length
        ? el(
            'div',
            { class: 'rows' },
            ...merged.slice(0, 120).map((m) =>
              el(
                'div',
                { class: 'row' },
                el(
                  'div',
                  { class: 'row__main' },
                  el('div', { class: 'row__title', text: m.name || `AppID ${m.appId}` }),
                  el('div', {
                    class: 'row__sub',
                    text: `AppID ${m.appId} · 最后 ${m.lastPlayed ? dateText(m.lastPlayed) : '未知'}`,
                  }),
                ),
                el(
                  'div',
                  { class: 'row__right' },
                  el('b', { text: minutesText(m.cloudMinutes ?? m.libraryMinutes ?? m.localMinutes) }),
                  el('div', {
                    class: 'row__sub',
                    text: statusText(m),
                  }),
                ),
              ),
            ),
          )
        : el('div', { class: 'empty' }, el('b', { text: q ? '没有匹配的游戏' : '还没有游戏数据' }), el('span', { text: q ? '换个关键字试试。' : '确认 Steam 根目录是否正确。' })),
    ),
  );
  return grid;
}

function statusText(m) {
  switch (m.status) {
    case 'cloud_only':
      return '只有云端累计';
    case 'library_only':
      return '只有本机客户端累计';
    case 'local_only':
      return '只有本机会话';
    case 'both':
      return `本机 ${minutesText(m.libraryMinutes)} · 会话 ${m.localSessions} 次`;
    case 'diverged':
      return `本机比云端多 ${m.delta} 分钟`;
    default:
      return '没有时长数据';
  }
}

function viewSessions(d) {
  const grid = el('div', { class: 'grid' });
  const names = new Map((d.merged || []).map((m) => [m.appId, m.name]));
  const sessions = d.sessions || [];

  grid.append(
    card(
      '会话记录',
      `${numText(sessions.length)} 次`,
      el(
        'div',
        { class: 'field' },
        el(
          'button',
          {
            class: 'btn btn--danger',
            onclick: async () => {
              if (!confirm('清空全部会话记录？')) return;
              await api('/api/sessions/clear', { method: 'POST' });
              toast('已清空', 'ok');
            },
          },
          icon('trash', 14),
          '清空全部',
        ),
      ),
      sessions.length
        ? el(
            'div',
            { class: 'rows' },
            ...sessions.slice(0, 200).map((s, i) =>
              el(
                'div',
                { class: 'row' },
                el(
                  'div',
                  { class: 'row__main' },
                  el('div', { class: 'row__title', text: names.get(s.appId) || `AppID ${s.appId}` }),
                  el('div', { class: 'row__sub', text: `${dateText(s.start)} → ${dateText(s.end)} · ${s.source}` }),
                ),
                el('div', { class: 'row__right' }, el('b', { text: minutesText(Math.floor((s.end - s.start) / 60000)) })),
                el('button', {
                  class: 'btn btn--ghost',
                  title: '删除这条',
                  onclick: async () => {
                    await api('/api/sessions/delete', { method: 'POST', body: { index: i } });
                    toast('已删除', 'ok');
                  },
                }, icon('x', 14)),
              ),
            ),
          )
        : el('div', { class: 'empty' }, el('b', { text: '还没有会话记录' }), el('span', { text: '应用每隔几秒扫一次本机进程，发现 Steam 游戏在运行时开始计时。' })),
    ),
  );
  return grid;
}

function viewFriends(d) {
  const grid = el('div', { class: 'grid' });
  const friends = d.friends || [];
  const states = d.friendStates || {};

  const newId = el('input', { type: 'text', placeholder: '76561197960296929' });
  const newNote = el('input', { type: 'text', placeholder: '备注（可选）' });

  grid.append(
    card(
      '好友监控',
      null,
      el(
        'div',
        { class: 'field' },
        el('label', { text: 'SteamID64' }),
        newId,
        el('label', { text: '备注名' }),
        newNote,
      ),
      el(
        'div',
        { style: 'display:flex;gap:8px;flex-wrap:wrap' },
        el('button', {
          class: 'btn btn--primary',
          onclick: async () => {
            try {
              await api('/api/friends', { method: 'POST', body: { steamId64: newId.value, note: newNote.value } });
              newId.value = '';
              newNote.value = '';
              toast('已加入监控名单', 'ok');
            } catch (e) {
              toast(e.message, 'err');
            }
          },
        }, icon('plus', 14), '加入监控'),
        el('button', {
          class: 'btn',
          onclick: async () => {
            try {
              const r = await api('/api/friends/import', { method: 'POST' });
              toast(`导入完成：新增 ${r.added} 个账号`, 'ok');
            } catch (e) {
              toast(e.message, 'err');
            }
          },
        }, icon('download', 14), '导入 Steam 好友列表'),
      ),
      el('p', { class: 'hint', style: 'margin-top:12px' , text: '导入的账号默认不监控，逐个打开即可。轮询按每个账号的状态自适应间隔，一次最多 100 个批量查。' }),
    ),
  );

  grid.append(
    card(
      '监控名单',
      `${friends.length} 个账号`,
      friends.length
        ? el(
            'div',
            { class: 'rows' },
            ...friends.map((f) => {
              const snap = states[f.steamId64];
              const avatar = el('div', { class: 'avatar' });
              if (snap?.avatarUrl) avatar.append(el('img', { src: snap.avatarUrl, alt: '' }));
              else avatar.textContent = (f.note || f.steamId64).slice(0, 1);
              return el(
                'div',
                { class: 'row' },
                avatar,
                el(
                  'div',
                  { class: 'row__main' },
                  el('div', { class: 'row__title', text: f.note || snap?.personaName || f.steamId64 }),
                  el('div', {
                    class: 'row__sub',
                    text: snap
                      ? snap.gameId
                        ? `游戏中：${snap.gameName || `AppID ${snap.gameId}`}`
                        : snap.online
                          ? '在线'
                          : '离线'
                      : '还没查到状态',
                  }),
                ),
                el('label', { class: 'switch' },
                  el('input', {
                    type: 'checkbox',
                    checked: f.tracked ? 'checked' : null,
                    onchange: async (e) => {
                      await api(`/api/friends/${encodeURIComponent(f.steamId64)}/tracked`, {
                        method: 'POST',
                        body: { tracked: e.target.checked },
                      });
                    },
                  }),
                  el('i', {}),
                ),
                el('button', {
                  class: 'btn btn--ghost',
                  title: '移出名单',
                  onclick: async () => {
                    await api(`/api/friends/${encodeURIComponent(f.steamId64)}`, { method: 'DELETE' });
                    toast('已移出', 'ok');
                  },
                }, icon('x', 14)),
              );
            }),
          )
        : el('div', { class: 'empty' }, el('b', { text: '还没有监控对象' }), el('span', { text: '填 SteamID64，或导入 Steam 好友列表。' })),
    ),
  );

  const events = d.events || [];
  grid.append(
    card(
      '动态流水',
      events.length ? `最近 ${events.length} 条` : null,
      events.length
        ? el(
            'div',
            { class: 'rows' },
            ...events.slice(0, 60).map((e) =>
              el(
                'div',
                { class: 'row' },
                el('div', { class: 'row__main' }, el('div', { class: 'row__title', text: eventText(e) })),
                el('div', { class: 'row__sub', text: dateText(e.at) }),
                el('div', { class: 'row__right' }, el('span', { class: 'badge badge--accent', text: e.kind })),
              ),
            ),
          )
        : el('div', { class: 'empty' }, el('b', { text: '还没有动态' }), el('span', { text: '开启好友监控后，这里会实时出现变化。' })),
    ),
  );

  return grid;
}

function viewSettings(d) {
  const grid = el('div', { class: 'grid' });
  const s = d.settings || {};

  const root = el('input', { type: 'text', value: s.steamRoot || '', placeholder: '留空 = 自动探测' });
  const account = el('input', { type: 'text', value: s.accountId64 || '', placeholder: '留空 = 本机最近使用的账号' });
  const apiKey = el('input', { type: 'password', value: '', placeholder: s.apiKeySet ? '已配置 —— 留空表示不改' : '在 steamcommunity.com/dev/apikey 申请' });
  const poll = el('input', { type: 'number', value: String(s.pollSeconds ?? 10), min: '5', max: '300' });
  const friendPoll = el('input', { type: 'number', value: String(s.friendPollSeconds ?? 60), min: '30', max: '1800' });
  const minMin = el('input', { type: 'number', value: String(s.minSessionMinutes ?? 1), min: '0', max: '60' });
  const tz = el('input', { type: 'text', value: s.timeZone || '', placeholder: '留空 = 跟随系统' });

  const sw = (label, key) =>
    el('label', { class: 'switch' },
      el('input', {
        type: 'checkbox',
        checked: s[key] ? 'checked' : null,
        onchange: (e) => {
          s[key] = e.target.checked;
          save();
        },
      }),
      el('i', {}),
      label,
    );

  const save = async (extra) => {
    try {
      await api('/api/settings', {
        method: 'POST',
        body: {
          steamRoot: root.value,
          accountId64: account.value,
          pollSeconds: Number(poll.value),
          friendPollSeconds: Number(friendPoll.value),
          minSessionMinutes: Number(minMin.value),
          timeZone: tz.value,
          // ★ Key 只在用户真的填了新的、或点了「清除」时才带上去。
          ...(extra || {}),
        },
      });
      toast('已保存', 'ok');
    } catch (e) {
      toast(e.message, 'err');
    }
  };

  grid.append(
    card(
      '本机 Steam',
      null,
      el('div', { class: 'field' }, el('label', { text: 'Steam 根目录' }), root),
      el('div', { class: 'field' }, el('label', { text: '查询用账号（SteamID64）' }), account),
      el('div', { class: 'field' }, el('label', { text: '时区（留空 = 跟随系统）' }), tz),
      el('p', { class: 'hint', text: `当前：${d.steamRoot || '未找到 Steam 根目录'}${d.steamRootError ? `（${d.steamRootError}）` : ''}` }),
    ),
  );

  grid.append(
    card(
      'Steam Web API',
      null,
      el('div', { class: 'field' },
        el('label', { text: 'API Key（只存本机）' }),
        apiKey,
        el('div', { class: 'field__hint' },
          s.apiKeySet ? '已配置 ✓（Key 不下发到浏览器，界面只知道配没配）' : '还没配置：填一个 Key 点「保存新 Key」，或用环境变量 STEAM_API_KEY。'),
      ),
      el('div', { style: 'display:flex;gap:8px;flex-wrap:wrap' },
        el('button', {
          class: 'btn btn--primary',
          onclick: () => {
            const v = apiKey.value.trim();
            if (!v) {
              toast('先填一个 Key', 'err');
              return;
            }
            save({ apiKey: v });
          },
        }, icon('key', 14), '保存新 Key'),
        s.apiKeySet
          ? el('button', {
              class: 'btn btn--danger',
              onclick: () => {
                if (!confirm('清除本机保存的 API Key？')) return;
                save({ clearApiKey: true });
              },
            }, icon('trash', 14), '清除')
          : null,
      ),
      el('p', { class: 'hint', style: 'margin-top:10px', text: 'Key 只写进本机数据目录（权限 0600），不会上传到任何地方。' }),
      d.cloudError ? el('p', { class: 'hint', style: 'color:var(--err)', text: `云端：${d.cloudError}` }) : null,
    ),
  );

  grid.append(
    card(
      '追踪',
      null,
      el('div', { class: 'field' }, el('label', { text: '会话检测间隔（秒）' }), poll),
      el('div', { class: 'field' }, el('label', { text: '最短记录会话（分钟）' }), minMin),
      el('div', { class: 'field' }, el('label', { text: '好友轮询间隔（秒）' }), friendPoll),
      sw('启用好友监控', 'friendMonitor'),
    ),
  );

  grid.append(
    card(
      '消息推送',
      null,
      sw('启用系统通知（浏览器端）', 'pushEnabled'),
      sw('上线通知', 'pushOnline'),
      sw('下线通知', 'pushOffline'),
      sw('开始/结束游戏通知', 'pushGame'),
      el('p', { class: 'hint', style: 'margin-top:10px', text: '浏览器通知需要你授权（地址栏左侧的锁形图标）。' }),
    ),
  );

  grid.append(
    card(
      '保存',
      null,
      el('button', { class: 'btn btn--primary', onclick: save }, icon('check', 14), '保存设置'),
      el('p', { class: 'hint', style: 'margin-top:10px', text: '数据只存本机：会话日志是 data/sessions.jsonl，好友动态是 data/friend-events.jsonl。' }),
    ),
  );

  return grid;
}

// ────────────────────────── 渲染 ──────────────────────────

function renderNav() {
  const nav = document.getElementById('nav');
  nav.innerHTML = '';
  for (const v of VIEWS) {
    const item = el('button', {
      class: `navitem ${state.view === v.id ? 'is-active' : ''}`,
      onclick: () => {
        state.view = v.id;
        localStorage.setItem('gv.view', v.id);
        render();
      },
    });
    item.append(icon(v.icon, 16));
    item.append(el('span', { text: v.label }));
    nav.append(item);
  }
}

function renderPills(d) {
  const box = document.getElementById('pills');
  box.innerHTML = '';
  const s = d.summary || {};
  const pill = (text, kind, strong) =>
    el('span', { class: `pill ${kind ? 'pill--' + kind : ''}` }, strong ? el('b', { text: strong }) : null, text);

  if (d.steamRootError) box.append(pill('Steam 未找到', 'err'));
  else if (d.steamRoot) box.append(pill('Steam 根', 'ok', shortPath(d.steamRoot)));
  if (d.cloudError) box.append(pill('云端异常', 'warn'));
  else if (s.cloudGames) box.append(pill('云端游戏', 'ok', numText(s.cloudGames)));
  const friends = (d.friends || []).filter((f) => f.tracked).length;
  if (friends) box.append(pill('监控好友', null, numText(friends)));
  const online = Object.values(d.friendStates || {}).filter((x) => x.online).length;
  if (online) box.append(pill('在线好友', 'ok', numText(online)));
}

function shortPath(p) {
  if (!p) return '';
  return p.length > 28 ? `…${p.slice(-26)}` : p;
}

function render() {
  const d = state.data;
  if (!d) return;

  renderNav();
  renderPills(d);

  const v = VIEWS.find((x) => x.id === state.view) || VIEWS[0];
  document.getElementById('view-title').textContent = v.title;
  document.getElementById('view-sub').textContent = v.sub;

  const host = document.getElementById('view');
  host.innerHTML = '';
  const renderers = {
    overview: viewOverview,
    analytics: viewAnalytics,
    library: viewLibrary,
    sessions: viewSessions,
    friends: viewFriends,
    settings: viewSettings,
  };
  host.append((renderers[v.id] || viewOverview)(d));

  document.getElementById('rail-foot').innerHTML = '';
  const foot = document.getElementById('rail-foot');
  foot.append(el('div', {}, el('span', { class: 'dot', style: 'background:var(--ok)' }), '本机数据 · 不上传'));
  foot.append(el('div', { text: `会话 ${numText((d.sessions || []).length)} 次 · 好友 ${numText((d.friends || []).length)} 个` }));
  if (d.lastScan) foot.append(el('div', { text: `上次扫描 ${new Date(d.lastScan).toLocaleTimeString('zh-CN')}` }));
}

function setTheme(theme) {
  state.theme = theme;
  localStorage.setItem('gv.theme', theme);
  document.documentElement.dataset.theme = theme;
}

function connect() {
  const es = new EventSource('/api/stream');
  const live = document.getElementById('live');
  es.addEventListener('state', (e) => {
    state.data = JSON.parse(e.data);
    state.connected = true;
    live.classList.remove('is-off');
    document.getElementById('boot').classList.add('is-hidden');
    render();
  });
  es.onerror = () => {
    state.connected = false;
    live.classList.add('is-off');
    // EventSource 自己会重连；这里只更新状态灯。
  };
}

function init() {
  setTheme(state.theme);
  renderNav();

  // 静态按钮里的图标占位（HTML 里只写了 data-icon）。
  for (const span of document.querySelectorAll('[data-icon]')) {
    const name = span.dataset.icon;
    if (!name) continue;
    span.replaceWith(icon(name, 16));
  }

  document.getElementById('btn-theme').addEventListener('click', () => {
    setTheme(state.theme === 'dark' ? 'light' : 'dark');
  });
  document.getElementById('btn-refresh').addEventListener('click', async () => {
    await api('/api/refresh', { method: 'POST' });
    toast('已重新读取', 'ok');
  });

  // 浏览器通知授权（用户点了才申请）。
  if ('Notification' in window && Notification.permission === 'default') {
    Notification.requestPermission().catch(() => {});
  }

  connect();
}

init();
