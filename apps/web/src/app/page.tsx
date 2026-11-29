"use client";

import { type FormEvent, useEffect, useMemo, useState } from "react";

type DisplayHost = { id?: string; name: string; address: string; region: string; status: string; cpu: number; memory: number; color: string; hostname?: string; port?: number; username?: string; auth_type?: string };

type IconName = "grid" | "server" | "terminal" | "folder" | "database" | "activity" | "git" | "key" | "shield" | "settings" | "search" | "bell" | "plus" | "arrow" | "clock" | "cpu" | "memory" | "disk" | "globe" | "chevron" | "more" | "play" | "command" | "file" | "menu";

const paths: Record<IconName, string> = {
  grid: "M3 3h7v7H3zM14 3h7v7h-7zM14 14h7v7h-7zM3 14h7v7H3z",
  server: "M4 4h16v6H4zM4 14h16v6H4zM7 7h.01M7 17h.01M11 7h6M11 17h6",
  terminal: "m4 17 6-6-6-6M12 19h8",
  folder: "M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z",
  database: "M4 5c0-1.1 3.6-2 8-2s8 .9 8 2-3.6 2-8 2-8-.9-8-2zM4 5v14c0 1.1 3.6 2 8 2s8-.9 8-2V5M4 12c0 1.1 3.6 2 8 2s8-.9 8-2",
  activity: "M3 12h4l3-8 4 16 3-8h4",
  git: "M7 7h.01M17 17h.01M7 17h.01M17 7h.01M7 7v10h10V7H7zM7 12h10",
  key: "M7 14a4 4 0 1 1 3.9-5H21v4h-3v3h-3v-3h-4.1A4 4 0 0 1 7 14z",
  shield: "M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11zM9 12l2 2 4-4",
  settings: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM19.4 15a1.7 1.7 0 0 0 .3 1.9l.1.1-1.8 3.1-.2-.1a1.7 1.7 0 0 0-1.8.1l-.2.1h-3.6l-.1-.2a1.7 1.7 0 0 0-1.6-1l-.2.1-3.1-1.8.1-.2a1.7 1.7 0 0 0-.1-1.8l-.1-.2v-3.6l.2-.1a1.7 1.7 0 0 0 1-1.6l-.1-.2 1.8-3.1.2.1a1.7 1.7 0 0 0 1.8-.1l.2-.1h3.6l.1.2a1.7 1.7 0 0 0 1.6 1l.2-.1 3.1 1.8-.1.2a1.7 1.7 0 0 0 .1 1.8l.1.2v3.6z",
  search: "m20 20-4.5-4.5M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0z",
  bell: "M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4",
  plus: "M12 5v14M5 12h14",
  arrow: "M5 12h14m-7-7 7 7-7 7",
  clock: "M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM12 6v6l4 2",
  cpu: "M9 9h6v6H9zM9 2v4m6-4v4M9 18v4m6-4v4M2 9h4m-4 6h4m12-6h4m-4 6h4",
  memory: "M4 7h16v10H4zM8 7V4m4 3V4m4 3V4m-8 13v3m4-3v3m4-3v3",
  disk: "M4 4h16v16H4zM8 4v5h8V4M8 16h.01M12 16h.01",
  globe: "M12 22a10 10 0 1 0 0-20 10 10 0 0 0 0 20zM2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20",
  chevron: "m7 10 5 5 5-5",
  more: "M5 12h.01M12 12h.01M19 12h.01",
  play: "m8 5 12 7-12 7z",
  command: "M9 7V5a2 2 0 1 0-2 2h10a2 2 0 1 0-2-2v14a2 2 0 1 0 2-2H7a2 2 0 1 0 2 2z",
  file: "M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M8 13h8M8 17h8",
  menu: "M4 6h16M4 12h16M4 18h16",
};

function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d={paths[name]} /></svg>;
}

