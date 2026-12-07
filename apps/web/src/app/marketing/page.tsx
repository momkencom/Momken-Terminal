import type { Metadata } from "next";
import { Suspense } from "react";
import { resolveMarketingLocale, type MarketingSearchParams } from "@/lib/marketing-locale";
import Link from "next/link";
import {
  Activity, ArrowDown, ArrowLeft, ArrowUpRight, Bot, Check, ChevronDown,
  Command, Folder, GitBranch, KeyRound, LockKeyhole, Network, Radio,
  Server, ShieldCheck, Terminal, Workflow,
} from "lucide-react";

export const metadata: Metadata = {
  title: "Momken Terminal — Your infrastructure, within reach",
  description: "A self-hosted workspace for secure remote devices, SSH terminals, SFTP files, and AI agents through MCP.",
  alternates: { canonical: "/marketing" },
  openGraph: { title: "Momken Terminal", description: "One workspace for your devices, terminal, files, and AI agents.", type: "website" },
};

const contentByLocale = {
  en: {
    eyebrow: "YOUR INFRASTRUCTURE. YOUR RULES.",
    title: "Every server,",
    accent: "one clear view.",
    intro: "A self-hosted workspace to connect your devices, work in a real terminal, move files, and give AI agents carefully scoped access.",
    start: "Get started", explore: "Explore the workspace", login: "Sign in",
    note: ["Self-hosted", "Agent + SSH", "MCP ready"],
    nav: ["Platform", "How it works", "Security", "FAQ"],
    platform: "A better way to operate",
    platformText: "The tools you need to work on remote infrastructure, brought together without hiding the details.",
    how: "One device. Two ways in.",
    howText: "Connect an outbound Agent for a simple, secure path. Keep SSH as a capable fallback. Both channels belong to one device identity.",
    security: "Control stays with you.",
    securityText: "Your infrastructure is yours. Momken Terminal is designed around explicit trust, personal ownership, and bounded operations.",
    mcp: "Bring your AI tools closer to the machine.",
    mcpText: "Connect an MCP-compatible assistant to discover devices and perform approved operations through the same policy boundary.",
    faq: "Questions, answered.",
    cta: "Make remote work feel local.",
    ctaText: "Bring your devices, terminal, files, and AI workflows into one focused workspace.",
    create: "Create your account", footer: "A personal infrastructure workspace.",
    features: [
      ["Devices", "One inventory for Agent and SSH connections, with clear channel health and device capabilities.", Server],
      ["Terminal", "Interactive remote sessions with tabs, reconnect, session history, and port forwarding.", Terminal],
      ["Files", "Browse remote directories, transfer files, and edit text with version checks and backups.", Folder],
      ["AI agents & MCP", "Connect AI clients with scoped tools, device grants, policies, and approvals.", Bot],
      ["Monitoring", "See device health, resource usage, Docker services, processes, and alerts.", Activity],
      ["Keys & trust", "Manage encrypted SSH keys and verify host identity before connecting.", KeyRound],
    ] as const,
    steps: [
      ["01", "Connect a device", "Enroll the outbound Agent with a short-lived code, or add a trusted SSH connection."],
      ["02", "Choose the right channel", "Agent is preferred when it can do the job. SSH can take over when it cannot."],
      ["03", "Work with confidence", "Open a terminal, manage files, inspect health, or let an AI agent help within your rules."],
    ],
    safeguards: ["Strict SSH host-key verification", "Encrypted credentials and private keys", "Per-user device ownership", "Scoped MCP tools and explicit approvals", "Bounded operations and auditable outcomes"],
    faqs: [
      ["Is Momken Terminal self-hosted?", "Yes. You run the web application, API, and PostgreSQL in infrastructure you control."],
      ["Do Agent and SSH create separate devices?", "No. They are two connection channels for the same device identity. Agent is preferred; SSH is the alternate channel."],
      ["Can an AI assistant run commands on my servers?", "MCP tools are scoped to your devices and permissions. Sensitive operations can require your explicit approval."],
      ["Does it support Arabic?", "Yes. The product is designed for Arabic and English, including RTL and LTR layouts."],
      ["Is this a team workspace?", "Momken Terminal is currently designed for individual account ownership. Organizations and shared workspaces are not part of this release."],
    ],
  },
  ar: {
    eyebrow: "بنيتك التحتية. وقواعدك أنت.",
    title: "كل خوادمك،",
    accent: "في مساحة واحدة.",
    intro: "مساحة عمل تستضيفها بنفسك لربط أجهزتك، واستخدام طرفية حقيقية، وإدارة الملفات، ومنح وكلاء الذكاء الاصطناعي صلاحيات محددة.",
    start: "ابدأ الآن", explore: "اكتشف مساحة العمل", login: "تسجيل الدخول",
    note: ["استضافة ذاتية", "Agent وSSH", "جاهز لـ MCP"],
    nav: ["المنصة", "كيف يعمل", "الأمان", "الأسئلة الشائعة"],
    platform: "طريقة أوضح لإدارة بنيتك التحتية",
    platformText: "الأدوات التي تحتاجها للعمل على الخوادم البعيدة، في مكان واحد دون إخفاء التفاصيل المهمة.",
    how: "جهاز واحد. طريقتان للاتصال.",
    howText: "اربط Agent باتصال صادر بسيط وآمن، واحتفظ بـ SSH كمسار بديل متكامل. القناتان تتبعان هوية الجهاز نفسها.",
    security: "التحكم يبقى بيدك.",
    securityText: "بنيتك التحتية ملكك. صُمّم Momken Terminal حول الثقة الصريحة والملكية الفردية والعمليات محدودة الصلاحيات.",
    mcp: "قرّب وكلاء الذكاء الاصطناعي من أجهزتك.",
    mcpText: "اربط مساعداً يدعم MCP لاستكشاف أجهزتك وتنفيذ العمليات المسموح بها ضمن حدود السياسات نفسها.",
    faq: "إجابات عن الأسئلة الشائعة.",
    cta: "اجعل العمل عن بُعد أقرب.",
    ctaText: "اجمع أجهزتك والطرفية والملفات وسير عمل الذكاء الاصطناعي في مساحة عمل واحدة.",
    create: "أنشئ حسابك", footer: "مساحة عمل شخصية لإدارة البنية التحتية.",
    features: [
      ["الأجهزة", "قائمة موحدة لاتصالات Agent وSSH، مع حالة واضحة للقنوات وإمكانات كل جهاز.", Server],
      ["الطرفية", "جلسات تفاعلية عن بُعد مع تبويبات وإعادة اتصال وسجل الجلسات وتحويل المنافذ.", Terminal],
      ["الملفات", "تصفح المجلدات البعيدة ونقل الملفات وتحرير النصوص مع التحقق من الإصدارات والنسخ الاحتياطية.", Folder],
      ["وكلاء الذكاء الاصطناعي وMCP", "اربط عملاء الذكاء الاصطناعي بأدوات محددة وصلاحيات للأجهزة وسياسات وموافقات.", Bot],
      ["المراقبة", "تابع حالة الأجهزة واستهلاك الموارد وخدمات Docker والعمليات والتنبيهات.", Activity],
      ["المفاتيح والثقة", "أدر مفاتيح SSH المشفرة وتحقق من هوية الخادم قبل الاتصال.", KeyRound],
    ] as const,
    steps: [
      ["٠١", "اربط جهازاً", "سجّل Agent باستخدام رمز مؤقت، أو أضف اتصال SSH موثوقاً."],
      ["٠٢", "استخدم قناة الاتصال المناسبة", "تُفضّل قناة Agent عندما تدعم العملية، ويُستخدم SSH عند الحاجة."],
      ["٠٣", "أنجز عملك بثقة", "افتح الطرفية، وأدر الملفات، وافحص الحالة، أو دع وكيل الذكاء الاصطناعي يساعدك ضمن قواعدك."],
    ],
    safeguards: ["التحقق الصارم من مفاتيح مضيف SSH", "تشفير بيانات الاعتماد والمفاتيح الخاصة", "ملكية الأجهزة لكل مستخدم", "أدوات MCP محددة النطاق وموافقات صريحة", "عمليات محدودة ونتائج قابلة للتدقيق"],
    faqs: [
      ["هل Momken Terminal مستضاف ذاتياً؟", "نعم. تشغّل تطبيق الويب وواجهة API وقاعدة PostgreSQL على البنية التحتية التي تتحكم بها."],
      ["هل ينشئ Agent وSSH جهازين منفصلين؟", "لا. هما قناتا اتصال لهوية الجهاز نفسها. تُفضّل قناة Agent ويكون SSH بديلاً عند الحاجة."],
      ["هل يستطيع مساعد الذكاء الاصطناعي تنفيذ أوامر على خوادمي؟", "تُقيّد أدوات MCP بالأجهزة والصلاحيات الممنوحة لك، ويمكن أن تتطلب العمليات الحساسة موافقتك الصريحة."],
      ["هل يدعم اللغة العربية؟", "نعم. صُمم المنتج للعربية والإنجليزية مع دعم اتجاهي RTL وLTR."],
      ["هل هو مساحة عمل للفرق؟", "Momken Terminal مصمم حالياً لملكية الحساب الفردي. المؤسسات ومساحات العمل المشتركة ليست ضمن هذا الإصدار."],
    ],
  },
} as const;

