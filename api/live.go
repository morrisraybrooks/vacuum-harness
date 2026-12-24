package api

import (
	"net/http"
)

// handleLivePage serves the live view of the agent system.
//
// Type sizes here are deliberately large and the contrast deliberately high;
// this is read on screen by someone with low vision, so the spoken line is
// the biggest thing on the page and everything else is subordinate to it.
func (s *Server) handleLivePage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(livePageHTML))
}

const livePageHTML = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Agents — Live</title>
<style>
  :root {
    /* Same graphite ramp as the chat UI: one instrument, not two. */
    --base:#101417; --panel:#181E22; --raised:#212A2F; --sunk:#0B0E10;
    --rule:#35424A; --rule-soft:#262F35;
    --text:#E8EEF1; --dim:#93A4AD;
    --signal:#E8A33D; --signal-dim:#8A6425;
    --stop:#E5484D;
    --r:3px;
  }
  * { box-sizing:border-box; }
  html { -webkit-text-size-adjust:100%; }
  body {
    margin:0; background:var(--base); color:var(--text);
    font:22px/1.55 "Inter","IBM Plex Sans","Source Sans 3",
         system-ui,-apple-system,"Segoe UI",sans-serif;
    font-feature-settings:"tnum" 1;
  }
  :focus-visible { outline:3px solid var(--signal); outline-offset:2px; }

  header {
    padding:20px 24px; border-bottom:1px solid var(--rule);
    background:var(--panel); display:flex; gap:20px;
    align-items:baseline; flex-wrap:wrap;
  }
  header h1 { font-size:30px; font-weight:600; margin:0; letter-spacing:-0.01em; }
  .conn {
    font-size:18px; padding:5px 12px; border:1px solid var(--rule);
    border-radius:var(--r); color:var(--dim);
  }
  .conn.on { color:var(--signal); border-color:var(--signal-dim); }
  .conn.off { color:var(--stop); border-color:var(--stop); }

  main { padding:24px; max-width:1100px; margin:0 auto; }

  .controls { display:flex; gap:14px; flex-wrap:wrap; margin-bottom:12px; }
  button {
    font:inherit; font-size:21px; font-weight:600;
    padding:15px 22px; cursor:pointer;
    background:var(--raised); color:var(--text);
    border:1px solid var(--rule); border-radius:var(--r);
  }
  button:hover { border-color:var(--signal); color:var(--signal); }
  button:disabled { opacity:.45; cursor:default; border-color:var(--rule); color:var(--dim); }
  button.edge { border-color:var(--signal-dim); color:var(--signal); }

  .note {
    font-size:18px; color:var(--dim); margin:0 0 22px;
    max-width:70ch; line-height:1.5;
  }
  .note b { color:var(--text); font-weight:600; }

  h2 {
    font-size:19px; font-weight:600; color:var(--dim);
    text-transform:uppercase; letter-spacing:.06em;
    margin:28px 0 12px; padding-bottom:8px;
    border-bottom:1px solid var(--rule-soft);
  }

  #said { list-style:none; margin:0; padding:0; }
  #said li {
    background:var(--panel); border:1px solid var(--rule-soft);
    border-left:4px solid var(--signal);
    border-radius:var(--r); padding:18px 20px; margin-bottom:12px;
  }
  #said .line { font-size:30px; line-height:1.35; }
  #said .who { font-size:17px; color:var(--dim); margin-top:8px; }

  #bus { list-style:none; margin:0; padding:0; font-size:18px; }
  #bus li {
    padding:9px 12px; border-bottom:1px solid var(--rule-soft);
    display:flex; gap:14px; align-items:baseline; flex-wrap:wrap;
  }
  #bus .t { color:var(--dim); font-variant-numeric:tabular-nums; flex:0 0 auto; }
  #bus .ty { color:var(--signal); font-weight:600; flex:0 0 auto; }
  #bus .sn { color:var(--dim); flex:0 0 auto; }
  #bus .pl {
    color:var(--dim); font-family:"IBM Plex Mono",ui-monospace,monospace;
    font-size:15px; opacity:.8; word-break:break-all;
  }
  .empty { color:var(--dim); font-size:20px; padding:8px 0; }
