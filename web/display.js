(() => {
  const idleView = document.getElementById('idleView');
  const stageView = document.getElementById('stageView');
  const tileGrid = document.getElementById('tileGrid');
  const dockBar = document.getElementById('dockBar');
  const signageView = document.getElementById('signageView');
  const signageFrame = document.getElementById('signageFrame');
  const signagePill = document.getElementById('signagePill');
  const annotCanvas = document.getElementById('annotateCanvas');
  const annotCtx = annotCanvas.getContext('2d');
  const modPanel = document.getElementById('modPanel');
  const modUserList = document.getElementById('modUserList');
  const byomBanner = document.getElementById('byomBanner');

  let ws = null;
  let state = null;
  const peers = new Map();
  let hdmiTile = null;
  let hdmiDocked = false;
  let lastActiveTs = Date.now();

  function resizeAnnot() {
    annotCanvas.width = window.innerWidth;
    annotCanvas.height = window.innerHeight;
  }
  window.addEventListener('resize', resizeAnnot);
  resizeAnnot();

  function updateClock() {
    const now = new Date();
    document.getElementById('clockText').textContent =
      now.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }) + ' · ' +
      now.toLocaleDateString([], { weekday: 'short', month: 'short', day: 'numeric' });
  }
  setInterval(updateClock, 1000);
  updateClock();

  function ensureHdmiTile() {
    if (hdmiTile) return hdmiTile;
    const div = document.createElement('div');
    div.className = 'tile hdmi';
    div.innerHTML = `
      <img id="hdmiImg" src="/stream/hdmi.mjpg" alt="HDMI-IN Live">
      <div class="tile-badge"><span class="dot green"></span><span id="hdmiBadgeText">HDMI-IN · 1080p60</span></div>
      <div class="tile-actions">
        <button class="icon-btn" id="btnDockHdmi">Dock</button>
      </div>
    `;
    div.querySelector('#btnDockHdmi').onclick = () => {
      hdmiDocked = true;
      fetch('/api/hdmi/audio?mute=1');
      syncLayout();
    };
    hdmiTile = div;
    return div;
  }

  function removeHdmiTile() {
    if (!hdmiTile) return;
    const img = hdmiTile.querySelector('img');
    if (img) img.src = '';
    hdmiTile.remove();
    hdmiTile = null;
  }

  function syncLayout() {
    if (!state) return;
    const hasWireless = Array.from(peers.values()).some(p => !p.docked);
    const hdmiLocked = state.hdmi && state.hdmi.locked;
    const showHdmi = hdmiLocked && !hdmiDocked && (state.hdmi.mode === 'persistent' || !hasWireless);

    if (showHdmi) {
      const t = ensureHdmiTile();
      if (!t.parentNode) tileGrid.prepend(t);
      const badge = t.querySelector('#hdmiBadgeText');
      if (badge) {
        const aud = state.hdmi.audioPresent ? (state.hdmi.audioMuted ? ' · MUTED' : ' · AUDIO') : '';
        badge.textContent = `HDMI-IN · ${state.hdmi.width}x${state.hdmi.height}${aud}`;
      }
    } else {
      removeHdmiTile();
    }

    dockBar.innerHTML = '';
    let dockCount = 0;
    if (hdmiLocked && hdmiDocked) {
      dockCount++;
      const chip = document.createElement('button');
      chip.className = 'dock-chip';
      chip.textContent = 'Restore HDMI-IN';
      chip.onclick = () => { hdmiDocked = false; syncLayout(); };
      dockBar.appendChild(chip);
    }
    for (const [, p] of peers.entries()) {
      if (p.docked) {
        dockCount++;
        const chip = document.createElement('button');
        chip.className = 'dock-chip';
        chip.textContent = `Restore ${p.name}`;
        chip.onclick = () => {
          p.docked = false;
          tileGrid.appendChild(p.tile);
          syncLayout();
        };
        dockBar.appendChild(chip);
      }
    }
    dockBar.style.display = dockCount > 0 ? 'flex' : 'none';

    if (tileGrid.children.length > 0) {
      lastActiveTs = Date.now();
      idleView.classList.add('hidden');
      stageView.classList.add('active');
      signageView.classList.remove('active');
    } else {
      idleView.classList.remove('hidden');
      stageView.classList.remove('active');
    }
  }

  function renderCalendar(events) {
    const el = document.getElementById('calendarList');
    if (!events || events.length === 0) {
      el.innerHTML = `
        <div class="sched-item now">
          <div class="sched-time">Available Now</div>
          <div class="sched-title">Open Collaboration Session</div>
        </div>`;
      return;
    }
    el.innerHTML = events.map(ev => `
      <div class="sched-item ${ev.current ? 'now' : ''}">
        <div class="sched-time">${ev.current ? 'NOW · ' : ''}${ev.start} – ${ev.end}</div>
        <div class="sched-title">${ev.title}</div>
      </div>`).join('');
  }

  function renderModPanel() {
    if (!state) return;
    document.getElementById('btnModToggle').textContent = state.config.moderationEnabled ? 'Moderation: ON' : 'Moderation: Off';
    document.getElementById('btnLockToggle').textContent = state.config.locked ? 'Room: Locked' : 'Room: Open';
    const clients = state.clients || [];
    if (clients.length === 0) {
      modUserList.innerHTML = '<div style="color:var(--muted);font-size:13px">No wireless users connected.</div>';
      return;
    }
    modUserList.innerHTML = '';
    for (const c of clients) {
      const row = document.createElement('div');
      row.className = 'sched-item';
      row.innerHTML = `
        <div style="display:flex;justify-content:space-between;align-items:center;gap:6px">
          <div>
            <div style="font-weight:700;font-size:14px">${c.name}</div>
            <div style="font-size:12px;color:var(--muted)">${c.approved ? (c.sharing ? 'Sharing' : 'Connected') : 'Waiting Approval'}</div>
          </div>
          <div class="row">
            ${!c.approved ? '<button class="icon-btn btn-ok" style="border-color:var(--emerald)">Accept</button>' : ''}
            <button class="icon-btn btn-kick" style="border-color:var(--coral)">Remove</button>
          </div>
        </div>`;
      const ok = row.querySelector('.btn-ok');
      if (ok) ok.onclick = () => ws.send(JSON.stringify({ type: 'moderate', action: 'approve', target: c.id }));
      row.querySelector('.btn-kick').onclick = () => ws.send(JSON.stringify({ type: 'moderate', action: 'kick', target: c.id }));
      modUserList.appendChild(row);
    }
  }

  setInterval(() => {
    if (!state || !state.config || !state.config.signageUrl || state.config.signageIdleSec <= 0) {
      signageView.classList.remove('active');
      return;
    }
    const idleSec = (Date.now() - lastActiveTs) / 1000;
    if (tileGrid.children.length === 0 && idleSec >= state.config.signageIdleSec) {
      if (signageFrame.src !== state.config.signageUrl) signageFrame.src = state.config.signageUrl;
      signageView.classList.add('active');
    } else {
      signageView.classList.remove('active');
    }
  }, 1500);

  async function handleOffer(msg) {
    const peerId = msg.from;
    const peerName = msg.fromName || 'Guest';
    closePeer(peerId);

    const pc = new RTCPeerConnection({ iceServers: [] });
    const tile = document.createElement('div');
    tile.className = 'tile';
    tile.innerHTML = `
      <video autoplay playsinline></video>
      <div class="tile-badge"><span class="dot blue"></span><span>${peerName} · WebRTC</span></div>
      <div class="tile-actions"><button class="icon-btn btn-dock">Dock</button></div>
    `;
    const video = tile.querySelector('video');
    tile.querySelector('.btn-dock').onclick = () => {
      const p = peers.get(peerId);
      if (p) { p.docked = true; tile.remove(); syncLayout(); }
    };
    pc.ontrack = (ev) => { if (ev.streams && ev.streams[0]) video.srcObject = ev.streams[0]; };
    pc.onicecandidate = (ev) => {
      if (ev.candidate && ws && ws.readyState === 1) ws.send(JSON.stringify({ type: 'ice', to: peerId, candidate: ev.candidate }));
    };
    pc.onconnectionstatechange = () => {
      if (pc.connectionState === 'failed' || pc.connectionState === 'closed' || pc.connectionState === 'disconnected') closePeer(peerId);
    };

    peers.set(peerId, { pc, tile, name: peerName, docked: false });
    tileGrid.appendChild(tile);
    syncLayout();

    await pc.setRemoteDescription(new RTCSessionDescription(msg.sdp));
    const answer = await pc.createAnswer();
    await pc.setLocalDescription(answer);
    ws.send(JSON.stringify({ type: 'answer', to: peerId, sdp: pc.localDescription }));
  }

  function closePeer(peerId) {
    const p = peers.get(peerId);
    if (!p) return;
    try { p.pc.close(); } catch (_) {}
    p.tile.remove();
    peers.delete(peerId);
    syncLayout();
  }

  function drawStroke(msg) {
    const w = annotCanvas.width, h = annotCanvas.height;
    annotCtx.strokeStyle = msg.color || '#38bdf8';
    annotCtx.lineWidth = msg.width || 4;
    annotCtx.lineCap = 'round';
    annotCtx.beginPath();
    annotCtx.moveTo(msg.x0 * w, msg.y0 * h);
    annotCtx.lineTo(msg.x1 * w, msg.y1 * h);
    annotCtx.stroke();
  }

  function connect() {
    const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
    ws = new WebSocket(`${proto}//${location.host}/ws?role=display`);
    ws.onmessage = async (ev) => {
      const msg = JSON.parse(ev.data);
      switch (msg.type) {
        case 'state':
          state = msg;
          document.getElementById('roomName').textContent = msg.config.roomName;
          document.getElementById('stageRoom').textContent = msg.config.roomName;
          document.getElementById('pinCode').textContent = msg.pin;
          document.getElementById('stagePin').textContent = `PIN: ${msg.pin}`;
          document.getElementById('joinUrl').textContent = msg.joinUrl;
          signagePill.textContent = `Share anytime · ${msg.joinUrl} · PIN ${msg.pin}`;
          renderCalendar(msg.calendar);
          renderModPanel();

          const dot = document.getElementById('hdmiDot');
          const txt = document.getElementById('hdmiPillText');
          const card = document.getElementById('hdmiCardText');
          if (msg.hdmi && msg.hdmi.locked) {
            dot.className = 'dot green';
            txt.textContent = `HDMI-IN ${msg.hdmi.width}x${msg.hdmi.height}`;
            card.textContent = `Locked ${msg.hdmi.width}x${msg.hdmi.height} (${msg.hdmi.audioPresent ? msg.hdmi.audioRate + ' Hz Audio' : 'Video Only'})`;
          } else {
            dot.className = 'dot amber';
            txt.textContent = msg.hdmi && msg.hdmi.available ? 'HDMI-IN Ready' : 'HDMI-IN Offline';
            card.textContent = 'Plug any 1080p source into front HDMI-IN';
          }
          document.getElementById('btnToggleHdmiAudio').textContent =
            msg.hdmi && !msg.hdmi.audioMuted ? 'HDMI Audio: Live' : 'HDMI Audio: Muted';

          if (msg.protocols) {
            document.getElementById('airplayDot').className = msg.protocols.airplayRunning ? 'dot green' : (msg.protocols.airplayInstalled ? 'dot blue' : 'dot');
            document.getElementById('airplayText').textContent = msg.protocols.airplayRunning ? 'AirPlay Active' : (msg.protocols.airplayInstalled ? 'AirPlay Ready' : 'AirPlay');
            document.getElementById('miracastDot').className = msg.protocols.miracastSupported ? 'dot blue' : 'dot';
            document.getElementById('miracastText').textContent = msg.protocols.miracastSupported ? 'Miracast P2P' : 'Miracast';
          }
          if (msg.byom) {
            document.getElementById('byomDot').className = msg.byom.active ? 'dot green' : (msg.byom.available ? 'dot blue' : 'dot');
            document.getElementById('byomPillText').textContent = msg.byom.active ? `BYOM: ${msg.byom.hostName}` : 'BYOM USB';
            if (msg.byom.active) {
              byomBanner.style.display = 'flex';
              document.getElementById('byomHostText').textContent = `BYOM Room Bridge Active · ${msg.byom.hostName}`;
              const cnt = (msg.byom.devices || []).filter(d => d.bound).length;
              document.getElementById('byomDevText').textContent = `${cnt} USB Peripheral(s) Bridged`;
            } else {
              byomBanner.style.display = 'none';
            }
          }
          syncLayout();
          break;
        case 'offer': await handleOffer(msg); break;
        case 'ice': {
          const p = peers.get(msg.from);
          if (p && msg.candidate) { try { await p.pc.addIceCandidate(new RTCIceCandidate(msg.candidate)); } catch (_) {} }
          break;
        }
        case 'stop_share':
        case 'peer_left': closePeer(msg.from || msg.id); break;
        case 'annotate': drawStroke(msg); break;
        case 'annotate_clear': annotCtx.clearRect(0, 0, annotCanvas.width, annotCanvas.height); break;
      }
    };
    ws.onclose = () => setTimeout(connect, 1500);
  }

  document.getElementById('btnToggleMod').onclick = () => {
    modPanel.style.display = modPanel.style.display === 'none' ? 'flex' : 'none';
  };
  document.getElementById('btnCloseMod').onclick = () => { modPanel.style.display = 'none'; };
  document.getElementById('btnModToggle').onclick = () => ws && ws.send(JSON.stringify({ type: 'moderate', action: 'moderation' }));
  document.getElementById('btnLockToggle').onclick = () => ws && ws.send(JSON.stringify({ type: 'moderate', action: 'lock' }));
  document.getElementById('btnClearAnnot').onclick = () => {
    annotCtx.clearRect(0, 0, annotCanvas.width, annotCanvas.height);
    if (ws && ws.readyState === 1) ws.send(JSON.stringify({ type: 'annotate_clear' }));
  };
  document.getElementById('btnClearAll').onclick = () => {
    fetch('/api/clear');
    hdmiDocked = true;
    syncLayout();
  };
  document.getElementById('btnToggleHdmiAudio').onclick = () => {
    const mute = state && state.hdmi ? !state.hdmi.audioMuted : true;
    fetch(`/api/hdmi/audio?mute=${mute ? 1 : 0}`);
  };

  connect();
})();
