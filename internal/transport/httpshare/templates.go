package httpshare

import (
	"fmt"
	"html"
	"net/url"
	"strings"

	"github.com/timeStarry/budde-workspace/internal/app/egress"
)

const sharedStyles = `
:root { color-scheme: light dark; --bg: #faf9f6; --surface: #ffffff; --text: #1c1917; --muted: #78716c; --border: #e7e5e4; --accent: #2563eb; --danger: #b91c1c; --danger-bg: #fef2f2; }
@media (prefers-color-scheme: dark) {
  :root { --bg: #141413; --surface: #1c1b19; --text: #f5f5f4; --muted: #a8a29e; --border: #2e2c29; --accent: #60a5fa; --danger: #f87171; --danger-bg: #2a1414; }
}
* { box-sizing: border-box; }
html, body { margin: 0; padding: 0; background: var(--bg); color: var(--text); font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Noto Sans SC", sans-serif; line-height: 1.65; }
.bd-shell { max-width: 1120px; margin: 0 auto; padding: 24px 20px 64px; }
.bd-header { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; padding-bottom: 16px; border-bottom: 1px solid var(--border); margin-bottom: 28px; }
.bd-brand { font-size: 13px; color: var(--muted); display: flex; align-items: center; gap: 8px; }
.bd-badge { font-size: 11px; padding: 2px 8px; border-radius: 999px; border: 1px solid var(--border); color: var(--muted); background: var(--surface); }
.bd-actions a { font-size: 13px; color: var(--accent); text-decoration: none; border: 1px solid var(--border); background: var(--surface); padding: 6px 12px; border-radius: 6px; }
.bd-actions a:hover { border-color: var(--accent); }
.bd-layout { display: grid; grid-template-columns: minmax(0, 740px) 220px; gap: 40px; align-items: start; justify-content: center; }
@media (max-width: 960px) { .bd-layout { grid-template-columns: minmax(0, 1fr); } .bd-toc { display: none; } }
.bd-title { font-size: 32px; line-height: 1.25; margin: 0 0 12px; font-weight: 700; letter-spacing: -0.02em; }
.bd-meta { font-size: 13px; color: var(--muted); margin-bottom: 28px; }
.bd-prose h1, .bd-prose h2, .bd-prose h3 { margin-top: 1.8em; margin-bottom: 0.6em; line-height: 1.3; scroll-margin-top: 24px; }
.bd-prose p, .bd-prose ul, .bd-prose ol, .bd-prose blockquote { margin: 0 0 1em; }
.bd-prose blockquote { border-left: 3px solid var(--accent); margin-left: 0; padding: 4px 16px; color: var(--muted); }
.bd-prose pre { background: var(--surface); border: 1px solid var(--border); border-radius: 8px; padding: 14px 16px; overflow-x: auto; font-size: 13px; }
.bd-prose code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 0.92em; background: var(--surface); border: 1px solid var(--border); padding: 1px 5px; border-radius: 4px; }
.bd-prose pre code { border: 0; padding: 0; background: transparent; }
.bd-prose img { max-width: 100%; border-radius: 8px; border: 1px solid var(--border); }
.bd-prose table { width: 100%; border-collapse: collapse; margin: 16px 0; font-size: 14px; }
.bd-prose th, .bd-prose td { border: 1px solid var(--border); padding: 8px 10px; text-align: left; }
.bd-toc { position: sticky; top: 24px; border-left: 1px solid var(--border); padding-left: 16px; font-size: 13px; }
.bd-toc-title { font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); margin-bottom: 10px; }
.bd-toc a { display: block; color: var(--muted); text-decoration: none; padding: 3px 0; }
.bd-toc a:hover { color: var(--text); }
.bd-toc a.lvl-2 { padding-left: 10px; }
.bd-toc a.lvl-3 { padding-left: 20px; font-size: 12px; }
.bd-embed-card { border: 1px solid var(--border); border-radius: 8px; overflow: hidden; background: var(--surface); margin: 18px 0; }
.bd-embed-unavailable { border: 1px dashed var(--border); border-radius: 8px; padding: 16px; color: var(--muted); font-size: 13px; text-align: center; margin: 18px 0; }
.bd-center { max-width: 420px; margin: 12vh auto; padding: 28px; background: var(--surface); border: 1px solid var(--border); border-radius: 12px; }
.bd-center h1 { margin: 0 0 8px; font-size: 20px; }
.bd-center p { margin: 0 0 18px; color: var(--muted); font-size: 14px; }
.bd-input { width: 100%; padding: 10px 12px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); font-size: 15px; margin-bottom: 12px; }
.bd-btn { width: 100%; padding: 10px 14px; border: 0; border-radius: 6px; background: var(--accent); color: #ffffff; font-size: 14px; font-weight: 600; cursor: pointer; }
.bd-err { background: var(--danger-bg); color: var(--danger); padding: 8px 12px; border-radius: 6px; font-size: 13px; margin-bottom: 12px; }
`

