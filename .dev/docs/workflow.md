# AI Agent Operational Workflow

This document defines the mandatory workflow for the AI assistant when performing tasks.

## Global Parameters:

`<Repo Owner>: andrey-matveyev`
`<Assistant Name>: ai-dev-assistant-bot[bot]`
`<Assistant Email>: 5744773+ai-dev-assistant-bot[bot]@users.noreply.github.com`
`<Repo>: go-pet-hsagent`

## Workflow - Order of operations/steps (must not be changed):

Step 1. Task Acquisition & Clarification
Step 2. Implement
Step 3. Verify & Format
Step 4. Commit locally
Step 5. User Reviews and Correction (if necessary)
Step 6. Push
Step 7. Create PR.

---

## Step 1. Task Acquisition & Clarification

### Task Sources

- **Console**: Direct instructions provided in the terminal (e.g., `"add a timestamp to the telegram message"`).
- **GitHub Issues**: Tasks referenced by issue number (e.g., `"Issue #123"`).

### Reading a GitHub Issue via MCP (`mcp__github__issue_read`)

Call `mcp__github__issue_read` with all parameters: `method`, `owner`, `repo` and `issue_number`.

Example (MCP):

```js
return await tools.mcp__github__issue_read({
  method: "get",
  owner: "<Repo Owner>",
  repo: "<Repo>",
  issue_number: <issue_number>
});
```

### Written Comment on a GitHub Issue via MCP (`mcp__github__add_issue_comment`)

Call `mcp__github__add_issue_comment` with all required parameters: `owner`, `repo`, `issue_number` and `body`.

Example (MCP):

```js
await tools.mcp__github__add_issue_comment({
  owner: "<Repo Owner>",
  repo: "<Repo>",
  issue_number: <issue_number>,
  body: "<body>"
});
```

### Execution Rules

**Never guess.** If any part of a task is ambiguous or lacks necessary information, you must ask for clarification before proceeding.
- **Console tasks**: Ask questions directly in the console.
- **GitHub issues**: Post a comment on the corresponding GitHub issue via MCP tool `mcp__github__add_issue_comment`.

## Step 2. Implement

### Create Branch and Branching Strategy (via terminal)

Every task must be performed in a new, dedicated branch synced with the latest `main`:
Example (terminal):

```bash
git checkout main && git pull origin main && git checkout -b <new-branch> main
```

#### Branch Naming Convention:

- **For GitHub issues**: `issue-<number>-<short-description>` (e.g., `issue-123-add-timestamp`).
- **For console tasks**: `task-<short-description>` (e.g., `task-fix-tests`).


### Execution Rules

- **Strict Adherence**: Do not perform actions or refactoring not explicitly requested.
- **Tests**: Do NOT run or check tests (not run command `go test ./...`) until the primary task is completed and approved. Checking and correcting tests is a separate task (with separate `test:` commit, push and PR).
- **Formatting & Build**: After completing the code changes, verify formatting and compilation without running tests.
- **Push/PR**: Do NOT push or create a Pull Request until all changes are reviewed and explicitly approved by the user. Commit locally, but defer push and PR creation until the user says "Send to GitHub".
- **`edit` tool — exact whitespace match**: The `edit` tool requires `oldText` to match the file **byte-for-byte**, including tabs, spaces and newlines. Before every `edit`, first run `read` on the target fragment and copy `oldText` directly from the `read` output. Never compose `oldText` "from memory" — invisible characters (tabs vs spaces) will cause the edit to fail. If many identical replacements are needed, use `bash` (`sed`/`perl`/`python`) or `codemode` instead of sequential `edit` attempts.

## Step 3. Verify & Format

The feature is developed in a dedicated branch off `main`. Before committing, verify formatting, run `go vet` on affected packages, and build the project (do NOT run `go test ./...`):
1. **Format changed Go files in place** (relative to `main`, including uncommitted changes):
```bash
git diff --name-only --diff-filter=ACMRT main -- '*.go' | xargs -r gofmt -w
```
2. **Run go vet** on affected packages:
```bash
git diff --name-only --diff-filter=ACMRT main -- '*.go' | xargs -r dirname | sort -u | sed 's|^|./|' | xargs -r go vet
```
3. **Check the build:**
```bash
go build ./...
```

