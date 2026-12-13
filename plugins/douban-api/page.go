package main

import (
	"net/http"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

func (a *application) handlePage(_ *sdk.Request) *sdk.Response {
	return sdk.Bytes(http.StatusOK, "text/html; charset=utf-8", []byte(doubanPage))
}

const doubanPage = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>豆瓣API</title>
<style>
  :root {
    color-scheme: light dark;
    --bg: #f4f5f7;
    --panel: #ffffff;
    --text: #18181b;
    --muted: #6b7280;
    --border: #e4e4e7;
    --soft: #f8f8f9;
    --green: #15803d;
    --green-bg: #dcfce7;
    --amber: #b45309;
    --amber-bg: #fef3c7;
    --red: #b91c1c;
    --red-bg: #fee2e2;
    --blue: #1d4ed8;
  }
  @media (prefers-color-scheme: dark) {
    :root {
      --bg: #111214;
      --panel: #1b1c1f;
      --text: #f4f4f5;
      --muted: #a1a1aa;
      --border: #303136;
      --soft: #222327;
      --green: #86efac;
      --green-bg: #17351f;
      --amber: #fcd34d;
      --amber-bg: #3b2b10;
      --red: #fca5a5;
      --red-bg: #3d1818;
      --blue: #93c5fd;
    }
  }
  * { box-sizing: border-box; }
  body { margin: 0; background: var(--bg); color: var(--text); font: 14px/1.5 system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
  .page { max-width: 1120px; margin: 0 auto; padding: 24px; }
  header { display: flex; align-items: center; justify-content: space-between; gap: 16px; margin-bottom: 18px; }
  h1 { margin: 0; font-size: 22px; letter-spacing: 0; }
  .subtitle { margin-top: 3px; color: var(--muted); font-size: 13px; }
  .status { display: inline-flex; align-items: center; gap: 8px; padding: 6px 10px; border-radius: 999px; font-weight: 600; white-space: nowrap; }
  .status::before { content: ""; width: 8px; height: 8px; border-radius: 50%; background: currentColor; }
  .ok { color: var(--green); background: var(--green-bg); }
  .warn { color: var(--amber); background: var(--amber-bg); }
  .bad { color: var(--red); background: var(--red-bg); }
  .grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 12px; margin-bottom: 12px; }
  .metric, .panel { background: var(--panel); border: 1px solid var(--border); border-radius: 8px; }
  .metric { padding: 16px; min-width: 0; }
  .api-panel { margin-bottom: 12px; }
  .api-row { display: flex; align-items: center; gap: 8px; }
  .api-input { flex: 1; min-width: 0; border: 1px solid var(--border); border-radius: 6px; padding: 9px 11px; background: var(--soft); color: var(--text); }
  .metric-label { color: var(--muted); font-size: 12px; }
  .metric-value { margin-top: 5px; font-size: 24px; font-weight: 700; overflow-wrap: anywhere; }
  .metric-note { margin-top: 4px; color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
  .split { display: grid; grid-template-columns: minmax(0, 1.25fr) minmax(300px, .75fr); gap: 12px; }
  .panel { min-width: 0; }
  .panel-head { display: flex; justify-content: space-between; align-items: center; gap: 12px; padding: 14px 16px; border-bottom: 1px solid var(--border); }
  .panel-title { font-size: 14px; font-weight: 650; }
  .panel-body { padding: 14px 16px; }
  .rows { display: grid; gap: 11px; }
  .row { display: flex; align-items: baseline; justify-content: space-between; gap: 18px; }
  .row-label { color: var(--muted); }
  .row-value { text-align: right; overflow-wrap: anywhere; }
  .cooldown { padding: 12px; border-radius: 6px; background: var(--soft); }
  .cooldown strong { display: block; margin-bottom: 3px; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 14px; }
  button { appearance: none; border: 1px solid var(--border); background: var(--panel); color: var(--text); border-radius: 6px; padding: 8px 12px; font: inherit; font-weight: 600; cursor: pointer; }
  button:hover { background: var(--soft); }
  button.primary { border-color: #2563eb; background: #2563eb; color: #fff; }
  button.danger { color: var(--red); }
  button:disabled { opacity: .55; cursor: wait; }
  .table-wrap { overflow: auto; }
  table { width: 100%; border-collapse: collapse; min-width: 960px; }
  th, td { padding: 10px 12px; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
  th { color: var(--muted); font-size: 12px; font-weight: 600; background: var(--soft); }
  tbody tr:last-child td { border-bottom: 0; }
  td.action { font-weight: 600; }
  td.detail { white-space: normal; min-width: 210px; max-width: 340px; }
  td.source { white-space: normal; min-width: 150px; max-width: 240px; color: var(--muted); }
  .code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; }
  .error { color: var(--red); }
  .warning-text { color: var(--amber); }
  .empty { padding: 28px 16px; color: var(--muted); text-align: center; }
  .message { min-height: 20px; margin-top: 10px; color: var(--muted); }
  .message.err { color: var(--red); }
  @media (max-width: 860px) {
    .page { padding: 16px; }
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .split { grid-template-columns: 1fr; }
    .api-row { align-items: stretch; flex-direction: column; }
  }
  @media (max-width: 520px) {
    header { align-items: flex-start; }
    h1 { font-size: 19px; }
    .grid { grid-template-columns: 1fr; }
    .metric-value { font-size: 21px; }
    .row { align-items: flex-start; flex-direction: column; gap: 2px; }
    .row-value { text-align: left; }
  }
</style>
</head>
<body>
<main class="page">
  <header>
    <div>
      <h1>豆瓣API</h1>
      <div class="subtitle">NovaEmby 内置豆瓣兼容服务与元数据来源</div>
    </div>
    <div id="statusBadge" class="status warn">读取中</div>
  </header>

  <section class="panel api-panel">
    <div class="panel-body">
      <div class="panel-title" style="margin-bottom:6px">设置 → 刮削 → 豆瓣 API 填写地址</div>
      <div class="api-row">
        <input class="api-input code" id="apiBase" readonly aria-label="API Base URL">
        <button class="primary" id="copyApiBase" type="button">复制填写地址</button>
      </div>
      <div class="metric-note" style="margin-top:8px">将上面的完整地址填入 Nova 的“设置 → 刮削 → 豆瓣 API”。默认使用当前 Nova 主入口；通过域名、FRP 或 CDN 访问时，会按当前页面地址生成。</div>
    </div>
  </section>

  <section class="grid">
    <div class="metric">
      <div class="metric-label">上游</div>
      <div class="metric-value" id="upstream">-</div>
      <div class="metric-note" id="metadataEnabled">-</div>
    </div>
    <div class="metric">
      <div class="metric-label">缓存条目</div>
      <div class="metric-value" id="cacheEntries">-</div>
      <div class="metric-note" id="cacheRate">-</div>
    </div>
    <div class="metric">
      <div class="metric-label">接口请求</div>
      <div class="metric-value" id="httpRequests">-</div>
      <div class="metric-note" id="recentCount">-</div>
    </div>
    <div class="metric">
      <div class="metric-label">元数据补全</div>
      <div class="metric-value" id="metadataFound">-</div>
      <div class="metric-note" id="metadataCalls">-</div>
    </div>
  </section>

  <section class="split">
    <div class="panel">
      <div class="panel-head">
        <div class="panel-title">运行状态</div>
        <div class="code" id="version">-</div>
      </div>
      <div class="panel-body">
        <div class="cooldown">
          <strong id="cooldownTitle">正在读取状态</strong>
          <div class="subtitle" id="cooldownDetail">-</div>
        </div>
        <div class="rows" style="margin-top:14px">
          <div class="row"><span class="row-label">API 入口</span><span class="row-value" id="apiListen">-</span></div>
          <div class="row"><span class="row-label">豆瓣请求</span><span class="row-value" id="upstreamStats">-</span></div>
          <div class="row"><span class="row-label">缓存命中 / 未命中 / 旧缓存</span><span class="row-value" id="cacheStats">-</span></div>
          <div class="row"><span class="row-label">元数据结果</span><span class="row-value" id="metadataResults">-</span></div>
          <div class="row"><span class="row-label">冷却次数</span><span class="row-value" id="blockCount">-</span></div>
        </div>
        <div class="actions">
          <button class="primary" id="unban">解除冷却</button>
          <button class="danger" id="clearCache">清空缓存</button>
          <button id="refresh">立即刷新</button>
        </div>
        <div class="message" id="message"></div>
      </div>
    </div>

    <div class="panel">
      <div class="panel-head"><div class="panel-title">缓存策略</div></div>
      <div class="panel-body rows">
        <div class="row"><span class="row-label">搜索</span><span class="row-value">7 天</span></div>
        <div class="row"><span class="row-label">详情</span><span class="row-value">30 天</span></div>
        <div class="row"><span class="row-label">榜单</span><span class="row-value">12 小时</span></div>
        <div class="row"><span class="row-label">旧缓存保留</span><span class="row-value">180 天</span></div>
        <div class="row"><span class="row-label">403 冷却</span><span class="row-value">10 分钟</span></div>
        <div class="row"><span class="row-label">429 冷却</span><span class="row-value">30 分钟</span></div>
        <div class="row"><span class="row-label">验证页冷却</span><span class="row-value">6 小时</span></div>
      </div>
    </div>
  </section>

  <section class="panel" style="margin-top:12px">
    <div class="panel-head">
      <div class="panel-title">最近请求</div>
      <div class="subtitle">最多显示 30 条</div>
    </div>
    <div class="table-wrap" id="recentWrap">
      <div class="empty">读取中</div>
    </div>
  </section>
</main>
<script>
  const $ = (id) => document.getElementById(id)
  const msg = $("message")
  let apiBase = ""
  let loading = false

  function fallbackAPIBase() {
    try {
      const url = new URL(window.location.href)
      url.pathname = ""
      url.search = ""
      url.hash = ""
      return url.origin
    } catch {
      return window.location.origin
    }
  }

  function updateAPIBase(data) {
    apiBase = String((data && data.apiBaseURL) || "").trim() || fallbackAPIBase()
    $("apiBase").value = apiBase
  }

  function csrf() {
    const match = document.cookie.match(/(?:^|; )nova_csrf=([^;]*)/)
    return match ? decodeURIComponent(match[1]) : ""
  }

  function number(value) {
    return new Intl.NumberFormat("zh-CN").format(Number(value || 0))
  }

  function time(value) {
    if (!value) return "-"
    const date = new Date(value)
    return Number.isNaN(date.getTime()) ? String(value) : date.toLocaleString("zh-CN", { hour12: false })
  }

  function setMessage(text, error = false) {
    msg.textContent = text || ""
    msg.className = "message" + (error ? " err" : "")
  }

  function requestStatus(item) {
    if (item.action === "元数据补全" || item.method === "META") {
      const labels = { found: "成功", unmatched: "未匹配", unrecognized: "未识别", failed: "失败" }
      if (item.outcome && labels[item.outcome]) return labels[item.outcome]
    }
    return String(item.status || "-")
  }

  function requestStatusClass(item) {
    if (item.outcome === "failed" || Number(item.status) >= 500) return "error"
    if (item.outcome === "unmatched" || item.outcome === "unrecognized") return "warning-text"
    return Number(item.status) >= 400 ? "error" : ""
  }

  function requestErrorClass(item) {
    return item.outcome === "unmatched" || item.outcome === "unrecognized" ? "warning-text" : "error"
  }

  function renderRecent(items) {
    if (!Array.isArray(items) || items.length === 0) {
      $("recentWrap").innerHTML = '<div class="empty">暂无请求</div>'
      return
    }
    const rows = items.slice().reverse().map((item) => {
      const cache = cacheLabel(item.cache)
      const statusClass = requestStatusClass(item)
      const error = item.error ? '<div class="' + requestErrorClass(item) + ' detail">' + escapeHTML(item.error) + '</div>' : ""
      return '<tr>' +
        '<td class="code">' + escapeHTML(time(item.at)) + '</td>' +
        '<td class="action">' + escapeHTML(requestAction(item)) + '</td>' +
        '<td class="detail code">' + escapeHTML(item.detail || item.path || "-") + '</td>' +
        '<td class="source">' + escapeHTML(sourceLabel(item)) + '</td>' +
        '<td class="' + statusClass + '">' + escapeHTML(requestStatus(item)) + error + '</td>' +
        '<td>' + escapeHTML(cache) + '</td>' +
        '<td>' + number(item.durationMs) + ' ms</td>' +
      '</tr>'
    }).join("")
    $("recentWrap").innerHTML = '<table><thead><tr><th>时间</th><th>操作</th><th>详情</th><th>来源</th><th>状态</th><th>缓存</th><th>耗时</th></tr></thead><tbody>' + rows + '</tbody></table>'
  }

  function requestAction(item) {
    if (item.action) return item.action
    const path = String(item.path || "")
    if (path === "/api/douban-api/status") return "读取管理页状态"
    if (path === "/api/douban-api/page") return "打开管理页"
    if (path.includes("/search/subjects")) return "搜索豆瓣"
    if (path === "/j/subject_suggest") return "搜索建议"
    if (/\/movie\/imdb\/[^/]+$/.test(path)) return "按 IMDb 查找电影"
    if (/\/movie\/\d+$/.test(path)) return "获取电影详情"
    if (/\/tv\/\d+$/.test(path)) return "获取剧集详情"
    if (/^\/subject\/\d+/.test(path)) return "打开豆瓣详情页"
    if (path === "/image-proxy") return "代理海报图片"
    if (path === "/api/douban-api/health") return "健康检查"
    return "调用插件接口"
  }

  function sourceLabel(item) {
    const path = String(item.path || "")
    const action = String(item.action || "")
    if (path.startsWith("/api/douban-api/") || ["打开管理页", "读取管理页状态", "解除豆瓣冷却", "清空插件缓存"].includes(action)) return "管理页"
    if (action === "元数据补全" || path.startsWith("/rexxar/") || path.startsWith("/j/") || path.startsWith("/subject") || path === "/image-proxy") return "Nova 刮削"
    return "插件调用"
  }

  function cacheLabel(value) {
    const labels = { hit: "命中", miss: "未命中", stale: "旧缓存" }
    return labels[String(value || "")] || "-"
  }

  function escapeHTML(value) {
    return String(value).replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]))
  }

  async function load() {
    if (loading) return
    loading = true
    $("refresh").disabled = true
    try {
      const response = await fetch("/api/douban-api/status", { cache: "no-store" })
      if (!response.ok) throw new Error("HTTP " + response.status)
      const data = await response.json()
      const counters = data.counters || {}
      const cooldown = data.cooldown || {}
      updateAPIBase(data)
      const badge = $("statusBadge")
      badge.className = "status " + (cooldown.active ? "bad" : "ok")
      badge.textContent = cooldown.active ? "上游冷却" : "运行正常"

      $("upstream").textContent = (data.upstreamBase || "-") + (data.useNovaProxy ? "（跟随 Nova 代理）" : "（直连）")
      $("metadataEnabled").textContent = data.metadataEnabled ? "元数据补全已启用" : "元数据补全已关闭"
      $("cacheEntries").textContent = number(data.cacheEntries)
      const hit = Number(counters.cacheHits || 0)
      const miss = Number(counters.cacheMisses || 0)
      const stale = Number(counters.staleHits || 0)
      const totalCache = hit + miss + stale
      $("cacheRate").textContent = totalCache ? "命中率 " + ((hit + stale) * 100 / totalCache).toFixed(1) + "%" : "尚无缓存请求"
      $("httpRequests").textContent = number(counters.httpRequests)
      $("recentCount").textContent = "上游请求 " + number(counters.upstreamRequests)
      $("metadataFound").textContent = number(counters.metadataFound)
      $("metadataCalls").textContent = "调用 " + number(counters.metadataCalls)
      $("version").textContent = "v" + (data.pluginVersion || "-")
      $("apiListen").textContent = "Nova 主入口"
      $("upstreamStats").textContent = number(counters.upstreamOk) + " 成功 / " + number(counters.upstreamFailed) + " 失败 / " + number(counters.upstreamRequests) + " 请求"
      $("cacheStats").textContent = number(hit) + " / " + number(miss) + " / " + number(stale)
      $("metadataResults").textContent = "成功 " + number(counters.metadataFound) + " / 未匹配 " + number(counters.metadataUnmatched) + " / 未识别 " + number(counters.metadataUnrecognized) + " / 失败 " + number(counters.metadataFailed)
      $("blockCount").textContent = number(cooldown.blockCount)

      if (cooldown.active) {
        $("cooldownTitle").textContent = "冷却中：" + (cooldown.reason || "未知原因")
        $("cooldownDetail").textContent = "结束时间 " + time(cooldown.blockedUntil) + "，剩余 " + number(cooldown.remainingSeconds) + " 秒"
      } else {
        $("cooldownTitle").textContent = "豆瓣上游可用"
        $("cooldownDetail").textContent = "没有生效中的冷却"
      }
      renderRecent(data.recentRequests)
    } catch (error) {
      $("statusBadge").className = "status bad"
      $("statusBadge").textContent = "读取失败"
      setMessage("读取状态失败：" + error.message, true)
    } finally {
      loading = false
      $("refresh").disabled = false
    }
  }

  async function action(path, successText) {
    const buttons = document.querySelectorAll("button")
    buttons.forEach((button) => { button.disabled = true })
    setMessage("正在执行…")
    try {
      const response = await fetch(path, {
        method: "POST",
        headers: { "X-Nova-CSRF": csrf() }
      })
      const data = await response.json().catch(() => ({}))
      if (!response.ok) throw new Error(data.error || ("HTTP " + response.status))
      setMessage(successText)
      await load()
    } catch (error) {
      setMessage("操作失败：" + error.message, true)
    } finally {
      buttons.forEach((button) => { button.disabled = false })
    }
  }

  $("unban").onclick = () => action("/api/douban-api/unban", "已解除冷却")
  updateAPIBase({})
  $("copyApiBase").onclick = async () => {
    const button = $("copyApiBase")
    try {
      await navigator.clipboard.writeText(apiBase)
    } catch {
      $("apiBase").focus()
      $("apiBase").select()
      document.execCommand("copy")
    }
    button.textContent = "已复制"
    setTimeout(() => { button.textContent = "复制填写地址" }, 1500)
  }
  $("clearCache").onclick = () => {
    if (confirm("确定清空豆瓣API 的全部持久化缓存？")) action("/api/douban-api/cache/clear", "缓存已清空")
  }
  $("refresh").onclick = load
  load()
  setInterval(load, 5000)
</script>
</body>
</html>
`
