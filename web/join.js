(() => {
  const loginBox = document.getElementById('loginBox');
  const controlsBox = document.getElementById('controlsBox');
  const connStatus = document.getElementById('connStatus');
  const btnConnect = document.getElementById('btnConnect');
  const btnShare = document.getElementById('btnShare');
  const btnStop = document.getElementById('btnStop');
  const drawPad = document.getElementById('drawPad');
  const padCtx = drawPad.getContext('2d');

  let ws = null;
  let pc = null;
  let localStream = null;
  let inkColor = '#38bdf8';
  let drawing = false;
  let lastPt = null;
  let hdmiMuted = true;
  let hdmiMode = 'persistent';
  let airplayOn = false;
  let byomOn = false;

  function resizePad() {
    drawPad.width = drawPad.clientWidth || 460;
    drawPad.height = drawPad.clientHeight || 220;
  }
  window.addEventListener('resize', resizePad);

  btnConnect.onclick = () => {
    const name = document.getElementById('nameInput').value.trim() || 'Guest';
    const pin = document.getElementById('pinInput').value.trim();
    const proto = location.protocol === 'https:' ? 'wss:' : 'ws:';
    ws = new WebSocket(`${proto}//${location.host}/ws?role=client&name=${encodeURIComponent(name)}&pin=${encodeURIComponent(pin)}`);
    ws.onmessage = async (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.type === 'error' || msg.type === 'kicked') {
        connStatus.textContent = msg.message || 'Disconnected';
        return;
      }
      if (msg.type === 'welcome') {
        loginBox.style.display = 'none';
        controlsBox.style.display = 'flex';
        const wrap = document.querySelector('.join-wrap');
        if (wrap) wrap.classList.add('connected');
        connStatus.textContent = `Connected as ${name}`;
        setTimeout(resizePad, 50);
      } else if (msg.type === 'state') {
        document.getElementById('joinRoom').textContent = msg.config.roomName;
        if (msg.hdmi) {
          hdmiMuted = msg.hdmi.audioMuted;
          hdmiMode = msg.hdmi.mode;
          document.getElementById('btnHdmiMute').textContent = hdmiMuted ? 'HDMI Audio: Muted' : 'HDMI Audio: Live';
          document.getElementById('btnHdmiPersistent').textContent = `HDMI: ${hdmiMode}`;
        }
        if (msg.protocols) {
          airplayOn = !!msg.protocols.airplayRunning;
          document.getElementById('btnAirPlay').textContent = airplayOn ? 'AirPlay: ON' : 'AirPlay: Off';
        }
        if (msg.byom) {
          byomOn = !!msg.byom.active;
          document.getElementById('btnByom').textContent = byomOn ? 'BYOM USB: ON' : 'BYOM USB: Off';
        }
      } else if (msg.type === 'answer' && pc) {
        await pc.setRemoteDescription(new RTCSessionDescription(msg.sdp));
      } else if (msg.type === 'ice' && pc && msg.candidate) {
        try { await pc.addIceCandidate(new RTCIceCandidate(msg.candidate)); } catch (_) {}
      } else if (msg.type === 'force_stop') {
        stopShare();
      }
    };
    ws.onclose = () => {
      stopShare();
      loginBox.style.display = 'flex';
      controlsBox.style.display = 'none';
    };
  };

  btnShare.onclick = async () => {
    try {
      if (!navigator.mediaDevices || !navigator.mediaDevices.getDisplayMedia) {
        connStatus.textContent = 'Screen sharing requires HTTPS (use https://<pod-ip>:8443/join.html)';
        return;
      }
      localStream = await navigator.mediaDevices.getDisplayMedia({ video: { frameRate: 30 }, audio: true });
      pc = new RTCPeerConnection({ iceServers: [] });
      localStream.getTracks().forEach(t => {
        pc.addTrack(t, localStream);
        t.onended = () => stopShare();
      });
      pc.onicecandidate = (ev) => {
        if (ev.candidate && ws && ws.readyState === 1) {
          ws.send(JSON.stringify({ type: 'ice', candidate: ev.candidate }));
        }
      };
      const offer = await pc.createOffer();
      await pc.setLocalDescription(offer);
      ws.send(JSON.stringify({ type: 'offer', sdp: pc.localDescription }));
      btnShare.style.display = 'none';
      btnStop.style.display = 'inline-block';
      connStatus.textContent = 'Sharing screen live to Pod display';
    } catch (e) {
      connStatus.textContent = 'Share canceled: ' + e.message;
    }
  };

  function stopShare() {
    if (localStream) {
      localStream.getTracks().forEach(t => t.stop());
      localStream = null;
    }
    if (pc) {
      try { pc.close(); } catch (_) {}
      pc = null;
    }
    if (ws && ws.readyState === 1) {
      ws.send(JSON.stringify({ type: 'stop_share' }));
    }
    btnShare.style.display = 'inline-block';
    btnStop.style.display = 'none';
  }
  btnStop.onclick = stopShare;

  // Touchless annotation pad
  function normPt(ev) {
    const r = drawPad.getBoundingClientRect();
    const x = (ev.clientX - r.left) / r.width;
    const y = (ev.clientY - r.top) / r.height;
    return { x: Math.max(0, Math.min(1, x)), y: Math.max(0, Math.min(1, y)) };
  }
  drawPad.addEventListener('pointerdown', (ev) => {
    drawing = true;
    drawPad.setPointerCapture(ev.pointerId);
    lastPt = normPt(ev);
  });
  drawPad.addEventListener('pointermove', (ev) => {
    if (!drawing || !lastPt) return;
    const pt = normPt(ev);
    padCtx.strokeStyle = inkColor;
    padCtx.lineWidth = 3;
    padCtx.lineCap = 'round';
    padCtx.beginPath();
    padCtx.moveTo(lastPt.x * drawPad.width, lastPt.y * drawPad.height);
    padCtx.lineTo(pt.x * drawPad.width, pt.y * drawPad.height);
    padCtx.stroke();
    if (ws && ws.readyState === 1) {
      ws.send(JSON.stringify({ type: 'annotate', x0: lastPt.x, y0: lastPt.y, x1: pt.x, y1: pt.y, color: inkColor, width: 5 }));
    }
    lastPt = pt;
  });
  drawPad.addEventListener('pointerup', () => { drawing = false; lastPt = null; });

  document.querySelectorAll('[data-color]').forEach(b => {
    b.onclick = () => { inkColor = b.getAttribute('data-color'); };
  });
  document.getElementById('btnClearInk').onclick = () => {
    padCtx.clearRect(0, 0, drawPad.width, drawPad.height);
    if (ws && ws.readyState === 1) ws.send(JSON.stringify({ type: 'annotate_clear' }));
  };
  document.getElementById('btnHdmiMute').onclick = () => {
    fetch(`/api/hdmi/audio?mute=${hdmiMuted ? 0 : 1}`);
  };
  document.getElementById('btnHdmiPersistent').onclick = () => {
    const next = hdmiMode === 'persistent' ? 'standard' : 'persistent';
    fetch(`/api/hdmi/mode?mode=${next}`);
  };
  document.getElementById('btnCecOn').onclick = () => fetch('/api/cec/on');
  document.querySelectorAll('[data-edid]').forEach(b => {
    b.onclick = () => fetch('/api/hdmi/edid?profile=' + encodeURIComponent(b.getAttribute('data-edid')));
  });
  document.querySelectorAll('[data-disp]').forEach(b => {
    b.onclick = () => fetch('/api/display/mode?mode=' + encodeURIComponent(b.getAttribute('data-disp')));
  });
  document.querySelectorAll('[data-sink]').forEach(b => {
    b.onclick = () => fetch('/api/audio/sink?sink=' + encodeURIComponent(b.getAttribute('data-sink')));
  });
  document.getElementById('btnAirPlay').onclick = () => fetch(airplayOn ? '/api/airplay/stop' : '/api/airplay/start');
  document.getElementById('btnByom').onclick = () => {
    const nm = document.getElementById('nameInput').value.trim() || 'Host';
    fetch(byomOn ? '/api/byom/stop' : '/api/byom/start?host=' + encodeURIComponent(nm));
  };
})();
