# SPDX-License-Identifier: MIT
"""The people of a test of UnderDoc's own gate (scripts/check-services.sh, T-39).

Runs once in the published TinySesam image of deploy/gate/compose.yml, with the environment and the configuration file
of that stack (TINYSESAM_CONFIG), before its gateway starts on the same volume. It configures nothing: the gateway runs
from deploy/gate/tinysesam.toml as an installation does. What an administrator would do in the gate's panel is done
here with TinySesam's library on the same database: UnderDoc's service account with an automation key, a few accounts
with passwords, and their sessions. Everything is made up for the run; the facts go only to the folder of this run
(GATE_OUT), which the test reads and the script removes.
"""

import json
import os
import secrets

from tinysesam import TinySesam
from tinysesam.gateway import config_from_env

OUT = os.environ["GATE_OUT"]
PASSWORD = secrets.token_urlsafe(18)


def seed(auth):
    auth.set_security("password_min_length_single_factor", 8)
    service = auth.create_service("svc-underdoc")
    key = auth.create_api_key(service, name="underdoc test")["key"]
    people = {
        "lead": auth.create_user("lead", password=PASSWORD, roles=["underdoc-user"]),
        "boss": auth.create_user("boss", password=PASSWORD, roles=["underdoc-admin"]),
        "outsider": auth.create_user("outsider", password=PASSWORD, roles=[]),
        # An administrator of UnderDoc by a permission alone (T-98), through a role that names no level.
        "keeper": auth.create_user("keeper", password=PASSWORD, roles=["wiki-keepers"]),
        # An account the operator hands to UnderDoc (tinysesam accounts adopt): the account API sees it from now on.
        "adopted": auth.create_user("adopted", password=PASSWORD, roles=["underdoc-user"]),
    }
    assert auth.store.adopt_account(people["adopted"], "underdoc")
    # The levels of administration as permissions of the app (T-98), assigned to roles as in the panel.
    for role, permission in (("underdoc-admin", "underdoc.administer"), ("wiki-keepers", "underdoc.administer"),
                             ("underdoc-delegate", "underdoc.accounts")):
        auth.grant_permission(role, permission, app="underdoc")
    sessions = {
        who: auth.store.create_session(people[who], 3600, True, "password", factors=["password"])
        for who in ("lead", "boss", "outsider", "keeper")
    }
    return {
        "key": key,
        "password": PASSWORD,
        **people,
        "service": service,
        "session_cookie": auth.session_cookie_name,
        "csrf_cookie": auth.csrf_cookie_name,
        "sessions": sessions,
    }


with TinySesam(config_from_env()) as gate:
    facts = seed(gate)
path = os.path.join(OUT, "gate.json")
# Readable by the test, which runs as another user than the container; the folder belongs to this run alone.
with open(os.open(path + ".tmp", os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o644), "w") as f:
    json.dump(facts, f)
os.replace(path + ".tmp", path)
# The key of the service account for UnderDoc, as an operator puts it next to the stack (mode 0600 is the operator's;
# here the container's user owns it and UnderDoc's user must read it, so it is 0644 inside this run's folder only).
with open(os.open(os.path.join(OUT, "gate-service.key"), os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o644), "w") as f:
    f.write(facts["key"] + "\n")
