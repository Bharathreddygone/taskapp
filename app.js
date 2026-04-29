const API_URL = "/api/tasks";

const taskForm = document.querySelector("#taskForm");
const taskList = document.querySelector("#taskList");
const taskTemplate = document.querySelector("#taskTemplate");
const emptyState = document.querySelector("#emptyState");
const searchInput = document.querySelector("#searchInput");
const clearDoneButton = document.querySelector("#clearDone");
const filterButtons = [...document.querySelectorAll(".filter")];

const totalCount = document.querySelector("#totalCount");
const openCount = document.querySelector("#openCount");
const doneCount = document.querySelector("#doneCount");
const dueSoonCount = document.querySelector("#dueSoonCount");
const listHeading = document.querySelector("#listHeading");

let tasks = [];
let activeFilter = "all";
let searchTerm = "";

loadTasks();

taskForm.addEventListener("submit", async (event) => {
  event.preventDefault();

  const formData = new FormData(taskForm);
  const title = formData.get("title").trim();

  if (!title) {
    return;
  }

  await request(API_URL, {
    method: "POST",
    body: JSON.stringify({
      title,
      notes: formData.get("notes").trim(),
      due: formData.get("due"),
      priority: formData.get("priority"),
    }),
  });

  taskForm.reset();
  await loadTasks();
});

searchInput.addEventListener("input", (event) => {
  searchTerm = event.target.value.trim().toLowerCase();
  render();
});

filterButtons.forEach((button) => {
  button.addEventListener("click", () => {
    activeFilter = button.dataset.filter;
    filterButtons.forEach((item) => item.classList.toggle("is-active", item === button));
    render();
  });
});

clearDoneButton.addEventListener("click", async () => {
  tasks = await request(API_URL, { method: "DELETE" });
  render();
});

taskList.addEventListener("change", async (event) => {
  if (!event.target.matches('input[type="checkbox"]')) {
    return;
  }

  const taskItem = event.target.closest(".task-item");
  const task = tasks.find((item) => item.id === taskItem.dataset.id);

  if (task) {
    await request(`${API_URL}/${task.id}`, {
      method: "PATCH",
      body: JSON.stringify({ done: event.target.checked }),
    });
    await loadTasks();
  }
});

taskList.addEventListener("click", async (event) => {
  if (!event.target.matches(".delete-task")) {
    return;
  }

  const taskItem = event.target.closest(".task-item");
  await request(`${API_URL}/${taskItem.dataset.id}`, { method: "DELETE" });
  await loadTasks();
});

async function loadTasks() {
  tasks = await request(API_URL);
  render();
}

async function request(url, options = {}) {
  const response = await fetch(url, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });

  if (!response.ok) {
    throw new Error(`Request failed: ${response.status}`);
  }

  if (response.status === 204) {
    return null;
  }

  return response.json();
}

function render() {
  const visibleTasks = getVisibleTasks();
  const today = startOfDay(new Date());
  const soon = new Date(today);
  soon.setDate(today.getDate() + 3);

  totalCount.textContent = tasks.length;
  openCount.textContent = tasks.filter((task) => !task.done).length;
  doneCount.textContent = tasks.filter((task) => task.done).length;
  dueSoonCount.textContent = tasks.filter((task) => {
    if (task.done || !task.due) return false;
    const dueDate = parseDate(task.due);
    return dueDate >= today && dueDate <= soon;
  }).length;

  listHeading.textContent = `${capitalize(activeFilter)} tasks`;
  clearDoneButton.disabled = tasks.every((task) => !task.done);
  taskList.innerHTML = "";

  visibleTasks.forEach((task) => {
    taskList.appendChild(createTaskElement(task));
  });

  emptyState.hidden = visibleTasks.length > 0;
}

function createTaskElement(task) {
  const fragment = taskTemplate.content.cloneNode(true);
  const item = fragment.querySelector(".task-item");
  const checkbox = fragment.querySelector('input[type="checkbox"]');
  const title = fragment.querySelector("h3");
  const notes = fragment.querySelector(".task-notes");
  const priority = fragment.querySelector(".priority-pill");
  const due = fragment.querySelector(".due-label");
  const created = fragment.querySelector(".created-label");

  item.dataset.id = task.id;
  item.classList.toggle("is-done", task.done);
  checkbox.checked = task.done;
  title.textContent = task.title;
  notes.textContent = task.notes;
  priority.textContent = task.priority;
  priority.className = `priority-pill priority-${task.priority}`;
  due.textContent = task.due ? formatDueDate(task.due) : "No due date";
  due.classList.toggle("is-overdue", isOverdue(task));
  due.classList.toggle("is-today", isToday(task.due));
  created.textContent = `Created ${formatDate(new Date(task.createdAt))}`;

  return fragment;
}

function getVisibleTasks() {
  return tasks
    .filter((task) => {
      if (activeFilter === "open") return !task.done;
      if (activeFilter === "done") return task.done;
      return true;
    })
    .filter((task) => {
      if (!searchTerm) return true;
      return `${task.title} ${task.notes} ${task.priority}`.toLowerCase().includes(searchTerm);
    })
    .sort((a, b) => Number(a.done) - Number(b.done) || compareDueDates(a, b));
}

function compareDueDates(a, b) {
  if (!a.due && !b.due) return 0;
  if (!a.due) return 1;
  if (!b.due) return -1;
  return parseDate(a.due) - parseDate(b.due);
}

function parseDate(value) {
  const [year, month, day] = value.split("-").map(Number);
  return new Date(year, month - 1, day);
}

function startOfDay(date) {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate());
}

function isOverdue(task) {
  return task.due && !task.done && parseDate(task.due) < startOfDay(new Date());
}

function isToday(value) {
  if (!value) return false;
  return parseDate(value).getTime() === startOfDay(new Date()).getTime();
}

function formatDueDate(value) {
  if (isToday(value)) return "Due today";
  return `Due ${formatDate(parseDate(value))}`;
}

function formatDate(value) {
  return new Intl.DateTimeFormat(undefined, {
    month: "short",
    day: "numeric",
  }).format(value);
}

function capitalize(value) {
  return value.charAt(0).toUpperCase() + value.slice(1);
}
