// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package forge

import (
	"slices"
	"strings"

	"github.com/nicholas-fedor/git-credential-oauth/internal/httpsurl"
)

// Registry looks up OAuth clients by host.
type Registry interface {
	// Lookup returns the client registered for host.
	//
	// Parameters:
	//   - host: Git hostname. Case and port 443 are ignored.
	//
	// Returns:
	//   - client: registered client, or the zero client when missing.
	//   - ok: true when host is registered.
	Lookup(host string) (Client, bool)
}

// Table is an immutable host-to-client registry.
//
// New and With return copies. Methods do not mutate the receiver map.
type Table struct {
	byHost map[string]Client
	hosts  []string
}

// Interface compliance for the registry used by Detect.
var _ Registry = (*Table)(nil)

// New returns the built-in public-host registry.
//
// Returns:
//   - table: registry of every built-in host, including gist.github.com.
func New() *Table {
	return tableFrom(builtinClients())
}

// Hosts returns a stable sorted copy of the registered host names.
//
// Parameters:
//   - t: registry. A nil receiver returns nil.
//
// Returns:
//   - hosts: sorted host names. *.googlesource.com stands for every host under
//     that domain. The slice is safe to mutate.
func (t *Table) Hosts() []string {
	if t == nil {
		return nil
	}

	return slices.Clone(t.hosts)
}

// Lookup returns a copy of the client registered for host.
//
// Every host under googlesource.com shares one client, because they all sign in
// at Google with the same scope.
//
// Parameters:
//   - host: Git hostname. Case and port 443 are ignored.
//
// Returns:
//   - client: cloned client, or the zero client when missing.
//   - ok: true when host is registered.
func (t *Table) Lookup(host string) (Client, bool) {
	if t == nil || t.byHost == nil {
		return Client{}, false
	}

	name := httpsurl.CanonicalHost(host)

	client, ok := t.byHost[name]
	if !ok && strings.HasSuffix(name, suffixGoogleSource) {
		client, ok = t.byHost[hostGoogleSource]
		client.Host = name
	}

	if !ok {
		return Client{}, false
	}

	return cloneClient(client), true
}

// With returns a copy of the table with entries added or replaced.
//
// The receiver map is not mutated. Scope slices on entries are cloned.
//
// Parameters:
//   - entries: clients to add. Host is the map key, in lowercase and without port
//     443.
//
// Returns:
//   - table: new registry containing the previous hosts plus entries.
func (t *Table) With(entries ...Client) *Table {
	next := t.clone()

	for _, entry := range entries {
		cloned := cloneClient(entry)

		cloned.Host = httpsurl.CanonicalHost(cloned.Host)

		if _, exists := next.byHost[cloned.Host]; !exists {
			next.hosts = append(next.hosts, cloned.Host)
		}

		next.byHost[cloned.Host] = cloned
	}

	slices.Sort(next.hosts)

	return next
}

// clone returns an independent copy of the table.
//
// Client scope slices are cloned. A nil table returns an empty table.
//
// Parameters:
//   - t: table to copy. Nil is treated as empty.
//
// Returns:
//   - *Table: copy that does not share the host map.
func (t *Table) clone() *Table {
	if t == nil || t.byHost == nil {
		return &Table{
			byHost: map[string]Client{},
			hosts:  []string{},
		}
	}

	next := &Table{
		byHost: make(map[string]Client, len(t.byHost)+1),
		hosts:  slices.Clone(t.hosts),
	}
	for host, client := range t.byHost {
		next.byHost[host] = cloneClient(client)
	}

	return next
}

// tableFrom indexes clients by host and sorts the host list.
//
// Parameters:
//   - clients: built-in clients, one for each host.
//
// Returns:
//   - *Table: host-indexed table with a sorted host list.
func tableFrom(clients []Client) *Table {
	table := &Table{
		byHost: make(map[string]Client, len(clients)),
		hosts:  make([]string, 0, len(clients)),
	}
	for _, client := range clients {
		table.byHost[client.Host] = client
		table.hosts = append(table.hosts, client.Host)
	}

	slices.Sort(table.hosts)

	return table
}
