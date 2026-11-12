#!/usr/bin/env python3
"""Generate sig4 golden vectors for the pure-Go port.

This is a DEVELOPMENT-TIME tool. The Go module and its tests need nothing but
Go; this script only produces ``falcon_vectors.json`` once, and that JSON is
the fixture the Go tests read.

Provenance: the Python signer in ``utils/sign/falcon_pure.py`` is already
verified byte-for-byte against the real browser engine (40 Node oracle
vectors + two decrypted wire captures), so it is a trustworthy reference.

Regenerate from the repository root::

    KS_REFERENCE_ROOT=/path/to/streamget python internal/platform/ks/sign/testdata/genvectors.py

JS values are encoded so that object key order survives JSON::

    null            -> null
    bool            -> true / false
    int / float     -> number
    string          -> string
    JS object       -> {"__obj": [[key, value], ...]}
    JS array        -> [value, ...]
"""

from __future__ import annotations

import json
import os
import sys

ROOT = os.environ.get("KS_REFERENCE_ROOT") or os.path.abspath(
    os.path.join(os.path.dirname(__file__), "..", "..", "..", "..", "..")
)
sys.path.insert(0, ROOT)

from utils.sign.falcon_pure import (  # noqa: E402
    DEFAULT_SCRIPTS_LEN,
    DEFAULT_SECS_STACK,
    SDK_VERSION_DEFAULT,
    SDK_VERSION_LIVE,
    HxFalconSigner,
    build_sign_input,
)

# Fixed engine state so every generated signature is reproducible. The real
# values are milliseconds since the epoch and a caller counter, so arbitrary
# but stable numbers are just as valid as inputs.
STARTUP_RANDOM = 1786880034017
COUNT = 100
GUARD_COUNT = 100
NOW_MS = 1786880035000
RAND48 = 123456789


def encode(value):
    """Encode a JS value into the order-preserving JSON form described above."""
    if value is None or isinstance(value, bool):
        return value
    if isinstance(value, (int, float)):
        return value
    if isinstance(value, str):
        return value
    if isinstance(value, dict):
        return {"__obj": [[str(k), encode(v)] for k, v in value.items()]}
    if isinstance(value, (list, tuple)):
        return [encode(v) for v in value]
    raise TypeError(f"unsupported value type: {type(value)!r}")


def obj(pairs):
    return {key: value for key, value in pairs}


