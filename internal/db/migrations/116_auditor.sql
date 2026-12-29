-- SPDX-License-Identifier: MIT
-- Whether the gate made an account an auditor at its last sign-in in a session (T-44): kept only to see the role come
-- and go, which the sign-in logs. Never a right: who reads the audit log decides the gate at each request.
ALTER TABLE accounts ADD COLUMN auditor boolean NOT NULL DEFAULT false;
