package migrate

import (
	"strings"
	"testing"
)

func TestDefaultTasks(t *testing.T) {
	want := []string{"legacy_data_migrate", "baseline_schema", "record_version"}
	m := New()
	tasks := m.tasks
	if len(tasks) != len(want) {
		t.Fatalf("got %d tasks, want %d", len(tasks), len(want))
	}
	seen := map[string]bool{}
	for i, task := range tasks {
		if task.Name != want[i] {
			t.Errorf("task %d = %q, want %q", i, task.Name, want[i])
		}
		if task.Run == nil {
			t.Errorf("task %q has no Run", task.Name)
		}
		if seen[task.Name] {
			t.Errorf("duplicate task name %q", task.Name)
		}
		seen[task.Name] = true
	}

	// record_version must stay last: it stamps a schema only after every other
	// task has succeeded.
	last := tasks[len(tasks)-1]
	if last.Name != "record_version" || last.Once {
		t.Errorf("last task = %q (Once=%v), want record_version with Once=false", last.Name, last.Once)
	}

	for _, file := range []string{"sql/legacy_data_migrate.sql", "sql/baseline_schema.sql"} {
		body, err := sqlFS.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		if strings.TrimSpace(string(body)) == "" {
			t.Errorf("%s is empty", file)
		}
	}
}
