"""Check desktop notifications and sound without contacting the user's session."""

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import time


def run_isolated():
    with tempfile.TemporaryDirectory(prefix="shiji-notify-") as home:
        env = dict(os.environ, HOME=home, XDG_CONFIG_HOME=home + "/config",
                   XDG_CACHE_HOME=home + "/cache", XDG_RUNTIME_DIR=home,
                   SHIJI_TEST_HOME=home, GDK_BACKEND="x11", GIO_USE_VFS="local", NO_AT_BRIDGE="1",
                   PULSE_SERVER="unix:" + home + "/no-audio")
        for key in ("WAYLAND_DISPLAY", "AT_SPI_BUS_ADDRESS", "DBUS_SESSION_BUS_ADDRESS"):
            env.pop(key, None)
        return subprocess.run(["xvfb-run", "-a", "dbus-run-session", "--", sys.executable,
                               __file__, "--session"], env=env, timeout=45).returncode


def check_notifications():
    from gi.repository import Gio, GLib
    from Xlib import X, display, error, protocol

    home = Path(os.environ["SHIJI_TEST_HOME"])
    # Keep real players off PATH. GTK may need bwrap to decode the app icon.
    if helper := shutil.which("bwrap"):
        (home / "bwrap").symlink_to(helper)
    for player in ("canberra-gtk-play", "paplay"):
        script = home / player
        script.write_text('#!/bin/sh\necho "${0##*/}" >> "$XDG_DATA_HOME/players"\n'
                          'if [ "${0##*/}" = canberra-gtk-play ]; then exit "$FAIL_PRIMARY"; fi\n')
        script.chmod(0o700)

    name = "org.freedesktop.Notifications"
    interface = Gio.DBusNodeInfo.new_for_xml(f"""
        <node><interface name="{name}">
        <method name="GetServerInformation">
            <arg type="s" direction="out"/><arg type="s" direction="out"/>
            <arg type="s" direction="out"/><arg type="s" direction="out"/>
        </method>
        <method name="GetCapabilities"><arg type="as" direction="out"/></method>
        <method name="Notify">
            <arg type="s"/><arg type="u"/><arg type="s"/><arg type="s"/>
            <arg type="s"/><arg type="as"/><arg type="a{{sv}}"/><arg type="i"/>
            <arg type="u" direction="out"/>
        </method>
        <method name="CloseNotification"><arg type="u"/></method>
        </interface></node>""")
    events = []

    def respond(bus, sender, path, iface, method, params, call):
        if method == "GetServerInformation":
            call.return_value(GLib.Variant("(ssss)", ("Recorder", "Shiji", "1", "1.2")))
        elif method == "GetCapabilities":
            call.return_value(GLib.Variant("(as)", (["body", "body-markup"],)))
        elif method == "Notify":
            _, _, _, title, body, _, hints, _ = params.unpack()
            events.append((title, body, hints.get("suppress-sound")))
            call.return_value(GLib.Variant("(u)", (42,)))
        else:
            events.append((method, *params.unpack()))
            call.return_value(None)

    bus = Gio.bus_get_sync(Gio.BusType.SESSION)
    register = getattr(bus, "register_object_with_closures2", bus.register_object)
    register("/org/freedesktop/Notifications", interface.interfaces[0], respond)
    result = bus.call_sync("org.freedesktop.DBus", "/org/freedesktop/DBus",
                           "org.freedesktop.DBus", "RequestName", GLib.Variant("(su)", (name, 4)),
                           None, Gio.DBusCallFlags.NONE, 2000)
    assert result.unpack() == (1,), "failed to register notification recorder"
    context = GLib.MainContext.default()
    x = display.Display()
    name_atom = x.intern_atom("_NET_WM_NAME")

    def dismiss_popup():
        for window in x.screen().root.query_tree().children:
            try:
                prop = window.get_full_property(name_atom, X.AnyPropertyType)
                if (prop and prop.value == "时记 · 到时提醒".encode()
                        and window.get_attributes().map_state == X.IsViewable):
                    window.send_event(protocol.event.ClientMessage(
                        window=window, client_type=x.intern_atom("WM_PROTOCOLS"),
                        data=(32, [x.intern_atom("WM_DELETE_WINDOW"), X.CurrentTime, 0, 0, 0])))
                    x.flush()
                    return True
            except error.BadWindow:
                pass
        return False

    def check(label, settings, *, silent=False, fallback=False):
        data = home / label
        db = data / "shiji/tasks.json"
        db.parent.mkdir(parents=True)
        due = time.time_ns() // 1_000_000
        task = dict(id="1", title="取件 <A&B>", category="个人", created=due, due=due,
                    anchor=due, scheduled=due, repeat="none", intervalMinutes=60)
        db.write_text(json.dumps(dict(version=1, tasks=[task], settings=settings)))
        events.clear()
        expected = [] if silent or not settings.get("notify", True) else [
            ("时记 · 到时提醒", "取件 &lt;A&amp;B&gt;", True), ("CloseNotification", 42)]
        players = [] if silent or not settings.get("sound", True) else ["canberra-gtk-play"]
        if fallback:
            players.append("paplay")
        log = data / "players"
        log.touch()
        env = dict(os.environ, PATH=str(home), XDG_DATA_HOME=str(data),
                   SHIJI_SILENT=str(int(silent)), FAIL_PRIMARY=str(int(fallback)))
        with subprocess.Popen(["./shiji", "--background"], env=env) as app:
            try:
                sent = False
                deadline = time.monotonic() + 7
                while time.monotonic() < deadline:
                    assert app.poll() is None, (label, app.returncode)
                    while context.iteration(False):
                        pass
                    sent = sent or dismiss_popup()
                    actual = log.read_text().splitlines()
                    dismissed = json.loads(db.read_text())["tasks"][0].get("dismissed")
                    assert actual == players[:len(actual)], (label, actual)
                    assert events == expected[:len(events)], (label, events)
                    if dismissed and actual == players and events == expected:
                        return
                    time.sleep(0.025)
                raise TimeoutError((label, dismissed, actual, events))
            finally:
                app.terminate()

    check("default", {})
    check("no-sound", {"sound": False})
    check("no-notification", {"notify": False})
    check("silent", {}, silent=True)
    check("fallback", {}, fallback=True)
    x.close()
    print("notifications OK (5 cases)")


if __name__ == "__main__":
    if sys.argv[1:] == ["--session"]:
        check_notifications()
    else:
        sys.exit(run_isolated())
