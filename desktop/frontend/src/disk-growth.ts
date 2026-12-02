import "./disk-growth.css";

type Call = <T>(method: string, ...args: unknown[]) => Promise<T>;
type Escape = (value: unknown) => string;
type Bucket = {
  category: string;
  path: string;
  project?: string;
  app?: string;
  bytes: number;
};
type Issue = { path: string; reason: string };
type Entry = {
  started: string;
  finished: string;
  trigger: string;
  planned?: string;
  root: string;
  free: number;
  total: number;
  fileIndex?: boolean;
  files: number;
  buckets?: Bucket[];
  issues?: Issue[];
  issueCount: number;
  error?: string;
};
type Prefs = { enabled: boolean; at: string; days: number };
type Contributor = { category: string; path: string; delta: number };
type Balance = {
  growth?: Contributor[];
  decrease?: Contributor[];
  usedDelta: number;
  attributed: number;
  unattributed: number;
};
type Source = {
  id: string;
  path: string;
  project: string;
  volume: string;
  enabled: boolean;
  status: string;
};
type Move = {
  from: string;
  to: string;
  kind: string;
  at: string;
  size?: number;
  project?: string;
  agent?: string;
  session?: string;
  id: string;
  receipt: string;
};
type Moves = { moves: Move[] | null; warnings?: string[] };
type RecordInfo = { id: string; started: string; trigger: string };
type Point = RecordInfo & {
  day: string;
  finished: string;
  root: string;
  free: number;
  total: number;
  yesterday?: string;
  usedDelta: number;
  error?: string;
  growth?: Contributor[];
  decrease?: Contributor[];
  trend?: Contributor & { days: number };
};
type ChangedFiles = {
  Grew: number;
  Shrank: number;
  Rows: { path: string; kind: string; before: number; after: number }[] | null;
};
type Data = {
  balance?: Balance;
  storage: { bytes: number; oldest: string };
  sources: Source[] | null;
  sourceStatus?: string;
  prefs: Prefs;
  records: RecordInfo[];
  Current: Entry | null;
  Previous: Entry | null;
  free: number;
  root: string;
  running: boolean;
  error?: string;
};
type Detail = {
  path: string;
  project: string;
  app: string;
  before: number;
  now: number;
  uncertain: boolean;
};
const triggerName: Record<string, string> = {
  manual: "手动采样",
  daily: "定时采样",
  catchup: "错过后补采",
};
export const instant = (value: string) =>
  new Date(value).toLocaleString("zh-CN", { hour12: false });
export function diskBytes(n: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let i = 0,
    v = Math.abs(n);
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return (
    (n < 0 ? "−" : "") +
    v.toLocaleString("zh-CN", { maximumFractionDigits: i ? 2 : 0 }) +
    " " +
    units[i]
  );
}
function cleanPath(path: string) {
  return path.replace(/^\/System\/Volumes\/Data(?=\/)/, "");
}
const signed = (bytes: number) => (bytes > 0 ? "+" : "") + diskBytes(bytes);
export function compare(current: Entry, previous: Entry | null) {
  const groups = new Map<string, Map<string, Detail>>();
  const issues = [...(current.issues || []), ...(previous?.issues || [])].map(
    (i) => i.path.replace(/\\/g, "/"),
  );
  for (const [sample, col] of [
    [previous, "before"],
    [current, "now"],
  ] as const) {
    for (const b of sample?.buckets || []) {
      let group = groups.get(b.category);
      if (!group) {
        group = new Map();
        groups.set(b.category, group);
      }
      let row = group.get(b.path);
      if (!row) {
        const p = b.path.replace(/\\/g, "/");
        const uncertain = issues.some(
          (x) =>
            p === x ||
            p.startsWith(x + "/") ||
            x.startsWith(p.endsWith("/") ? p : p + "/"),
        );
        row = {
          path: b.path,
          project: "",
          app: "",
          before: 0,
          now: 0,
          uncertain,
        };
        group.set(b.path, row);
      }
      row[col] += b.bytes;
      row.project = b.project || row.project;
      row.app = b.app || row.app;
    }
  }
  return groups;
}

