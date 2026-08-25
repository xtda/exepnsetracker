(() => {
  const amount = new Intl.NumberFormat('es-CO', { maximumFractionDigits: 0 });
  const money = { format: (value) => `COP ${amount.format(value)}` };

  function initCharts(root = document) {
    root.querySelectorAll('canvas[data-chart]:not([data-ready])').forEach((canvas) => {
      if (!window.Chart) return;
      const points = JSON.parse(canvas.dataset.points || '{}');
      const ingredient = canvas.dataset.chart === 'ingredient';
      const productHistory = canvas.dataset.chart === 'product-history';
      const cash = canvas.dataset.chart === 'cash';
      const datasets = productHistory
        ? [
            { label: 'Costo', data: points.costs, borderColor: '#d96c22', backgroundColor: '#d96c22', tension: .35 },
            { label: 'Precio', data: points.prices, borderColor: '#47715b', backgroundColor: '#47715b', tension: .35 },
          ]
        : ingredient
        ? [{ label: 'Costo unitario', data: points.values, borderColor: '#b95425', backgroundColor: '#b95425', tension: .35 }]
        : cash
        ? [
            { label: 'Ventas completadas', data: points.collections, borderColor: '#6a3f2d', backgroundColor: '#6a3f2d', tension: .35 },
            { label: 'Gastos pagados', data: points.expenses, borderColor: '#d96c22', backgroundColor: '#d96c22', tension: .35 },
            { label: 'Movimiento', data: points.cash, borderColor: '#47715b', backgroundColor: '#47715b', tension: .35 },
          ]
        : [
            { label: 'Ventas', data: points.sales, borderColor: '#6a3f2d', backgroundColor: '#6a3f2d', tension: .35 },
            { label: 'Costo estándar', data: points.cost, borderColor: '#d96c22', backgroundColor: '#d96c22', tension: .35 },
            { label: 'Margen', data: points.margin, borderColor: '#47715b', backgroundColor: '#47715b', tension: .35 },
          ];
      new Chart(canvas, {
        type: 'line', data: { labels: points.labels, datasets },
        options: { responsive: true, maintainAspectRatio: false, interaction: { mode: 'index', intersect: false },
          plugins: { legend: { position: 'bottom', labels: { usePointStyle: true, boxWidth: 8, color: '#604b41' } }, tooltip: { callbacks: { label: (ctx) => `${ctx.dataset.label}: ${money.format(ctx.raw)}` } } },
          scales: { x: { grid: { display: false }, ticks: { color: '#8c7a70' } }, y: { border: { display: false }, grid: { color: '#eee7e1' }, ticks: { color: '#8c7a70', callback: (v) => money.format(v) } } }
        }
      });
      canvas.dataset.ready = 'true';
    });
  }

  function clearRepeatedRow(row, index) {
    row.querySelectorAll('[name]').forEach((field) => {
      if (Number.isInteger(index)) field.name = field.name.replace(/_\d+$/, `_${index}`);
      if (field.tagName === 'SELECT') field.selectedIndex = 0;
      else if (field.type === 'checkbox' || field.type === 'radio') field.checked = false;
      else field.value = '';
    });
  }

  function initRepeaters(root = document) {
    root.querySelectorAll('[data-repeater]:not([data-ready])').forEach((repeater) => {
      const list = repeater.querySelector('[data-repeat-list]');
      const add = repeater.querySelector('[data-add-row]');
      if (!list || !add) return;
      repeater.dataset.ready = 'true';
      add.addEventListener('click', () => {
        const rows = list.querySelectorAll('[data-repeat-row]');
        if (!rows.length) return;
        const index = Number(repeater.dataset.nextIndex || rows.length);
        const row = rows[rows.length - 1].cloneNode(true);
        clearRepeatedRow(row, index);
        list.appendChild(row);
        repeater.dataset.nextIndex = String(index + 1);
        row.querySelector('select, input')?.focus();
      });
      list.addEventListener('click', (event) => {
        const remove = event.target.closest('[data-remove-row]');
        if (!remove) return;
        const row = remove.closest('[data-repeat-row]');
        const rows = list.querySelectorAll('[data-repeat-row]');
        if (!row) return;
        if (rows.length === 1) clearRepeatedRow(row);
        else row.remove();
      });
    });
  }

  function initCustomerSelectors(root = document) {
    root.querySelectorAll('[data-customer-select]:not([data-ready])').forEach((select) => {
      const fields = select.form?.querySelector('[data-new-customer-fields]');
      if (!fields) return;
      const name = fields.querySelector('[name="new_customer_name"]');
      const sync = () => {
        const creating = select.value === '';
        fields.hidden = !creating;
        if (name) name.required = creating;
      };
      select.dataset.ready = 'true';
      select.addEventListener('change', sync);
      sync();
    });
  }

  function initConfirmations(root = document) {
    root.querySelectorAll('form[data-confirm]:not([data-ready])').forEach((form) => {
      form.dataset.ready = 'true';
      form.addEventListener('submit', (event) => {
        if (!window.confirm(form.dataset.confirm)) event.preventDefault();
      });
    });
  }

  document.addEventListener('DOMContentLoaded', () => {
    initCharts();
    initRepeaters();
    initCustomerSelectors();
	initConfirmations();
    document.querySelector('[data-menu-toggle]')?.addEventListener('click', () => document.querySelector('[data-sidebar]')?.classList.toggle('is-open'));
  });
  document.body.addEventListener('htmx:afterSwap', (event) => { initCharts(event.target); initRepeaters(event.target); initCustomerSelectors(event.target); initConfirmations(event.target); });
  document.body.addEventListener('htmx:responseError', () => {
    const toast = document.querySelector('.toast-region');
    if (toast) { toast.textContent = 'No pudimos completar la acción.'; toast.classList.add('is-visible'); setTimeout(() => toast.classList.remove('is-visible'), 3500); }
  });
})();