</style>
</head>
<body>
<header>
  <h1>Agents — Live</h1>
  <span class="conn" id="conn">connecting…</span>
  <span class="conn" id="count">0 messages</span>
</header>

<main>
  <div class="controls">
    <button id="b-free">Free Play</button>
    <button id="b-edge">Edge Training</button>
    <button id="b-pulse" class="edge">Emit an edge</button>
    <button id="b-clear">Clear</button>
  </div>

  <p class="note">
    This is the real agent system on the real message bus — the dialogue agent,
    the game director and the other six. <b>Free Play</b> starts the
    <code>easy</code> preset: the agent system has no true free-play mode, which
    is a harness-catalog idea, so this is the closest it has. <b>Edge
    Training</b> is the first real game. <b>Emit an edge</b> stands in for the
    arousal analyst, which needs hardware.
  </p>

  <h2>What the machine said</h2>
  <ul id="said"></ul>
  <p class="empty" id="said-empty">Nothing yet. Start a game.</p>

  <h2>Message bus</h2>
  <ul id="bus"></ul>
  <p class="empty" id="bus-empty">No traffic yet.</p>
</main>

<script>
(function () {
  var said = document.getElementById('said');
  var bus = document.getElementById('bus');
  var saidEmpty = document.getElementById('said-empty');
  var busEmpty = document.getElementById('bus-empty');
  var conn = document.getElementById('conn');
  var count = document.getElementById('count');
  var edges = 0, total = 0;

  function post(path, body) {
    return fetch(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body || {})
    }).then(function (r) { return r.json().catch(function () { return {}; }); });
  }

  function startGame(preset) {
    return post('/api/v1/session/create', { preset: preset }).then(function (res) {
      if (!res.session || !res.session.id) {
        throw new Error(res.error || 'no session returned');
      }
      return post('/api/v1/session/' + res.session.id + '/start', {});
    });
  }

  document.getElementById('b-free').onclick = function () {
    startGame('easy').catch(function (e) { alert('Free Play: ' + e.message); });
  };
  document.getElementById('b-edge').onclick = function () {
    startGame('edge_training').catch(function (e) { alert('Edge Training: ' + e.message); });
  };
  document.getElementById('b-pulse').onclick = function () {
    edges += 1;
    post('/api/v1/emit/edge', { edgeNumber: edges, intensity: 0.6 });
  };
  document.getElementById('b-clear').onclick = function () {
    said.innerHTML = ''; bus.innerHTML = '';
    saidEmpty.style.display = ''; busEmpty.style.display = '';
    total = 0; count.textContent = '0 messages';
  };

  function addSpoken(ev) {
    saidEmpty.style.display = 'none';
    var li = document.createElement('li');
    var line = document.createElement('div');
    line.className = 'line';
    line.textContent = '\u201C' + ev.text + '\u201D';
    var who = document.createElement('div');
    who.className = 'who';
    who.textContent = ev.sender + '  ·  ' + ev.at;
    li.appendChild(line); li.appendChild(who);
    said.insertBefore(li, said.firstChild);
  }

  function addBus(ev) {
    busEmpty.style.display = 'none';
    var li = document.createElement('li');
    function span(cls, text) {
      var s = document.createElement('span');
      s.className = cls; s.textContent = text; return s;
    }
    li.appendChild(span('t', ev.at));
    li.appendChild(span('ty', ev.type));
    li.appendChild(span('sn', ev.sender || '—'));
    if (ev.payload) li.appendChild(span('pl', ev.payload));
    bus.insertBefore(li, bus.firstChild);
    while (bus.children.length > 120) bus.removeChild(bus.lastChild);
  }

  var es = new EventSource('/api/v1/stream');
  es.onopen = function () {
    conn.textContent = 'connected'; conn.className = 'conn on';
  };
  es.onerror = function () {
    conn.textContent = 'disconnected'; conn.className = 'conn off';
  };
  es.onmessage = function (m) {
    var ev;
    try { ev = JSON.parse(m.data); } catch (e) { return; }
    total += 1;
    count.textContent = total + (total === 1 ? ' message' : ' messages');
    if (ev.text) addSpoken(ev);
    addBus(ev);
  };
})();
</script>
</body>
</html>
`
