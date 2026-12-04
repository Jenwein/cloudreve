# -*- coding: utf-8 -*-
"""End-to-end check of writable share links against a local cloudreve (SQLite, local storage).

Usage: python3 e2e.py http://127.0.0.1:5299
All accounts are throwaway test accounts on a fresh local instance.
"""
import json
import secrets
import sys
import urllib.error
import urllib.request

sys.stdout.reconfigure(encoding="utf-8")
BASE = sys.argv[1].rstrip("/") + "/api/v4"
PASSWORD = "T-" + secrets.token_hex(8)
RUN = secrets.token_hex(3)
failures = []


def call(method, path, body=None, token=None, raw=None, headers=None):
    data = raw if raw is not None else (json.dumps(body).encode("utf-8") if body is not None else None)
    req = urllib.request.Request(BASE + path, data=data, method=method)
    if raw is None:
        req.add_header("Content-Type", "application/json")
    else:
        req.add_header("Content-Type", "application/octet-stream")
    if token:
        req.add_header("Authorization", "Bearer " + token)
    for k, v in (headers or {}).items():
        req.add_header(k, v)
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return json.loads(resp.read().decode("utf-8") or "{}")
    except urllib.error.HTTPError as e:
        return json.loads(e.read().decode("utf-8") or "{}")


def expect(name, cond, detail=None):
    print(("PASS " if cond else "FAIL ") + name + ("" if cond else f"  -> {detail}"))
    if cond and isinstance(detail, dict) and detail.get("code"):
        print("     code", detail.get("code"), detail.get("msg"), detail.get("error", "")[:120])
    if not cond:
        failures.append(name)


def register_and_login(email):
    r = call("POST", "/user", {"email": email, "password": PASSWORD, "language": "zh-CN"})
    if r.get("code") not in (0, None):
        print("register", email, r)
    r = call("POST", "/session/token", {"email": email, "password": PASSWORD})
    assert r.get("code") == 0, r
    return r["data"]["token"]["access_token"], r["data"]["user"]["id"]


def upload(token, folder_uri, name, content=b"hello", entity_type=""):
    r = call("PUT", "/file/upload", {
        "uri": folder_uri.rstrip("/") + "/" + name,
        "size": len(content),
        "last_modified": 1700000000000,
        "mime_type": "text/plain",
        "entity_type": entity_type,
    }, token)
    if r.get("code") != 0:
        return r
    sid = r["data"]["session_id"]
    return call("POST", f"/file/upload/{sid}/0", token=token, raw=content)


def listing(token, uri):
    from urllib.parse import quote
    return call("GET", "/file?uri=" + quote(uri, safe="") + "&page=0&page_size=100", token=token)


owner_tok, owner_hash = register_and_login(f"owner-{RUN}@test.local")
DENIED = (40081, 40082)  # serializer.CodeOwnerOnly / not supported action
writer_mail = f"writer-{RUN}@test.local"
writer_tok, _ = register_and_login(writer_mail)
stranger_tok, _ = register_and_login(f"stranger-{RUN}@test.local")

folder = f"cloudreve://my/trip-{RUN}"
r = call("POST", "/file/create", {"uri": folder, "type": "folder"}, owner_tok)
expect("owner creates folder", r.get("code") == 0, r)

r = call("PUT", "/share", {"uri": folder, "writable": "upload", "allowed_users": [writer_mail]}, owner_tok)
expect("owner creates upload share", r.get("code") == 0, r)
link = r.get("data", "")
share_id = link.rstrip("/").split("/s/")[1].split("/")[0]
share_uri = f"cloudreve://{share_id}@share"

r = call("PUT", "/share", {"uri": folder, "writable": "full", "allowed_users": ["nobody@test.local"]}, owner_tok)
expect("unknown allowed user rejected", r.get("code") == 40001, r)

r = listing(writer_tok, share_uri)
expect("writer lists share", r.get("code") == 0, r)

r = upload(writer_tok, share_uri, "photo-writer.txt")
expect("writer uploads (upload level)", r.get("code") == 0, r)

r = call("POST", "/file/create", {"uri": share_uri + "/原片-writer", "type": "folder"}, writer_tok)
expect("writer creates folder (upload level)", r.get("code") == 0, r)

r = upload(writer_tok, share_uri + "/原片-writer", "a.txt")
expect("writer uploads into subfolder", r.get("code") == 0, r)

r = upload(stranger_tok, share_uri, "photo-stranger.txt")
expect("stranger cannot upload", r.get("code") in DENIED, r)

r = call("POST", "/file/create", {"uri": share_uri + "/stranger-dir", "type": "folder"}, stranger_tok)
expect("stranger cannot create folder", r.get("code") in DENIED, r)

r = upload(None, share_uri, "photo-anon.txt")
expect("anonymous cannot upload", r.get("code") in DENIED, r)

r = call("POST", "/file/create", {"uri": share_uri + "/anon-dir", "type": "folder"})
expect("anonymous cannot create folder", r.get("code") in DENIED, r)

