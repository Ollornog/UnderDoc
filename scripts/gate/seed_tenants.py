# SPDX-License-Identifier: MIT
"""The tenants of a test of UnderDoc's own gate with many tenants (scripts/check-gate.sh, T-116).

Runs once in the published TinySesam image of deploy/gate/compose.yml, with the environment and the configuration file
of that stack (TINYSESAM_CONFIG, with its [tenants] table), before its gateway starts on the same volume. What a hoster
does through the hoster API, and the administrators of each tenant in its panel, is done here with TinySesam's library on
the same databases:

  * acme: its sign-in host, its workspace, and two hosts more that UnderDoc does not give to acme: the workspace of
    the tenant crossed (the gate hands it to acme by mistake) and a host UnderDoc does not know at all;
  * globex: its sign-in host and its workspace.

Each tenant gets one person with a password, a session and an automation key. Both people are the first account of
their tenant, so they carry the same lasting ID: the test checks that this ID names two people. Everything is made up
for the run; the facts go only to the folder of this run (GATE_OUT), which the test reads and the script removes.
"""

import json
import os
import secrets

from tinysesam.gateway import config_from_env
from tinysesam.tenants import Tenants

OUT = os.environ["GATE_OUT"]
PASSWORD = secrets.token_urlsafe(18)
DOMAIN = "example.com"

TENANTS = {
    "acme": {
        "sign_in": f"acme.auth.{DOMAIN}",
        "hosts": [f"acme.wiki.{DOMAIN}", f"crossed.wiki.{DOMAIN}", f"stray.wiki.{DOMAIN}"],
        "person": "anna",
    },
    "globex": {
        "sign_in": f"globex.auth.{DOMAIN}",
        "hosts": [f"globex.wiki.{DOMAIN}"],
        "person": "gus",
    },
}


# The test signs in from one address many more times than a person does, through every door of two tenants: the budget of
# sign-ins per address, shared by all tenants (the lower of the instance's and the tenant's), is wider for this run.
RATE_LIMIT_MAX = 1000


def seed(tenants):
    facts = {"password": PASSWORD, "tenants": {}}
    with tenants.open("main") as main:
        main.set_security("rate_limit_max", RATE_LIMIT_MAX)
    for tenant_id, plan in TENANTS.items():
        tenants.create_tenant(tenant_id, [plan["sign_in"], *plan["hosts"]], name=tenant_id.title())
        with tenants.open(tenant_id) as auth:
            auth.set_security("password_min_length_single_factor", 8)
            auth.set_security("rate_limit_max", RATE_LIMIT_MAX)
            # The administrator of the tenant in UnderDoc: the role of the app, given in the tenant's own panel.
            person = auth.create_user(plan["person"], password=PASSWORD, roles=["underdoc-admin"])
            session = auth.store.create_session(person, 3600, True, "password", factors=["password"])
            key = auth.create_api_key(person, name="underdoc test")["key"]
            facts["session_cookie"] = auth.session_cookie_name
        facts["tenants"][tenant_id] = {"id": person, "login": plan["person"], "session": session, "key": key,
                                       "sign_in": plan["sign_in"], "hosts": plan["hosts"]}
    return facts


gate = Tenants(config_from_env())
try:
    facts = seed(gate)
finally:
    gate.close()
path = os.path.join(OUT, "tenants.json")
# Readable by the test, which runs as another user than the container; the folder belongs to this run alone.
with open(os.open(path + ".tmp", os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o644), "w") as f:
    json.dump(facts, f)
os.replace(path + ".tmp", path)