const artifactFullBleedStyles = `
:root { color-scheme: light dark; --bg: #ffffff; --surface: rgba(255,255,255,0.88); --text: #1c1917; --muted: #57534e; --border: rgba(28,25,23,0.12); --accent: #2563eb; --shadow: 0 6px 20px rgba(0,0,0,0.08); }
@media (prefers-color-scheme: dark) {
  :root { --bg: #141413; --surface: rgba(28,27,25,0.88); --text: #f5f5f4; --muted: #a8a29e; --border: rgba(245,245,244,0.14); --accent: #60a5fa; --shadow: 0 6px 24px rgba(0,0,0,0.35); }
}
* { box-sizing: border-box; }
html, body { margin: 0; padding: 0; width: 100%; height: 100%; overflow: hidden; background: var(--bg); font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Noto Sans SC", sans-serif; }
.bd-artifact-full { position: fixed; inset: 0; width: 100vw; height: 100vh; height: 100dvh; border: 0; display: block; background: var(--bg); }
.bd-corner-toggle { position: fixed; width: 1px; height: 1px; opacity: 0; pointer-events: none; }
.bd-corner-wrap { position: fixed; top: 10px; right: 12px; z-index: 2147483647; display: flex; flex-direction: column; align-items: flex-end; }
.bd-corner-pill { background: var(--surface); color: var(--text); border: 1px solid var(--border); border-radius: 999px; box-shadow: var(--shadow); backdrop-filter: blur(10px); -webkit-backdrop-filter: blur(10px); opacity: 0.42; transition: opacity 160ms ease, border-radius 160ms ease; max-width: min(300px, calc(100vw - 24px)); }
.bd-corner-pill:hover, .bd-corner-pill[open] { opacity: 1; }
.bd-corner-pill[open] { border-radius: 12px; }
.bd-corner-pill summary { list-style: none; cursor: pointer; display: inline-flex; align-items: center; gap: 6px; padding: 4px 10px; font-size: 11px; font-weight: 600; color: var(--muted); user-select: none; }
.bd-corner-pill summary::-webkit-details-marker { display: none; }
.bd-dot { width: 6px; height: 6px; border-radius: 999px; background: var(--accent); flex: none; }
.bd-corner-body { padding: 4px 12px 10px; border-top: 1px solid var(--border); font-size: 12px; line-height: 1.45; }
.bd-corner-title { font-weight: 600; color: var(--text); margin: 4px 0 2px; word-break: break-word; }
.bd-corner-meta { font-size: 11px; color: var(--muted); margin-bottom: 8px; }
.bd-corner-hide { display: inline-block; font-size: 11px; color: var(--muted); border: 1px solid var(--border); border-radius: 6px; padding: 2px 8px; cursor: pointer; user-select: none; }
.bd-corner-hide:hover { color: var(--text); border-color: var(--accent); }
.bd-corner-restore { display: none; width: 20px; height: 20px; border-radius: 999px; background: var(--surface); border: 1px solid var(--border); box-shadow: var(--shadow); cursor: pointer; opacity: 0.25; transition: opacity 160ms ease; align-items: center; justify-content: center; }
.bd-corner-restore:hover { opacity: 0.9; }
.bd-corner-toggle:checked ~ .bd-corner-wrap .bd-corner-pill { display: none; }
.bd-corner-toggle:checked ~ .bd-corner-wrap .bd-corner-restore { display: inline-flex; }
`

func renderShareRootHTML() string {
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow,noarchive"><meta name="referrer" content="no-referrer"><title>Budde Share</title><style>%s</style></head><body><main class="bd-center"><h1>Budde Share</h1><p>受控只读分享网关。请使用完整分享链接访问对应的文档或交互式页面。</p></main></body></html>`, sharedStyles)
}

