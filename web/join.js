(() => {
  const loginBox = document.getElementById('loginBox');
  const controlsBox = document.getElementById('controlsBox');
  const connStatus = document.getElementById('connStatus');
  const btnConnect = document.getElementById('btnConnect');
  const btnShare = document.getElementById('btnShare');
  const btnStop = document.getElementById('btnStop');
  const btnDisconnect = document.getElementById('btnDisconnect');
  const drawPad = document.getElementById('drawPad');
  const padCtx = drawPad.getContext('2d');

  let ws = null;
  let pc = null;
  let localStream = null;
  let inkColor = '#38bdf8';
  let drawing = false;
  let lastPt = null;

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
        if (!navigator.mediaDevices || !navigator.mediaDevices.getDisplayMedia) {
          btnShare.disabled = true;
          btnShare.style.opacity = '0.5';
          btnShare.textContent = 'Screen Share (Desktop Browser Only)';
          connStatus.textContent = `Connected as ${name} (Touchless Markup & Room Controls active; screen sharing requires a desktop browser)`;
        } else {
          btnShare.disabled = false;
          btnShare.style.opacity = '';
          btnShare.textContent = 'Share Screen (WebRTC)';
          connStatus.textContent = `Connected as ${name}`;
        }
        setTimeout(resizePad, 50);
      } else if (msg.type === 'state') {
        document.getElementById('joinRoom').textContent = msg.config.roomName;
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
      ws = null;
      const wrap = document.querySelector('.join-wrap');
      if (wrap) wrap.classList.remove('connected');
      loginBox.style.display = 'flex';
      controlsBox.style.display = 'none';
      if (!connStatus.textContent || connStatus.textContent.startsWith('Connected') || connStatus.textContent.startsWith('Sharing')) {
        connStatus.textContent = 'Disconnected. Enter the 4-digit Screen Key to reconnect.';
      }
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
  if (btnDisconnect) {
    btnDisconnect.onclick = () => {
      stopShare();
      connStatus.textContent = 'Disconnected. Enter the 4-digit Screen Key to reconnect.';
      if (ws) {
        const s = ws;
        ws = null;
        try { s.close(); } catch (_) {}
      }
      const wrap = document.querySelector('.join-wrap');
      if (wrap) wrap.classList.remove('connected');
      loginBox.style.display = 'flex';
      controlsBox.style.display = 'none';
    };
  }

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

  const qs = new URLSearchParams(location.search);
  const qName = (qs.get('name') || '').trim();
  const qPin = (qs.get('pin') || '').trim();
  if (qName) {
    document.getElementById('nameInput').value = qName;
  }
  if (qPin) {
    document.getElementById('pinInput').value = qPin;
    try { history.replaceState(null, '', location.pathname); } catch (_) {}
    btnConnect.click();
  }
})();
