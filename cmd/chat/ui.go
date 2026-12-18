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
  :root { --bg:#120308; --panel:#1e0812; --ink:#ffe9f0; --muted:#d98aa6;
          --accent:#ff3d7f; --chip:#39101f; --user:#2a0d3a; }
  * { box-sizing:border-box; }
  body { margin:0; background:var(--bg); color:var(--ink);
         font:22px/1.5 system-ui,-apple-system,sans-serif; }
  header { padding:18px 22px; background:var(--panel); border-bottom:2px solid var(--accent);
           display:flex; align-items:center; gap:14px; }
  header h1 { font-size:26px; margin:0; }
  .mode { font-size:16px; color:var(--muted); border:1px solid var(--muted);
          padding:4px 10px; border-radius:20px; }
  #goalbar { display:flex; gap:12px; padding:18px 22px; }
  #goalbar input { flex:1; font-size:22px; padding:14px; border-radius:12px;
                   border:2px solid var(--accent); background:#000; color:var(--ink); }
  button { font-size:22px; padding:14px 22px; border:0; border-radius:12px;
           background:var(--accent); color:#fff; cursor:pointer; font-weight:700; }
  button:disabled { opacity:.4; cursor:default; }
  #chat { padding:10px 22px 140px; max-width:900px; margin:0 auto; }
  .turn { margin:18px 0; }
  .bubble { padding:16px 18px; border-radius:16px; white-space:pre-wrap; }
  .machine .bubble { background:var(--panel); border-left:5px solid var(--accent); }
  .user .bubble { background:var(--user); border-left:5px solid #b06cff; }
  .who { font-size:16px; color:var(--muted); margin-bottom:6px; text-transform:uppercase;
         letter-spacing:1px; }
  .actions { margin-top:10px; display:flex; flex-wrap:wrap; gap:8px; }
  .chip { font-size:16px; background:var(--chip); color:var(--ink); padding:6px 12px;
          border-radius:20px; border:1px solid var(--accent); }
  .chip.bad { border-color:#ff5555; color:#ffb3b3; }
  #sendbar { position:fixed; bottom:0; left:0; right:0; display:flex; gap:12px;
             padding:16px 22px; background:var(--panel); border-top:2px solid var(--accent); }
  #sendbar input { flex:1; font-size:22px; padding:14px; border-radius:12px;
                   border:2px solid #b06cff; background:#000; color:var(--ink); }
  .err { color:#ff8080; padding:12px 22px; }
  #status { max-width:900px; margin:0 auto; padding:0 22px; display:none; }
  .plan { background:#0f1e14; border:1px solid #38c172; border-radius:14px;
          padding:12px 16px; margin:10px 0; font-size:18px; color:#bff0d2; }
  .plan b { color:#8affc0; }
  .watch { display:inline-block; font-size:16px; padding:5px 12px; border-radius:20px;
           margin-left:8px; border:1px solid #888; color:#ddd; }
  .watch.continue { border-color:#38c172; color:#8affc0; }
  .watch.adapt { border-color:#f6c744; color:#ffe59a; }
  .watch.replan { border-color:#6cb0ff; color:#bcd9ff; }
  .watch.stop { border-color:#ff5555; color:#ffb3b3; }
  .legend { font-size:15px; color:var(--muted); padding:4px 22px 0; max-width:900px;
            margin:0 auto; }
  #games { max-width:900px; margin:0 auto; padding:10px 22px 0; display:flex;
           flex-wrap:wrap; gap:12px; }
  .game { flex:1 1 260px; text-align:left; background:#1e0812; border:2px solid #4a1526;
          border-radius:14px; padding:14px 16px; cursor:pointer; color:var(--ink); }
  .game:hover { border-color:var(--accent); }
  .game.sel { border-color:var(--accent); background:#2a0d18; box-shadow:0 0 0 2px var(--accent) inset; }
  .game .gt { font-size:20px; font-weight:700; }
  .game .gb { font-size:16px; color:var(--muted); margin-top:4px; }
  .game .gc { font-size:14px; color:#8affc0; margin-top:6px; }
  .gamebanner { background:#2a0d18; border:1px solid var(--accent); border-radius:14px;
                padding:12px 16px; margin:10px 0; font-size:18px; }
  .outcome { font-size:26px; font-weight:800; text-align:center; padding:16px;
             border-radius:14px; margin:14px 0; }
  .outcome.won { background:#0f1e14; color:#8affc0; border:2px solid #38c172; }
  .outcome.lost { background:#1e0810; color:#ffb3b3; border:2px solid #ff5555; }
</style>
</head>
<body>
<header>
  <h1>🔥 Machine</h1>
  <span class="mode" id="mode">dry-run</span>
</header>

<div class="legend">3 agents: <b>Planner</b> sets the arc · <b>Operator</b> runs it · <b>Monitor</b> watches &amp; decides</div>

<div id="status"></div>

<div id="games"></div>

<div id="goalbar">
  <input id="goal" placeholder="Pick a game above, or type your own goal…"
         autocomplete="off">
  <button id="start">Start</button>
</div>

<div class="err" id="err"></div>
<div id="chat"></div>

<div id="sendbar" style="display:none">
  <input id="msg" placeholder="Talk to the machine…" autocomplete="off">
  <button id="send">Send</button>
</div>

<script>
let sid = null;
let selectedGame = '';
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
        ('cap '+((g && g.intensity_ceiling) || 0).toFixed(2)+(g.minutes? ' · ~'+g.minutes+' min':''));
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
      ' · Lose: '+esc(game.lose||'')+'</span></div>';
  }
  if(!planning && progress && game && game.key && game.key!=='free'){
    let sb='';
    if(progress.target_edges>0){ sb = '🎯 Edges '+progress.edges+' / '+progress.target_edges; }
    else if(progress.target_sec>0){ sb = '⏱ '+progress.elapsed_sec+' / '+progress.target_sec+'s'; }
    if(progress.orgasms>0){ sb += (sb?' · ':'')+'💦 '+progress.orgasms; }
    if(sb){ html += '<div class="plan" style="border-color:#f6c744;color:#ffe59a">'+sb+'</div>'; }
  }
  if(watch && watch.outcome==='won'){ html += '<div class="outcome won">🏆 YOU WON</div>'; }
  if(watch && watch.outcome==='lost'){ html += '<div class="outcome lost">💥 YOU LOST</div>'; }
  if(plan && plan.phase){
    html += '<div class="plan">🧭 <b>Planner</b> — phase <b>'+esc(plan.phase)+
      '</b>, intensity ≤ <b>'+((plan && plan.target_intensity) || 0).toFixed(2)+
      '</b>, ~'+(plan.approx_seconds||0)+'s · '+esc(plan.mood||'')+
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

function endUI(){
  $('#msg').placeholder='Session ended. Reload to play again.';
  $('#msg').disabled=true; $('#send').disabled=true;
}

$('#start').onclick = async () => {
  const goal = $('#goal').value.trim();
  if(!goal && !selectedGame) { showErr('Pick a game or type a goal.'); return; }
  showErr(''); setBusy(true);
  try {
    const j = await post('/api/chat/new',{goal, game:selectedGame});
    sid = j.session_id;
    $('#mode').textContent = j.live ? 'LIVE HARDWARE' : 'dry-run';
    const label = (j.game && j.game.key!=='free' ? '🎮 '+j.game.title : '🎯 '+goal);
    addTurn({role:'user', text:label});
    addTurn(j.turn);
    renderStatus(j.plan, j.watch, j.game, j.progress, j.planning);
    $('#games').style.display='none';
    $('#goalbar').style.display='none';
    $('#sendbar').style.display='flex';
    if(j.done){ endUI(); } else { $('#msg').focus(); }
  } catch(e){ showErr(e.message); }
  setBusy(false);
};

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
</script>
</body>
</html>`