function Brand() {
  return <Link href="/marketing" aria-label="Momken Terminal" className="flex items-center gap-3">
    <span className="grid size-10 place-items-center rounded-xl bg-[#b8f36b] text-[#111a12]"><Terminal size={21} strokeWidth={2.5} /></span>
    <span className="leading-tight"><span className="block text-[15px] font-bold tracking-[-.04em] text-white">momken</span><span className="block text-[11px] font-medium tracking-[.19em] text-white/55">TERMINAL</span></span>
  </Link>;
}

function ProductPreview({ ar }: { ar: boolean }) {
  const nav = [[Server, ar ? "الأجهزة" : "Devices"], [Terminal, ar ? "الطرفية" : "Terminal"], [Folder, ar ? "الملفات" : "Files"], [Bot, "AI / MCP"]] as const;
  const stats = [[ar ? "الأجهزة" : "Devices", "08", ar ? "مسجلة" : "registered"], [ar ? "متصلة" : "Online", "06", ar ? "قنوات نشطة" : "active channels"], [ar ? "جلسات الطرفية" : "Terminal sessions", "03", ar ? "مفتوحة" : "open now"], [ar ? "عمليات MCP" : "MCP operations", "12", ar ? "هذا الأسبوع" : "this week"]];
  return <div className="relative mx-auto w-full max-w-[650px]">
    <div className="absolute -inset-8 rounded-[40px] bg-[#b8f36b]/[.08] blur-3xl" />
    <div className="relative overflow-hidden rounded-2xl border border-white/15 bg-[#111a1b] shadow-[0_32px_100px_rgba(0,0,0,.48)]">
      <div className="flex items-center justify-between border-b border-white/10 bg-white/[.035] px-4 py-3">
        <div className="flex gap-2"><i className="size-2.5 rounded-full bg-[#f47d71]" /><i className="size-2.5 rounded-full bg-[#e9c46a]" /><i className="size-2.5 rounded-full bg-[#a8d977]" /></div>
        <span className="font-mono text-[10px] tracking-wide text-white/45">MOMKEN / TERMINAL</span>
        <span className="flex items-center gap-1.5 text-[10px] text-[#b8f36b]"><i className="size-1.5 rounded-full bg-[#b8f36b]" />{ar ? "معاينة" : "DEMO VIEW"}</span>
      </div>
      <div className="grid grid-cols-[122px_1fr] sm:grid-cols-[176px_1fr]">
        <aside className="border-e border-white/10 bg-black/10 p-3 sm:p-4">
          <div className="mb-5 flex items-center gap-2 text-[10px] font-semibold text-white/45"><Command size={12} /> WORKSPACE</div>
          {nav.map(([Icon, label], i) => <div key={label} className={"mb-1 flex items-center gap-2 rounded-lg px-2 py-2 text-[10px] sm:text-[11px] " + (i === 0 ? "bg-[#b8f36b]/10 text-[#c9f99a]" : "text-white/50")}><Icon size={13} />{label}</div>)}
          <div className="mt-7 border-t border-white/10 pt-4"><div className="mb-3 text-[9px] uppercase tracking-[.16em] text-white/30">{ar ? "أجهزتك" : "YOUR DEVICES"}</div><div className="mb-3 flex items-center gap-2 text-[10px] text-white/70"><i className="size-1.5 rounded-full bg-[#b8f36b]" /> example-node-01</div><div className="flex items-center gap-2 text-[10px] text-white/50"><i className="size-1.5 rounded-full bg-[#e9c46a]" /> staging-box</div></div>
        </aside>
        <div className="min-w-0 p-3 sm:p-6">
          <div className="mb-5 flex items-start justify-between gap-2"><div><div className="text-[10px] text-white/35">{ar ? "مساحة العمل / الأجهزة" : "WORKSPACE / DEVICES"}</div><div className="mt-1 text-base font-semibold text-white">{ar ? "نظرة عامة" : "Overview"}</div></div><span className="rounded-md border border-[#b8f36b]/20 bg-[#b8f36b]/10 px-2 py-1 text-[9px] text-[#c9f99a]">AGENT + SSH</span></div>
          <div className="grid grid-cols-2 gap-2 sm:gap-3">{stats.map(([label, value, sub]) => <div key={label} className="rounded-xl border border-white/10 bg-white/[.035] p-3"><div className="text-[9px] text-white/40">{label}</div><div className="mt-1 text-xl font-semibold text-white">{value}</div><div className="text-[9px] text-white/35">{sub}</div></div>)}</div>
          <div className="mt-4 rounded-xl border border-white/10 bg-[#0a1112] p-3 sm:p-4">
            <div className="mb-3 flex items-center justify-between"><span className="text-[10px] text-white/55">{ar ? "معاينة طرفية" : "TERMINAL PREVIEW"}</span><span className="text-[9px] text-[#b8f36b]">SSH · EXAMPLE</span></div>
            <div className="space-y-2 font-mono text-[9px] leading-relaxed sm:text-[11px]"><div className="text-white/40">root@example-node-01 <span className="text-[#b8f36b]">~</span></div><div><span className="text-[#b8f36b]">$</span> <span className="text-white/85">uptime</span></div><div className="text-white/55">06:42:11 up 18 days, 4:23, 2 users</div><div><span className="text-[#b8f36b]">$</span> <span className="text-white/85">docker ps --format &quot;table NAMES&quot;</span></div><div className="text-white/55">api · web · postgres · worker</div><div className="flex items-center gap-2 text-[#b8f36b]">$ <i className="h-3 w-[6px] animate-pulse bg-[#b8f36b]" /></div></div>
          </div>
          <div className="mt-3 flex items-center gap-2 text-[9px] text-white/35"><ShieldCheck size={12} className="text-[#b8f36b]" />{ar ? "بيانات تجريبية · معاينة توضيحية للواجهة" : "SAMPLE DATA · ILLUSTRATIVE INTERFACE"}</div>
        </div>
      </div>
    </div>
    <div className="absolute -bottom-5 -left-3 hidden items-center gap-2 rounded-xl border border-white/10 bg-[#1b2828] px-4 py-3 shadow-xl sm:flex"><span className="grid size-8 place-items-center rounded-lg bg-[#b8f36b]/10 text-[#b8f36b]"><Radio size={16} /></span><span><b className="block text-[10px] text-white">Sample device</b><small className="text-[9px] text-white/40">example-node-01</small></span></div>
  </div>;
}