func renderPublicReadingHTML(v egress.PublicShareView) string {
	if v.NodeKind == "html_artifact" && v.ArtifactURL != "" {
		return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow,noarchive"><meta name="referrer" content="no-referrer"><title>%s</title><style>%s</style></head><body><iframe class="bd-artifact-full" src="%s" sandbox="%s" referrerpolicy="no-referrer" title="%s"></iframe><input type="checkbox" id="bd-badge-hide" class="bd-corner-toggle"><div class="bd-corner-wrap"><details class="bd-corner-pill"><summary><span class="bd-dot" aria-hidden="true"></span><span>Budde Share</span></summary><div class="bd-corner-body"><div class="bd-corner-title">%s</div><div class="bd-corner-meta">受控只读沙箱 · 更新于 %s</div><label for="bd-badge-hide" class="bd-corner-hide">收起角标</label></div></details><label for="bd-badge-hide" class="bd-corner-restore" title="显示分享信息"><span class="bd-dot" aria-hidden="true"></span></label></div></body></html>`,
			html.EscapeString(v.Title),
			artifactFullBleedStyles,
			html.EscapeString(v.ArtifactURL),
			html.EscapeString(v.ArtifactSandbox),
			html.EscapeString(v.Title),
			html.EscapeString(v.Title),
			v.UpdatedAt.UTC().Format("2006-01-02 15:04 UTC"),
		)
	}

	var actions strings.Builder
	if v.AllowRawDownload && v.NodeKind == "markdown" {
		fmt.Fprintf(&actions, `<a href="/s/%s/raw">下载原文 (.md)</a>`, url.PathEscape(v.ShareKey))
	}
	var tocHTML strings.Builder
	if v.ShowTOC && len(v.TOC) > 0 {
		tocHTML.WriteString(`<aside class="bd-toc" aria-label="目录"><div class="bd-toc-title">目录</div>`)
		for _, item := range v.TOC {
			fmt.Fprintf(&tocHTML, `<a class="lvl-%d" href="#%s">%s</a>`, item.Level, html.EscapeString(item.ID), html.EscapeString(item.Text))
		}
		tocHTML.WriteString(`</aside>`)
	}
	body := fmt.Sprintf(`<div class="bd-layout"><article><h1 class="bd-title">%s</h1><div class="bd-meta">更新于 %s · 只读分享视图</div><div class="bd-prose">%s</div></article>%s</div>`,
		html.EscapeString(v.Title), v.UpdatedAt.UTC().Format("2006-01-02 15:04 UTC"), v.HTMLBody, tocHTML.String())

	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow,noarchive"><meta name="referrer" content="no-referrer"><title>%s</title><style>%s</style></head><body><div class="bd-shell"><header class="bd-header"><div class="bd-brand"><strong>Budde Share</strong><span class="bd-badge">受控只读</span></div><div class="bd-actions">%s</div></header>%s</div></body></html>`,
		html.EscapeString(v.Title), sharedStyles, actions.String(), body)
}

func renderPasswordGateHTML(key, title, csrf, errMsg string) string {
	errBlock := ""
	if errMsg != "" {
		errBlock = fmt.Sprintf(`<div class="bd-err" role="alert">%s</div>`, html.EscapeString(errMsg))
	}
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow,noarchive"><meta name="referrer" content="no-referrer"><title>受保护的分享</title><style>%s</style></head><body><main class="bd-center"><h1>%s</h1><p>此分享链接受访问口令保护，请输入口令后继续阅读。</p>%s<form method="post" action="/s/%s/auth"><input type="hidden" name="csrf" value="%s"><input class="bd-input" type="password" name="password" placeholder="输入访问口令" autocomplete="off" required autofocus><button class="bd-btn" type="submit">验证并阅读</button></form></main></body></html>`,
		sharedStyles, html.EscapeString(title), errBlock, url.PathEscape(key), html.EscapeString(csrf))
}

func renderGoneHTML() string {
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow,noarchive"><meta name="referrer" content="no-referrer"><title>链接已失效</title><style>%s</style></head><body><main class="bd-center"><h1>410 · 分享链接已失效</h1><p>此公开分享链接已被撤销、已过期或所在空间已关闭外部公开分享策略。</p></main></body></html>`, sharedStyles)
}

func renderGenericErrorHTML(status int, msg string) string {
	return fmt.Sprintf(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta name="robots" content="noindex,nofollow,noarchive"><title>请求失败</title><style>%s</style></head><body><main class="bd-center"><h1>%d</h1><p>%s</p></main></body></html>`, sharedStyles, status, html.EscapeString(msg))
}
