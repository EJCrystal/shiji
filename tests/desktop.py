"""Run with make test-desktop. Only send events in a private Xvfb session."""

import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile
import time

from Xlib import X, XK, display, error, protocol
from Xlib.ext import xtest


def run_isolated():
    with tempfile.TemporaryDirectory(prefix="shiji-") as home:
        tray = home + "/tray-test"
        subprocess.run([
            *shlex.split(os.environ.get("CC", "cc")), "-Wall", "-Wextra",
            "tests/tray.c", "-o", tray, "-l:libayatana-appindicator3.so.1",
            "-l:libgtk-3.so.0", "-l:libgobject-2.0.so.0", "-l:libglib-2.0.so.0",
        ], check=True)
        env = dict(os.environ, HOME=home, XDG_DATA_HOME=home + "/data",
                   XDG_CONFIG_HOME=home + "/config", XDG_CACHE_HOME=home + "/cache",
                   XDG_RUNTIME_DIR=home, GDK_BACKEND="x11", GIO_USE_VFS="local",
                   SHIJI_SILENT="1", SHIJI_TEST_HOME=home)
        for name in ("WAYLAND_DISPLAY", "NO_AT_BRIDGE", "AT_SPI_BUS_ADDRESS", "DBUS_SESSION_BUS_ADDRESS"):
            env.pop(name, None)
        return subprocess.run([
            "xvfb-run", "-a", "dbus-run-session", "--", sys.executable,
            __file__, "--session",
        ], env=env, timeout=45).returncode