# Each case is (name, path, method, query pairs, body, content type,
# project_info, omit_empty_body, sdk_version).
CASES = [
    # --- live site (id.kuaishou.com / live.kuaishou.com): form and body keys
    # are always present even when empty, so omit_empty_body stays False.
    (
        "live_websocketinfo_get",
        "/live_api/liveroom/websocketinfo", "GET",
        [("liveStreamId", "d_5RccxXoFE")],
        None, "application/json", None, False, SDK_VERSION_LIVE,
    ),
    (
        "live_userinfo_get",
        "/live_api/baseuser/userinfo/byid", "GET",
        [("principalId", "3xjgwdr9sfzyx89")],
        None, "application/json", None, False, SDK_VERSION_LIVE,
    ),
    (
        "live_userlogin_post_json",
        "/live_api/baseuser/userLogin", "POST",
        [],
        obj([("userLoginInfo", obj([("authToken", "a" * 40),
                                    ("sid", "kuaishou.live.web")]))]),
        "application/json", None, False, SDK_VERSION_LIVE,
    ),
    (
        "live_room_status",
        "/live_api/liveroom/status", "GET",
        [("liveStreamId", "d_5RccxXoFE"), ("source", "2")],
        None, "application/json", None, False, SDK_VERSION_LIVE,
    ),
    # --- www side (omit_empty_body=True): an empty body drops form and
    # requestBody entirely; /rest/v/profile/get only verifies when they are
    # absent.
    (
        "www_profile_get_no_body",
        "/rest/v/profile/get", "GET",
        [], None, "application/json", None, True, SDK_VERSION_DEFAULT,
    ),
    (
        "www_feed_hot_empty_body",
        "/rest/v/feed/hot", "POST",
        [], None, "application/json", None, True, SDK_VERSION_DEFAULT,
    ),
    (
        "www_search_feed_body",
        "/rest/v/search/feed", "POST",
        [],
        obj([("keyword", "美食"), ("page", "search"),
             ("webPageArea", ""), ("pcursor", "")]),
        "application/json", None, True, SDK_VERSION_DEFAULT,
    ),
    (
        "www_profile_feed_body",
        "/rest/v/profile/feed", "POST",
        [],
        obj([("user_id", "3xjgwdr9sfzyx89"), ("pcursor", ""),
             ("page", "profile")]),
        "application/json", None, True, SDK_VERSION_DEFAULT,
    ),
    # --- JS key ordering: integer-like keys must sort first, ascending.
    (
        "js_integer_key_order",
        "/rest/v/cp/submit", "POST",
        [],
        obj([("b", 1), ("2", 2), ("a", 3), ("10", 4), ("1", 5), ("01", 6)]),
        "application/json", None, False, SDK_VERSION_DEFAULT,
    ),
    # --- JS number formatting: 1.0 must serialize as "1", 1e-7 as "1e-7".
    (
        "js_number_formatting",
        "/rest/v/numbers", "POST",
        [],
        obj([("int_float", 1.0), ("tiny", 1e-7), ("big", 1e21),
             ("negzero", 0.0), ("frac", 2.5)]),
        "application/json", None, False, SDK_VERSION_DEFAULT,
    ),
    # --- Non-ASCII body must hash as UTF-8.
    (
        "unicode_body_and_path",
        "/rest/v/评论/list", "POST",
        [("关键词", "美食")],
        obj([("caption", "中文😀 emoji"), ("note", 'quote"and\\slash')]),
        "application/json", None, False, SDK_VERSION_DEFAULT,
    ),
    # --- Null values in query are rendered as bare "key=" by the engine.
    (
        "query_null_value",
        "/rest/v/query/null", "GET",
        [("a", None), ("b", "x")],
        None, "application/json", None, False, SDK_VERSION_DEFAULT,
    ),
    # --- cp side carries projectInfo as an extra signer field.
    (
        "cp_video_submit",
        "/rest/cp/works/v2/video/pc/submit", "POST",
        [],
        obj([("fileId", "abc"), ("caption", ""), ("photoType", 1)]),
        "application/json",
        obj([("appKey", "mMovf2dVDF"), ("debug", False), ("sampling", 1)]),
        False, SDK_VERSION_DEFAULT,
    ),
    # --- Empty query with a body (common shape for POST /rest/v/*).
    (
        "post_body_no_query",
        "/rest/v/photo/comment/list", "POST",
        [],
        obj([("photoId", "3xnjb6xrxbiffb9"), ("pcursor", "")]),
        "application/json", None, False, SDK_VERSION_DEFAULT,
    ),
]


def main() -> int:
    vectors = []
    for (name, path, method, query, body, content_type,
         project_info, omit_empty_body, sdk_version) in CASES:
        query_dict = obj(query)
        sign_input = build_sign_input(
            path, method, query_dict, body, content_type,
            project_info, omit_empty_body=omit_empty_body)
        signer = HxFalconSigner(
            startup_random=STARTUP_RANDOM, count=COUNT, guard_count=GUARD_COUNT,
            scripts_len=DEFAULT_SCRIPTS_LEN, secs_stack=DEFAULT_SECS_STACK,
            sdk_version=sdk_version)
        signature = signer._encode(sign_input, NOW_MS, RAND48)
        vectors.append({
            "name": name,
            "sdk_version": sdk_version,
            "omit_empty_body": omit_empty_body,
            "path": path,
            "method": method,
            "query": encode(query_dict),
            "body": encode(body),
            "content_type": content_type,
            "project_info": encode(project_info),
            "now_ms": NOW_MS,
            "rand48": RAND48,
            "signature": signature,
        })
        print(f"  {name:32} {signature[:24]}...{signature[-16:]}")

    payload = {
        "generated_by": "internal/platform/ks/sign/testdata/genvectors.py",
        "reference": "utils/sign/falcon_pure.py",
        "startup_random": STARTUP_RANDOM,
        "count": COUNT,
        "guard_count": GUARD_COUNT,
        "scripts_len": DEFAULT_SCRIPTS_LEN,
        "secs_stack": DEFAULT_SECS_STACK,
        "vectors": vectors,
    }
    target = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                          "falcon_vectors.json")
    with open(target, "w", encoding="utf-8") as handle:
        json.dump(payload, handle, ensure_ascii=False, indent=2, sort_keys=False)
        handle.write("\n")
    print(f"\nwrote {len(vectors)} vectors -> {target}")
    return 0


if __name__ == "__main__":
    sys.stdout.reconfigure(encoding="utf-8", errors="replace")
    raise SystemExit(main())
