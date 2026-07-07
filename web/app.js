import htmx from "htmx.org";
import "./style.css";

window.htmx = htmx;
htmx.process(document.body);

const statusByReadyState = {
  0: "connecting",
  1: "live",
  2: "reconnecting",
};

let source;
let originalTitle = document.title;

function replaceElement(id, nextRoot) {
  const current = document.getElementById(id);
  const next = nextRoot.querySelector(`#${id}`);
  if (!current || !next) return;
  current.replaceWith(next);
  htmx.process(next);
}

function replaceInner(id, html) {
  const current = document.getElementById(id);
  if (!current) return;
  current.innerHTML = html;
  htmx.process(current);
}

function chatInputIsFocused() {
  return document.activeElement?.matches?.('#chat-form input[name="message"]');
}

function notificationsSupported() {
  return "Notification" in window;
}

function updateNotificationButton() {
  const button = document.querySelector("[data-enable-notifications]");
  if (!button) return;
  if (!notificationsSupported()) {
    button.hidden = true;
    return;
  }
  button.textContent = Notification.permission === "granted" ? "Notifications on" : "Enable notifications";
  button.disabled = Notification.permission === "granted";
}

async function enableNotifications() {
  if (!notificationsSupported()) return;
  if (Notification.permission === "default") {
    await Notification.requestPermission();
  }
  updateNotificationButton();
}

function showNotice(message) {
  const notice = document.getElementById("session-notice");
  if (!notice) return;
  notice.textContent = message;
  notice.classList.remove("hidden");
}

function handleCompletion(payload) {
  const message = payload.message || `${payload.name || "Session"} is complete.`;
  document.title = `Done - ${originalTitle}`;
  showNotice(message);
  if (notificationsSupported() && Notification.permission === "granted") {
    new Notification("Lanpomo", { body: message });
  }
}

function mergeSessionState(html) {
  const template = document.createElement("template");
  template.innerHTML = html;
  replaceElement("timer-panel", template.content);
  replaceElement("participants-panel", template.content);

  if (chatInputIsFocused()) {
    replaceElement("chat-messages", template.content);
  } else {
    replaceElement("chat-panel", template.content);
  }
}

function connectEvents() {
  const session = document.querySelector("[data-session-id]");
  const status = document.querySelector("[data-event-status]");
  if (!session || source) return;

  source = new EventSource(`/sessions/${session.dataset.sessionId}/events`);
  const setStatus = () => {
    if (status) status.textContent = statusByReadyState[source.readyState] || "offline";
  };

  source.addEventListener("open", setStatus);
  source.addEventListener("error", setStatus);
  source.addEventListener("state", (event) => {
    mergeSessionState(event.data);
  });
  source.addEventListener("tick", (event) => {
    replaceInner("timer-panel", event.data);
  });
  source.addEventListener("complete", (event) => {
    handleCompletion(JSON.parse(event.data));
  });
}

document.addEventListener("DOMContentLoaded", () => {
  connectEvents();
  updateNotificationButton();
});
document.body.addEventListener("htmx:afterSwap", connectEvents);
document.body.addEventListener("click", (event) => {
  if (event.target.closest("[data-enable-notifications]")) {
    enableNotifications();
  }
});
