# 豆瓣API

NovaEmby 原生 Go 插件，提供豆瓣兼容接口、元数据补全、持久化缓存和风控冷却。

## 插件仓库

在 NovaEmby 插件中心添加：

```text
https://github.com/Pandazznb/novaemby-plugins
```

## 功能

- `/j/subject_suggest`：Nova 搜索建议格式
- `/rexxar/api/v2/search/subjects`：搜索结果
- `/rexxar/api/v2/movie/{id}`、`/rexxar/api/v2/tv/{id}`：详情
- `/api/v2/movie/{id}`、`/api/v2/tv/{id}`：兼容详情路径
- `/rexxar/api/v2/movie/imdb/{imdbId}`：按 IMDb ID 匹配豆瓣条目
- `/subject/{id}`：详情 HTML
- `/image-proxy`：豆瓣图片代理
- `OnMetadata`：为电影和剧集补全标题、简介、评分、类型、国家、时长和海报
- 管理页：缓存状态、请求统计、冷却状态、解除冷却和清理缓存
- 管理页：运行状态和请求日志每 5 秒自动刷新，保留当前筛选条件与页码
- 请求日志：展示实际使用的代理节点，支持按节点 ID 或名称搜索
- 默认使用 Nova 主入口，管理页顶部显示并复制“设置 → 刮削 → 豆瓣 API”应填写的地址
- 始终复用 Nova 主入口，不额外开放独立 HTTP 端口

## API 地址

插件管理页顶部默认显示当前 Nova 主入口，例如 `http://192.168.10.101:8099`，
可直接复制到 Nova 的“设置 → 刮削 → 豆瓣 API”。
豆瓣路由已经通过 Nova 插件路由在主入口响应，也会同时响应 `/emby` 前缀。
如果通过域名、FRP 或 CDN 访问，管理页会按当前页面地址生成可复制地址。

## 网络设置

`跟随 Nova 代理` 默认关闭。插件会绕过 Nova 代理和 `HTTP_PROXY` 环境变量，直接访问豆瓣。

如果部署环境必须通过代理访问外网，可在插件配置中开启该选项。

## 豆瓣数据代理

设置中的豆瓣数据代理可选择智能自动、自定义代理、CMLiussss 阿里云 CDN、
CMLiussss 腾讯云 CDN、Cors Proxy By Zwei、直连或兼容项“服务器代理”。

智能自动按以下规则尝试，并跳过短期失败节点：

1. 自定义代理（已填写时）固定最优先
2. 其余代理节点（阿里云 CDN、腾讯云 CDN、Cors Proxy By Zwei）按近期实测成功耗时从快到慢排序
3. 直连固定作为最后兜底，不因一次快速成功被提前（直连更容易触发豆瓣限流）

当后面还有后备节点可用时，单个 CMLiussss CDN 节点若卡住会在 6 秒内快速失败并
切换到下一个节点，不再等满全局请求超时；用户显式单选某个节点时仍使用完整超时。

插件管理页的“数据代理测速”会并发检测全部候选节点，并逐项显示节点名称、
HTTP 状态、耗时、失败原因以及本次最快的可用节点。Nova 的插件设置表单只支持
配置字段，不能放置测速按钮，因此测速入口位于插件管理页。

阿里云 CDN 域名 `m.douban.cmliussss.com` 和 `movie.douban.cmliussss.com`
始终优先使用正常 DNS 和正常地址。若 DNS 解析失败、正常地址不可达，或连接在
1.5 秒内未建立，插件只在拨号层回退到阿里云 CDN 任播地址 `163.181.214.156`。
请求地址和 TLS SNI 仍保持原始域名，不修改系统 hosts、DNS 或其他网络配置。

## 构建

```bash
go test ./...
go test -race ./plugins/douban-api
go vet ./...
go run ./tools/mkrepo check -plugin plugins/douban-api
go run ./tools/mkrepo build -plugin plugins/douban-api -out dist
```

构建产物位于 `dist/douban-api-<版本>.zip`，包含 Linux amd64 和 arm64 二进制。
