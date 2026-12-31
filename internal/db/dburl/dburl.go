// SPDX-License-Identifier: MIT

// Package dburl names the two addresses of the database (T-157, ADR-46). It is a package of its own so that the test
// server (package pgtest) can hand both to package db without importing it.
package dburl

// URLs are the two roles UnderDoc connects as. The pool of the application logs in as a role of its own that owns
// nothing and is a member of no role, so revoked rights, functions of the owner and row-level security hold for it and
// nothing in a session lifts them. Only the migrations, the rights they hand out and the statistics of the planner
// use the owner of the tables.
type URLs struct {
	// App is the address of the role of the pool (UNDERDOC_DATABASE_URL).
	App string
	// Migrate is the address of the owner of the tables, or of a superuser (UNDERDOC_MIGRATE_DATABASE_URL).
	Migrate string
}