r = call("DELETE", "/file", {"uris": [share_uri + "/photo-writer.txt"]}, writer_tok)
expect("writer cannot delete (upload level)", r.get("code") in DENIED, r)

r = call("PUT", "/file/upload", {"uri": share_uri + "/cancelled.txt", "size": 5, "last_modified": 1700000000000,
                                 "mime_type": "text/plain", "entity_type": ""}, writer_tok)
expect("writer starts upload to cancel", r.get("code") == 0, r)
if r.get("code") == 0:
    r = call("DELETE", "/file/upload", {"id": r["data"]["session_id"], "uri": share_uri + "/cancelled.txt"}, writer_tok)
    expect("writer cancels own upload (upload level)", r.get("code") == 0, r)
    r = listing(writer_tok, share_uri)
    names = [f["name"] for f in r.get("data", {}).get("files", [])]
    expect("cancelled placeholder removed", "cancelled.txt" not in names, names)

r = call("PUT", "/file/upload", {"uri": folder + "/owner-pending.txt", "size": 5, "last_modified": 1700000000000,
                                 "mime_type": "text/plain", "entity_type": ""}, owner_tok)
expect("owner starts an upload", r.get("code") == 0, r)
if r.get("code") == 0:
    r = call("DELETE", "/file/upload", {"id": r["data"]["session_id"], "uri": share_uri + "/owner-pending.txt"}, writer_tok)
    expect("writer cannot cancel someone else's upload", r.get("code") != 0, r)

r = call("POST", "/file/rename", {"uri": share_uri + "/photo-writer.txt", "new_name": "x.txt"}, writer_tok)
expect("writer cannot rename (upload level)", r.get("code") in DENIED, r)

r = call("POST", "/file/move", {"uris": [share_uri + "/photo-writer.txt"], "dst": share_uri + "/原片-writer", "copy": False}, writer_tok)
expect("writer cannot move (upload level)", r.get("code") in DENIED, r)

r = call("POST", "/file/move", {"uris": [share_uri + "/photo-writer.txt"], "dst": share_uri + "/原片-writer", "copy": True}, writer_tok)
expect("writer cannot copy (upload level)", r.get("code") in DENIED, r)

r = upload(writer_tok, share_uri, "photo-writer.txt", b"overwrite", "version")
expect("writer cannot overwrite (upload level)", r.get("code") == 40082, r)

r = listing(owner_tok, folder)
names = {f["name"]: f for f in r.get("data", {}).get("files", [])}
expect("owner sees uploaded file", "photo-writer.txt" in names and "原片-writer" in names, r)
expect("uploaded file owned by owner", names.get("photo-writer.txt", {}).get("owned") is True, names.get("photo-writer.txt"))

r = call("GET", "/user/capacity", token=owner_tok)
expect("quota charged to owner", r.get("data", {}).get("used", 0) >= 10, r)
r = call("GET", "/user/capacity", token=writer_tok)
expect("writer quota untouched", r.get("data", {}).get("used", -1) == 0, r)

# Switch to full access.
share_hash = share_id
r = call("POST", f"/share/{share_hash}", {"uri": folder, "writable": "full", "allowed_users": [writer_mail]}, owner_tok)
expect("owner switches share to full", r.get("code") == 0, r)

r = upload(writer_tok, share_uri, "photo-writer.txt", b"overwrite", "version")
expect("writer overwrites (full)", r.get("code") == 0, r)

r = call("POST", "/file/rename", {"uri": share_uri + "/photo-writer.txt", "new_name": "renamed.txt"}, writer_tok)
expect("writer renames (full)", r.get("code") == 0, r)

used_before = call("GET", "/user/capacity", token=owner_tok).get("data", {}).get("used", 0)
call("POST", "/file/create", {"uri": share_uri + "/精选", "type": "folder"}, writer_tok)
r = call("POST", "/file/move", {"uris": [share_uri + "/renamed.txt"], "dst": share_uri + "/精选", "copy": True}, writer_tok)
expect("writer copies within share (full)", r.get("code") == 0, r)
r = listing(owner_tok, folder + "/精选")
copied = {f["name"]: f for f in r.get("data", {}).get("files", [])}
expect("copy owned by owner", copied.get("renamed.txt", {}).get("owned") is True, r)
r = listing(owner_tok, folder)
expect("copy source still in place", "renamed.txt" in [f["name"] for f in r.get("data", {}).get("files", [])], r)
used_after = call("GET", "/user/capacity", token=owner_tok).get("data", {}).get("used", 0)
expect("copy charged to owner", used_after > used_before, (used_before, used_after))
expect("writer quota untouched after copy", call("GET", "/user/capacity", token=writer_tok).get("data", {}).get("used", -1) == 0)

r = call("POST", "/file/move", {"uris": [share_uri + "/精选/renamed.txt"], "dst": "cloudreve://my", "copy": True}, writer_tok)
expect("writer cannot copy out of share", r.get("code") in DENIED, r)

