// Panel glue: toasts, drag and drop on the board, live updates.
(function () {
  "use strict";
  let dragging = false;

  function toastMsg(msg, kind) {
    const box = document.getElementById("toasts");
    if (!box) return;
    const el = document.createElement("div");
    el.className = "toast " + (kind || "ok");
    el.textContent = msg;
    box.appendChild(el);
    setTimeout(() => el.remove(), kind === "err" ? 6000 : 3000);
  }
  document.addEventListener("toast", (e) => toastMsg(e.detail.msg, e.detail.kind));

  function allowed(card, status) {
    try { return JSON.parse(card.dataset.allowed || "[]").includes(status); } catch (_) { return false; }
  }

  function refreshBoard() {
    const board = document.getElementById("board");
    if (board && !dragging) htmx.trigger(board, "refresh");
  }

  function initBoard(root) {
    root.querySelectorAll(".col-cards").forEach((col) => {
      if (col.dataset.sortable) return;
      col.dataset.sortable = "1";
      Sortable.create(col, {
        group: { name: "board", pull: true, put: (to, _from, item) => allowed(item, to.el.dataset.status) },
        sort: false,
        animation: 150,
        delay: 150, delayOnTouchOnly: true, // let people scroll on phones
        onStart: () => { dragging = true; },
        onEnd: (evt) => {
          dragging = false;
          if (evt.from === evt.to) return;
          const card = evt.item, to = evt.to.dataset.status;
          const board = document.getElementById("board");
          const values = Object.fromEntries(new URLSearchParams(board.dataset.filter));
          Object.assign(values, { to: to, seen: card.dataset.status, view: "board" });
          if (evt.to.dataset.score === "1") {
            const pts = window.prompt("Pontuação obtida?");
            if (pts === null) { refreshBoard(); return; }
            values.points = pts;
          }
          htmx.ajax("POST", "/tarefas/" + card.dataset.id + "/status", { target: "#board", swap: "outerHTML", values: values });
        },
      });
    });
  }

  document.addEventListener("DOMContentLoaded", () => {
    htmx.onLoad((el) => initBoard(el));
    if (!document.querySelector(".top")) return; // logged out
    const es = new EventSource("/eventos");
    let timer = null;
    const changed = new Set();
    es.addEventListener("task", (e) => {
      changed.add(e.data);
      clearTimeout(timer);
      timer = setTimeout(() => {
        refreshBoard();
        document.querySelectorAll("[data-live-task]").forEach((el) => {
          if (changed.has(el.dataset.liveTask)) htmx.trigger(el, "refresh");
        });
        document.querySelectorAll("[data-live-all]").forEach((el) => htmx.trigger(el, "refresh"));
        changed.clear();
      }, 300);
    });
  });
})();
