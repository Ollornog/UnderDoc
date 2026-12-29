# SPDX-License-Identifier: MIT
"""Identity tokens of the gate for the attacks of a test of UnderDoc's signed mode (scripts/check-gate.sh, T-117).

Runs in the published TinySesam image of deploy/gate/compose.yml, on the volume of the gateway that runs beside it,
with its configuration (identity_token_enabled), and signs with the gate's own identity key as /auth/forward does: one
token for UnderDoc's host as the gate issues it for the administrator boss, and the two the gate would never hand out,
one for another host and one that has expired. The headers are those of the same answer. Everything goes only to the
folder of this run (GATE_OUT); the tokens live for a minute.
"""

import json
import os

from tinysesam import TinySesam
from tinysesam import manager as _manager
from tinysesam import gate as _gate
from tinysesam import keys as _keys
from tinysesam.gateway import config_from_env

OUT = os.environ["GATE_OUT"]
HOST = os.environ["GATE_APP_HOST"]

with TinySesam(config_from_env()) as auth:
    user = dict(auth.store.get_user_by_name("boss"))
    user["_via"] = "session"
    values = auth._forward_values(user, HOST)
    headers = auth._forward_response_headers(user, HOST, values=values)
    valid = auth._identity_token(user, f"https://{HOST}/", [], values)
    assert valid, "the gate issues no identity token for UnderDoc's host: identity_token_enabled is off"
    # The claims as _identity_token signs them, for the two tokens it never issues.
    claims = {slot: "".join(z for z in str(values[slot]) if z >= " " and z != "\x7f").strip(" ")
              for slot in auth._forward_header_map()}
    private = _keys.gate_private(auth._identity_ring().active.material)
    now = _manager._wall_now()
    ttl = int(auth.cfg.identity_token_ttl_sec)

    def sign(aud, at):
        return _gate.issue(private, iss=auth.gate_issuer(), aud=aud, sub=str(user["id"]), claims=claims, ttl=ttl,
                           now=at, typ=_gate.IDENTITY_TOKEN_TYPE)

    facts = {
        "headers": {k: v for k, v in headers.items() if k.lower().startswith("remote-")},
        "valid": valid,
        "other_host": sign(_gate.audience("elsewhere.example.com", []), now),
        # Past its end and the client's leeway of ten seconds.
        "expired": sign(_gate.audience(HOST, []), now - ttl - 120),
    }
path = os.path.join(OUT, "identity.json")
with open(os.open(path + ".tmp", os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o644), "w") as f:
    json.dump(facts, f)
os.replace(path + ".tmp", path)
