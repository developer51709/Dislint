"""Dislint L1 shim for discord.py.

Loaded automatically because the adapter prepends this directory to
PYTHONPATH, which puts it ahead of site-packages in sys.path. It redirects
discord.py at the local emulator and verifies each patch took effect before any
user code runs.

Two patches are required, and the second one is the non-obvious one:

  1. ``discord.http.Route.BASE`` for REST.
  2. ``discord.gateway.DiscordWebSocket.DEFAULT_GATEWAY`` for the socket.

discord.py's non-sharded ``Client`` never calls ``GET /gateway/bot``: it
connects to the hardcoded ``DEFAULT_GATEWAY`` class constant and only learns a
real URL from READY's ``resume_gateway_url`` (used for resumes). The sharded
client does call ``get_bot_gateway()``, but still falls back to the constant.
Patching the constant is therefore what makes both paths work.

If either patch stops applying (a discord.py internals change), this exits with
a loud, specific error instead of letting tests pass against real Discord or
fail with a mystery timeout.
"""

import os
import sys

_BASE = os.environ.get("DISLINT_API_BASE")
_VERSION = os.environ.get("DISLINT_API_VERSION", "10")
_GATEWAY = os.environ.get("DISLINT_GATEWAY_URL")


def _fail(detail):
    sys.stderr.write(
        "dislint: E_ADAPTER_PATCH_FAILED discord.py could not be redirected "
        "(%s). Supported: discord.py 2.x. Fall back to adapter = \"generic\" "
        "and point the library at DISLINT_API_BASE / DISLINT_GATEWAY_URL "
        "yourself.\n" % (detail,)
    )
    sys.stderr.flush()
    os._exit(3)


if _BASE:
    _base = _BASE.rstrip("/") + "/v" + _VERSION
    try:
        from discord.http import Route as _Route
    except Exception:
        _Route = None

    if _Route is not None:
        _Route.BASE = _base
        try:
            _probe = _Route("GET", "/users/@me")
            _url = getattr(_probe, "url", None) or (
                getattr(_probe, "BASE", "") + getattr(_probe, "path", "")
            )
        except Exception as exc:  # noqa: BLE001 - any failure is a patch failure
            _fail(repr(exc))
        else:
            if not str(_url).startswith(_base):
                _fail("Route resolved to %r, expected a prefix of %r" % (_url, _base))


if _GATEWAY:
    try:
        import yarl
        from discord.gateway import DiscordWebSocket as _WS
    except Exception:
        _WS = None
    else:
        _url = _GATEWAY.rstrip("/") + "/"
        _WS.DEFAULT_GATEWAY = yarl.URL(_url)
        if str(_WS.DEFAULT_GATEWAY).rstrip("/") != _url.rstrip("/"):
            _fail(
                "DEFAULT_GATEWAY resolved to %r, expected %r"
                % (str(_WS.DEFAULT_GATEWAY), _url)
            )
    if _WS is None:
        _fail("discord.gateway.DiscordWebSocket is unavailable")
