"""在显式启用的独立 X11 测试显示中，向指定窗口发送真实鼠标点击。"""

import ctypes as c
import ctypes.util
import sys


x11 = c.CDLL(ctypes.util.find_library("X11"))
xtst = c.CDLL(ctypes.util.find_library("Xtst"))
display_type = c.c_void_p
window_type = c.c_ulong


class WindowAttributes(c.Structure):
    _fields_ = [
        ("x", c.c_int), ("y", c.c_int), ("width", c.c_int), ("height", c.c_int),
        ("border_width", c.c_int), ("depth", c.c_int), ("visual", c.c_void_p),
        ("root", window_type), ("window_class", c.c_int),
        ("bit_gravity", c.c_int), ("win_gravity", c.c_int), ("backing_store", c.c_int),
        ("backing_planes", c.c_ulong), ("backing_pixel", c.c_ulong),
        ("save_under", c.c_int), ("colormap", c.c_ulong),
        ("map_installed", c.c_int), ("map_state", c.c_int),
        ("all_event_masks", c.c_long), ("your_event_mask", c.c_long),
        ("do_not_propagate_mask", c.c_long), ("override_redirect", c.c_int),
        ("screen", c.c_void_p),
    ]


x11.XGetWindowAttributes.argtypes = [
    display_type, window_type, c.POINTER(WindowAttributes),
]
x11.XOpenDisplay.argtypes = [c.c_char_p]
x11.XOpenDisplay.restype = display_type
x11.XDefaultRootWindow.argtypes = [display_type]
x11.XDefaultRootWindow.restype = window_type
x11.XQueryTree.argtypes = [
    display_type, window_type, c.POINTER(window_type), c.POINTER(window_type),
    c.POINTER(c.POINTER(window_type)), c.POINTER(c.c_uint),
]
x11.XFetchName.argtypes = [display_type, window_type, c.POINTER(c.c_void_p)]
x11.XInternAtom.argtypes = [display_type, c.c_char_p, c.c_int]
x11.XInternAtom.restype = c.c_ulong
x11.XGetWindowProperty.argtypes = [
    display_type, window_type, c.c_ulong, c.c_long, c.c_long, c.c_int,
    c.c_ulong, c.POINTER(c.c_ulong), c.POINTER(c.c_int),
    c.POINTER(c.c_ulong), c.POINTER(c.c_ulong), c.POINTER(c.c_void_p),
]
x11.XFree.argtypes = [c.c_void_p]
x11.XTranslateCoordinates.argtypes = [
    display_type, window_type, window_type, c.c_int, c.c_int,
    c.POINTER(c.c_int), c.POINTER(c.c_int), c.POINTER(window_type),
]
x11.XRaiseWindow.argtypes = [display_type, window_type]
x11.XSetInputFocus.argtypes = [display_type, window_type, c.c_int, c.c_ulong]
x11.XSync.argtypes = [display_type, c.c_int]
x11.XCloseDisplay.argtypes = [display_type]
xtst.XTestFakeMotionEvent.argtypes = [
    display_type, c.c_int, c.c_int, c.c_int, c.c_ulong,
]
xtst.XTestFakeButtonEvent.argtypes = [display_type, c.c_uint, c.c_int, c.c_ulong]

display = x11.XOpenDisplay(None)
if not display:
    raise RuntimeError("无法连接测试 X11 显示")


def find_window(parent, title):
    attrs = WindowAttributes()
    visible = x11.XGetWindowAttributes(display, parent, c.byref(attrs)) and attrs.map_state == 2
    atom = x11.XInternAtom(display, b"_NET_WM_NAME", 1)
    actual, size, remaining = c.c_ulong(), c.c_ulong(), c.c_ulong()
    fmt, value = c.c_int(), c.c_void_p()
    if atom:
        x11.XGetWindowProperty(
            display, parent, atom, 0, 1024, 0, 0,
            c.byref(actual), c.byref(fmt), c.byref(size),
            c.byref(remaining), c.byref(value),
        )
        if value.value:
            try:
                text = c.string_at(value, size.value).decode("utf-8", errors="replace")
                if visible and text.strip() == title.strip():
                    return parent
            finally:
                x11.XFree(value)
    name = c.c_void_p()
    if x11.XFetchName(display, parent, c.byref(name)) and name.value:
        try:
            if visible and c.string_at(name).decode("utf-8", errors="replace").strip() == title.strip():
                return parent
        finally:
            x11.XFree(name)
    root, owner = window_type(), window_type()
    children, count = c.POINTER(window_type)(), c.c_uint()
    if x11.XQueryTree(
        display, parent, c.byref(root), c.byref(owner),
        c.byref(children), c.byref(count),
    ):
        try:
            for i in range(count.value):
                found = find_window(children[i], title)
                if found:
                    return found
        finally:
            if children:
                x11.XFree(children)
    return None


try:
    root = x11.XDefaultRootWindow(display)
    window = find_window(root, sys.argv[1])
    if not window:
        raise RuntimeError("找不到可见测试窗口")
    x, y, child = c.c_int(), c.c_int(), window_type()
    x11.XTranslateCoordinates(
        display, window, root, int(sys.argv[2]), int(sys.argv[3]),
        c.byref(x), c.byref(y), c.byref(child),
    )
    x11.XRaiseWindow(display, window)
    x11.XSetInputFocus(display, window, 1, 0)
    xtst.XTestFakeMotionEvent(display, -1, x.value, y.value, 0)
    xtst.XTestFakeButtonEvent(display, 1, 1, 0)
    xtst.XTestFakeButtonEvent(display, 1, 0, 30)
    x11.XSync(display, 0)
finally:
    x11.XCloseDisplay(display)
