(() => {
  'use strict';
  const root = document.querySelector('[data-reader]');
  if (!root) return;
  const indonesian = root.dataset.lang === 'id';
  const copy = (en, id) => indonesian ? id : en;
  const mushaf = root.querySelector('[data-mushaf]');
  const input = root.querySelector('#page-number');
  const status = root.querySelector('[data-page-status]');
  const bookmarkStatus = root.querySelector('[data-bookmark-status]');
  const dialog = document.querySelector('[data-verse-dialog]');
  const bookmarkKey = 'hifzlink.reading-bookmark.v1';
  const pad = n => String(n).padStart(3, '0');
  const assetURL = n => `https://cdn.quran.ws/svg/pages/v1.1.1/hafs-kfqc/${pad(n)}.svg`;
  const pageURL = n => `/quran?page=${n}&lang=${encodeURIComponent(root.dataset.lang)}`;
  const make = (name, attrs) => { const el = document.createElementNS('http://www.w3.org/2000/svg', name); for (const [key, value] of Object.entries(attrs)) el.setAttribute(key, value); return el; };
  let page = Number(root.dataset.page), selected = null, request = 0, start = null, blockClickUntil = 0, resumedVerse = null;
  function bookmark() {
    try { const b = JSON.parse(localStorage.getItem(bookmarkKey)); return b && Number.isInteger(b.page) && b.page >= 1 && b.page <= 604 ? b : null; } catch (_) { return null; }
  }
  function updateBookmark() {
    const b = bookmark(), button = root.querySelector('[data-resume]');
    button.hidden = !b;
    if (b) button.textContent = `${copy('Continue reading', 'Lanjutkan bacaan')} · ${b.verse || copy('Page', 'Halaman') + ' ' + b.page}`;
  }
  function saveBookmark(verse) {
    try {
      localStorage.setItem(bookmarkKey, JSON.stringify({page, verse: verse || null}));
      bookmarkStatus.textContent = copy(`Reading bookmark saved on this device: ${verse || 'page ' + page}.`, `Penanda bacaan disimpan di perangkat ini: ${verse || 'halaman ' + page}.`);
      updateBookmark();
    } catch (_) { bookmarkStatus.textContent = copy('Could not save the bookmark on this device.', 'Penanda tidak dapat disimpan di perangkat ini.'); }
  }
  function refreshNav() {
    input.value = String(page);
    root.querySelector('[data-page-label]').textContent = `${copy('Page', 'Halaman')} ${page}`;
    status.textContent = `${page} / 604`;
    for (const [selector, n] of [['[data-prev]',page-1],['[data-next]',page+1]]) {
      const link = root.querySelector(selector); const disabled = n < 1 || n > 604;
      link.setAttribute('aria-disabled', String(disabled));
      link.href = pageURL(disabled ? page : n);
    }
  }
  async function loadPage(next, push = true) {
    if (!Number.isInteger(next) || next < 1 || next > 604) return;
    page = next; selected = null; if (resumedVerse && bookmark()?.page !== page) resumedVerse = null; refreshNav();
    if (push) { history.pushState({page}, '', pageURL(page)); mushaf.scrollIntoView({block:'start'}); }
    const current = ++request;
    mushaf.setAttribute('aria-busy', 'true');
    mushaf.replaceChildren();
    const loading = document.createElement('p'); loading.className = 'reader-loading'; loading.textContent = copy('Loading page…','Memuat halaman…'); mushaf.append(loading);
    try {
      const response = await fetch(assetURL(page), {credentials:'omit'});
      if (!response.ok) throw new Error('Mushaf unavailable');
      const source = new DOMParser().parseFromString(await response.text(), 'image/svg+xml');
      const svg = source.documentElement, viewBox = svg.getAttribute('viewBox');
      if (svg.localName !== 'svg' || !viewBox || !/^[-+\d.eE\s,]+$/.test(viewBox)) throw new Error('Invalid page');
      const shapes = Array.from(svg.querySelectorAll('path.ayahPolygon'));
      if (!shapes.length) throw new Error('Missing verse regions');
      const overlay = make('svg', {viewBox, class:'mushaf-overlay', role:'group', 'aria-label':copy('Select a verse','Pilih ayat')});
      for (const shape of shapes) {
        const surah = Number(shape.getAttribute('surah')), ayah = Number(shape.getAttribute('ayah')), path = shape.getAttribute('d');
        if (!Number.isInteger(surah) || surah < 1 || surah > 114 || !Number.isInteger(ayah) || ayah < 1 || ayah > 286 || !path || !/^[MmLlHhVvCcSsQqTtAaZz\d\s,\.eE+\-]+$/.test(path)) throw new Error('Invalid verse region');
        const hit = make('path', {d:path, class:'mushaf-verse', tabindex:'0', role:'button', 'aria-label':`${copy('Verse','Ayat')} ${surah}:${ayah}`});
        if (`${surah}:${ayah}` === resumedVerse) hit.classList.add('is-bookmarked');
        hit.addEventListener('click', () => { if (Date.now() >= blockClickUntil) openVerse(surah, ayah); });
        hit.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openVerse(surah, ayah); } });
        overlay.append(hit);
      }
      if (current !== request) return;
      // The SVG is displayed as an image. Only validated geometry is copied into the interactive overlay.
      const image = document.createElement('img'); image.src = assetURL(page); image.alt = `${copy('Madinah Mushaf, page','Mushaf Madinah, halaman')} ${page}`;
      image.addEventListener('error', () => { if (current === request) showLoadError(); });
      mushaf.replaceChildren(image,overlay); mushaf.setAttribute('aria-busy','false');
    } catch (_) { if (current === request) showLoadError(); }
  }
  function showLoadError() {
    mushaf.setAttribute('aria-busy','false');
    const error = document.createElement('p'); error.className='reader-loading'; error.textContent=copy('Could not load this mushaf page. Check your connection and try again.','Halaman mushaf tidak dapat dimuat. Periksa koneksi dan coba lagi.');
    const retry = document.createElement('button'); retry.type='button'; retry.textContent=copy('Try again','Coba lagi'); retry.addEventListener('click',()=>loadPage(page,false));
    mushaf.replaceChildren(error,retry);
  }
  async function openVerse(surah, ayah) {
    const ref = `${surah}:${ayah}`; selected = ref;
    document.querySelector('#verse-title').textContent = ref;
    document.querySelector('[data-verse-text]').textContent = '';
    document.querySelector('[data-verse-translation]').textContent = '';
    const verseStatus = document.querySelector('[data-verse-status]'); verseStatus.textContent = copy('Loading verse…','Memuat ayat…');
    document.querySelector('[data-ayah-link]').href = `/ayah/${surah}/${ayah}?lang=${encodeURIComponent(root.dataset.lang)}`;
    const item = document.querySelector('[data-collection-ayah]'); if (item) item.value = ref;
    const returnTo = document.querySelector('[data-collection-return]'); if (returnTo) returnTo.value = pageURL(page);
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
  root.querySelector('.reader-page-form').addEventListener('submit', e => { e.preventDefault(); loadPage(Number(input.value)); });
  for (const [selector, step] of [['[data-prev]',-1],['[data-next]',1]]) root.querySelector(selector).addEventListener('click', e => { e.preventDefault(); loadPage(page + step); });
  root.querySelector('[data-bookmark-page]').addEventListener('click', () => saveBookmark(null));
  root.querySelector('[data-resume]').addEventListener('click', () => { const b=bookmark(); if (b) { resumedVerse = b.verse; loadPage(b.page); } });
  document.querySelector('[data-bookmark-verse]').addEventListener('click', () => { if (selected) { saveBookmark(selected); dialog.close(); } });
  document.querySelector('[data-close-dialog]').addEventListener('click', () => dialog.close());
  dialog.addEventListener('click', e => { if (e.target === dialog) dialog.close(); });
  mushaf.addEventListener('touchstart', e => { if (e.touches.length === 1) start={x:e.touches[0].clientX,y:e.touches[0].clientY}; }, {passive:true});
  mushaf.addEventListener('touchend', e => { if (!start || !e.changedTouches.length) return; const dx=e.changedTouches[0].clientX-start.x, dy=e.changedTouches[0].clientY-start.y; start=null; if (Math.abs(dx)>60 && Math.abs(dx)>Math.abs(dy)*1.4) { blockClickUntil=Date.now()+500; loadPage(page+(dx>0?1:-1)); } }, {passive:true});
  mushaf.addEventListener('touchcancel', () => { start=null; }, {passive:true});
  window.addEventListener('popstate', () => { const n=Number(new URL(location.href).searchParams.get('page') || 1); if (Number.isInteger(n) && n>=1 && n<=604) loadPage(n,false); });
  updateBookmark(); loadPage(page,false);
})();
