// cue site: install tabs, operations datasheet, decode headings, and a scripted replay of the TUI.
(() => {
  const $ = (s) => document.querySelector(s);
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;

  // ---- install tabs + copy ------------------------------------------------------
  const cmd = $("#cmd"), copy = $("#copy");
  document.querySelectorAll(".install-tabs button").forEach((b) => {
    b.addEventListener("click", () => {
      document.querySelectorAll(".install-tabs button").forEach((x) => x.setAttribute("aria-selected", x === b));
      cmd.textContent = b.dataset.cmd;
    });
  });
  copy.addEventListener("click", async () => {
    try { await navigator.clipboard.writeText(cmd.textContent); } catch (_) { /* ignore */ }
    copy.textContent = "copied ✓";
    copy.classList.add("done");
    setTimeout(() => { copy.textContent = "copy"; copy.classList.remove("done"); }, 1600);
  });

  // ---- decode effect ------------------------------------------------------------
  const GLYPHS = "!<>-_\\/[]{}—=+*^?#01";
  const decode = (el, delay = 0) => {
    const text = el.dataset.text;
    if (reduce || !text) return;
    const chars = [...text];
    let frame = 0;
    const total = 14 + chars.length * 1.4;
    setTimeout(() => {
      const t = setInterval(() => {
        el.textContent = chars.map((c, i) => c === " " ? " " : frame > i * 1.4 + 8 ? c : GLYPHS[(Math.random() * GLYPHS.length) | 0]).join("");
        if (++frame > total) { clearInterval(t); el.textContent = text; }
      }, 32);
    }, delay);
  };
  document.querySelectorAll("h1 .decode").forEach((el, i) => decode(el, 120 + i * 140));

  // ---- operations ----------------------------------------------------------------
  // [name, desc, flags, command, note]
  const OPS = [
    ["convert", "mp4 mkv webm mov mp3 wav …", "--format --mode --quality", "ffmpeg -i talk.mov -c:v libx264 -preset medium -crf 22 -pix_fmt yuv420p -c:a aac -b:a 192k -movflags +faststart talk-converted.mp4", "copy mode rewraps streams without re-encoding: instant and lossless when the codec fits the container."],
    ["compress", "by quality, or to a target size", "--by --level --size --codec", "ffmpeg -i talk.mov -c:v libx264 -preset medium -pix_fmt yuv420p -b:v 131k -maxrate 196k -bufsize 262k -c:a aac -b:a 128k -movflags +faststart talk-small.mp4", "--size 25 works out the bitrate from the duration so the file lands under 25 MB. h265 is ~40% smaller again."],
    ["trim", "cut by start / end", "--start --end --mode", "ffmpeg -ss 70.000 -i talk.mp4 -t 95.000 -map 0 -c copy -avoid_negative_ts make_zero talk-trim.mp4", "fast copies streams and snaps to keyframes. precise re-encodes for frame-exact cuts. times accept 90, 1:30, 00:01:30.5 or 1m30s."],
    ["audio", "extract, remove, normalise", "--action --format --quality", "ffmpeg -i talk.mp4 -vn -c:a libmp3lame -q:a 2 talk-audio.mp3", "normalise runs EBU R128 loudnorm, the same target streaming services use."],
    ["gif", "palette-optimised gifs", "--start --length --width --fps", "ffmpeg -ss 3 -t 4 -i demo.mp4 -filter_complex 'fps=15,scale=480:-2:flags=lanczos,split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=5' -loop 0 demo-clip.gif", "builds a custom palette per clip, so gifs come out sharp instead of banded."],
    ["resize", "2160p → 360p or custom", "--to --width", "ffmpeg -i clip.mp4 -vf scale=-2:720:flags=lanczos -c:v libx264 -crf 20 -pix_fmt yuv420p -c:a copy clip-720p.mp4", "portrait-aware: for vertical video the preset applies to the short side."],
    ["speed", "0.25× – 4×, pitch kept", "--factor", "ffmpeg -i clip.mp4 -filter_complex '[0:v]setpts=PTS/2[v];[0:a]atempo=2[a]' -map '[v]' -map '[a]' -c:v libx264 -crf 20 -c:a aac clip-2x.mp4", "chains atempo filters past ffmpeg's 0.5–2× limit so audio stays in sync and in pitch."],
    ["rotate", "90° 180° mirror flip", "--how", "ffmpeg -i clip.mp4 -vf transpose=1 -c:v libx264 -crf 18 -pix_fmt yuv420p -c:a copy clip-rotated.mp4", "fixes sideways phone footage in one step."],
    ["merge", "join clips end to end", "--mode", "ffmpeg -i a.mp4 -i b.mp4 -filter_complex '[0:v]scale=1920:1080:…,pad=…[v0];[1:v]…[v1];[v0][a0][v1][a1]concat=n=2:v=1:a=1[v][a]' -map '[v]' -map '[a]' a-merged.mp4", "safe scales, pads and resamples so any clips join. fast uses the concat demuxer when clips already match."],
    ["frames", "thumbnail · sheet · every n s", "--kind --at --every --format", "ffmpeg -i film.mp4 -vf fps=16/5400,scale=480:-2,tile=4x4:padding=6:margin=6 -frames:v 1 film-sheet.jpg", "sheet samples 16 frames evenly across the whole video into one 4×4 contact sheet."],
    ["subtitles", "embed or burn in", "--file --mode", "ffmpeg -i film.mp4 -i film.srt -map 0:v -map 0:a? -map 1:0 -c copy -c:s mov_text film-subbed.mp4", "picks up film.srt next to film.mp4 automatically. burn needs an ffmpeg built with libass."],
    ["info", "what's inside a file", "--json", "ffprobe -v error -print_format json -show_format -show_streams film.mp4", "streams, codecs, bitrates, frame rate and channels, laid out readably. --json for the raw output."],
  ];
  const table = $("#op-table"), filter = $("#filter"), count = $("#count");
  const dName = $("#d-name"), dFlags = $("#d-flags"), dCmd = $("#d-cmd"), dNote = $("#d-note");
  const esc = (s) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;");
  const hl = (c) => esc(c).split(" ").map((w, i) => {
    if (i === 0) return `<span class="k">${w}</span>`;
    if (/^-[a-z:]/i.test(w)) return `<span class="f">${w}</span>`;
    if (w.startsWith("'")) return `<span class="s">${w}</span>`;
    return w;
  }).join(" ");
  let selected = 0;
  const show = (i) => {
    selected = i;
    const [n, , f, c, note] = OPS[i];
    dName.textContent = n;
    dFlags.textContent = f;
    dCmd.innerHTML = "<span class=\"cm\">$ cue " + n + " …  # runs:</span>\n" + hl(c);
    dNote.textContent = note;
    table.querySelectorAll("li[data-i]").forEach((li) => li.setAttribute("aria-selected", +li.dataset.i === i));
  };
  const draw = () => {
    const q = filter.value.trim().toLowerCase();
    table.innerHTML = "";
    let shown = 0;
    OPS.forEach(([n, d], i) => {
      if (q && !n.includes(q) && !d.toLowerCase().includes(q)) return;
      shown++;
      const li = document.createElement("li");
      li.dataset.i = i;
      li.setAttribute("role", "option");
      li.innerHTML = `<span class="n">${String(i + 1).padStart(2, "0")}</span><span class="name">${n}</span><span class="desc">${esc(d)}</span>`;
      li.addEventListener("click", () => show(i));
      li.addEventListener("mouseenter", () => matchMedia("(hover: hover)").matches && show(i));
      table.appendChild(li);
    });
    if (!shown) table.innerHTML = '<li class="empty">no match · esc to clear</li>';
    count.textContent = `${shown}/${OPS.length}`;
    const first = table.querySelector("li[data-i]");
    if (first && !table.querySelector(`li[data-i="${selected}"]`)) show(+first.dataset.i);
    else show(selected);
  };
  filter.addEventListener("input", draw);
  filter.addEventListener("keydown", (e) => {
    const items = [...table.querySelectorAll("li[data-i]")].map((li) => +li.dataset.i);
    const at = items.indexOf(selected);
    if (e.key === "Escape") { filter.value = ""; draw(); filter.blur(); }
    if (e.key === "ArrowDown" && items.length) { e.preventDefault(); show(items[(at + 1) % items.length]); }
    if (e.key === "ArrowUp" && items.length) { e.preventDefault(); show(items[(at - 1 + items.length) % items.length]); }
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "/" && document.activeElement !== filter) {
      e.preventDefault();
      filter.focus({ preventScroll: true });
      $("#ops").scrollIntoView({ behavior: reduce ? "auto" : "smooth", block: "start" });
    }
  });
  draw();

  // ---- pipeline timing, reveal on scroll ------------------------------------------
  const pipe = $(".pipe");
  const sizePipe = () => pipe.style.setProperty("--h", (pipe.offsetHeight - 40) + "px");
  sizePipe();
  addEventListener("resize", sizePipe);
  const io = new IntersectionObserver((es) => es.forEach((e) => {
    if (!e.isIntersecting) return;
    e.target.classList.add("in");
    e.target.querySelectorAll(".decode-on-view").forEach((el) => decode(el, 80));
    io.unobserve(e.target);
  }), { threshold: 0.12 });
  document.querySelectorAll(".block").forEach((el) => { el.classList.add("reveal"); io.observe(el); });

  // ---- terminal replay ----------------------------------------------------------
  const W = 68, H = 19;
  const screen = $("#screen"), caption = $("#caption");

  const seg = (cls, text) => ({ cls, text });
  const len = (segs) => segs.reduce((n, s) => n + [...s.text].length, 0);
  const pad = (s, n) => s + " ".repeat(Math.max(0, n - [...s].length));
  const line = (...segs) => segs;
  const render = (lines) => {
    const out = [];
    for (let i = 0; i < H; i++) {
      const l = lines[i] || [];
      out.push(l.map((s) => s.cls ? `<span class="${s.cls}">${esc(s.text)}</span>` : esc(s.text)).join(""));
    }
    screen.innerHTML = out.join("\n");
  };
  const header = (op, pulse) => {
    const left = [seg(pulse ? "c-ad" : "c-a", "●"), seg("", " "), seg("c-b", "cue")];
    if (op) left.push(seg("c-x", "  /  "), seg("c-m", op));
    const right = [seg("c-x", "ffmpeg "), seg("c-m", "7.1"), seg("", " "), seg("c-ok", "✓")];
    return [...left, seg("", " ".repeat(Math.max(2, W - len(left) - len(right)))), ...right];
  };
  const help = (...pairs) => {
    const out = [];
    for (let i = 0; i < pairs.length; i += 2) {
      if (i) out.push(seg("c-x", "  ·  "));
      out.push(seg("c-f", pairs[i]), seg("c-x", " " + pairs[i + 1]));
    }
    return out;
  };
  const box = (content) => {
    // content: array of seg-lines, each already ≤ W-4 wide
    const top = [seg("box", "╭" + "─".repeat(W - 2) + "╮")];
    const bot = [seg("box", "╰" + "─".repeat(W - 2) + "╯")];
    return [top, ...content.map((c) => [seg("box", "│ "), ...c, seg("", " ".repeat(Math.max(0, W - 4 - len(c)))), seg("box", " │")]), bot];
  };
  const cmdLines = (args) => {
    // wrap a highlighted command to W-4 columns
    const words = [["c-a", "ffmpeg"], ...args.map((a) => [a.startsWith("-") && !/^-\d/.test(a) ? "c-m" : "c-f", a])];
    const lines = [[]]; let w = 0;
    for (const [cls, t] of words) {
      const need = (w ? 1 : 0) + t.length;
      if (w + need > W - 4 && w) { lines.push([]); w = 0; }
      if (w) { lines[lines.length - 1].push(seg("", " ")); w++; }
      lines[lines.length - 1].push(seg(cls, t)); w += t.length;
    }
    return lines;
  };
  const fill = (lines, footer) => {
    while (lines.length < H - 1) lines.push([]);
    lines[H - 1] = footer;
    return lines;
  };

  const OPS_HOME = OPS.slice(0, 9);
  const home = (cursor, filter) => {
    const l = [header(), [], [seg("c-a", "▍ "), seg("c-b", "interview.mov"), seg("c-x", "  12:41 · 1920×1080 · h264 · 412 MB")], [],
      filter ? [seg("c-f", "filter "), seg("c-a", filter + "▏")] : [seg("c-b", "what are we doing today?")], []];
    OPS_HOME.forEach(([n, d], i) => {
      l.push(i === cursor
        ? [seg("c-a", "▸ "), seg("c-b", pad(n, 11)), seg("c-m", " " + d.slice(0, 50))]
        : [seg("", "  "), seg("c-f", pad(n, 11)), seg("c-x", " " + d.slice(0, 50))]);
    });
    return fill(l, help("↑↓", "move", "type", "filter", "enter", "select", "q", "quit"));
  };

  const choice = (opts, val, sel) => opts.flatMap((o, i) => [
    ...(i ? [seg("", "  ")] : []),
    o === val ? (sel ? [seg("c-a", "● "), seg("c-b", o)] : [seg("c-f", "● " + o)]) : [seg("c-x", "○ " + o)],
  ].flat());
  const form = (row, by, size, cursorOn) => {
    const rows = [
      ["by", choice(["quality", "size"], by, row === 0)],
      ...(by === "size" ? [["target MB", [seg(row === 1 ? "c-b" : "c-f", size), ...(row === 1 && cursorOn ? [seg("c-cur", " ")] : [])]]]
        : [["level", choice(["balanced", "light", "strong"], "balanced", row === 1)]]),
      ["codec", choice(["h264", "h265"], "h264", row === 2)],
      ["output", [seg("c-x", "interview-small.mp4")]],
    ];
    const l = [header("compress"), [], [seg("c-b", "interview.mov"), seg("c-x", "  12:41 · 1920×1080 · h264 · 412 MB")], []];
    rows.forEach(([k, v], i) => l.push([seg(i === row ? "c-a" : "", i === row ? "▸ " : "  "), seg(i === row ? "c-f" : "c-m", pad(k, 14)), ...v]));
    l.push([]);
    const hint = row === 1 && by === "size" ? "e.g. 25 for Discord, 16 for WhatsApp" : row === 4 ? "enter to start" : "";
    l.push([row === 4 ? seg("c-btn", "  run ▸  ") : seg("c-m", "[run ▸]"), seg("c-i", "   " + hint)]);
    l.push([]);
    const mb = parseFloat(size) || 0;
    const kbps = Math.max(0, Math.round(mb * 8192 / 761 * 0.97 - 128));
    const args = by === "size"
      ? ["-i", "interview.mov", "-c:v", "libx264", "-preset", "medium", "-b:v", kbps + "k", "-maxrate", Math.round(kbps * 1.5) + "k", "-c:a", "aac", "-b:a", "128k", "interview-small.mp4"]
      : ["-i", "interview.mov", "-c:v", "libx264", "-preset", "medium", "-crf", "27", "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "128k", "interview-small.mp4"];
    l.push(...box(cmdLines(args)));
    return fill(l, help("↑↓", "move", "←→", "change", "enter", "next / run", "esc", "back"));
  };

  const run = (pct, t) => {
    const total = 761, done = total * pct, speed = 6.4;
    const barW = 48, full = Math.floor(pct * barW);
    const fmt = (s) => `${Math.floor(s / 60)}:${String(Math.floor(s % 60)).padStart(2, "0")}`;
    const l = [header("compress", t % 8 >= 4), [], [seg("c-b", "interview.mov")], [seg("c-x", "→ interview-small.mp4")], [],
      [seg("c-a", "━".repeat(full)), seg("c-x", "━".repeat(barW - full)), seg("c-b", "  " + String(Math.round(pct * 100)).padStart(3) + "%")], [],
      [seg("c-f", fmt(done)), seg("c-x", " / " + fmt(total)), seg("c-x", "   ·   "), seg("c-f", speed.toFixed(1) + "×"), seg("c-x", " speed   ·   eta "), seg("c-f", fmt((total - done) / speed)),
        seg("c-x", "   ·   "), seg("c-f", (pct * 24.6).toFixed(1) + " MB"), seg("c-x", " written")]];
    return fill(l, help("esc", "cancel"));
  };

  const done = () => {
    const l = [header("compress"), [], [seg("c-ok", "✓ done"), seg("c-x", " in 1m59s")], [],
      [seg("c-x", "saved   "), seg("c-b", "~/videos/interview-small.mp4")],
      [seg("c-x", "size    "), seg("c-f", "412 MB"), seg("c-x", " → "), seg("c-b", "24.6 MB"), seg("c-ok", "  -94%")],
      [seg("c-x", "result  "), seg("c-f", "12:41 · 1920×1080 · h264 · 24.6 MB")], [],
      ...box(cmdLines(["-i", "interview.mov", "-c:v", "libx264", "-preset", "medium", "-b:v", "131k", "-maxrate", "196k", "-c:a", "aac", "-b:a", "128k", "interview-small.mp4"]))];
    return fill(l, help("o", "open", "n", "next op", "c", "copy cmd", "r", "again", "q", "quit"));
  };

  const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
  const say = (s) => { caption.textContent = s; };


  async function loop() {
    if (reduce) { render(done()); say("a 412 MB interview, squeezed for Discord"); return; }
    for (;;) {
      say("pick an operation · or just type to filter");
      render(home(0)); await sleep(1300);
      render(home(1)); await sleep(1000);
      say("enter · the options are a short form with sensible defaults");
      render(form(0, "quality", "", false)); await sleep(1300);
      render(form(0, "size", "25", false)); await sleep(900);
      say("target a size: 25 MB, so it fits on Discord");
      render(form(1, "size", "", true)); await sleep(500);
      render(form(1, "size", "2", true)); await sleep(220);
      render(form(1, "size", "25", true)); await sleep(1300);
      say("the real ffmpeg command updates live, so you learn it as you go");
      render(form(4, "size", "25", false)); await sleep(1800);
      say("watch it run");
      for (let i = 0, t = 0; i <= 60; i++, t++) { render(run(i / 60, t)); await sleep(70); }
      say("done · 412 MB → 24.6 MB, original untouched");
      render(done()); await sleep(3800);
    }
  }
  // start when visible, so first paint stays cheap
  const so = new IntersectionObserver((es) => { if (es[0].isIntersecting) { so.disconnect(); loop(); } });
  render(home(0));
  so.observe(screen);
})();
