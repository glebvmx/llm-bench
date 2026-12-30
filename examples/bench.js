'use strict';

const byId = id => document.getElementById(id);
const element = (type, text, className) => {
  const node = document.createElement(type);
  if (text !== undefined) node.textContent = text;
  if (className) node.className = className;
  return node;
};

const theme = byId('theme');
function setDark(dark) {
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  theme.setAttribute('aria-pressed', String(dark));
}
setDark(window.matchMedia('(prefers-color-scheme: dark)').matches);
theme.onclick = () => setDark(document.documentElement.dataset.theme !== 'dark');

function comparison(data) {
  const {models, categories, securityTotal} = data;
  const tasks = Object.values(categories).reduce((n, value) => n + value, 0);
  const count = (tasks + securityTotal) * models.length;
  const date = byId('date');
  date.dateTime = data.date;
  date.textContent = new Date(data.date).toLocaleDateString('en-GB',
    {year:'numeric', month:'short', day:'numeric', timeZone:'UTC'});
  byId('summary').textContent = models.length + ' models · ' + count +
    ' evaluations · Judged by Claude Opus 5.6';

  const decimal = n => n.toFixed(2);
  const fraction = total => n => n + '/' + total;
  const metrics = [
    {title:'Score', value:m => m.score, max:100, view:'scores', hint:'Main score out of 100'},
    {title:'Passes', value:m => m.passed, max:tasks, view:'checks', hint:'Main tasks passed', format:fraction(tasks)},
    {title:'Security', value:m => m.security.passed, max:securityTotal, view:'profile',
      hint:'Security tasks passed', format:fraction(securityTotal)},
    {title:'Accuracy', value:m => m.security.correctness, max:100, view:'profile',
      hint:'Technical correctness on security tasks', format:n => decimal(n) + '%'},
    {title:'Speed', value:m => m.tokensPerSecond, view:'speed', hint:'Mean tokens per second'},
    {title:'Latency', value:m => m.latencySeconds, view:'speed', hint:'Mean generation time · Lower is better',
      format:n => decimal(n) + ' s', lower:true}
  ];
  const tables = {
    checks: {
      headers:['Go', 'Kubernetes', 'Terraform', 'Written'],
      cells:m => ['go','kubernetes','terraform','written'].map(k => fraction(categories[k])(m.checks[k])),
      note:'Tools check the first three categories. A written answer passes with a grade of 5/10 or higher.'
    },
    scores: {
      headers:['Validation', 'Knowledge', 'Speed', 'Score'],
      cells:m => [m.validation, m.knowledge, m.performance, m.score].map(decimal),
      note:'Each component uses a 100-point scale. A mean speed of 75 tokens/s earns the full speed score.'
    },
    profile: {
      headers:['Passed', 'Hallucinations', 'Technical accuracy', 'Completeness'],
      cells:m => [fraction(securityTotal)(m.security.passed), m.security.hallucinations,
        decimal(m.security.correctness) + '%', decimal(m.security.completeness) + '%'],
      note:'The judge grades correctness and completeness separately. Each task accounts for 7.14% of the pass rate.'
    },
    speed: {
      headers:['Tokens/s', 'Seconds per answer', 'Output limit'],
      cells:m => [decimal(m.tokensPerSecond), decimal(m.latencySeconds),
        m.higherLimitTasks ? 'Mixed' : (m.maxTokens ?? data.defaultLimit).toLocaleString('en-US')],
      note:'Averages for the main suite, including provider queues and network time. Each model used one worker.'
    }
  };

  const filter = byId('filter');
  const sort = byId('sort');
  const detail = byId('detail');
  let metric = metrics[0];

  function select(next) {
    metric = next;
    detail.value = next.view;
    draw();
  }

  function draw() {
    const profile = metric.view === 'profile';
    const standard = m => (profile ? m.security : m).comparable;
    filter.closest('label').hidden = models.every(standard);
    const visible = models.filter(m => !filter.checked || standard(m));
    const direction = (metric.lower ? 1 : -1) * (sort.value === 'reverse' ? -1 : 1);
    visible.sort((a, b) => {
      if (sort.value === 'name') return a.name.localeCompare(b.name);
      const group = Number(standard(b)) - Number(standard(a));
      return group || direction * (metric.value(a) - metric.value(b));
    });

    const buttons = byId('metrics').children;
    metrics.forEach((item, i) => buttons[i].setAttribute('aria-pressed', String(metric === item)));
    const ceiling = metric.max || Math.max(1, ...models.map(metric.value));
    const format = metric.format || decimal;
    const chart = byId('plot');
    chart.replaceChildren();
    for (const model of visible) {
      const changed = !standard(model);
      const row = element('div', undefined, changed ? 'row mixed' : 'row');
      const label = element('span', model.name + (changed ? ' †' : ''), 'model');
      const track = element('div', undefined, 'track');
      const bar = element('div', undefined, 'bar');
      bar.style.width = (100 * metric.value(model) / ceiling) + '%';
      track.append(bar);
      row.append(label, track, element('span', format(metric.value(model)), 'value'));
      chart.append(row);
    }
    byId('measure').textContent = metric.hint;
    byId('changed').hidden = visible.every(standard);
    const table = tables[detail.value];
    const headings = element('tr');
    for (const label of ['Model', ...table.headers]) {
      const th = element('th', label);
      th.scope = 'col';
      headings.append(th);
    }
    byId('columns').replaceChildren(headings);
    const body = byId('rows');
    body.replaceChildren();
    for (const model of visible) {
      const row = element('tr');
      const th = element('th', model.name + (standard(model) ? '' : ' †'));
      th.scope = 'row';
      row.append(th);
      table.cells(model).forEach((value, index) => {
        const cell = element('td', value);
        cell.dataset.label = table.headers[index];
        row.append(cell);
      });
      body.append(row);
    }
    byId('caption').textContent = table.note;
  }

  for (const item of metrics) {
    const button = element('button', item.title);
    button.type = 'button';
    button.onclick = () => select(item);
    byId('metrics').append(button);
  }
  detail.onchange = () => select(metrics.find(m => m.view === detail.value));
  sort.onchange = filter.onchange = draw;
  select(metric);
  byId('dashboard').hidden = false;
  byId('fallback').hidden = true;
}

fetch(byId('snapshot').href)
  .then(response => {
    if (!response.ok) throw new Error('Missing comparison data');
    return response.json();
  })
  .then(comparison)
  .catch(() => {
    byId('fallback').prepend('The interactive chart could not load. ');
  });
