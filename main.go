package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	_ "modernc.org/sqlite"
)

type Task struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Context   string `json:"context"`
	Priority  string `json:"priority"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

type AddTaskInput struct {
	Title    string `json:"title" jsonschema:"Short, actionable task title"`
	Context  string `json:"context" jsonschema:"1-line summary of the thread context so the user knows why this task exists"`
	Priority string `json:"priority,omitempty" jsonschema:"Priority level: high, medium, or low (defaults to medium)"`
}

type ListTasksInput struct {
	Status string `json:"status,omitempty" jsonschema:"Filter by status: open, done, or all (defaults to open)"`
}

type CompleteTaskInput struct {
	ID int64 `json:"id" jsonschema:"Numeric ID of the task to mark as done"`
}

type TaskListOutput struct {
	Tasks []Task `json:"tasks"`
	Count int    `json:"count"`
}

func initDB(dbPath string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	// Enable WAL mode and busy timeout so concurrent Claude threads never lock each other out
	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		`CREATE TABLE IF NOT EXISTS tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			context TEXT NOT NULL DEFAULT '',
			priority TEXT NOT NULL DEFAULT 'medium',
			status TEXT NOT NULL DEFAULT 'open',
			created_at TEXT NOT NULL DEFAULT (datetime('now'))
		);`,
	}

	for _, stmt := range pragmas {
		if _, err := db.Exec(stmt); err != nil {
			db.Close()
			return nil, fmt.Errorf("exec %q: %w", stmt, err)
		}
	}

	return db, nil
}

func main() {
	homeDir, _ := os.UserHomeDir()
	defaultDB := filepath.Join(homeDir, ".claude", "tasks.db")

	dbPath := flag.String("db", defaultDB, "Path to SQLite tasks database")
	flag.Parse()

	db, err := initDB(*dbPath)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer db.Close()

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "claude-sqlite-tasks",
		Version: "1.0.0",
	}, nil)

	// Tool 1: add_task
	mcp.AddTool(server, &mcp.Tool{
		Name:        "add_task",
		Description: "Log a new open action item with a 1-line summary of the thread context.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in AddTaskInput) (*mcp.CallToolResult, Task, error) {
		if strings.TrimSpace(in.Title) == "" {
			return nil, Task{}, fmt.Errorf("title is required")
		}

		priority := strings.ToLower(strings.TrimSpace(in.Priority))
		switch priority {
		case "high", "medium", "low":
		default:
			priority = "medium"
		}

		res, err := db.ExecContext(ctx,
			`INSERT INTO tasks (title, context, priority, status) VALUES (?, ?, ?, 'open')`,
			strings.TrimSpace(in.Title),
			strings.TrimSpace(in.Context),
			priority,
		)
		if err != nil {
			return nil, Task{}, fmt.Errorf("insert task: %w", err)
		}

		id, _ := res.LastInsertId()
		var created Task
		err = db.QueryRowContext(ctx,
			`SELECT id, title, context, priority, status, created_at FROM tasks WHERE id = ?`, id,
		).Scan(&created.ID, &created.Title, &created.Context, &created.Priority, &created.Status, &created.CreatedAt)
		if err != nil {
			return nil, Task{}, fmt.Errorf("fetch created task: %w", err)
		}

		msg := fmt.Sprintf("Logged task #%d [%s]: %s", created.ID, created.Priority, created.Title)
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		}, created, nil
	})

	// Tool 2: list_tasks
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_tasks",
		Description: "Retrieve tasks from the central SQLite backlog, ordered by priority and age.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ListTasksInput) (*mcp.CallToolResult, TaskListOutput, error) {
		status := strings.ToLower(strings.TrimSpace(in.Status))
		if status == "" {
			status = "open"
		}

		query := `SELECT id, title, context, priority, status, created_at FROM tasks`
		var args []any
		if status != "all" {
			query += ` WHERE status = ?`
			args = append(args, status)
		}
		query += ` ORDER BY CASE priority WHEN 'high' THEN 1 WHEN 'medium' THEN 2 ELSE 3 END, id ASC`

		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, TaskListOutput{}, fmt.Errorf("query tasks: %w", err)
		}
		defer rows.Close()

		tasks := make([]Task, 0)
		var lines []string
		for rows.Next() {
			var t Task
			if err := rows.Scan(&t.ID, &t.Title, &t.Context, &t.Priority, &t.Status, &t.CreatedAt); err != nil {
				return nil, TaskListOutput{}, fmt.Errorf("scan task: %w", err)
			}
			tasks = append(tasks, t)
			lines = append(lines, fmt.Sprintf("#%d [%s | %s] %s — Context: %s", t.ID, t.Priority, t.Status, t.Title, t.Context))
		}
		if err := rows.Err(); err != nil {
			return nil, TaskListOutput{}, err
		}

		summary := "No matching tasks found."
		if len(lines) > 0 {
			summary = strings.Join(lines, "\n")
		}

		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: summary}},
		}, TaskListOutput{Tasks: tasks, Count: len(tasks)}, nil
	})

	// Tool 3: complete_task
	mcp.AddTool(server, &mcp.Tool{
		Name:        "complete_task",
		Description: "Mark an open task as done by its numeric ID.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in CompleteTaskInput) (*mcp.CallToolResult, Task, error) {
		if in.ID <= 0 {
			return nil, Task{}, fmt.Errorf("valid task id is required")
		}

		res, err := db.ExecContext(ctx, `UPDATE tasks SET status = 'done' WHERE id = ?`, in.ID)
		if err != nil {
			return nil, Task{}, fmt.Errorf("update task: %w", err)
		}

		affected, _ := res.RowsAffected()
		if affected == 0 {
			return nil, Task{}, fmt.Errorf("task #%d not found", in.ID)
		}

		var updated Task
		err = db.QueryRowContext(ctx,
			`SELECT id, title, context, priority, status, created_at FROM tasks WHERE id = ?`, in.ID,
		).Scan(&updated.ID, &updated.Title, &updated.Context, &updated.Priority, &updated.Status, &updated.CreatedAt)
		if err != nil {
			return nil, Task{}, err
		}

		msg := fmt.Sprintf("Completed task #%d: %s", updated.ID, updated.Title)
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: msg}},
		}, updated, nil
	})

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
