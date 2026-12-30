"""Exercise the packaged Linux client with mouse, keyboard and terminal resize events."""
import fcntl
import os
import platform
import pty
import re
import select
import signal
import struct
import subprocess
import tempfile
import termios
import time

arch = {"x86_64": "amd64", "aarch64": "arm64"}[platform.machine()]


def exercise(mode, config):
    master, slave = pty.openpty()

    def resize(w, h):
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", h, w, 0, 0))

    def read_until(phrase, seconds=5):
        data = bytearray()
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            if select.select([master], [], [], max(0, deadline-time.monotonic()))[0]:
                data += os.read(master, 65536)
                if phrase.encode() in data and not select.select([master], [], [], 0.1)[0]:
                    return data
        raise AssertionError((mode, phrase, data[:100]))

    def send(keys, phrase):
        os.write(master, keys)
        return read_until(phrase)

    def click(x, y, phrase):
        return send(f"\x1b[<0;{x};{y}M\x1b[<0;{x};{y}m".encode(), phrase)

    resize(100, 40)
    proc = subprocess.Popen(
        ["./dist/jinhuan-linux-" + arch, "demo"],
        stdin=slave, stdout=slave, stderr=slave,
        env=dict(os.environ, TERM="xterm-256color", JINHUAN_GRAPHICS=mode, XDG_CONFIG_HOME=config),
    )
    try:
        frame = read_until("消息流")
        marker = b"\x1bP0;1q" if mode == "sixel" else b"38;2;"
        rows = re.findall(rb"\x1b\[(\d+);1H\x1b\[2K(.*?)(?=\x1b\[\d+;1H\x1b\[2K|$)", frame, re.S)
        y = max(int(i) for i, row in rows if marker in row and len(row) > 500)
        assert "图片预览".encode() in click(7, y, "[1/3]")
        for x, expected in [(18, 2), (18, 3), (18, 1), (7, 3)]:
            assert marker in click(x, 40, f"[{expected}/3]")
        for keys, expected in [(b"d", 1), (b"a", 3), (b"\x1b[C", 1), (b"\x1b[D", 3)]:
            send(keys, f"[{expected}/3]")
        for w, h in [(50, 15), (5, 4), (132, 48), (38, 10), (100, 40)]:
            resize(w, h)
            proc.send_signal(signal.SIGWINCH)
            time.sleep(0.1)
        read_until("[3/3]")
        send(b"s", "已添加到表情包")
        click(34, 40, "消息流")
        grid = send(b"s", "收藏的表情")
        assert marker in grid
        click(4, 4, "放入输入框")
        send(b"q", "收藏的表情")
        click(22, 2, "选择预览")
        send(b"q", "消息流")
        send(b"m", "消息收藏")
        send(b"q", "消息流")
        assert b"\x1bP0;1q" not in send(b"b", "图片已遮罩")
        assert b"\x1bP0;1q" not in send(b"v", "点击揭开")
        assert marker in click(50, 20, marker.decode())
        assert b"\x1bP0;1q" not in send(b"d", "点击揭开")
        send(b"v", "消息流")
        send(b"b", marker.decode())
        path = os.path.abspath("assets/moon.png").encode()
        send(b"\x1b[200~" + path + b"\x1b[201~", "待发送图片")
        assert path not in send(b"\r", "#119450")
        second = os.path.abspath("assets/dusk.png").encode()
        album = b'"' + path + b'" "' + second + b'"'
        tray = send(b"\x1b[200~" + album + b"\x1b[201~", "待发送 2 个附件")
        def attachment_row(frame):
            cells = re.findall(rb"\x1b\[(\d+);1H\x1b\[2K(.*?)(?=\x1b\[\d+;1H\x1b\[2K|$)", frame, re.S)
            return next(int(n) for n,row in reversed(cells) if "[附件]".encode() in row)

        click(9, attachment_row(tray), "待发送附件")
        click(4, 3, "局部打码")
        click(4, 4, "切换方式")
        send(b"\x1b[<0;5;8M\x1b[<32;18;12M\x1b[<0;18;12m", "已标记 1 处")
        click(4, 6, "待发送附件")
        click(4, 5, "取消全部模糊")
        click(4, 6, "改为平铺")
        tray = click(4, 7, "待发送 2 个附件")
        frame = click(94, attachment_row(tray), "#119451")
        assert path not in frame and second not in frame
        assert "图片已遮罩".encode() in frame
        os.write(master, b"q")
        assert proc.wait(timeout=3) == 0
        print(mode, "gallery, sticker grid, resize, masking, multi-paste, drag redaction and send passed", flush=True)
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        os.close(master)
        os.close(slave)


with tempfile.TemporaryDirectory() as config:
    for mode in ("blocks", "sixel"):
        exercise(mode, config)
