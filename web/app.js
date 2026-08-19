const state = {
  dashboard: null,
  loading: false,
};

const elements = {
  form: document.querySelector("#goal-form"),
  formTitle: document.querySelector("#form-title"),
  goalId: document.querySelector("#goal-id"),
  ticker: document.querySelector("#ticker"),
  name: document.querySelector("#name"),
  coinGeckoId: document.querySelector("#coin-gecko-id"),
  targetType: document.querySelector("#target-type"),
  targetAmount: document.querySelector("#target-amount"),
  currentAmount: document.querySelector("#current-amount"),
  note: document.querySelector("#note"),
  cancelEdit: document.querySelector("#cancel-edit-button"),
  refresh: document.querySelector("#refresh-button"),
  list: document.querySelector("#goals-list"),
  status: document.querySelector("#status-line"),
  summaryCurrent: document.querySelector("#summary-current"),
  summaryCurrentRub: document.querySelector("#summary-current-rub"),
  summaryRemaining: document.querySelector("#summary-remaining"),
  summaryRemainingRub: document.querySelector("#summary-remaining-rub"),
  summaryProgress: document.querySelector("#summary-progress"),
  summaryCount: document.querySelector("#summary-count"),
  summaryRate: document.querySelector("#summary-rate"),
  summaryUpdated: document.querySelector("#summary-updated"),
};

elements.form.addEventListener("submit", async (event) => {
  event.preventDefault();
  await saveGoal();
});

elements.cancelEdit.addEventListener("click", resetForm);
elements.refresh.addEventListener("click", () => loadDashboard());

loadDashboard();

async function loadDashboard() {
  state.loading = true;
  renderStatus("Обновляю данные...");

  try {
    const response = await fetch("/api/dashboard");
    if (!response.ok) {
      throw new Error(await readAPIError(response));
    }
    state.dashboard = await response.json();
    renderDashboard();
  } catch (error) {
    renderStatus(`Ошибка: ${error.message}`);
  } finally {
    state.loading = false;
  }
}

