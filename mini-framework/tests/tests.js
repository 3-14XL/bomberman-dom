import { h, render, mount, createStore, createRouter, listen } from '../src/index.js';

const results = document.getElementById('results');
const same = (a, b) => { if (JSON.stringify(a) !== JSON.stringify(b)) throw new Error(`${JSON.stringify(a)} au lieu de ${JSON.stringify(b)}`); };
const wait = (ms = 0) => new Promise((r) => { setTimeout(r, ms); });
const key = (el, k, more) => el.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, ...more }));

async function test(name, fn) {
  const box = document.createElement('div');
  document.getElementById('box').append(box);
  let error = '';
  try { await fn(box); } catch (e) { error = ` : ${e.message}`; }
  box.remove();
  const li = document.createElement('li');
  li.textContent = `${error ? 'ÉCHEC' : 'ok'} ${name}${error}`;
  li.className = error ? 'ko' : 'ok';
  results.append(li);
}

await test('éléments, attributs et imbrication', (box) => {
  render(h('a', { href: '#/x', class: ['a', false, 'b'], hidden: false, style: { color: 'red' } }, 'n=', 1, h('b', {}, '!')), box);
  same(box.innerHTML, '<a href="#/x" class="a b" style="color:red">n=1<b>!</b></a>');
  render(h('a', { hidden: true }), box);
  same(box.innerHTML, '<a hidden=""></a>');
});
await test('le texte ne peut pas injecter de HTML', (box) => {
  render(h('p', {}, '<img src=x>'), box);
  same(box.querySelector('img'), null);
});
await test('les clés conservent les éléments déplacés', (box) => {
  const list = (ids) => h('ul', {}, ids.map((id) => h('li', { key: id }, id)));
  render(list(['a', 'b', 'c', 'd']), box);
  const before = Object.fromEntries([...box.querySelectorAll('li')].map((li) => [li.textContent, li]));
  render(list(['d', 'x', 'b', 'a']), box);
  const after = [...box.querySelectorAll('li')];
  same(after.map((li) => li.textContent), ['d', 'x', 'b', 'a']);
  same([after[0] === before.d, after[2] === before.b, after[3] === before.a], [true, true, true]);
});
await test('ordre correct après 300 mélanges au hasard', (box) => {
  for (let n = 0; n < 300; n++) {
    const ids = [...'abcdefgh'].filter(() => Math.random() > 0.4).sort(() => Math.random() - 0.5);
    render(h('ul', {}, Math.random() > 0.5 && h('i', {}, '*'), ids.map((id) => h('li', { key: id }, id)), 'fin'), box);
    same(box.textContent.replace('*', ''), `${ids.join('')}fin`);
  }
});
await test('une condition fausse ne recrée pas les voisins', (box) => {
  render(h('div', {}, true && h('p'), h('input')), box);
  const input = box.querySelector('input');
  input.focus();
  render(h('div', {}, false && h('p'), h('input')), box);
  same(document.activeElement === input, true);
});
await test('checked suit l’état même après un clic', (box) => {
  const view = () => h('input', { type: 'checkbox', checked: false });
  render(view(), box);
  box.firstChild.click();
  render(view(), box);
  same(box.firstChild.checked, false);
});
await test('clic, remontée et stopPropagation', (box) => {
  const log = [];
  render(h('div', { on: { click: () => log.push('div') } },
    h('button', { on: { click: () => log.push('a') } }),
    h('button', { on: { click: (e) => { log.push('b'); e.stopPropagation(); } } })), box);
  box.querySelectorAll('button').forEach((b) => b.click());
  same(log, ['a', 'div', 'b']);
});
await test('raccourcis clavier', (box) => {
  const log = [];
  render(h('input', { on: { 'keydown.enter': () => log.push('enter'), 'keydown.ctrl.s': () => log.push('save') } }), box);
  key(box.firstChild, 'Enter'); key(box.firstChild, 's'); key(box.firstChild, 's', { ctrlKey: true });
  same(log, ['enter', 'save']);
});
await test('blur fonctionne et un événement retiré ne se déclenche plus', (box) => {
  let n = 0;
  render(h('input', { on: { blur: () => n++, click: () => n++ } }), box);
  const input = box.firstChild;
  input.focus(); input.blur();
  render(h('input'), box);
  input.focus(); input.blur(); input.click();
  same(n, 1);
});
await test('listen et son arrêt', () => {
  let n = 0;
  const stop = listen('keydown.esc', () => n++);
  key(document.body, 'Escape'); stop(); key(document.body, 'Escape');
  same(n, 1);
});
await test('store : plusieurs set, un seul rendu', async (box) => {
  const store = createStore({ n: 0 });
  let renders = 0;
  const stop = mount(box, (s) => { renders++; return h('b', {}, s.n); }, store);
  store.set({ n: 1 }); store.set((s) => ({ n: s.n + 1 })); store.set({ n: 2 });
  await wait();
  same([box.textContent, renders], ['2', 2]);
  stop();
  same(box.innerHTML, '');
});
await test('onMount et onUnmount', (box) => {
  const log = [];
  render(h('div', {}, h('p', { onMount: (el) => log.push(el.isConnected), onUnmount: () => log.push('fin') })), box);
  render(null, box);
  same(log, [true, 'fin']);
});
await test('routeur : URL vers état et état vers URL', async () => {
  const store = createStore();
  const router = createRouter(store, { '/': 'home', '/room/:id': 'room', '*': 'lost' });
  same(store.get().route.name, 'home');
  router.navigate('/room/a%20b'); await wait(30);
  same([store.get().route.name, store.get().route.params.id, location.hash], ['room', 'a b', '#/room/a%20b']);
  location.hash = '/nope/x/y'; await wait(30);
  same(store.get().route.name, 'lost');
  router.stop(); location.hash = '';
});
document.body.dataset.done = results.querySelectorAll('.ko').length;
