package main

// indexHTML is the single-page chat window. Large type and high contrast
// for low-vision use; actions are shown as compact chips under each reply.
const indexHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Machine — Spicy Chat</title>
<style>
  :root {
    /* Graphite ramp — an instrument housing, not a tinted black. */
    --base:#101417; --panel:#181E22; --raised:#212A2F; --sunk:#0B0E10;
    --rule:#35424A; --rule-soft:#262F35;
    --text:#E8EEF1; --dim:#93A4AD;
    /* One signal colour. Red is reserved for stop and nothing else. */
    --signal:#E8A33D; --signal-dim:#8A6425;
    --stop:#E5484D;
    --r:3px;
  }
  * { box-sizing:border-box; }
  html { -webkit-text-size-adjust:100%; }
  body {
    margin:0; background:var(--base); color:var(--text);
    font:20px/1.55 "Inter","IBM Plex Sans","Source Sans 3",
         system-ui,-apple-system,"Segoe UI",sans-serif;
    font-feature-settings:"tnum" 1;
  }
  :focus-visible { outline:2px solid var(--signal); outline-offset:2px; }

  /* Instrument bar ------------------------------------------------ */
  header {
    display:flex; align-items:baseline; gap:16px;
    padding:16px 24px; background:var(--panel);
    border-bottom:1px solid var(--rule);
  }
  header h1 { font-size:24px; font-weight:600; margin:0; letter-spacing:-0.01em; }
  header .sub { font-size:17px; color:var(--dim); }
  header .spacer { flex:1; }
  .mode {
    font-size:16px; color:var(--dim);
    border:1px solid var(--rule); border-radius:var(--r);
    padding:5px 10px; white-space:nowrap;
  }
  .mode.live { color:var(--signal); border-color:var(--signal-dim); }
  header a { color:var(--dim); font-size:17px; text-decoration:none;
             border-bottom:1px solid var(--rule); }
  header a:hover { color:var(--text); border-bottom-color:var(--signal); }

  /* Two-column shell: controls left, transcript right ------------ */
  #layout { display:flex; align-items:stretch; min-height:calc(100vh - 58px); }

  #side {
    width:360px; flex:0 0 360px;
    background:var(--panel); border-right:1px solid var(--rule);
    padding:22px 22px 24px;
    position:sticky; top:0; align-self:flex-start;
    height:calc(100vh - 58px);
    display:flex; flex-direction:column; gap:26px;
  }
  /* Start must never scroll out of reach; the game list takes the slack. */
  #side .sect.fixed, #side .legend.fixed { flex:0 0 auto; }
  #side .sect.grow { flex:1 1 auto; min-height:0; display:flex;
                     flex-direction:column; }
  /* The flex chain has to run all the way down or the list overflows the
     rail and the legend lands on top of it: .sect.grow -> .tabpane -> the
     list. Every link needs min-height:0, which is what lets a flex child
     shrink below its content and scroll instead of growing. */
  .tabpane { flex:1 1 auto; min-height:0; display:flex; flex-direction:column; }
  #side .sect.grow #games, #side .sect.grow #patterns {
    overflow-y:auto; flex:1 1 auto; min-height:0;
  }

  /* Game / Patterns tabs. Morris asked for real tabs, switchable at any
     time, rather than one list replacing the other when a session starts. */
  #tabs { display:flex; gap:1px; background:var(--rule-soft);
          border:1px solid var(--rule-soft); border-radius:7px;
          overflow:hidden; margin-bottom:12px; flex:0 0 auto; }
  .tab { flex:1 1 0; background:var(--panel); border:0; color:var(--dim);
         font:inherit; font-size:18px; font-weight:600; padding:11px 6px;
         cursor:pointer; text-align:center; }
  .tab:hover { background:var(--raised); }
  .tab[aria-selected="true"] { background:var(--raised); color:var(--ink);
                               box-shadow:inset 0 -3px 0 var(--signal); }
  .tabpane[hidden] { display:none; }

  /* A pattern row is a game card with a chamber badge. */
  #patterns { display:grid; gap:1px; background:var(--rule-soft); }
  .pat { background:var(--panel); border-left:3px solid transparent;
         padding:13px 14px; cursor:pointer; }
  .pat:hover { background:var(--raised); }
  .pat.sel { background:var(--raised); border-left-color:var(--signal); }
  .pat .pt { font-size:19px; font-weight:600; }
  .pat .pd { font-size:15px; color:var(--dim); margin-top:5px;
             font-variant-numeric:tabular-nums; }
  .pat .pz { display:inline-block; margin-top:7px; font-size:13px;
             letter-spacing:.08em; text-transform:uppercase;
             padding:2px 7px; border-radius:4px; color:var(--bg);
             background:var(--dim); }
  .pat .pz.shell { background:#f0a848; }
  .pat .pz.insert { background:#8affc0; }
  .pathint { font-size:15px; color:var(--dim); margin:0 2px 11px;
             line-height:1.45; flex:0 0 auto; }
  #side h2 {
    font-size:17px; font-weight:600; color:var(--dim); margin:0 0 10px;
    padding-bottom:7px; border-bottom:1px solid var(--rule-soft);
  }

  #main { flex:1; min-width:0; padding:22px 28px 160px; }
  #empty { color:var(--dim); font-size:19px; padding:10px 0; max-width:68ch; }
  #chat, #status { max-width:68ch; }

  /* Setup --------------------------------------------------------- */
  #goalbar { display:flex; flex-direction:column; gap:10px; }
  input {
    font:inherit; font-size:20px; padding:13px 14px;
    border:1px solid var(--rule); border-radius:var(--r);
    background:var(--sunk); color:var(--text); width:100%;
  }
  input::placeholder { color:#6C7C85; }
  input:focus { border-color:var(--signal); }
  button {
    font:inherit; font-size:19px; font-weight:600; padding:13px 22px;
    border:1px solid var(--signal-dim); border-radius:var(--r);
    background:var(--signal); color:#17120A; cursor:pointer; white-space:nowrap;
  }
  button:hover { background:#F2B254; }
  button:disabled { background:var(--raised); color:var(--dim);
                    border-color:var(--rule); cursor:default; }
  .legend { font-size:16px; line-height:1.5; color:var(--dim); margin:0; }
  .legend b { color:var(--text); font-weight:600; }

  /* Game picker: a stacked list in the rail ------------------------ */
  #games { display:grid; gap:1px; background:var(--rule-soft);
           border:1px solid var(--rule-soft); border-radius:var(--r);
           overflow:hidden; }
  .game {
    font:inherit; text-align:left; cursor:pointer; width:100%;
    background:var(--panel); color:var(--text);
    border:0; border-left:4px solid transparent; border-radius:0;
    padding:13px 15px;
  }
  .game:hover { background:var(--raised); }
  .game.sel { background:var(--raised); border-left-color:var(--signal); }
  .game .gt { font-size:19px; font-weight:600; }
  .game .gb { font-size:16px; color:var(--dim); margin-top:3px; }
  .game .gc { font-size:15px; color:var(--dim); margin-top:6px; }
  .game.sel .gc { color:var(--signal); }

  /* Transcript ----------------------------------------------------- */
  #chat { padding:14px 24px 150px; }
  .turn { margin:22px 0; }
  .who { font-size:16px; color:var(--dim); margin-bottom:6px; }
  .bubble {
    padding:14px 18px; white-space:pre-wrap;
    border-radius:0 var(--r) var(--r) 0;
    border-left:4px solid var(--rule);
    background:var(--panel);
  }
  .machine .bubble { border-left-color:var(--signal); }
  .user .bubble { background:transparent; border-left-color:var(--rule);
                  color:var(--dim); }

  /* Actions: readouts, not confetti -------------------------------- */
  .actions { margin-top:10px; display:flex; flex-wrap:wrap; gap:6px; }
  .chip {
    font-size:16px; color:var(--dim);
    background:var(--sunk); border:1px solid var(--rule-soft);
    border-radius:var(--r); padding:5px 10px;
  }
  .chip.bad { border-color:var(--stop); color:#F5A3A5; }

  /* Planner / monitor ---------------------------------------------- */
  #status { padding:0 24px; display:none; }
  .plan {
    background:var(--panel); border:1px solid var(--rule-soft);
    border-left:4px solid var(--rule); border-radius:0 var(--r) var(--r) 0;
    padding:12px 16px; margin:12px 0; font-size:18px; color:var(--dim);
  }
  .plan b { color:var(--text); font-weight:600; }
  .watch {
    display:inline-block; font-size:16px; padding:4px 10px;
    border:1px solid var(--rule); border-radius:var(--r);
    margin-left:8px; color:var(--dim);
  }
  .watch.continue { }
  .watch.adapt    { border-color:var(--signal-dim); color:var(--signal); }
  .watch.replan   { border-color:var(--signal-dim); color:var(--signal);
                    border-style:dashed; }
  .watch.stop     { border-color:var(--stop); color:#F5A3A5; }

  .gamebanner {
    background:var(--panel); border:1px solid var(--rule-soft);
    border-left:4px solid var(--signal); border-radius:0 var(--r) var(--r) 0;
    padding:12px 16px; margin:12px 0; font-size:18px;
  }
  .gamebanner.planning { border-left-color:var(--dim); }

  .outcome {
    font-size:24px; font-weight:600; text-align:left;
    padding:16px 18px; margin:18px 0; border-radius:0 var(--r) var(--r) 0;
    background:var(--panel); border-left:4px solid var(--rule);
  }
  .outcome.won  { border-left-color:var(--signal); }
  .outcome.lost { border-left-color:var(--stop); }

  /* Composer -------------------------------------------------------- */
  #sendbar {
    position:fixed; bottom:0; left:360px; right:0; display:flex;
    padding:16px 28px; background:var(--panel);
    border-top:1px solid var(--rule);
  }
  #sendbar .inner { display:flex; gap:12px; max-width:68ch; width:100%; }
  .err { color:#F5A3A5; padding:12px 0; max-width:68ch; }

  @media (max-width:900px) {
    #layout { display:block; }
    #side { width:auto; flex:none; position:static; height:auto; display:block;
            border-right:0; border-bottom:1px solid var(--rule);
            padding:18px 16px 24px; }
    #side .sect { margin-bottom:22px; }
    #side .sect.grow #games { overflow:visible; }
    #main { padding:18px 16px 160px; }
    #sendbar { left:0; padding:14px 16px; }
    body { font-size:19px; }
    header { padding:14px 16px; }
  }
  @media (prefers-reduced-motion:reduce) { * { transition:none !important; } }
  /* Pump duty. Big, because it is read mid-session and at a glance. */
  .duty{
    margin:10px 0 2px; padding:10px 14px;
    border:1px solid var(--rule); border-left:3px solid var(--rule);
    background:var(--sunk); border-radius:var(--r);
    font-size:21px; line-height:1.3; color:var(--dim);
    font-variant-numeric:tabular-nums;
  }
  .duty b{ color:var(--text); font-size:25px; font-weight:600; }
  .duty .k{ display:block; font-size:15px; color:var(--dim); margin-bottom:3px; }
  .duty .sep{ color:var(--rule); margin:0 10px; }
  /* Drawing right now: the one place a colour is worth spending. */
  .duty.drawing{ border-left-color:var(--signal); }
  .duty.drawing b{ color:var(--signal); }
  /* Vacuum pressure. Same box and the same single glow colour as duty: one
     device, one colour, per the project's UI rule. Watching stays quiet;
     backing off and stopping take the signal, stopping at full weight. */
  .press{
    margin:10px 0 2px; padding:10px 14px;
    border:1px solid var(--rule); border-left:3px solid var(--rule);
    background:var(--sunk); border-radius:var(--r);
    font-size:21px; line-height:1.3; color:var(--dim);
    font-variant-numeric:tabular-nums;
  }
  .press b{ color:var(--text); font-size:25px; font-weight:600; }
  .press .k{ display:block; font-size:15px; color:var(--dim); margin-bottom:3px; }
  .press.backed_off{ border-left-color:var(--signal); }
  .press.backed_off b, .press.backed_off .k{ color:var(--signal); }
  .press.stopping{ border-left-width:6px; border-left-color:var(--signal); }
  .press.stopping b, .press.stopping .k{ color:var(--signal); font-weight:700; }
</style>
</head>
<body>
<header>
  <h1>Machine</h1>
  <span class="sub">session console</span>
  <span class="spacer"></span>
  <a href="/history" style="margin-right:16px">History</a><a href="/settings">Settings</a>
  <span class="mode" id="mode">dry-run</span>
</header>

<div id="layout">

  <aside id="side">
    <div class="sect fixed">
      <h2>Goal</h2>
      <div id="goalbar">
        <input id="goal" placeholder="What do you want from this session?"
               autocomplete="off">
        <button id="start">Start session</button>
      </div>
    </div>

    <div class="sect grow">
      <div id="tabs" role="tablist">
        <button class="tab" id="tab-game" role="tab" aria-selected="true"
                aria-controls="pane-game">Game</button>
        <button class="tab" id="tab-pat" role="tab" aria-selected="false"
                aria-controls="pane-pat">Patterns</button>
      </div>
      <div class="tabpane" id="pane-game" role="tabpanel" aria-labelledby="tab-game">
        <div id="games"></div>
      </div>
      <div class="tabpane" id="pane-pat" role="tabpanel" aria-labelledby="tab-pat" hidden>
        <p class="pathint" id="pathint">Pick one and start, and the Planner
          builds the session around it.</p>
        <div id="patterns"></div>
      </div>
    </div>

    <p class="legend fixed">Three agents run a session. <b>Planner</b> sets the
      arc, <b>Operator</b> runs it, <b>Monitor</b> watches and decides when to
      change course.</p>
  </aside>

  <main id="main">
    <div id="status"></div>
    <div class="err" id="err"></div>
    <div id="empty">Set a goal, pick a game if you want one, and start.</div>
    <div id="chat"></div>
  </main>

</div>

<div id="ctlbar" style="display:none">
  <div class="inner">
    <button id="bStop" title="End the session and vent the machine">STOP</button>
    <button id="bPause" title="Hold at rest without ending">PAUSE</button>
    <div id="meter"><div id="meterfill"></div><span id="meterval">0.00</span></div>
    <div id="ctlinfo"></div>
    <div id="swline" style="font-size:19px;color:#9a9a9a;margin-top:4px">safeword: red / stop / halt</div>
  </div>
</div>

<div id="sendbar" style="display:none">
  <div class="inner">
    <input id="msg" placeholder="Talk to the machine…" autocomplete="off">
    <button id="send">Send</button>
  </div>
</div>

<style>
#ctlbar{position:fixed;left:0;right:0;bottom:84px;background:#16181d;
  border-top:2px solid #3a3f4b;padding:14px 0;z-index:40}
#ctlbar .inner{max-width:1100px;margin:0 auto;display:flex;gap:16px;
  align-items:center;padding:0 24px;flex-wrap:wrap}
#bStop,#bPause{font-size:30px;font-weight:800;letter-spacing:2px;
  padding:18px 40px;border:none;border-radius:10px;cursor:pointer;
  min-width:190px;font-family:inherit}
#bStop{background:#c0271c;color:#fff}
#bStop:hover{background:#e03226}
#bPause{background:#d8a01a;color:#1a1a1a}
#bPause:hover{background:#f0b422}
#bPause.on{background:#2a7d46;color:#fff}
#meter{position:relative;flex:1;min-width:240px;height:52px;background:#0c0d10;
  border:2px solid #3a3f4b;border-radius:8px;overflow:hidden}
#meterfill{position:absolute;left:0;top:0;bottom:0;width:0%;
  background:linear-gradient(90deg,#2a7d46,#d8a01a,#c0271c);transition:width .25s}
#meterval{position:absolute;right:16px;top:50%;transform:translateY(-50%);
  font-size:30px;font-weight:800;color:#fff;text-shadow:0 0 6px #000}
#ctlinfo{font-size:19px;color:#cfd3dc;min-width:200px;line-height:1.5}
#sendbar{bottom:0}
</style>

<script>
let sid = null;
let paused = false;
let statusTimer = null;
let selectedGame = '';
let selectedPattern = '';
const $ = s => document.querySelector(s);
const chat = $('#chat');

async function loadGames(){
  try {
    const r = await fetch('/api/games'); const j = await r.json();
    const box = $('#games');
    (j.games||[]).forEach(g => {
      const el = document.createElement('div');
      el.className = 'game'; el.dataset.key = g.key;
      let cap = (g.key==='free') ? 'open play' :
        ('ceiling '+((g && g.intensity_ceiling) || 0).toFixed(2)+(g.minutes? '   about '+g.minutes+' min':''));
      el.innerHTML = '<div class="gt">'+esc(g.title)+'</div>'+
        '<div class="gb">'+esc(g.blurb)+'</div><div class="gc">'+esc(cap)+'</div>';
      el.onclick = () => {
        selectedGame = g.key;
        document.querySelectorAll('.game').forEach(x=>x.classList.remove('sel'));
        el.classList.add('sel');
        $('#goal').placeholder = (g.key==='free')
          ? 'Set your own goal…' : 'Optional: add a twist to '+g.title+'…';
      };
      box.appendChild(el);
    });
  } catch(e){ /* picker is optional */ }
}

function esc(t){ const d=document.createElement('div'); d.textContent=t||''; return d.innerHTML; }

// Tabs stay switchable at any time, before and during a session. Neither
// list is ever hidden by the session starting; what changes is what a click
// DOES, which the hint line under the patterns spells out.
function showTab(which){
  const game = which === 'game';
  $('#tab-game').setAttribute('aria-selected', game ? 'true' : 'false');
  $('#tab-pat').setAttribute('aria-selected', game ? 'false' : 'true');
  $('#pane-game').hidden = !game;
  $('#pane-pat').hidden = game;
}

function patternHint(){
  $('#pathint').textContent = sid
    ? 'Click one and the Planner replans the live session around it.'
    : 'Pick one and start, and the Planner builds the session around it.';
}

async function loadPatterns(){
  try {
    const r = await fetch('/api/patterns'); const j = await r.json();
    const box = $('#patterns');
    (j.patterns||[]).forEach(p => {
      const el = document.createElement('div');
      el.className = 'pat'; el.dataset.key = p.key;
      // Every figure here is rendered server-side from the profile
      // constants. Nothing about a pattern is typed into this page.
      el.innerHTML = '<div class="pt">'+esc(p.title)+'</div>'+
        '<div class="pd">'+esc(p.detail)+'</div>'+
        '<span class="pz '+(p.zone==='shell'?'shell':'insert')+'">'+esc(p.zone)+'</span>';
      el.onclick = () => applyPattern(p, el);
      box.appendChild(el);
    });
  } catch(e){ /* picker is optional */ }
}

async function applyPattern(p, el){
  document.querySelectorAll('.pat').forEach(x=>x.classList.remove('sel'));
  el.classList.add('sel');
  selectedPattern = p.key;
  if(!sid){
    // Pre-session: it is a selection, like picking a game. Start sends it.
    $('#goal').placeholder = 'Optional: add a twist to '+p.title+'…';
    return;
  }
  // Mid-session: decision 3 — clicking a preset replans immediately. It goes
  // to the Planner, never at hardware, so it cannot race the Operator.
  try {
    addTurn({role:'user', text:'🌀 '+p.title+' — '+p.detail});
    const j = await post('/api/chat/pattern', {session_id: sid, pattern: p.key});
    if(j.turn) addTurn(j.turn);
    if(j.plan) renderStatus(j.plan, null, null, null, false);
  } catch(e){ showErr(e.message || String(e)); }
}

function addTurn(t){
  const row = document.createElement('div');
  row.className = 'turn ' + (t.role === 'user' ? 'user' : 'machine');
  let chips = '';
  (t.actions||[]).forEach(a => {
    const cls = a.ok ? 'chip' : 'chip bad';
    chips += '<span class="'+cls+'">'+esc(a.detail||a.action.type)+'</span>';
  });
  row.innerHTML = '<div class="who">'+(t.role==='user'?'you':'machine')+'</div>'+
    '<div class="bubble">'+esc(t.text)+
    (chips?'<div class="actions">'+chips+'</div>':'')+'</div>';
  chat.appendChild(row);
  window.scrollTo(0, document.body.scrollHeight);
}

function setBusy(b){
  $('#start').disabled=b; $('#send').disabled=b;
}
function showErr(m){ $('#err').textContent = m||''; }

function renderStatus(plan, watch, game, progress, planning){
  const box = $('#status');
  box.style.display='block';
  let html='';
  if(planning){
    html += '<div class="plan" style="border-color:#b06cff;color:#e3ccff">'+
      '📝 <b>Planning</b> — the machine is setting up the session with you. '+
      'Tell it what you want, then say <b>start</b> when you\'re ready.</div>';
  }
  if(game && game.key && game.key!=='free'){
    html += '<div class="gamebanner">🎮 <b>'+esc(game.title)+'</b> — '+esc(game.objective||'')+
      '<br><span style="font-size:15px;color:#8affc0">Win: '+esc(game.win||'')+
      '<br>Lose: '+esc(game.lose||'')+'</span></div>';
  }
  if(!planning && progress && game && game.key && game.key!=='free'){
    let sb='';
    if(progress.target_edges>0){ sb = '🎯 Edges '+progress.edges+' / '+progress.target_edges; }
    else if(progress.target_sec>0){ sb = '⏱ '+progress.elapsed_sec+' / '+progress.target_sec+'s'; }
    if(progress.orgasms>0){ sb += (sb?'   ':'')+'orgasms '+progress.orgasms; }
    if(sb){ html += '<div class="plan" style="border-color:#f6c744;color:#ffe59a">'+sb+'</div>'; }
  }
  // Pump duty. Shown for every live session, not just games: the continuous
  // run is the number that loads tissue, and it is the one worth seeing
  // without hunting for it.
  if(!planning && progress && (progress.duty_total_sec>0 || progress.duty_continuous_sec>0)){
    const mmss = s => Math.floor(s/60)+':'+String(s%60).padStart(2,'0');
    const cont = progress.duty_continuous_sec||0;
    html += '<div class="duty'+(cont>0?' drawing':'')+'">'+
      '<span class="k">Pump duty</span>'+
      '<b>'+mmss(cont)+'</b> continuous'+
      '<span class="sep">/</span>'+mmss(progress.duty_total_sec||0)+' total'+
      '<span class="sep">/</span>peak '+(progress.duty_peak||0).toFixed(2)+
      '</div>';
  }
  // Vacuum pressure. At least as prominent as the duty figures: it is the
  // number that stops the session, and the rung says what the machine is
  // doing about it.
  if(!planning && progress && progress.pressure_rung){
    const rung = progress.pressure_rung;
    const mm = (progress.pressure_mmhg||0).toFixed(1);
    const label = rung==='stopping' ? 'STOPPING — pressure'
                : rung==='backed_off' ? 'BACKED OFF — pump held at zero'
                : 'Pressure';
    html += '<div class="press '+esc(rung)+'">'+
      '<span class="k">'+label+'</span><b>'+mm+'</b> mmHg'+
      '</div>';
  }
  if(watch && watch.outcome==='won'){ html += '<div class="outcome won">🏆 YOU WON</div>'; }
  if(watch && watch.outcome==='lost'){ html += '<div class="outcome lost">💥 YOU LOST</div>'; }
  if(plan && plan.phase){
    html += '<div class="plan">🧭 <b>Planner</b> — phase <b>'+esc(plan.phase)+
      '</b>, intensity ≤ <b>'+((plan && plan.target_intensity) || 0).toFixed(2)+
      '</b>, about '+(plan.approx_seconds||0)+'s, '+esc(plan.mood||'')+
      (plan.note? ' — '+esc(plan.note):'')+'</div>';
  }
  if(watch && watch.decision){
    html += '<div style="margin:6px 0 2px">👁 <b>Monitor</b>: <span class="watch '+
      esc(watch.decision)+'">'+esc(watch.decision)+'</span> '+
      '<span style="font-size:15px;color:#d98aa6">'+esc(watch.reason||'')+'</span></div>';
  }
  box.innerHTML = html;
}

async function post(url, body){
  const r = await fetch(url,{method:'POST',headers:{'Content-Type':'application/json'},
    body:JSON.stringify(body)});
  const j = await r.json();
  if(!r.ok) throw new Error(j.error||('HTTP '+r.status));
  return j;
}

let lastEndReason = '', lastEndDetail = '';
function endUI(){
  $('#msg').placeholder='Session ended. Reload to play again.';
  $('#msg').disabled=true; $('#send').disabled=true;
  // The controls stop being controls once the session is over. They are
  // safe to press — STOP just re-vents and PAUSE refuses a finished
  // session — but a live-looking STOP on a machine that is already stopped
  // is the kind of thing you learn to distrust, and this is the one button
  // that has to be believed.
  stopStatusPolling();
  const bs = $('#bStop'), bp = $('#bPause');
  if(bs){ bs.disabled = true; bs.style.opacity = '0.4'; bs.style.cursor = 'default'; }
  if(bp){ bp.disabled = true; bp.style.opacity = '0.4'; bp.style.cursor = 'default'; }
  const ci = $('#ctlinfo');
  if(ci){
    let why = 'session ended';
    if(lastEndReason){
      why = lastEndReason === 'fault' && lastEndDetail
        ? 'stopped: ' + lastEndDetail
        : 'ended: ' + lastEndReason;
    }
    ci.innerHTML = why + '<br>machine is in its safe state';
  }
}

$('#start').onclick = async () => {
  const goal = $('#goal').value.trim();
  if(!goal && !selectedGame && !selectedPattern) { showErr('Pick a game, a pattern, or type a goal.'); return; }
  showErr(''); setBusy(true);
  try {
    const j = await post('/api/chat/new',{goal, game:selectedGame, pattern:selectedPattern});
    sid = j.session_id;
    $('#mode').textContent = j.live ? 'LIVE HARDWARE' : 'dry-run';
    // j.game.key is "" when no game was picked, and "" !== 'free' is true,
    // so without the key check this took the game branch and rendered a bare
    // controller emoji with an empty title. That was happening on EVERY
    // goal-only session. The two other game checks in this file already
    // guard the key; this one did not.
    const label = (j.game && j.game.key && j.game.key!=='free' ? '🎮 '+j.game.title
                  : (selectedPattern ? '🌀 '+selectedPattern : '🎯 '+goal));
    addTurn({role:'user', text:label});
    addTurn(j.turn);
    renderStatus(j.plan, j.watch, j.game, j.progress, j.planning);
    // The game list goes; the PATTERNS tab stays live, because a preset is
    // the one picker that still does something once a session is running.
    $('#games').style.display='none';
    patternHint();
    $('#goalbar').style.display='none';
    $('#sendbar').style.display='flex';
    $('#ctlbar').style.display='block';
    startStatusPolling();
    var em=$('#empty'); if(em){ em.style.display='none'; }
    if(j.done){ endUI(); } else { $('#msg').focus(); }
  } catch(e){ showErr(e.message); }
  setBusy(false);
};

// --- The console's controls. ---
// These act on the session directly and never call the model, so they work
// while a turn is in flight and while the LLM is unreachable, which is
// exactly when they are most wanted. The only previous way to halt was to
// type "stop" into the chat box and wait for a model round trip.

async function ctl(path, body){
  const r = await fetch(path, {method:'POST',
    headers:{'Content-Type':'application/json'},
    body: JSON.stringify(Object.assign({session_id: sid}, body||{}))});
  return r.json();
}

$('#bStop').onclick = async () => {
  if(!sid) return;
  $('#bStop').textContent = 'STOPPING…';
  try {
    const j = await ctl('/api/chat/stop', {});
    if(j.text){ addTurn({role:'machine', text:j.text}); }
  } catch(e){ showErr(e.message); }
  $('#bStop').textContent = 'STOP';
  stopStatusPolling();
  endUI();
};

$('#bPause').onclick = async () => {
  if(!sid) return;
  try {
    const j = await ctl('/api/chat/pause', {paused: !paused});
    paused = !!j.paused;
    const b = $('#bPause');
    b.textContent = paused ? 'RESUME' : 'PAUSE';
    b.classList.toggle('on', paused);
  } catch(e){ showErr(e.message); }
};

// The live readout. The page showed prose and chips scrolling past and no
// number at all, so there was no way to see what the machine was doing.
async function pollStatus(){
  if(!sid) return;
  try {
    const r = await fetch('/api/chat/status?session_id='+encodeURIComponent(sid));
    if(!r.ok) return;              // a 404 is never drawn as a resting machine
    const j = await r.json();
    const lvl = (j.level||0);
    $('#meterfill').style.width = Math.round(lvl*100)+'%';
    const ul = (j.userLimit||0);
    lastEndReason = j.endReason || '';
    lastEndDetail = j.endDetail || '';
    const sw = j.safeword || '';
    const swEl = $('#swline');
    if(swEl){
      swEl.textContent = sw ? ('safeword: ' + sw) : 'safeword: red / stop / halt';
      swEl.style.color = sw ? '#7fd38f' : '#9a9a9a';
    }
    const pk = (j.peak||0);
    $('#meterval').textContent = lvl.toFixed(2) + '  peak ' + pk.toFixed(2);
    paused = !!j.paused;
    const b = $('#bPause');
    b.textContent = paused ? 'RESUME' : 'PAUSE';
    b.classList.toggle('on', paused);
    const bits = [];
    bits.push('ceiling ' + (j.cap||0).toFixed(2) +
      (ul > 0 ? '  (your limit ' + ul.toFixed(2) + ')' : ''));
    if(j.orgasms !== undefined) bits.push(j.orgasms + ' came, ' + (j.edges||0) + ' edges');
    if(j.penalizing) bits.push('PENALTY');
    if(j.planning) bits.push('setting up');
    if(j.live) bits.push('LIVE HARDWARE'); else bits.push('dry-run');
    $('#ctlinfo').innerHTML = bits.join('<br>');
    if(j.done){ stopStatusPolling(); endUI(); }
  } catch(e){ /* a dropped poll must never break the page */ }
}
function startStatusPolling(){
  stopStatusPolling();
  pollStatus();
  statusTimer = setInterval(pollStatus, 1000);
}
function stopStatusPolling(){
  if(statusTimer){ clearInterval(statusTimer); statusTimer = null; }
}

$('#send').onclick = async () => {
  const text = $('#msg').value.trim();
  if(!text || !sid) return;
  showErr(''); addTurn({role:'user', text}); $('#msg').value=''; setBusy(true);
  try {
    const j = await post('/api/chat/send',{session_id:sid, text});
    addTurn(j.turn);
    renderStatus(j.plan, j.watch, j.game, j.progress, j.planning);
    if(j.done){ endUI(); }
  } catch(e){ showErr(e.message); }
  setBusy(false); if(!$('#msg').disabled) $('#msg').focus();
};

$('#goal').addEventListener('keydown', e => { if(e.key==='Enter') $('#start').click(); });
$('#msg').addEventListener('keydown', e => { if(e.key==='Enter') $('#send').click(); });
loadGames();
loadPatterns();
$('#tab-game').onclick = () => showTab('game');
$('#tab-pat').onclick  = () => showTab('pat');
</script>
</body>
</html>`
