// webdisk.js is the file system of the browser build. Go's syscall package calls
// globalThis.fs, process and path as they are in Node.js; this script defines them
// over a tree in memory, so os.ReadFile, os.Rename and the rest work in a page.
// app/webdisk is its Go side.
//
//   /home  HOME: session and settings files, kept in IndexedDB, loaded before Go starts
//   /repo  a person's copy of the server's repository, kept in IndexedDB. Empty and
//          read-only until mount(user)
//   /tmp   memory only, caches included
//
// Load it before wasm_exec.js, which defines stubs where nothing is defined yet, copy
// webdisk.env into go.env, and wait for webdisk.ready before go.run.
//
// invariant: every fs call answers before it returns, so that an os call in Go never
// waits for the page's event loop: inside a js.FuncOf callback that would hang.
//
// invariant: an error's code is one that Go knows (syscall.mapJSError panics otherwise).
//
// invariant: one IndexedDB transaction brings the stored copy from the tree as it was
// at one moment to the tree as it is at a later one. No file is ever stored that is
// newer than another change made before it.
//
// invariant: a change that could not be stored stays pending, is tried again, and is
// reported by lastError until it is stored.
//
// invariant: a person's stored copy is replaced or deleted only by a tab that has
// read all of it.
"use strict";

(() => {
  const O = {
    O_RDONLY: 0, O_WRONLY: 1, O_RDWR: 2, O_CREAT: 0o100, O_EXCL: 0o200,
    O_TRUNC: 0o1000, O_APPEND: 0o2000, O_DIRECTORY: 0o200000,
  };
  const S_IFDIR = 0o040000, S_IFREG = 0o100000, S_IFCHR = 0o020000;

  // How long an IndexedDB may take to open, and another tab to let go of the
  // repository: a tab that is being reloaded or closed holds it for a moment.
  const OPEN_MS = 5000, LOCK_MS = 1500;
  const RETRY_MS = 1000, RETRY_MAX_MS = 30000;

  const fail = (code, message = code) => Object.assign(new Error(message), { code });

  // ---------------------------------------------------------------- the tree

  // clock is now, but later than after: a file may change many times in a millisecond,
  // and who compares its mtime with the one seen before must miss no change.
  const clock = (after = 0) => Math.max(Date.now(), after + 1);

  const EMPTY = new Uint8Array(0);
  let inodes = 0;

  class Node {
    constructor(isDir, perm) {
      this.ino = ++inodes;
      this.perm = perm;
      this.parent = null; // null for the root, and for what was removed
      this.name = "";
      this.mount = null; // set on the folder where a mount begins
      this.children = isDir ? new Map() : null;
      this.data = EMPTY; // its bytes beyond size are zero
      this.size = 0;
      this.removed = 0; // the latest mtime of what a folder had and has no more
      this.atime = this.mtime = this.ctime = clock();
    }
  }

  // Mount is a part of the tree with one way of being kept. store is null where
  // nothing is kept; why then says why not, "" when that is as intended.
  class Mount {
    constructor(root, readonly) {
      root.mount = this;
      this.root = root;
      this.readonly = readonly;
      this.store = null;
      this.why = "";
    }
  }

  const attach = (dir, name, node) => {
    node.parent = dir;
    node.name = name;
    dir.children.set(name, node);
    return node;
  };
  const detach = node => {
    node.parent.children.delete(node.name);
    node.parent.removed = Math.max(node.parent.removed, node.mtime);
    node.parent = null;
  };

  const root = new Node(true, 0o755);
  new Mount(root, true);
  const mountAt = (name, readonly) => new Mount(attach(root, name, new Node(true, 0o755)), readonly);
  const home = mountAt("home", false);
  const repo = mountAt("repo", true);
  mountAt("tmp", false);
  let cwd = repo.root;

  // place is where node is kept: its mount and its path in it, "" for the mount's
  // own folder. It is null for a node that was removed and is only open.
  const place = node => {
    let path = "";
    while (!node.mount) {
      if (!node.parent) return null;
      path = "/" + node.name + path;
      node = node.parent;
    }
    return { mount: node.mount, path };
  };

  // find is the node at a path that place gave, undefined when it is gone.
  const find = (mount, path) => {
    let node = mount.root;
    for (const name of path.split("/").slice(1)) node = node?.children?.get(name);
    return node;
  };

  const changedAt = (mount, path) => {
    mount.store?.changed(path);
    if (mount === repo) tell("onchange");
  };

  // keep says that node differs from what is stored of it, keepAll that everything
  // below it does too.
  const keep = node => {
    const at = place(node);
    if (at) changedAt(at.mount, at.path);
  };
  const keepAll = node => {
    const at = place(node);
    if (!at) return;
    const todo = [[node, at.path]];
    for (let next; (next = todo.pop());) {
      const [n, path] = next;
      changedAt(at.mount, path);
      if (n.children) for (const [name, child] of n.children) todo.push([child, path + "/" + name]);
    }
  };

  // modified is called after a node's content changed.
  const modified = node => {
    node.mtime = node.ctime = clock(node.mtime);
    keep(node);
  };

  const mustWrite = dir => {
    const at = place(dir);
    if (!at) throw fail("ENOENT");
    if (at.mount.readonly) throw fail("EROFS");
  };

  // resolve is the node at path, as POSIX walks it: every part must exist, and what
  // comes before a slash must be a folder.
  const resolve = path => {
    let node = path.startsWith("/") ? root : cwd;
    for (const part of path.split("/")) {
      if (!node.children) throw fail("ENOTDIR");
      if (part === "" || part === ".") continue;
      if (part === "..") {
        if (node === root) continue;
        node = node.parent;
      } else {
        node = node.children.get(part);
      }
      if (!node) throw fail("ENOENT");
    }
    return node;
  };

  // entry is the last name of path in its folder. node is undefined when there is
  // none of that name. dir is null when path ends in no name ("/", "." or "..").
  const entry = path => {
    const bare = path.replace(/\/+$/, "");
    const cut = bare.lastIndexOf("/") + 1;
    const name = bare.slice(cut);
    if (name === "" || name === "." || name === "..") return { dir: null, name, node: resolve(path), slash: false };
    const dir = resolve(cut === 0 ? "." : bare.slice(0, cut));
    return { dir, name, node: dir.children.get(name), slash: bare.length < path.length };
  };

  const pathOf = node => {
    let path = "";
    for (; node !== root; node = node.parent) {
      if (!node.parent) throw fail("ENOENT");
      path = "/" + node.name + path;
    }
    return path || "/";
  };

  let umask = 0o022;

  const add = (dir, name, node) => {
    node.mtime = node.ctime = clock(dir.removed); // later than of one that had this name
    attach(dir, name, node);
    modified(dir);
    keep(node);
    return node;
  };

  const remove = node => {
    const dir = node.parent;
    keep(node);
    detach(node);
    node.ctime = clock();
    modified(dir);
  };

  // resize sets a file's length. The buffer grows by doubling, so that a file written
  // in many small pieces is not copied for each.
  const resize = (node, size) => {
    if (size < node.size) {
      if (size === 0) node.data = EMPTY;
      else node.data.fill(0, size, node.size);
    } else if (size > node.data.length) {
      const grown = new Uint8Array(node.data.length === 0 ? size : Math.max(size, 2 * node.data.length));
      grown.set(node.data.subarray(0, node.size));
      node.data = grown;
    }
    node.size = size;
  };

  const truncate = (node, size) => {
    if (node.children) throw fail("EISDIR");
    if (size < 0) throw fail("EINVAL");
    if (size === node.size) return;
    resize(node, size);
    modified(node);
  };

  class Stat {
    constructor(node) {
      this.dev = 1;
      this.ino = node.ino;
      this.mode = (node.children ? S_IFDIR : S_IFREG) | node.perm;
      this.nlink = node.parent || node === root ? 1 : 0;
      this.uid = this.gid = this.rdev = 0;
      this.size = node.size;
      this.blksize = 4096;
      this.blocks = Math.ceil(node.size / 512);
      this.atimeMs = node.atime;
      this.mtimeMs = node.mtime;
      this.ctimeMs = node.ctime;
    }
    isDirectory() { return (this.mode & S_IFDIR) !== 0; }
  }
  const console_ = Object.assign(new Stat(new Node(false, 0)), { mode: S_IFCHR | 0o620 });

  // ---------------------------------------------------------- open files

  const files = new Map(); // descriptor -> {node, pos, read, write, append, stale}
  let lastFd = 2;

  const file = fd => {
    const f = files.get(fd);
    if (!f) throw fail("EBADF");
    if (f.stale) throw fail("ESTALE");
    return f;
  };

  // print passes what Go writes to its standard output and error on to the console,
  // by line.
  const output = { 1: { decoder: new TextDecoder(), line: "" }, 2: { decoder: new TextDecoder(), line: "" } };
  const print = (fd, bytes) => {
    const out = output[fd];
    out.line += out.decoder.decode(bytes, { stream: true });
    const end = out.line.lastIndexOf("\n");
    if (end >= 0) {
      console.log(out.line.slice(0, end));
      out.line = out.line.slice(end + 1);
    }
    return bytes.length;
  };

  const ops = {
    open(path, flags, mode) {
      const { dir, name, node: found, slash } = entry(path);
      const access = flags & 3;
      let node = found;
      if (node) {
        if (flags & O.O_CREAT && flags & O.O_EXCL) throw fail("EEXIST");
        if (node.children) {
          if (access !== O.O_RDONLY || flags & (O.O_CREAT | O.O_TRUNC)) throw fail("EISDIR");
        } else {
          if (slash || flags & O.O_DIRECTORY) throw fail("ENOTDIR");
          if (flags & O.O_TRUNC) truncate(node, 0);
        }
      } else {
        if (!(flags & O.O_CREAT)) throw fail("ENOENT");
        if (slash) throw fail("EISDIR");
        mustWrite(dir);
        node = add(dir, name, new Node(false, mode & 0o7777 & ~umask));
      }
      files.set(++lastFd, {
        node, pos: 0, stale: false, append: (flags & O.O_APPEND) !== 0,
        read: access !== O.O_WRONLY, write: access !== O.O_RDONLY,
      });
      return lastFd;
    },
    close(fd) {
      if (fd > 2 && !files.delete(fd)) throw fail("EBADF");
    },
    read(fd, buffer, offset, length, position) {
      if (fd === 0) return 0;
      const f = file(fd);
      if (!f.read) throw fail("EBADF");
      if (f.node.children) throw fail("EISDIR");
      const from = position ?? f.pos;
      if (from < 0) throw fail("EINVAL");
      const bytes = f.node.data.subarray(from, Math.min(from + length, f.node.size));
      buffer.set(bytes, offset);
      if (position == null) f.pos += bytes.length;
      return bytes.length;
    },
    write(fd, buffer, offset, length, position) {
      const bytes = buffer.subarray(offset, offset + length);
      if (fd === 1 || fd === 2) return print(fd, bytes);
      const f = file(fd);
      if (!f.write) throw fail("EBADF");
      const from = f.append ? f.node.size : position ?? f.pos;
      if (from < 0) throw fail("EINVAL");
      if (bytes.length > 0) {
        if (from + bytes.length > f.node.size) resize(f.node, from + bytes.length);
        f.node.data.set(bytes, from);
        modified(f.node);
      }
      if (position == null) f.pos = from + bytes.length;
      return bytes.length;
    },
    ftruncate(fd, length) {
      const f = file(fd);
      if (!f.write) throw fail("EINVAL");
      truncate(f.node, length);
    },
    truncate(path, length) { truncate(resolve(path), length); },
    // What was written is stored within moments; only pending() tells when.
    fsync(fd) { if (fd > 2) file(fd); },
    stat(path) { return new Stat(resolve(path)); },
    lstat(path) { return new Stat(resolve(path)); },
    fstat(fd) { return fd <= 2 ? console_ : new Stat(file(fd).node); },
    readdir(path) {
      const node = resolve(path);
      if (!node.children) throw fail("ENOTDIR");
      return [...node.children.keys()];
    },
    mkdir(path, mode) {
      const { dir, name, node } = entry(path);
      if (node) throw fail("EEXIST");
      mustWrite(dir);
      add(dir, name, new Node(true, mode & 0o7777 & ~umask));
    },
    unlink(path) {
      const { node, slash } = entry(path);
      if (!node) throw fail("ENOENT");
      if (node.children) throw fail("EISDIR");
      if (slash) throw fail("ENOTDIR");
      remove(node);
    },
    rmdir(path) {
      const { dir, node } = entry(path);
      if (!node) throw fail("ENOENT");
      if (!node.children) throw fail("ENOTDIR");
      if (node.mount) throw fail("EBUSY");
      if (!dir) throw fail("EINVAL");
      if (node.children.size > 0) throw fail("ENOTEMPTY");
      remove(node);
    },
    rename(from, to) {
      const a = entry(from), b = entry(to);
      if (!a.node) throw fail("ENOENT");
      if (!a.dir || !b.dir) throw fail("EINVAL");
      if (a.node.mount || b.node?.mount) throw fail("EBUSY");
      const isDir = a.node.children !== null;
      if (!isDir && (a.slash || b.slash)) throw fail("ENOTDIR");
      if (a.node === b.node) return;
      for (let up = b.dir; up; up = up.parent) if (up === a.node) throw fail("EINVAL");
      if (b.node) {
        if (b.node.children) {
          if (!isDir) throw fail("EISDIR");
          if (b.node.children.size > 0) throw fail("ENOTEMPTY");
        } else if (isDir) {
          throw fail("ENOTDIR");
        }
      }
      mustWrite(a.dir);
      mustWrite(b.dir);
      keepAll(a.node);
      if (b.node) detach(b.node);
      // What is at this path is another one now, and its mtime has to say so, also
      // when the one before has been renamed away.
      if (a.node.mtime <= b.dir.removed) a.node.mtime = clock(b.dir.removed);
      detach(a.node);
      attach(b.dir, b.name, a.node);
      a.node.ctime = clock();
      keepAll(a.node);
      modified(a.dir);
      if (b.dir !== a.dir) modified(b.dir);
    },
    chmod(path, mode) { chmod(resolve(path), mode); },
    fchmod(fd, mode) { chmod(file(fd).node, mode); },
    utimes(path, atime, mtime) {
      const node = resolve(path);
      node.atime = Math.trunc(atime * 1000);
      node.mtime = Math.trunc(mtime * 1000);
      node.ctime = clock();
      keep(node);
    },
    readlink(path) {
      resolve(path);
      throw fail("EINVAL"); // nothing is a link
    },
    link() { throw fail("ENOSYS"); },
    symlink() { throw fail("ENOSYS"); },
    chown() { throw fail("ENOSYS"); },
    fchown() { throw fail("ENOSYS"); },
    lchown() { throw fail("ENOSYS"); },
  };

  // chmod keeps the permissions and enforces none: one person has all of the files.
  const chmod = (node, mode) => {
    node.perm = mode & 0o7777;
    node.ctime = clock();
    keep(node);
  };

  // known makes any error one that Go can map. The only other one to be expected is a
  // file too large for memory.
  const known = e => {
    if (typeof e.code === "string") return e;
    if (e instanceof RangeError) return fail("ENOMEM", e.message);
    console.error("webdisk:", e);
    return fail("EIO", String(e));
  };

  const fs = { constants: O, writeSync: print };
  for (const [name, op] of Object.entries(ops)) {
    fs[name] = (...args) => {
      const done = args.pop();
      let answer;
      try {
        answer = op(...args);
      } catch (e) {
        done(known(e));
        return;
      }
      done(null, answer);
    };
  }

  globalThis.fs = fs;
  // No argv0: net/http takes one that starts with "node" for a reason not to use fetch.
  globalThis.process = {
    getuid: () => -1, getgid: () => -1, geteuid: () => -1, getegid: () => -1,
    getgroups() { throw fail("ENOSYS"); },
    pid: -1,
    ppid: -1,
    umask(mask) {
      const old = umask;
      if (mask !== undefined) umask = mask & 0o777;
      return old;
    },
    cwd: () => pathOf(cwd),
    chdir(path) {
      const node = resolve(path);
      if (!node.children) throw fail("ENOTDIR");
      cwd = node;
    },
  };
  globalThis.path = {
    resolve(...paths) {
      let path = "";
      for (let i = paths.length - 1; i >= 0 && !path.startsWith("/"); i--) {
        if (paths[i]) path = path ? paths[i] + "/" + path : paths[i];
      }
      if (!path.startsWith("/")) path = pathOf(cwd) + "/" + path;
      const parts = [];
      for (const part of path.split("/")) {
        if (part === "..") parts.pop();
        else if (part && part !== ".") parts.push(part);
      }
      return "/" + parts.join("/");
    },
  };

  // ------------------------------------------------------------- IndexedDB

  // tell calls the listener of that name once for all that happens until the script
  // now running has ended, and never from within an fs call.
  const telling = new Set();
  const tell = listener => {
    if (telling.has(listener)) return;
    telling.add(listener);
    queueMicrotask(() => {
      telling.delete(listener);
      webdisk[listener]?.();
    });
  };

  const answered = request => new Promise((ok, no) => {
    request.onsuccess = () => ok(request.result);
    request.onerror = () => no(request.error);
  });

  // within gives up on promise when signal aborts.
  const within = (promise, signal) => new Promise((ok, no) => {
    const stop = () => no(fail("ECANCELED", "canceled"));
    if (signal?.aborted) stop();
    signal?.addEventListener("abort", stop, { once: true });
    promise.then(ok, no).finally(() => signal?.removeEventListener("abort", stop));
  });

  const describe = e => e?.name === "QuotaExceededError" ? "the browser's storage is full" :
    e?.message || e?.name || String(e);

  // A database holds one mount: a record per file and folder, by its path in the mount.
  const openDatabase = async name => {
    if (!globalThis.indexedDB) throw new Error("this browser has no IndexedDB");
    const request = indexedDB.open(name, 1);
    request.onupgradeneeded = () => request.result.createObjectStore("files", { keyPath: "path" });
    const opened = answered(request);
    let timer;
    const late = new Promise((_, no) => {
      timer = setTimeout(() => {
        no(new Error("the browser's storage does not answer"));
        opened.then(db => db.close(), () => {});
      }, OPEN_MS);
    });
    try {
      return await Promise.race([opened, late]);
    } finally {
      clearTimeout(timer);
    }
  };

  const recordOf = (path, node) => ({
    path, dir: node.children !== null, mode: node.perm, mtime: node.mtime,
    data: node.data.length === node.size ? node.data : node.data.slice(0, node.size),
  });

  // readAll reads in portions: an answer of very many bytes at once can fail.
  const readAll = async db => {
    const stored = db.transaction("files").objectStore("files");
    const records = [];
    for (let range; ;) {
      const some = await answered(stored.getAll(range, 32));
      if (some.length === 0) return records;
      records.push(...some);
      range = IDBKeyRange.lowerBound(some[some.length - 1].path, true);
    }
  };

  // fill builds a mount's tree. Records are in the order of their paths, folders
  // before what is in them. Two tabs share /home and store each its own changes, so
  // the folder of a file may be missing, or be a file; the latter hides the former.
  const fill = (mount, records) => {
    for (const r of records) {
      let dir = mount.root;
      const names = r.path.split("/").slice(1);
      const name = names.pop();
      for (const up of names) {
        dir = dir.children?.get(up) ?? (dir.children && attach(dir, up, new Node(true, 0o755)));
        if (!dir) break;
      }
      if (!dir?.children) continue;
      const node = name === undefined ? dir : attach(dir, name, new Node(r.dir, r.mode));
      node.perm = r.mode;
      node.atime = node.mtime = node.ctime = r.mtime;
      if (!r.dir) {
        node.data = r.data;
        node.size = r.data.length;
      }
    }
  };

  // Store writes a mount's changes to its database, behind the calls that make them.
  // It keeps paths, not changes: what a transaction stores of a path is what is there
  // when the transaction starts. That happens when no script runs, so never halfway
  // through what Go does without waiting. While one transaction runs, further changes
  // collect for the next.
  class Store {
    constructor(name, mount, db) {
      this.name = name;
      this.mount = mount;
      this.changedPaths = new Set();
      this.savingPaths = null;
      this.saving = null; // the promise of the running transaction, which never rejects
      this.soon = false;
      this.timer = 0;
      this.delay = RETRY_MS;
      this.error = null; // of the last transaction
      this.closed = false;
      this.use(db);
    }

    use(db) {
      this.db = db;
      // The browser closed it, perhaps because the person cleared the site's data.
      db.onclose = () => {
        if (this.db !== db) return;
        this.db = null;
        this.changed("");
      };
      // Somebody deletes it, or needs it in a newer form, and waits for this tab.
      db.onversionchange = () => {
        db.close();
        db.onclose();
      };
    }

    get pending() { return this.changedPaths.size > 0 || this.saving !== null; }

    changed(path) {
      if (this.closed) return;
      this.changedPaths.add(path);
      this.schedule();
      tell("onstatus");
    }

    schedule() {
      if (this.soon || this.saving || this.timer) return;
      this.soon = true;
      queueMicrotask(() => {
        this.soon = false;
        if (this.changedPaths.size > 0 && !this.closed) this.save();
      });
    }

    save() {
      if (this.saving) return this.saving;
      clearTimeout(this.timer);
      this.timer = 0;
      const paths = this.savingPaths = this.changedPaths;
      this.changedPaths = new Set();
      this.saving = this.write(paths).then(() => {
        this.error = null;
        this.delay = RETRY_MS;
      }, e => {
        for (const path of paths) this.changedPaths.add(path);
        this.error = e;
        if (this.closed) return;
        this.timer = setTimeout(() => this.save(), this.delay);
        this.delay = Math.min(2 * this.delay, RETRY_MAX_MS);
      }).then(() => {
        this.saving = this.savingPaths = null;
        if (this.changedPaths.size > 0 && !this.closed) this.schedule();
        tell("onstatus");
      });
      return this.saving;
    }

    async write(paths) {
      if (!this.db) {
        const db = await openDatabase(this.name);
        if (this.closed) {
          db.close();
          throw new Error("the repository was taken away");
        }
        this.use(db);
        // It may be a new, empty one.
        for (const todo = [["", this.mount.root]]; todo.length > 0;) {
          const [path, node] = todo.pop();
          paths.add(path);
          if (node.children) for (const [name, child] of node.children) todo.push([path + "/" + name, child]);
        }
      }
      await this.put(paths);
    }

    put(paths) {
      return new Promise((ok, no) => {
        let tx;
        try {
          tx = this.db.transaction("files", "readwrite");
        } catch (e) {
          this.db = null; // closed without telling: open it again next time
          no(e);
          return;
        }
        tx.oncomplete = ok;
        tx.onabort = () => no(tx.error ?? new Error("the browser stored nothing"));
        try {
          const stored = tx.objectStore("files");
          for (const path of paths) {
            const node = find(this.mount, path);
            if (node) stored.put(recordOf(path, node));
            else stored.delete(path);
          }
          tx.commit?.(); // now, even if the page is closed before the puts have answered
        } catch (e) {
          no(e);
          try { tx.abort(); } catch { /* it already has */ }
        }
      });
    }

    // saveLast is for a page that goes away: it waits for no running transaction, and
    // stores what that one stores again, in case it fails. Chromium always completes the
    // running one, and this one most of the time; beforeunload is what gives it time.
    saveLast() {
      if (this.closed || !this.db || this.changedPaths.size === 0) return;
      this.put(new Set([...this.changedPaths, ...(this.savingPaths ?? [])])).catch(() => {});
    }

    // flush answers when everything is stored, and fails when a transaction does.
    async flush(signal) {
      while (this.pending) {
        await within(this.save(), signal);
        if (this.error) throw this.error;
      }
    }

    close() {
      this.closed = true;
      clearTimeout(this.timer);
      this.timer = 0;
      this.db?.close();
      this.db = null;
    }
  }

  // load fills mount from its database and keeps it there from now on. It rejects when
  // that could not be read; then the mount is empty and nothing is kept.
  const load = async (mount, name, signal) => {
    const opening = openDatabase(name);
    try {
      const db = await within(opening, signal);
      fill(mount, await within(readAll(db), signal));
      mount.store = new Store(name, mount, db);
      mount.why = "";
    } catch (e) {
      opening.then(db => db.close(), () => {});
      mount.root.children.clear();
      throw e;
    }
    tell("onstatus");
  };

  // ------------------------------------------------------- the repository

  let user = null; // whose repository is mounted
  let release = null; // lets go of the lock on it
  let unsent = false;
  let unsaved = false;

  // The stored databases keep the script's first name, projectfs: a browser finds a
  // person's files by it, so it must not change.
  const repoName = id => "projectfs.repo." + id;

  // lock makes this the one tab that has the repository of that name.
  const lock = (name, signal) => new Promise((ok, no) => {
    const waiting = new AbortController();
    const stop = () => waiting.abort();
    const timer = setTimeout(stop, LOCK_MS);
    signal?.addEventListener("abort", stop, { once: true });
    const settled = () => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", stop);
    };
    navigator.locks.request(name, { signal: waiting.signal }, () => {
      settled();
      return new Promise(letGo => ok(letGo));
    }).catch(e => {
      settled();
      if (e.name !== "AbortError") no(e);
      else if (signal?.aborted) no(fail("ECANCELED", "canceled"));
      else no(fail("EOTHERTAB", "the repository is open in another tab"));
    });
  });

  // empty takes the repository out of the tree. Files that are open in it answer
  // ESTALE from then on: a write must not seem to succeed.
  const empty = () => {
    for (const f of files.values()) if (place(f.node)?.mount === repo) f.stale = true;
    if (place(cwd)?.mount === repo) cwd = repo.root;
    repo.root.children.clear();
    repo.store?.close();
    repo.store = null;
    repo.why = "";
    repo.readonly = true;
    user = null;
    unsent = false;
    release?.();
    release = null;
    tell("onstatus");
  };

  // One of mount, unmount and erase at a time.
  let turn = Promise.resolve();
  const inTurn = run => (...args) => {
    const result = turn.then(() => run(...args));
    turn = result.catch(() => {});
    return result;
  };

  const webdisk = globalThis.webdisk = {
    // env is what the Go program's environment needs. Caches need no keeping: the
    // browser has its own.
    env: { HOME: "/home", TMPDIR: "/tmp", XDG_CACHE_HOME: "/tmp/cache" },

    // ready resolves when /home is there, from IndexedDB or, when that cannot be had,
    // empty and in memory only. It never rejects.
    ready: load(home, "projectfs.home").catch(e => {
      home.why = describe(e);
      tell("onstatus");
    }),

    // mount puts the repository of the person with that id at /repo. It rejects with
    // the code EOTHERTAB when another tab has it, EUNREADABLE when the browser has
    // IndexedDB and it could not be read (there may be work in it, so nothing else is
    // given out for it), and ECANCELED when signal aborts.
    //
    // A page without Web Locks (one not served over https) cannot tell whether another
    // tab has it. It gets the repository in memory only, as one without IndexedDB does.
    mount: inTurn(async (id, signal) => {
      if (id === user) return;
      if (user !== null) throw fail("EBUSY", "another person's repository is mounted");
      await within(webdisk.ready, signal);
      if (!globalThis.indexedDB) {
        repo.why = "this browser has no IndexedDB";
      } else if (globalThis.navigator?.locks) {
        release = await lock(repoName(id), signal);
        try {
          await load(repo, repoName(id), signal);
        } catch (e) {
          empty();
          throw signal?.aborted ? e : fail("EUNREADABLE", describe(e));
        }
      } else {
        repo.why = "this page is not served over https, so the browser cannot keep two tabs apart";
      }
      user = id;
      repo.readonly = false;
      tell("onstatus");
      // Ask that the browser never clears the site's data on its own.
      globalThis.navigator?.storage?.persist?.().catch(() => {});
    }),

    // unmount stores what is pending and takes the repository away. When storing
    // fails it rejects, and the repository stays.
    unmount: inTurn(async signal => {
      if (user === null) return;
      await repo.store?.flush(signal);
      empty();
    }),

    // flush resolves when all that was changed in /home and /repo so far is stored, and
    // rejects when the browser would not store some of it; trying goes on. It has waited
    // for both by then. A mount in memory only has nothing to wait for.
    flush: inTurn(async signal => {
      const done = await Promise.allSettled([home, repo].map(m => m.store?.flush(signal)));
      const failed = done.find(d => d.status === "rejected");
      if (failed) throw failed.reason;
    }),

    // erase takes the repository away and deletes the browser's copy of it, with
    // everything in it that nobody else has. One that was in memory only leaves the
    // database alone: whatever is in there was never read.
    erase: inTurn(async signal => {
      if (user === null) throw fail("EINVAL", "no repository is mounted");
      const store = repo.store;
      if (store) {
        store.close(); // after the transaction that is running, if one is
        try {
          await within(answered(indexedDB.deleteDatabase(store.name)), signal);
        } catch (e) { // the repository stays, and its database is made anew if it has to be
          store.closed = false;
          store.changed("");
          throw e;
        }
      }
      empty();
    }),

    // pending says whether a change is not in IndexedDB yet.
    pending: () => [home, repo].some(m => m.store?.pending),

    // persistent says whether what is written in /home and /repo outlives the tab.
    persistent: () => home.store !== null && (user === null || repo.store !== null),

    // lastError is why changes are not being stored, "" when they are.
    lastError() {
      for (const m of [repo, home]) {
        if (m.store?.error) return describe(m.store.error);
        if (m.why) return m.why;
      }
      return "";
    },

    // setUnsent says whether /repo has changes that only this browser has. It matters
    // where they are in memory only: then closing the tab warns.
    setUnsent(yes) { unsent = yes; },

    // setUnsaved says whether the app holds edits that it has written to no file.
    // Closing the tab then warns, whatever is mounted.
    setUnsaved(yes) { unsaved = yes; },

    // swap puts the file tmp in the place of path, or removes path when tmp is "", if
    // path is still what old says: {ino, mtimeMs, size} as stat gave them, or null for
    // no file. It answers whether it was. No other fs call can come in between. It
    // fails as rename and unlink do.
    swap(tmp, path, old) {
      const { node } = entry(path);
      const same = !node ? old === null : old !== null && !node.children &&
        node.ino === old.ino && node.mtime === old.mtimeMs && node.size === old.size;
      if (!same) return false;
      if (tmp !== "") ops.rename(tmp, path);
      else if (node) ops.unlink(path);
      return true;
    },

    // onchange is called after something in /repo changed, and onstatus after
    // pending, persistent or lastError may have.
    onchange: null,
    onstatus: null,
  };

  globalThis.addEventListener?.("beforeunload", e => {
    if (unsaved || webdisk.pending() || (unsent && user !== null && !repo.store)) {
      e.preventDefault();
      e.returnValue = true;
    }
  });
  globalThis.addEventListener?.("pagehide", () => {
    home.store?.saveLast();
    repo.store?.saveLast();
  });
})();
