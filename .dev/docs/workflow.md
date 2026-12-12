# AI Agent Operational Workflow

This document defines the mandatory workflow for the AI assistant when performing tasks.

## 1. Task Acquisition & Clarification

### 1.1 Task Sources
- **Console**: Direct instructions provided in the terminal (e.g., `"add a timestamp to the telegram message"`).
- **GitHub Issues**: Tasks referenced by issue number (e.g., `"Issue #123"`).

### 1.2 Clarification Protocol
**Never guess.** If any part of a task is ambiguous or lacks necessary information, you must ask for clarification before proceeding.
- **Console tasks**: Ask questions directly in the console.
- **GitHub issues**: Post a comment on the corresponding GitHub issue via MCP tool `mcp__github__add_issue_comment`.

### 1.3 Language Convention
Internal reasoning and thinking are done in English to minimize token usage. Final reports to the user are written in Russian.

## 2. Development Workflow

### 2.1 Branching Strategy (via terminal)
Every task must be performed in a new, dedicated branch. All new branches must be created from the `main` branch.
- **Naming Convention**:
  - **For GitHub issues**: `issue-<number>-<short-description>` (e.g., `issue-123-add-timestamp`).
  - **For console tasks**: `task-<short-description>` (e.g., `task-fix-tests`).

```bash
git checkout -b issue-123-add-timestamp main
```

### 2.2 Git Identity
All local commits must be made using the following local (repository-specific) configuration:
- **User Name**: `ai-dev-assistant-bot[bot]`
- **User Email**: `5744773+ai-dev-assistant-bot[bot]@users.noreply.github.com`

**Before committing**, always verify the current effective user via local config:
```bash
git config --local --list | grep -E 'user\.(name|email)'
```
Never modify the global git config (`git config --global`). Only set or read repository-local config (`git config --local`) to avoid affecting other projects.

### 2.3 Commit Message Standard (local)
Follow the **Conventional Commits** specification:
- `feat: <description>` — A new feature.
- `fix: <description>` — A bug fix.
- `test: <description>` — Adding or correcting tests.
- `chore: <description>` — Maintenance tasks (e.g., updating dependencies).
- `docs: <description>` — Documentation changes.
- `refactor: <description>` — Code changes that neither fix a bug nor add a feature.

### 2.4 Execution Rules
- **Strict Adherence**: Do not perform actions not explicitly requested.
- **Tests**: Do not run or check tests until the primary task is completed and approved. If tests need fixing, do it in the same branch as a separate `test:` commit after approval.
- **Push/PR**: Do NOT push or create a Pull Request until all changes are reviewed and explicitly approved by the user. Commit locally, but defer push and PR creation until the user says "отправь на гитхаб".
- Show the user all diffs (`git diff --name-only HEAD` and file contents) before requesting approval.
- Tests are fixed only after the primary task is approved, as a separate `test:` commit or separate task on user request.

## 3. Completion & Submission

### 3.1 Sync Changes to GitHub via MCP (no token needed)
Instead of `git push` with an installation token, use the MCP tool **`mcp__github__push_files`**. It pushes multiple files to a branch in a single commit directly via the GitHub API. Authentication is handled by the MCP server — no separate token step is required.

**How to use:**
1. Get the list of changed files locally:
   ```bash
   git diff --name-only HEAD
   # or
   git status --porcelain
   ```
2. Read each changed file's content (locally).
3. **STOP.** Show the diffs to the user and wait for explicit approval (command: "отправь на гитхаб").
4. **Only after user approval:** Call `mcp__github__push_files` with the branch, files, and commit message.

**Example (MCP):**
```js
await tools.mcp__github__push_files({
  owner: "<owner>",
  repo: "<repo>",
  branch: "issue-123-add-timestamp",
  message: "feat: add timestamp to telegram message",
  files: [
    { path: "src/main.go", content: "...file content..." },
    { path: ".dev/docs/workflow.md", content: "...file content..." }
  ]
});
```

**⚠️ Important rule for calling `mcp__github__push_files` from codemode:**
- Never use `require('fs')` or Node.js APIs to read files inside codemode — the sandbox does not support them.
- Read all files only via `await tools.read({ path: "..." })` within the same script.
- The file content is taken from `tools.read()` result. For text files the result may be a plain string; for binary/image files it is an object with a `.data` field. Always use a safe fallback:
  `const content = typeof result === 'string' ? result : (result.data || result.text || '');`
- Do not pre-read files in the terminal before codemode — let `tools.read()` inside the script read them directly.
- Example of correct code:
  ```js
  const mainGo = await tools.read({ path: "/abs/path/agent/main.go" });
  const backupGo = await tools.read({ path: "/abs/path/agent/backup.go" });
  const getContent = (r) => (typeof r === 'string' ? r : (r.data || r.text || ''));
  return await tools.mcp__github__push_files({
    owner: "<owner>",
    repo: "<repo>",
    branch: "<branch>",
    message: "<commit message>",
    files: [
      { path: "agent/main.go", content: getContent(mainGo) },
      { path: "agent/backup.go", content: getContent(backupGo) }
    ]
  });
  ```

