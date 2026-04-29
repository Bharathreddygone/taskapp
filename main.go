package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const dataFile = "tasks.json"

type Task struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Notes     string `json:"notes"`
	Due       string `json:"due"`
	Priority  string `json:"priority"`
	Done      bool   `json:"done"`
	CreatedAt string `json:"createdAt"`
}

type TaskStore struct {
	mu    sync.Mutex
	path  string
	tasks []Task
}

func main() {
	store, err := NewTaskStore(dataFile)
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/tasks", store.handleTasks)
	mux.HandleFunc("/api/tasks/", store.handleTask)
	mux.Handle("/", http.FileServer(http.Dir(".")))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Task manager running at http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func NewTaskStore(path string) (*TaskStore, error) {
	store := &TaskStore{path: path}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *TaskStore) handleTasks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.writeTasks(w)
	case http.MethodPost:
		s.createTask(w, r)
	case http.MethodDelete:
		s.clearDone(w)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *TaskStore) handleTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/tasks/")
	if id == "" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodPatch:
		s.updateTask(w, r, id)
	case http.MethodDelete:
		s.deleteTask(w, id)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *TaskStore) writeTasks(w http.ResponseWriter) {
	s.mu.Lock()
	defer s.mu.Unlock()

	writeJSON(w, s.tasks)
}

func (s *TaskStore) createTask(w http.ResponseWriter, r *http.Request) {
	var input Task
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	input.Title = strings.TrimSpace(input.Title)
	input.Notes = strings.TrimSpace(input.Notes)
	input.Priority = normalizePriority(input.Priority)

	if input.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}

	task := Task{
		ID:        newID(),
		Title:     input.Title,
		Notes:     input.Notes,
		Due:       input.Due,
		Priority:  input.Priority,
		Done:      false,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	s.mu.Lock()
	s.tasks = append([]Task{task}, s.tasks...)
	err := s.saveLocked()
	s.mu.Unlock()

	if err != nil {
		http.Error(w, "could not save task", http.StatusInternalServerError)
		return
	}

	writeJSONStatus(w, http.StatusCreated, task)
}

func (s *TaskStore) updateTask(w http.ResponseWriter, r *http.Request, id string) {
	var input struct {
		Done *bool `json:"done"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for index := range s.tasks {
		if s.tasks[index].ID == id {
			if input.Done != nil {
				s.tasks[index].Done = *input.Done
			}
			if err := s.saveLocked(); err != nil {
				http.Error(w, "could not save task", http.StatusInternalServerError)
				return
			}
			writeJSON(w, s.tasks[index])
			return
		}
	}

	http.NotFound(w, r)
}

func (s *TaskStore) deleteTask(w http.ResponseWriter, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for index := range s.tasks {
		if s.tasks[index].ID == id {
			s.tasks = append(s.tasks[:index], s.tasks[index+1:]...)
			if err := s.saveLocked(); err != nil {
				http.Error(w, "could not save task", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}

	http.NotFound(w, nil)
}

func (s *TaskStore) clearDone(w http.ResponseWriter) {
	s.mu.Lock()
	defer s.mu.Unlock()

	openTasks := make([]Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		if !task.Done {
			openTasks = append(openTasks, task)
		}
	}
	s.tasks = openTasks

	if err := s.saveLocked(); err != nil {
		http.Error(w, "could not save tasks", http.StatusInternalServerError)
		return
	}

	writeJSON(w, s.tasks)
}

func (s *TaskStore) load() error {
	content, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.tasks = starterTasks()
		return s.saveLocked()
	}
	if err != nil {
		return err
	}
	if len(content) == 0 {
		s.tasks = []Task{}
		return nil
	}
	return json.Unmarshal(content, &s.tasks)
}

func (s *TaskStore) saveLocked() error {
	content, err := json.MarshalIndent(s.tasks, "", "  ")
	if err != nil {
		return err
	}

	tempPath := s.path + ".tmp"
	if err := os.WriteFile(tempPath, content, 0o644); err != nil {
		return err
	}
	return os.Rename(tempPath, s.path)
}

func starterTasks() []Task {
	now := time.Now().UTC()
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")

	return []Task{
		{
			ID:        newID(),
			Title:     "Plan the first sprint",
			Notes:     "Pick the first three things that would make this app useful every day.",
			Due:       tomorrow,
			Priority:  "high",
			Done:      false,
			CreatedAt: now.Format(time.RFC3339),
		},
		{
			ID:        newID(),
			Title:     "Try the filters and search",
			Notes:     "",
			Due:       "",
			Priority:  "normal",
			Done:      false,
			CreatedAt: now.Format(time.RFC3339),
		},
	}
}

func normalizePriority(priority string) string {
	switch priority {
	case "high", "low", "normal":
		return priority
	default:
		return "normal"
	}
}

func writeJSON(w http.ResponseWriter, value any) {
	writeJSONStatus(w, http.StatusOK, value)
}

func writeJSONStatus(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func newID() string {
	bytes := make([]byte, 12)
	if _, err := rand.Read(bytes); err != nil {
		return strings.ReplaceAll(time.Now().UTC().Format("20060102150405.000000000"), ".", "")
	}
	return hex.EncodeToString(bytes)
}