const navigation: { group: string; items: { id: string; label: string; icon: IconName }[] }[] = [
  { group: "WORKSPACE", items: [{ id: "overview", label: "Overview", icon: "grid" }, { id: "hosts", label: "Hosts", icon: "server" }, { id: "terminal", label: "Terminal", icon: "terminal" }, { id: "files", label: "Files", icon: "folder" }, { id: "databases", label: "Databases", icon: "database" }] },
  { group: "OPERATIONS", items: [{ id: "monitoring", label: "Monitoring", icon: "activity" }, { id: "tunnels", label: "Port forwarding", icon: "git" }, { id: "recordings", label: "Recordings", icon: "clock" }, { id: "keys", label: "SSH keys", icon: "key" }] },
  { group: "AUTOMATION", items: [{ id: "agents", label: "AI agents & MCP", icon: "command" }, { id: "audit", label: "Audit log", icon: "shield" }] },
];

const demoHosts: DisplayHost[] = [
  { name: "production-api-01", address: "10.0.1.12", region: "Frankfurt, DE", status: "Connected", cpu: 24, memory: 61, color: "blue" },
  { name: "database-primary", address: "10.0.1.20", region: "Frankfurt, DE", status: "Connected", cpu: 38, memory: 72, color: "violet" },
  { name: "staging-web", address: "10.0.2.08", region: "Helsinki, FI", status: "Offline", cpu: 0, memory: 0, color: "orange" },
];

const labels: Record<string, Record<string, string>> = {
  en: { overview: "Overview", welcome: "Good morning", subtitle: "Here’s what’s happening across your infrastructure.", hosts: "Hosts", active: "Active sessions", health: "Fleet health", alerts: "Open alerts", recent: "Recent activity", quick: "Quick actions", add: "Add host", terminal: "New terminal", files: "Browse files", database: "Open database", allHosts: "All hosts", viewAll: "View all", online: "Online", offline: "Offline", connected: "Connected", usage: "Resource usage", cpu: "CPU", memory: "Memory", disk: "Disk", activity: "Activity", search: "Search hosts, commands, files…", demo: "Demo workspace", workspace: "Workspace", settings: "Settings", language: "العربية" },
  ar: { overview: "نظرة عامة", welcome: "صباح الخير", subtitle: "إليك ملخص حالة البنية التحتية لديك.", hosts: "الخوادم", active: "الجلسات النشطة", health: "حالة الأسطول", alerts: "التنبيهات المفتوحة", recent: "النشاط الأخير", quick: "إجراءات سريعة", add: "إضافة خادم", terminal: "جلسة طرفية جديدة", files: "تصفح الملفات", database: "فتح قاعدة بيانات", allHosts: "كل الخوادم", viewAll: "عرض الكل", online: "متصل", offline: "غير متصل", connected: "متصل", usage: "استهلاك الموارد", cpu: "المعالج", memory: "الذاكرة", disk: "التخزين", activity: "النشاط", search: "ابحث عن خادم أو أمر أو ملف…", demo: "بيئة تجريبية", workspace: "مساحة العمل", settings: "الإعدادات", language: "English" },
};