export function mountDiskGrowth(view: HTMLElement, call: Call, esc: Escape) {
  let data: Data | undefined,
    chosen = "",
    base = "",
    source = "",
    proofKey = "",
    moves: Move[] = [],
    pendingMoves: Promise<void> = Promise.resolve(),
    displayedEnd = "",
    displayedBase = "",
    historyKey = "",
    points: Point[] = [],
    showHistory = false,
    fileSeq = 0,
    filter = "all",
    query = "",
    active = true,
    timer = 0,
    seq = 0;
  const opened = new Set<string>();
  const expanded = new Set<string>();
  view.innerHTML = `<header class="bar"><div><h1>磁盘增长表</h1><p class="sub">按实际占用查看磁盘空间的变化</p></div><button id="dg-sample" class="btn btn-primary" type="button">立即采样</button></header>
 <section class="dg"><div id="dg-status" role="status" aria-live="polite"></div><div id="dg-sources"></div><div id="dg-summary"></div>
 <section class="dg-history"><h2>采样日记</h2><div id="dg-history"></div></section>
 <section><h2>对比两次采样</h2><div class="dg-controls dg-dates"><label>从 <select id="dg-base"></select></label><label>到 <select id="dg-record"></select></label></div><div id="dg-range"></div><div id="dg-leaders"></div><div id="dg-moves" aria-live="polite"></div>
 <div class="dg-controls"><label>变化 <select id="dg-filter"><option value="all">全部</option><option value="up">净增加</option><option value="down">净减少</option></select></label>
 <label>搜索 <input id="dg-search" type="search" placeholder="项目名或目录路径"></label></div>
 <div id="dg-table"></div><section id="dg-files" tabindex="-1" aria-live="polite" hidden></section><div id="dg-coverage"></div></section>
 <details class="dg-settings"><summary>每日采样与保留时间</summary><form id="dg-form"><label><input type="checkbox" id="dg-enabled"> 每日自动采样</label><label>本地时间 <input type="time" required id="dg-at"></label><label>保留天数 <select id="dg-days">${Array.from({ length: 9 }, (_, i) => `<option>${i + 7}</option>`).join("")}</select></label><button class="btn" type="submit">保存</button></form>
<p id="dg-storage" class="sub"></p><div id="dg-external"></div><p class="sub">开启后由系统在登录期间定时采样。当天错过时，序屿下次运行会补采一次。保留期按本地日期计算，运行时自动移除过期采样。</p></details></section>`;
  const el = <T extends HTMLElement>(id: string) =>
    view.querySelector<T>("#dg-" + id)!;
  const status = el("status"),
    sample = el<HTMLButtonElement>("sample"),
    record = el<HTMLSelectElement>("record"),
    from = el<HTMLSelectElement>("base"),
    enabled = el<HTMLInputElement>("enabled"),
    at = el<HTMLInputElement>("at"),
    days = el<HTMLSelectElement>("days");
  function drawHistory() {
    const rows = showHistory ? points : points.slice(0, 3);
    el("history").innerHTML = rows.length
      ? `<div class="dg-scroll"><table><thead><tr><th>实际采样</th><th>当时剩余</th><th>较昨日已用</th><th>当日目录变化</th></tr></thead><tbody>${rows
          .map((p) => {
            const highlights = [p.growth?.[0], p.decrease?.[0]]
              .filter((x): x is Contributor => !!x)
              .map(
                (x) =>
                  esc(x.category) +
                  " " +
                  signed(x.delta) +
                  "<small>" +
                  esc(cleanPath(x.path)) +
                  "</small>",
              )
              .join("");
            const trend = p.trend
              ? `<small>连续 ${p.trend.days} 天增长 · ${signed(p.trend.delta)} · ${esc(cleanPath(p.trend.path))}</small>`
              : "";
            const label = p.error
              ? "采样失败"
              : p.yesterday
                ? signed(p.usedDelta)
                : "无昨日样本";
            return `<tr><th scope="row">${esc(instant(p.error ? p.started : p.finished))}<small>${esc(triggerName[p.trigger])}</small></th><td>${p.error ? "—" : diskBytes(p.free)}</td><td>${esc(label)}</td><td>${highlights ? highlights + trend : p.error ? esc(p.error) : p.yesterday ? "可比目录无变化" : "—"}${p.yesterday ? `<button class="dg-link" data-day="${esc(p.id)}">查看当日变化</button>` : ""}</td></tr>`;
          })
          .join(
            "",
          )}</tbody></table></div>${points.length > 3 ? `<button class="dg-link" id="dg-history-toggle" aria-expanded="${showHistory}">${showHistory ? "收起记录" : "查看全部 " + points.length + " 次采样"}</button>` : ""}`
      : '<p class="sub">完成第一次采样后，这里会留下当时的剩余空间。</p>';
  }
  function clearFiles() {
    fileSeq++;
    el("files").hidden = true;
    el("files").textContent = "";
  }
  function drawStorage() {
    if (!data) return;
    const day = new Date(data.storage.oldest);
    const valid = day.getFullYear() > 1;
    day.setHours(0, 0, 0, 0);
    day.setDate(day.getDate() + Number(days.value));
    el("storage").textContent =
      "采样记录与文件索引共占用 " +
      diskBytes(data.storage.bytes) +
      (valid
        ? " · 按所选保留期，最早记录 " +
          day.toLocaleDateString("zh-CN") +
          " 到期"
        : "");
  }
  days.onchange = drawStorage;
  function drawSources() {
    if (!data) return;
    const sources = data.sources || [];
    el("sources").innerHTML = sources.length
      ? `<label>统计范围 <select id="dg-scope"><option value="">主目录所在卷</option>${sources.map((s) => `<option value="${esc(s.id)}">${esc(s.project)} · ${esc(s.path)} · ${esc(s.status)}</option>`).join("")}</select></label>`
      : "";
    const scope = el<HTMLSelectElement>("scope");
    if (scope) {
      scope.value = source;
      scope.onchange = () => {
        source = scope.value;
        chosen = "";
        base = "";
        historyKey = "";
        proofKey = "";
        moves = [];
        clearFiles();
        el("moves").textContent = "";
        void refresh();
      };
    }
    el("external").innerHTML = sources.length
      ? `<h3>外置项目目录</h3>${sources.map((s) => `<label class="dg-source"><input type="checkbox" data-source="${esc(s.id)}" ${s.enabled ? "checked" : ""} ${!s.enabled && s.status !== "已连接" ? "disabled" : ""}> ${esc(s.project)} · ${esc(s.path)} · ${esc(s.status)}</label>`).join("")}`
      : "";
    drawStorage();
  }
  el("external").onchange = async (e) => {
    const input = e.target as HTMLInputElement;
    if (!input.dataset.source) return;
    input.disabled = true;
    try {
      await call("SetDiskGrowthSource", input.dataset.source, input.checked);
      if (active) await refresh();
    } catch (err) {
      status.textContent = String(err);
      if (active) drawSources();
    }
  };
  function fileKind(f: { kind: string; path: string }) {
    const key = cleanPath(f.path);
    const indexes = moves.flatMap((m, i) =>
      (f.kind === "新出现" && cleanPath(m.to) === key) ||
      (f.kind === "本次未见" && cleanPath(m.from) === key)
        ? [i]
        : [],
    );
    if (indexes.length !== 1) return esc(f.kind);
    return `<button class="dg-link" data-proof="${indexes[0]}">${f.kind === "新出现" ? "移入记录" : "移出记录"}</button>`;
  }
  async function loadMoves() {
    if (!displayedEnd || !displayedBase) {
      proofKey = "";
      moves = [];
      el("moves").textContent = "";
      return;
    }
    const key = [source, displayedEnd, displayedBase].join("|");
    if (key === proofKey) return;
    proofKey = key;
    moves = [];
    el("moves").textContent = "正在核对本地整理记录…";
    try {
      const report = await call<Moves>(
        "DiskGrowthMoves",
        source,
        displayedEnd,
        displayedBase,
      );
      if (!active || proofKey !== key) return;
      moves = report.moves || [];
      const rows = moves
        .map(
          (m, i) =>
            `<details id="dg-proof-${i}"><summary>${esc(m.kind)} · ${esc(m.to.split(/[\\/]/).pop())}${m.size != null ? " · " + diskBytes(m.size) : ""}</summary><p>从 ${esc(m.from)}<br>到 ${esc(m.to)}</p><p>执行方：序屿${m.project ? " · 项目：" + esc(m.project) : ""} · 文件来源：${esc([m.agent, m.session].filter(Boolean).join(" · ") || "未知")}<br>${esc(instant(m.at))} · ${esc(m.id)}</p><small>${esc(m.receipt)}</small><button class="dg-link" data-receipt="${i}">显示原始回执</button></details>`,
        )
        .join("");
      el("moves").innerHTML =
        (rows
          ? `<details id="dg-proof-list"><summary>区间内的搬迁与撤销 · ${moves.length} 条</summary>${rows}</details>`
          : "") +
        (report.warnings || [])
          .map((x) => `<p class="sub">${esc(x)}</p>`)
          .join("");
    } catch (e) {
      if (active && proofKey === key) {
        el("moves").textContent = "整理记录读取失败：" + String(e);
        proofKey = "";
      }
    }
  }
  el("files").onclick = (e) => {
    const i = (e.target as HTMLElement).closest<HTMLButtonElement>(
      "button[data-proof]",
    )?.dataset.proof;
    if (i === undefined) return;
    const list = el<HTMLDetailsElement>("proof-list"),
      item = el<HTMLDetailsElement>("proof-" + i);
    if (list && item) {
      list.open = true;
      item.open = true;
      item.scrollIntoView({ block: "center" });
      item.querySelector("summary")?.focus();
    }
  };
  el("moves").onclick = async (e) => {
    const i = (e.target as HTMLElement).closest<HTMLButtonElement>(
      "button[data-receipt]",
    )?.dataset.receipt;
    if (i !== undefined)
      try {
        await call(
          "RevealDiskGrowthReceipt",
          source,
          displayedEnd,
          displayedBase,
          moves[Number(i)].receipt,
        );
      } catch (err) {
        status.textContent = String(err);
      }
  };
  async function openFiles(category: string, path: string) {
    const panel = el("files"),
      request = ++fileSeq;
    panel.hidden = false;
    panel.textContent = "正在读取两次采样的本地文件明细…";
    panel.focus();
    try {
      const list = await call<ChangedFiles>(
        "DiskGrowthSourceFiles",
        source,
        displayedEnd,
        displayedBase,
        category,
        path,
      );
      await pendingMoves;
      if (!active || request !== fileSeq) return;
      panel.innerHTML =
        `<h3>文件变化</h3><p>${esc(cleanPath(path))} · ${esc(category)}</p><p class="sub">增长 ${list.Grew} 项 · 减少 ${list.Shrank} 项，每个方向列出变化最大的 100 项。点移入或移出记录可查看同一份搬迁回执。</p>` +
        (list.Rows?.length
          ? `<div class="dg-scroll"><table><thead><tr><th>文件</th><th>变化</th><th>起点</th><th>终点</th><th>净变化</th></tr></thead><tbody>${list.Rows.map((f) => `<tr><td>${esc(cleanPath(f.path))}</td><td>${fileKind(f)}</td><td>${diskBytes(f.before)}</td><td>${diskBytes(f.after)}</td><td>${signed(f.after - f.before)}</td></tr>`).join("")}</tbody></table></div>`
          : "<p>两次采样之间没有文件占用变化。</p>");
    } catch (e) {
      if (active && request === fileSeq) panel.textContent = String(e);
    }
  }
  function draw() {
    if (!data) return;
    const cur = data.Current,
      prev = data.Previous,
      holder = el("table");
    el("summary").innerHTML =
      `<p class="dg-space">${data.sourceStatus && data.sourceStatus !== "已连接" ? esc(data.sourceStatus) : "所在卷现在剩余 <strong>" + diskBytes(data.free) + "</strong>"} <small>${esc(data.root)}</small></p>`;
    el("range").innerHTML =
      cur && !cur.error
        ? (prev
            ? `<p>剩余空间 <strong>${diskBytes(prev.free)} → ${diskBytes(cur.free)}</strong> · 整盘已用 ${signed(cur.total - cur.free - (prev.total - prev.free))}</p>`
            : `<p>基线剩余空间 <strong>${diskBytes(cur.free)}</strong></p>`) +
          `<p class="sub">${esc(instant(cur.finished))} 完成 · ${esc(triggerName[cur.trigger])} · 共统计 ${cur.files.toLocaleString()} 个文件</p>`
        : "";
    el("leaders").innerHTML = "";
    const issues = (e: Entry) =>
      `<p>${esc(instant(e.finished))} · ${e.issueCount} 个读取问题</p><ul>${(
        e.issues || []
      )
        .slice(0, 200)
        .map((i) => `<li>${esc(i.reason)} · ${esc(cleanPath(i.path))}</li>`)
        .join(
          "",
        )}</ul>${(e.issues || []).length > 200 ? "只列前 200 项。" : ""}`;
    el("coverage").innerHTML =
      `<p class="sub">统计范围：${esc(data.root)} 内可读取的普通文件。按分配空间统计，共享硬链接只计一次。未归因是整盘变化减去可比目录合计，可能含系统数据或未扫描区域。两次采样之间产生又移除的临时文件不会出现在两端对比中。路径无法读取时，相应变化标为“范围不完整”。</p>` +
      [cur, prev]
        .filter((e): e is Entry => !!e && e.issueCount > 0)
        .map(
          (e) =>
            `<details><summary>查看读取限制（${e.issueCount}）</summary>${issues(e)}</details>`,
        )
        .join("");
    if (!cur || cur.error) {
      holder.innerHTML = cur
        ? `<p role="alert">${esc(cur.error)} · ${esc(instant(cur.started))} · ${esc(triggerName[cur.trigger])}</p>`
        : "<p>还没有采样记录。点击「立即采样」建立基线，第二次采样后就能看到哪些目录变大或变小。</p>";
      return;
    }
    let html = "";
    const delta = (r: Detail) => r.now - r.before;
    const compared = compare(cur, prev);
    const detailButton = (category: string, r: Detail) =>
      prev?.fileIndex && cur.fileIndex && !r.uncertain
        ? `<button class="dg-link" data-files="${esc(r.path)}" data-group="${esc(category)}">查看文件</button>`
        : "";
    if (prev) {
      const candidates = Array.from(compared, ([name, rs]) =>
        Array.from(rs.values(), (r) => ({ name, r })),
      )
        .flat()
        .filter(({ r }) => !r.uncertain && delta(r) !== 0)
        .sort((a, b) => delta(b.r) - delta(a.r));
      const ranking = (title: string, rows: typeof candidates) =>
        `<div><h3>${title}</h3>${rows.length ? `<ol>${rows.map(({ name, r }) => `<li><strong>${signed(delta(r))}</strong> ${esc(name)}<small>${esc(cleanPath(r.path))}</small>${detailButton(name, r)}</li>`).join("")}</ol>` : "<p>可比目录无此类变化</p>"}</div>`;
      const b = data.balance;
      el("leaders").innerHTML =
        (b
          ? `<p>可比目录合计 <strong>${signed(b.attributed)}</strong> · 未归因 <strong>${signed(b.unattributed)}</strong></p>`
          : "") +
        '<div class="dg-rankings">' +
        ranking(
          "增长最多",
          candidates.filter((x) => delta(x.r) > 0).slice(0, 3),
        ) +
        ranking(
          "减少最多",
          candidates
            .filter((x) => delta(x.r) < 0)
            .reverse()
            .slice(0, 3),
        ) +
        "</div>" +
        (!prev.fileIndex || !cur.fileIndex
          ? '<p class="sub">所选记录中有旧版采样，只能查看目录占用。两次新版采样之间可查看具体文件。</p>'
          : "");
    }
    const groups = Array.from(compared, ([name, items]) => {
      const rows = Array.from(items.values()).filter(
        (r) =>
          [r.path, r.project, r.app].join(" ").toLowerCase().includes(query) &&
          (filter === "all" ||
            (!!prev &&
              !r.uncertain &&
              (filter === "up" ? delta(r) > 0 : delta(r) < 0))),
      );
      return {
        name,
        rows,
        now: rows.reduce((a, b) => a + b.now, 0),
        before: rows.reduce((a, b) => a + b.before, 0),
        partial: rows.some((r) => r.uncertain),
      };
    })
      .filter((g) => g.rows.length > 0)
      .sort(
        (a, b) =>
          Number(a.partial) - Number(b.partial) ||
          (prev ? b.now - b.before - (a.now - a.before) : b.now - a.now) ||
          a.name.localeCompare(b.name),
      );
    const change = (n: number, partial: boolean) =>
      !prev ? "—" : partial ? "范围不完整" : (n > 0 ? "+" : "") + diskBytes(n);
    for (const g of groups) {
      const diff = g.now - g.before;
      const open = opened.has(g.name) || !!query || filter !== "all";
      html += `<tr><th scope="row"><button type="button" data-category="${esc(g.name)}" aria-expanded="${open}">${open ? "▾" : "▸"} ${esc(g.name)}</button></th><td>${prev ? diskBytes(g.before) : "—"}</td><td>${diskBytes(g.now)}</td><td>${change(diff, g.partial)}</td></tr>`;
      if (open) {
        g.rows.sort(
          (a, b) =>
            Number(a.uncertain) - Number(b.uncertain) ||
            (prev
              ? filter === "down"
                ? delta(a) - delta(b)
                : Math.abs(delta(b)) - Math.abs(delta(a))
              : b.now - a.now),
        );
        const max = expanded.has(g.name) ? g.rows.length : 25;
        for (const r of g.rows.slice(0, max))
          html += `<tr class="dg-dir"><td>${esc(cleanPath(r.path))}<small>${esc([r.project, r.app].filter(Boolean).join(" · ") || "归属未知")}</small>${detailButton(g.name, r)}</td><td>${prev ? diskBytes(r.before) : "—"}</td><td>${diskBytes(r.now)}</td><td>${change(delta(r), r.uncertain)}</td></tr>`;
        if (g.rows.length > max)
          html += `<tr><td colspan="4"><button type="button" data-more="${esc(g.name)}">查看全部 ${g.rows.length} 个目录</button></td></tr>`;
      }
    }
    holder.innerHTML = html
      ? `<div class="dg-scroll"><table><thead><tr><th>类别 / 目录</th><th>起点占用</th><th>终点占用</th><th>净变化</th></tr></thead><tbody>${html}</tbody></table></div>`
      : "<p>没有符合条件的变化。</p>";
  }
  async function refresh(initial = false) {
    const n = ++seq;
    clearTimeout(timer);
    try {
      let next = await call<Data>("DiskGrowthSource", source, chosen, base);
      if (!active || n !== seq) return;
      const stamp = source + JSON.stringify(next.records.map((r) => r.id));
      if (stamp !== historyKey) {
        const history = await call<Point[]>("DiskGrowthSourceTimeline", source);
        if (!active || n !== seq) return;
        const ids = new Set(next.records.map((r) => r.id));
        points = history.filter((p) => ids.has(p.id));
        historyKey = stamp;
        drawHistory();
      }
      const successful = points.filter((p) => !p.error);
      const end = successful.find((p) => p.id === chosen) || successful[0];
      const earlier = end
        ? successful
            .slice(successful.indexOf(end) + 1)
            .filter((p) => p.root === end.root)
        : [];
      const start =
        earlier.find((p) => p.id === base) ||
        earlier.find((p) => p.id === end?.yesterday) ||
        earlier[0];
      if (
        end &&
        (new Date(next.Current?.started || 0).getTime() !==
          new Date(end.started).getTime() ||
          (start &&
            new Date(next.Previous?.started || 0).getTime() !==
              new Date(start.started).getTime()))
      ) {
        next = await call<Data>(
          "DiskGrowthSource",
          source,
          end.id,
          start?.id || "",
        );
        if (!active || n !== seq) return;
      }
      data = next;
      if (initial) {
        enabled.checked = data.prefs.enabled;
        at.value = data.prefs.at;
        days.value = String(data.prefs.days);
      }
      const options = (rows: Point[]) =>
        rows
          .map(
            (r) =>
              `<option value="${esc(r.id)}">${esc(instant(r.finished))} · ${esc(triggerName[r.trigger])}</option>`,
          )
          .join("");
      if (record.value !== (end?.id || "") || from.value !== (start?.id || ""))
        clearFiles();
      record.innerHTML = options(successful);
      from.innerHTML = earlier.length
        ? options(earlier)
        : "<option>尚无更早采样</option>";
      record.disabled = !successful.length;
      from.disabled = !earlier.length;
      if (end) record.value = end.id;
      if (start) from.value = start.id;
      displayedEnd = end?.id || "";
      displayedBase = start?.id || "";
      if (data.running || !status.dataset.saved)
        status.textContent =
          data.error ||
          (data.running
            ? "正在统计磁盘占用，可离开此页面。"
            : data.prefs.enabled
              ? `每日 ${data.prefs.at} · 保留 ${data.prefs.days} 天`
              : "每日采样尚未开启");
      sample.disabled = data.running;
      draw();
      drawSources();
      pendingMoves = loadMoves();
    } catch (e) {
      if (active && n === seq) {
        status.textContent = String(e);
        if ((chosen || base) && /过期|不存在/.test(String(e))) {
          chosen = "";
          base = "";
          clearFiles();
          void refresh();
          return;
        }
      }
    }
    if (active && n === seq)
      timer = window.setTimeout(
        () => void refresh(),
        data?.running ? 3000 : 60000,
      );
  }
  record.onchange = () => {
    chosen = record.value;
    const end = points.findIndex((p) => p.id === chosen);
    const prior = points.findIndex((p) => p.id === base);
    if (prior <= end || points[prior].root !== points[end].root)
      base = points[end].yesterday || "";
    clearFiles();
    void refresh();
  };
  from.onchange = () => {
    chosen = record.value;
    base = from.value;
    clearFiles();
    void refresh();
  };
  el("history").onclick = (e) => {
    const btn = (e.target as HTMLElement).closest("button");
    if (btn?.id === "dg-history-toggle") {
      showHistory = !showHistory;
      drawHistory();
      return;
    }
    if (!btn?.dataset.day) return;
    chosen = btn.dataset.day;
    base = points.find((p) => p.id === chosen)?.yesterday || "";
    clearFiles();
    void refresh();
    from.focus();
  };
  function fileClick(btn: HTMLButtonElement | null) {
    if (!btn?.dataset.files || !btn.dataset.group) return false;
    void openFiles(btn.dataset.group, btn.dataset.files);
    return true;
  }
  el("leaders").onclick = (e) =>
    fileClick((e.target as HTMLElement).closest("button"));
  el<HTMLSelectElement>("filter").onchange = (e) => {
    filter = (e.target as HTMLSelectElement).value;
    draw();
  };
  el<HTMLInputElement>("search").oninput = (e) => {
    query = (e.target as HTMLInputElement).value.trim().toLowerCase();
    draw();
  };
  el("table").onclick = (e) => {
    const btn = (e.target as HTMLElement).closest("button");
    if (!btn || fileClick(btn)) return;
    const key = btn.dataset.category;
    if (key) {
      opened.has(key) ? opened.delete(key) : opened.add(key);
    } else if (btn.dataset.more) {
      expanded.add(btn.dataset.more);
    }
    draw();
  };
  sample.onclick = async () => {
    sample.disabled = true;
    delete status.dataset.saved;
    try {
      await call("SampleDiskGrowth");
      chosen = "";
      base = "";
      clearFiles();
      if (active) await refresh();
    } catch (e) {
      if (active) {
        status.textContent = String(e);
        sample.disabled = false;
      }
    }
  };
  el<HTMLFormElement>("form").onsubmit = async (e) => {
    e.preventDefault();
    try {
      await call("SetDiskGrowth", {
        enabled: enabled.checked,
        at: at.value,
        days: Number(days.value),
      });
      if (active) {
        status.textContent = enabled.checked
          ? `已保存 · 每日 ${at.value} · 保留 ${days.value} 天`
          : `已关闭自动采样 · 保留 ${days.value} 天`;
        status.dataset.saved = "1";
        await refresh();
      }
    } catch (err) {
      if (active) status.textContent = String(err);
    }
  };
  void refresh(true);
  return () => {
    active = false;
    clearTimeout(timer);
  };
}