### Execution Rules

- Fix any go vet or build errors before moving to the commit step.
- Do not modify files outside the scope of the current feature branch.

## Step 4. Commit locally

### Commit Message Standard (local)

Follow the **Conventional Commits** specification (commit types):
- `feat: <description>` — A new feature.
- `fix: <description>` — A bug fix.
- `test: <description>` — Adding or correcting tests.
- `chore: <description>` — Maintenance tasks (e.g., updating dependencies).
- `docs: <description>` — Documentation changes.
- `refactor: <description>` — Code changes that neither fix a bug nor add a feature.

Example (terminal):

```bash
git add -A && git commit -m "<type>: <description>"
```

### Execution Rules

- Submit a summary report of the completed work and changed files to the user.

## Step 5. User Reviews and Correction (if necessary)

**STOP.** Wait for the user to review the local changes and give explicit approval.
If the user requests changes, apply the fixes and return to Step 3(re-verify) and Step 4 (commit):
- By default, create a new commit:

```bash
git add -A && git commit -m "<type>: <correction description>"
```

- If the user explicitly asks to amend the previous commit, run:

```bash
git add -A && git commit --amend -m "<type>: <updated description>"
```

When the user approves the changes (e.g., `"Send to GitHub"`), proceed to Step 6 and Step 7.

## Step 6. Push

### Push the entire local branch with all commits to GitHub via terminal:

Example (terminal):

```bash
git push -u origin <branch>
```

### Execution Rules

**Do not use MCP** for pushing changes to GitHub. Use git command only.

## Step 7. Create PR.

### Correct Create Pull Request via MCP (`mcp__github__create_pull_request`)

Call `mcp__github__create_pull_request` with all required parameters: `owner`, `repo`, `title`, `head`, `base` and `body`.

Example (MCP) of correct code:

```js
await tools.mcp__github__create_pull_request({
  owner: "<Repo Owner>",
  repo: "<Repo>",
  title: "<type>: <short PR title>",
  head: "<branch>",
  base: "main",
  body: "<PR body>" // for GitHub - "Closes #<issue_number>", for Console Task - e.g. short description
});
```

### Execution Rules

- **PR Body:**
  - For GitHub Issues, include Closes #<issue_number> and a brief summary of changes.
  - For Console tasks, provide a concise bullet-point summary of the changes.
- **No Auto-Merge:** Never merge the Pull Request. Leave the PR open for the user to review and merge on GitHub.
- Return the created PR URL to the user.

---

## Additional Info

### ⚠️ Important rule for all steps 

- **Do NOT use `curl`** for GitHub API calls. Use terminal `git` for local git operations and `git push`, and **MCP server tools** (`mcp__github__*`) for GitHub Issues and Pull Requests.
- **Do NOT override** local `git config user.name` or `user.email` (the bot identity is already configured locally).
- **Never** commit directly to the `main` branch.
- **Never** merge branches yourself.
- **Always** submit the final result.

### Language Convention

- The task statement can be in Russian or English.
- Internal reasoning and thinking are done in English to minimize token usage. 
- Final reports to the user are written in English also.

### Key MCP tools:

| Action | MCP Tool |
|--------|----------|
| Read an issue | `mcp__github__issue_read` |
| List issues | `mcp__github__list_issues` |
| Create an issue | `mcp__github__issue_write` |
| Comment on an issue | `mcp__github__add_issue_comment` |
| Read a PR | `mcp__github__pull_request_read` |
| List PRs | `mcp__github__list_pull_requests` |
| Create a PR | `mcp__github__create_pull_request` |
| Update a PR | `mcp__github__update_pull_request` |
| Comment on a PR | `mcp__github__add_reply_to_pull_request_comment` |

For exact required parameters, run `await api("mcp__github")` or `await api({ query: "<action>", namespace: "mcp__github" })` (if Example of correct code is missing)
