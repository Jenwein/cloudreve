# Writable share links (fork of Cloudreve community edition)

This fork of [cloudreve/cloudreve](https://github.com/cloudreve/cloudreve) (GPL-3.0) lets the owner of a folder share link give a list of signed-in users write access through that link. The frontend fork is [Jenwein/cloudreve-frontend](https://github.com/Jenwein/cloudreve-frontend), wired in as the `assets` submodule.

## Behaviour

- In the share dialog of a folder, "Let listed users write" sets a write level and a list of allowed users (login emails).
  - `upload`: upload files, create folders and cancel their own unfinished uploads.
  - `full`: also rename, move and copy within the share, delete (into the owner's trash) and upload new versions over existing files.
- A share with no allowed users is read-only. The owner, users not on the list and anonymous visitors see the normal read-only share.
- New files, including copies, belong to the share owner and count against the owner's quota and storage policy. A copy reuses the stored object of its source.
- Allowed users can keep the share in "Shared with me" through the existing "save shortcut" action.
- Writers cannot rename, delete or move the shared folder itself, and cannot move or copy files out of the share.
- Saving the share settings replaces both fields. A client that does not send `writable` (such as an upstream frontend) makes the share read-only again.
- If a writer's user group may create remote download or extract tasks, the writer can send their output into the share. Those files then count against the owner's quota as well.
- Unknown or inactive emails in the allowed list are rejected with `User "<email>" not found`. A signed-in user can therefore test whether an email is registered on this instance. That is acceptable on an instance with a handful of known accounts; on an instance with open sign-up, consider that before enabling the feature.

## Account switching

The frontend fork also lets one browser stay signed in to several accounts. The avatar menu lists the other signed-in accounts (click to switch, the page reloads) and "Add account", which opens the sign-in page without signing out. Signing out of the current account switches to another signed-in account if there is one. Sessions live in the browser's local storage as before; the backend is unchanged.

## Storage

The settings live in the existing JSON column `shares.props` (`writable`, `allowed_users` as user IDs). There is no schema change and `BackendVersion` stays equal to the upstream tag, so the database stays usable by the official image; it ignores the two keys and serves the share read-only.

## Code

| Part | Files |
|---|---|
| Share props and levels | `inventory/types/share_writable.go`, `ShareProps` in `inventory/types/types.go` |
| Permission check | `pkg/filemanager/fs/dbfs/share_write.go` (`canModify`, share navigator capabilities), call sites in `dbfs/manage.go` and `dbfs/upload.go` |
| Share API | `service/share/manage.go`, `service/share/share_writable.go`, `pkg/filemanager/manager/operation.go`; owner-only response fields in `service/explorer/response.go`, `service/explorer/share_writable.go` |
| Tests | `pkg/filemanager/fs/dbfs/share_write_test.go` |
| Image | `.github/workflows/image.yml` builds `ghcr.io/jenwein/cloudreve` (private) |

## Following upstream

```bash
git fetch upstream --tags
git rebase --onto <new-tag> <old-tag> shared-folder
```

Do the same in the frontend fork, update the `assets` submodule commit, bump `UPSTREAM_VERSION` in `.github/workflows/image.yml`, run `go test ./pkg/filemanager/fs/dbfs/`, then tag `<new-tag>-shared.1`.

## Local test

On Linux or WSL, with both forks checked out side by side under `$SRC`:

```bash
SKIP_TSC=1 SRC=/path/to/checkouts OUT=$HOME/build bash scripts/shared-folder/build-local.sh
mkdir -p ~/crtest && cp ~/build/cloudreve ~/crtest/ && cd ~/crtest
env "CR_CONF_System.Listen=127.0.0.1:5299" ./cloudreve &
python3 "$SRC/cloudreve/scripts/shared-folder/e2e.py" http://127.0.0.1:5299
```

`e2e.py` registers throwaway accounts on the fresh instance (SQLite, local storage policy) and checks uploads, the two write levels, quota, trash and the rejected cases. It does not cover OSS direct upload callbacks; check those on a server with an OSS policy.