def check_desktop():
    import gi
    gi.require_version("Atspi", "2.0")
    from gi.repository import Atspi, GLib

    home = Path(os.environ["SHIJI_TEST_HOME"])
    subprocess.run([home / "tray-test"], check=True, timeout=5)
    db = home / "data/shiji/tasks.json"
    db.parent.mkdir(parents=True)
    now = time.time_ns() // 1_000_000
    due = now + 1800
    # The store persists newest first and presents ties oldest first.
    titles = ["倒计时", "取件", "开会", "散步"]
    tasks = [dict(id=str(i), title=title, category="个人", created=now+i,
                  due=due, anchor=due, scheduled=due, repeat="none", intervalMinutes=60)
             for i, title in enumerate(titles)]
    # Startup must service reminders even before the user acknowledges recovery.
    db.write_text("damaged")
    db.with_suffix(".json.bak").write_text(json.dumps(dict(version=1, tasks=tasks[::-1], settings={})))

    x = display.Display()
    pid_atom = x.intern_atom("_NET_WM_PID")
    name_atom = x.intern_atom("_NET_WM_NAME")
    main, widget, alarm = "时记", "时记 · 悬浮清单", "时记 · 到时提醒"

    def visible(title):
        for window in x.screen().root.query_tree().children:
            try:
                if window.get_attributes().map_state != X.IsViewable:
                    continue
                name = window.get_full_property(name_atom, X.AnyPropertyType)
                if name and name.value == title.encode():
                    assert window.get_full_property(pid_atom, X.AnyPropertyType).value[0] == app.pid
                    return window
            except error.BadWindow:
                pass  # GTK may destroy a temporary window after query_tree().
        return None

    def wait(label, condition):
        deadline = time.monotonic() + 8
        while time.monotonic() < deadline:
            if app.poll() is not None:
                raise RuntimeError(f"shiji exited ({app.returncode}) during {label}")
            result = condition()
            if result:
                return result
            time.sleep(0.05)
        raise TimeoutError(label)

    def launch(*args):
        subprocess.run(["./shiji", *args], timeout=4, check=True)

    def request_close(window):
        window.send_event(protocol.event.ClientMessage(
            window=window, client_type=x.intern_atom("WM_PROTOCOLS"),
            data=(32, [x.intern_atom("WM_DELETE_WINDOW"), X.CurrentTime, 0, 0, 0])))
        x.flush()

    def close(window, title):
        request_close(window)
        wait(f"hide {title}", lambda: not visible(title))

    def accessible(name, *, focused=False):
        def find(node):
            if not node:
                return None
            if node.get_name() == name and (
                not focused or node.get_state_set().contains(Atspi.StateType.FOCUSED)
            ):
                return node
            for i in range(node.get_child_count()):
                match = find(node.get_child_at_index(i))
                if match:
                    return match
        try:
            return find(Atspi.get_desktop(0))
        except GLib.Error:
            return None  # WebKit replaced the previous reminder during traversal.

    def current(index):
        wait(f"reminder for {titles[index]}", lambda: accessible(titles[index]))
        assert visible(alarm) == popup and not visible(main)
        saved = json.loads(db.read_text())["tasks"][::-1]
        for task in saved[index:]:
            assert task["due"] == due and not task.get("dismissed") and not task.get("completed")
        return saved

    def activate(label):
        button = wait(label, lambda: accessible(label))
        assert button.do_action(0), label

    def press(*keys):
        for key in keys:
            code = x.keysym_to_keycode(XK.string_to_keysym(key))
            xtest.fake_input(x, X.KeyPress, code)
            xtest.fake_input(x, X.KeyRelease, code)
        x.flush()

    with subprocess.Popen(["./shiji", "--background"]) as app:
        try:
            recovery = "时记 · 数据恢复"
            warning = wait("backup restored", lambda: visible(recovery))
            assert next(db.parent.glob("tasks.json.damaged-*")).read_text() == "damaged"
            launch("--background")
            assert not visible(main) and not visible(widget) and not visible(alarm)
            popup = wait("countdown reminder", lambda: visible(alarm))
            assert time.time_ns() // 1_000_000 >= due
            current(0)
            assert visible(recovery) == warning
            close(warning, recovery)
            request_close(popup)
            assert current(1)[0]["dismissed"]
            before = time.time_ns() // 1_000_000
            activate("5 分钟")
            snoozed = current(2)[1]
            assert before <= snoozed["due"] - 300000 <= time.time_ns() // 1_000_000
            assert not snoozed["dismissed"] and not snoozed["completed"]
            activate("标记完成")
            assert current(3)[2]["completed"]
            close(popup, alarm)
            first, second, third, last = json.loads(db.read_text())["tasks"][::-1]
            assert first["dismissed"] and last["dismissed"]
            assert second == snoozed and third["completed"] and not third["dismissed"]

            launch("--widget")
            floating = wait("show widget", lambda: visible(widget))
            launch("--widget")
            launch()
            window = wait("open main window", lambda: visible(main))
            assert visible(widget) == floating
            activate("折叠清单")
            wait("collapsed widget", lambda: floating.get_geometry().height == 56)
            activate("展开清单")
            wait("expanded widget", lambda: floating.get_geometry().height == 432)
            close(floating, widget)
            close(window, main)
            launch("--add")
            assert wait("reopen for --add", lambda: visible(main)) == window

            # Xvfb has no window manager. Give the window keyboard focus,
            # then wait for WebKit to focus the editor rather than sleeping.
            window.set_input_focus(X.RevertToParent, X.CurrentTime)
            x.sync()
            wait("new task title focus", lambda: accessible("标题", focused=True))
            press(*"shijitest", "Return")
            wait("save from WebKit", lambda: len(json.loads(db.read_text())["tasks"]) > len(tasks))
            saved = json.loads(db.read_text())
            assert [t["title"] for t in saved["tasks"]] == ["shijitest", *titles[::-1]]
            assert not saved["settings"]["widget"]

            # Enter a relative reminder through the quick input and edit it
            # before submission. The countdown starts on save, not on input.
            entry = wait("quick input", lambda: accessible("快速添加待办"))
            subprocess.run(["xclip", "-selection", "clipboard"], input="3秒后伸展".encode(),
                           check=True, stderr=subprocess.DEVNULL)
            assert entry.grab_focus()
            wait("quick input focus", lambda: accessible("快速添加待办", focused=True))
            ctrl = x.keysym_to_keycode(XK.string_to_keysym("Control_L"))
            xtest.fake_input(x, X.KeyPress, ctrl)
            press("v")
            xtest.fake_input(x, X.KeyRelease, ctrl)
            x.flush()
            wait("paste into quick input", lambda: Atspi.Text.get_text(entry, 0, -1) == "3秒后伸展")
            activate("详细设置")
            title = wait("edit draft", lambda: accessible("标题", focused=True))
            assert Atspi.Text.get_text(title, 0, -1) == "3秒后伸展"
            before = time.time_ns() // 1_000_000
            press("Return")
            wait("save timer", lambda: json.loads(db.read_text())["tasks"][0]["title"] == "伸展")
            timer = json.loads(db.read_text())["tasks"][0]
            assert before <= timer["due"] - 3000 <= time.time_ns() // 1_000_000
            activate("编辑 伸展")
            wait("edit before alarm", lambda: accessible("标题", focused=True))
            wait("reminder while editing", lambda: visible(alarm))
            activate("5 分钟")
            wait("hide snoozed reminder", lambda: not visible(alarm))
            deferred = json.loads(db.read_text())["tasks"][0]
            assert deferred["due"] >= timer["due"] + 300000
            window.set_input_focus(X.RevertToParent, X.CurrentTime)
            x.sync()
            wait("resume editing", lambda: accessible("标题", focused=True))
            press(*"stretch", "Return")
            wait("rename reminder", lambda: json.loads(db.read_text())["tasks"][0]["title"] == "stretch")
            assert json.loads(db.read_text())["tasks"][0]["due"] == deferred["due"]

            # Exercise the manual timer at the minimum main window size.
            window.configure(width=780, height=530)
            x.sync()
            activate("倒计时与定时提醒")
            activate("自定义倒计时")
            title = wait("manual timer", lambda: accessible("标题", focused=True))
            press(*"timer")
            activate("5 分")
            submit = wait("timer submit", lambda: accessible("添加待办"))
            box = submit.get_extents(Atspi.CoordType.SCREEN)
            geometry = window.get_geometry()
            assert box.y + box.height <= geometry.y + geometry.height
            before = time.time_ns() // 1_000_000
            assert submit.do_action(0)
            wait("save preset", lambda: json.loads(db.read_text())["tasks"][0]["title"] == "timer")
            tasks = json.loads(db.read_text())["tasks"]
            assert before <= tasks[0]["due"] - 300000 <= time.time_ns() // 1_000_000
            assert tasks[1]["due"] == deferred["due"]

            activate("退出时记")
            activate("退出")
            assert app.wait(timeout=5) == 0
            print("desktop OK")
        finally:
            if app.poll() is None:
                app.terminate()
            x.close()


if __name__ == "__main__":
    if sys.argv[1:] == ["--session"]:
        check_desktop()
    else:
        sys.exit(run_isolated())
