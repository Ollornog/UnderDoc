// SPDX-License-Identifier: MIT

package web

import (
	"errors"

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// tenantsOfTheGate checks that the gate's client and the mode of tenants agree (T-45): with many tenants the client
// checks the tenant the gate names for every request (Remote-Tenant), and with one tenant it reads none. What the gate
// does for one tenant alone stays out of many: its account API and approvals act with one key of one tenant of the gate,
// and a lasting ID of a service account names an account of one tenant only.
func (h *handler) tenantsOfTheGate() error {
	many := h.options.Tenants == tenant.ModeMany
	switch {
	case many != h.options.GateClient.Tenants():
		return errors.New("the gate's client and UNDERDOC_TENANTS disagree: with many tenants it checks the tenant the gate names (account.GateConfig.Tenants), with one it reads none")
	case many && h.options.Gate != nil:
		return errors.New("many tenants have no account API and approvals of the gate yet: their key acts in one tenant of the gate (UNDERDOC_GATE_URL)")
	case many && h.options.GateClient.HasServiceAccounts():
		return errors.New("many tenants allow no service account by its lasting ID yet: that ID names an account of one tenant of the gate only (UNDERDOC_SERVICE_ACCOUNTS)")
	}
	return nil
}
