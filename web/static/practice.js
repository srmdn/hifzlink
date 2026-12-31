(() => {
  const answer = document.querySelector('[data-practice-answer]');
  if (!answer) return;
  const summary = answer.querySelector('summary');
  const rating = document.querySelector('[data-practice-rating]');
  const buttons = Array.from(document.querySelectorAll('[data-rating]'));
  const status = document.querySelector('[data-rating-status]');
  answer.addEventListener('toggle', () => {
    summary.textContent = answer.open ? summary.dataset.openLabel : summary.dataset.closedLabel;
    if (rating) rating.hidden = !answer.open;
  });
  buttons.forEach(button => button.addEventListener('click', () => {
    buttons.forEach(item => item.setAttribute('aria-pressed', String(item === button)));
    if (status) status.textContent = status.dataset.prefix + ': ' + button.textContent;
  }));
  document.querySelector('[data-practice-reset]')?.addEventListener('click', () => {
    answer.open = false;
    buttons.forEach(item => item.setAttribute('aria-pressed', 'false'));
    if (status) status.textContent = '';
    answer.querySelectorAll('details').forEach(item => { item.open = false; });
    summary.focus();
  });
})();

(() => {
  const quiz = document.querySelector('[data-quiz]');
  if (!quiz) return;
  const id = quiz.lang === 'id';
  const pairs = JSON.parse(quiz.querySelector('[data-quiz-data]').dataset.bank || '[]').map(refs => ({
    refs, url: `/compare?${new URLSearchParams({ayah1: refs[0], ayah2: refs[1], lang: id ? 'id' : 'en'})}`,
  }));
  const promptCounts = new Map();
  pairs.forEach(pair => pair.refs.forEach(ref => promptCounts.set(ref, (promptCounts.get(ref) || 0) + 1)));
  const filter = quiz.querySelector('[data-filter]');
  filter.hidden = false;
  if (!quiz.dataset.scope) return;
  if (!pairs.length) {
    const empty = quiz.querySelector('[data-empty]');
    function updateEmpty() {
      empty.hidden = filter.elements.scope.value !== quiz.dataset.scope;
      quiz.querySelector('[data-start]').disabled = !empty.hidden;
    }
    filter.addEventListener('change', updateEmpty);
    updateEmpty();
    return;
  }
  const intro = quiz.querySelector('[data-intro]'), round = quiz.querySelector('[data-round]');
  const results = quiz.querySelector('[data-results]'), options = quiz.querySelector('[data-options]');
  const reveal = quiz.querySelector('[data-reveal]'), assess = quiz.querySelector('[data-assess]');
  const retry = quiz.querySelector('[data-retry]'), review = quiz.querySelector('[data-review]');
  let queue = [...pairs], history = [], needsReview = new Set(), autoRequeued = new Set(), roundToken = 0;
  function card(pair, i) {
    const el = document.createElement('div'); el.className = 'quiz-option quiz-verse';
    const ref = document.createElement('span'); ref.className = 'quiz-option-ref';
    ref.textContent = `${pair.verses[i].name} · ${pair.refs[i]}`;
    const text = document.createElement('span'); text.className = 'quiz-arabic';
    text.lang = 'ar'; text.dir = 'rtl'; text.textContent = pair.verses[i].text;
    el.append(ref, text); return el;
  }
  async function showRound() {
    if (!queue.length) return showResults();
    const token = ++roundToken, pair = queue[0];
    intro.hidden = true; results.hidden = true; round.hidden = false;
    assess.hidden = true; reveal.hidden = true;
    quiz.querySelector('[data-highlight-status]').textContent = '';
    quiz.querySelector('[data-count]').textContent = id ? `${history.length} dinilai` : `${history.length} assessed`;
    options.replaceChildren();
    const hint = quiz.querySelector('[data-target-hint]');
    const status = quiz.querySelector('[data-load-status]'), loadRetry = quiz.querySelector('[data-load-retry]');
    hint.hidden = true; loadRetry.hidden = true;
    status.textContent = id ? 'Memuat ayat…' : 'Loading verses…';
    round.querySelector('h2').focus();
    try {
      if (!pair.verses) {
        const responses = await Promise.all(pair.refs.map(ref => fetch(`/api/ayah/${ref.replace(':', '/')}?lang=${id ? 'id' : 'en'}`)));
        if (responses.some(response => !response.ok)) throw new Error('verse unavailable');
        const verses = await Promise.all(responses.map(response => response.json()));
        if (verses.some(verse => typeof verse.text !== 'string' || typeof verse.surah_name !== 'string')) throw new Error('invalid verse');
        pair.verses = verses.map(verse => ({text: verse.text, name: verse.surah_name}));
      }
      if (token !== roundToken || queue[0] !== pair) return;
      status.textContent = '';
      options.replaceChildren(card(pair, 0));
      hint.hidden = promptCounts.get(pair.refs[0]) < 2;
      hint.textContent = hint.hidden ? '' : `${id ? 'Ingat ayat pembanding' : 'Recall the similar verse'}: ${pair.verses[1].name} · ${pair.refs[1]}`;
      quiz.querySelector('[data-compare]').href = pair.url;
      reveal.hidden = false;
    } catch (_) {
      if (token !== roundToken || queue[0] !== pair) return;
      status.textContent = id ? 'Ayat belum dapat dimuat. Coba lagi.' : 'The verses could not be loaded. Try again.';
      loadRetry.hidden = false;
    }
  }
  function markWords(element, indices) {
    const marked = new Set(indices || []);
    const pieces = element.textContent.split(/(\s+)/); let position = 0;
    element.replaceChildren();
    pieces.forEach(piece => {
      if (!piece) return;
      if (/^\s+$/.test(piece)) { element.append(document.createTextNode(piece)); return; }
      if (marked.has(position)) {
        const mark = document.createElement('mark'); mark.className = 'word-unique'; mark.textContent = piece; element.append(mark);
      } else element.append(document.createTextNode(piece));
      position++;
    });
  }
  reveal.addEventListener('click', async () => {
    const pair = queue[0], token = roundToken;
    options.append(card(pair, 1)); reveal.hidden = true; assess.hidden = false;
    assess.querySelector('[data-rate]').focus();
    const status = quiz.querySelector('[data-highlight-status]');
    status.textContent = id ? 'Menyiapkan sorotan…' : 'Preparing highlights…';
    try {
      const params = new URLSearchParams({ayah1: pair.refs[0], ayah2: pair.refs[1]});
      const response = await fetch(`/api/practice/differences?${params}`);
      if (!response.ok) throw new Error('highlight unavailable');
      const data = await response.json();
      if (token !== roundToken || queue[0] !== pair || assess.hidden) return;
      const texts = options.querySelectorAll('.quiz-arabic');
      markWords(texts[0], data.ayah1); markWords(texts[1], data.ayah2);
      status.textContent = id ? 'Sorotan menandai kata yang berbeda atau tidak sejajar secara otomatis, bukan semua kata yang mirip. Periksa kembali dalam konteks ayat.' : 'Highlights automatically mark words that differ or do not align, not all similar words. Check them in the context of each verse.';
    } catch (_) {
      if (token === roundToken && queue[0] === pair && !assess.hidden) status.textContent = id ? 'Sorotan belum tersedia. Kamu tetap bisa membandingkan kedua ayat.' : 'Highlights are unavailable. You can still compare both verses.';
    }
  });
  quiz.querySelectorAll('[data-rate]').forEach(button => button.addEventListener('click', () => {
    const pair = queue.shift(), remembered = button.dataset.rate === 'remembered';
    history.push({ pair, remembered });
    if (remembered) {
      needsReview.delete(pair);
    } else {
      needsReview.add(pair);
      if (!autoRequeued.has(pair)) {
        autoRequeued.add(pair);
        queue.splice(Math.min(3, queue.length), 0, pair);
      }
    }
    showRound();
  }));
  function showResults() {
    roundToken++;
    round.hidden = true; results.hidden = false;
    const count = needsReview.size;
    quiz.querySelector('[data-score]').textContent = id
      ? `${history.length} penilaian · ${count} pasangan perlu diulang. Hasil berdasarkan penilaianmu sendiri.`
      : `${history.length} assessments · ${count} pairs to review. Results are self-assessed.`;
    review.replaceChildren();
    needsReview.forEach(pair => {
      const item = document.createElement('div'); item.className = 'quiz-review-item';
      const info = document.createElement('span'); info.textContent = `${pair.refs[0]} ↔ ${pair.refs[1]}`;
      const link = document.createElement('a'); link.href = pair.url; link.textContent = id ? 'Bandingkan ayat' : 'Compare verses';
      item.append(info, link); review.append(item);
    });
    retry.hidden = count === 0;
    quiz.querySelector('[data-score]').focus();
  }
  quiz.querySelector('[data-finish]').addEventListener('click', showResults);
  quiz.querySelector('[data-load-retry]').addEventListener('click', showRound);
  retry.addEventListener('click', () => { queue = [...needsReview]; autoRequeued = new Set(); showRound(); });
  quiz.querySelector('[data-restart]').addEventListener('click', () => filter.requestSubmit());
  const compare = quiz.querySelector('[data-compare]'); compare.target = '_blank'; compare.rel = 'noopener';
  showRound();
})();
