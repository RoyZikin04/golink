(() => {
  const statusPill = document.getElementById("server-status");
  const statusText = document.getElementById("server-status-text");
  const hostPrefix = document.getElementById("host-prefix");
  const form = document.getElementById("shorten-form");
  const urlInput = document.getElementById("url-input");
  const customCodeInput = document.getElementById("custom-code-input");
  const submitBtn = document.getElementById("submit-btn");
  const formError = document.getElementById("form-error");
  const resultBox = document.getElementById("result-box");
  const resultLink = document.getElementById("result-link");
  const copyResultBtn = document.getElementById("copy-result-btn");
  const totalUrlsEl = document.getElementById("total-urls");
  const totalClicksEl = document.getElementById("total-clicks");
  const refreshBtn = document.getElementById("refresh-btn");
  const searchInput = document.getElementById("search-input");
  const emptyState = document.getElementById("empty-state");
  const tableWrap = document.getElementById("table-wrap");
  const tableBody = document.getElementById("url-table-body");
  const toastContainer = document.getElementById("toast-container");

  let allURLs = [];

  if (window.location.host) {
    hostPrefix.textContent = window.location.host + "/";
  }

  function showToast(message, isError = false) {
    const toast = document.createElement("div");
    toast.className = isError ? "toast is-error" : "toast";
    toast.textContent = message;
    toastContainer.appendChild(toast);
    window.setTimeout(() => {
      toast.remove();
    }, 2600);
  }

  async function copyText(text) {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      try {
        await navigator.clipboard.writeText(text);
        showToast("Short URL disalin ke clipboard");
        return;
      } catch (_) {
        // Fallback below if clipboard permission is unavailable.
      }
    }

    const temp = document.createElement("textarea");
    temp.value = text;
    temp.setAttribute("readonly", "");
    temp.style.position = "absolute";
    temp.style.left = "-9999px";
    document.body.appendChild(temp);
    temp.select();
    const ok = document.execCommand("copy");
    temp.remove();
    if (ok) {
      showToast("Short URL disalin ke clipboard");
    } else {
      showToast("Gagal menyalin otomatis", true);
    }
  }

  function setFormError(message) {
    if (!message) {
      formError.textContent = "";
      formError.classList.add("hidden");
      return;
    }
    formError.textContent = message;
    formError.classList.remove("hidden");
  }

  function formatDate(isoString) {
    const dt = new Date(isoString);
    if (Number.isNaN(dt.getTime())) {
      return isoString || "-";
    }
    return dt.toLocaleString("id-ID", {
      dateStyle: "medium",
      timeStyle: "short",
    });
  }

  async function checkHealth() {
    try {
      const res = await fetch("/health");
      if (!res.ok) {
        throw new Error("status " + res.status);
      }
      const data = await res.json();
      if (data.status === "ok") {
        statusPill.classList.remove("is-offline");
        statusPill.classList.add("is-online");
        statusText.textContent = "Server Online";
        return;
      }
      throw new Error("unexpected health status");
    } catch (_) {
      statusPill.classList.remove("is-online");
      statusPill.classList.add("is-offline");
      statusText.textContent = "Server Offline";
    }
  }

  function updateSummary(urls) {
    totalUrlsEl.textContent = String(urls.length);
    const totalClicks = urls.reduce((sum, item) => sum + (Number(item.clicks) || 0), 0);
    totalClicksEl.textContent = String(totalClicks);
  }

  function renderTable() {
    const query = searchInput.value.trim().toLowerCase();
    const filtered = query
      ? allURLs.filter((item) => {
          return (
            item.code.toLowerCase().includes(query) ||
            item.original_url.toLowerCase().includes(query) ||
            item.short_url.toLowerCase().includes(query)
          );
        })
      : allURLs;

    tableBody.replaceChildren();

    if (filtered.length === 0) {
      tableWrap.classList.add("hidden");
      emptyState.textContent =
        allURLs.length === 0
          ? "Belum ada short URL tersimpan. Masukkan URL di atas untuk membuat yang pertama."
          : "Tidak ada short URL yang cocok dengan pencarian.";
      emptyState.classList.remove("hidden");
      return;
    }

    emptyState.classList.add("hidden");
    tableWrap.classList.remove("hidden");

    for (const item of filtered) {
      const tr = document.createElement("tr");

      // Short URL column
      const tdShort = document.createElement("td");
      const shortA = document.createElement("a");
      shortA.className = "short-link";
      shortA.href = item.short_url;
      shortA.target = "_blank";
      shortA.rel = "noopener noreferrer";
      shortA.textContent = "/" + item.code;
      shortA.title = item.short_url;
      tdShort.appendChild(shortA);

      // Original URL column
      const tdOrig = document.createElement("td");
      const origSpan = document.createElement("span");
      origSpan.className = "orig-url";
      origSpan.textContent = item.original_url;
      origSpan.title = item.original_url;
      tdOrig.appendChild(origSpan);

      // Clicks column
      const tdClicks = document.createElement("td");
      const badge = document.createElement("span");
      badge.className = "click-badge";
      badge.textContent = String(item.clicks);
      tdClicks.appendChild(badge);

      // Created timestamp column
      const tdCreated = document.createElement("td");
      tdCreated.className = "created-at";
      tdCreated.textContent = formatDate(item.created_at);

      // Actions column
      const tdActions = document.createElement("td");
      tdActions.className = "col-actions";
      const actionsWrap = document.createElement("div");
      actionsWrap.className = "row-actions";

      const copyBtn = document.createElement("button");
      copyBtn.type = "button";
      copyBtn.className = "btn btn-ghost btn-sm";
      copyBtn.textContent = "Salin";
      copyBtn.addEventListener("click", () => copyText(item.short_url));

      const deleteBtn = document.createElement("button");
      deleteBtn.type = "button";
      deleteBtn.className = "btn btn-danger btn-sm";
      deleteBtn.textContent = "Hapus";
      deleteBtn.addEventListener("click", () => handleDelete(item.code, deleteBtn));

      actionsWrap.appendChild(copyBtn);
      actionsWrap.appendChild(deleteBtn);
      tdActions.appendChild(actionsWrap);

      tr.appendChild(tdShort);
      tr.appendChild(tdOrig);
      tr.appendChild(tdClicks);
      tr.appendChild(tdCreated);
      tr.appendChild(tdActions);
      tableBody.appendChild(tr);
    }
  }

  async function fetchURLs() {
    try {
      const res = await fetch("/api/urls");
      if (!res.ok) {
        throw new Error("Gagal mengambil daftar URL");
      }
      const data = await res.json();
      allURLs = Array.isArray(data.urls) ? data.urls : [];
      updateSummary(allURLs);
      renderTable();
    } catch (err) {
      showToast(err.message || "Gagal memuat data", true);
    }
  }

  async function handleDelete(code, buttonEl) {
    buttonEl.disabled = true;
    try {
      const res = await fetch("/api/urls/" + encodeURIComponent(code), {
        method: "DELETE",
      });
      if (!res.ok && res.status !== 204) {
        const errData = await res.json().catch(() => ({}));
        throw new Error(errData.error || "Gagal menghapus short URL");
      }
      showToast("Short URL /" + code + " dihapus");
      await fetchURLs();
    } catch (err) {
      showToast(err.message || "Gagal menghapus", true);
      buttonEl.disabled = false;
    }
  }

  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    setFormError("");
    resultBox.classList.add("hidden");

    const urlValue = urlInput.value.trim();
    const customCodeValue = customCodeInput.value.trim();
    if (!urlValue) {
      setFormError("Masukkan URL yang ingin dipendekkan.");
      urlInput.focus();
      return;
    }

    submitBtn.disabled = true;
    submitBtn.textContent = "Menyimpan...";

    try {
      const payload = { url: urlValue };
      if (customCodeValue !== "") {
        payload.custom_code = customCodeValue;
      }

      const res = await fetch("/api/shorten", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });

      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        throw new Error(data.error || "Gagal memendekkan URL");
      }

      resultLink.href = data.short_url;
      resultLink.textContent = data.short_url;
      resultBox.classList.remove("hidden");
      form.reset();
      showToast("Short URL berhasil dibuat");
      await fetchURLs();
    } catch (err) {
      setFormError(err.message || "Terjadi kesalahan saat menyimpan URL");
    } finally {
      submitBtn.disabled = false;
      submitBtn.textContent = "Pendekkan URL";
    }
  });

  copyResultBtn.addEventListener("click", () => {
    if (resultLink.textContent) {
      copyText(resultLink.textContent);
    }
  });

  refreshBtn.addEventListener("click", async () => {
    refreshBtn.disabled = true;
    await Promise.all([checkHealth(), fetchURLs()]);
    refreshBtn.disabled = false;
  });

  searchInput.addEventListener("input", renderTable);

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      fetchURLs();
    }
  });

  checkHealth();
  fetchURLs();
})();