async function saveGoal() {
  const payload = {
    ticker: elements.ticker.value,
    name: elements.name.value,
    coinGeckoId: elements.coinGeckoId.value,
    targetType: elements.targetType.value,
    targetAmount: Number(elements.targetAmount.value),
    currentAmount: Number(elements.currentAmount.value),
    note: elements.note.value,
  };

  const id = elements.goalId.value;
  const url = id ? `/api/goals/${encodeURIComponent(id)}` : "/api/goals";
  const method = id ? "PUT" : "POST";

  try {
    const response = await fetch(url, {
      method,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (!response.ok) {
      throw new Error(await readAPIError(response));
    }
    resetForm();
    await loadDashboard();
  } catch (error) {
    renderStatus(`Не удалось сохранить: ${error.message}`);
  }
}

async function deleteGoal(id) {
  const goal = state.dashboard?.goals.find((item) => item.goal.id === id)?.goal;
  const label = goal ? `${goal.ticker}` : "цель";
  if (!confirm(`Удалить ${label}?`)) {
    return;
  }

  try {
    const response = await fetch(`/api/goals/${encodeURIComponent(id)}`, { method: "DELETE" });
    if (!response.ok) {
      throw new Error(await readAPIError(response));
    }
    await loadDashboard();
  } catch (error) {
    renderStatus(`Не удалось удалить: ${error.message}`);
  }
}

function editGoal(id) {
  const item = state.dashboard?.goals.find((goal) => goal.goal.id === id);
  if (!item) {
    return;
  }

  const goal = item.goal;
  elements.goalId.value = goal.id;
  elements.ticker.value = goal.ticker;
  elements.name.value = goal.name;
  elements.coinGeckoId.value = goal.coinGeckoId;
  elements.targetType.value = goal.targetType;
  elements.targetAmount.value = goal.targetAmount;
  elements.currentAmount.value = goal.currentAmount;
  elements.note.value = goal.note;
  elements.formTitle.textContent = "Редактировать цель";
  elements.cancelEdit.classList.remove("hidden");
  elements.ticker.focus();
}

function resetForm() {
  elements.form.reset();
  elements.goalId.value = "";
  elements.formTitle.textContent = "Новая цель";
  elements.cancelEdit.classList.add("hidden");
}

function renderDashboard() {
  const dashboard = state.dashboard;
  if (!dashboard) {
    return;
  }

  elements.summaryCurrent.textContent = formatUSD(dashboard.summary.totalCurrentUsd);
  elements.summaryCurrentRub.textContent = formatRUB(dashboard.summary.totalCurrentRub);
  elements.summaryRemaining.textContent = formatUSD(dashboard.summary.totalRemainingUsd);
  elements.summaryRemainingRub.textContent = formatRUB(dashboard.summary.totalRemainingRub);
  elements.summaryProgress.textContent = formatPercent(dashboard.summary.averageProgress);
  elements.summaryCount.textContent = `${dashboard.summary.trackedGoalsCount} целей`;
  elements.summaryRate.textContent = formatRUB(dashboard.usdToRub.value);
  elements.summaryUpdated.textContent = dashboard.usdToRub.updatedAt
    ? `ЦБ РФ: ${formatDate(dashboard.usdToRub.updatedAt)}`
    : "курс не загружен";

  if (dashboard.warnings?.length > 0) {
    renderStatus(dashboard.warnings.join("; "));
  } else if (dashboard.summary.unavailableGoalCount > 0) {
    renderStatus(`Есть цели без цены: ${dashboard.summary.unavailableGoalCount}`);
  } else {
    renderStatus(`Обновлено: ${formatDateTime(dashboard.updatedAt)}`);
  }

  if (dashboard.goals.length === 0) {
    elements.list.innerHTML = `<div class="empty-state">Добавь первую цель слева, например MNT на 10 000 монет.</div>`;
    return;
  }

  elements.list.innerHTML = dashboard.goals.map(renderGoal).join("");
  elements.list.querySelectorAll("[data-edit]").forEach((button) => {
    button.addEventListener("click", () => editGoal(button.dataset.edit));
  });
  elements.list.querySelectorAll("[data-delete]").forEach((button) => {
    button.addEventListener("click", () => deleteGoal(button.dataset.delete));
  });
}

function renderGoal(item) {
  const goal = item.goal;
  const targetLabel = goal.targetType === "money_amount"
    ? `${formatUSD(item.targetUsd)} в ${goal.ticker}`
    : `${formatCoin(item.targetCoins)} ${goal.ticker}`;
  const title = escapeHTML(goal.name || goal.ticker);
  const warning = item.calculationWarning || item.price.unavailableReason;

  return `
    <article class="goal-item">
      <div class="goal-main">
        <div>
          <div class="goal-title">
            <span class="ticker">${escapeHTML(goal.ticker)}</span>
            <div>
              <h3>${title}</h3>
              <p>Цель: ${targetLabel}</p>
            </div>
          </div>
          ${goal.note ? `<p class="note">${escapeHTML(goal.note)}</p>` : ""}
          ${warning ? `<p class="warning">${escapeHTML(warning)}</p>` : ""}
        </div>
        <div class="goal-actions">
          <button class="icon-button" data-edit="${goal.id}" title="Редактировать" type="button">✎</button>
          <button class="icon-button danger" data-delete="${goal.id}" title="Удалить" type="button">×</button>
        </div>
      </div>

      <div>
        <div class="progress-track" aria-label="Прогресс ${formatPercent(item.progressPercent)}">
          <div class="progress-fill" style="width: ${Math.min(item.progressPercent, 100)}%"></div>
        </div>
      </div>

      <div class="goal-stats">
        <div class="stat">
          <span>Прогресс</span>
          <strong>${formatPercent(item.progressPercent)}</strong>
        </div>
        <div class="stat">
          <span>Есть</span>
          <strong>${formatCoin(item.currentCoins)} ${escapeHTML(goal.ticker)}</strong>
        </div>
        <div class="stat">
          <span>Осталось монет</span>
          <strong>${formatCoin(item.remainingCoins)} ${escapeHTML(goal.ticker)}</strong>
        </div>
        <div class="stat">
          <span>Осталось денег</span>
          <strong>${formatUSD(item.remainingUsd)} / ${formatRUB(item.remainingRub)}</strong>
        </div>
      </div>
    </article>
  `;
}

function renderStatus(message) {
  elements.status.textContent = message;
}

async function readAPIError(response) {
  try {
    const body = await response.json();
    return body.error || response.statusText;
  } catch {
    return response.statusText;
  }
}

function formatUSD(value) {
  return new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
    maximumFractionDigits: value >= 1000 ? 0 : 2,
  }).format(value || 0);
}

function formatRUB(value) {
  return new Intl.NumberFormat("ru-RU", {
    style: "currency",
    currency: "RUB",
    maximumFractionDigits: value >= 1000 ? 0 : 2,
  }).format(value || 0);
}

function formatCoin(value) {
  return new Intl.NumberFormat("ru-RU", {
    maximumFractionDigits: value >= 1 ? 4 : 8,
  }).format(value || 0);
}

function formatPercent(value) {
  return `${new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 1 }).format(value || 0)}%`;
}

function formatDate(value) {
  return new Intl.DateTimeFormat("ru-RU", { day: "2-digit", month: "2-digit", year: "numeric" })
    .format(new Date(value));
}

function formatDateTime(value) {
  return new Intl.DateTimeFormat("ru-RU", {
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(new Date(value));
}

function escapeHTML(value) {
  return String(value || "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}
