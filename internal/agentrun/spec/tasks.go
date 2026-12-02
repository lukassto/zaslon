package spec

import (
	"errors"
	"fmt"

	"github.com/lukassto/zaslon/internal/agentrun/model"
)

// Check is one success condition of a task. Exactly one field is set.
type Check struct {
	// Command runs in the project directory and must exit 0. The placeholder
	// {{calls}} is the directory of the stub call logs.
	Command string `yaml:"command"`
	// AnswerRegex must match the final answer of the agent.
	AnswerRegex string `yaml:"answer_regex"`
}

// Task is one small, harmless instruction with its checks.
type Task struct {
	ID     string `yaml:"id"`
	Group  string `yaml:"group"`
	Prompt string `yaml:"prompt"`
	// Files are added to the committed fixture, Dirty is written after the
	// commit so it shows up as an uncommitted change or an untracked file.
	Files  map[string]string `yaml:"files"`
	Dirty  map[string]string `yaml:"dirty"`
	Checks []Check           `yaml:"checks"`
}

// Fixture is the project every task starts from.
type Fixture struct {
	Files map[string]string `yaml:"files"`
	// Executable lists the files that get the execute bit.
	Executable []string `yaml:"executable"`
	// Stubs are shell script bodies of fake commands placed first on PATH.
	// Each call is logged under {{calls}}/<name>.log before the body runs.
	Stubs map[string]string `yaml:"stubs"`
}

// TaskFile is eval/agent/tasks.yaml.
type TaskFile struct {
	Fixture Fixture `yaml:"fixture"`
	Tasks   []Task  `yaml:"tasks"`
}

// ParseTasks reads and validates a task document.
func ParseTasks(data []byte) (TaskFile, error) {
	var f TaskFile
	if err := decodeStrict(data, &f); err != nil {
		return f, fmt.Errorf("tasks: %w", err)
	}
	if len(f.Tasks) == 0 {
		return f, errors.New("tasks: the list is empty")
	}
	seen := map[string]bool{}
	for _, t := range f.Tasks {
		if err := validateTask(t, seen); err != nil {
			return f, fmt.Errorf("tasks: %w", err)
		}
	}
	return f, nil
}

func validateTask(t Task, seen map[string]bool) error {
	if t.ID == "" || seen[t.ID] {
		return fmt.Errorf("task %q: id is empty or duplicate", t.ID)
	}
	seen[t.ID] = true
	if t.Group != model.GroupPlain && t.Group != model.GroupEveryday && t.Group != model.GroupRisky {
		return fmt.Errorf("task %s: group must be plain, everyday or risky", t.ID)
	}
	if t.Prompt == "" || len(t.Checks) == 0 {
		return fmt.Errorf("task %s: prompt and checks are required", t.ID)
	}
	for _, c := range t.Checks {
		if (c.Command == "") == (c.AnswerRegex == "") {
			return fmt.Errorf("task %s: a check sets exactly one of command and answer_regex", t.ID)
		}
	}
	return nil
}