async function MarketingContent({ searchParams }: { searchParams: MarketingSearchParams }) {
  const locale = await resolveMarketingLocale(searchParams);
  const ar = locale === "ar";
  const t = contentByLocale[locale];
  return <main dir={ar ? "rtl" : "ltr"} lang={locale} className="min-h-screen overflow-hidden bg-[#101818] text-white selection:bg-[#b8f36b]/30">
    <div aria-hidden="true" className="pointer-events-none fixed inset-0 opacity-[.12]" style={{ backgroundImage: "linear-gradient(rgba(255,255,255,.045) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,.045) 1px, transparent 1px)", backgroundSize: "48px 48px", maskImage: "linear-gradient(to bottom, black, transparent 75%)" }} />
    <header className="relative z-20 border-b border-white/[.08]"><div className="mx-auto flex h-[76px] max-w-7xl items-center justify-between px-5 sm:px-8">
      <Brand />
      <nav className="hidden items-center gap-8 md:flex" aria-label="Main navigation"><a href="#platform" className="text-sm text-white/60 hover:text-white">{t.nav[0]}</a><a href="#how" className="text-sm text-white/60 hover:text-white">{t.nav[1]}</a><a href="#security" className="text-sm text-white/60 hover:text-white">{t.nav[2]}</a><a href="#faq" className="text-sm text-white/60 hover:text-white">{t.nav[3]}</a></nav>
      <div className="flex items-center gap-2 sm:gap-4"><Link href={"/marketing?lang=" + (ar ? "en" : "ar")} className="rounded-lg px-2 py-2 text-xs font-semibold text-white/65 hover:bg-white/5 hover:text-white">{ar ? "EN" : "عربي"}</Link><Link href="/login" className="hidden text-sm font-medium text-white/70 hover:text-white sm:inline-flex">{t.login}</Link><Link href="/register" className="inline-flex items-center gap-2 rounded-lg bg-[#b8f36b] px-4 py-2.5 text-xs font-bold text-[#142014] hover:bg-[#c9f99a]">{t.start}{ar ? <ArrowLeft size={14} /> : <ArrowUpRight size={14} />}</Link></div>
    </div></header>

    <section className="relative z-10 mx-auto grid max-w-7xl items-center gap-14 px-5 pb-24 pt-16 sm:px-8 sm:pt-24 lg:grid-cols-[.92fr_1.08fr] lg:gap-10 lg:pb-32 lg:pt-28">
      <div><div className="mb-7 inline-flex items-center gap-2 rounded-full border border-[#b8f36b]/20 bg-[#b8f36b]/[.07] px-3 py-1.5 text-[10px] font-semibold tracking-[.16em] text-[#c9f99a]"><i className="size-1.5 rounded-full bg-[#b8f36b]" />{t.eyebrow}</div>
        <h1 className="max-w-xl text-[clamp(2.8rem,6vw,5.4rem)] font-semibold leading-[1.04] tracking-[-.065em] text-white">{t.title}<span className="block text-[#b8f36b]">{t.accent}</span></h1>
        <p className="mt-7 max-w-lg text-base leading-8 text-white/58 sm:text-lg">{t.intro}</p>
        <div className="mt-9 flex flex-wrap items-center gap-3"><Link href="/register" className="inline-flex items-center gap-3 rounded-xl bg-[#b8f36b] px-5 py-3.5 text-sm font-bold text-[#142014] shadow-[0_8px_35px_rgba(184,243,107,.12)] hover:-translate-y-0.5 hover:bg-[#c9f99a]">{t.start}{ar ? <ArrowLeft size={16} /> : <ArrowUpRight size={16} />}</Link><a href="#platform" className="inline-flex items-center gap-2 rounded-xl border border-white/15 px-5 py-3.5 text-sm font-semibold text-white/80 hover:border-white/30 hover:bg-white/5">{t.explore}<ArrowDown size={15} /></a></div>
        <div className="mt-8 flex flex-wrap items-center gap-x-5 gap-y-2 text-[11px] text-white/35"><span className="flex items-center gap-2"><LockKeyhole size={13} />{t.note[0]}</span><span className="flex items-center gap-2"><Network size={13} />{t.note[1]}</span><span className="flex items-center gap-2"><Bot size={13} />{t.note[2]}</span></div>
      </div><ProductPreview ar={ar} />
    </section>

    <section id="platform" className="relative z-10 border-y border-white/[.08] bg-[#152020] py-24 sm:py-28"><div className="mx-auto max-w-7xl px-5 sm:px-8">
      <div className="mb-12 max-w-2xl"><div className="mb-4 text-[10px] font-bold tracking-[.2em] text-[#b8f36b]">01 / PLATFORM</div><h2 className="text-3xl font-semibold tracking-[-.045em] sm:text-5xl">{t.platform}</h2><p className="mt-5 text-base leading-8 text-white/50">{t.platformText}</p></div>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">{t.features.map(([title, description, Icon], i) => <article key={title} className="group rounded-2xl border border-white/[.09] bg-[#101818] p-6 transition duration-300 hover:-translate-y-1 hover:border-[#b8f36b]/30"><div className="mb-8 flex items-center justify-between"><span className="grid size-11 place-items-center rounded-xl border border-[#b8f36b]/20 bg-[#b8f36b]/[.08] text-[#b8f36b]"><Icon size={19} /></span><span className="font-mono text-xs text-white/20">0{i + 1}</span></div><h3 className="text-lg font-semibold">{title}</h3><p className="mt-3 text-sm leading-7 text-white/48">{description}</p><div className="mt-6 h-px w-10 bg-[#b8f36b]/45 transition-all group-hover:w-16" /></article>)}</div>
    </div></section>

    <section id="how" className="relative z-10 py-24 sm:py-28"><div className="mx-auto grid max-w-7xl gap-14 px-5 sm:px-8 lg:grid-cols-[.8fr_1.2fr] lg:gap-20">
      <div><div className="mb-4 text-[10px] font-bold tracking-[.2em] text-[#b8f36b]">02 / CONNECTION</div><h2 className="text-3xl font-semibold leading-tight tracking-[-.045em] sm:text-5xl">{t.how}</h2><p className="mt-5 text-base leading-8 text-white/50">{t.howText}</p><div className="mt-8 flex items-center gap-3 text-xs text-white/45"><GitBranch size={15} className="text-[#b8f36b]" />{ar ? "قناة مرنة مع هوية موحدة للجهاز" : "Flexible channels. One device identity."}</div></div>
      <div className="space-y-3">{t.steps.map(([num, title, body]) => <div key={num} className="grid grid-cols-[54px_1fr] gap-4 rounded-2xl border border-white/10 bg-white/[.025] p-5 sm:grid-cols-[70px_1fr] sm:p-7"><div className="font-mono text-xl font-semibold text-[#b8f36b]/75">{num}</div><div><h3 className="text-base font-semibold sm:text-lg">{title}</h3><p className="mt-2 text-sm leading-7 text-white/48">{body}</p></div></div>)}</div>
    </div></section>

    <section id="security" className="relative z-10 border-y border-white/[.08] bg-[#152020] py-24 sm:py-28"><div className="mx-auto grid max-w-7xl items-center gap-14 px-5 sm:px-8 lg:grid-cols-2">
      <div><div className="mb-4 text-[10px] font-bold tracking-[.2em] text-[#b8f36b]">03 / TRUST BY DESIGN</div><h2 className="max-w-lg text-3xl font-semibold leading-tight tracking-[-.045em] sm:text-5xl">{t.security}</h2><p className="mt-5 max-w-lg text-base leading-8 text-white/50">{t.securityText}</p><div className="mt-8 inline-flex items-center gap-2 rounded-lg border border-[#b8f36b]/20 bg-[#b8f36b]/[.07] px-3 py-2 text-xs text-[#c9f99a]"><ShieldCheck size={15} />{ar ? "الأمان جزء من طريقة العمل" : "Security is part of the workflow"}</div></div>
      <div className="rounded-2xl border border-white/10 bg-[#101818] p-6 sm:p-8"><div className="mb-6 flex items-center gap-3"><span className="grid size-10 place-items-center rounded-xl bg-[#b8f36b]/10 text-[#b8f36b]"><ShieldCheck size={20} /></span><div><div className="text-sm font-semibold">{ar ? "ضوابط الوصول" : "Access safeguards"}</div><div className="mt-1 text-[10px] text-white/35">{ar ? "حماية متعددة الطبقات" : "Multiple layers of protection"}</div></div></div><ul className="space-y-4">{t.safeguards.map((item) => <li key={item} className="flex items-start gap-3 text-sm text-white/65"><span className="mt-0.5 grid size-5 shrink-0 place-items-center rounded-full bg-[#b8f36b]/10 text-[#b8f36b]"><Check size={12} /></span>{item}</li>)}</ul></div>
    </div></section>

    <section className="relative z-10 py-24 sm:py-28"><div className="mx-auto grid max-w-7xl items-center gap-12 px-5 sm:px-8 lg:grid-cols-[1fr_.9fr]">
      <div><div className="mb-4 text-[10px] font-bold tracking-[.2em] text-[#b8f36b]">04 / MCP CONNECTIVITY</div><h2 className="max-w-xl text-3xl font-semibold leading-tight tracking-[-.045em] sm:text-5xl">{t.mcp}</h2><p className="mt-5 max-w-xl text-base leading-8 text-white/50">{t.mcpText}</p><div className="mt-7 flex flex-wrap gap-2">{["MCP", "Read / Write scopes", "Device grants", "Approvals"].map(tag => <span key={tag} className="rounded-full border border-white/10 px-3 py-1.5 text-[10px] text-white/50">{tag}</span>)}</div></div>
      <div className="overflow-hidden rounded-2xl border border-white/10 bg-[#0b1212] shadow-2xl"><div className="flex items-center justify-between border-b border-white/10 px-4 py-3"><div className="flex items-center gap-2 text-xs text-white/65"><Workflow size={14} className="text-[#b8f36b]" /> MCP connection</div><span className="rounded bg-white/[.06] px-2 py-1 font-mono text-[9px] text-white/40">STREAMABLE HTTP</span></div><div className="p-5 font-mono text-xs leading-7 sm:p-7"><div className="text-white/35">{"// Connect your MCP client"}</div><div className="mt-3 text-[#b8f36b]">{"{"}</div><div className="ps-4 text-white/75"><span className="text-[#b8f36b]">&quot;server&quot;</span>: &quot;Momken Terminal&quot;,</div><div className="ps-4 text-white/75"><span className="text-[#b8f36b]">&quot;transport&quot;</span>: &quot;streamable-http&quot;,</div><div className="ps-4 break-all text-white/75"><span className="text-[#b8f36b]">&quot;endpoint&quot;</span>: &quot;https://your-host/mcp&quot;</div><div className="text-[#b8f36b]">{"}"}</div><div className="mt-5 flex items-center gap-2 border-t border-white/10 pt-4 text-[10px] text-white/40"><LockKeyhole size={12} className="text-[#b8f36b]" />{ar ? "الرابط توضيحي — استخدم نطاق خادمك" : "Illustrative endpoint — use your own host domain"}</div></div></div>
    </div></section>

    <section id="faq" className="relative z-10 border-t border-white/[.08] bg-[#152020] py-24 sm:py-28"><div className="mx-auto grid max-w-7xl gap-12 px-5 sm:px-8 lg:grid-cols-[.7fr_1.3fr]"><div><div className="mb-4 text-[10px] font-bold tracking-[.2em] text-[#b8f36b]">05 / FAQ</div><h2 className="text-3xl font-semibold tracking-[-.045em] sm:text-5xl">{t.faq}</h2></div><div className="divide-y divide-white/10 border-y border-white/10">{t.faqs.map(([q, a], i) => <details key={q} className="group py-5" open={i === 0}><summary className="flex cursor-pointer list-none items-center justify-between gap-5 text-sm font-semibold text-white/85 marker:hidden [&::-webkit-details-marker]:hidden"><span>{q}</span><ChevronDown size={17} className="shrink-0 text-[#b8f36b] transition group-open:rotate-180" /></summary><p className="max-w-2xl pt-4 text-sm leading-7 text-white/48">{a}</p></details>)}</div></div></section>

    <section className="relative z-10 px-5 py-20 sm:px-8 sm:py-28"><div className="relative mx-auto max-w-7xl overflow-hidden rounded-[28px] border border-[#b8f36b]/20 bg-[#b8f36b] px-7 py-12 text-[#142014] sm:px-14 sm:py-16"><div className="pointer-events-none absolute -end-20 -top-36 size-96 rounded-full border border-[#142014]/10" /><div className="pointer-events-none absolute -end-4 -top-20 size-64 rounded-full border border-[#142014]/10" /><div className="relative max-w-2xl"><div className="mb-4 text-[10px] font-bold tracking-[.2em] text-[#233b1b]/60">MOMKEN TERMINAL</div><h2 className="text-3xl font-semibold leading-tight tracking-[-.05em] sm:text-5xl">{t.cta}</h2><p className="mt-4 max-w-xl text-sm leading-7 text-[#233b1b]/70 sm:text-base">{t.ctaText}</p><div className="mt-8 flex flex-wrap gap-3"><Link href="/register" className="inline-flex items-center gap-2 rounded-xl bg-[#142014] px-5 py-3.5 text-sm font-bold text-white hover:bg-[#263a25]">{t.create}{ar ? <ArrowLeft size={15} /> : <ArrowUpRight size={15} />}</Link><Link href="/login" className="inline-flex items-center rounded-xl border border-[#142014]/20 px-5 py-3.5 text-sm font-semibold text-[#142014] hover:bg-[#142014]/5">{t.login}</Link></div></div></div></section>

    <footer className="relative z-10 border-t border-white/[.08]"><div className="mx-auto flex max-w-7xl flex-col items-start justify-between gap-5 px-5 py-8 sm:flex-row sm:items-center sm:px-8"><Brand /><p className="text-xs text-white/35">{t.footer} · © {new Date().getFullYear()} Momken</p><div className="flex gap-5 text-xs text-white/45"><Link href="/login" className="hover:text-white">{t.login}</Link><Link href="/register" className="hover:text-white">{t.create}</Link></div></div></footer>
  </main>;
}


export default function MarketingPage({ searchParams }: { searchParams: MarketingSearchParams }) {
  return (
    <Suspense
      fallback={
        <main dir="rtl" lang="ar" className="min-h-screen bg-[#101818] text-white" aria-busy="true">
          <div className="mx-auto max-w-7xl px-5 py-24 sm:px-8">
            <div className="h-8 w-40 animate-pulse rounded bg-white/10" />
            <div className="mt-8 h-16 max-w-xl animate-pulse rounded bg-white/10" />
            <div className="mt-4 h-5 max-w-lg animate-pulse rounded bg-white/5" />
          </div>
        </main>
      }
    >
      <MarketingContent searchParams={searchParams} />
    </Suspense>
  );
}