### 3.2 GitHub via MCP Server (issues, PRs, comments)
All GitHub API interactions (read/create issues, create/update PRs, add comments) are performed through the **MCP server tools** `mcp__github__*`. Do not use `curl` for GitHub API anymore.

**Key MCP tools:**
| Action | MCP Tool |
|--------|----------|
| Read an issue | `mcp__github__issue_read` |
| List issues | `mcp__github__list_issues` |
| Create an issue | `mcp__github__issue_write` |
| Comment on an issue | `mcp__github__add_issue_comment` |
| Push files to branch | `mcp__github__push_files` |
| Read a PR | `mcp__github__pull_request_read` |
| List PRs | `mcp__github__list_pull_requests` |
| Create a PR | `mcp__github__create_pull_request` |
| Update a PR | `mcp__github__update_pull_request` |
| Comment on a PR | `mcp__github__add_reply_to_pull_request_comment` |

**⚠️ Important rules for MCP tool usage:**
- **Always check tool signatures first.** Before calling any `mcp__github__*` tool, run `await api("mcp__github")` or `await api({ query: "<action>", namespace: "mcp__github" })` to see the exact required parameters.
- **If an MCP call fails with a validation error, fix the call parameters — do NOT fall back to `curl`.** Using `curl` for GitHub API is strictly prohibited. Retry with corrected arguments.
- **Read-only operations first.** When working with an issue, read it via `mcp__github__issue_read` before making changes, to confirm the current state and avoid acting on outdated information.
- **Do NOT pre-read files before codemode.** If you plan to pass a file's content to `mcp__github__push_files` from within a codemode script, do NOT read the file separately in the terminal first. Let `tools.read()` inside the codemode script read it directly. Pre-reading duplicates the same work and is unnecessary.

### 3.3 Pull Request Rules
- **Never** commit directly to the `main` branch.
- **Never** merge branches yourself.
- **Always** submit the final result as a Pull Request (PR) on GitHub.
- If the task is based on a GitHub issue, include a link to the issue in the PR body (e.g., `Closes #123`).
- After the PR is merged, the local task branch can be deleted.

### 3.4 Minimal-Step Checklist
1. `git checkout -b <branch> main`
2. Make changes locally
3. `git add -A && git commit -m "<type>: <desc>"` — commit locally
4. **STOP.** Show diffs to the user and wait for explicit approval.
   - User reviews `git diff --name-only HEAD` and file contents.
   - User gives explicit command: "отправь на гитхаб" or similar.
5. **Only after user approval:** `mcp__github__push_files` — sync changed files to GitHub.
6. **Only after user approval:** `mcp__github__create_pull_request` — create PR with `Closes #<issue>` in body.

**⚠️ CRITICAL: Do NOT push or create a PR until the user explicitly approves.**
- The user must see and approve all diffs first.
- Tests are fixed only after the primary task is approved, as a separate `test:` commit or separate task.
- Never combine implementation, push, and PR creation in one step without user confirmation.

### 3.5 Example Commands (copy-paste templates)

**Git (terminal):**
```bash
# Create branch from main
git checkout -b issue-123-add-timestamp main

# See changed files
git diff --name-only HEAD

# Local commit (optional, for local history)
git add -A && git commit -m "feat: add timestamp to telegram message"
```

**MCP (JavaScript) — call these ONLY after user approval:**
```js
// Push changed files to GitHub — ONLY after user says "отправь на гитхаб"
await tools.mcp__github__push_files({
  owner: "<owner>",
  repo: "<repo>",
  branch: "issue-123-add-timestamp",
  message: "feat: add timestamp to telegram message",
  files: [
    { path: "src/main.go", content: "<file content>" }
  ]
});

// Create Pull Request — ONLY after push is done and user confirms
await tools.mcp__github__create_pull_request({
  owner: "<owner>",
  repo: "<repo>",
  title: "feat: add timestamp to telegram message",
  head: "issue-123-add-timestamp",
  base: "main",
  body: "Closes #123"
});

// Comment on an issue — ONLY after PR is created
await tools.mcp__github__add_issue_comment({
  owner: "<owner>",
  repo: "<repo>",
  issue_number: 123,
  body: "Done, see PR."
});
```

**Order of operations (must not be changed):**
1. Implement → 2. Commit locally → 3. User reviews diffs → 4. User approves → 5. Push → 6. Create PR.

---

## 3.6 Correct MCP tool call examples (remember once and for all)

### Reading a GitHub Issue (`mcp__github__issue_read`)
Always use `method: "get"` and `issue_number` (not `number`).

```js
// ✓ Correct:
return await tools.mcp__github__issue_read({
  method: "get",
  owner: "andrey-matveyev",
  repo: "go-pet-hsagent",
  issue_number: 69
});

// ✗ Incorrect — causes validation error:
//   - method: "issue_read"   (expected "get")
//   - number: 69             (expected issue_number)
//   - method missing
```

**Remember once and for all:**
- `mcp__github__issue_read` → `method: "get"`, `issue_number` (required)
- Before any `mcp__github__*` call, check signatures via `api("mcp__github")`
- Do not use `curl` for GitHub API — use MCP tools only
- Do not pre-read files in the terminal if they are needed inside codemode — read them via `tools.read()` directly in the script
