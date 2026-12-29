-- SPDX-License-Identifier: MIT
-- Whether the gate made an account an administrator or a delegated administrator at its last sign-in in a session
-- (T-98): a hint like the roles of that sign-in, kept where the levels follow the gate's permissions, which an account
-- carries in no role. Decided by the gate alone; the mark of the command line stays admin.
ALTER TABLE accounts ADD COLUMN gate_privileged boolean NOT NULL DEFAULT false;