export default function Home() {
  const [section, setSection] = useState("overview");
  const [locale, setLocale] = useState<"en" | "ar">("ar");
  const [query, setQuery] = useState("");
  const [notice, setNotice] = useState("");
  const [savedHosts, setSavedHosts] = useState<DisplayHost[] | null>(null);
  const [showAddHost, setShowAddHost] = useState(false);
  const [authType, setAuthType] = useState("password");
  const [savingHost, setSavingHost] = useState(false);
  const [hostError, setHostError] = useState("");
  const t = labels[locale];
  const isRTL = locale === "ar";
  const visibleHosts = savedHosts?.length ? savedHosts : demoHosts;
  const filteredHosts = useMemo(() => visibleHosts.filter((host) => (host.name + host.address).toLowerCase().includes(query.toLowerCase())), [query, visibleHosts]);

  useEffect(() => {
    let cancelled = false;
    fetch("/api/v1/hosts").then((response) => { if (!response.ok) throw new Error("API unavailable"); return response.json(); }).then((items: Array<{ id: string; name: string; hostname: string; port: number; username: string; auth_type: string }>) => {
      if (!cancelled) setSavedHosts(items.map((item) => ({ id: item.id, name: item.name, address: item.hostname + ":" + item.port, region: "Saved host", status: "Saved", cpu: 0, memory: 0, color: "blue", hostname: item.hostname, port: item.port, username: item.username, auth_type: item.auth_type })));
    }).catch(() => { if (!cancelled) setSavedHosts(demoHosts); });
    return () => { cancelled = true; };
  }, []);

  async function saveHost(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSavingHost(true);
    setHostError("");
    const form = new FormData(event.currentTarget);
    const payload = { name: String(form.get("name") ?? ""), hostname: String(form.get("hostname") ?? ""), port: Number(form.get("port") ?? 22), username: String(form.get("username") ?? ""), auth_type: authType, credential: authType === "agent" ? "" : String(form.get("credential") ?? ""), notes: String(form.get("notes") ?? "") };
    try {
      const response = await fetch("/api/v1/hosts", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "Could not save host");
      const saved: DisplayHost = { id: result.id, name: result.name, address: result.hostname + ":" + result.port, region: "Saved host", status: "Saved", cpu: 0, memory: 0, color: "blue", hostname: result.hostname, port: result.port, username: result.username, auth_type: result.auth_type };
      setSavedHosts((current) => [...(current ?? []), saved]);
      setShowAddHost(false);
      setNotice("Host saved. Credentials are encrypted at rest.");
    } catch (error) {
      setHostError(error instanceof Error ? error.message : "Could not save host");
    } finally {
      setSavingHost(false);
    }
  }

  const sectionTitle = navigation.flatMap((group) => group.items).find((item) => item.id === section)?.label ?? (section === "overview" ? t.overview : section[0].toUpperCase() + section.slice(1));

  return (
    <div className={`app-shell ${isRTL ? "rtl" : ""}`} dir={isRTL ? "rtl" : "ltr"}>
      <aside className="sidebar">
        <div className="brand-row">
          <div className="brand-mark"><span>M</span></div>
          <div className="brand-copy"><strong>momken<span>.</span></strong><small>TERMINAL</small></div>
          <button className="icon-button mobile-menu" aria-label="Menu"><Icon name="menu" /></button>
        </div>
        <button className="workspace-switch"><div className="workspace-avatar">M</div><div className="workspace-name"><b>{t.workspace}</b><small>Momken infrastructure</small></div><Icon name="chevron" size={15} /></button>
        <div className="nav-scroll">
          {navigation.map((group) => <div className="nav-group" key={group.group}>
            <div className="nav-label">{group.group}</div>
            {group.items.map((item) => <button key={item.id} onClick={() => setSection(item.id)} className={`nav-item ${section === item.id ? "selected" : ""}`}><Icon name={item.icon} /><span>{item.label}</span>{item.id === "monitoring" && <i className="nav-dot" />}</button>)}
          </div>)}
        </div>
        <div className="sidebar-bottom">
          <div className="plan-card"><div className="plan-icon"><Icon name="shield" size={16} /></div><div><b>Pro workspace</b><small>Infrastructure tools</small></div><span className="plan-pill">PRO</span></div>
          <button className="nav-item" onClick={() => setSection("settings")}><Icon name="settings" /><span>{t.settings}</span></button>
          <div className="user-row"><div className="user-avatar">BA</div><div className="user-copy"><b>Barakani Admin</b><small>admin@momken.com</small></div><Icon name="more" /></div>
        </div>
      </aside>

      <main className="main-area">
        <header className="topbar">
          <div className="breadcrumbs"><span>Momken</span><span className="crumb-slash">/</span><b>{sectionTitle}</b></div>
          <div className="top-actions">
            <label className="search-box"><Icon name="search" size={17} /><input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t.search} /><kbd>⌘ K</kbd></label>
            <button className="icon-button notification-button" aria-label="Notifications" onClick={() => setNotice("You’re all caught up. No new notifications.")}><Icon name="bell" /><i /></button>
            <button className="language-button" onClick={() => setLocale(isRTL ? "en" : "ar")}><Icon name="globe" size={16} />{t.language}</button>
          </div>
        </header>

        <div className="page-content">
          {notice && <div className="notice-bar">{notice}<button onClick={() => setNotice("")}>×</button></div>}
          <div className="page-heading">
            <div><div className="eyebrow"><span className="live-pulse" />{t.demo}</div><h1>{section === "overview" ? t.welcome + " 👋" : sectionTitle}</h1><p>{section === "overview" ? t.subtitle : `Manage your ${sectionTitle.toLowerCase()} across your infrastructure.`}</p></div>
            <div className="heading-actions"><button className="button button-outline" onClick={() => setNotice("Host import will be available after SSH host management is connected.")}>Import hosts</button><button className="button button-primary" onClick={() => { setHostError(""); setShowAddHost(true); }}><Icon name="plus" size={16} />{t.add}</button></div>
          </div>

          {section === "overview" ? <>
            <div className="metrics-grid">
              <Metric icon="server" label={t.hosts} value="12" change="+2 this week" trend="up" detail="10 online · 2 offline" />
              <Metric icon="terminal" label={t.active} value="4" change="+1 this hour" trend="up" detail="Across 3 servers" />
              <Metric icon="activity" label={t.health} value="98.4%" change="Healthy" trend="good" detail="All systems operational" />
              <Metric icon="bell" label={t.alerts} value="2" change="1 high priority" trend="warning" detail="Needs your attention" />
            </div>

            <div className="content-grid">
              <section className="panel host-panel">
                <div className="panel-header"><div><h2>{t.allHosts}</h2><p>Infrastructure endpoints and live status</p></div><button className="text-button" onClick={() => setSection("hosts")}>{t.viewAll}<Icon name="arrow" size={15} /></button></div>
                <div className="host-table">
                  <div className="table-head"><span>HOST</span><span>STATUS</span><span>CPU</span><span>MEMORY</span><span /></div>
                  {filteredHosts.map((host) => <div className="host-row" key={host.name}>
                    <div className="host-identity"><div className={`host-icon ${host.color}`}><Icon name="server" size={17} /></div><div><b>{host.name}</b><small>{host.address} · {host.region}</small></div></div>
                    <div><span className={`status ${host.status === "Connected" ? "online" : "offline"}`}><i />{host.status === "Connected" ? t.connected : t.offline}</span></div>
                    <Usage value={host.cpu} />
                    <Usage value={host.memory} />
                    <button className="icon-button row-more" aria-label="Host actions"><Icon name="more" /></button>
                  </div>)}
                  {filteredHosts.length === 0 && <div className="empty-state">No hosts match your search.</div>}
                </div>
                <div className="panel-footer"><span>Showing {filteredHosts.length} of 12 hosts</span><button onClick={() => setSection("hosts")}>Manage hosts <Icon name="arrow" size={14} /></button></div>
              </section>

              <section className="panel activity-panel">
                <div className="panel-header"><div><h2>{t.recent}</h2><p>Latest infrastructure events</p></div><button className="icon-button" aria-label="More activity"><Icon name="more" /></button></div>
                <div className="timeline">
                  <Activity icon="terminal" color="blue" title="SSH session established" desc="production-api-01 · root" time="2 min ago" />
                  <Activity icon="key" color="violet" title="SSH key rotated" desc="deploy-key-prod" time="28 min ago" />
                  <Activity icon="database" color="green" title="Database backup completed" desc="database-primary · 2.4 GB" time="1 hour ago" />
                  <Activity icon="shield" color="orange" title="New agent API key created" desc="Read-only · 3 hosts" time="3 hours ago" />
                </div>
                <button className="activity-link" onClick={() => setSection("audit")}>View audit log <Icon name="arrow" size={14} /></button>
              </section>
            </div>

            <div className="bottom-grid">
              <section className="panel resource-panel">
                <div className="panel-header"><div><h2>{t.usage}</h2><p>Average resource consumption · last 24 hours</p></div><button className="select-button">Last 24 hours <Icon name="chevron" size={14} /></button></div>
                <div className="resource-content">
                  <div className="resource-chart"><div className="chart-y"><span>100%</span><span>75%</span><span>50%</span><span>25%</span><span>0%</span></div><div className="chart-main"><div className="chart-gridlines"><i/><i/><i/><i/><i/></div><svg viewBox="0 0 620 160" preserveAspectRatio="none" className="chart-svg"><defs><linearGradient id="area" x1="0" x2="0" y1="0" y2="1"><stop offset="0%" stopColor="#6485f5" stopOpacity=".22"/><stop offset="100%" stopColor="#6485f5" stopOpacity="0"/></linearGradient></defs><path d="M0 104 C25 98 32 88 55 93 S95 114 120 88 S155 62 180 76 S220 96 245 72 S280 60 305 69 S345 92 370 64 S405 52 430 65 S470 84 495 58 S535 48 560 61 S595 38 620 45 L620 160 L0 160Z" fill="url(#area)"/><path d="M0 104 C25 98 32 88 55 93 S95 114 120 88 S155 62 180 76 S220 96 245 72 S280 60 305 69 S345 92 370 64 S405 52 430 65 S470 84 495 58 S535 48 560 61 S595 38 620 45" fill="none" stroke="#6485f5" strokeWidth="2.5" vectorEffect="non-scaling-stroke"/></svg><div className="chart-x"><span>00:00</span><span>04:00</span><span>08:00</span><span>12:00</span><span>16:00</span><span>20:00</span><span>Now</span></div></div></div>
                  <div className="resource-legend"><span><i className="legend-blue" />CPU <b>32%</b></span><span><i className="legend-violet" />Memory <b>64%</b></span><span><i className="legend-green" />Disk <b>48%</b></span></div>
                </div>
              </section>
              <section className="panel quick-panel">
                <div className="panel-header"><div><h2>{t.quick}</h2><p>Jump straight into your workflow</p></div></div>
                <div className="quick-actions">
                  <QuickAction icon="terminal" title="New terminal" desc="Connect to a host" onClick={() => setSection("terminal")} />
                  <QuickAction icon="folder" title="Browse files" desc="Open SFTP manager" onClick={() => setSection("files")} />
                  <QuickAction icon="database" title="Database client" desc="Run a SQL query" onClick={() => setSection("databases")} />
                  <QuickAction icon="command" title="Connect an agent" desc="Configure MCP access" onClick={() => setSection("agents")} />
                </div>
              </section>
            </div>
          </> : section === "hosts" ? <section className="panel host-manager">
            <div className="panel-header"><div><h2>Saved hosts</h2><p>Host credentials are encrypted by the API and never returned to the browser.</p></div><button className="button button-primary" onClick={() => { setHostError(""); setShowAddHost(true); }}><Icon name="plus" size={15} /> Add host</button></div>
            {savedHosts?.length ? savedHosts.map((host) => <div className="host-row manager-row" key={host.id ?? host.name}>
              <div className="host-identity"><div className="host-icon blue"><Icon name="server" size={17} /></div><div><b>{host.name}</b><small>{host.username}@{host.address}</small></div></div>
              <span className="status online"><i />Saved</span><span className="auth-type">{host.auth_type?.replace("_", " ")}</span><span className="auth-type">SSH · {host.port}</span>
            </div>) : <div className="empty-state">No saved hosts yet. Add your first SSH host to get started.</div>}
          </section> : <section className="panel module-placeholder">
            <div className="module-icon"><Icon name={navigation.flatMap((g) => g.items).find((i) => i.id === section)?.icon ?? "settings"} size={24} /></div>
            <h2>{sectionTitle}</h2>
            <p>This module is included in the Momken Terminal roadmap. The dashboard shell is ready; the secure service integration is being implemented next.</p>
            <button className="button button-primary" onClick={() => setSection("overview")}>Back to overview <Icon name="arrow" size={15} /></button>
          </section>}
          <footer className="page-footer"><span>Momken Terminal <b>v0.1.0</b></span><span><i className="live-pulse" /> All systems operational</span><span>© 2026 Momken</span></footer>
        </div>
      </main>
      {showAddHost && <div className="modal-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) setShowAddHost(false); }}>
        <section className="host-modal" role="dialog" aria-modal="true" aria-labelledby="host-modal-title">
          <div className="modal-heading"><div><h2 id="host-modal-title">Add SSH host</h2><p>Credentials are encrypted before they are stored.</p></div><button className="icon-button" type="button" aria-label="Close" onClick={() => setShowAddHost(false)}>×</button></div>
          <form onSubmit={saveHost}>
            <div className="form-grid">
              <label>Host name<input name="name" placeholder="production-api-01" required maxLength={80} /></label>
              <label>Hostname / IP<input name="hostname" placeholder="server.example.com" required maxLength={255} /></label>
              <label>SSH port<input name="port" type="number" min="1" max="65535" defaultValue="22" required /></label>
              <label>Username<input name="username" placeholder="ubuntu" required maxLength={80} /></label>
              <label className="form-wide">Authentication<select value={authType} onChange={(event) => setAuthType(event.target.value)}><option value="password">Password</option><option value="private_key">Private key</option><option value="agent">SSH agent (server-side)</option></select></label>
              {authType !== "agent" && <label className="form-wide">{authType === "private_key" ? "Private key" : "Password"}<textarea name="credential" placeholder={authType === "private_key" ? "-----BEGIN OPENSSH PRIVATE KEY-----" : "SSH password"} required rows={authType === "private_key" ? 5 : 2} /></label>}
              <label className="form-wide">Notes <textarea name="notes" placeholder="Optional notes for this host" rows={2} /></label>
            </div>
            {hostError && <div className="form-error">{hostError}</div>}
            <div className="modal-actions"><button type="button" className="button button-outline" onClick={() => setShowAddHost(false)}>Cancel</button><button type="submit" className="button button-primary" disabled={savingHost}>{savingHost ? "Saving…" : "Save host"}</button></div>
          </form>
        </section>
      </div>}
    </div>
  );
}

