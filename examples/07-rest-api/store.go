package main

import (
	"cmp"
	"slices"
	"sync"
)

type Task struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

// @Provider
type Store struct {
	mu    sync.RWMutex
	next  int
	tasks map[int]Task
}

func (s *Store) Create(title string) Task {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tasks == nil {
		s.tasks = make(map[int]Task)
	}
	s.next++
	task := Task{ID: s.next, Title: title}
	s.tasks[task.ID] = task
	return task
}

func (s *Store) List() []Task {
	s.mu.RLock()
	tasks := make([]Task, 0, len(s.tasks))
	for _, task := range s.tasks {
		tasks = append(tasks, task)
	}
	s.mu.RUnlock()
	slices.SortFunc(tasks, func(a, b Task) int { return cmp.Compare(a.ID, b.ID) })
	return tasks
}

func (s *Store) Get(id int) (Task, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	task, ok := s.tasks[id]
	return task, ok
}

func (s *Store) Update(id int, title string) (Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, ok := s.tasks[id]
	if ok {
		task.Title = title
		s.tasks[id] = task
	}
	return task, ok
}

func (s *Store) Delete(id int) (Task, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	task, ok := s.tasks[id]
	delete(s.tasks, id)
	return task, ok
}