r = call("POST", "/file/move", {"uris": [share_uri + "/原片-writer"], "dst": share_uri + "/精选", "copy": True}, writer_tok)
expect("writer copies a folder within share (full)", r.get("code") == 0, r)

r = call("POST", "/file/move", {"uris": [share_uri + "/精选"], "dst": share_uri + "/精选/原片-writer", "copy": True}, writer_tok)
expect("writer cannot copy folder into itself", r.get("code") != 0, r)

r = call("POST", "/file/move", {"uris": [share_uri + "/renamed.txt"], "dst": share_uri + "/原片-writer", "copy": False}, writer_tok)
expect("writer moves within share (full)", r.get("code") == 0, r)

r = call("DELETE", "/file", {"uris": [share_uri + "/原片-writer/renamed.txt"]}, writer_tok)
expect("writer deletes (full)", r.get("code") == 0, r)

r = listing(owner_tok, "cloudreve://trash")
trash = [f["name"] for f in r.get("data", {}).get("files", [])]
expect("deleted file in owner trash", any("renamed" in n for n in trash), r)

r = call("POST", "/file/move", {"uris": [share_uri + "/原片-writer/a.txt"], "dst": "cloudreve://my", "copy": False}, writer_tok)
expect("writer cannot move out of share", r.get("code") in DENIED, r)

r = call("POST", "/file/move", {"uris": [share_uri + "/原片-writer/a.txt"], "dst": share_uri, "copy": False}, writer_tok)
expect("writer moves from subfolder into share root (full)", r.get("code") == 0, r)

r = upload(writer_tok, share_uri, "a.txt", b"new version in root", "version")
expect("writer overwrites a file in share root (full)", r.get("code") == 0, r)

r = call("DELETE", "/file", {"uris": [share_uri]}, writer_tok)
expect("writer cannot delete share root", r.get("code") in DENIED, r)

r = call("POST", "/file/rename", {"uri": share_uri, "new_name": "hijack"}, writer_tok)
expect("writer cannot rename share root", r.get("code") != 0, r)

r = upload(stranger_tok, share_uri, "stranger-full.txt")
expect("stranger cannot upload (full share)", r.get("code") in DENIED, r)

# Password-protected share: the password travels in the share URI.
pw_folder = f"cloudreve://my/pw-{RUN}"
call("POST", "/file/create", {"uri": pw_folder, "type": "folder"}, owner_tok)
r = call("PUT", "/share", {"uri": pw_folder, "is_private": True, "password": "abc123",
                           "writable": "upload", "allowed_users": [writer_mail]}, owner_tok)
expect("owner creates password share", r.get("code") == 0, r)
pw_id = r.get("data", "").split("/s/")[1].split("/")[0]
r = upload(writer_tok, f"cloudreve://{pw_id}:abc123@share", "pw.txt")
expect("writer uploads with share password", r.get("code") == 0, r)
r = upload(writer_tok, f"cloudreve://{pw_id}:wrong@share", "pw-wrong.txt")
expect("writer rejected with wrong password", r.get("code") != 0, r)
r = listing(owner_tok, pw_folder)
expect("password share upload landed", any(f["name"] == "pw.txt" for f in r.get("data", {}).get("files", [])), r)

# Shortcut in "Shared with me": created like the frontend's save-shortcut action;
# the client follows its redirect, so writes go through the share URI it points to.
r = call("POST", "/file/create", {"uri": f"cloudreve://my/shortcut-{RUN}", "type": "folder",
                                  "metadata": {"sys:shared_redirect": share_uri, "sys:shared_owner": owner_hash},
                                  "err_on_conflict": True}, writer_tok)
expect("writer saves shortcut", r.get("code") == 0, r)
r = listing(writer_tok, "cloudreve://shared_with_me")
shortcuts = [f for f in r.get("data", {}).get("files", []) if f["name"] == f"shortcut-{RUN}"]
redirect = shortcuts[0].get("metadata", {}).get("sys:shared_redirect") if shortcuts else None
expect("shortcut listed in shared with me", redirect == share_uri, r)
r = upload(writer_tok, redirect or share_uri, "via-shortcut.txt")
expect("writer uploads through shortcut redirect", r.get("code") == 0, r)
r = upload(writer_tok, f"cloudreve://my/shortcut-{RUN}", "into-symlink.txt")
expect("upload into the shortcut path itself refused", r.get("code") != 0, r)

r = call("GET", "/share?page_size=50", token=owner_tok)
shares = r.get("data", {}).get("shares", [])
mine = [s for s in shares if s["id"] == share_hash]
expect("owner sees write settings", bool(mine) and mine[0].get("writable") == "full" and mine[0].get("allowed_users") == [writer_mail], mine)

print()
print("FAILED: " + ", ".join(failures) if failures else "ALL PASSED")
sys.exit(1 if failures else 0)
