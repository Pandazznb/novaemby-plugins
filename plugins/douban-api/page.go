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
<meta name="theme-color" content="#0b0f14">
<title>豆瓣API</title>
<style>
  :root {
    color-scheme: dark;
    --bg: #0b0f14;
    --panel: #141a21;
    --text: #e6edf3;
    --muted: #a3b0bd;
    --border: #2a3541;
    --control-border: #64748b;
    --soft: #1b232d;
    --soft-hover: #25303c;
    --accent: #1d4ed8;
    --on-accent: #f8fafc;
    --focus: #93c5fd;
    --green: #86efac;
    --green-bg: #12301f;
    --amber: #fcd34d;
    --amber-bg: #33260e;
    --red: #fca5a5;
    --red-bg: #3b1d22;
  }
  * { box-sizing: border-box; }
  html { background: var(--bg); }
  body { margin: 0; background: var(--bg); color: var(--text); font: 14px/1.5 system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; accent-color: var(--accent); }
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
  .metric, .panel { background: var(--panel); border: 1px solid var(--border); border-radius: 8px; box-shadow: inset 0 1px 0 rgb(255 255 255 / .025); }
  .metric { padding: 16px; min-width: 0; }
  .api-panel { margin-bottom: 12px; }
  .api-row { display: flex; align-items: center; gap: 8px; }
  .api-input { flex: 1; min-width: 0; border: 1px solid var(--control-border); border-radius: 6px; padding: 9px 11px; background: var(--soft); color: var(--text); }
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
  .provider-chips { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
  .provider-chip { display: inline-flex; align-items: center; padding: 3px 8px; border: 1px solid var(--border); border-radius: 999px; background: var(--soft); font-size: 12px; line-height: 1.4; overflow-wrap: anywhere; }
  .provider-chip.bad { border-color: #7f1d1d; color: var(--red); }
  .cooldown { padding: 12px; border-radius: 6px; background: var(--soft); }
  .cooldown strong { display: block; margin-bottom: 3px; }
  .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 14px; }
  button { appearance: none; min-height: 40px; border: 1px solid var(--control-border); background: var(--panel); color: var(--text); border-radius: 6px; padding: 8px 12px; font: inherit; font-weight: 600; cursor: pointer; }
  button:hover { background: var(--soft-hover); }
  button.primary { border-color: var(--accent); background: var(--accent); color: var(--on-accent); }
  button.primary:hover { background: color-mix(in oklch, var(--accent), var(--text) 10%); }
  button.danger { color: var(--red); }
  button:disabled { opacity: .55; cursor: wait; }
  button:focus-visible, .api-input:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .panel-head > div { min-width: 0; }
  .panel-head button { flex: 0 0 auto; }
  .proxy-test-panel { margin-top: 12px; }
  .proxy-results { display: grid; }
  .proxy-result { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 6px 16px; padding: 12px 16px; border-top: 1px solid var(--border); }
  .proxy-result:first-child { border-top: 0; }
  .proxy-result-main { display: flex; align-items: flex-start; gap: 10px; min-width: 0; }
  .proxy-order { display: inline-flex; align-items: center; justify-content: center; width: 26px; height: 26px; flex: 0 0 26px; border-radius: 50%; background: var(--soft); color: var(--muted); font: 600 12px/1 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
  .proxy-copy { min-width: 0; }
  .proxy-name { font-weight: 650; overflow-wrap: anywhere; }
  .proxy-detail { margin-top: 2px; color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
  .proxy-state { display: flex; align-items: center; justify-content: flex-end; flex-wrap: wrap; gap: 8px; }
  .proxy-badge { display: inline-flex; align-items: center; padding: 3px 8px; border-radius: 999px; font-size: 12px; font-weight: 650; white-space: nowrap; }
  .proxy-badge.fast { color: var(--on-accent); background: var(--accent); }
  .proxy-badge.success { color: var(--green); background: var(--green-bg); }
  .proxy-badge.failure { color: var(--red); background: var(--red-bg); }
  .proxy-duration { font-variant-numeric: tabular-nums; font-weight: 650; white-space: nowrap; }
  .proxy-reason { grid-column: 1 / -1; color: var(--red); font-size: 12px; overflow-wrap: anywhere; }
  .proxy-empty { padding: 20px 16px; color: var(--muted); text-align: center; }
  .table-wrap { overflow: auto; }
  table { width: 100%; border-collapse: collapse; min-width: 1080px; }
  th, td { padding: 10px 12px; border-bottom: 1px solid var(--border); text-align: left; white-space: nowrap; }
  th { color: var(--muted); font-size: 12px; font-weight: 600; background: var(--soft); }
  tbody tr:last-child td { border-bottom: 0; }
  td.action { font-weight: 600; }
  td.detail { white-space: normal; min-width: 210px; max-width: 340px; }
  td.source { white-space: normal; min-width: 150px; max-width: 240px; color: var(--muted); }
  td.provider { white-space: normal; min-width: 150px; max-width: 240px; color: var(--muted); }
  .code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; }
  .error { color: var(--red); }
  .warning-text { color: var(--amber); }
  .empty { padding: 28px 16px; color: var(--muted); text-align: center; }
  .message { min-height: 20px; margin-top: 10px; color: var(--muted); }
  .message.err { color: var(--red); }
  .log-toolbar { display: grid; grid-template-columns: minmax(210px, 1fr) 160px 150px 112px auto; gap: 8px; align-items: center; padding: 12px 16px; border-bottom: 1px solid var(--border); }
  .log-toolbar input, .log-toolbar select { width: 100%; min-width: 0; border: 1px solid var(--control-border); border-radius: 6px; padding: 8px 10px; background: var(--soft); color: var(--text); font: inherit; }
  .log-toolbar input:focus-visible, .log-toolbar select:focus-visible { outline: 2px solid var(--focus); outline-offset: 2px; }
  .log-toolbar button { white-space: nowrap; }
  .log-footer { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 16px; border-top: 1px solid var(--border); }
  .pager { display: flex; align-items: center; gap: 8px; }
  .pager button { padding: 6px 10px; }
  @media (max-width: 860px) {
    .page { padding: 16px; }
    .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .split { grid-template-columns: 1fr; }
    .api-row { align-items: stretch; flex-direction: column; }
    .provider-chips { justify-content: flex-start; }
    .log-toolbar { grid-template-columns: 1fr 1fr; }
    .log-toolbar input { grid-column: 1 / -1; }
  }
  @media (max-width: 520px) {
    header { align-items: flex-start; }
    h1 { font-size: 19px; }
    .grid { grid-template-columns: 1fr; }
    .metric-value { font-size: 21px; }
    .row { align-items: flex-start; flex-direction: column; gap: 2px; }
    .row-value { text-align: left; }
    .panel-head { align-items: flex-start; flex-wrap: wrap; }
    .proxy-result { grid-template-columns: 1fr; }
    .proxy-state { justify-content: flex-start; }
    .log-toolbar { grid-template-columns: 1fr; }
    .log-toolbar input { grid-column: auto; }
    .log-footer { align-items: stretch; flex-direction: column; }
    .pager { justify-content: space-between; }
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
      <div class="metric-label">豆瓣请求</div>
      <div class="metric-value" id="upstreamRequestCount">-</div>
      <div class="metric-note">不含管理页轮询</div>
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
          <div class="row"><span class="row-label">数据代理</span><span class="row-value" id="proxyMode">-</span></div>
          <div class="row"><span class="row-label">代理节点</span><div class="row-value provider-chips" id="proxyNodes"><span class="subtitle">-</span></div></div>
          <div class="row"><span class="row-label">API 入口</span><span class="row-value" id="apiListen">-</span></div>
          <div class="row"><span class="row-label">豆瓣请求</span><span class="row-value" id="upstreamStats">-</span></div>
          <div class="row"><span class="row-label">缓存命中 / 未命中 / 旧缓存</span><span class="row-value" id="cacheStats">-</span></div>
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

  <section class="panel proxy-test-panel">
    <div class="panel-head">
      <div>
        <div class="panel-title">数据代理测速</div>
        <div class="subtitle" id="proxyTestSummary" aria-live="polite">尚未检测</div>
      </div>
      <button class="primary" id="testProxy" type="button">检测全部节点</button>
    </div>
    <div class="proxy-results" id="proxyTestResults">
      <div class="proxy-empty">尚未检测</div>
    </div>
  </section>

  <section class="panel" style="margin-top:12px">
    <div class="panel-head">
      <div class="panel-title">请求日志</div>
      <div class="subtitle" id="logSummary">读取中</div>
    </div>
    <div class="log-toolbar">
      <input id="logQuery" type="search" placeholder="搜索操作、详情、路径或节点" aria-label="搜索请求日志">
      <select id="logSource" aria-label="来源筛选">
        <option value="">全部来源</option>
        <option value="Nova 刮削">Nova 刮削</option>
        <option value="管理页">管理页</option>
        <option value="插件调用">插件调用</option>
      </select>
      <select id="logStatus" aria-label="状态筛选">
        <option value="">全部状态</option>
        <option value="ok">成功</option>
        <option value="error">失败</option>
        <option value="warning">未匹配 / 未识别</option>
        <option value="hit">缓存命中</option>
        <option value="miss">缓存未命中</option>
        <option value="stale">旧缓存</option>
        <option value="429">HTTP 429</option>
        <option value="404">HTTP 404</option>
      </select>
      <select id="logLimit" aria-label="每页条数">
        <option value="50" selected>每页 50 条</option>
        <option value="100">每页 100 条</option>
        <option value="200">每页 200 条</option>
      </select>
      <button id="clearLogs" type="button" class="danger">清空日志</button>
    </div>
    <div class="table-wrap" id="recentWrap">
      <div class="empty">读取中</div>
    </div>
    <div class="log-footer">
      <div class="subtitle" id="logRange">-</div>
      <div class="pager">
        <button id="logPrev" type="button">上一页</button>
        <span class="subtitle" id="logPage">第 1 页</span>
        <button id="logNext" type="button">下一页</button>
      </div>
    </div>
  </section>
</main>
<script>
  const $ = (id) => document.getElementById(id)
  const msg = $("message")
  let apiBase = ""
  let loading = false
  let logLoading = false
  let logReloadQueued = false
  let logReloadResetQueued = false
  let logSignature = ""
  let logOffset = 0
  let logTotal = 0
  let logRequestVersion = 0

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
    if (Number(item.status) === 404) return "未找到"
    return String(item.status || "-")
  }

  function requestStatusClass(item) {
    if (item.outcome === "failed" || Number(item.status) >= 500) return "error"
    if (item.outcome === "unmatched" || item.outcome === "unrecognized" || Number(item.status) === 404) return "warning-text"
    return Number(item.status) >= 400 ? "error" : ""
  }

  function requestErrorClass(item) {
    return item.outcome === "unmatched" || item.outcome === "unrecognized" || Number(item.status) === 404 ? "warning-text" : "error"
  }

  function renderRecent(items, total = 0) {
    if (!Array.isArray(items) || items.length === 0) {
      $("recentWrap").innerHTML = '<div class="empty">暂无请求</div>'
      return
    }
    const rows = items.map((item) => {
      const cache = cacheLabel(item.cache)
      const statusClass = requestStatusClass(item)
      const error = item.error ? '<div class="' + requestErrorClass(item) + ' detail">' + escapeHTML(item.error) + '</div>' : ""
      return '<tr>' +
        '<td class="code">' + escapeHTML(time(item.at)) + '</td>' +
        '<td class="action">' + escapeHTML(requestAction(item)) + '</td>' +
        '<td class="detail code">' + escapeHTML(item.detail || item.path || "-") + '</td>' +
        '<td class="source">' + escapeHTML(sourceLabel(item)) + '</td>' +
        '<td class="provider">' + escapeHTML(item.providerName || item.provider || "-") + '</td>' +
        '<td class="' + statusClass + '">' + escapeHTML(requestStatus(item)) + error + '</td>' +
        '<td>' + escapeHTML(cache) + '</td>' +
        '<td>' + number(item.durationMs) + ' ms</td>' +
      '</tr>'
    }).join("")
    $("recentWrap").innerHTML = '<table><thead><tr><th>时间</th><th>操作</th><th>详情</th><th>来源</th><th>代理节点</th><th>状态</th><th>缓存</th><th>耗时</th></tr></thead><tbody>' + rows + '</tbody></table>'
  }

  function logPageSize() {
    return Number($("logLimit").value || 50)
  }

  async function loadLogs(resetOffset = false, queueIfBusy = false) {
    if (logLoading) {
      if (queueIfBusy) {
        logReloadQueued = true
        logReloadResetQueued = logReloadResetQueued || resetOffset
      }
      return
    }
    if (resetOffset) logOffset = 0
    logLoading = true
    const version = ++logRequestVersion
    const currentPageSize = logPageSize()
    $("logPrev").disabled = true
    $("logNext").disabled = true
    try {
      const params = new URLSearchParams({
        offset: String(logOffset),
        limit: String(currentPageSize)
      })
      const query = $("logQuery").value.trim()
      const source = $("logSource").value
      const status = $("logStatus").value
      if (query) params.set("q", query)
      if (source) params.set("source", source)
      if (status) params.set("status", status)
      const response = await fetch("/api/douban-api/logs?" + params.toString(), { cache: "no-store" })
      const data = await response.json().catch(() => ({}))
      if (!response.ok) throw new Error(data.error || ("HTTP " + response.status))
      if (version !== logRequestVersion) return
      const items = Array.isArray(data.items) ? data.items : []
      logTotal = Number(data.total || 0)
      const limit = Number(data.limit || currentPageSize)
      if (logTotal === 0) logOffset = 0
      if (logOffset >= logTotal && logTotal > 0) {
        logOffset = Math.max(0, Math.floor((logTotal - 1) / limit) * limit)
        logReloadQueued = true
        return
      }
      const signature = JSON.stringify({
        offset: logOffset,
        total: logTotal,
        limit,
        capacity: Number(data.capacity || 0),
        items
      })
      if (signature === logSignature) return
      logSignature = signature
      renderRecent(items, logTotal)
      const shownStart = logTotal ? logOffset + 1 : 0
      const shownEnd = Math.min(logOffset + items.length, logTotal)
      $("logSummary").textContent = "保留 " + number(data.capacity || 0) + " 条"
      $("logRange").textContent = logTotal ? "当前第 " + number(shownStart) + "–" + number(shownEnd) + " 条，共 " + number(logTotal) + " 条" : "没有符合条件的记录"
      $("logPage").textContent = "第 " + number(Math.floor(logOffset / limit) + 1) + " / " + number(Math.max(1, Math.ceil(logTotal / limit))) + " 页"
      $("logPrev").disabled = logOffset <= 0
      $("logNext").disabled = logOffset + items.length >= logTotal
    } catch (error) {
      if (version === logRequestVersion) {
        logSignature = ""
        $("recentWrap").innerHTML = '<div class="empty error">读取日志失败：' + escapeHTML(error.message) + '</div>'
      }
    } finally {
      if (version === logRequestVersion) {
        logLoading = false
        if (logReloadQueued) {
          const reset = logReloadResetQueued
          logReloadQueued = false
          logReloadResetQueued = false
          loadLogs(reset, true)
        }
      }
    }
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
    if (path === "/api/douban-api/proxy/test") return "检测数据代理"
    return "调用插件接口"
  }

  function sourceLabel(item) {
    const path = String(item.path || "")
    const action = String(item.action || "")
    if (path.startsWith("/api/douban-api/") || ["打开管理页", "读取管理页状态", "查询请求日志", "清空请求日志", "解除豆瓣冷却", "清空插件缓存"].includes(action)) return "管理页"
    if (action === "元数据补全" || path.startsWith("/rexxar/") || path.startsWith("/j/") || path.startsWith("/subject") || path === "/image-proxy") return "Nova 刮削"
    return "插件调用"
  }

  function cacheLabel(value) {
    const labels = { hit: "命中", miss: "未命中", stale: "旧缓存" }
    return labels[String(value || "")] || "-"
  }

  function renderProviderNodes(proxy) {
    const target = $("proxyNodes")
    const providers = Array.isArray(proxy.providers) ? proxy.providers : []
    if (!providers.length) {
      target.textContent = "-"
      return
    }
    target.innerHTML = providers.map((item) => {
      const label = item.name || item.id || "节点"
      const duration = item.durationMs !== undefined ? " " + number(item.durationMs) + " ms" : ""
      return '<span class="provider-chip' + (item.bad ? " bad" : "") + '">' +
        escapeHTML(label + duration + (item.bad ? "（暂跳）" : "")) +
        '</span>'
    }).join("")
  }

  function renderProxyAttempts(attempts, fastestProvider) {
    const target = $("proxyTestResults")
    if (!Array.isArray(attempts) || attempts.length === 0) {
      target.innerHTML = '<div class="proxy-empty">没有检测结果</div>'
      return
    }
    target.innerHTML = attempts.map((item, index) => {
      const ok = Boolean(item.ok)
      const fastest = ok && item.provider === fastestProvider
      const badge = ok ? (fastest ? "最快" : "成功") : "失败"
      const badgeClass = ok ? (fastest ? "fast" : "success") : "failure"
      const detail = ok
        ? "HTTP " + (Number(item.status) || 200)
        : (Number(item.status) ? "HTTP " + Number(item.status) : "未发起请求")
      const duration = ok || Number(item.durationMs) > 0 ? number(item.durationMs) + " ms" : "-"
      const reason = !ok && item.reason
        ? '<div class="proxy-reason">' + escapeHTML(item.reason) + '</div>'
        : ""
      return '<div class="proxy-result">' +
        '<div class="proxy-result-main">' +
          '<span class="proxy-order" aria-hidden="true">' + String(index + 1).padStart(2, "0") + '</span>' +
          '<div class="proxy-copy">' +
            '<div class="proxy-name">' + escapeHTML(item.providerName || item.provider || "节点") + '</div>' +
            '<div class="proxy-detail">' + escapeHTML(detail) + '</div>' +
          '</div>' +
        '</div>' +
        '<div class="proxy-state">' +
          '<span class="proxy-badge ' + badgeClass + '">' + badge + '</span>' +
          '<span class="proxy-duration">' + duration + '</span>' +
        '</div>' +
        reason +
      '</div>'
    }).join("")
  }

  function escapeHTML(value) {
    return String(value).replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]))
  }

  async function load(queueLogRefresh = false) {
    if (loading) return
    loading = true
    $("refresh").disabled = true
    try {
      const response = await fetch("/api/douban-api/status", { cache: "no-store" })
      if (!response.ok) throw new Error("HTTP " + response.status)
      const data = await response.json()
      const counters = data.counters || {}
      const cooldown = data.cooldown || {}
      loadLogs(false, queueLogRefresh)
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
      $("upstreamRequestCount").textContent = number(counters.upstreamRequests)
      $("metadataFound").textContent = number(counters.metadataFound)
      $("metadataCalls").textContent = "调用 " + number(counters.metadataCalls)
      $("version").textContent = "v" + (data.pluginVersion || "-")
      $("apiListen").textContent = "Nova 主入口"
      $("upstreamStats").textContent = number(counters.upstreamOk) + " 成功 / " + number(counters.upstreamNotFound) + " 未找到 / " + number(counters.upstreamFailed) + " 失败 / " + number(counters.upstreamRequests) + " 请求"
      const proxy = data.doubanProxy || {}
      $("proxyMode").textContent = proxy.modeLabel || proxy.mode || "-"
      renderProviderNodes(proxy)
      $("cacheStats").textContent = number(hit) + " / " + number(miss) + " / " + number(stale)
      $("blockCount").textContent = number(cooldown.blockCount)

      if (cooldown.active) {
        $("cooldownTitle").textContent = "冷却中：" + (cooldown.reason || "未知原因")
        $("cooldownDetail").textContent = "结束时间 " + time(cooldown.blockedUntil) + "，剩余 " + number(cooldown.remainingSeconds) + " 秒"
      } else {
        $("cooldownTitle").textContent = "豆瓣上游可用"
        $("cooldownDetail").textContent = "没有生效中的冷却"
      }
    } catch (error) {
      $("statusBadge").className = "status bad"
      $("statusBadge").textContent = "读取失败"
      setMessage("读取状态失败：" + error.message, true)
    } finally {
      loading = false
      $("refresh").disabled = false
    }
  }

  async function action(path, successText, reload = true) {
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
      if (reload) await load()
      return true
    } catch (error) {
      setMessage("操作失败：" + error.message, true)
      return false
    } finally {
      buttons.forEach((button) => { button.disabled = false })
    }
  }

  $("unban").onclick = () => action("/api/douban-api/unban", "已解除冷却")
  $("testProxy").onclick = async () => {
    const button = $("testProxy")
    button.disabled = true
    button.textContent = "检测中…"
    $("proxyTestSummary").textContent = "正在检测全部候选节点…"
    setMessage("正在检测全部候选节点…")
    try {
      const response = await fetch("/api/douban-api/proxy/test", { cache: "no-store" })
      const data = await response.json().catch(() => ({}))
      const attempts = Array.isArray(data.attempts) ? data.attempts : []
      const available = attempts.filter((item) => item.ok)
      renderProxyAttempts(attempts, data.provider)
      if (available.length) {
        const fastest = available.find((item) => item.provider === data.provider) ||
          available.reduce((best, item) => Number(item.durationMs) < Number(best.durationMs) ? item : best)
        $("proxyTestSummary").textContent = "检测完成：" + available.length + " 个可用，" +
          (attempts.length - available.length) + " 个失败；最快 " +
          (fastest.providerName || fastest.provider || "节点") + " " + number(fastest.durationMs) + " ms"
        setMessage("")
      } else if (attempts.length) {
        $("proxyTestSummary").textContent = "检测完成：" + attempts.length + " 个候选节点均不可用"
        setMessage("所有候选节点均不可用，详情见测速结果。", true)
      } else {
        throw new Error(data.error || "接口没有返回检测结果")
      }
      await load(true)
    } catch (error) {
      $("proxyTestSummary").textContent = "检测失败"
      $("proxyTestResults").innerHTML = '<div class="proxy-empty error">' + escapeHTML(error.message) + '</div>'
      setMessage("检测失败：" + error.message, true)
    } finally {
      button.disabled = false
      button.textContent = "检测全部节点"
    }
  }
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
  $("clearLogs").onclick = () => {
    if (confirm("确定清空全部请求日志？此操作无法撤销。")) action("/api/douban-api/logs/clear", "请求日志已清空", false).then((ok) => {
      if (ok) loadLogs(true, true)
    })
  }
  let logSearchTimer = 0
  $("logQuery").oninput = () => {
    clearTimeout(logSearchTimer)
    logSearchTimer = setTimeout(() => loadLogs(true, true), 250)
  }
  $("logSource").onchange = () => loadLogs(true, true)
  $("logStatus").onchange = () => loadLogs(true, true)
  $("logLimit").onchange = () => loadLogs(true, true)
  $("logPrev").onclick = () => {
    logOffset = Math.max(0, logOffset - logPageSize())
    loadLogs(false, true)
  }
  $("logNext").onclick = () => {
    logOffset += logPageSize()
    loadLogs(false, true)
  }
  $("refresh").onclick = () => load(true)
  load()
  setInterval(load, 5000)
</script>
</body>
</html>
`
