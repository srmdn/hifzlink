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
  const copy = id ? {
    question: 'Soal', correct: 'Tepat! Yuk, lanjut.', wrong: 'Belum tepat. Jawaban yang benar:',
    score: (n, total) => `${n} dari ${total} jawaban tepat. Setiap latihan membantu hafalanmu.`,
    right: 'Tepat', retry: 'Perlu diulang', compare: 'Bandingkan ayat',
  } : {
    question: 'Question', correct: 'Correct! Let’s keep going.', wrong: 'Not quite. The correct answer is:',
    score: (n, total) => `${n} of ${total} correct.`,
    right: 'Correct', retry: 'Review again', compare: 'Compare verses',
  };
  let pairs = Array.from(quiz.querySelectorAll('[data-pair]'), el => ({
    refs: [el.dataset.ref1, el.dataset.ref2], url: el.dataset.url,
    verses: Array.from(el.querySelectorAll('span'), verse => verse.textContent),
  }));
  const filter = quiz.querySelector('[data-filter]');
  const retry = quiz.querySelector('[data-retry]');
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
  const intro = quiz.querySelector('[data-intro]');
  const round = quiz.querySelector('[data-round]');
  const results = quiz.querySelector('[data-results]');
  const options = quiz.querySelector('[data-options]');
  const feedback = quiz.querySelector('[data-feedback]');
  const next = quiz.querySelector('[data-next]');
  let index = 0, answers = [];
  function showRound() {
    intro.hidden = true; results.hidden = true; round.hidden = false;
    feedback.hidden = true; feedback.textContent = ''; next.hidden = true;
    const pair = pairs[index];
    const target = Math.floor(Math.random() * 2);
    quiz.querySelector('[data-count]').textContent = `${copy.question} ${index + 1} / ${pairs.length}`;
    quiz.querySelector('[data-progress]').style.width = `${(index + 1) / pairs.length * 100}%`;
    quiz.querySelector('[data-ref]').textContent = pair.refs[0];
    options.replaceChildren();
    [0, 1].forEach(choice => {
      const verse = pair.verses[choice === target ? 0 : 1];
      const button = document.createElement('button');
      button.type = 'button'; button.className = 'quiz-option';
      const label = document.createElement('span'); label.className = 'quiz-option-label'; label.textContent = choice ? 'B' : 'A';
      const text = document.createElement('span'); text.className = 'quiz-arabic'; text.lang = 'ar'; text.dir = 'rtl'; text.textContent = verse;
      button.append(label, text);
      button.addEventListener('click', () => {
        if (answers.length !== index) return;
        const correct = choice === target;
        answers.push(correct);
        Array.from(options.children).forEach((item, i) => {
          item.disabled = true;
          if (i === target) item.classList.add('is-correct');
          const ref = document.createElement('span');
          ref.className = 'quiz-option-ref';
          ref.textContent = i === target ? `✓ ${pair.refs[0]}` : pair.refs[1];
          item.append(ref);
          if (!correct && i === choice) item.classList.add('is-incorrect');
        });
        feedback.classList.toggle('is-incorrect', !correct);
        feedback.textContent = correct ? copy.correct : `${copy.wrong} ${target ? 'B' : 'A'} (${pair.refs[0]}).`;
        feedback.hidden = false; next.hidden = false; next.focus();
      });
      options.append(button);
    });
    round.querySelector('h2').focus();
  }
  function showResults() {
    round.hidden = true; results.hidden = false;
    quiz.querySelector('[data-score]').textContent = copy.score(answers.filter(Boolean).length, pairs.length);
    const review = quiz.querySelector('[data-review]'); review.replaceChildren();
    pairs.forEach((pair, i) => {
      const item = document.createElement('div'); item.className = 'quiz-review-item';
      const info = document.createElement('span'); info.textContent = `${pair.refs[0]} ↔ ${pair.refs[1]} · ${answers[i] ? copy.right : copy.retry}`;
      const link = document.createElement('a'); link.href = pair.url; link.textContent = copy.compare;
      item.append(info, link); review.append(item);
    });
    retry.hidden = answers.every(Boolean);
    quiz.querySelector('[data-score]').focus();
  }
  function start() {
    index = 0;
    answers = [];
    showRound();
  }
  next.addEventListener('click', () => {
    if (next.hidden || round.hidden) return;
    index++;
    if (index < pairs.length) showRound();
    else showResults();
  });
  retry.addEventListener('click', () => {
    pairs = pairs.filter((_, i) => !answers[i]);
    start();
  });
  quiz.querySelector('[data-restart]').addEventListener('click', () => filter.requestSubmit());
  start();
})();
