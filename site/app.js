// The silicon-top page: a pretend Mac you can overload.
// Everything here is simulated. Nothing is read from the visitor's machine.
(() => {
  "use strict";
  const $ = (id) => document.getElementById(id);
  const calm = matchMedia("(prefers-reduced-motion: reduce)");
  const clamp = (v, a, b) => Math.min(b, Math.max(a, v));
  const rand = (a, b) => a + Math.random() * (b - a);

  // ---- the machines -------------------------------------------------------
  const HOSTS = [
    { name: "mac-mini", chip: "Apple M4 6E/4P · 10 GPU", e: 6, p: 4, gpu: 10, ram: 16, idle: 3.4, cpuW: 24, gpuW: 15, fan: [1000, 4900] },
    { name: "studio", chip: "Apple M4 Max 4E/12P · 40 GPU", e: 4, p: 12, gpu: 40, ram: 128, idle: 9, cpuW: 58, gpuW: 62, fan: [1300, 3500] },
    { name: "old-intel", chip: "Core i7-9750H 8P", e: 0, p: 8, gpu: 0, ram: 16, idle: 9, cpuW: 45, gpuW: 0, fan: null, intel: true },
  ];

  // cpu is in cores, gpu in M4-sized shares, mem in GB.
  const JOBS = [
    { label: "Open 40 Chrome tabs", say: "40 Chrome tabs opened", procs: () => Array.from({ length: 4 }, () => ({ cmd: "Google Chrome Helper (Renderer)", cpu: rand(0.3, 0.9), gpu: 0.03, mem: rand(0.9, 1.7) })) },
    { label: "Compile something huge", say: "Compile started", procs: () => [{ cmd: "clang", cpu: 3.4, gpu: 0, mem: 1.6 }, { cmd: "ld", cpu: 0.9, gpu: 0, mem: 1.1 }] },
    { label: "Run a local LLM", say: "Local LLM started", procs: () => [{ cmd: "llama-server", cpu: 0.8, gpu: 0.8, mem: 6.5 }] },
    { label: "Export 8K video", say: "Video export started", procs: () => [{ cmd: "ffmpeg", cpu: 2.6, gpu: 0.35, mem: 2.2 }, { cmd: "VTEncoderXPCService", cpu: 0.4, gpu: 0.15, mem: 0.4 }] },
    { label: "Join a video call", say: "Video call joined", procs: () => [{ cmd: "Video Call (you're on mute)", cpu: 1.3, gpu: 0.2, mem: 1.4 }] },
  ];
  const BASE = [["WindowServer", 0.12, 0.03, 0.4], ["kernel_task", 0.06, 0, 0.3], ["mactop", 0.02, 0, 0.04], ["Finder", 0.01, 0, 0.12], ["Terminal", 0.02, 0.01, 0.14]];
  const PROTECTED = {
    kernel_task: "kernel_task says no",
    WindowServer: "Killing WindowServer would log you out. Denied",
  };

  let pid = 4200;
  const spawn = (p, sticky) => ({ pid: (pid += 1 + Math.floor(Math.random() * 40)), wob: Math.random() * 9, sticky, ...p });
  const N = 90;
  const machines = HOSTS.map((h) => ({
    h, cores: new Array(h.e + h.p).fill(3), temp: 38, gpu: 1, mem: h.ram * 0.3, swap: 0, rpm: h.fan ? h.fan[0] : 0,
    cpuW: 0.4, gpuW: 0.02, dramW: 0.1, otherW: h.idle, note: "",
    procs: BASE.map(([cmd, cpu, gpu, mem]) => spawn({ cmd: h.intel && cmd === "mactop" ? "sh (silicon-top probe)" : cmd, cpu, gpu, mem }, true)),
    hist: { gpu: new Array(N).fill(1), power: Array.from({ length: N }, () => [0.4, 0.02, 0.1, h.idle]), mem: new Array(N).fill(30) },
  }));
  let cur = 0;
  let sortKey = "cpu";
  const M = () => machines[cur];

  // ---- simulation ---------------------------------------------------------
  function step(m, t) {
    const { h } = m;
    let cpu = 0, gpu = 0, mem = h.ram * 0.24;
    for (const p of m.procs) {
      const w = 1 + 0.22 * Math.sin(t * 1.3 + p.wob) + rand(-0.08, 0.08);
      p.wantCpu = p.cpu * w;
      p.wantGpu = p.gpu * w;
      cpu += p.wantCpu; gpu += p.wantGpu * (10 / Math.max(h.gpu, 1)); mem += p.mem;
    }
    const n = h.e + h.p;
    const squeeze = Math.min(1, n / cpu);
    for (const p of m.procs) {
      p.cpuNow = p.wantCpu * squeeze * 100;
      p.gpuNow = h.gpu ? p.wantGpu * 1000 * Math.min(1, 1 / Math.max(gpu, 0.01)) : 0;
    }
    // Light work goes to efficiency cores, heavy work wakes the performance cores.
    let left = Math.min(cpu, n);
    const heavy = clamp((left - 0.5) / 2, 0, 1);
    const fill = new Array(n).fill(0);
    const pTake = Math.min(h.p, h.e ? left * 0.72 * heavy : left);
    const eTake = Math.min(h.e, left - pTake);
    left -= pTake + eTake;
    const pAll = Math.min(h.p, pTake + left);
    for (let i = 0; i < h.e; i++) fill[i] = clamp(eTake - i * 0.55, 0, 1) || eTake / (h.e * 4);
    for (let i = 0; i < h.p; i++) fill[h.e + i] = clamp(pAll - i * 0.8, 0, 1);
    m.cores = m.cores.map((v, i) => v + (clamp(fill[i] * 100 + rand(-6, 6), 0.4, 100) - v) * 0.45);

    m.gpu += (clamp(gpu * 100 + rand(-3, 3), 0.5, 100) - m.gpu) * 0.35;
    const load = m.cores.reduce((a, b) => a + b, 0) / n / 100;
    m.load = load;
    m.cpuW += (0.2 + h.cpuW * load ** 1.25 - m.cpuW) * 0.4;
    m.gpuW = h.gpu ? h.gpuW * (m.gpu / 100) ** 1.2 : 0;
    m.dramW = 0.08 + (h.ram > 64 ? 6 : 2.2) * (load * 0.5 + m.gpu / 200);
    m.otherW += (h.idle + m.rpm / 2500 + rand(-0.2, 0.2) - m.otherW) * 0.3;

    const cap = h.ram * 0.94;
    m.used = (m.used || h.ram * 0.3) + (Math.min(mem, cap) - (m.used || h.ram * 0.3)) * 0.3;
    m.swap += (Math.max(0, mem - cap) - m.swap) * 0.25;

    const heat = (m.cpuW + m.gpuW) / (h.cpuW + h.gpuW);
    const cooling = h.fan ? (m.rpm - h.fan[0]) / (h.fan[1] - h.fan[0]) : 0.3;
    m.temp += (36 + 78 * heat ** 0.7 - 9 * cooling - m.temp) * 0.12;
    if (h.fan) {
      const want = h.fan[0] + (h.fan[1] - h.fan[0]) * clamp((m.temp - 58) / 36, 0, 1);
      m.rpm += (want - m.rpm) * 0.12;
    }
    const push = (a, v) => { a.push(v); a.shift(); };
    push(m.hist.gpu, m.gpu);
    push(m.hist.power, [m.cpuW, m.gpuW, m.dramW, m.otherW]);
    push(m.hist.mem, (m.used / h.ram) * 100);
  }

  // ---- drawing ------------------------------------------------------------
  let C = {};
  const readColours = () => {
    const s = getComputedStyle(document.documentElement);
    for (const k of ["pcore", "ecore", "gpu", "mem", "swap", "fan", "good", "warn", "crit", "other", "border", "header"]) C[k] = s.getPropertyValue("--" + k).trim();
  };
  const level = (v, w, c) => (v >= c ? "crit" : v >= w ? "warn" : "good");
  const tint = (role, text) => `<span style="color:var(--${role})">${text}</span>`;
  const NA = '<p class="soft">not available on this host</p>';
  const GB = (v) => (v < 1 ? Math.round(v * 1024) + " MB" : v.toFixed(1) + " GB");
  const meter = (role) => `<div class="meter" style="color:var(--${role})"><span></span></div>`;

  // Panels are rebuilt when the host changes and only updated in between.
  function build() {
    const m = M(), { h } = m;
    let cores = "";
    for (let i = 0; i < h.e + h.p; i++) {
      const e = i < h.e;
      cores += `<div class="core"><i style="color:var(--${e ? "ecore" : "pcore"})">${e ? "E" + i : "P" + (i - h.e)}</i>${meter(e ? "ecore" : "pcore")}<i></i></div>`;
    }
    $("p-cpu").innerHTML = `<div class="line" id="cpu-l"></div><div class="cores">${cores}</div>`;
    $("p-gpu").innerHTML = h.gpu ? `<div class="line" id="gpu-l"></div>${meter("gpu")}<canvas class="spark" id="gpu-s" aria-hidden="true"></canvas>` : NA;
    $("p-power").innerHTML = h.intel ? NA : `<div class="line" id="pow-l"></div><div class="line" id="pow-k"></div><canvas class="spark" id="pow-s" aria-hidden="true"></canvas>`;
    $("p-mem").innerHTML = `<div class="line" id="mem-l"></div>${meter("mem")}<div class="line" id="swp-l"></div>${meter("swap")}<div class="line" id="prs-l"></div>`;
    $("p-temps").innerHTML = h.intel ? NA : '<div class="tempgrid" id="tmp"></div>';
    $("p-fans").innerHTML = h.fan
      ? `<div class="fanrow"><svg viewBox="0 0 40 40" aria-hidden="true"><circle cx="20" cy="20" r="18.5" fill="none" stroke="currentColor" opacity=".4"/><g id="blades" fill="currentColor">${[0, 72, 144, 216, 288].map((a) => `<path transform="rotate(${a} 20 20)" d="M20 18C17 12 19 5 25 4c3 4 1 11-5 14z"/>`).join("")}<circle cx="20" cy="20" r="3"/></g></svg><div id="fan-l"></div></div>`
      : NA;
    document.querySelectorAll("[data-host]").forEach((b) => b.setAttribute("aria-pressed", String(+b.dataset.host === cur)));
    $("h-host").textContent = h.name;
    $("h-chip").textContent = h.chip;
    render();
  }

  const setMeter = (el, pct) => { el.firstElementChild.style.transform = `scaleX(${clamp(pct, 0, 100) / 100})`; };

  function render() {
    const m = M(), { h } = m;
    const avg = (a) => a.reduce((x, y) => x + y, 0) / a.length;
    const e = h.e ? avg(m.cores.slice(0, h.e)) : 0, p = avg(m.cores.slice(h.e));
    const pct = (v) => tint(level(v, 70, 90), v.toFixed(1) + "%");
    $("cpu-l").innerHTML = h.intel
      ? `<span>CPU ${pct(p)}</span>`
      : `<span>${tint("ecore", "E")} ${pct(e)} ${(1 + e * 0.019).toFixed(2)}GHz</span><span>${tint("pcore", "P")} ${pct(p)} ${(1.3 + p * 0.031).toFixed(2)}GHz</span>`;
    document.querySelectorAll("#p-cpu .core").forEach((row, i) => {
      setMeter(row.children[1], m.cores[i]);
      row.lastElementChild.textContent = Math.round(m.cores[i]) + "%";
    });

    const hot = m.temp >= 92, warm = m.temp >= 80;
    const therm = hot ? "Serious" : warm ? "Fair" : "Nominal";
    $("h-therm").innerHTML = "thermal " + tint(hot ? "crit" : warm ? "warn" : "good", therm);
    $("h-note").innerHTML = h.intel ? tint("warn", "intel · degraded") : m.used / h.ram > 0.93 ? tint("crit", "memory pressure") : "";
    $("term").classList.toggle("hot", hot && !h.intel);

    if (h.gpu) {
      $("gpu-l").innerHTML = `<span>util ${pct(m.gpu)}</span><span>${(0.34 + m.gpu * 0.0114).toFixed(2)}GHz</span><span>${m.gpuW.toFixed(2)}W</span><span class="soft">${h.gpu} cores</span>`;
      setMeter($("p-gpu").querySelector(".meter"), m.gpu);
      stack($("gpu-s"), m.hist.gpu.map((v) => [v]), [C.gpu], 100);
    }
    if (!h.intel) {
      const parts = [["cpu", m.cpuW, "pcore"], ["gpu", m.gpuW, "gpu"], ["dram", m.dramW, "mem"], ["other", m.otherW, "other"]];
      $("pow-l").innerHTML = `<b>total ${(m.cpuW + m.gpuW + m.dramW + m.otherW).toFixed(1)}W</b><span class="soft">soc ${(m.cpuW + m.gpuW + m.dramW).toFixed(1)}W</span>`;
      $("pow-k").innerHTML = parts.map(([n, v, r]) => `<span><i class="key-dot" style="background:var(--${r})"></i>${n} ${v.toFixed(1)}W</span>`).join("");
      stack($("pow-s"), m.hist.power, [C.pcore, C.gpu, C.mem, C.other]);
      const T = m.temp;
      $("tmp").innerHTML = [["E-Core", T * 0.82], ["P-Core", T], ["GPU", 34 + (T - 34) * 0.4 + m.gpu * 0.32], ["SoC", T * 0.76], ["Memory", 27 + (T - 27) * 0.4], ["SSD", 26 + (T - 26) * 0.35], ["Wireless", 27 + (T - 27) * 0.2], ["Your lap", 31 + (T - 36) * 0.22]]
        .map(([n, v]) => `<div><span class="${n === "Your lap" ? "soft" : ""}">${n}</span>${tint(v >= 92 ? "crit" : v >= 80 ? "warn" : "text", Math.round(v) + "°")}</div>`).join("");
    }
    const mp = (m.used / h.ram) * 100, meters = $("p-mem").querySelectorAll(".meter");
    $("mem-l").innerHTML = `<span>${tint("mem", "used")} ${GB(m.used)}<span class="soft"> / ${h.ram} GB</span></span>${tint(level(mp, 75, 90), Math.round(mp) + "%")}`;
    setMeter(meters[0], mp);
    const swapMax = Math.max(4, 2 ** Math.ceil(Math.log2(m.swap + 0.1)));
    $("swp-l").innerHTML = `<span>${tint("swap", "swap")} ${GB(m.swap)}<span class="soft"> / ${swapMax} GB</span></span>`;
    setMeter(meters[1], (m.swap / swapMax) * 100);
    const pr = m.swap > 5 ? ["crit", "Critical"] : mp > 88 ? ["warn", "Warning"] : ["good", "Normal"];
    $("prs-l").innerHTML = `<span>pressure ${tint(...pr)}</span>`;

    if (h.fan) {
      const q = (m.rpm - h.fan[0]) / (h.fan[1] - h.fan[0]);
      $("fan-l").innerHTML = `<b>${Math.round(m.rpm)}</b> rpm<br><span class="soft">${q > 0.85 ? "cleared for takeoff" : q > 0.4 ? "audible" : q > 0.08 ? "spinning up" : "silent"}</span>`;
    }
    procs();
  }

  // Rows are reused so keyboard focus survives a refresh.
  function procs() {
    const m = M(), box = $("p-procs");
    const key = { cpu: "cpuNow", gpu: "gpuNow", rss: "mem" }[sortKey];
    const list = [...m.procs].sort((a, b) => (b[key] || 0) - (a[key] || 0)).slice(0, 10);
    // Hold the order still while someone is aiming at a row.
    if (box.matches(":hover") || box.contains(document.activeElement)) {
      const order = [...box.children].map((r) => +r.dataset.pid);
      const at = (p) => { const i = order.indexOf(p.pid); return i < 0 ? 99 : i; };
      list.sort((a, b) => at(a) - at(b));
    }
    while (box.children.length > list.length) box.lastElementChild.remove();
    while (box.children.length < list.length) {
      const b = document.createElement("button");
      b.type = "button"; b.className = "prow";
      b.innerHTML = '<span></span><span></span><span class="opt"></span><span></span><span></span>';
      box.append(b);
    }
    list.forEach((p, i) => {
      const r = box.children[i], c = r.children;
      r.dataset.pid = p.pid;
      r.setAttribute("aria-label", `Kill ${p.cmd}, ${Math.round(p.cpuNow || 0)}% CPU, ${GB(p.mem)}`);
      c[0].textContent = p.pid;
      c[1].textContent = (p.cpuNow || 0).toFixed(1);
      c[1].style.color = `var(--${level(p.cpuNow || 0, 70, 150)})`;
      c[2].textContent = p.gpuNow > 1 ? p.gpuNow.toFixed(0) : "·";
      c[3].textContent = GB(p.mem);
      c[4].textContent = p.cmd;
    });
  }

  function fit(cv) {
    const d = Math.min(devicePixelRatio || 1, 2), w = cv.clientWidth, h = cv.clientHeight;
    if (cv.width !== Math.round(w * d) || cv.height !== Math.round(h * d)) { cv.width = Math.round(w * d); cv.height = Math.round(h * d); }
    const g = cv.getContext("2d");
    g.setTransform(d, 0, 0, d, 0, 0);
    g.clearRect(0, 0, w, h);
    return [g, w, h];
  }

  function stack(cv, rows, colours, max) {
    const [g, w, h] = fit(cv);
    const top = max || Math.max(8, ...rows.map((r) => r.reduce((a, b) => a + b, 0)));
    const bw = w / rows.length;
    rows.forEach((r, i) => {
      let y = h;
      r.forEach((v, k) => {
        const bh = (v / top) * h;
        g.fillStyle = colours[k];
        const x = Math.floor(i * bw);
        g.fillRect(x, y - bh, Math.floor((i + 1) * bw) - x, bh);
        y -= bh;
      });
    });
  }

  // ---- the wordmark: a die whose cells run at the pretend Mac's temperature
  const FONT = {
    s: ["....", ".###", "#...", ".##.", "...#", "###."], i: ["#", ".", "#", "#", "#", "#"], l: ["#", "#", "#", "#", "#", "#"],
    c: ["...", ".##", "#..", "#..", "#..", ".##"], o: ["....", ".##.", "#..#", "#..#", "#..#", ".##."],
    n: ["....", "###.", "#..#", "#..#", "#..#", "#..#"], "-": ["...", "...", "...", "###", "...", "..."],
    t: [".#.", "###", ".#.", ".#.", ".#.", "..#"], p: ["....", "###.", "#..#", "###.", "#...", "#..."],
  };
  const SUB = 3; // each letter pixel is SUB x SUB cells
  const die = $("die");
  let cells = [], cols = 0, rowsN = 0;
  function layout() {
    const lines = innerWidth < 620 ? ["silicon", "-top"] : ["silicon-top"];
    cells = []; cols = 0;
    lines.forEach((word, li) => {
      let x = 0;
      for (const ch of word) {
        const gl = FONT[ch];
        gl.forEach((row, y) => [...row].forEach((c, dx) => {
          if (c !== "#") return;
          for (let a = 0; a < SUB; a++) for (let b = 0; b < SUB; b++) cells.push({ x: (x + dx) * SUB + a, y: (li * 7 + y) * SUB + b, t: 0, r: Math.random() });
        }));
        x += gl[0].length + 1;
      }
      cols = Math.max(cols, (x - 1) * SUB);
    });
    rowsN = (lines.length * 7 - 1) * SUB;
    die.style.aspectRatio = `${cols} / ${rowsN}`;
  }
  const ptr = { x: -99, y: -99, on: false };
  die.addEventListener("pointermove", (e) => {
    const r = die.getBoundingClientRect();
    ptr.x = ((e.clientX - r.left) / r.width) * cols;
    ptr.y = ((e.clientY - r.top) / r.height) * rowsN;
    ptr.on = true;
  });
  die.addEventListener("pointerleave", () => { ptr.on = false; });

  const hex = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
  let ramp = [];
  function buildRamp() {
    const stops = [C.header, C.ecore, C.warn, C.swap, C.crit].map((c) => hex(c.length === 4 ? "#" + [...c.slice(1)].map((x) => x + x).join("") : c));
    ramp = Array.from({ length: 64 }, (_, i) => {
      const f = (i / 63) * (stops.length - 1), k = Math.min(Math.floor(f), stops.length - 2), u = f - k;
      return `rgb(${stops[k].map((v, j) => Math.round(v + (stops[k + 1][j] - v) * u)).join(",")})`;
    });
  }
  function drawDie(t) {
    const [g, w] = fit(die), s = w / cols, m = M();
    const base = clamp(0.33 + (m.temp - 36) / 100, 0.33, 0.95);
    for (const c of cells) {
      const wave = Math.sin(c.x * 0.09 - t * 0.9) * Math.sin(c.y * 0.21 + t * 0.5);
      const want = clamp(base + wave * 0.13 + (c.r - 0.5) * 0.16, 0.08, 1);
      c.t += (want - c.t) * (c.t > want ? 0.03 : 0.12);
      if (ptr.on) {
        const d = Math.hypot(c.x - ptr.x, c.y - ptr.y);
        if (d < 7) c.t = Math.max(c.t, 1 - d * 0.07);
      }
      g.fillStyle = ramp[Math.round(clamp(c.t, 0, 1) * 63)];
      g.fillRect(c.x * s, c.y * s, s * 0.84, s * 0.84);
    }
  }

  // ---- fan noise (off until asked for) ------------------------------------
  let audio = null, noisy = false;
  function noise() {
    noisy = !noisy;
    if (noisy && !audio) {
      const AC = window.AudioContext || window.webkitAudioContext;
      if (!AC) { noisy = false; return; }
      const ctx = new AC(), buf = ctx.createBuffer(1, ctx.sampleRate * 2, ctx.sampleRate), d = buf.getChannelData(0);
      for (let i = 0; i < d.length; i++) d[i] = Math.random() * 2 - 1;
      const src = ctx.createBufferSource(), f = ctx.createBiquadFilter(), g = ctx.createGain();
      src.buffer = buf; src.loop = true; f.type = "bandpass"; f.Q.value = 0.8; g.gain.value = 0;
      src.connect(f).connect(g).connect(ctx.destination); src.start();
      audio = { ctx, f, g };
    }
    $("b-noise").setAttribute("aria-pressed", String(noisy));
    $("noise-state").textContent = noisy ? "on" : "off";
    if (audio && noisy) audio.ctx.resume();
    hum();
  }
  function hum() {
    if (!audio) return;
    const m = M(), q = m.h.fan ? (m.rpm - m.h.fan[0]) / (m.h.fan[1] - m.h.fan[0]) : 0, now = audio.ctx.currentTime;
    audio.g.gain.setTargetAtTime(noisy && !document.hidden ? 0.008 + q * 0.13 : 0, now, 0.3);
    audio.f.frequency.setTargetAtTime(180 + q * 900, now, 0.4);
  }

  // ---- controls -----------------------------------------------------------
  const say = (s) => { $("say").textContent = s; };
  function flash(s) {
    const n = $("h-note");
    n.innerHTML = tint("warn", s);
    flashUntil = performance.now() + 1600;
    say(s);
  }
  let flashUntil = 0;

  JOBS.forEach((j) => {
    const b = document.createElement("button");
    b.type = "button"; b.textContent = j.label;
    b.addEventListener("click", () => {
      const m = M();
      if (m.procs.length > 60) return flash("fork: Resource temporarily unavailable");
      j.procs().forEach((p) => m.procs.push(spawn(p)));
      say(`${j.say} on ${m.h.name}`);
    });
    $("jobs").append(b);
  });
  const nap = document.createElement("button");
  nap.type = "button"; nap.className = "calm"; nap.textContent = "Let it rest";
  nap.addEventListener("click", () => { M().procs = M().procs.filter((p) => p.sticky); say("All jobs stopped"); });
  $("jobs").append(nap);

  $("p-procs").addEventListener("click", (e) => {
    const row = e.target.closest(".prow");
    if (!row) return;
    const m = M(), p = m.procs.find((x) => x.pid === +row.dataset.pid);
    if (!p) return;
    if (PROTECTED[p.cmd]) return flash(PROTECTED[p.cmd]);
    if (p.cmd === "mactop") return flash("That one feeds this screen. Spared");
    if (p.sticky) { flash(`${p.cmd} relaunched itself`); p.pid = (pid += 7); return; }
    m.procs = m.procs.filter((x) => x !== p);
    say(`Killed ${p.cmd}`);
    procs();
  });

  const host = (i) => { cur = i; build(); hum(); say(`Showing ${HOSTS[i].name}`); };
  document.querySelectorAll("[data-host]").forEach((b) => b.addEventListener("click", () => host(+b.dataset.host)));
  const SORTS = ["cpu", "gpu", "rss"];
  const sort = () => {
    sortKey = SORTS[(SORTS.indexOf(sortKey) + 1) % SORTS.length];
    $("procs-h").textContent = `Processes · by ${sortKey}`;
    procs();
  };
  const THEMES = ["catppuccin-mocha", "dracula", "nord", "mono"];
  function theme(name) {
    document.documentElement.dataset.theme = name;
    $("theme-name").textContent = name;
    readColours(); buildRamp(); render();
    if (calm.matches) drawDie(0);
    try { localStorage.setItem("theme", name); } catch { /* private mode */ }
  }
  const nextTheme = () => theme(THEMES[(THEMES.indexOf(document.documentElement.dataset.theme) + 1) % THEMES.length]);
  $("b-sort").addEventListener("click", sort);
  $("b-theme").addEventListener("click", nextTheme);
  $("b-noise").addEventListener("click", noise);
  addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.metaKey || e.altKey || e.repeat) return;
    const k = e.key.toLowerCase();
    if (k >= "1" && k <= "3" && k.length === 1) host(+k - 1);
    else if (k === "s") sort();
    else if (k === "c") nextTheme();
    else if (k === "f") noise();
  });

  // ---- install tabs and copy ----------------------------------------------
  const tabs = [...document.querySelectorAll("[role=tab]")];
  const pick = (t) => tabs.forEach((x) => {
    const on = x === t;
    x.setAttribute("aria-selected", String(on));
    x.tabIndex = on ? 0 : -1;
    $(x.getAttribute("aria-controls")).hidden = !on;
  });
  tabs.forEach((t, i) => {
    t.addEventListener("click", () => pick(t));
    t.addEventListener("keydown", (e) => {
      const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
      if (!d) return;
      const n = tabs[(i + d + tabs.length) % tabs.length];
      pick(n); n.focus();
    });
  });
  document.querySelectorAll(".copy").forEach((b) => b.addEventListener("click", async () => {
    const pre = b.parentElement.querySelector("pre");
    try {
      await navigator.clipboard.writeText(pre.innerText.trim());
      b.textContent = "Copied";
    } catch {
      getSelection().selectAllChildren(pre);
      b.textContent = "Selected";
    }
    setTimeout(() => { b.textContent = "Copy"; }, 1600);
  }));

  // ---- run ----------------------------------------------------------------
  let saved = null;
  try { saved = localStorage.getItem("theme"); } catch { /* private mode */ }
  for (let i = 0; i < N; i++) machines.forEach((m) => step(m, i * 0.5));
  readColours();
  build();
  theme(THEMES.includes(saved) ? saved : THEMES[0]);
  layout();
  drawDie(0);
  addEventListener("resize", () => { layout(); drawDie(performance.now() / 1000); render(); });

  let last = 0, angle = 0, prev = 0;
  function frame(ms) {
    const dt = Math.min(0.1, (ms - prev) / 1000);
    prev = ms;
    if (ms - last > 500) {
      last = ms;
      machines.forEach((m) => step(m, ms / 1000));
      const keep = ms < flashUntil ? $("h-note").innerHTML : null;
      render();
      if (keep) $("h-note").innerHTML = keep;
      hum();
      if (calm.matches) { for (let i = 0; i < 12; i++) drawDie(0); }
    }
    if (!calm.matches) {
      if (scrollY < innerHeight) drawDie(ms / 1000);
      const bl = $("blades");
      if (bl) {
        angle = (angle + dt * M().rpm * 0.28) % 360;
        bl.setAttribute("transform", `rotate(${angle} 20 20)`);
      }
    }
    requestAnimationFrame(frame);
  }
  requestAnimationFrame(frame);
  document.addEventListener("visibilitychange", hum);
})();
