(() => {
  'use strict';
  const root = document.querySelector('[data-reader]');
  if (!root) return;
  const indonesian = root.dataset.lang === 'id';
  const copy = (en, id) => indonesian ? id : en;
  const mushaf = root.querySelector('[data-mushaf]');
  const secondMushaf = root.querySelector('[data-mushaf-second]');
  const spreadEl = root.querySelector('.reader-spread');
  const spreadViewport = window.matchMedia('(min-width: 1050px)');
  const input = root.querySelector('#page-number');
  const surahSelect = root.querySelector('[data-surah-select]');
  const status = root.querySelector('[data-page-status]');
  const bookmarkStatus = root.querySelector('[data-bookmark-status]');
  const dialog = document.querySelector('[data-verse-dialog]');
  const bookmarkKey = 'hifzlink.reading-bookmark.v1';
  const bookmarksKey = 'hifzlink.reading-bookmarks.v2';
  const positionKey = 'hifzlink.reading-position.v1';
  const pencilBaseKey = 'hifzlink.pencil-marks.hafs-kfgqpc-1441.v1';
  const pencilOfferedKey = 'hifzlink.pencil-guest-offered.v1';
  const accountScope = root.dataset.readerAccountScope || '';
  const pencilKey = accountScope ? `${pencilBaseKey}:${accountScope}` : pencilBaseKey;
  const pencilPendingKey = accountScope ? `hifzlink.pencil-pending.v1:${accountScope}` : '';
  const accountPendingKey = accountScope ? `hifzlink.reader-pending.v1:${accountScope}` : '';
  const pencilEdition = 'hafs-kfgqpc-1441';
  const pencilStyleKey = `hifzlink.pencil-style.v1${accountScope ? ':' + accountScope : ''}`;
  const menu = document.querySelector('[data-reader-menu]');
  const account = root.dataset.readerAccount === 'true';
  let accountBookmarks = [], accountQueue = Promise.resolve(), accountReady = null;
  const pad = n => String(n).padStart(3, '0');
  const assetURL = n => `https://cdn.quran.ws/svg/pages/v1.1.1/hafs-kfqc/${pad(n)}.svg`;
  const pencilBase = 'https://cdn.quran.ws/svg/elements/v2.0.0/words/';
  const pageURL = n => `/quran?page=${n}&lang=${encodeURIComponent(root.dataset.lang)}`;
  const make = (name, attrs) => { const el = document.createElementNS('http://www.w3.org/2000/svg', name); for (const [key, value] of Object.entries(attrs)) el.setAttribute(key, value); return el; };
  let page = Number(root.dataset.page), selected = null, selectedPage = page, request = 0, start = null, blockClickUntil = 0, spread = false, preferredSurah = null, pageJuz = 0;
  let audioRepeat = 1, audioEnd = 0, audioPause = false;
  const audioCache = new Map();
  const pencilStyles = ['underline', 'highlight'], pencilColors = ['ink', 'red', 'blue'];
  const pencilInk = {stroke:'#58615c', fill:'#c2c8c5'};
  const pencilPalette = {
    red: {stroke:'#8f2219', fill:'#e6a49b'},
    blue: {stroke:'#2353cd', fill:'#a8bdea'}
  };
  // Earlier builds stored more colours; fold them into the current palette so
  // old marks stay readable instead of failing validation.
  const legacyPencilColors = {yellow:'red', green:'red', pink:'red', purple:'blue', orange:'red'};
  let pencilStyle = 'underline', pencilColor = 'ink';
  const pencilVerses = new Map(), pencilOverrides = new Map(), pencilVisuals = new Map();
  let pencilQueue = Promise.resolve(), pencilStorageProblem = false;
  const toolsButton = root.querySelector('[data-open-reader-menu]');
  const pencilStatus = root.querySelector('[data-pencil-status]');
  const markStyleButtons = [...dialog.querySelectorAll('[data-mark-style]')];
  const markColorButtons = [...dialog.querySelectorAll('[data-mark-color]')];
  const markToggle = dialog.querySelector('[data-mark-toggle]');
  const wordCard = document.querySelector('[data-word-card]');
  const wordColorButtons = [...wordCard.querySelectorAll('[data-word-color]')];
  const wordStyleButtons = [...wordCard.querySelectorAll('[data-word-style]')];
  const pencilWordText = new Map();
  const wordMeaningCache = new Map();
  const translationsPanel = root.querySelector('[data-page-translations]');
  const translationsList = root.querySelector('[data-translations-list]');
  const translationsStatus = root.querySelector('[data-translations-status]');
  const translationsToggle = document.querySelector('[data-toggle-translations]');
  const translationsKey = 'hifzlink.reader-translations.v1';
  const fullscreenToggle = document.querySelector('[data-toggle-fullscreen]');
  const fullscreenBar = root.querySelector('[data-fullscreen-bar]');
  const fullscreenPage = root.querySelector('[data-fs-page]');
  const fullscreenJuz = root.querySelector('[data-fs-juz]');
  const fullscreenKey = 'hifzlink.reader-fullscreen.v1';
  const phoneViewport = window.matchMedia('(max-width: 649px)');
  const juzRanges = (() => { try { return JSON.parse(root.dataset.readerJuz || '[]'); } catch (_) { return []; } })();
  let fullscreen = false, chromeTimer = null;
  const translationCache = new Map();
  let translationsOn = false, translationsRefs = [], pageTranslationRefs = [], translationsRequest = 0;
  let wordKey = null, wordTipTimer = null, wordStyle = 'underline';
  const verseForWord = key => key.split(':').slice(0, 2).join(':');
  const paintFor = color => pencilPalette[color] || pencilInk;
  const pencilStyleOK = style => pencilStyles.includes(style);
  function pencilMark(key) {
    const override = pencilOverrides.get(key);
    if (override) return override.marked ? {marked:true, style:override.style, color:override.color} : {marked:false, style:'underline', color:'ink'};
    const verse = pencilVerses.get(verseForWord(key));
    return verse ? {marked:true, style:verse.style, color:verse.color} : {marked:false, style:'underline', color:'ink'};
  }
  function renderMarkControls() {
    const mark = selected ? pencilVerses.get(selected) : null;
    const style = mark ? mark.style : pencilStyle, color = mark ? mark.color : pencilColor;
    markStyleButtons.forEach(button => button.setAttribute('aria-pressed', String(button.dataset.markStyle === style)));
    markColorButtons.forEach(button => button.setAttribute('aria-pressed', String(button.dataset.markColor === color)));
    if (markToggle) markToggle.textContent = mark ? copy('Remove mark', 'Hapus tanda') : copy('Mark verse', 'Tandai ayat');
  }
  function renderWordCard() {
    const mark = wordKey ? pencilMark(wordKey) : {marked:false, color:'ink'};
    wordStyleButtons.forEach(button => button.setAttribute('aria-pressed', String(button.dataset.wordStyle === wordStyle)));
    wordColorButtons.forEach(button => button.setAttribute('aria-pressed', String(button.dataset.wordColor === (mark.marked ? mark.color : 'none'))));
  }
  function setVerseMark(verse, marked, style, color) {
    writePencilChange(state => {
      if (marked) state.verses.set(verse, {style, color});
      else state.verses.delete(verse);
      for (const key of state.overrides.keys()) if (verseForWord(key) === verse) state.overrides.delete(key);
      return {kind:'verse', value:verse, marked, style, color};
    });
  }
  function setWordMark(key, color) {
    const none = !color || color === 'none';
    const style = wordStyle;
    writePencilChange(state => {
      state.overrides.set(key, {marked:!none, style, color: none ? 'ink' : color});
      return {kind:'word', value:key, marked:!none, style, color: none ? 'ink' : color};
    });
    renderWordCard();
  }
  function hideWordTip() {
    const tip = document.querySelector('[data-word-tip]');
    if (tip) { tip.hidden = true; tip.textContent = ''; }
    if (wordTipTimer) { clearTimeout(wordTipTimer); wordTipTimer = null; }
  }
  function readTranslationsPreference() {
    try { return localStorage.getItem(translationsKey) === '1'; } catch (_) { return false; }
  }
  function storeTranslationsPreference() {
    try { localStorage.setItem(translationsKey, translationsOn ? '1' : '0'); } catch (_) { /* The choice still applies for this page. */ }
  }
  const fullscreenActive = () => fullscreen && phoneViewport.matches;
  function readFullscreenPreference() { try { return localStorage.getItem(fullscreenKey) !== '0'; } catch (_) { return true; } }
  function storeFullscreenPreference() { try { localStorage.setItem(fullscreenKey, fullscreen ? '1' : '0'); } catch (_) { /* The choice still applies for this page. */ } }
  function hideReaderChrome() {
    delete document.documentElement.dataset.readerChrome;
    if (chromeTimer) { clearTimeout(chromeTimer); chromeTimer = null; }
  }
  function showReaderChrome() {
    if (!fullscreenActive()) return;
    document.documentElement.dataset.readerChrome = 'shown';
    if (chromeTimer) clearTimeout(chromeTimer);
    chromeTimer = setTimeout(hideReaderChrome, 4000);
  }
  function renderFullscreenState() {
    if (fullscreen) document.documentElement.dataset.readerFullscreen = 'true';
    else delete document.documentElement.dataset.readerFullscreen;
    if (!fullscreenActive()) hideReaderChrome();
    if (fullscreenBar) fullscreenBar.hidden = !fullscreenActive();
    if (fullscreenToggle) {
      fullscreenToggle.setAttribute('aria-pressed', String(fullscreen));
      fullscreenToggle.textContent = fullscreen ? copy('Full screen: on', 'Mode penuh: aktif') : copy('Full screen: off', 'Mode penuh: mati');
    }
  }
  function setFullscreen(next) { fullscreen = next; storeFullscreenPreference(); renderFullscreenState(); }
  function renderTranslationsState() {
    if (translationsToggle) {
      translationsToggle.setAttribute('aria-pressed', String(translationsOn));
      translationsToggle.textContent = translationsOn ? copy('Page translation: on', 'Terjemahan halaman: aktif') : copy('Page translation: off', 'Terjemahan halaman: mati');
    }
    if (!translationsPanel) return;
    translationsPanel.hidden = !translationsOn;
    if (!translationsOn) {
      translationsList?.replaceChildren();
      if (translationsStatus) translationsStatus.textContent = '';
    }
  }
  function translationItem(ref, surahName, text) {
    const item = document.createElement('li'), label = document.createElement('span'), body = document.createElement('p');
    label.className = 'reader-translation-ref';
    label.textContent = surahName ? `${surahName} · ${ref}` : ref;
    body.textContent = text;
    item.append(label, body);
    return item;
  }
  function renderTranslationList(lang) {
    if (!translationsList) return;
    const items = translationsRefs.map(ref => {
      const verse = translationCache.get(`${lang}:${ref}`);
      return verse ? translationItem(ref, verse.surah_name || '', verse.translation || '') : null;
    }).filter(Boolean);
    translationsList.replaceChildren(...items);
    if (translationsStatus && !items.length) translationsStatus.textContent = copy('Translation is not available for this page.', 'Terjemahan belum tersedia untuk halaman ini.');
  }
  async function renderPageTranslations(refs) {
    pageTranslationRefs = refs;
    translationsRefs = refs.map(ref => `${ref.surah}:${ref.ayah}`);
    if (!translationsOn || !translationsPanel) return;
    const lang = root.dataset.lang === 'id' ? 'id' : 'en';
    const request = ++translationsRequest;
    translationsPanel.hidden = false;
    if (!translationsRefs.length) {
      translationsList?.replaceChildren();
      if (translationsStatus) translationsStatus.textContent = copy('Page translation is not available for this page.', 'Terjemahan halaman belum tersedia untuk halaman ini.');
      return;
    }
    const missing = translationsRefs.filter(ref => !translationCache.has(`${lang}:${ref}`));
    if (!missing.length) {
      if (translationsStatus) translationsStatus.textContent = '';
      renderTranslationList(lang);
      return;
    }
    translationsList?.replaceChildren();
    if (translationsStatus) translationsStatus.textContent = copy('Loading translation…', 'Memuat terjemahan…');
    try {
      const response = await fetch(`/api/translations?lang=${lang}&refs=${encodeURIComponent(missing.join(','))}`);
      if (!response.ok) throw new Error('Translation unavailable');
      const data = await response.json();
      for (const verse of data.verses || []) {
        if (!verse || typeof verse.verse !== 'string' || typeof verse.translation !== 'string') continue;
        translationCache.set(`${lang}:${verse.verse}`, verse);
      }
    } catch (_) {
      if (request === translationsRequest && translationsOn && translationsStatus) {
        translationsStatus.textContent = copy('Page translation could not be loaded.', 'Terjemahan halaman tidak dapat dimuat.');
      }
      return;
    }
    if (request !== translationsRequest || !translationsOn) return;
    if (translationsStatus) translationsStatus.textContent = '';
    renderTranslationList(lang);
  }
  function setTranslations(on) {
    translationsOn = on;
    translationsRequest += 1;
    storeTranslationsPreference();
    renderTranslationsState();
    if (on) renderPageTranslations(pageTranslationRefs);
  }
  function showWordTip(hit, text) {
    const tip = document.querySelector('[data-word-tip]');
    if (!tip) return;
    const rect = hit.getBoundingClientRect();
    tip.textContent = text;
    tip.hidden = false;
    tip.style.left = `${Math.round(rect.left + rect.width / 2)}px`;
    tip.style.top = `${Math.round(rect.top)}px`;
    if (wordTipTimer) clearTimeout(wordTipTimer);
    wordTipTimer = setTimeout(hideWordTip, 3200);
  }
  async function loadWordMeanings(verse) {
    const lang = root.dataset.lang === 'id' ? 'id' : 'en';
    const cacheKey = `${verse}:${lang}`;
    if (wordMeaningCache.has(cacheKey)) return wordMeaningCache.get(cacheKey);
    const [surah, ayah] = verse.split(':');
    const response = await fetch(`/api/words/${surah}/${ayah}?lang=${lang}`);
    if (!response.ok) throw new Error('Word meanings unavailable');
    const data = await response.json();
    const words = new Map((data.words || [])
      .filter(word => Number.isInteger(word.w) && typeof word.translation === 'string')
      .map(word => [word.w, word]));
    wordMeaningCache.set(cacheKey, words);
    return words;
  }
  async function openWordCard(key) {
    const verse = verseForWord(key), position = Number(key.split(':')[2]);
    wordKey = key;
    hideWordTip();
    const existing = pencilMark(key);
    wordStyle = existing.marked ? existing.style : pencilStyle;
    const meaning = document.querySelector('[data-word-meaning]');
    document.querySelector('[data-word-text]').textContent = pencilWordText.get(key) || copy('Word', 'Kata');
    document.querySelector('[data-word-meta]').textContent = `${copy('Verse', 'Ayat')} ${verse}`;
    if (meaning) { meaning.hidden = true; meaning.textContent = ''; }
    renderWordCard();
    if (!wordCard.open) wordCard.showModal();
    try {
      const words = await loadWordMeanings(verse);
      const word = words.get(position);
      if (wordKey === key && word && word.translation && meaning) {
        meaning.textContent = word.translation;
        meaning.hidden = false;
      }
    } catch (_) { /* The card still offers marks without a meaning. */ }
  }
  function paintPencilVisual(key) {
    const visual = pencilVisuals.get(key);
    if (!visual) return;
    const mark = pencilMark(key), paint = paintFor(mark.color);
    visual.line.setAttribute('visibility', mark.marked && mark.style === 'underline' ? 'visible' : 'hidden');
    visual.highlight.setAttribute('visibility', mark.marked && mark.style === 'highlight' ? 'visible' : 'hidden');
    // Inline custom properties beat the stylesheet defaults, so the chosen
    // colour actually reaches the mark instead of the plain pencil grey.
    visual.line.style.setProperty('--mark-stroke', paint.stroke);
    visual.highlight.style.setProperty('--mark-fill', paint.fill);
  }
  function updatePencil() {
    root.querySelectorAll('.pencil-word').forEach(hit => paintPencilVisual(hit.dataset.key));
    renderMarkControls();
    renderWordCard();
  }
  function renderPencilStyle() { renderMarkControls(); }
  function storePencilStyle() {
    try { localStorage.setItem(pencilStyleKey, JSON.stringify({style:pencilStyle, color:pencilColor})); } catch (_) { /* Style still applies for this page. */ }
  }
  function setPencilStyle(style, color) {
    if (pencilStyleOK(style)) pencilStyle = style;
    if (pencilColors.includes(color)) pencilColor = color;
    storePencilStyle();
    if (selected && pencilVerses.has(selected)) setVerseMark(selected, true, pencilStyle, pencilColor);
    renderMarkControls();
  }
  function pencilNotice(message) { pencilStatus.hidden = !message; pencilStatus.textContent = message || ''; }
  const pencilError = () => copy('Pencil marks could not be saved or read. Check browser storage and try again; existing marks have not been overwritten.', 'Tanda pensil tidak dapat disimpan atau dibaca. Periksa penyimpanan browser dan coba lagi; tanda yang ada tidak ditimpa.');
  const pencilPendingError = () => copy('Pencil marks are saved on this device but not yet in your account. They will be sent again when the connection works.', 'Tanda pensil tersimpan di perangkat ini tetapi belum masuk akun. Akan dicoba lagi saat koneksi pulih.');
  const pencilAccountError = () => copy('Pencil marks from your account could not be loaded. Marks on this device are kept; try again when the connection works.', 'Tanda pensil dari akun tidak dapat dimuat. Tanda di perangkat ini tetap ada; coba lagi saat koneksi pulih.');
  const verseKeyPattern = /^[1-9]\d{0,2}:[1-9]\d{0,2}$/;
  const wordKeyPattern = /^[1-9]\d{0,2}:[1-9]\d{0,2}:[1-9]\d{0,2}$/;
  const currentPencilColor = color => pencilColors.includes(color) ? color : (legacyPencilColors[color] || 'ink');
  const pencilEntry = (style, color) => ({style: pencilStyleOK(style) ? style : 'underline', color: currentPencilColor(color)});
  function readPencil(key = pencilKey) {
    const raw = localStorage.getItem(key);
    if (raw === null) return {verses:new Map(), overrides:new Map()};
    const data = JSON.parse(raw);
    if (!data || data.edition !== pencilEdition || !Array.isArray(data.verses) || !Array.isArray(data.overrides)) throw new Error('Invalid pencil marks');
    const verses = new Map(), overrides = new Map();
    if (data.version === 1) {
      // Version 1 stored a plain pencil without style or colour.
      if (!data.verses.every(verse => typeof verse === 'string' && verseKeyPattern.test(verse))) throw new Error('Invalid pencil marks');
      if (!data.overrides.every(item => Array.isArray(item) && item.length === 2 && typeof item[0] === 'string' && wordKeyPattern.test(item[0]) && typeof item[1] === 'boolean')) throw new Error('Invalid pencil marks');
      data.verses.forEach(verse => verses.set(verse, {style:'underline', color:'ink'}));
      data.overrides.forEach(([word, marked]) => overrides.set(word, {marked, style:'underline', color:'ink'}));
    } else if (data.version === 2) {
      if (!data.verses.every(item => Array.isArray(item) && item.length === 3 && typeof item[0] === 'string' && verseKeyPattern.test(item[0]) && pencilStyleOK(item[1]) && currentPencilColor(item[2]))) throw new Error('Invalid pencil marks');
      if (!data.overrides.every(item => Array.isArray(item) && item.length === 4 && typeof item[0] === 'string' && wordKeyPattern.test(item[0]) && typeof item[1] === 'boolean' && pencilStyleOK(item[2]) && currentPencilColor(item[3]))) throw new Error('Invalid pencil marks');
      data.verses.forEach(([verse, style, color]) => verses.set(verse, {style, color: currentPencilColor(color)}));
      data.overrides.forEach(([word, marked, style, color]) => overrides.set(word, {marked, style, color: currentPencilColor(color)}));
    } else throw new Error('Invalid pencil marks');
    if (new Set(data.verses.map(item => item[0] ?? item)).size !== data.verses.length || new Set(data.overrides.map(item => item[0])).size !== data.overrides.length) throw new Error('Invalid pencil marks');
    return {verses, overrides};
  }
  const pencilJSON = state => JSON.stringify({
    version:2,
    edition:pencilEdition,
    verses:[...state.verses].map(([verse, mark]) => [verse, mark.style, mark.color]),
    overrides:[...state.overrides].map(([word, mark]) => [word, mark.marked, mark.style, mark.color])
  });
  function applyPencil(state) {
    pencilVerses.clear(); state.verses.forEach((mark, verse) => pencilVerses.set(verse, mark));
    pencilOverrides.clear(); state.overrides.forEach((mark, word) => pencilOverrides.set(word, mark));
    updatePencil();
  }
  // Account state is read defensively so one malformed entry cannot drop the rest.
  function pencilFromAccount(pencil) {
    const state = {verses:new Map(), overrides:new Map()};
    if (!pencil || !Array.isArray(pencil.verses) || !Array.isArray(pencil.words)) return state;
    for (const verse of pencil.verses) {
      if (!verse || typeof verse.verse !== 'string' || !verseKeyPattern.test(verse.verse)) continue;
      state.verses.set(verse.verse, pencilEntry(verse.style, verse.color));
    }
    for (const word of pencil.words) {
      if (!word || typeof word.key !== 'string' || !wordKeyPattern.test(word.key) || typeof word.marked !== 'boolean') continue;
      state.overrides.set(word.key, {marked:word.marked, ...pencilEntry(word.style, word.color)});
    }
    return state;
  }
  function cachePencil(state) {
    try { localStorage.setItem(pencilKey, pencilJSON(state)); } catch (_) { pencilStorageProblem = true; pencilNotice(pencilError()); }
  }
  function refreshPencilFromStorage() {
    try { applyPencil(readPencil()); pencilStorageProblem = false; pencilNotice(''); return true; }
    catch (_) { pencilStorageProblem = true; pencilNotice(pencilError()); return false; }
  }
  function readPencilPending() {
    if (!pencilPendingKey) return [];
    try {
      const list = JSON.parse(localStorage.getItem(pencilPendingKey));
      if (!Array.isArray(list)) return [];
      return list.filter(item => item && (item.kind === 'verse' ? verseKeyPattern.test(item.value) : item.kind === 'word' && wordKeyPattern.test(item.value)) && typeof item.marked === 'boolean' && pencilStyleOK(item.style) && currentPencilColor(item.color))
        .map(item => ({...item, color: currentPencilColor(item.color)}));
    } catch (_) { return []; }
  }
  function writePencilPending(list) {
    if (!pencilPendingKey) return;
    try { localStorage.setItem(pencilPendingKey, JSON.stringify(list)); } catch (_) { pencilStorageProblem = true; pencilNotice(pencilError()); }
  }
  const sameMark = (a, b) => a.kind === b.kind && a.value === b.value && a.marked === b.marked && a.style === b.style && a.color === b.color;
  function queuePencilPending(mark) {
    const list = readPencilPending().filter(item => item.kind !== mark.kind || item.value !== mark.value);
    list.push(mark); writePencilPending(list);
  }
  async function syncPencil(mark) {
    const fields = {kind:mark.kind, value:mark.value, marked:mark.marked ? '1' : '0', style:mark.style, color:mark.color};
    try {
      // Direct request: pending writes are flushed from inside accountReady, so
      // queuing behind accountReady here would wait on itself.
      await accountRequest('pencil_set', fields);
      const list = readPencilPending(), kept = list.filter(item => !sameMark(item, mark));
      if (kept.length !== list.length) writePencilPending(kept);
      return true;
    } catch (_) {
      queuePencilPending(mark);
      pencilNotice(pencilPendingError());
      return false;
    }
  }
  // Failed writes are retried in order before the account state is read again.
  async function flushPencilPending() {
    for (const mark of readPencilPending()) await syncPencil(mark);
  }
  function writePencilChange(change) {
    const operation = async () => {
      let posted = null;
      const commit = () => {
        const state = readPencil();
        posted = change(state) || null;
        localStorage.setItem(pencilKey, pencilJSON(state));
        applyPencil(state); pencilStorageProblem = false; pencilNotice('');
      };
      if (navigator.locks?.request) await navigator.locks.request(pencilKey, commit);
      else commit();
      if (posted && account) await syncPencil(posted);
    };
    const task = pencilQueue.then(operation);
    pencilQueue = task.catch(() => { pencilStorageProblem = true; pencilNotice(pencilError()); });
  }
  function activateHit(hit, action) {
    hit.addEventListener('click', () => { if (Date.now() >= blockClickUntil) action(); });
    hit.addEventListener('keydown', event => { if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); action(); } });
  }
  // Tapping a word opens its verse popup; holding it opens the word card, like
  // the reference reader. Marking lives in the popup or the card, never in a
  // separate reading mode.
  function bindPencilWord(hit, key, pageNumber) {
    const [surah, ayah] = key.split(':').map(Number);
    let timer = null, held = false;
    const cancel = () => { if (timer) { clearTimeout(timer); timer = null; } };
    hit.addEventListener('pointerdown', event => {
      if (event.pointerType === 'mouse' && event.button !== 0) return;
      held = false;
      cancel();
      timer = setTimeout(() => { timer = null; held = true; openWordCard(key); }, 550);
    });
    for (const type of ['pointerup', 'pointerleave', 'pointercancel', 'pointermove']) hit.addEventListener(type, cancel);
    let clickTimer = null;
    hit.addEventListener('click', event => {
      if (held) { held = false; return; }
      if (Date.now() < blockClickUntil) return;
      // Pointer taps should not leave a keyboard focus ring around the word.
      if (event.detail > 0) hit.blur();
      if (event.detail > 1) {
        if (clickTimer) { clearTimeout(clickTimer); clickTimer = null; }
        openWordCard(key);
        return;
      }
      if (clickTimer) clearTimeout(clickTimer);
      clickTimer = setTimeout(async () => {
        clickTimer = null;
        try {
          const words = await loadWordMeanings(verseForWord(key));
          const word = words.get(Number(key.split(':')[2]));
          if (!word || !word.translation) throw new Error('No meaning');
          showWordTip(hit, word.translation);
        } catch (_) {
          openVerse(surah, ayah, pageNumber);
        }
      }, 230);
    });
    hit.addEventListener('keydown', event => {
      if (event.key !== 'Enter' && event.key !== ' ') return;
      event.preventDefault();
      // Shift+Enter reaches the word card for keyboard users.
      if (event.shiftKey) openWordCard(key);
      else openVerse(surah, ayah, pageNumber);
    });
  }
  async function loadPencil(target, pageNumber, current) {
    if (target.querySelector('.pencil-overlay') || target.dataset.pencilLoading === String(current)) return;
    target.dataset.pencilLoading = String(current);
    try {
      const id = pad(pageNumber);
      const [art, sidecar] = await Promise.all([
        fetch(`${pencilBase}pages/${id}.svg`, {credentials:'omit'}),
        fetch(`${pencilBase}index/by-page/${id}.json`, {credentials:'omit'})
      ]);
      if (!art.ok || !sidecar.ok) throw new Error('Pencil source unavailable');
      const source = new DOMParser().parseFromString(await art.text(), 'image/svg+xml').documentElement;
      const viewBox = source.getAttribute('viewBox'), data = await sidecar.json();
      if (source.localName !== 'svg' || source.getAttribute('data-edition') !== 'kfgqpc-1441' || !viewBox || !/^[-+\d.eE\s,]+$/.test(viewBox) || data.page !== pageNumber || !Array.isArray(data.words) || !data.words.length) throw new Error('Invalid pencil source');
      const refs = new Set(Array.from(target.querySelectorAll('.mushaf-verse')).map(hit => hit.dataset.ref));
      const words = data.words, bottoms = new Map();
      for (const word of words) {
        if (!/^[1-9]\d{0,2}:[1-9]\d{0,2}:[1-9]\d{0,2}$/.test(word.word_key) || !refs.has(verseForWord(word.word_key)) || !Number.isInteger(word.line) || !Array.isArray(word.box) || word.box.length !== 4 || !word.box.every(Number.isFinite)) throw new Error('Invalid word geometry');
        const [x0,y0,x1,y1] = word.box;
        if (x1 <= x0 || y1 <= y0) throw new Error('Invalid word box');
        bottoms.set(word.line, Math.max(bottoms.get(word.line) ?? -Infinity, y1));
      }
      if (current !== request || target.dataset.readerPage !== String(pageNumber)) return;
      const layer = make('svg', {viewBox, class:'pencil-overlay', role:'group', 'aria-label':copy('Pencil marks','Tanda pensil')});
      const marks = make('g', {}), hits = make('g', {}); layer.append(marks,hits);
      for (const [key, visual] of pencilVisuals) if (!visual.line.isConnected) pencilVisuals.delete(key);
      for (const word of words) {
        const [x0,y0,x1,y1] = word.box, y = bottoms.get(word.line) + 2;
        const group = make('g', {'data-key':word.word_key});
        const line = make('line', {x1:x0,y1:y,x2:x1,y2:y,class:'pencil-line',visibility:'hidden'});
        const highlight = make('rect', {x:x0,y:y0,width:x1-x0,height:y1-y0,class:'pencil-highlight',visibility:'hidden'});
        group.append(line,highlight); marks.append(group);
        pencilVisuals.set(word.word_key, {line, highlight});
        pencilWordText.set(word.word_key, word.qpc || word.rasm_imlai || '');
        const hit = make('rect', {x:x0,y:y0,width:x1-x0,height:y1-y0,tabindex:'0',role:'button','aria-label':`${copy('Open verse','Buka ayat')} ${verseForWord(word.word_key)}`,class:'pencil-hit pencil-word','data-key':word.word_key});
        bindPencilWord(hit, word.word_key, pageNumber); hits.append(hit);
      }
      target.append(layer);
      const markerRefs = new Set();
      for (const marker of source.querySelectorAll('g.ayah-mark[data-ayah-key]')) {
        const verse = marker.getAttribute('data-ayah-key'), ornament = marker.querySelector('g.ayah-mark-ornament'), shapePath = ornament?.querySelector('path'), d = shapePath?.getAttribute('d');
        if (!refs.has(verse) || !ornament || !d || !/^[MmLlHhVvCcSsQqTtAaZz\d\s,.eE+\-]+$/.test(d)) throw new Error('Invalid verse marker');
        const wrapper = make('g', {visibility:'hidden'}), shape = make('path', {d});
        let parent = wrapper; const ancestors = [];
        for (let node = ornament; node && node !== source; node = node.parentElement) ancestors.unshift(node);
        for (const node of ancestors) {
          const transform = node.getAttribute('transform');
          if (transform && !/^[a-zA-Z0-9.,+\-\s()]+$/.test(transform)) throw new Error('Invalid marker transform');
          if (transform) { const group = make('g', {transform}); parent.append(group); parent = group; }
        }
        parent.append(shape); layer.append(wrapper);
        const bounds = wrapper.getBBox(); wrapper.remove();
        if (![bounds.x,bounds.y,bounds.width,bounds.height].every(Number.isFinite) || bounds.width <= 0 || bounds.height <= 0) throw new Error('Invalid marker bounds');
        const hit = make('rect', {x:bounds.x,y:bounds.y,width:bounds.width,height:bounds.height,tabindex:'0',role:'button','aria-label':`${copy('Open verse','Buka ayat')} ${verse}`,class:'pencil-hit pencil-verse','data-verse':verse});
        activateHit(hit, () => { const [surah, ayah] = verse.split(':').map(Number); openVerse(surah, ayah, pageNumber); }); hits.append(hit); markerRefs.add(verse);
      }
      if (markerRefs.size !== refs.size || [...refs].some(ref => !markerRefs.has(ref))) throw new Error('Missing verse marker');
      updatePencil();
    } catch (_) {
      if (current === request && target.dataset.readerPage === String(pageNumber)) {
        target.querySelector('.pencil-overlay')?.remove();
        pencilNotice(copy('Marks could not load on this page. Try again.', 'Tanda tidak dapat dimuat di halaman ini. Coba lagi.'));
      }
    } finally { if (target.dataset.pencilLoading === String(current)) delete target.dataset.pencilLoading; }
  }
  // Load the pencil layer on visible pages that do not have one yet.
  function refreshPencilLayers() {
    for (const target of [mushaf, secondMushaf]) {
      if (target.hidden) continue;
      const n = Number(target.dataset.readerPage);
      if (validPage(n)) loadPencil(target, n, request);
    }
  }
  const hasSecondPage = () => spread && spreadViewport.matches && page < 604;
  const pageStep = () => hasSecondPage() ? 2 : 1;
  const validPage = n => Number.isInteger(n) && n >= 1 && n <= 604;
  const validBookmark = b => b && validPage(b.page) && (b.verse === null || (typeof b.verse === 'string' && /^[1-9]\d{0,2}:[1-9]\d{0,2}$/.test(b.verse)));
  let continuePage = null, initialLoad = true, positionChanged = false;
  function newReaderID() { const bytes = crypto.getRandomValues(new Uint8Array(16)); return Array.from(bytes, b => b.toString(16).padStart(2,'0')).join(''); }
  function readBookmarks() {
    const stored = localStorage.getItem(bookmarksKey);
    let list;
    if (stored !== null) {
      list = JSON.parse(stored);
      if (!Array.isArray(list) || !list.every(validBookmark)) throw new Error('Invalid bookmarks');
    } else {
      const legacy = JSON.parse(localStorage.getItem(bookmarkKey));
      if (legacy && !validBookmark(legacy)) throw new Error('Invalid legacy bookmark');
      list = legacy ? [legacy] : [];
    }
    let changed = stored === null;
    list = list.map(b => { if (!b.id) { changed = true; return {...b, id:newReaderID()}; } if (!/^[a-f0-9]{32}$/.test(b.id)) throw new Error('Invalid bookmark ID'); return b; });
    if (changed) localStorage.setItem(bookmarksKey, JSON.stringify(list));
    return list;
  }
  async function accountRequest(action, fields = {}) {
    const body = new URLSearchParams({action, csrf_token: root.dataset.readerCsrf, ...fields});
    const response = await fetch('/api/reader-state', {method:'POST', body});
    if (!response.ok) throw new Error('Account update failed');
  }
  async function refreshAccount() {
    const response = await fetch('/api/reader-state', {cache:'no-store'});
    if (!response.ok) throw new Error('Account unavailable');
    const state = await response.json();
    accountBookmarks = withPendingBookmarks(state.bookmarks.map(b => ({page:b.page, verse:b.verse || null})));
    // Pending writes are still unsynced, so the account copy would hide them.
    if (!readPencilPending().length) {
      const pencil = pencilFromAccount(state.pencil);
      cachePencil(pencil); applyPencil(pencil); refreshPencilLayers();
    }
    return state;
  }
  // Guest marks reach an account once per browser. Marks added as a guest later
  // are offered on the next sign-in, while account marks never move sideways to
  // another account on the same browser.
  function readOfferedPencil() {
    try {
      const list = JSON.parse(localStorage.getItem(pencilOfferedKey));
      return new Set(Array.isArray(list) ? list.filter(item => typeof item === 'string') : []);
    } catch (_) { return new Set(); }
  }
  async function importGuestPencil(client) {
    const guest = readPencil(pencilBaseKey), offered = readOfferedPencil();
    const verses = [...guest.verses].filter(([verse]) => !offered.has(`v:${verse}`)).map(([verse, mark]) => ({verse, style:mark.style, color:mark.color}));
    const words = [...guest.overrides].filter(([key, mark]) => mark.marked && !offered.has(`w:${key}`)).map(([key, mark]) => ({key, marked:true, style:mark.style, color:mark.color}));
    if (!verses.length && !words.length) return;
    for (let i = 0; i < Math.max(verses.length, words.length); i += 500) {
      await accountRequest('pencil_import', {client_id:client, verses:JSON.stringify(verses.slice(i, i + 500)), words:JSON.stringify(words.slice(i, i + 500))});
    }
    verses.forEach(item => offered.add(`v:${item.verse}`));
    words.forEach(item => offered.add(`w:${item.key}`));
    try { localStorage.setItem(pencilOfferedKey, JSON.stringify([...offered])); } catch (_) { pencilStorageProblem = true; }
  }
  if (account) {
    accountReady = (async () => {
      const bookmarks = readBookmarks();
      let client = localStorage.getItem('hifzlink.reader-client.v1');
      if (!client) { client = newReaderID(); localStorage.setItem('hifzlink.reader-client.v1', client); }
      const previous = JSON.parse(localStorage.getItem(positionKey));
      const imports = bookmarks.map(b => ({id:b.id, page:b.page, verse:b.verse || ''}));
      const initialPosition = String(previous && validPage(previous.page) ? previous.page : 0);
      // Keep each form comfortably below the server's request size limit.
      for (let i = 0; i < Math.max(1, imports.length); i += 100) {
        await accountRequest('import', {client_id:client, page:initialPosition, bookmarks:JSON.stringify(imports.slice(i, i + 100))});
      }
      await importGuestPencil(client);
      await flushPencilPending();
      await flushAccountPending();
      const state = await refreshAccount();
      if (!positionChanged && validPage(state.page)) continuePage = state.page;
    })();
    accountReady.catch(() => { pencilNotice(pencilAccountError()); });
  }
  function queueAccount(action) {
    const task = accountQueue.then(async () => { await accountReady; await action(); });
    accountQueue = task.catch(() => {});
    return task;
  }
  const accountPendingNotice = () => copy('Saved on this device. It will sync to your account when the connection works.', 'Tersimpan di perangkat ini. Akan disinkronkan ke akun saat koneksi pulih.');
  const statusTarget = () => dialog.open ? document.querySelector('[data-verse-status]') : menu.open ? menu.querySelector('[data-menu-status]') : bookmarkStatus;
  function readAccountPending() {
    if (!accountPendingKey) return [];
    try {
      const list = JSON.parse(localStorage.getItem(accountPendingKey));
      if (!Array.isArray(list)) return [];
      return list.filter(op => {
        if (!op || !validPage(op.page)) return false;
        if (op.kind === 'position') return true;
        if (op.kind !== 'bookmark-add' && op.kind !== 'bookmark-del') return false;
        return op.verse === null || (typeof op.verse === 'string' && /^[1-9]\d{0,2}:[1-9]\d{0,2}$/.test(op.verse));
      });
    } catch (_) { return []; }
  }
  function writeAccountPending(list) {
    if (!accountPendingKey) return;
    try { localStorage.setItem(accountPendingKey, JSON.stringify(list.slice(-200))); } catch (_) { /* The failed write is already reported. */ }
  }
  function queueAccountPending(op) {
    const list = readAccountPending().filter(item => op.kind === 'position'
      ? item.kind !== 'position'
      : item.kind !== op.kind || item.page !== op.page || item.verse !== op.verse);
    list.push(op);
    writeAccountPending(list);
  }
  async function sendAccountPending(op) {
    if (op.kind === 'position') return accountRequest('position', {page:String(op.page)});
    if (op.kind === 'bookmark-add') return accountRequest('add', {page:String(op.page), verse:op.verse || ''});
    return accountRequest('delete', {page:String(op.page), verse:op.verse || ''});
  }
  // Queued account writes replay in order; the first failure keeps the rest.
  async function flushAccountPending() {
    const list = readAccountPending();
    let sent = 0;
    while (sent < list.length) {
      try { await sendAccountPending(list[sent]); } catch (_) { break; }
      sent += 1;
    }
    if (sent) writeAccountPending(list.slice(sent));
    return sent === list.length;
  }
  // The account list comes from the server, so queued changes are re-applied
  // for display until they are sent.
  function withPendingBookmarks(list) {
    for (const op of readAccountPending()) {
      if (op.kind === 'bookmark-add' && !list.some(b => b.page === op.page && b.verse === op.verse)) list.push({page:op.page, verse:op.verse});
      if (op.kind === 'bookmark-del') {
        const index = list.findIndex(b => b.page === op.page && b.verse === op.verse);
        if (index >= 0) list.splice(index, 1);
      }
    }
    return list;
  }
  function storageError(target) { target.textContent = copy('Could not access reading data. Check your connection or browser storage and reload.', 'Data bacaan tidak dapat diakses. Periksa koneksi atau penyimpanan browser, lalu muat ulang.'); }
  async function saveBookmark(verse, bookmarkPage = page) {
    const entry = {page: bookmarkPage, verse: verse || null};
    try {
      if (account) {
        try {
          await queueAccount(async () => { await accountRequest('add', {page:String(bookmarkPage), verse:verse || ''}); await refreshAccount(); });
        } catch (_) {
          // Keep the bookmark usable and retry it later instead of losing it.
          queueAccountPending({kind:'bookmark-add', ...entry});
          if (!accountBookmarks.some(b => b.page === entry.page && b.verse === entry.verse)) accountBookmarks.push(entry);
          statusTarget().textContent = accountPendingNotice();
          return true;
        }
      } else {
      const list = readBookmarks();
      if (!list.some(b => b.page === bookmarkPage && b.verse === (verse || null))) list.push({id:newReaderID(), page: bookmarkPage, verse: verse || null});
      localStorage.setItem(bookmarksKey, JSON.stringify(list));
      }
      bookmarkStatus.textContent = copy(`Bookmark saved: ${verse || 'page ' + bookmarkPage}.`, `Penanda disimpan: ${verse || 'halaman ' + bookmarkPage}.`);
      return true;
    } catch (_) { storageError(statusTarget()); return false; }
  }
  async function renderMenu() {
    const list = menu.querySelector('[data-bookmark-list]'), message = menu.querySelector('[data-menu-status]');
    const resume = menu.querySelector('[data-continue-reading]');
    resume.hidden = true;
    list.replaceChildren(); message.textContent = '';
    try {
      if (account) await queueAccount(async () => { const state = await refreshAccount(); if (validPage(state.page)) continuePage = state.page; });
      const bookmarks = account ? accountBookmarks : readBookmarks();
      resume.hidden = !validPage(continuePage);
      if (!resume.hidden) resume.textContent = `${copy('Continue reading', 'Lanjutkan bacaan')} · ${copy('Page', 'Halaman')} ${continuePage}`;
      if (!bookmarks.length) message.textContent = copy('No bookmarks yet.', 'Belum ada penanda.');
      bookmarks.forEach(b => {
        const row = document.createElement('li'), open = document.createElement('button'), remove = document.createElement('button');
        open.type = remove.type = 'button';
        open.textContent = b.verse ? `${copy('Verse', 'Ayat')} ${b.verse} · ${copy('Page', 'Halaman')} ${b.page}` : `${copy('Page', 'Halaman')} ${b.page}`;
        remove.textContent = copy('Remove', 'Hapus');
        remove.setAttribute('aria-label', `${copy('Remove bookmark', 'Hapus penanda')} ${open.textContent}`);
        open.addEventListener('click', async () => { menu.close(); await loadPage(b.page); if (b.verse) { const [surah, ayah] = b.verse.split(':').map(Number); openVerse(surah, ayah, b.page); } });
        remove.addEventListener('click', async () => {
          const entry = {page:b.page, verse:b.verse};
          try {
            if (account) {
              try { await queueAccount(() => accountRequest('delete', {page:String(b.page), verse:b.verse || ''})); }
              catch (_) { queueAccountPending({kind:'bookmark-del', ...entry}); }
              accountBookmarks = accountBookmarks.filter(item => item.page !== entry.page || item.verse !== entry.verse);
            } else {
              const current = readBookmarks().filter(item => item.page !== b.page || item.verse !== b.verse);
              localStorage.setItem(bookmarksKey, JSON.stringify(current));
            }
            await renderMenu();
            if (account && readAccountPending().length) message.textContent = accountPendingNotice();
          } catch (_) { storageError(message); }
        });
        row.append(open, remove); list.append(row);
      });
      if (account && readAccountPending().length) message.textContent = accountPendingNotice();
    } catch (_) { storageError(message); }
  }
  if (!account) { try { const previous = JSON.parse(localStorage.getItem(positionKey)); if (previous && validPage(previous.page)) continuePage = previous.page; } catch (_) { /* Reading remains available without storage. */ } }
  function savePosition(n) {
    if (account) {
      queueAccount(() => accountRequest('position', {page:String(n)})).catch(() => {
        queueAccountPending({kind:'position', page:n});
        bookmarkStatus.textContent = accountPendingNotice();
      });
      return;
    }
    try { localStorage.setItem(positionKey, JSON.stringify({page:n})); } catch (_) { /* Reading remains available without storage. */ }
  }
  function refreshNav() {
    input.value = String(page);
    const pageRange = hasSecondPage() ? `${page}–${page+1}` : String(page);
    root.dataset.spread = String(hasSecondPage());
    secondMushaf.hidden = !hasSecondPage();
    root.querySelectorAll('[data-layout]').forEach(button => button.setAttribute('aria-pressed', String(Number(button.dataset.layout) === (spread ? 2 : 1))));
    root.querySelector('[data-page-label]').textContent = `${copy('Page', 'Halaman')} ${pageRange}`;
    root.querySelector('[data-juz-label]').textContent = '';
    pageJuz = 0;
    root.querySelector('[data-page-location]').textContent = 'MADINAH MUSHAF';
    status.textContent = `${pageRange} / 604`;
    if (fullscreenPage) fullscreenPage.textContent = `${copy('Page', 'Halaman')} ${pageRange}`;
    if (fullscreenJuz) fullscreenJuz.textContent = '';
    const jump = root.querySelector('[data-fs-jump]');
    if (jump) jump.setAttribute('aria-label', `${copy('Show reader controls', 'Tampilkan kontrol pembaca')} · ${copy('Page', 'Halaman')} ${pageRange}`);
    for (const [selector, disabled] of [['[data-fs-prev]',page===1],['[data-fs-next]',page+(hasSecondPage()?1:0)>=604]]) {
      const button = root.querySelector(selector);
      if (button) button.disabled = disabled;
    }
    for (const [selector, n, disabled] of [['[data-prev]',Math.max(1,page-pageStep()),page===1],['[data-next]',Math.min(604,page+pageStep()),page+(hasSecondPage()?1:0)>=604]]) {
      const link = root.querySelector(selector);
      link.setAttribute('aria-disabled', String(disabled));
      link.href = pageURL(disabled ? page : n);
    }
  }
  async function loadPage(next, push = true) {
    if (!Number.isInteger(next) || next < 1 || next > 604) return;
    hideWordTip();
    // Do not leave the previous page's translations under a page that is loading.
    pageTranslationRefs = []; translationsRefs = [];
    if (translationsOn) {
      translationsList?.replaceChildren();
      if (translationsStatus) translationsStatus.textContent = copy('Loading translation…', 'Memuat terjemahan…');
    }
    // A Madinah spread begins on an odd page: odd on the right, even on the left.
    const requestedPage = next;
    if (spread && spreadViewport.matches && next % 2 === 0) next -= 1;
    page = next; selected = null;
    if (!initialLoad) { positionChanged = true; continuePage = requestedPage; savePosition(requestedPage); }
    else if (!account && !validPage(continuePage)) savePosition(requestedPage);
    initialLoad = false;
    refreshNav();
    if (!push && requestedPage !== page) history.replaceState({page}, '', pageURL(page));
    if (push) { history.pushState({page}, '', pageURL(page)); mushaf.scrollIntoView({block:'start'}); }
    const current = ++request;
    const pages = await Promise.all([loadMushaf(mushaf, page, current), ...(hasSecondPage() ? [loadMushaf(secondMushaf, page+1, current)] : [])]);
    if (current !== request) return;
    if (pages.every(Boolean)) {
      const refs = pages.flat();
      await Promise.all([updatePageInfo(refs, current), renderPageTranslations(refs)]);
    } else if (translationsOn && translationsStatus) {
      translationsStatus.textContent = copy('Page translation is unavailable because the page did not load.', 'Terjemahan halaman tidak tersedia karena halaman gagal dimuat.');
    }
  }
  async function loadMushaf(target, pageNumber, current) {
    target.setAttribute('aria-busy', 'true');
    delete target.dataset.readerPage;
    const loading = document.createElement('p'); loading.className = 'reader-loading'; loading.textContent = copy('Loading page…','Memuat halaman…'); target.replaceChildren(loading);
    try {
      const response = await fetch(assetURL(pageNumber), {credentials:'omit'});
      if (!response.ok) throw new Error('Mushaf unavailable');
      const source = new DOMParser().parseFromString(await response.text(), 'image/svg+xml');
      const svg = source.documentElement, viewBox = svg.getAttribute('viewBox');
      if (svg.localName !== 'svg' || !viewBox || !/^[-+\d.eE\s,]+$/.test(viewBox)) throw new Error('Invalid page');
      const shapes = Array.from(svg.querySelectorAll('path.ayahPolygon'));
      if (!shapes.length) throw new Error('Missing verse regions');
      const pageRefs = [];
      const overlay = make('svg', {viewBox, class:'mushaf-overlay', role:'group', 'aria-label':copy('Select a verse','Pilih ayat')});
      for (const shape of shapes) {
        const surah = Number(shape.getAttribute('surah')), ayah = Number(shape.getAttribute('ayah')), path = shape.getAttribute('d');
        if (!Number.isInteger(surah) || surah < 1 || surah > 114 || !Number.isInteger(ayah) || ayah < 1 || ayah > 286 || !path || !/^[MmLlHhVvCcSsQqTtAaZz\d\s,\.eE+\-]+$/.test(path)) throw new Error('Invalid verse region');
        pageRefs.push({surah, ayah});
        const hit = make('path', {d:path, class:'mushaf-verse', tabindex:'0', role:'button', 'data-ref':`${surah}:${ayah}`, 'aria-label':`${copy('Verse','Ayat')} ${surah}:${ayah}`});
        hit.addEventListener('click', () => { if (Date.now() >= blockClickUntil) openVerse(surah, ayah, pageNumber); });
        hit.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openVerse(surah, ayah, pageNumber); } });
        overlay.append(hit);
      }
      if (current !== request) return;
      // Display the source as an image and copy only validated geometry into the overlay.
      const image = document.createElement('img'); image.src = assetURL(pageNumber); image.alt = `${copy('Madinah Mushaf, page','Mushaf Madinah, halaman')} ${pageNumber}`;
      image.addEventListener('error', () => { if (current === request) showLoadError(target); });
      target.replaceChildren(image,overlay); target.dataset.readerPage = String(pageNumber); target.setAttribute('aria-busy','false');
      loadPencil(target, pageNumber, current);
      return pageRefs;
    } catch (_) { if (current === request) showLoadError(target); }
  }
  async function updatePageInfo(refs, current) {
    if (!refs.length) return;
    const first = refs[0], last = refs[refs.length - 1];
    try {
      const endpoint = ref => `/api/ayah/${ref.surah}/${ref.ayah}?lang=${encodeURIComponent(root.dataset.lang)}`;
      const responses = await Promise.all([fetch(endpoint(first)), fetch(endpoint(last))]);
      if (responses.some(r => !r.ok)) throw new Error('Verse unavailable');
      const [verse, lastVerse] = await Promise.all(responses.map(r => r.json())); if (current !== request) return;
      const end = first.surah === last.surah ? String(last.ayah) : `${last.surah}:${last.ayah}`;
      const juz = verse.juz === lastVerse.juz ? `${verse.juz}` : `${verse.juz}–${lastVerse.juz}`;
      const name = first.surah === last.surah ? verse.surah_name : `${verse.surah_name} – ${lastVerse.surah_name}`;
      root.querySelector('[data-juz-label]').textContent = `Juz ${juz}`;
      pageJuz = Number(verse.juz);
      if (fullscreenJuz) fullscreenJuz.textContent = ` · Juz ${juz}`;
      root.querySelector('[data-page-location]').textContent = `${name} · ${first.surah}:${first.ayah}–${end} · Juz ${juz}`;
      const preferredOption = Array.from(surahSelect.options).find(o => Number(o.value) === preferredSurah);
      const preferredIsVisible = preferredOption && (refs.some(ref => ref.surah === preferredSurah) || (hasSecondPage() && Number(preferredOption.dataset.page) === page + 1));
      const option = preferredIsVisible ? preferredOption : Array.from(surahSelect.options).find(o => Number(o.value) === first.surah);
      if (option) { option.selected = true; preferredSurah = Number(option.value); }
    } catch (_) { if (current === request) root.querySelector('[data-page-location]').textContent = 'MADINAH MUSHAF'; }
  }
  function showLoadError(target) {
    target.setAttribute('aria-busy','false');
    const error = document.createElement('p'); error.className='reader-loading'; error.textContent=copy('Could not load this mushaf page. Check your connection and try again.','Halaman mushaf tidak dapat dimuat. Periksa koneksi dan coba lagi.');
    const retry = document.createElement('button'); retry.type='button'; retry.textContent=copy('Try again','Coba lagi'); retry.addEventListener('click',()=>loadPage(page,false));
    target.replaceChildren(error,retry);
  }
  async function openVerse(surah, ayah, versePage) {
    const ref = `${surah}:${ayah}`;
    hideWordTip();
    selected = ref; selectedPage = versePage;
    audioEnd = ayah;
    document.querySelector('[data-audio-status]').textContent = '';
    renderAudioOptions();
    renderMarkControls();
    document.querySelector('#verse-title').textContent = ref;
    document.querySelector('[data-verse-text]').textContent = '';
    document.querySelector('[data-verse-translation]').textContent = '';
    const verseMeta = document.querySelector('[data-verse-meta]');
    verseMeta.textContent = `${copy('Page', 'Halaman')} ${versePage}`;
    const verseStatus = document.querySelector('[data-verse-status]'); verseStatus.textContent = copy('Loading verse…','Memuat ayat…');
    document.querySelector('[data-ayah-link]').href = `/ayah/${surah}/${ayah}?lang=${encodeURIComponent(root.dataset.lang)}`;
    const item = document.querySelector('[data-collection-ayah]'); if (item) item.value = ref;
    const returnTo = document.querySelector('[data-collection-return]'); if (returnTo) returnTo.value = pageURL(selectedPage);
    if (!dialog.open) dialog.showModal();
    try {
      const response = await fetch(`/api/ayah/${surah}/${ayah}?lang=${encodeURIComponent(root.dataset.lang)}`);
      if (!response.ok) throw new Error('Verse unavailable');
      const data = await response.json(); if (selected !== ref) return;
      document.querySelector('#verse-title').textContent = `${data.surah_name} · ${ref}`;
      if (Number.isInteger(data.juz)) verseMeta.textContent = `Juz ${data.juz} · ${copy('Page', 'Halaman')} ${versePage}`;
      document.querySelector('[data-verse-text]').textContent = data.text;
      document.querySelector('[data-verse-translation]').textContent = data.translation_text || '';
      verseStatus.textContent = '';
    } catch (_) { if (selected === ref) verseStatus.textContent = copy('Could not load this verse.','Ayat tidak dapat dimuat.'); }
  }
  surahSelect.addEventListener('change', () => { preferredSurah = Number(surahSelect.value); loadPage(Number(surahSelect.selectedOptions[0].dataset.page)); });
  const audioElement = () => document.querySelector('[data-verse-audio]');
  const audioStatusEl = () => document.querySelector('[data-audio-status]');
  const playerBar = root.querySelector('[data-reader-player]');
  const playerStatus = root.querySelector('[data-player-status]');
  const resumeBar = root.querySelector('[data-reader-resume]');
  const resumeStatus = root.querySelector('[data-resume-status]');
  const resumePlay = root.querySelector('[data-resume-play]');
  const resumeKey = 'hifzlink.reader-audio-resume.v1';
  const player = { queue: [], index: 0, round: 1, rounds: 1, active: false, token: 0, gap: false, current: null, prefetch: null, source: null, gesturePending: false };
  let silenceURL = '';
  function audioLimit() {
    const surah = Number((selected || '0:0').split(':')[0]);
    const option = Array.from(surahSelect.options).find(item => Number(item.value) === surah);
    return Number(option?.dataset.ayahs || 0);
  }
  function renderAudioOptions() {
    const options = document.querySelector('[data-audio-options]');
    if (!options) return;
    options.hidden = !selected;
    options.querySelectorAll('[data-audio-repeat]').forEach(button => button.setAttribute('aria-pressed', String(Number(button.dataset.audioRepeat) === audioRepeat)));
    options.querySelector('[data-audio-pause]').setAttribute('aria-pressed', String(audioPause));
    options.querySelector('[data-audio-end]').textContent = String(audioEnd || '–');
    const start = Number((selected || '0:0').split(':')[1]), limit = audioLimit();
    options.querySelectorAll('[data-audio-range]').forEach(button => {
      const next = audioEnd + Number(button.dataset.audioRange);
      button.disabled = next < start || (limit > 0 && next > limit);
    });
  }
  function highlightAudio(ref) {
    root.querySelectorAll('.mushaf-verse.is-playing').forEach(hit => hit.classList.remove('is-playing'));
    if (ref) root.querySelector(`.mushaf-verse[data-ref="${ref}"]`)?.classList.add('is-playing');
  }
  function silentGapURL() {
    if (silenceURL) return silenceURL;
    const rate = 8000, seconds = 3, samples = rate * seconds;
    const buffer = new ArrayBuffer(44 + samples), view = new DataView(buffer);
    const write = (offset, text) => { for (let i = 0; i < text.length; i += 1) view.setUint8(offset + i, text.charCodeAt(i)); };
    write(0, 'RIFF'); view.setUint32(4, 36 + samples, true); write(8, 'WAVE');
    write(12, 'fmt '); view.setUint32(16, 16, true); view.setUint16(20, 1, true); view.setUint16(22, 1, true);
    view.setUint32(24, rate, true); view.setUint32(28, rate, true); view.setUint16(32, 1, true); view.setUint16(34, 8, true);
    write(36, 'data'); view.setUint32(40, samples, true);
    for (let i = 0; i < samples; i += 1) view.setUint8(44 + i, 128);
    let binary = '';
    const bytes = new Uint8Array(buffer);
    for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    silenceURL = `data:audio/wav;base64,${btoa(binary)}`;
    return silenceURL;
  }
  function showPlayer(label) {
    if (playerStatus) playerStatus.textContent = label;
    if (playerBar) playerBar.hidden = !player.active;
  }
  // A blocked play() used to leave the player sitting on its last label. Ask for
  // a tap instead, then start the same ayah from that gesture.
  function playWithGestureFallback(token) {
    const audio = audioElement();
    const attempt = audio?.play();
    if (!attempt || typeof attempt.catch !== 'function') return;
    attempt.catch(() => {
      if (!player.active || token !== player.token || player.gesturePending) return;
      player.gesturePending = true;
      audioStatusEl().textContent = copy('Playback is waiting for a tap.', 'Pemutaran menunggu ketukan.');
      showPlayer(copy('Tap anywhere to keep listening.', 'Ketuk di mana saja untuk melanjutkan.'));
      const resume = () => {
        document.removeEventListener('pointerdown', resume, true);
        document.removeEventListener('keydown', resume, true);
        player.gesturePending = false;
        if (!player.active || token !== player.token) return;
        playQueueIndex(token, false);
      };
      document.addEventListener('pointerdown', resume, true);
      document.addEventListener('keydown', resume, true);
    });
  }
  function updateMediaSession(ref, data) {
    if (!('mediaSession' in navigator) || typeof MediaMetadata === 'undefined') return;
    const [surah, ayah] = ref.split(':');
    const name = Array.from(surahSelect.options).find(option => Number(option.value) === Number(surah))?.textContent?.trim() || `Surah ${surah}`;
    try {
      navigator.mediaSession.metadata = new MediaMetadata({ title: `${name} · ${ayah}`, artist: data.reciter, album: 'HifzLink' });
      navigator.mediaSession.playbackState = 'playing';
    } catch (_) { /* A partial Media Session implementation must not stop playback. */ }
  }
  function setupMediaSession() {
    if (!('mediaSession' in navigator)) return;
    try {
      navigator.mediaSession.setActionHandler('play', () => audioElement()?.play().catch(() => {}));
      navigator.mediaSession.setActionHandler('pause', () => audioElement()?.pause());
      navigator.mediaSession.setActionHandler('stop', () => stopAudio(copy('Playback stopped.', 'Pemutaran dihentikan.')));
      navigator.mediaSession.setActionHandler('nexttrack', () => {
        if (!player.active) return;
        player.index += 1;
        if (player.index >= player.queue.length) { player.index = 0; player.round += 1; }
        if (player.round > player.rounds) { stopAudio(copy('Recitation finished.', 'Bacaan selesai.')); return; }
        playQueueIndex(player.token, true);
      });
    } catch (_) { /* Older browsers expose a partial Media Session API. */ }
  }
  function stopAudio(message) {
    player.active = false;
    player.token += 1;
    player.current = null;
    player.gesturePending = false;
    const audio = audioElement();
    if (audio) { audio.pause(); audio.removeAttribute('src'); audio.dataset.kind = ''; audio.hidden = true; }
    if (player.prefetch) { player.prefetch.src = ''; player.prefetch = null; }
    highlightAudio(null);
    document.querySelector('[data-audio-toggle]').textContent = copy('Listen to verse', 'Dengarkan ayat');
    if (playerBar) playerBar.hidden = true;
    if (message !== undefined) {
      audioStatusEl().textContent = message;
      if (playerStatus) playerStatus.textContent = message;
    }
    if ('mediaSession' in navigator) {
      try { navigator.mediaSession.playbackState = 'none'; navigator.mediaSession.metadata = null; } catch (_) { /* Ignore partial support. */ }
    }
  }
  async function fetchAudioData(ref) {
    const cached = audioCache.get(ref);
    if (cached) return cached;
    const [surah, ayah] = ref.split(':');
    const response = await fetch(`/api/ayah/${surah}/${ayah}/audio`);
    if (!response.ok) throw new Error('Audio unavailable');
    const data = await response.json();
    audioCache.set(ref, data);
    return data;
  }
  function upcomingRef() {
    let index = player.index + 1, round = player.round;
    if (index >= player.queue.length) { index = 0; round += 1; }
    if (round > player.rounds) return null;
    return player.queue[index];
  }
  // Resolve the next URL and warm the media cache while the current ayah plays,
  // so the backgrounded ended -> play() chain never waits on the network.
  function primeNext() {
    const ref = upcomingRef();
    if (!ref) return;
    const data = audioCache.get(ref);
    if (!data) { fetchAudioData(ref).then(primeNext).catch(() => {}); return; }
    if (!player.prefetch) player.prefetch = new Audio();
    if (player.prefetch.src === data.audio_url) return;
    player.prefetch.preload = 'auto';
    player.prefetch.src = data.audio_url;
    try { player.prefetch.load(); } catch (_) { /* Preloading is best effort. */ }
  }
  function playQueueIndex(token, allowFetch) {
    if (!player.active || token !== player.token) return;
    if (player.index >= player.queue.length) {
      player.round += 1;
      if (player.round > player.rounds) { finishPlayback(); return; }
      player.index = 0;
    }
    const ref = player.queue[player.index];
    player.current = ref;
    saveResume();
    highlightAudio(ref);
    const data = audioCache.get(ref);
    if (!data) {
      if (!allowFetch) return;
      audioStatusEl().textContent = copy('Loading recitation…', 'Memuat bacaan…');
      showPlayer(`${copy('Loading recitation…', 'Memuat bacaan…')} · ${ref}`);
      fetchAudioData(ref).then(() => playQueueIndex(token, false)).catch(() => { if (player.active && token === player.token) failPlayback(); });
      return;
    }
    const audio = audioElement();
    const roundText = Number.isFinite(player.rounds) ? ` · ${player.round}/${player.rounds}` : '';
    audio.hidden = true;
    audio.dataset.kind = 'recitation';
    audio.src = data.audio_url;
    const label = `${copy('Reciter: ', 'Qari: ')}${data.reciter} · ${ref}${roundText}`;
    audioStatusEl().textContent = label;
    showPlayer(label);
    updateMediaSession(ref, data);
    playWithGestureFallback(token);
    primeNext();
  }
  function playGap() {
    const audio = audioElement();
    const data = audioCache.get(player.current);
    audio.dataset.kind = 'gap';
    audio.src = silentGapURL();
    audio.play().catch(() => { advanceQueue(); });
    showPlayer(`${copy('Reciter: ', 'Qari: ')}${data?.reciter || ''} · ${player.current} · ${copy('Pause to imitate', 'Jeda untuk menirukan')}`);
  }
  function advanceQueue() {
    if (!player.active) return;
    player.index += 1;
    if (player.index >= player.queue.length) {
      player.round += 1;
      if (player.round > player.rounds) { finishPlayback(); return; }
      player.index = 0;
    }
    playQueueIndex(player.token, true);
  }
  function finishPlayback() { stopAudio(copy('Recitation finished.', 'Bacaan selesai.')); forgetResume(); }
  function failPlayback() { stopAudio(copy('Recitation is unavailable right now.', 'Bacaan belum tersedia saat ini.')); }
  function startPlayback(refs, options = {}) {
    let queue = refs;
    if (!queue) {
      if (!selected) return;
      const [surah, first] = selected.split(':').map(Number);
      const last = Math.max(first, audioEnd || first);
      queue = [];
      for (let ayah = first; ayah <= last; ayah += 1) queue.push(`${surah}:${ayah}`);
      options = { ...options, source: { m: 'range', v: surah, f: first, l: last } };
    }
    if (!queue.length) return;
    player.queue = queue.slice();
    player.index = Math.max(0, Math.min(Number(options.index) || 0, player.queue.length - 1));
    player.round = Math.max(1, Number(options.round) || 1);
    player.rounds = options.rounds !== undefined ? options.rounds : (audioRepeat === 0 ? Infinity : audioRepeat);
    player.gap = options.gap !== undefined ? Boolean(options.gap) : audioPause;
    player.source = options.source || null;
    player.active = true;
    player.gesturePending = false;
    document.querySelector('[data-audio-toggle]').textContent = copy('Stop', 'Berhenti');
    showPlayer(copy('Loading recitation…', 'Memuat bacaan…'));
    renderResume(null);
    playQueueIndex(++player.token, true);
  }
  function surahQueue(number) {
    const option = Array.from(surahSelect.options).find(item => Number(item.value) === number);
    const count = Number(option?.dataset.ayahs || 0);
    const queue = [];
    for (let ayah = 1; ayah <= count; ayah += 1) queue.push(`${number}:${ayah}`);
    return queue;
  }
  function juzQueue(number) {
    const range = juzRanges.find(item => Number(item.n) === Number(number));
    if (!range) return [];
    const queue = [];
    for (let surah = Number(range.s); surah <= Number(range.ls); surah += 1) {
      const first = surah === Number(range.s) ? Number(range.a) : 1;
      const last = surah === Number(range.ls) ? Number(range.la) : Number(Array.from(surahSelect.options).find(item => Number(item.value) === surah)?.dataset.ayahs || 0);
      for (let ayah = first; ayah <= last; ayah += 1) queue.push(`${surah}:${ayah}`);
    }
    return queue;
  }
  function quranQueue() {
    const queue = [];
    for (let surah = 1; surah <= 114; surah += 1) queue.push(...surahQueue(surah));
    return queue;
  }
  // The reader remembers where playback reached, but a fresh page never starts
  // playing on its own: the stored queue is only offered, then rebuilt on request.
  function sourceQueue(source) {
    if (!source || typeof source !== 'object') return [];
    if (source.m === 'surah') return surahQueue(Number(source.v));
    if (source.m === 'juz') return juzQueue(Number(source.v));
    if (source.m === 'quran') return quranQueue();
    if (source.m === 'range') {
      const surah = Number(source.v), first = Number(source.f), last = Number(source.l);
      const limit = Number(Array.from(surahSelect.options).find(item => Number(item.value) === surah)?.dataset.ayahs || 0);
      if (!Number.isInteger(surah) || !Number.isInteger(first) || first < 1) return [];
      if (!Number.isInteger(last) || last < first || (limit > 0 && last > limit)) return [];
      const queue = [];
      for (let ayah = first; ayah <= last; ayah += 1) queue.push(`${surah}:${ayah}`);
      return queue;
    }
    return [];
  }
  function saveResume() {
    if (!player.active || !player.source) return;
    const state = { m: player.source.m, v: player.source.v, f: player.source.f, l: player.source.l, index: player.index, round: player.round, rounds: Number.isFinite(player.rounds) ? player.rounds : 0, gap: player.gap };
    try { localStorage.setItem(resumeKey, JSON.stringify(state)); } catch (_) { /* Resuming is optional. */ }
  }
  function forgetResume() {
    try { localStorage.removeItem(resumeKey); } catch (_) { /* Resuming is optional. */ }
  }
  function readResume() {
    try {
      const state = JSON.parse(localStorage.getItem(resumeKey));
      if (!state || typeof state !== 'object' || !Number.isInteger(state.index) || state.index < 0) return null;
      const queue = sourceQueue(state);
      if (!queue.length) return null;
      return { m: state.m, v: state.v, f: state.f, l: state.l, index: Math.min(state.index, queue.length - 1), round: Math.max(1, Number(state.round) || 1), rounds: state.rounds, gap: Boolean(state.gap), queue };
    } catch (_) { return null; }
  }
  function surahName(number) {
    const option = Array.from(surahSelect.options).find(item => Number(item.value) === Number(number));
    return (option?.textContent || '').replace(/^\s*\d+\.\s*/, '').trim();
  }
  function renderResume(saved) {
    if (!resumeBar) return;
    const show = Boolean(saved && !player.active);
    resumeBar.hidden = !show;
    if (!show) return;
    const [surah, ayah] = saved.queue[saved.index].split(':');
    const name = surahName(surah) || copy('Surah', 'Surah');
    if (resumeStatus) resumeStatus.textContent = `${copy('Last played', 'Terakhir diputar')}: ${name} · ${surah}:${ayah}`;
  }
  audioElement().addEventListener('ended', () => {
    if (!player.active) return;
    if (audioElement().dataset.kind === 'gap') { advanceQueue(); return; }
    if (player.gap) { playGap(); return; }
    advanceQueue();
  });
  audioElement().addEventListener('error', () => { if (player.active) failPlayback(); });
  document.querySelector('[data-audio-toggle]').addEventListener('click', () => {
    if (!selected) return;
    if (player.active) { stopAudio(copy('Playback stopped.', 'Pemutaran dihentikan.')); return; }
    startPlayback();
  });
  document.querySelectorAll('[data-audio-repeat]').forEach(button => button.addEventListener('click', () => {
    audioRepeat = Number(button.dataset.audioRepeat);
    renderAudioOptions();
  }));
  document.querySelector('[data-audio-pause]').addEventListener('click', () => {
    audioPause = !audioPause;
    renderAudioOptions();
  });
  document.querySelectorAll('[data-audio-range]').forEach(button => button.addEventListener('click', () => {
    if (!selected) return;
    const start = Number(selected.split(':')[1]);
    const next = audioEnd + Number(button.dataset.audioRange), limit = audioLimit();
    if (next < start || (limit > 0 && next > limit)) return;
    audioEnd = next;
    renderAudioOptions();
  }));
  root.querySelector('[data-player-stop]')?.addEventListener('click', () => stopAudio(copy('Playback stopped.', 'Pemutaran dihentikan.')));
  resumePlay?.addEventListener('click', () => {
    const saved = readResume();
    if (!saved) { renderResume(null); return; }
    startPlayback(saved.queue, {
      index: saved.index,
      round: saved.round,
      rounds: Number(saved.rounds) === 0 ? Infinity : Math.max(1, Number(saved.rounds) || 1),
      gap: saved.gap,
      source: { m: saved.m, v: saved.v, f: saved.f, l: saved.l }
    });
  });
  root.querySelector('[data-resume-dismiss]')?.addEventListener('click', () => { forgetResume(); renderResume(null); });
  root.querySelector('[data-player-open]')?.addEventListener('click', () => {
    if (!player.current) return;
    const [surah, ayah] = player.current.split(':').map(Number);
    openVerse(surah, ayah, page);
  });
  document.querySelector('[data-play-surah]')?.addEventListener('click', () => {
    const surah = Number(surahSelect.value) || Number((selected || '1:1').split(':')[0]);
    startPlayback(surahQueue(surah), { source: { m: 'surah', v: surah } });
    menu.close();
  });
  document.querySelector('[data-play-juz]')?.addEventListener('click', () => {
    const queue = juzQueue(pageJuz);
    if (!queue.length) {
      menu.querySelector('[data-menu-status]').textContent = copy('Open a page first so the reader knows the juz.', 'Buka halaman dulu agar juz diketahui.');
      return;
    }
    startPlayback(queue, { source: { m: 'juz', v: pageJuz } });
    menu.close();
  });
  document.querySelector('[data-play-quran]')?.addEventListener('click', () => {
    if (!window.confirm(copy('Playing the whole Quran streams a large amount of audio. Continue?', 'Memutar seluruh Quran mengunduh audio dalam jumlah besar. Lanjutkan?'))) return;
    startPlayback(quranQueue(), { source: { m: 'quran' } });
    menu.close();
  });
  dialog.addEventListener('close', () => {
    // A close event from the previous dialog can arrive after a new verse opened.
    if (dialog.open) return;
    hideWordTip();
    selected = null;
    renderAudioOptions();
  });
  root.querySelector('.reader-page-form').addEventListener('submit', e => { e.preventDefault(); loadPage(Number(input.value)); });
  function stepPage(direction) { loadPage(Math.max(1, Math.min(604, page + direction * pageStep()))); }
  for (const [selector, direction] of [['[data-prev]',-1],['[data-next]',1]]) root.querySelector(selector).addEventListener('click', e => { e.preventDefault(); if (e.currentTarget.getAttribute('aria-disabled') !== 'true') stepPage(direction); });
  for (const [selector, direction] of [['[data-fs-prev]',-1],['[data-fs-next]',1]]) root.querySelector(selector)?.addEventListener('click', () => { stepPage(direction); hideReaderChrome(); });
  fullscreenToggle?.addEventListener('click', () => { setFullscreen(!fullscreen); hideReaderChrome(); });
  root.querySelector('[data-fs-jump]')?.addEventListener('click', showReaderChrome);
  root.querySelector('[data-fs-tools]')?.addEventListener('click', () => { hideReaderChrome(); menu.showModal(); renderMenu(); });
  phoneViewport.addEventListener('change', renderFullscreenState);
  document.addEventListener('keydown', event => { if (event.key === 'Escape') hideReaderChrome(); });
  for (const pageEl of [mushaf, secondMushaf]) pageEl.addEventListener('click', event => {
    if (!fullscreenActive() || Date.now() < blockClickUntil) return;
    const target = event.target;
    if (target.closest && target.closest('.mushaf-verse, .pencil-hit, .reader-loading, button, a')) return;
    if (document.documentElement.dataset.readerChrome === 'shown') hideReaderChrome(); else showReaderChrome();
  });
  root.querySelectorAll('[data-layout]').forEach(button => button.addEventListener('click', () => { spread = button.dataset.layout === '2'; loadPage(page, false); }));
  spreadViewport.addEventListener('change', () => { if (spread) loadPage(page,false); });
  toolsButton.addEventListener('click', () => { menu.showModal(); renderMenu(); });
  menu.querySelector('[data-close-reader-menu]').addEventListener('click', () => menu.close());
  menu.addEventListener('click', e => { if (e.target === menu) menu.close(); });
  menu.querySelector('[data-add-page]').addEventListener('click', async () => { if (await saveBookmark(null)) renderMenu(); });
  translationsToggle?.addEventListener('click', () => setTranslations(!translationsOn));
  menu.querySelector('[data-continue-reading]').addEventListener('click', () => { if (validPage(continuePage)) { menu.close(); loadPage(continuePage); } });
  document.querySelector('[data-bookmark-verse]').addEventListener('click', async () => { if (selected && await saveBookmark(selected, selectedPage)) dialog.close(); });
  document.querySelector('[data-share-verse]')?.addEventListener('click', async () => {
    if (!selected) return;
    const [surah, ayah] = selected.split(':');
    const url = new URL(`/ayah/${surah}/${ayah}`, location.origin);
    url.searchParams.set('lang', root.dataset.lang);
    const verseStatus = document.querySelector('[data-verse-status]');
    verseStatus.textContent = '';
    const text = copy('Read this verse and its similar verses on HifzLink.', 'Baca ayat ini dan ayat serupanya di HifzLink.');
    if (navigator.share) {
      try {
        await navigator.share({ title: `${copy('Quran verse', 'Ayat Quran')} ${selected}`, text, url: url.href });
        return;
      } catch (error) {
        if (error && error.name === 'AbortError') return;
      }
    }
    try {
      if (!navigator.clipboard?.writeText) throw new Error('Clipboard unavailable');
      await navigator.clipboard.writeText(url.href);
      verseStatus.textContent = copy('Verse link copied.', 'Tautan ayat tersalin.');
    } catch (_) {
      verseStatus.textContent = copy('Could not copy the link. Open the verse and copy it from the address bar.', 'Tautan belum bisa disalin. Buka ayat lalu salin dari bilah alamat.');
    }
  });
  document.querySelector('[data-close-dialog]').addEventListener('click', () => dialog.close());
  dialog.addEventListener('click', e => { if (e.target === dialog) dialog.close(); });
  spreadEl.addEventListener('touchstart', e => { if (e.touches.length === 1) start={x:e.touches[0].clientX,y:e.touches[0].clientY}; }, {passive:true});
  spreadEl.addEventListener('touchend', e => { if (!start || !e.changedTouches.length) return; const dx=e.changedTouches[0].clientX-start.x, dy=e.changedTouches[0].clientY-start.y; start=null; if (Math.abs(dx)>60 && Math.abs(dx)>Math.abs(dy)*1.4) { blockClickUntil=Date.now()+500; loadPage(page+(dx>0?pageStep():-pageStep())); } }, {passive:true});
  spreadEl.addEventListener('touchcancel', () => { start=null; }, {passive:true});
  window.addEventListener('pagehide', () => { if (!account) savePosition(page); });
  window.addEventListener('scroll', hideWordTip, { passive: true });
  window.addEventListener('popstate', () => { const n=Number(new URL(location.href).searchParams.get('page') || 1); if (Number.isInteger(n) && n>=1 && n<=604) loadPage(n,false); });
  window.addEventListener('storage', event => {
    if (event.key !== pencilKey && event.key !== null) return;
    if (!refreshPencilFromStorage()) return;
    refreshPencilLayers();
  });
  window.addEventListener('online', () => {
    if (!account) return;
    flushPencilPending()
      .then(() => flushAccountPending())
      .then(() => refreshAccount())
      .catch(() => { /* The next reload retries the queued writes. */ });
  });
  markStyleButtons.forEach(button => button.addEventListener('click', () => setPencilStyle(button.dataset.markStyle, pencilColor)));
  markColorButtons.forEach(button => button.addEventListener('click', () => setPencilStyle(pencilStyle, button.dataset.markColor)));
  markToggle?.addEventListener('click', () => {
    if (!selected) return;
    setVerseMark(selected, !pencilVerses.has(selected), pencilStyle, pencilColor);
    renderMarkControls();
  });
  wordColorButtons.forEach(button => button.addEventListener('click', () => { if (wordKey) setWordMark(wordKey, button.dataset.wordColor); }));
  wordStyleButtons.forEach(button => button.addEventListener('click', () => {
    wordStyle = button.dataset.wordStyle;
    if (wordKey && pencilMark(wordKey).marked) setWordMark(wordKey, pencilMark(wordKey).color);
    else renderWordCard();
  }));
  document.querySelector('[data-close-word-card]')?.addEventListener('click', () => wordCard.close());
  wordCard?.addEventListener('click', event => { if (event.target === wordCard) wordCard.close(); });
  try {
    const saved = JSON.parse(localStorage.getItem(pencilStyleKey));
    if (saved && pencilStyleOK(saved.style)) { pencilStyle = saved.style; pencilColor = currentPencilColor(saved.color); }
  } catch (_) { /* Keep the plain pencil default. */ }
  renderPencilStyle();
  refreshPencilFromStorage();
  translationsOn = readTranslationsPreference();
  renderTranslationsState();
  fullscreen = readFullscreenPreference();
  renderFullscreenState();
  setupMediaSession();
  renderResume(readResume());
  loadPage(page,false);
})();
