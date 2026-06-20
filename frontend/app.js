const state = {
  requests: [],
  quotes: [],
  orders: [],
  currencies: [],
};

const moneyFormatters = {};

function getMoneyFormatter(currency) {
  if (!moneyFormatters[currency]) {
    try {
      moneyFormatters[currency] = new Intl.NumberFormat('zh-CN', {
        style: 'currency',
        currency: currency,
      });
    } catch {
      moneyFormatters[currency] = new Intl.NumberFormat('zh-CN', {
        style: 'currency',
        currency: 'CNY',
      });
    }
  }
  return moneyFormatters[currency];
}

const $ = (selector) => document.querySelector(selector);

let currentExchangeRate = null;

document.addEventListener('DOMContentLoaded', () => {
  const requiredDate = new Date();
  requiredDate.setDate(requiredDate.getDate() + 21);
  $('#request-form').requiredDate.value = requiredDate.toISOString().slice(0, 10);

  const validUntil = new Date();
  validUntil.setDate(validUntil.getDate() + 10);
  $('#quote-form').validUntil.value = validUntil.toISOString().slice(0, 10);

  document.querySelectorAll('.nav-item').forEach((button) => {
    button.addEventListener('click', () => {
      document.querySelectorAll('.nav-item').forEach((item) => item.classList.remove('active'));
      button.classList.add('active');
      document.getElementById(button.dataset.target)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  });

  $('#refresh-btn').addEventListener('click', loadOverview);
  $('#request-form').addEventListener('submit', createRequest);
  $('#quote-form').addEventListener('submit', createQuote);
  $('#quote-currency-select').addEventListener('change', onCurrencyChange);
  loadCurrencies();
  loadOverview();
});

async function loadCurrencies() {
  try {
    const currencies = await api('/api/currencies');
    state.currencies = currencies;
    renderCurrencySelect();
  } catch (error) {
    toast('加载币种列表失败');
  }
}

function renderCurrencySelect() {
  const select = $('#quote-currency-select');
  select.innerHTML = state.currencies
    .map((c) => `<option value="${c.code}">${c.code} - ${c.name} (${c.symbol})</option>`)
    .join('');
  onCurrencyChange();
}

async function onCurrencyChange() {
  const currency = $('#quote-currency-select').value;
  const infoDiv = $('#exchange-rate-info');
  const submitBtn = $('#quote-submit-btn');
  
  if (!currency || currency === 'CNY') {
    infoDiv.innerHTML = '';
    currentExchangeRate = { rate: 1.0, source: '中国人民银行基准汇率', date: new Date().toISOString().slice(0, 10) };
    submitBtn.disabled = false;
    return;
  }

  infoDiv.innerHTML = '<span class="loading">正在获取汇率...</span>';
  submitBtn.disabled = true;

  try {
    const today = new Date().toISOString().slice(0, 10);
    const rate = await api(`/api/exchange-rate?currency=${currency}&date=${today}`);
    currentExchangeRate = rate;
    infoDiv.innerHTML = `
      <div class="rate-info">
        <span class="badge done">汇率已获取</span>
        <span>1 ${currency} = ${rate.rate.toFixed(4)} CNY</span>
        <span class="muted">来源：${rate.source} · ${rate.date}</span>
      </div>
    `;
    submitBtn.disabled = false;
  } catch (error) {
    currentExchangeRate = null;
    infoDiv.innerHTML = `
      <div class="rate-info error">
        <span class="badge warn">汇率缺失</span>
        <span class="danger">${error.message}，无法保存外币报价</span>
      </div>
    `;
    submitBtn.disabled = true;
  }
}

async function loadOverview() {
  const data = await api('/api/overview');
  applyState(data);
  toast('数据已刷新');
}

async function createRequest(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const payload = {
    itemName: form.itemName.value.trim(),
    quantity: Number(form.quantity.value),
    unit: form.unit.value.trim(),
    budgetCents: toCents(form.budget.value),
    requiredDate: form.requiredDate.value,
    requester: form.requester.value.trim(),
    note: form.note.value.trim(),
  };
  const data = await api('/api/requests', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  applyState(data);
  form.reset();
  toast('询价单已创建');
}

async function createQuote(event) {
  event.preventDefault();
  const form = event.currentTarget;
  const requestId = form.requestId.value;
  const currency = form.currency.value;
  if (!requestId) {
    toast('请先选择询价单');
    return;
  }
  if (currency !== 'CNY' && !currentExchangeRate) {
    toast('汇率数据缺失，无法保存外币报价');
    return;
  }
  const payload = {
    supplierName: form.supplierName.value.trim(),
    currency: currency,
    originalUnitPriceCents: toCents(form.unitPrice.value),
    originalFreightCents: toCents(form.freight.value),
    exchangeRate: currentExchangeRate?.rate || 1.0,
    exchangeRateSource: currentExchangeRate?.source || '中国人民银行基准汇率',
    exchangeRateDate: currentExchangeRate?.date || new Date().toISOString().slice(0, 10),
    leadDays: Number(form.leadDays.value),
    paymentTerms: form.paymentTerms.value.trim(),
    validUntil: form.validUntil.value,
    remark: form.remark.value.trim(),
  };
  const data = await api(`/api/requests/${requestId}/quotes`, {
    method: 'POST',
    body: JSON.stringify(payload),
  });
  applyState(data);
  toast('报价已保存');
}

async function createOrder(requestId, quoteId) {
  const quote = state.quotes.find((q) => q.id === quoteId);
  if (quote && quote.currency !== 'CNY' && (!quote.exchangeRate || quote.exchangeRate <= 0)) {
    toast('汇率数据缺失，无法生成订单');
    return;
  }
  const data = await api(`/api/requests/${requestId}/orders`, {
    method: 'POST',
    body: JSON.stringify({ quoteId }),
  });
  applyState(data);
  toast('采购订单已生成');
}

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  const data = await response.json();
  if (!response.ok) {
    throw new Error(data.error || 'request failed');
  }
  return data;
}

function applyState(data) {
  state.requests = data.requests || [];
  state.quotes = data.quotes || [];
  state.orders = data.orders || [];
  renderMetrics();
  renderSelects();
  renderRequests();
}

function renderMetrics() {
  const openRequests = state.requests.filter((item) => item.status === 'quoting').length;
  const quoteCount = state.quotes.length;
  const orderCount = state.orders.length;
  const totalSpend = state.orders.reduce((sum, order) => sum + order.totalCents, 0);
  $('#metrics').innerHTML = [
    metric('待比价询价单', openRequests),
    metric('已收报价', quoteCount),
    metric('已生成订单', orderCount),
    metric('订单金额', formatCents(totalSpend)),
  ].join('');
}

function metric(label, value) {
  return `<div class="metric"><span>${escapeHTML(label)}</span><strong>${escapeHTML(String(value))}</strong></div>`;
}

function renderSelects() {
  const quoting = state.requests.filter((item) => item.status === 'quoting');
  $('#quote-request-select').innerHTML = quoting.length
    ? quoting.map((request) => `<option value="${request.id}">${escapeHTML(request.itemName)} · ${request.quantity}${escapeHTML(request.unit)}</option>`).join('')
    : '<option value="">暂无可报价询价单</option>';
}

function renderRequests() {
  if (!state.requests.length) {
    $('#request-list').innerHTML = '<div class="empty">暂无询价单。</div>';
    return;
  }
  $('#request-list').innerHTML = state.requests.map(renderRequestCard).join('');
  document.querySelectorAll('[data-order]').forEach((button) => {
    button.addEventListener('click', () => {
      createOrder(button.dataset.requestId, button.dataset.quoteId).catch((error) => toast(error.message));
    });
  });
}

function renderRequestCard(request) {
  const quotes = state.quotes.filter((quote) => quote.requestId === request.id);
  const order = state.orders.find((item) => item.requestId === request.id);
  const statusBadge = order
    ? `<span class="badge done">已下单 ${escapeHTML(order.orderNo)}</span>`
    : '<span class="badge warn">报价中</span>';
  return `
    <article class="request-card">
      <div class="request-head">
        <div>
          <h3>${escapeHTML(request.itemName)}</h3>
          <div class="request-meta">
            <span class="badge">${request.quantity}${escapeHTML(request.unit)}</span>
            <span class="badge">预算 ${formatCents(request.budgetCents)}</span>
            <span class="badge">需求 ${escapeHTML(request.requiredDate)}</span>
            <span class="badge">申请 ${escapeHTML(request.requester)}</span>
            ${statusBadge}
          </div>
        </div>
        <div>${quotes.length} 家报价</div>
      </div>
      ${quotes.length ? renderQuoteTable(request, quotes, order) : '<div class="empty">尚未录入供应商报价。</div>'}
    </article>
  `;
}

function renderQuoteTable(request, quotes, order) {
  return `
    <table class="quote-table">
      <thead>
        <tr>
          <th>供应商</th>
          <th>币种</th>
          <th>单价（原币）</th>
          <th>运费（原币）</th>
          <th>汇率</th>
          <th>单价（人民币）</th>
          <th>总价（人民币）</th>
          <th>交期</th>
          <th>付款</th>
          <th>操作</th>
        </tr>
      </thead>
      <tbody>
        ${quotes.map((quote) => {
          const currency = quote.currency || 'CNY';
          const isForeign = currency !== 'CNY';
          const canCreateOrder = !order && (!isForeign || (quote.exchangeRate && quote.exchangeRate > 0));
          return `
            <tr class="${isForeign ? 'foreign-currency' : ''}">
              <td>
                ${escapeHTML(quote.supplierName)} 
                ${quote.isRecommended ? '<span class="badge done">推荐</span>' : ''}
                ${isForeign ? '<span class="badge">境外</span>' : ''}
              </td>
              <td><strong>${currency}</strong></td>
              <td>${formatCentsWithCurrency(quote.originalUnitPriceCents, currency)}</td>
              <td>${formatCentsWithCurrency(quote.originalFreightCents, currency)}</td>
              <td>
                ${isForeign ? `
                  <div class="rate-detail">
                    <strong>1 ${currency} = ${quote.exchangeRate?.toFixed(4) || 'N/A'} CNY</strong>
                    <small class="muted">${escapeHTML(quote.exchangeRateSource || '')}</small>
                    <small class="muted">${escapeHTML(quote.exchangeRateDate || '')}</small>
                  </div>
                ` : '<span class="muted">本币</span>'}
              </td>
              <td>${formatCents(quote.unitPriceCents)}</td>
              <td><strong>${formatCents(quote.totalCents)}</strong></td>
              <td>${quote.leadDays} 天</td>
              <td>${escapeHTML(quote.paymentTerms)}</td>
              <td>
                <button class="order-button" data-order data-request-id="${request.id}" data-quote-id="${quote.id}" ${canCreateOrder ? '' : 'disabled'} title="${!canCreateOrder && isForeign ? '汇率数据缺失' : ''}">
                  ${order ? '已下单' : (canCreateOrder ? '生成订单' : '汇率缺失')}
                </button>
              </td>
            </tr>
          `;
        }).join('')}
      </tbody>
    </table>
  `;
}

function formatCents(cents) {
  return getMoneyFormatter('CNY').format((Number(cents) || 0) / 100);
}

function formatCentsWithCurrency(cents, currency) {
  return getMoneyFormatter(currency).format((Number(cents) || 0) / 100);
}

function toCents(value) {
  return Math.round(Number(value || 0) * 100);
}

function toast(message) {
  const el = $('#toast');
  el.textContent = message;
  el.classList.add('show');
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.remove('show'), 1800);
}

function escapeHTML(value) {
  return String(value)
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#039;');
}
