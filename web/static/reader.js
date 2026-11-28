(() => {
  'use strict';
  const root = document.querySelector('[data-reader]');
  if (!root) return;
  const indonesian = root.dataset.lang === 'id';
  const copy = (en, id) => indonesian ? id : en;
  const mushaf = root.querySelector('[data-mushaf]');
  const secondMushaf = root.querySelector('[data-mushaf-second]');
  const spreadViewport = window.matchMedia('(min-width: 1050px)');
  const input = root.querySelector('#page-number');
  const surahSelect = root.querySelector('[data-surah-select]');
  const status = root.querySelector('[data-page-status]');
  const bookmarkStatus = root.querySelector('[data-bookmark-status]');
  const dialog = document.querySelector('[data-verse-dialog]');
  const bookmarkKey = 'hifzlink.reading-bookmark.v1';
  const pad = n => String(n).padStart(3, '0');
  const assetURL = n => `https://cdn.quran.ws/svg/pages/v1.1.1/hafs-kfqc/${pad(n)}.svg`;
  const pageURL = n => `/quran?page=${n}&lang=${encodeURIComponent(root.dataset.lang)}`;
  const make = (name, attrs) => { const el = document.createElementNS('http://www.w3.org/2000/svg', name); for (const [key, value] of Object.entries(attrs)) el.setAttribute(key, value); return el; };
  let page = Number(root.dataset.page), selected = null, selectedPage = page, request = 0, start = null, blockClickUntil = 0, resumedVerse = null, spread = false, preferredSurah = null;
  const hasSecondPage = () => spread && spreadViewport.matches && page < 604;
  const pageStep = () => hasSecondPage() ? 2 : 1;
  function bookmark() {
    try { const b = JSON.parse(localStorage.getItem(bookmarkKey)); return b && Number.isInteger(b.page) && b.page >= 1 && b.page <= 604 ? b : null; } catch (_) { return null; }
  }
  function updateBookmark() {
    const b = bookmark(), button = root.querySelector('[data-resume]');
    button.hidden = !b;
    if (b) button.textContent = `${copy('Continue reading', 'Lanjutkan bacaan')} · ${b.verse || copy('Page', 'Halaman') + ' ' + b.page}`;
  }
  function saveBookmark(verse, bookmarkPage = page) {
    try {
      localStorage.setItem(bookmarkKey, JSON.stringify({page: bookmarkPage, verse: verse || null}));
      bookmarkStatus.textContent = copy(`Reading bookmark saved on this device: ${verse || 'page ' + bookmarkPage}.`, `Penanda bacaan disimpan di perangkat ini: ${verse || 'halaman ' + bookmarkPage}.`);
      updateBookmark();
    } catch (_) { bookmarkStatus.textContent = copy('Could not save the bookmark on this device.', 'Penanda tidak dapat disimpan di perangkat ini.'); }
  }
  function refreshNav() {
    input.value = String(page);
    const pageRange = hasSecondPage() ? `${page}–${page+1}` : String(page);
    root.dataset.spread = String(hasSecondPage());
    secondMushaf.hidden = !hasSecondPage();
    root.querySelectorAll('[data-layout]').forEach(button => button.setAttribute('aria-pressed', String(Number(button.dataset.layout) === (spread ? 2 : 1))));
    root.querySelector('[data-page-label]').textContent = `${copy('Page', 'Halaman')} ${pageRange}`;
    root.querySelector('[data-side-page]').textContent = `${pageRange} / 604`;
    root.querySelector('[data-surah-name]').textContent = copy('Loading…','Memuat…');
    root.querySelector('[data-ayah-range]').textContent = '';
    root.querySelector('[data-side-juz]').textContent = '—';
    root.querySelector('[data-juz-label]').textContent = '';
    root.querySelector('[data-page-location]').textContent = 'MADINAH MUSHAF';
    status.textContent = `${pageRange} / 604`;
    for (const [selector, n, disabled] of [['[data-prev]',Math.max(1,page-pageStep()),page===1],['[data-next]',Math.min(604,page+pageStep()),page+(hasSecondPage()?1:0)>=604]]) {
      const link = root.querySelector(selector);
      link.setAttribute('aria-disabled', String(disabled));
      link.href = pageURL(disabled ? page : n);
    }
  }
  async function loadPage(next, push = true) {
    if (!Number.isInteger(next) || next < 1 || next > 604) return;
    // A Madinah spread begins on an odd page: odd on the right, even on the left.
    const requestedPage = next;
    if (spread && spreadViewport.matches && next % 2 === 0) next -= 1;
    page = next; selected = null;
    if (resumedVerse && bookmark()?.page !== page && !(hasSecondPage() && bookmark()?.page === page + 1)) resumedVerse = null;
    refreshNav();
    if (!push && requestedPage !== page) history.replaceState({page}, '', pageURL(page));
    if (push) { history.pushState({page}, '', pageURL(page)); mushaf.scrollIntoView({block:'start'}); }
    const current = ++request;
    await Promise.all([loadMushaf(mushaf, page, current, true), ...(hasSecondPage() ? [loadMushaf(secondMushaf, page+1, current, false)] : [])]);
  }
  async function loadMushaf(target, pageNumber, current, isMain) {
    target.setAttribute('aria-busy', 'true');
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
        const hit = make('path', {d:path, class:'mushaf-verse', tabindex:'0', role:'button', 'aria-label':`${copy('Verse','Ayat')} ${surah}:${ayah}`});
        if (`${surah}:${ayah}` === resumedVerse) hit.classList.add('is-bookmarked');
        hit.addEventListener('click', () => { if (Date.now() >= blockClickUntil) openVerse(surah, ayah, pageNumber); });
        hit.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openVerse(surah, ayah, pageNumber); } });
        overlay.append(hit);
      }
      if (current !== request) return;
      // Display the source as an image and copy only validated geometry into the overlay.
      const image = document.createElement('img'); image.src = assetURL(pageNumber); image.alt = `${copy('Madinah Mushaf, page','Mushaf Madinah, halaman')} ${pageNumber}`;
      image.addEventListener('error', () => { if (current === request) showLoadError(target); });
      target.replaceChildren(image,overlay); target.setAttribute('aria-busy','false');
      if (isMain) updatePageInfo(pageRefs, current);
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
      root.querySelector('[data-surah-name]').textContent = name;
      root.querySelector('[data-ayah-range]').textContent = `${first.surah}:${first.ayah}–${end}`;
      root.querySelector('[data-side-juz]').textContent = juz;
      root.querySelector('[data-juz-label]').textContent = `Juz ${juz}`;
      root.querySelector('[data-page-location]').textContent = `${name} · Juz ${juz}`;
      const preferredOption = Array.from(surahSelect.options).find(o => Number(o.value) === preferredSurah);
      const preferredIsVisible = preferredOption && (refs.some(ref => ref.surah === preferredSurah) || (hasSecondPage() && Number(preferredOption.dataset.page) === page + 1));
      const option = preferredIsVisible ? preferredOption : Array.from(surahSelect.options).find(o => Number(o.value) === first.surah);
      if (option) { option.selected = true; preferredSurah = Number(option.value); }
    } catch (_) { if (current === request) root.querySelector('[data-surah-name]').textContent = copy('Madinah Mushaf','Mushaf Madinah'); }
  }
  function showLoadError(target) {
    target.setAttribute('aria-busy','false');
    const error = document.createElement('p'); error.className='reader-loading'; error.textContent=copy('Could not load this mushaf page. Check your connection and try again.','Halaman mushaf tidak dapat dimuat. Periksa koneksi dan coba lagi.');
    const retry = document.createElement('button'); retry.type='button'; retry.textContent=copy('Try again','Coba lagi'); retry.addEventListener('click',()=>loadPage(page,false));
    target.replaceChildren(error,retry);
  }
  async function openVerse(surah, ayah, versePage) {
    const ref = `${surah}:${ayah}`; selected = ref; selectedPage = versePage;
    const audio = document.querySelector('[data-verse-audio]'); audio.pause(); audio.removeAttribute('src'); audio.hidden = true;
    document.querySelector('[data-audio-status]').textContent = '';
    document.querySelector('#verse-title').textContent = ref;
    document.querySelector('[data-verse-text]').textContent = '';
    document.querySelector('[data-verse-translation]').textContent = '';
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
      document.querySelector('[data-verse-text]').textContent = data.text;
      document.querySelector('[data-verse-translation]').textContent = data.translation_text || '';
      verseStatus.textContent = '';
    } catch (_) { if (selected === ref) verseStatus.textContent = copy('Could not load this verse.','Ayat tidak dapat dimuat.'); }
  }
  surahSelect.addEventListener('change', () => { preferredSurah = Number(surahSelect.value); loadPage(Number(surahSelect.selectedOptions[0].dataset.page)); });
  document.querySelector('[data-audio-toggle]').addEventListener('click', async () => {
    if (!selected) return;
    const ref = selected, audioStatus = document.querySelector('[data-audio-status]');
    const audio = document.querySelector('[data-verse-audio]');
    audioStatus.textContent = copy('Loading recitation…', 'Memuat bacaan…');
    try {
      const [surah, ayah] = ref.split(':');
      const response = await fetch(`/api/ayah/${surah}/${ayah}/audio`);
      if (!response.ok) throw new Error('Audio unavailable');
      const data = await response.json(); if (selected !== ref || !dialog.open) return;
      audio.src = data.audio_url; audio.hidden = false;
      audioStatus.textContent = copy('Reciter: ', 'Qari: ') + data.reciter;
      await audio.play().catch(() => {});
    } catch (_) { if (selected === ref && dialog.open) audioStatus.textContent = copy('Recitation is unavailable right now.', 'Bacaan belum tersedia saat ini.'); }
  });
  dialog.addEventListener('close', () => { const audio=document.querySelector('[data-verse-audio]'); audio.pause(); audio.removeAttribute('src'); audio.hidden=true; selected=null; });
  root.querySelector('.reader-page-form').addEventListener('submit', e => { e.preventDefault(); loadPage(Number(input.value)); });
  for (const [selector, direction] of [['[data-prev]',-1],['[data-next]',1]]) root.querySelector(selector).addEventListener('click', e => { e.preventDefault(); if (e.currentTarget.getAttribute('aria-disabled') !== 'true') loadPage(Math.max(1, Math.min(604,page + direction * pageStep()))); });
  root.querySelectorAll('[data-layout]').forEach(button => button.addEventListener('click', () => { spread = button.dataset.layout === '2'; loadPage(page, false); }));
  spreadViewport.addEventListener('change', () => { if (spread) loadPage(page,false); });
  root.querySelector('[data-bookmark-page]').addEventListener('click', () => saveBookmark(null));
  root.querySelector('[data-resume]').addEventListener('click', () => { const b=bookmark(); if (b) { resumedVerse = b.verse; loadPage(b.page); } });
  document.querySelector('[data-bookmark-verse]').addEventListener('click', () => { if (selected) { saveBookmark(selected, selectedPage); dialog.close(); } });
  document.querySelector('[data-close-dialog]').addEventListener('click', () => dialog.close());
  dialog.addEventListener('click', e => { if (e.target === dialog) dialog.close(); });
  mushaf.addEventListener('touchstart', e => { if (e.touches.length === 1) start={x:e.touches[0].clientX,y:e.touches[0].clientY}; }, {passive:true});
  mushaf.addEventListener('touchend', e => { if (!start || !e.changedTouches.length) return; const dx=e.changedTouches[0].clientX-start.x, dy=e.changedTouches[0].clientY-start.y; start=null; if (Math.abs(dx)>60 && Math.abs(dx)>Math.abs(dy)*1.4) { blockClickUntil=Date.now()+500; loadPage(page+(dx>0?1:-1)); } }, {passive:true});
  mushaf.addEventListener('touchcancel', () => { start=null; }, {passive:true});
  window.addEventListener('popstate', () => { const n=Number(new URL(location.href).searchParams.get('page') || 1); if (Number.isInteger(n) && n>=1 && n<=604) loadPage(n,false); });
  updateBookmark(); loadPage(page,false);
})();