function Metric({ icon, label, value, change, trend, detail }: { icon: IconName; label: string; value: string; change: string; trend: string; detail: string }) {
  return <div className="metric-card"><div className="metric-top"><span>{label}</span><div className="metric-icon"><Icon name={icon} size={17} /></div></div><div className="metric-value">{value}</div><div className="metric-bottom"><span className={`metric-change ${trend}`}>{change}</span><span>{detail}</span></div></div>;
}
function Usage({ value }: { value: number }) {
  return <div className="usage-cell"><div className="usage-track"><i style={{ width: value + "%" }} /></div><span>{value}%</span></div>;
}
function Activity({ icon, color, title, desc, time }: { icon: IconName; color: string; title: string; desc: string; time: string }) {
  return <div className="activity-item"><div className={`activity-icon ${color}`}><Icon name={icon} size={16} /></div><div className="activity-copy"><b>{title}</b><small>{desc}</small></div><time>{time}</time></div>;
}
function QuickAction({ icon, title, desc, onClick }: { icon: IconName; title: string; desc: string; onClick: () => void }) {
  return <button className="quick-action" onClick={onClick}><div className="quick-icon"><Icon name={icon} size={18} /></div><div><b>{title}</b><small>{desc}</small></div><Icon name="arrow" size={15} /></button>;
}
