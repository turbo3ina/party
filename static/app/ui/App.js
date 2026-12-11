(() => {
  const { createElement: h, useEffect, useState } = React;
  const html = htm.bind(h);

  function App() {
    const [observer, setObserver] = useState(false);
    const [online, setOnline] = useState(0);
    const [micOn, setMicOn] = useState(false);
    const [recInfo, setRecInfo] = useState('');
    const [recActive, setRecActive] = useState(false);
    const [recPanelOpen, setRecPanelOpen] = useState(false);
    const [recList, setRecList] = useState([]);
    const [recErr, setRecErr] = useState('');
    const [name, setName] = useState(localStorage.getItem('partyName') || '');
    const [joinOpen, setJoinOpen] = useState(true);
    const [joinErr, setJoinErr] = useState('');

    useEffect(() => {
      const update = () => {
        const st = window.__partyUIState || {};
        setObserver(!!st.observer);
        setOnline(st.online || 0);
        setMicOn(!!st.micOn);
        setRecInfo(st.recInfo || '');
        setRecActive(!!st.recActive);
        setJoinOpen(st.joinOpen !== false);
        setJoinErr(st.joinErr || '');
      };
      update();
      const t = setInterval(update, 120);
      return () => clearInterval(t);
    }, []);

    useEffect(() => {
      if (!recPanelOpen) return;
      (async () => {
        try {
          const r = await fetch('/api/rec/list');
          const items = await r.json();
          setRecList(items || []);
          setRecErr('');
        } catch {
          setRecErr('Не удалось загрузить список');
        }
      })();
    }, [recPanelOpen, recActive]);

    const send = (o) => window.__partySend && window.__partySend(o);
    const doJoin = () => {
      if (!observer) localStorage.setItem('partyName', name.trim());
      window.__partyJoin && window.__partyJoin(name.trim());
    };

    if (observer) return null;

    return html`
      <div id="ui-root">
        <div id="hud">
          🎄 Онлайн: <b id="online">${online}</b><br />
          Стрелки / WASD — ходить<br />
          Пробел — микрофон: <b id="micStatus" className=${micOn ? 'mic-on' : ''}>${micOn ? 'ВКЛ 🎙️' : 'ВЫКЛ'}</b><br />
          1 — танец<br />
          2 — бенгальский огонь<br />
          3 — шампанское<br />
        </div>

        <div id="recbar">
          <span id="recInfo">${recInfo}</span>
          <button id="recBtn" className=${recActive ? 'on' : ''} onClick=${() => send({ type: recActive ? 'rec_stop' : 'rec_start' })}>
            ${recActive ? '⏹ Остановить' : '⏺ Записать'}
          </button>
          <button id="filesBtn" onClick=${() => setRecPanelOpen(!recPanelOpen)}>📁 Записи</button>
        </div>

        <div id="recPanel" hidden=${!recPanelOpen}>
          <div className="rp-head">
            <b>Записи</b>
            <button id="recClose" onClick=${() => setRecPanelOpen(false)}>✕</button>
          </div>
          <div id="recList">
            ${recErr
              ? html`<div>${recErr}</div>`
              : recList.length === 0
                ? html`<div>Записей пока нет</div>`
                : recList.map((it) => {
                    const d = new Date(it.time);
                    const time = d.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' });
                    const size = it.size > 1048576 ? (it.size / 1048576).toFixed(1) + ' МБ' : Math.max(1, Math.round(it.size / 1024)) + ' КБ';
                    return html`
                      <div className="item" key=${it.name + '_' + it.time}>
                        <div><b>${time}</b> <small>${size}</small></div>
                        <a href=${'/api/rec/download?name=' + encodeURIComponent(it.name)} download=${it.name}>Скачать</a>
                      </div>
                    `;
                  })}
          </div>
        </div>

        <div id="join" style=${{ display: joinOpen ? 'flex' : 'none' }}>
          <div className="box">
            <h2>🎄 Корпоратив</h2>
            <div>Как тебя зовут?</div>
            <input
              id="name"
              maxLength="16"
              placeholder="Имя"
              autoComplete="off"
              value=${name}
              onInput=${(e) => setName(e.target.value)}
              onKeyDown=${(e) => e.key === 'Enter' && doJoin()}
            />
            <button id="go" onClick=${doJoin}>Войти</button>
            <div id="err">${joinErr}</div>
          </div>
        </div>
      </div>
    `;
  }

  ReactDOM.createRoot(document.getElementById('app')).render(h(App));
})();
