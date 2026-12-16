package migrate

import (
	"strings"
	"testing"
)

func TestMigrationTasks(t *testing.T) {
	m := New()
	tasks := m.tasks
	seen := map[string]bool{}

	for _, task := range tasks {
		if task.Run == nil {
			t.Errorf("task %q has no Run", task.Name)
		}
		if seen[task.Name] {
			t.Errorf("duplicate task name %q", task.Name)
		}
		seen[task.Name] = true

		if task.Name == "record_version" {
			// record_version lives in version.go (same as the initializer
			// framework it is copied from) and rewrites the schema version on
			// every start.
			if task.Once {
				t.Error("record_version must not be Once")
			}
			continue
		}

		// Every migration task is named migrate_<thing> and backed by
		// sql/<task name>.sql.
		if !strings.HasPrefix(task.Name, "migrate_") {
			t.Errorf("task %q: migration task names must start with migrate_", task.Name)
		}
		if !task.Once {
			t.Errorf("task %q must be Once", task.Name)
		}
		body, err := sqlFS.ReadFile("sql/" + task.Name + ".sql")
		if err != nil {
			t.Errorf("task %q: read sql file: %v", task.Name, err)
			continue
		}
		if strings.TrimSpace(string(body)) == "" {
			t.Errorf("task %q: sql file is empty", task.Name)
		}
	}

	last := tasks[len(tasks)-1]
	if last.Name != "record_version" {
		t.Errorf("last task = %q, want record_version", last.Name)
	}
}
