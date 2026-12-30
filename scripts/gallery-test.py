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

    def row_of(frame, label):
        cells = re.findall(rb"\x1b\[(\d+);1H\x1b\[2K(.*?)(?=\x1b\[\d+;1H\x1b\[2K|$)", frame, re.S)
        return next(int(n) for n, row in reversed(cells) if label.encode() in row)

    # Provide a clipboard sink before the Go clipboard package is initialized.
    sink = os.path.join(config, "clipboard")
    xclip = os.path.join(config, "xclip")
    with open(xclip, "w") as script:
        script.write('#!/bin/sh\ncase "$*" in *"image/png -o") cat assets/moon.png;; *) cat > "$JH_CLIP";; esac\n')
    os.chmod(xclip, 0o700)
    resize(100, 40)
    proc = subprocess.Popen(
        ["./dist/jinhuan-linux-" + arch, "demo"],
        stdin=slave, stdout=slave, stderr=slave,
        env=dict(os.environ, PATH=config + os.pathsep + os.environ["PATH"],
                 WAYLAND_DISPLAY="", JH_CLIP=sink, TERM="xterm-256color", JINHUAN_GRAPHICS=mode, XDG_CONFIG_HOME=config),
    )
    try:
        frame = read_until("写点什么")
        commands = send(b"/", "切换群聊")
        click(7, row_of(commands, "切换群聊"), "选择群聊")
        send(b"g", "写点什么")
        send(b"i", "提及")
        send("/切群".encode(), "切换群聊")
        send(b"\r", "选择群聊")
        send(b"g", "写点什么")
        send(b"/h", "帮助")
        send(b"\r", "尽欢 CLI")
        send(b"h", "写点什么")
        y = row_of(frame, "这张我想留着做壁纸")
        for copy in ("ctrl", "right", "button"):
            send(f"\x1b[<0;79;{y}M\x1b[<32;86;{y}M\x1b[<0;86;{y}m".encode(), "[复制]")
            if copy == "ctrl":
                send(b"\x03", "已复制")
            elif copy == "right":
                send(f"\x1b[<2;83;{y}M\x1b[<2;83;{y}m".encode(), "已复制")
            else:
                click(96, 36, "已复制")
            with open(sink) as result:
                assert result.read() == "这张我想"
        context = send(f"\x1b[<2;83;{y}M\x1b[<2;83;{y}m".encode(), "复制全文")
        click(4, row_of(context, "复制全文"), "已复制")
        with open(sink) as result:
            assert result.read() == "这张我想留着做壁纸！"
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
        click(34, 40, "写点什么")
        grid = click(16, 36, "收藏的表情")
        assert marker in grid and "壁纸".encode() in grid
        click(4, row_of(grid, "[A 上页]") + 1, "放入输入框")
        grid = send(b"q", "收藏的表情")
        click(22, row_of(grid, "[A 上页]"), "选择预览")
        send(b"q", "写点什么")
        send(b"m", "消息收藏")
        send(b"q", "写点什么")
        assert b"\x1bP0;1q" not in send(b"b", "图片已遮罩")
        assert b"\x1bP0;1q" not in send(b"v", "点击揭开")
        assert marker in click(50, 20, marker.decode())
        assert b"\x1bP0;1q" not in send(b"d", "点击揭开")
        send(b"v", "写点什么")
        send(b"b", marker.decode())
        path = os.path.abspath("assets/moon.png").encode()
        send(b"\x1b[200~" + path + b"\x1b[201~", "待发送图片")
        assert path not in send(b"\r", "写点什么")
        # Console hosts may deliver a path in chunks with no matching clipboard text.
        pixpin = os.path.join(config, "PixPin_2026-12-30_16-35-34.png")
        with open(pixpin, "wb") as target, open(path, "rb") as original:
            target.write(original.read())
        for chunk in (b'"', os.fsencode(pixpin)[:-4], b'.p', b'ng"'):
            os.write(master, chunk)
            time.sleep(0.025)
        read_until("待发送图片")
        assert b"PixPin_" not in send(b"\r", "写点什么")
        second = os.path.abspath("assets/dusk.png").encode()
        album = b'"' + path + b'" "' + second + b'"'
        tray = send(b"\x1b[200~" + album + b"\x1b[201~", "待发送 2 个附件")
        menu = click(9, row_of(tray, " 附件 "), "待发送附件")
        detail = click(4, row_of(menu, "待发送附件") + 2, "局部打码")
        click(4, row_of(detail, "局部打码"), "切换方式")
        send(b"\x1b[<0;5;8M\x1b[<32;18;12M\x1b[<0;18;12m", "已标记 1 处")
        menu = click(4, 6, "待发送附件")
        click(4, row_of(menu, "全部模糊"), "取消全部模糊")
        click(4, row_of(menu, "合成轮播"), "改为平铺")
        tray = click(4, row_of(menu, "继续输入"), "待发送 2 个附件")
        frame = click(94, row_of(tray, " 附件 "), "写点什么")
        assert path not in frame and second not in frame
        assert "图片已遮罩".encode() in frame
        send("i图片配文".encode(), "图片配文")
        tray = send(b"\x1bv", "待发送图片")
        assert "图片配文".encode() in send(b"\r", "写点什么")
        send(b"/title", "聊天标题")
        names = send(b"\r", "OpenAI ChatGPT")
        chosen = click(4, row_of(names, "Anthropic Claude"), "Anthropic Claude")
        if mode == "sixel":
            assert b"\x1b[1;2H\x1bP0;1q" in chosen
        os.write(master, b"q")
        assert proc.wait(timeout=3) == 0
        print(mode, "slash commands, selection, clipboard, gallery, sticker grid, resize, masking, multi-paste, drag redaction and send passed", flush=True)
    finally:
        if proc.poll() is None:
            proc.kill()
            proc.wait()
        os.close(master)
        os.close(slave)


with tempfile.TemporaryDirectory() as config:
    for mode in ("blocks", "sixel"):
        exercise(mode, config)
