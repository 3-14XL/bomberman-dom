import { h, mount, createStore, createRouter } from '../src/index.js';

const store = createStore({ todos: [], editing: null, nextId: 1 });
createRouter(store, { '/': 'all', '/active': 'active', '/completed': 'completed', '*': 'all' });

// --- Actions : les seules fonctions qui modifient l'état ---
const add = (title) => store.set((s) => ({
  todos: [...s.todos, { id: s.nextId, title, completed: false }],
  nextId: s.nextId + 1,
}));
const update = (id, change) => store.set((s) => ({
  todos: s.todos.map((t) => (t.id === id ? { ...t, ...change } : t)),
}));
const remove = (id) => store.set((s) => ({ todos: s.todos.filter((t) => t.id !== id) }));
const toggleAll = (completed) => store.set((s) => ({ todos: s.todos.map((t) => ({ ...t, completed })) }));
const clearCompleted = () => store.set((s) => ({ todos: s.todos.filter((t) => !t.completed) }));

function commitEdit(id, value) {
  if (store.get().editing !== id) return; // Entrée puis blur : on ne valide qu'une fois
  store.set({ editing: null });
  const title = value.trim();
  if (title) update(id, { title });
  else remove(id);
}

// --- Vues : état -> objets ---
const Header = () => h('header', { class: 'header', 'data-testid': 'header' },
  h('h1', {}, 'todos'),
  h('input', {
    class: 'new-todo',
    type: 'text',
    'data-testid': 'text-input',
    'aria-label': 'New Todo Input',
    placeholder: 'What needs to be done?',
    onMount: (el) => el.focus(),
    on: {
      'keydown.enter': (event, el) => {
        const title = el.value.trim();
        if (!title) return;
        add(title);
        el.value = '';
      },
    },
  }));

const Item = (todo, editing) => h('li', {
  key: todo.id,
  class: [todo.completed && 'completed', editing && 'editing'],
  'data-testid': 'todo-item',
},
h('div', { class: 'view' },
  h('input', {
    class: 'toggle',
    type: 'checkbox',
    'data-testid': 'todo-item-toggle',
    checked: todo.completed,
    on: { change: () => update(todo.id, { completed: !todo.completed }) },
  }),
  h('label', {
    'data-testid': 'todo-item-label',
    on: { dblclick: () => store.set({ editing: todo.id }) },
  }, todo.title),
  h('button', {
    class: 'destroy',
    'data-testid': 'todo-item-button',
    'aria-label': 'Delete todo',
    on: { click: () => remove(todo.id) },
  })),
editing && h('input', {
  class: 'edit',
  type: 'text',
  'data-testid': 'text-input',
  'aria-label': 'Edit todo',
  onMount: (el) => { el.value = todo.title; el.focus(); },
  on: {
    'keydown.enter': (event, el) => commitEdit(todo.id, el.value),
    'keydown.esc': () => store.set({ editing: null }),
    blur: (event, el) => commitEdit(todo.id, el.value),
  },
}));

const Main = ({ todos, route, editing }) => {
  const visible = todos.filter((t) => route.name === 'all' || t.completed === (route.name === 'completed'));
  return h('main', { class: 'main', 'data-testid': 'main', hidden: !todos.length },
    h('div', { class: 'toggle-all-container' },
      h('input', {
        class: 'toggle-all',
        type: 'checkbox',
        id: 'toggle-all',
        'data-testid': 'toggle-all',
        checked: visible.length > 0 && visible.every((t) => t.completed),
        on: { change: (event, el) => toggleAll(el.checked) },
      }),
      h('label', { class: 'toggle-all-label', for: 'toggle-all' }, 'Toggle All Input')),
    h('ul', { class: 'todo-list', 'data-testid': 'todo-list' },
      visible.map((t) => Item(t, editing === t.id))));
};

const FilterLink = (name, href, label, route) => h('li', {},
  h('a', { class: [route.name === name && 'selected'], href }, label));

const Footer = ({ todos, route }) => {
  const left = todos.filter((t) => !t.completed).length;
  return h('footer', { class: 'footer', 'data-testid': 'footer', hidden: !todos.length },
    h('span', { class: 'todo-count' }, `${left} ${left === 1 ? 'item' : 'items'} left!`),
    h('ul', { class: 'filters', 'data-testid': 'footer-navigation' },
      FilterLink('all', '#/', 'All', route),
      FilterLink('active', '#/active', 'Active', route),
      FilterLink('completed', '#/completed', 'Completed', route)),
    h('button', {
      class: 'clear-completed',
      hidden: left === todos.length,
      on: { click: clearCompleted },
    }, 'Clear completed'));
};

mount(document.getElementById('root'), (state) => [Header(), Main(state), Footer(state)], store);
