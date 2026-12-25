package main

import (
	"sync"
	"testing"
)

func TestStore(t *testing.T) {
	var s Store
	if _, ok := s.Update(1, "missing"); ok {
		t.Fatal("update created a task")
	}
	first := s.Create("one")
	if first.ID != 1 {
		t.Fatal(first)
	}
	updated, ok := s.Update(first.ID, "two")
	if !ok || updated.Title != "two" {
		t.Fatal(updated)
	}
	if got, ok := s.Get(first.ID); !ok || got != updated {
		t.Fatal(got)
	}
	if got, ok := s.Delete(first.ID); !ok || got != updated {
		t.Fatal(got)
	}
	if _, ok := s.Get(first.ID); ok {
		t.Fatal("deleted task remains")
	}
	if _, ok := s.Delete(first.ID); ok {
		t.Fatal("deleted twice")
	}
	if list := s.List(); list == nil || len(list) != 0 {
		t.Fatal(list)
	}
}

func TestConcurrentCreates(t *testing.T) {
	var s Store
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() { s.Create("task"); s.List() })
	}
	wg.Wait()
	tasks := s.List()
	if len(tasks) != 32 {
		t.Fatal(len(tasks))
	}
	for i, task := range tasks {
		if task.ID != i+1 {
			t.Fatal(tasks)
		}
	}
}
