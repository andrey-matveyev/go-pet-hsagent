# AI Agent Operational Workflow

This document defines the mandatory workflow for the AI assistant when performing tasks.

## 1. Task Acquisition & Clarification

### 1.1 Task Sources
- **Console**: Direct instructions provided in the terminal (e.g., `"add a timestamp to the telegram message"`).
- **GitHub Issues**: Tasks referenced by issue number (e.g., `"Issue #123"`).

### 1.2 Clarification Protocol
**Never guess.** If any part of a task is ambiguous or lacks necessary information, you must ask for clarification before proceeding.
- **Console tasks**: Ask questions directly in the console.
- **GitHub issues**: Post a comment on the corresponding GitHub issue.

### 1.3 Language Convention
Internal reasoning and thinking are done in English to minimize token usage. Final reports to the user are written in Russian.

## 2. Development Workflow

### 2.1 Branching Strategy
Every task must be performed in a new, dedicated branch. All new branches must be created from the `main` branch.
- **Naming Convention**:
  - **For GitHub issues**: `issue-<number>-<short-description>` (e.g., `issue-123-add-timestamp`).
  - **For console tasks**: `task-<short-description>` (e.g., `task-fix-tests`).

### 2.2 Git Identity
All commits must be made using the following local configuration:
- **User Name**: `ai-dev-assistant-bot[bot]`
- **User Email**: `5744773+ai-dev-assistant-bot[bot]@users.noreply.github.com`

### 2.3 Commit Message Standard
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
- **Push/PR**: Do not push or create a Pull Request until all changes are reviewed and approved locally. Commit locally, but defer `git push` and PR creation to the final step.

## 3. Completion & Submission

### 3.1 How to Push Changes via GitHub App
 Since the GitHub App uses short-lived Installation Access Tokens, standard git push or updating the remote URL with a permanent credential will
 fail. Follow these two steps:

#### 3.1.1. Generate a fresh Access Token
Run your token script to retrieve the current valid installation token:
```bash
  TOKEN=$(python3 .dev/tmp/get_github_token.py)
```

#### 3.1.2. Push using the x-access-token format
Use the token directly in the push command. This bypasses the local credential manager and avoids "device or address" errors:
```bash
  git push https://x-access-token:$TOKEN@github.com/<owner>/<repo>.git <branch_name>
```

Do not use standard `git push`, `git remote set-url` with a JWT, or username/password. Use only the Installation Access Token with the `x-access-token` prefix.

### 3.2 Create a Pull Request (via API)
To create a PR using the same $TOKEN, use curl:

**Важно:** Если в теле JSON есть обратные кавычки (backticks `` ` ``) или другие спецсимволы bash, не экранируйте их вручную — это сломает команду. Используйте heredoc с quoted delimiter (`<<'EOF'`), который отключает подстановку и не требует временных файлов:

```bash
  curl -X POST \
    -H "Authorization: Bearer $TOKEN" \
    -H "Accept: application/vnd.github+json" \
    https://api.github.com/repos/<owner>/<repo>/pulls \
    --data-binary @- <<'EOF'
{"title":"PR Title","head":"<head_branch>","base":"<base_branch>","body":"Description с `backticks` и «кавычками»"}
EOF
```

Если удобнее — можно записать JSON во временный файл и передать через `-d @/tmp/file.json`, но это лишний шаг.

#### 3.2.1 Pull Request Rules
- **Never** commit directly to the main branch.
- **Never** merge branches yourself.
- **Always** submit the final result as a Pull Request (PR) on GitHub.
- If the task is based on a GitHub issue, include a link to the issue in the PR body (e.g., 'Closes #123').
- After the PR is merged, the local task branch can be deleted.

### 3.3 Create GitHub Issues (via API)
To create issues (including epics with sub-tasks) using the GitHub App token:

#### 3.3.1 Get Installation Access Token
Use the provided token script (generates JWT → gets installation ID → gets access token):
```bash
  TOKEN=$(python3 .dev/tmp/get_github_token.py)
```

#### 3.3.2 Create an Issue (Epic or Task)
```bash
  curl -X POST \
    -H "Authorization: Bearer $TOKEN" \
    -H "Accept: application/vnd.github+json" \
    https://api.github.com/repos/<owner>/<repo>/issues \
    --data-binary @- <<'EOF'
{"title":"Issue Title","body":"Markdown body with **bold**, code `snippets`, and lists.","labels":["label1","label2"]}
EOF
```

**Important notes:**
- The GitHub App must have `Contents: Read`, `Issues: Write`, `Metadata: Read` permissions
- `OWNER` and `REPO` are hardcoded in `.dev/tmp/get_github_token.py` (update if repo moves)
- Labels must exist in the repo (create via UI first or they'll be ignored)
- Body supports full GitHub Flavored Markdown.
