# claude-sqlite-tasks

A lightweight, single-binary **Model Context Protocol (MCP) server** written in Go that gives your isolated Claude threads and scheduled tasks a shared local **SQLite** to-do list.

Stop digging through 10 different chats just to remember what you still need to do. Every thread automatically logs open action items with a 1-line summary of the context, and one morning scheduled task pulls your entire prioritized queue into a single view.

- **Zero dependencies:** Single compiled Go binary using pure-Go SQLite (`modernc.org/sqlite`). No Python, Node.js, or Docker required.
- **Local-first & private:** Everything lives in `~/.claude/tasks.db` on your machine.
- **Concurrency-safe:** Configured with SQLite WAL mode and busy timeouts so multiple threads can read and write safely at the same time.

---

## 60-Second Setup

### Step 1: Download or Build the Binary

**Option A — Download a prebuilt binary (macOS, Windows, Linux):**
Grab the binary for your OS from the [Releases](../../releases) page, make it executable (`chmod +x`), and move it to a permanent folder (e.g., `/usr/local/bin/claude-tasks-mcp`).

**Option B — Build from source (requires Go 1.22+):**
```bash
git clone https://github.com/nexweb/claude-sqlite-tasks
cd claude-sqlite-tasks
CGO_ENABLED=0 go build -ldflags="-s -w" -o /usr/local/bin/claude-tasks-mcp .
```

### Step 2: Connect to Claude Desktop

Add `sqlite-tasks` to your `claude_desktop_config.json`:
- **macOS:** `~/Library/Application Support/Claude/claude_desktop_config.json`
- **Windows:** `%APPDATA%\Claude\claude_desktop_config.json`

```json
{
  "mcpServers": {
    "sqlite-tasks": {
      "command": "/usr/local/bin/claude-tasks-mcp"
    }
  }
}
```
*(Optional: Pass `"args": ["--db", "/custom/path/tasks.db"]` if you want to store the SQLite file in a custom location or synced folder. Defaults to `~/.claude/tasks.db`.)*

Restart **Claude Desktop** to load the tools.

### Step 3: Add the Global Custom Instruction

Open Claude **Settings → General → Personal Preferences** (or add to your Claude Project instructions) and paste:

```text
Whenever a thread produces an open action item or follow-up for me, automatically log it using the `add_task` tool with a clear title, priority (high, medium, or low), and a 1-line summary of the thread context so I know why the task exists without reopening this conversation.
```

### Step 4: Set Up Your Morning Briefing (Optional)

Create a daily **Scheduled Task** in Claude for 8:00 AM with this prompt:

```text
Call `list_tasks` with status="open" and give me a clean morning briefing grouped by priority. Include the 1-line context summary for each item so I know where it came from, and ask which tasks I want to tackle or mark done first.
```

---

## Available MCP Tools

| Tool | Description |
| :--- | :--- |
| `add_task` | Logs a new open task (`title`, `context`, `priority`). |
| `list_tasks` | Lists tasks filtered by `open`, `done`, or `all`, ordered by priority and age. |
| `complete_task` | Marks an open task as `done` by its numeric `id`. |

---

## License

MIT License. Free to use, fork, and modify.

---

Built by **[Nexus Software Systems](https://nexwebsites.com)** — U.S.-based custom software engineering, legacy modernization, and private AI/MCP integrations since 1985.
