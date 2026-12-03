/* CS2 Market Pulse — клиентские графики и интерактивность */
(() => {
  "use strict";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

  const usdFormatter = new Intl.NumberFormat("ru-RU", {
    style: "currency",
    currency: "USD",
    maximumFractionDigits: 2,
  });
  const dayFormatter = new Intl.DateTimeFormat("ru-RU", { day: "2-digit", month: "short" });
  const dayTimeFormatter = new Intl.DateTimeFormat("ru-RU", {
    day: "2-digit",
    month: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
  });
  const timeFormatter = new Intl.DateTimeFormat("ru-RU", { hour: "2-digit", minute: "2-digit" });

  async function getJSON(url) {
    const response = await fetch(url, { headers: { Accept: "application/json" } });
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`);
    }
    return response.json();
  }

  function formatTick(iso, period) {
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return "";
    if (period === "24h") return timeFormatter.format(date);
    if (period === "7d" || period === "7") return dayTimeFormatter.format(date);
    return dayFormatter.format(date);
  }

  function formatMoney(value) {
    if (value === null || value === undefined || value === "") return "—";
    return usdFormatter.format(Number(value) || 0);
  }

  function formatPercent(value) {
    if (value === null || value === undefined || value === "") return "—";
    const number = Number(value) || 0;
    return `${number > 0 ? "+" : ""}${number.toFixed(2)}%`;
  }

  function emptyChartNotice(canvas) {
    const wrapper = canvas.parentElement;
    if (!wrapper) return;
    wrapper.innerHTML =
      '<div class="empty-inline"><strong>Нет данных для графика.</strong><span>Запустите сбор котировок или выберите другой период.</span></div>';
  }

  function setupChartDefaults() {
    if (!window.Chart) return false;
    Chart.defaults.color = "#91a1ba";
    Chart.defaults.font.family =
      'ui-sans-serif, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif';
    Chart.defaults.font.size = 11;
    Chart.defaults.borderColor = "rgba(148, 163, 184, 0.12)";
    return true;
  }

  function tooltipConfig(labelFormatter) {
    return {
      backgroundColor: "#0d1526",
      borderColor: "rgba(148, 163, 184, 0.24)",
      borderWidth: 1,
      titleColor: "#e7eefc",
      bodyColor: "#cbd5e1",
      padding: 10,
      displayColors: false,
      callbacks: {
        label: (context) => labelFormatter(context.parsed.y),
      },
    };
  }

  function baseOptions(period, labelFormatter) {
    return {
      responsive: true,
      maintainAspectRatio: false,
      animation: reducedMotion ? false : { duration: 420 },
      interaction: { mode: "index", intersect: false },
      plugins: {
        legend: { display: false },
        tooltip: tooltipConfig(labelFormatter),
      },
      scales: {
        x: {
          grid: { display: false },
          border: { display: false },
          ticks: {
            maxTicksLimit: 6,
            maxRotation: 0,
            color: "#6f819c",
            callback: function (value) {
              return formatTick(this.getLabelForValue(value), period);
            },
          },
        },
        y: {
          grid: { color: "rgba(148, 163, 184, 0.08)" },
          border: { display: false },
          ticks: { color: "#6f819c", maxTicksLimit: 5 },
        },
      },
    };
  }

  function areaGradient(context, colorTop) {
    const chart = context.chart;
    const { ctx, chartArea } = chart;
    if (!chartArea) {
      return colorTop;
    }
    const gradient = ctx.createLinearGradient(0, chartArea.top, 0, chartArea.bottom);
    gradient.addColorStop(0, colorTop);
    gradient.addColorStop(1, "rgba(109, 141, 255, 0)");
    return gradient;
  }

  /* ------------------------------- Dashboard ------------------------------ */

  const cpiCanvas = document.getElementById("cpiChart");
  if (cpiCanvas) {
    initDashboard();
  }

  async function initDashboard() {
    const rateCanvas = document.getElementById("rateChart");

    const showNoData = () => {
      emptyChartNotice(cpiCanvas);
      if (rateCanvas) {
        emptyChartNotice(rateCanvas);
      }
    };

    if (!setupChartDefaults()) {
      showNoData();
      return;
    }

    let data;
    try {
      data = await getJSON("/api/dashboard");
    } catch (error) {
      console.error("dashboard api", error);
      showNoData();
      return;
    }
    if (!data.hasData) {
      showNoData();
      return;
    }

    const cpiChart = new Chart(cpiCanvas, {
      type: "line",
      data: {
        labels: [],
        datasets: [
          {
            label: "CPI",
            data: [],
            borderColor: "#6d8dff",
            backgroundColor: (context) => areaGradient(context, "rgba(109, 141, 255, 0.28)"),
            borderWidth: 2,
            pointRadius: 0,
            pointHoverRadius: 4,
            pointHoverBackgroundColor: "#6d8dff",
            fill: true,
            tension: 0.35,
          },
        ],
      },
      options: baseOptions("30d", (value) => `CPI: ${Number(value).toFixed(2)}`),
    });

    const rateChart = rateCanvas
      ? new Chart(rateCanvas, {
          type: "line",
          data: {
            labels: [],
            datasets: [
              {
                label: "Курс",
                data: [],
                borderColor: "#22d3ee",
                backgroundColor: "rgba(34, 211, 238, 0.08)",
                borderWidth: 2,
                pointRadius: 0,
                pointHoverRadius: 4,
                pointHoverBackgroundColor: "#22d3ee",
                fill: true,
                tension: 0.35,
              },
            ],
          },
          options: baseOptions("30d", (value) => `K = ${Number(value).toFixed(3)}`),
        })
      : null;

    const applyPeriod = (period) => {
      const points = data.series[period] || [];
      const labels = points.map((point) => point.t);
      const cpiOptions = baseOptions(period, (value) => `CPI: ${Number(value).toFixed(2)}`);
      cpiChart.options = cpiOptions;
      cpiChart.data.labels = labels;
      cpiChart.data.datasets[0].data = points.map((point) => point.cpi);
      cpiChart.update();

      if (rateChart) {
        rateChart.options = baseOptions(period, (value) => `K = ${Number(value).toFixed(3)}`);
        rateChart.data.labels = labels;
        rateChart.data.datasets[0].data = points.map((point) => point.rate);
        rateChart.update();
      }
    };

    applyPeriod("30d");

    $$("[data-period]").forEach((button) => {
      button.addEventListener("click", () => {
        const period = button.dataset.period;
        $$("[data-period]").forEach((item) => item.classList.toggle("is-active", item === button));
        applyPeriod(period);
      });
    });
  }

  /* -------------------------------- Item page ----------------------------- */

  const priceHost = document.getElementById("priceChartHost");
  if (priceHost) {
    initItemPage(priceHost);
  }

  async function initItemPage(host) {
    const priceCanvas = document.getElementById("priceChart");
    const spreadCanvas = document.getElementById("spreadChart");
    if (!priceCanvas || !spreadCanvas) return;
    if (!setupChartDefaults()) {
      emptyChartNotice(priceCanvas);
      emptyChartNotice(spreadCanvas);
      return;
    }

    const itemId = host.dataset.itemId;
    const caption = document.getElementById("priceChartCaption");

    const priceChart = new Chart(priceCanvas, {
      type: "line",
      data: {
        labels: [],
        datasets: [
          {
            label: "Steam",
            data: [],
            borderColor: "#6d8dff",
            backgroundColor: "rgba(109, 141, 255, 0.08)",
            borderWidth: 2,
            pointRadius: 0,
            pointHoverRadius: 4,
            fill: false,
            spanGaps: true,
            tension: 0.3,
          },
          {
            label: "CSFloat",
            data: [],
            borderColor: "#22d3ee",
            backgroundColor: "rgba(34, 211, 238, 0.08)",
            borderWidth: 2,
            pointRadius: 0,
            pointHoverRadius: 4,
            fill: false,
            spanGaps: true,
            tension: 0.3,
          },
        ],
      },
      options: {
        ...baseOptions("30d", (value) => formatMoney(value)),
        plugins: {
          legend: { display: false },
          tooltip: {
            ...tooltipConfig((value) => formatMoney(value)),
            callbacks: {
              label: (context) => `${context.dataset.label}: ${formatMoney(context.parsed.y)}`,
            },
          },
        },
      },
    });

    const spreadChart = new Chart(spreadCanvas, {
      type: "line",
      data: {
        labels: [],
        datasets: [
          {
            label: "Спред",
            data: [],
            borderColor: "#8b5cf6",
            backgroundColor: "rgba(139, 92, 246, 0.1)",
            borderWidth: 2,
            pointRadius: 0,
            pointHoverRadius: 4,
            fill: true,
            tension: 0.3,
          },
        ],
      },
      options: baseOptions("30d", (value) => formatPercent(value)),
    });

    const loadPeriod = async (days) => {
      try {
        const series = await getJSON(`/api/items/${itemId}/history?days=${days}`);
        const timestamps = Array.from(
          new Set([...series.steam, ...series.csfloat].map((point) => point.t))
        ).sort((a, b) => new Date(a) - new Date(b));
        const steamByTime = new Map(series.steam.map((point) => [point.t, point.v]));
        const cashByTime = new Map(series.csfloat.map((point) => [point.t, point.v]));

        priceChart.options = baseOptions(`${days}`, (value) => formatMoney(value));
        priceChart.options.plugins = {
          legend: { display: false },
          tooltip: {
            ...tooltipConfig((value) => formatMoney(value)),
            callbacks: {
              label: (context) => `${context.dataset.label}: ${formatMoney(context.parsed.y)}`,
            },
          },
        };
        priceChart.data.labels = timestamps;
        priceChart.data.datasets[0].data = timestamps.map((t) => steamByTime.get(t) ?? null);
        priceChart.data.datasets[1].data = timestamps.map((t) => cashByTime.get(t) ?? null);
        priceChart.update();

        spreadChart.options = baseOptions(`${days}`, (value) => formatPercent(value));
        spreadChart.data.labels = series.spread.map((point) => point.t);
        spreadChart.data.datasets[0].data = series.spread.map((point) => point.v);
        spreadChart.update();

        if (caption) {
          caption.textContent = `за ${days} ${days === 7 ? "дней" : days === 30 ? "дней" : "дней"}`;
        }
      } catch (error) {
        console.error("item history api", error);
        emptyChartNotice(priceCanvas);
        emptyChartNotice(spreadCanvas);
      }
    };

    loadPeriod(30);

    $$("[data-item-period]").forEach((button) => {
      button.addEventListener("click", () => {
        const days = Number(button.dataset.itemPeriod);
        $$("[data-item-period]").forEach((item) => item.classList.toggle("is-active", item === button));
        loadPeriod(days);
      });
    });
  }

  /* --------------------------------- Catalog ------------------------------ */

  const dialog = document.getElementById("editDialog");
  if (dialog && typeof dialog.showModal === "function") {
    const form = document.getElementById("editForm");
    const deleteButton = document.getElementById("editDelete");
    const nameInput = document.getElementById("editName");
    const hashLabel = document.getElementById("editHash");
    const categorySelect = document.getElementById("editCategory");
    const weightInput = document.getElementById("editWeight");
    const basketInput = document.getElementById("editBasket");

    $$("[data-edit]").forEach((button) => {
      button.addEventListener("click", () => {
        const id = button.dataset.id;
        form.action = `/items/${id}`;
        deleteButton.formAction = `/items/${id}/delete`;
        nameInput.value = button.dataset.name || "";
        hashLabel.textContent = button.dataset.hash || "";
        categorySelect.value = button.dataset.category || "weapon";
        weightInput.value = button.dataset.weight || "0";
        basketInput.checked = button.dataset.basket === "true";
        dialog.showModal();
        nameInput.focus();
      });
    });

    $$("[data-close]", dialog).forEach((button) => {
      button.addEventListener("click", () => dialog.close());
    });

    dialog.addEventListener("click", (event) => {
      if (event.target === dialog) {
        dialog.close();
      }
    });

    deleteButton.addEventListener("click", (event) => {
      if (!window.confirm("Удалить предмет и всю его историю котировок?")) {
        event.preventDefault();
      }
    });
  }

  $$("[data-autosubmit]").forEach((input) => {
    input.addEventListener("change", () => {
      const form = input.form;
      if (form) {
        form.submit();
      }
    });
  });
})();
