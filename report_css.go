package main

const cssText = `
:root{color-scheme:light;--bg:#f6f8fa;--panel:#ffffff;--border:#d1d9e0;--border-soft:#eaeef2;
 --text:#1f2328;--muted:#57606a;--link:#0969da;--header-bg:#f6f8fa;
 --pill-bg:#ddf4ff;--pill-text:#0969da;--warn-bg:#fff8c5;--warn-border:#d4a72c;--warn-text:#1f2328;
 --active-row:#dcfce7;--recent-row:#fffbea;--archive-row:#fee2e2;--stale-row:#ffedd5;
 --pill-recent-bg:#fef3c7;--pill-recent-text:#92400e}
@media (prefers-color-scheme: dark){:root:not([data-theme="light"]){color-scheme:dark;
 --bg:#0d1117;--panel:#161b22;--border:#30363d;--border-soft:#21262d;--text:#e6edf3;--muted:#8b949e;
 --link:#58a6ff;--header-bg:#161b22;--pill-bg:#1f3a5f;--pill-text:#79b8ff;
 --warn-bg:#3a2f0b;--warn-border:#d29922;--warn-text:#f0e6c8;--active-row:#123524;--recent-row:#3a3410;
 --archive-row:#3d1a1a;--stale-row:#3a2410;--pill-recent-bg:#3a3410;--pill-recent-text:#f0d48a}}
:root[data-theme="dark"]{color-scheme:dark;
 --bg:#0d1117;--panel:#161b22;--border:#30363d;--border-soft:#21262d;--text:#e6edf3;--muted:#8b949e;
 --link:#58a6ff;--header-bg:#161b22;--pill-bg:#1f3a5f;--pill-text:#79b8ff;
 --warn-bg:#3a2f0b;--warn-border:#d29922;--warn-text:#f0e6c8;--active-row:#123524;--recent-row:#3a3410;
 --archive-row:#3d1a1a;--stale-row:#3a2410;--pill-recent-bg:#3a3410;--pill-recent-text:#f0d48a}
body{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Helvetica,Arial,sans-serif;
 font-size:16px;line-height:1.5;margin:0;background:var(--bg);color:var(--text)}
.wrap{max-width:1140px;margin:0 auto;padding:24px 20px 60px}
.header-row{display:flex;justify-content:space-between;align-items:flex-start;gap:16px;flex-wrap:wrap}
.theme-toggle{font-size:14px;padding:8px 14px;border-radius:8px;border:1px solid var(--border);
 background:var(--panel);color:var(--text);cursor:pointer;white-space:nowrap;margin-top:10px}
.theme-toggle:hover{border-color:var(--link);color:var(--link)}
h1{font-size:32px;margin:8px 0 4px} h2{font-size:24px;margin:34px 0 10px}
h3{font-size:19px;margin:26px 0 4px} h4{font-size:16px;margin:18px 0 4px}
.muted{color:var(--muted);font-size:14px} .cards{display:grid;gap:12px;
 grid-template-columns:repeat(auto-fit,minmax(160px,1fr));margin:18px 0}
.card{background:var(--panel);border:1px solid var(--border);border-radius:10px;padding:16px 18px}
.card .n{font-size:30px;font-weight:700}.card .l{font-size:13px;color:var(--muted);margin-top:2px}
.panel{background:var(--panel);border:1px solid var(--border);border-radius:10px;padding:20px;margin:14px 0}
table{border-collapse:collapse;width:100%;font-size:15px;background:var(--panel)}
th,td{border-bottom:1px solid var(--border-soft);padding:9px 10px;text-align:right;white-space:nowrap}
th:first-child,td:first-child{text-align:left;white-space:normal}
th{cursor:pointer;background:var(--header-bg)} th:hover{color:var(--link)}
svg text{fill:var(--text);font-size:13px}
.num{font-variant-numeric:tabular-nums} a{color:var(--link);text-decoration:none}
a:hover{text-decoration:underline} .pill{display:inline-block;padding:2px 9px;border-radius:20px;
 font-size:12px;background:var(--pill-bg);color:var(--pill-text)}
.warn{background:var(--warn-bg);border:1px solid var(--warn-border);color:var(--warn-text);
 border-radius:8px;padding:12px 16px;font-size:15px}
.group-summary{margin:0 0 8px}
table.repos-table{margin-bottom:8px}
tr.active-row{background:var(--active-row)}
tr.recent-row{background:var(--recent-row)}
.pill-active{background:#16a34a;color:#fff;font-weight:600}
.pill-recent{background:var(--pill-recent-bg);color:var(--pill-recent-text)}
tr.archive-row{background:var(--archive-row)}
tr.stale-row{background:var(--stale-row)}
.pill-archive{background:#dc2626;color:#fff;font-weight:600}
.pill-stale{background:#d97706;color:#fff;font-weight:600}
footer{margin-top:40px;color:var(--muted);font-size:13px}
`
