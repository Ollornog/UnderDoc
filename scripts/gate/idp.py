# SPDX-License-Identifier: MIT
"""A made-up OpenID Connect provider for the test of UnderDoc's own gate (scripts/check-services.sh, T-39).

The gate of deploy/gate/compose.yml with its optional provider block switched on signs people in here as it signs them
in at PocketID, Keycloak or Entra: authorization code with PKCE, discovery, the token and the key set fetched by the
gate itself, an ID token signed with RS256. One person, kim, with the group wiki-spaces; the provider signs kim in at
once, without a page. Runs in a container of the published TinySesam image (FastAPI, uvicorn and cryptography are
there) on the stack's network as http://idp:9000. Test material only: the key is made per run and dies with it; after
the shape of TinySesam's own test provider (its tests/_test_idp.py).

Environment: IDP_CLIENT_SECRET (the client secret the gate is configured with, made per run).
"""

import base64
import hashlib
import json
import os
import secrets
import time
from urllib.parse import urlencode

import uvicorn
from cryptography.hazmat.primitives import hashes
from cryptography.hazmat.primitives.asymmetric import padding, rsa
from fastapi import FastAPI, Form, Request
from fastapi.responses import JSONResponse, RedirectResponse

ISSUER = "http://idp:9000"
CLIENT_ID = "underdoc"
CLIENT_SECRET = os.environ["IDP_CLIENT_SECRET"]
PERSON = {"sub": "kim-sub", "preferred_username": "kim", "name": "Kim Example", "email": "kim@example.com",
          "email_verified": True, "groups": ["wiki-spaces"]}

key = rsa.generate_private_key(public_exponent=65537, key_size=2048)
kid = secrets.token_hex(8)
codes: dict[str, dict] = {}
tokens: dict[str, dict] = {}
app = FastAPI()


def b64u(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def number(n: int) -> str:
    return b64u(n.to_bytes((n.bit_length() + 7) // 8, "big"))


def signed(claims: dict) -> str:
    head = b64u(json.dumps({"alg": "RS256", "typ": "JWT", "kid": kid}).encode())
    body = b64u(json.dumps(claims).encode())
    return f"{head}.{body}.{b64u(key.sign(f'{head}.{body}'.encode(), padding.PKCS1v15(), hashes.SHA256()))}"


@app.get("/.well-known/openid-configuration")
def discovery():
    return {
        "issuer": ISSUER,
        "authorization_endpoint": f"{ISSUER}/authorize",
        "token_endpoint": f"{ISSUER}/token",
        "userinfo_endpoint": f"{ISSUER}/userinfo",
        "jwks_uri": f"{ISSUER}/jwks",
        "response_types_supported": ["code"],
        "subject_types_supported": ["public"],
        "id_token_signing_alg_values_supported": ["RS256"],
        "code_challenge_methods_supported": ["S256"],
        "token_endpoint_auth_methods_supported": ["client_secret_post", "client_secret_basic"],
    }


@app.get("/jwks")
def jwks():
    n = key.public_key().public_numbers()
    return {"keys": [{"kty": "RSA", "use": "sig", "alg": "RS256", "kid": kid, "n": number(n.n), "e": number(n.e)}]}


@app.get("/authorize")
def authorize(request: Request):
    q = request.query_params
    if q.get("client_id") != CLIENT_ID or q.get("response_type") != "code" or not q.get("state") \
            or q.get("code_challenge_method") != "S256" or not q.get("code_challenge") or not q.get("redirect_uri"):
        return JSONResponse({"error": "invalid_request"}, status_code=400)
    code = secrets.token_urlsafe(24)
    codes[code] = {**dict(q), "at": int(time.time())}
    sep = "&" if "?" in q["redirect_uri"] else "?"
    return RedirectResponse(f"{q['redirect_uri']}{sep}{urlencode({'code': code, 'state': q['state']})}", status_code=303)


@app.post("/token")
def token(request: Request, grant_type: str = Form(...), code: str = Form(...), redirect_uri: str = Form(...),
          code_verifier: str = Form(...), client_id: str = Form(""), client_secret: str = Form("")):
    if not client_secret and request.headers.get("authorization", "").startswith("Basic "):
        client_id, _, client_secret = base64.b64decode(request.headers["authorization"][6:]).decode().partition(":")
    asked = codes.pop(code, None)
    challenge = b64u(hashlib.sha256(code_verifier.encode()).digest())
    if grant_type != "authorization_code" or asked is None or asked["redirect_uri"] != redirect_uri \
            or client_id != CLIENT_ID or not secrets.compare_digest(client_secret, CLIENT_SECRET) \
            or challenge != asked["code_challenge"]:
        return JSONResponse({"error": "invalid_grant"}, status_code=400)
    now = int(time.time())
    claims = {**PERSON, "iss": ISSUER, "aud": CLIENT_ID, "iat": now, "exp": now + 300}
    if asked.get("nonce"):
        claims["nonce"] = asked["nonce"]
    access = secrets.token_urlsafe(24)
    tokens[access] = PERSON
    return {"access_token": access, "token_type": "Bearer", "expires_in": 300, "id_token": signed(claims)}


@app.get("/userinfo")
def userinfo(request: Request):
    person = tokens.get(request.headers.get("authorization", "").removeprefix("Bearer "))
    if person is None:
        return JSONResponse({"error": "invalid_token"}, status_code=401)
    return person


uvicorn.run(app, host="0.0.0.0", port=9000, log_level="warning")
